// SPDX-License-Identifier: GPL-3.0-or-later

// Package projets : les projets de la famille (vacances, travaux,
// déménagement, fête…). Un projet a des étapes à cocher (avec une date et
// quelqu'un qui s'en occupe), une date d'objectif et un budget ; les
// dépenses vont dans le carnet commun (paquet suivi).
//
// Droits : tout le monde consulte, ajoute et coche ; seuls les parents
// suppriment. Un projet peut être privé : seul celui qui l'a créé le voit
// (étapes, carnet, rappels compris) ; ses dépenses vont alors plutôt dans
// son budget perso.
package projets

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/suivi"
	"familycocon/internal/taches"
)

const mod = "projets"

// Plafonds (garde-fous : la base ne grossit pas sans fin).
const (
	ProjetsMax = 200
	EtapesMax  = 200 // par projet
	// Caractères du nom et de la description.
	NomMax         = 80
	DescriptionMax = 2000
)

// Emojis proposés pour un projet.
// Un autre peut être écrit (« Autre »).
var Emojis = []string{
	"🎯", "🏖️", "✈️", "🏠", "🔨", "📦", "🎉", "🎄", "🌱", "🎓", "💍", "🚀",
	"🚗", "🛋️", "🎂", "👶", "🐶", "💪", "📚", "🎨", "🎸", "🏃", "💰", "🏕️",
}

// Module : les projets.
type Module struct {
	a *appli.App
	s *suivi.Suivi
}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App, s *suivi.Suivi) {
	m := &Module{a: a, s: s}
	a.Route("GET /projets", mod, appli.Membre, m.liste)
	// Pièces jointes (devis, factures, plans) : tous ceux qui voient le
	// projet (comme pour ses étapes).
	a.AjouterJoints(mod, func(ctx context.Context, c *appli.Contexte, id int64) (bool, bool) {
		p, err := a.Q.ProjetParID(ctx, donnees.ProjetParIDParams{ID: id, FamilleID: c.Famille.ID})
		ok := err == nil && visible(c, p)
		return ok, ok
	})
	a.AjouterRecherche(mod, m.chercher)
	a.Route("GET /projets/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("POST /projets", mod, appli.Membre, m.enregistrer)
	a.AccepterJointsCreation("/projets")
	a.Route("GET /projets/{id}", mod, appli.Membre, m.fiche)
	a.Route("GET /projets/{id}/modifier", mod, appli.Membre, m.formulaire)
	a.Route("POST /projets/{id}", mod, appli.Membre, m.enregistrer)
	a.Route("POST /projets/{id}/terminer", mod, appli.Membre, m.terminer)
	// Supprimer : un parent, ou celui à qui est le projet privé (personne
	// d'autre ne le voit : sans cela, le projet privé d'un enfant restait
	// pour toujours).
	a.Route("POST /projets/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.Route("POST /projets/{id}/etapes", mod, appli.Membre, m.ajouterEtape)
	a.Route("POST /projets/{id}/etapes/ordre", mod, appli.Membre, m.ordreEtapes) // glisser-déposer (app.js)
	a.Route("POST /projets/etapes/{id}/modifier", mod, appli.Membre, m.modifierEtape)
	a.Route("POST /projets/etapes/{id}/cocher", mod, appli.Membre, m.cocher)
	a.Route("POST /projets/etapes/{id}/supprimer", mod, appli.Membre, m.supprimerEtape)
	a.Route("POST /projets/{id}/epargne", mod, appli.Membre, m.verser)
	a.Route("POST /projets/versements/{id}/supprimer", mod, appli.Membre, m.supprimerVersement)

	// Dépenses : le carnet commun, sans échéances (les étapes en tiennent lieu).
	s.Enregistrer(suivi.Objet{
		Module: mod, Emoji: "🎯", SansEcheances: true, Categorie: "autre",
		Nom: func(ctx context.Context, famille, id int64) (string, bool) {
			p, err := a.Q.ProjetParID(ctx, donnees.ProjetParIDParams{ID: id, FamilleID: famille})
			return p.Nom, err == nil
		},
		URL: func(id int64) string { return fmt.Sprintf("/projets/%d", id) },
		Voit: func(ctx context.Context, c *appli.Contexte, id int64) bool {
			p, err := a.Q.ProjetParID(ctx, donnees.ProjetParIDParams{ID: id, FamilleID: c.Famille.ID})
			return err == nil && visible(c, p)
		},
		Possede: func(ctx context.Context, c *appli.Contexte, id int64) bool {
			p, err := a.Q.ProjetParID(ctx, donnees.ProjetParIDParams{ID: id, FamilleID: c.Famille.ID})
			return err == nil && peutSupprimer(c, p)
		},
	})
	// Un membre qui part : ses projets privés (et leur carnet) aussi.
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		ids, err := q.ProjetsPrivesMembre(ctx, donnees.ProjetsPrivesMembreParams{FamilleID: famille, PersoDe: membre})
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := q.SupprimerProjet(ctx, donnees.SupprimerProjetParams{ID: id, FamilleID: famille}); err != nil {
				return err
			}
			if err := s.SupprimerObjet(ctx, q, famille, mod, id); err != nil {
				return err
			}
		}
		return nil
	})
	// Rappels : les étapes datées et la date d'objectif.
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterResume(mod, m.resume)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🎯", Texte: "Un projet", URL: "/projets/nouveau"})
}

