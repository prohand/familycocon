// SPDX-License-Identifier: GPL-3.0-or-later

package projets

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
)

// Épargne d'un projet (vacances, travaux) : un montant à mettre de côté, des
// versements, une barre qui avance. C'est un suivi : aucun argent ne bouge.
// Un parent peut écrire le versement au budget (catégorie « Épargne ») en
// même temps ; les deux sont alors liés.
//
// Les montants sont vus par les parents, et par celui à qui est un projet
// privé (un enfant qui économise). Les autres voient la barre seulement.

// VersementsMax : par projet (garde-fou).
const VersementsMax = 1000

// versementsMontres : lignes affichées sur la fiche.
const versementsMontres = 50

type ligneVersement struct {
	donnees.ProjetVersement
	Membre *donnees.Membre
	Date   string
	Retire bool  // argent repris
	Valeur int64 // sans le signe
}

type vueEpargne struct {
	Cible, Total, Reste int64
	Barre               int64 // Total entre 0 et Cible
	Pourcent            int64
	Atteint             bool
	Rythme              int64 // à verser chaque mois jusqu'à la date visée, 0 : pas de date
	Mois                int
	Montants            bool // les montants et le formulaire (voir voitEpargne)
	Versements          []ligneVersement
	Plus                int
	Aujourdhui          string
	PeutBudget          bool
}

// voitEpargne : les montants, verser et reprendre.
func voitEpargne(c *appli.Contexte, p donnees.Projet) bool {
	return c.EstParent() || p.PersoDe == c.Membre.ID
}

// pourcent : arrondi vers le bas (« 100 % » seulement quand c'est atteint).
func pourcent(total, cible int64) int64 {
	if cible <= 0 || total <= 0 {
		return 0
	}
	return min(100, int64(float64(total)/float64(cible)*100))
}

// PourcentEpargne : « 45 » (liste des projets).
func (l LigneProjet) PourcentEpargne() int64 { return pourcent(l.Epargnes, l.Epargne) }

// moisJusqua : nombre de versements mensuels possibles d'ici la date visée,
// celui de ce mois compris (0 : pas de date, ou date passée).
func moisJusqua(objectif string, maintenant time.Time) int {
	j, err := time.Parse("2006-01-02", objectif)
	if err != nil || objectif < maintenant.Format("2006-01-02") {
		return 0
	}
	return max(1, (j.Year()-maintenant.Year())*12+int(j.Month())-int(maintenant.Month()))
}

// epargne : la carte « Épargne » de la fiche (nil : pas d'épargne).
func (m *Module) epargne(ctx context.Context, c *appli.Contexte, p donnees.Projet, membres []donnees.Membre) (*vueEpargne, error) {
	if p.Epargne <= 0 {
		return nil, nil
	}
	l, err := m.a.Q.VersementsProjet(ctx, donnees.VersementsProjetParams{ProjetID: p.ID, FamilleID: c.Famille.ID})
	if err != nil {
		return nil, err
	}
	v := &vueEpargne{Cible: p.Epargne, Montants: voitEpargne(c, p), Aujourdhui: c.Maintenant().Format("2006-01-02"),
		PeutBudget: c.Voit("budget")}
	parID := appli.MembresParID(membres)
	for _, x := range l {
		v.Total += x.Montant
		if !v.Montants {
			continue
		}
		if len(v.Versements) == versementsMontres {
			v.Plus++
			continue
		}
		lv := ligneVersement{ProjetVersement: x, Retire: x.Montant < 0, Valeur: x.Montant, Date: x.Jour}
		if lv.Retire {
			lv.Valeur = -x.Montant
		}
		if j, err := time.Parse("2006-01-02", x.Jour); err == nil {
			lv.Date = appli.DateLongueAn(j, c.Maintenant())
		}
		if x.MembreID.Valid {
			lv.Membre = parID[x.MembreID.Int64]
		}
		v.Versements = append(v.Versements, lv)
	}
	v.Barre = min(max(v.Total, 0), v.Cible)
	v.Reste = v.Cible - v.Barre
	v.Pourcent = pourcent(v.Total, v.Cible)
	v.Atteint = v.Reste == 0
	if v.Mois = moisJusqua(p.Objectif, c.Maintenant()); v.Mois > 0 && !v.Atteint {
		v.Rythme = (v.Reste + int64(v.Mois) - 1) / int64(v.Mois) // arrondi au centime du dessus
	}
	return v, nil
}

