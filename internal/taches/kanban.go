// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Vue kanban : les mêmes tâches, en quatre colonnes (À faire, En cours, En
// attente, Fait). À activer au besoin avec « Vue kanban » ; le choix est gardé
// par l'appareil, comme le filtre « pour qui ». Les filtres de la liste
// servent aussi ici.
//
//   - « Fait » est une coche comme une autre : mêmes droits, même historique ;
//   - « En cours » et « En attente » valent pour la fois en cours (etat_cle) :
//     une tâche qui revient repart dans « À faire » à la fois suivante ;
//   - tous ceux qui voient la tâche la déplacent (comme ils la cochent).

// Étapes d'une tâche (valeur envoyée par les boutons).
const (
	etapeAFaire  = "afaire"
	etapeEnCours = "encours"
	etapeAttente = "attente"
	etapeFait    = "fait"
)

// colonne : une colonne du tableau.
type colonne struct {
	Cle, Nom, Emoji string
	// Avant, Apres : les colonnes voisines (nil : aucune), pour les flèches.
	Avant, Apres *colonne
	L            []ligneTache
	PlusTard     []ligneTache // « À faire » : prévues un autre jour (repliées)
}

// etapeKanban : où en est une tâche pas faite, pour la fois cle.
func etapeKanban(t donnees.Tache, cle string) string {
	if cle != "" && t.EtatCle == cle && (t.Etat == etapeEnCours || t.Etat == etapeAttente) {
		return t.Etat
	}
	return etapeAFaire
}

// NomEtape : « En cours », « En attente » (vide : rien à signaler dans la liste).
func (l ligneTache) NomEtape() string {
	switch l.Etape {
	case etapeEnCours:
		return "▶️ En cours"
	case etapeAttente:
		return "⏳ En attente"
	}
	return ""
}

// colonnes range les tâches de la page. plusTard : celles d'un autre jour. Une
// tâche qui revient et dont ce n'est pas encore le jour n'y est pas (sauf si
// elle est déjà commencée) : elle arrive dans « À faire » le moment venu.
func colonnes(v *vueTaches, plusTard []ligneTache, maintenant time.Time) []colonne {
	out := []colonne{
		{Cle: etapeAFaire, Nom: "À faire", Emoji: "📋"},
		{Cle: etapeEnCours, Nom: "En cours", Emoji: "▶️"},
		{Cle: etapeAttente, Nom: "En attente", Emoji: "⏳"},
		{Cle: etapeFait, Nom: "Fait", Emoji: "✅"},
	}
	rang := map[string]*colonne{}
	for i := range out {
		rang[out[i].Cle] = &out[i]
		if i > 0 {
			out[i].Avant, out[i-1].Apres = &out[i-1], &out[i]
		}
	}
	for _, l := range slices.Concat(v.Retard, v.AFaire, v.Faites) {
		rang[l.Etape].L = append(rang[l.Etape].L, l)
	}
	for _, g := range grouperJours(plusTard, maintenant) {
		for _, l := range g.L {
			switch {
			case l.Etape != etapeAFaire:
				rang[l.Etape].L = append(rang[l.Etape].L, l)
			case l.AFaire && !l.Regle.Repete():
				out[0].PlusTard = append(out[0].PlusTard, l)
			default:
				v.AutresJours++
			}
		}
	}
	return out
}

// enKanban : la vue choisie (« vue » dans l'adresse, puis gardée par
// l'appareil).
func (m *Module) enKanban(w http.ResponseWriter, r *http.Request) bool {
	if x := r.URL.Query().Get("vue"); x == "kanban" || x == "liste" {
		m.a.PoserPreference(w, "taches_vue", x)
		return x == "kanban"
	}
	return m.a.LirePreference(r, "taches_vue") == "kanban"
}

// changerEtat : la tâche change de colonne (flèches, ou glissée).
func (m *Module) changerEtat(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	vers := r.PostFormValue("etat")
	switch vers {
	case etapeFait:
		m.faire(w, r, c) // une coche comme une autre
		return
	case etapeAFaire, etapeEnCours, etapeAttente:
	default:
		m.a.Echec(w, r, http.StatusBadRequest, "Colonne inconnue.")
		return
	}
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	p, err := m.passageDe(ctx, c, t)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if autreFois(r, p) {
		m.a.Echec(w, r, http.StatusConflict, "La page n'est plus à jour : rechargez-la.")
		return
	}
	if !p.AFaire {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette tâche n'est pas prévue aujourd'hui.")
		return
	}
	// Déjà faite : la sortir de « Fait » la décoche (mêmes droits).
	f, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: p.Cle})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if err == nil && !decochable(c, f) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut décocher la tâche de quelqu'un d'autre.")
		return
	}
	etat, cle := vers, p.Cle
	if vers == etapeAFaire {
		etat, cle = "", ""
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.AnnulerFaite(ctx, donnees.AnnulerFaiteParams{TacheID: t.ID, Occurrence: p.Cle}); err != nil {
			return err
		}
		return q.ChangerEtatTache(ctx, donnees.ChangerEtatTacheParams{Etat: etat, EtatCle: cle, ID: t.ID, FamilleID: c.Famille.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.renvoyer(w, r, c, lirePourForm(r), lireFiltreCategorie(r.PostFormValue("cat")), lireVoir(r.PostFormValue("voir"), c))
}

// decochable : on décoche ce qu'on a coché soi-même ; un parent, tout.
func decochable(c *appli.Contexte, f donnees.TacheFaite) bool {
	return c.EstParent() || (f.FaitPar.Valid && f.FaitPar.Int64 == c.Membre.ID)
}