func idDe(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// visible : projet partagé, ou projet privé de ce membre.
func visible(c *appli.Contexte, p donnees.Projet) bool {
	return p.PersoDe == 0 || p.PersoDe == c.Membre.ID
}

// peutSupprimer : un parent, ou le membre à qui est ce projet privé.
func peutSupprimer(c *appli.Contexte, p donnees.Projet) bool {
	return c.EstParent() || (p.PersoDe != 0 && p.PersoDe == c.Membre.ID)
}

func (m *Module) projet(r *http.Request, c *appli.Contexte, id int64) (donnees.Projet, bool) {
	p, err := m.a.Q.ProjetParID(r.Context(), donnees.ProjetParIDParams{ID: id, FamilleID: c.Famille.ID})
	return p, err == nil && visible(c, p)
}

// ---------- Liste ----------

// LigneProjet : un projet dans la liste.
type LigneProjet struct {
	donnees.ProjetsFamilleRow
	Objectif string // « Dans 3 semaines », « En retard »…
	Retard   bool
	Taches   int64 // tâches pas encore faites
}

type vueListe struct {
	EnCours, Termines []LigneProjet
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.a.Q.ProjetsFamille(r.Context(), donnees.ProjetsFamilleParams{FamilleID: c.Famille.ID, Membre: c.Membre.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	ouvertes, err := taches.OuvertesParProjet(r.Context(), m.a, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var v vueListe
	for _, p := range l {
		lp := LigneProjet{ProjetsFamilleRow: p, Taches: ouvertes[p.ID]}
		if p.TermineLe > 0 {
			v.Termines = append(v.Termines, lp)
			continue
		}
		lp.Objectif, lp.Retard = quand(p.Objectif, c)
		v.EnCours = append(v.EnCours, lp)
	}
	m.a.Afficher(w, r, c, "projets/liste", "Projets", mod, v)
}

// quand : « Dans 12 jours » pour une date AAAA-MM-JJ ; retard si passée.
func quand(jour string, c *appli.Contexte) (string, bool) {
	j, err := time.ParseInLocation("2006-01-02", jour, c.Lieu)
	if err != nil {
		return "", false
	}
	auj := c.Maintenant()
	minuit := time.Date(auj.Year(), auj.Month(), auj.Day(), 0, 0, 0, 0, c.Lieu)
	if j.Before(minuit) {
		return "En retard (" + appli.Minuscule(appli.DateLongueAn(j, auj)) + ")", true
	}
	return appli.Quand(j, minuit), false
}

// ---------- Fiche ----------

// LigneEtape : une étape et qui s'en occupe.
type LigneEtape struct {
	donnees.ProjetEtape
	Membre *donnees.Membre
	Quand  string
	Retard bool
}

type vueFiche struct {
	P                donnees.Projet
	Etapes           []LigneEtape
	NbFaites, Total  int
	Objectif         string
	Retard           bool
	Membres          []donnees.Membre
	Suivi            *suivi.Bloc
	Depense, Restant int64
	Depasse          bool
	Devise           string
	Joints           appli.VueJoints
	PeutSupprimer    bool // projet et étapes (voir peutSupprimer)
	Epargne          *vueEpargne
	Taches           *taches.BlocProjet // nil : module Tâches fermé
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	p, ok := m.projet(r, c, idDe(r))
	if !ok {
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Projet introuvable", "Ce projet n'existe plus.")
		return
	}
	v := vueFiche{P: p, Devise: c.Famille.Devise, PeutSupprimer: peutSupprimer(c, p)}
	var err error
	if v.Membres, err = m.a.Membres(ctx, c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	etapes, err := m.a.Q.EtapesProjet(ctx, donnees.EtapesProjetParams{ProjetID: p.ID, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, e := range etapes {
		l := LigneEtape{ProjetEtape: e}
		for i := range v.Membres {
			if e.MembreID.Valid && v.Membres[i].ID == e.MembreID.Int64 {
				l.Membre = &v.Membres[i]
			}
		}
		if e.FaiteLe > 0 {
			v.NbFaites++
		} else {
			l.Quand, l.Retard = quand(e.Jour, c)
			if p.TermineLe > 0 { // projet terminé : plus rien n'est en retard
				l.Quand, l.Retard = "", false
			}
		}
		v.Etapes = append(v.Etapes, l)
	}
	v.Total = len(etapes)
	if p.TermineLe == 0 {
		v.Objectif, v.Retard = quand(p.Objectif, c)
	}
	if v.Suivi, err = m.s.Bloc(ctx, c, mod, p.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v.Suivi.BudgetPerso = p.PersoDe > 0 // projet privé : son budget perso d'abord
	v.Depense = v.Suivi.Total
	v.Restant = p.Budget - v.Depense
	v.Depasse = p.Budget > 0 && v.Restant < 0
	if v.Depasse {
		v.Restant = -v.Restant
	}
	if v.Epargne, err = m.epargne(ctx, c, p, v.Membres); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if v.Taches, err = taches.DuProjet(ctx, m.a, c, p.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if v.Joints, err = m.a.Joints(ctx, c, mod, p.ID, true, "/projets/"+strconv.FormatInt(p.ID, 10)); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "projets/fiche", p.Nom, mod, v)
}

// ---------- Création, modification ----------

type formProjet struct {
	Nouveau bool
	P       donnees.Projet
	Emojis  []string
	Budget  string
	Epargne string
	// VoitEpargne : le champ « À mettre de côté » (voir voitEpargne ; un
	// enfant l'a dans un nouveau projet, qui peut être privé).
	VoitEpargne bool
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formProjet{Nouveau: r.PathValue("id") == "", Emojis: Emojis, P: donnees.Projet{Emoji: "🎯", Couleur: 1}}
	if !f.Nouveau {
		p, ok := m.projet(r, c, idDe(r))
		if !ok {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Projet introuvable", "Ce projet n'existe plus.")
			return
		}
		f.P = p
		if p.Budget > 0 {
			f.Budget = budget.MontantSaisie(p.Budget)
		}
		if p.Epargne > 0 {
			f.Epargne = budget.MontantSaisie(p.Epargne)
		}
	}
	f.VoitEpargne = f.Nouveau || voitEpargne(c, f.P)
	m.a.Afficher(w, r, c, "projets/formulaire", "Projet", mod, f)
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	// Fichiers joints dès la création : les champs sont lus d'abord (voir
	// appli.LireCreation), les fichiers une fois l'objet créé.
	j, err := m.a.LireCreation(r)
	if err != nil {
		m.a.EchecCreation(w, r, err)
		return
	}
	nom := strings.TrimSpace(r.PostFormValue("nom"))
	desc := strings.TrimSpace(strings.ReplaceAll(r.PostFormValue("description"), "\r\n", "\n"))
	if n := utf8.RuneCountInString(nom); n < 1 || n > NomMax || utf8.RuneCountInString(desc) > DescriptionMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Nom (80 caractères) ou description (2000) invalide.")
		return
	}
	objectif := r.PostFormValue("objectif")
	if _, ok := budget.LireJour(objectif, c.Maintenant()); objectif != "" && !ok {
		m.a.Echec(w, r, http.StatusBadRequest, "Date d'objectif invalide.")
		return
	}
	// Vide ou « 0 » : pas de budget (réservé aux parents).
	var montant int64
	if b := strings.TrimSpace(r.PostFormValue("budget")); b != "" && c.EstParent() {
		v, err := budget.LireMontantOuZero(b)
		if err != nil {
			m.a.Echec(w, r, http.StatusBadRequest, "Budget invalide.")
			return
		}
		montant = v
	}
	// À mettre de côté (vide ou « 0 » : pas d'épargne).
	var cible int64
	if e := strings.TrimSpace(r.PostFormValue("epargne")); e != "" {
		if cible, err = budget.LireMontantOuZero(e); err != nil {
			m.a.Echec(w, r, http.StatusBadRequest, "Montant à mettre de côté invalide.")
			return
		}
	}
	couleur, _ := strconv.ParseInt(r.PostFormValue("couleur"), 10, 64)
	if couleur < 1 || couleur > 8 {
		couleur = 1
	}
	emoji := appli.LireEmoji(r.PostFormValue("emoji"), "🎯")
	id := idDe(r)
	// Privé : celui qui le crée le voit seul. On peut le rendre partagé
	// ensuite (pas l'inverse : un projet partagé ne disparaît pas pour les
	// autres).
	var perso int64
	if r.PostFormValue("prive") == "1" {
		perso = c.Membre.ID
	}
	if r.PathValue("id") == "" {
		if n, err := m.a.Q.CompterProjets(ctx, c.Famille.ID); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		} else if n >= ProjetsMax {
			m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Trop de projets (%d au plus) : supprimez-en d'abord.", ProjetsMax))
			return
		}
		if perso == 0 && !c.EstParent() {
			cible = 0 // projet partagé : l'épargne est l'affaire des parents
		}
		p, err := m.a.Q.CreerProjet(ctx, donnees.CreerProjetParams{FamilleID: c.Famille.ID, PersoDe: perso, Nom: nom, Emoji: emoji, Couleur: couleur,
			Description: desc, Objectif: objectif, Budget: montant, Epargne: cible, CreeLe: time.Now().Unix()})
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		id = p.ID
		if perso == 0 {
			m.a.PublierLien(c, mod, "Nouveau projet : "+nom, fmt.Sprintf("/projets/%d", p.ID), nil)
		} else {
			m.a.Publier(c, mod, "") // privé : rien n'est annoncé
		}
	} else {
		avant, ok := m.projet(r, c, id)
		if !ok {
			m.a.Echec(w, r, http.StatusNotFound, "Projet introuvable.")
			return
		}
		if avant.PersoDe == 0 {
			perso = 0 // partagé : il le reste
		}
		// Le budget n'est montré qu'aux parents : un enfant qui modifie le
		// projet ne l'efface pas.
		if !c.EstParent() {
			if p, ok := m.projet(r, c, id); ok {
				montant = p.Budget
			}
		}
		// Même règle pour l'épargne, que voit aussi le propriétaire d'un projet
		// privé (et qu'il garde s'il le partage).
		if _, envoye := r.PostForm["epargne"]; !envoye || !voitEpargne(c, avant) {
			cible = avant.Epargne
		}
		if err := m.a.Q.ModifierProjet(ctx, donnees.ModifierProjetParams{Nom: nom, Emoji: emoji, Couleur: couleur, Description: desc,
			Objectif: objectif, Budget: montant, Epargne: cible, PersoDe: perso, ID: id, FamilleID: c.Famille.ID}); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		m.a.Publier(c, mod, "")
	}
	// Fichiers joints (nouveau projet seulement : le formulaire de
	// modification n'en envoie pas).
	m.a.Flash(w, "Projet enregistré "+emoji+j.Garder(ctx, c, mod, id))
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", id))
}

// terminer : termine le projet, ou le rouvre.
func (m *Module) terminer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.projet(r, c, idDe(r))
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Projet introuvable.")
		return
	}
	// État voulu envoyé par la page : un double clic ne rouvre pas le projet.
	if v := r.PostFormValue("termine"); (v == "1" && p.TermineLe > 0) || (v == "0" && p.TermineLe == 0) {
		m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", p.ID))
		return
	}
	var le int64
	msg := "Projet rouvert"
	if p.TermineLe == 0 {
		le, msg = time.Now().Unix(), "Projet terminé, bravo ! 🎉"
	}
	if err := m.a.Q.TerminerProjet(r.Context(), donnees.TerminerProjetParams{TermineLe: le, ID: p.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, msg)
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", p.ID))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.projet(r, c, idDe(r))
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Projet introuvable.")
		return
	}
	if !peutSupprimer(c, p) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut supprimer ce projet.")
		return
	}
	ctx := r.Context()
	// Les étapes partent avec le projet (ON DELETE CASCADE), le carnet à part.
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.SupprimerProjet(ctx, donnees.SupprimerProjetParams{ID: p.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
		if err := appli.DetacherActivite(ctx, q, c.Famille.ID, mod, fmt.Sprintf("/projets/%d", p.ID)); err != nil {
			return err
		}
		return m.s.SupprimerObjet(ctx, q, c.Famille.ID, mod, p.ID)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Projet « "+p.Nom+" » supprimé")
	m.a.Rediriger(w, r, "/projets")
}

// ---------- Étapes ----------

// lireEtape : le texte, la date (facultative) et qui (facultatif) d'une
// étape, lus dans le formulaire (ajout ou modification ; ancien : qui avant).
func (m *Module) lireEtape(r *http.Request, c *appli.Contexte, ancien sql.NullInt64) (texte, jour string, membre sql.NullInt64, msg string) {
	texte = strings.TrimSpace(r.PostFormValue("texte"))
	if n := utf8.RuneCountInString(texte); n < 1 || n > 120 {
		return "", "", membre, "L'étape doit faire entre 1 et 120 caractères."
	}
	jour = r.PostFormValue("jour")
	if _, ok := budget.LireJour(jour, c.Maintenant()); jour != "" && !ok {
		return "", "", membre, "Date invalide."
	}
	membre = m.a.MembreChoisi(r, c, ancien)
	return texte, jour, membre, ""
}

func (m *Module) ajouterEtape(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.projet(r, c, idDe(r))
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Projet introuvable.")
		return
	}
	texte, jour, membre, msg := m.lireEtape(r, c, sql.NullInt64{})
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterEtapesProjet(r.Context(), donnees.CompterEtapesProjetParams{ProjetID: p.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= EtapesMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Trop d'étapes (%d au plus) : supprimez-en d'abord.", EtapesMax))
		return
	}
	if _, err := m.a.Q.AjouterEtape(r.Context(), donnees.AjouterEtapeParams{ProjetID: p.ID, FamilleID: c.Famille.ID, Texte: texte,
		Jour: jour, MembreID: membre, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Étape ajoutée ✓")
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", p.ID))
}

// etape : l'étape {id}, si ce membre voit son projet.
func (m *Module) etape(r *http.Request, c *appli.Contexte) (donnees.ProjetEtape, bool) {
	e, err := m.a.Q.EtapeParID(r.Context(), donnees.EtapeParIDParams{ID: idDe(r), FamilleID: c.Famille.ID})
	if err != nil {
		return e, false
	}
	_, ok := m.projet(r, c, e.ProjetID)
	return e, ok
}

// cocher : faite ↔ à faire.
func (m *Module) cocher(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, ok := m.etape(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Étape introuvable.")
		return
	}
	// État voulu envoyé par la page : un double clic ne décoche pas.
	if v := r.PostFormValue("faite"); (v == "1" && e.FaiteLe > 0) || (v == "0" && e.FaiteLe == 0) {
		m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", e.ProjetID))
		return
	}
	arg := donnees.CocherEtapeParams{ID: e.ID, FamilleID: c.Famille.ID}
	msg := "À refaire"
	if e.FaiteLe == 0 {
		arg.FaiteLe, arg.FaitePar, msg = time.Now().Unix(), sql.NullInt64{Int64: c.Membre.ID, Valid: true}, "Étape faite ✓"
	}
	if err := m.a.Q.CocherEtape(r.Context(), arg); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, msg)
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", e.ProjetID))
}

// modifierEtape : texte, date et qui d'une étape, par tous ceux qui voient
// le projet (projet privé : son propriétaire seul).
func (m *Module) modifierEtape(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, ok := m.etape(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Étape introuvable.")
		return
	}
	texte, jour, membre, msg := m.lireEtape(r, c, e.MembreID)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierEtape(r.Context(), donnees.ModifierEtapeParams{Texte: texte, Jour: jour, MembreID: membre, ID: e.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Étape enregistrée ✓")
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", e.ProjetID))
}

func (m *Module) supprimerEtape(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	e, ok := m.etape(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Étape introuvable.")
		return
	}
	if p, _ := m.projet(r, c, e.ProjetID); !peutSupprimer(c, p) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut supprimer cette étape.")
		return
	}
	if err := m.a.Q.SupprimerEtape(r.Context(), donnees.SupprimerEtapeParams{ID: e.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Étape supprimée")
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", e.ProjetID))
}

// ordreEtapes : POST /projets/{id}/etapes/ordre, « ordre » = les id des
// étapes dans le nouvel ordre (« 12,9,15 »), après un glisser-déposer
// (app.js). Tous ceux qui voient le projet (comme pour modifier une étape).
// Seules les étapes de ce projet comptent ; leur rang devient 1, 2, 3…
// (les autres étapes du projet suivent).
func (m *Module) ordreEtapes(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	p, ok := m.projet(r, c, idDe(r))
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Projet introuvable.")
		return
	}
	morceaux := strings.Split(r.PostFormValue("ordre"), ",")
	if len(morceaux) > EtapesMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Ordre invalide.")
		return
	}
	etapes, err := m.a.Q.EtapesProjet(r.Context(), donnees.EtapesProjetParams{ProjetID: p.ID, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	duProjet := map[int64]bool{}
	for _, e := range etapes {
		duProjet[e.ID] = true
	}
	var ids []int64
	for _, x := range morceaux {
		id, err := strconv.ParseInt(x, 10, 64)
		if err != nil || !duProjet[id] || slices.Contains(ids, id) {
			m.a.Echec(w, r, http.StatusBadRequest, "Ordre invalide : rechargez la page.")
			return
		}
		ids = append(ids, id)
	}
	err = m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		for k, id := range ids {
			if err := q.RangerEtape(r.Context(), donnees.RangerEtapeParams{Rang: int64(k + 1), ID: id, ProjetID: p.ID, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		}
		// Les étapes absentes de l'envoi (les faites, qu'on ne glisse pas)
		// passent après, dans leur ordre actuel : chaque rang reste unique,
		// et une étape décochée ne revient pas en tête avec un rang 0.
		rang := int64(len(ids))
		for _, e := range etapes {
			if slices.Contains(ids, e.ID) {
				continue
			}
			rang++
			if err := q.RangerEtape(r.Context(), donnees.RangerEtapeParams{Rang: rang, ID: e.ID, ProjetID: p.ID, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if appli.EstFragment(r) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	m.a.Rediriger(w, r, fmt.Sprintf("/projets/%d", p.ID))
}

// ---------- Accueil et rappels ----------

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	n, err := m.a.Q.CompterProjetsEnCours(ctx, donnees.CompterProjetsEnCoursParams{FamilleID: c.Famille.ID, Membre: c.Membre.ID})
	if err != nil {
		return appli.Resume{}
	}
	if n == 0 {
		return appli.Resume{Info: "Aucun projet en cours", Vide: true}
	}
	return appli.Resume{Info: appli.Pluriel(n, "projet en cours", "projets en cours")}
}

func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	du, au := debut.Format("2006-01-02"), fin.Format("2006-01-02")
	etapes, err := m.a.Q.EtapesPeriode(ctx, donnees.EtapesPeriodeParams{FamilleID: f.ID, Du: du, Au: au})
	if err != nil {
		return nil, err
	}
	var out []appli.Echeance
	for _, e := range etapes {
		if j, err := time.ParseInLocation("2006-01-02", e.Jour, debut.Location()); err == nil {
			out = append(out, appli.Echeance{Jour: j, Titre: e.Texte + " · " + e.Projet, Emoji: e.Emoji,
				URL: fmt.Sprintf("/projets/%d", e.ProjetID), Module: mod, Pour: e.PersoDe})
		}
	}
	objectifs, err := m.a.Q.ObjectifsPeriode(ctx, donnees.ObjectifsPeriodeParams{FamilleID: f.ID, Du: du, Au: au})
	if err != nil {
		return nil, err
	}
	for _, p := range objectifs {
		if j, err := time.ParseInLocation("2006-01-02", p.Objectif, debut.Location()); err == nil {
			out = append(out, appli.Echeance{Jour: j, Titre: "Objectif : " + p.Nom, Emoji: p.Emoji,
				URL: fmt.Sprintf("/projets/%d", p.ID), Module: mod, Pour: p.PersoDe})
		}
	}
	return out, nil
}
