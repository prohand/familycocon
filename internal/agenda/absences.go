// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Absences : « Paul en déplacement du 12 au 15 ». Montrées en étiquette du
// jour (« 🧳 sans Paul ») dans l'agenda, à côté de la date sur l'accueil et
// le tableau. Les tâches à tour de rôle passent au suivant pendant ce temps
// (internal/taches/tour.go).
//
// Droits : toute la famille les voit ; un parent en ajoute pour tout le
// monde, les autres pour eux.

const (
	absencesMax  = 100 // à venir ou en cours, par famille
	motifMax     = 60
	joursAbsence = 366 // durée la plus longue
)

// absent : un membre absent un jour donné.
type absent struct {
	donnees.Absence
	Membre *donnees.Membre
}

// absents : avec le membre (celui qui a quitté la famille est sauté). Le nom
// d'un voyage n'est pas dit si le module Voyages est caché à ce membre (une
// surprise pour un enfant) ou coupé.
func absents(c *appli.Contexte, l []donnees.Absence, parID map[int64]*donnees.Membre) []absent {
	var out []absent
	for _, x := range l {
		if mb := parID[x.MembreID]; mb != nil {
			if x.VoyageID.Valid && !c.Voit("voyages") {
				x.Motif = ""
			}
			out = append(out, absent{Absence: x, Membre: mb})
		}
	}
	return out
}

// Texte : « Paul n'est pas là (déplacement), jusqu'au 15/12 ».
func (x absent) Texte(jour time.Time) string {
	t := x.Membre.Nom + " n'est pas là"
	if x.Motif != "" {
		t += " (" + x.Motif + ")"
	}
	if au, err := time.Parse("2006-01-02", x.Au); err == nil && x.Au > repetition.CleJour(jour) {
		t += ", jusqu'au " + appli.DateCourte(au, jour)
	}
	return t
}

type ligneAbsence struct {
	absent
	Quand     string // « Du 12 au 15 décembre »
	EnCours   bool
	Retirable bool
}

type vueAbsences struct {
	Lignes          []ligneAbsence
	Membres         []donnees.Membre // pour qui (un parent choisit)
	Aujourdhui, Max string
	MotifMax        int
	Gardes          []ligneGarde // garde alternée (garde.go)
}

// peutAbsence : un parent, ou la personne elle-même.
func peutAbsence(c *appli.Contexte, membre int64) bool {
	return c.EstParent() || membre == c.Membre.ID
}

func (m *Module) pageAbsences(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	maintenant := c.Maintenant()
	auj := repetition.CleJour(maintenant)
	l, err := m.a.AbsencesDepuis(ctx, c.Famille.ID, auj)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueAbsences{Aujourdhui: auj, Max: repetition.CleJour(maintenant.AddDate(2, 0, 0)), MotifMax: motifMax}
	for _, mb := range membres {
		if peutAbsence(c, mb.ID) {
			v.Membres = append(v.Membres, mb)
		}
	}
	parID := appli.MembresParID(membres)
	if v.Gardes, err = m.gardes(ctx, c, parID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, x := range absents(c, l, parID) {
		if x.ID == 0 {
			continue // garde alternée : montrée à part
		}
		v.Lignes = append(v.Lignes, ligneAbsence{absent: x, Quand: appli.Periode(x.Du, x.Au, maintenant), EnCours: x.Du <= auj, Retirable: peutAbsence(c, x.MembreID)})
	}
	m.a.Afficher(w, r, c, "agenda/absences", "Absences", mod, v)
}

func (m *Module) creerAbsence(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id := c.Membre.ID
	if v := r.PostFormValue("membre"); v != "" {
		id, _ = strconv.ParseInt(v, 10, 64)
	}
	if !peutAbsence(c, id) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut noter l'absence de quelqu'un d'autre.")
		return
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	i := slices.IndexFunc(membres, func(mb donnees.Membre) bool { return mb.ID == id })
	if i < 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Membre inconnu.")
		return
	}
	maintenant := c.Maintenant()
	du, err1 := time.ParseInLocation("2006-01-02", r.PostFormValue("du"), c.Lieu)
	au, err2 := du, error(nil)
	if v := r.PostFormValue("au"); v != "" { // vide : un seul jour
		au, err2 = time.ParseInLocation("2006-01-02", v, c.Lieu)
	}
	motif := strings.Join(strings.Fields(r.PostFormValue("motif")), " ")
	switch {
	case err1 != nil || err2 != nil:
		m.a.Echec(w, r, http.StatusBadRequest, "Date invalide.")
		return
	case au.Before(du):
		m.a.Echec(w, r, http.StatusBadRequest, "Le dernier jour doit être après le premier.")
		return
	case repetition.CleJour(au) < repetition.CleJour(maintenant):
		m.a.Echec(w, r, http.StatusBadRequest, "Cette absence est déjà finie.")
		return
	case du.After(maintenant.AddDate(2, 0, 0)) || au.After(du.AddDate(0, 0, joursAbsence)):
		m.a.Echec(w, r, http.StatusBadRequest, "Un an au plus, dans les deux ans.")
		return
	case utf8.RuneCountInString(motif) > motifMax:
		m.a.Echec(w, r, http.StatusBadRequest, "Raison trop longue (60 caractères).")
		return
	}
	if n, err := m.a.Q.CompterAbsences(ctx, donnees.CompterAbsencesParams{FamilleID: c.Famille.ID, Au: repetition.CleJour(maintenant)}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= absencesMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 100 absences prévues : retirez-en une d'abord.")
		return
	}
	p := donnees.CreerAbsenceParams{FamilleID: c.Famille.ID, MembreID: id, Du: repetition.CleJour(du), Au: repetition.CleJour(au), Motif: motif,
		CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()}
	quand := appli.Minuscule(appli.Periode(p.Du, p.Au, maintenant))
	// La même, déjà notée (réseau coupé, on touche de nouveau) : une seule.
	deja := false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.AbsencesDepuis(ctx, donnees.AbsencesDepuisParams{FamilleID: c.Famille.ID, Depuis: p.Du})
		if err != nil {
			return err
		}
		deja = slices.ContainsFunc(l, func(x donnees.Absence) bool {
			return x.MembreID == id && x.Du == p.Du && x.Au == p.Au && x.Motif == motif && !x.VoyageID.Valid
		})
		if deja {
			return nil
		}
		return q.CreerAbsence(ctx, p)
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if deja {
		m.a.Flash(w, "Absence notée : "+quand+" ✓")
		m.a.Rediriger(w, r, "/agenda/absences")
		return
	}
	texte := membres[i].Nom + " n'est pas là " + quand
	if motif != "" {
		texte += " (" + motif + ")"
	}
	m.a.PublierLien(c, mod, texte+" 🧳", "/agenda?date="+p.Du, nil)
	m.a.Publier(c, "taches", "") // le tour de rôle change
	m.a.Flash(w, "Absence notée : "+quand+" ✓")
	m.a.Rediriger(w, r, "/agenda/absences")
}

func (m *Module) supprimerAbsence(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.AbsenceParID(ctx, donnees.AbsenceParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cette absence n'existe plus.")
		return
	}
	if !peutAbsence(c, x.MembreID) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut retirer l'absence de quelqu'un d'autre.")
		return
	}
	if err := m.a.Q.SupprimerAbsence(ctx, donnees.SupprimerAbsenceParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Publier(c, "taches", "")
	m.a.Flash(w, "Absence retirée")
	m.a.Rediriger(w, r, "/agenda/absences")
}