// verser : POST /projets/{id}/epargne : met de l'argent de côté, ou en
// reprend (sens = « reprendre »).
func (m *Module) verser(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	p, ok := m.projet(r, c, idDe(r))
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Projet introuvable.")
		return
	}
	if !voitEpargne(c, p) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut verser pour ce projet.")
		return
	}
	if p.Epargne <= 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Indiquez d'abord le montant à mettre de côté (✏️ Modifier).")
		return
	}
	montant, err := budget.LireMontant(r.PostFormValue("montant"))
	if err != nil {
		m.a.Echec(w, r, http.StatusBadRequest, err.Error())
		return
	}
	jour, ok := budget.LireJour(r.PostFormValue("jour"), c.Maintenant())
	if !ok {
		m.a.Echec(w, r, http.StatusBadRequest, "Date invalide.")
		return
	}
	e := budget.Ecriture{Montant: montant, Categorie: "epargne", Libelle: tronquer("Épargne : "+p.Nom, 80), Jour: jour}
	signe := montant
	if r.PostFormValue("sens") == "reprendre" {
		signe, e.Categorie = -montant, "autre-revenu"
	}
	auBudget := false
	if c.Voit("budget") {
		switch r.PostFormValue("budget") {
		case "commun":
			auBudget = true
		case "perso":
			auBudget, e.Compte = true, c.Membre.ID
		}
	}
	qui := sql.NullInt64{Int64: c.Membre.ID, Valid: true}
	msg, fete := "", false
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		msg, fete = "", false
		avant, err := q.TotalVersements(ctx, donnees.TotalVersementsParams{ProjetID: p.ID, FamilleID: c.Famille.ID})
		if err != nil {
			return err
		}
		// Double envoi (double clic) : rien de plus, sans message d'erreur.
		if n, err := q.VersementIdentiqueRecent(ctx, donnees.VersementIdentiqueRecentParams{ProjetID: p.ID, FamilleID: c.Famille.ID,
			Montant: signe, Jour: jour, MembreID: qui, CreeLe: time.Now().Unix() - 10}); err != nil || n > 0 {
			return err
		}
		if avant.Nombre >= VersementsMax {
			msg = fmt.Sprintf("Trop de versements (%d au plus) pour ce projet.", VersementsMax)
			return nil
		}
		if avant.Total+signe < 0 {
			msg = "Il n'y a pas autant d'argent de côté pour ce projet."
			return nil
		}
		var ope sql.NullInt64
		if auBudget {
			o, cree, err := budget.Ecrire(ctx, q, c, e)
			if err != nil {
				return err
			}
			ope = sql.NullInt64{Int64: o.ID, Valid: cree}
		}
		fete = avant.Total < p.Epargne && avant.Total+signe >= p.Epargne
		return q.AjouterVersement(ctx, donnees.AjouterVersementParams{ProjetID: p.ID, FamilleID: c.Famille.ID, Montant: signe, Jour: jour,
			MembreID: qui, OperationID: ope, CreeLe: time.Now().Unix()})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	m.a.Publier(c, mod, "")
	if auBudget {
		m.a.Publier(c, "budget", "")
	}
	switch {
	case fete:
		m.a.Flash(w, "Objectif atteint, bravo ! 🎉")
	case signe < 0:
		m.a.Flash(w, "Argent repris ✓")
	default:
		m.a.Flash(w, "Mis de côté ✓ 🐷")
	}
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", p.ID))
}

// supprimerVersement : le versement, et l'opération écrite au budget en même
// temps (sauf si elle est dans le budget perso d'un autre parent).
func (m *Module) supprimerVersement(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	v, err := m.a.Q.VersementParID(ctx, donnees.VersementParIDParams{ID: idDe(r), FamilleID: c.Famille.ID})
	p, ok := m.projet(r, c, v.ProjetID)
	if err != nil || !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Versement introuvable.")
		return
	}
	if !voitEpargne(c, p) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut supprimer ce versement.")
		return
	}
	negatif, suit := false, false
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		t, err := q.TotalVersements(ctx, donnees.TotalVersementsParams{ProjetID: p.ID, FamilleID: c.Famille.ID})
		if err != nil {
			return err
		}
		if negatif = t.Total-v.Montant < 0; negatif {
			return nil
		}
		if v.OperationID.Valid {
			o, err := q.OperationParID(ctx, donnees.OperationParIDParams{ID: v.OperationID.Int64, FamilleID: c.Famille.ID})
			if suit = err == nil && c.EstParent() && (o.PersoDe == 0 || o.PersoDe == c.Membre.ID); suit {
				if err := q.SupprimerOperation(ctx, donnees.SupprimerOperationParams{ID: o.ID, FamilleID: c.Famille.ID}); err != nil {
					return err
				}
			}
		}
		return q.SupprimerVersement(ctx, donnees.SupprimerVersementParams{ID: v.ID, FamilleID: c.Famille.ID})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if negatif {
		m.a.Echec(w, r, http.StatusBadRequest, "Cet argent a déjà été repris : supprimez d'abord la reprise.")
		return
	}
	m.a.Publier(c, mod, "")
	texte := "Versement supprimé"
	if suit {
		m.a.Publier(c, "budget", "")
		texte += " (et retiré du budget)"
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", p.ID))
}

// tronquer : n caractères au plus.
func tronquer(s string, n int) string {
	if l := []rune(s); len(l) > n {
		return string(l[:n-1]) + "…"
	}
	return s
}
