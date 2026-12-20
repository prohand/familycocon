// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/donnees"
	"familycocon/internal/suivi"
)

// Argent de poche : la tirelire de chaque enfant, à côté de ses étoiles.
//   - un parent donne ou retire de l'argent (cadeau d'anniversaire, achat
//     payé pour lui…) et peut régler un versement automatique (chaque
//     semaine ou chaque mois) ;
//   - l'enfant voit son solde et ses derniers mouvements, et note lui-même
//     ce qu'il dépense (« Bonbons, 2 € ») : il apprend à suivre son argent ;
//   - seul un parent supprime une ligne.
// Le versement automatique est fait à l'ouverture de l'espace (de l'enfant
// ou d'un parent) : les semaines ou mois passés sont rattrapés (12 au plus
// d'un coup), sans tâche de fond.

// Bornes : un mouvement (centimes), lignes par enfant, lignes montrées.
const (
	pocheMax       = 1_000_000 // 10 000 €
	pocheLignesMax = 5000
	pocheMontrees  = 15
	rattrapageMax  = 12
)

// Fréquences du versement automatique.
const (
	parSemaine = "semaine"
	parMois    = "mois"
)

// VuePoche : la tirelire montrée dans l'espace d'un enfant.
type VuePoche struct {
	Solde      int64
	Devise     string
	Lignes     []donnees.Poche
	Regle      *donnees.PocheRegle // versement automatique (nil : aucun)
	Aujourdhui string
}

// prochainVersement : le jour du versement qui suit « jour » (une semaine
// ou un mois plus tard).
func prochainVersement(jour time.Time, frequence string) time.Time {
	if frequence == parMois {
		return suivi.AjouterMois(jour, 1)
	}
	return jour.AddDate(0, 0, 7)
}

// verser : fait les versements automatiques en retard de cet enfant (dans
// une transaction : deux pages ouvertes en même temps ne versent pas deux
// fois). Le premier versement a lieu le jour « depuis ».
func (m *Module) verser(ctx context.Context, c *appli.Contexte, enfant int64) error {
	auj := c.Maintenant().Format("2006-01-02")
	return m.a.Transaction(ctx, func(q *donnees.Queries) error {
		r, err := q.ReglePoche(ctx, donnees.ReglePocheParams{EnfantID: enfant, FamilleID: c.Famille.ID})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		jour, err := time.Parse("2006-01-02", r.Depuis)
		if err != nil {
			return nil
		}
		if d, err := time.Parse("2006-01-02", r.Dernier); err == nil {
			jour = prochainVersement(d, r.Frequence)
		}
		dernier := ""
		for n := 0; jour.Format("2006-01-02") <= auj; n++ {
			if n >= rattrapageMax {
				// Très en retard (appli pas ouverte depuis longtemps) : on
				// saute au dernier versement dû, sans tout verser.
				for !(prochainVersement(jour, r.Frequence).Format("2006-01-02") > auj) {
					jour = prochainVersement(jour, r.Frequence)
				}
				dernier = jour.Format("2006-01-02")
				break
			}
			libelle := "Argent de poche de la semaine"
			if r.Frequence == parMois {
				libelle = "Argent de poche du mois"
			}
			if _, err := q.AjouterPoche(ctx, donnees.AjouterPocheParams{FamilleID: c.Famille.ID, EnfantID: enfant, Jour: jour.Format("2006-01-02"),
				Montant: r.Montant, Libelle: libelle, Auto: 1, CreeLe: time.Now().Unix()}); err != nil {
				return err
			}
			dernier = jour.Format("2006-01-02")
			jour = prochainVersement(jour, r.Frequence)
		}
		if dernier == "" {
			return nil
		}
		return q.NoterReglePoche(ctx, donnees.NoterReglePocheParams{Dernier: dernier, EnfantID: enfant, FamilleID: c.Famille.ID})
	})
}

// vuePoche : la tirelire de l'enfant (versements en retard faits d'abord).
func (m *Module) vuePoche(ctx context.Context, c *appli.Contexte, enfant int64) (*VuePoche, error) {
	if err := m.verser(ctx, c, enfant); err != nil {
		return nil, err
	}
	v := &VuePoche{Devise: c.Famille.Devise, Aujourdhui: c.Maintenant().Format("2006-01-02")}
	var err error
	if v.Solde, err = m.a.Q.SoldePoche(ctx, donnees.SoldePocheParams{FamilleID: c.Famille.ID, EnfantID: enfant}); err != nil {
		return nil, err
	}
	if v.Lignes, err = m.a.Q.MouvementsPoche(ctx, donnees.MouvementsPocheParams{FamilleID: c.Famille.ID, EnfantID: enfant, Limit: pocheMontrees}); err != nil {
		return nil, err
	}
	r, err := m.a.Q.ReglePoche(ctx, donnees.ReglePocheParams{EnfantID: enfant, FamilleID: c.Famille.ID})
	switch {
	case err == nil:
		v.Regle = &r
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}
	return v, nil
}

// pocheCible : l'enfant dont on touche la tirelire. Un enfant : lui-même
// seulement ; un parent : n'importe quel enfant de la famille.
func (m *Module) pocheCible(r *http.Request, c *appli.Contexte) (donnees.Membre, bool) {
	if !c.EstParent() {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		return c.Membre, id == c.Membre.ID
	}
	return m.enfantCible(r, c)
}

// retourEspace : la page de l'espace de l'enfant (selon qui regarde).
func retourEspace(c *appli.Contexte, enfant int64) string {
	if c.EstParent() {
		return fmt.Sprintf("/enfants/enfant/%d", enfant)
	}
	return "/enfants"
}

// ajouterPoche : POST /enfants/poche/{id} (sens : « donner » ou « depenser »).
// Un enfant ne peut que noter une dépense.
func (m *Module) ajouterPoche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	e, ok := m.pocheCible(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Enfant introuvable.")
		return
	}
	sens := r.PostFormValue("sens")
	if sens != "donner" && sens != "depenser" || (sens == "donner" && !c.EstParent()) {
		m.a.Echec(w, r, http.StatusBadRequest, "Choix invalide.")
		return
	}
	montant, err := budget.LireMontant(r.PostFormValue("montant"))
	if err != nil || montant > pocheMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Montant invalide (10 000 au plus).")
		return
	}
	libelle := strings.TrimSpace(r.PostFormValue("libelle"))
	if utf8.RuneCountInString(libelle) > 60 {
		m.a.Echec(w, r, http.StatusBadRequest, "Libellé trop long (60 caractères au plus).")
		return
	}
	if sens == "depenser" {
		montant = -montant
	}
	if n, err := m.a.Q.CompterPoche(ctx, donnees.CompterPocheParams{FamilleID: c.Famille.ID, EnfantID: e.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= pocheLignesMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Tirelire pleine de lignes : un parent peut supprimer les plus anciennes.")
		return
	}
	if _, err := m.a.Q.AjouterPoche(ctx, donnees.AjouterPocheParams{FamilleID: c.Famille.ID, EnfantID: e.ID, Jour: c.Maintenant().Format("2006-01-02"),
		Montant: montant, Libelle: libelle, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if montant > 0 {
		m.a.Flash(w, "💰 +"+appli.Montant(montant, c.Famille.Devise)+" pour "+e.Nom)
	} else {
		m.a.Flash(w, "Dépense notée : "+appli.Montant(-montant, c.Famille.Devise))
	}
	m.a.Rediriger(w, r, retourEspace(c, e.ID))
}

// supprimerPoche : POST /enfants/poche/lignes/{id}/supprimer (parents).
func (m *Module) supprimerPoche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := m.a.Q.SupprimerPoche(r.Context(), donnees.SupprimerPocheParams{ID: id, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Ligne supprimée")
	enfant, _ := strconv.ParseInt(r.PostFormValue("enfant"), 10, 64)
	m.a.Rediriger(w, r, retourEspace(c, enfant))
}

// reglePoche : POST /enfants/poche/{id}/regle (parents) : montant et
// fréquence du versement automatique ; montant vide ou « arreter » : plus
// de versement.
func (m *Module) reglePoche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	e, ok := m.enfantCible(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Enfant introuvable.")
		return
	}
	if r.PostFormValue("arreter") == "1" {
		if err := m.a.Q.SupprimerReglePoche(ctx, donnees.SupprimerReglePocheParams{EnfantID: e.ID, FamilleID: c.Famille.ID}); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		m.a.Publier(c, mod, "")
		m.a.Flash(w, "Argent de poche automatique arrêté")
		m.a.Rediriger(w, r, retourEspace(c, e.ID))
		return
	}
	montant, err := budget.LireMontant(r.PostFormValue("montant"))
	if err != nil || montant > pocheMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Montant invalide.")
		return
	}
	frequence := r.PostFormValue("frequence")
	if frequence != parSemaine && frequence != parMois {
		m.a.Echec(w, r, http.StatusBadRequest, "Fréquence invalide.")
		return
	}
	depuis := r.PostFormValue("depuis")
	t, err := time.Parse("2006-01-02", depuis)
	if err != nil || t.Before(c.Maintenant().AddDate(0, 0, -1)) || t.After(c.Maintenant().AddDate(1, 0, 0)) {
		m.a.Echec(w, r, http.StatusBadRequest, "Premier versement : aujourd'hui ou plus tard (un an au plus).")
		return
	}
	if err := m.a.Q.EcrireReglePoche(ctx, donnees.EcrireReglePocheParams{EnfantID: e.ID, FamilleID: c.Famille.ID, Montant: montant,
		Frequence: frequence, Depuis: depuis}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Argent de poche automatique réglé ✓")
	m.a.Rediriger(w, r, retourEspace(c, e.ID))
}
