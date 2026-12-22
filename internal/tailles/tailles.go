// SPDX-License-Identifier: GPL-3.0-or-later

// Package tailles : la taille des vêtements et la pointure de chacun, sous la
// main au magasin et pour un cadeau. Une page du socle (pas un module qu'on
// désactive), avec un lien depuis les courses et les cadeaux.
//
// Droits : toute la famille lit ; chacun écrit les siennes, un parent celles
// de tout le monde.
package tailles

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

const (
	courtMax = 20 // « 8 ans », « 38 »
	noteMax  = 120
	// aRevoir : un enfant grandit ; au-delà, la page demande de vérifier.
	aRevoir = 6 * 30 * 24 * time.Hour
)

// Module : les tailles.
type Module struct{ a *appli.App }

// Brancher ajoute la page.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /tailles", "", appli.Membre, m.page)
	a.Route("POST /tailles/{id}", "", appli.Membre, m.enregistrer)
	a.AjouterEcheances("", m.echeances)
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		return q.SupprimerTailles(ctx, donnees.SupprimerTaillesParams{MembreID: membre, FamilleID: famille})
	})
}

// Texte : « Haut 8 ans · Bas 8 ans · Chaussures 32 » (vide : rien de noté).
func Texte(t donnees.Taille) string {
	var l []string
	for _, x := range []struct{ nom, valeur string }{{"Haut", t.Haut}, {"Bas", t.Bas}, {"Chaussures", t.Chaussures}} {
		if x.valeur != "" {
			l = append(l, x.nom+" "+x.valeur)
		}
	}
	if t.Note != "" {
		l = append(l, t.Note)
	}
	return strings.Join(l, " · ")
}

// De : les tailles d'un membre, pour la page d'un cadeau (vide : rien, ou
// illisibles : le journal le dit).
func De(ctx context.Context, a *appli.App, c *appli.Contexte, membre int64) string {
	l, err := a.Q.TaillesFamille(ctx, c.Famille.ID)
	if err != nil {
		a.Journal.Warn("tailles illisibles", "erreur", err)
		return ""
	}
	for _, t := range l {
		if t.MembreID == membre {
			return Texte(t)
		}
	}
	return ""
}

// echeances : six mois après, une seule fois, « Revoir les tailles de Léa ».
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Q.TaillesFamille(ctx, f.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	membres, err := m.a.Q.MembresDeFamille(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	par := appli.MembresParID(membres)
	var out []appli.Echeance
	for _, t := range l {
		mb := par[t.MembreID]
		if mb == nil || mb.Role == appli.RoleParent || Texte(t) == "" {
			continue
		}
		q := time.Unix(t.ModifieLe, 0).Add(aRevoir).In(debut.Location())
		j := time.Date(q.Year(), q.Month(), q.Day(), 0, 0, 0, 0, debut.Location())
		if !j.Before(debut) && j.Before(fin) {
			out = append(out, appli.Echeance{Jour: j, Emoji: "👕", Titre: "Revoir les tailles de " + mb.Nom, URL: "/tailles", Parents: true})
		}
	}
	return out, nil
}

type fiche struct {
	Membre     donnees.Membre
	T          donnees.Taille
	Texte      string
	Le         string // « le 03/12 »
	Revoir     bool
	Modifiable bool
}

func peut(c *appli.Contexte, membre int64) bool { return c.EstParent() || c.Membre.ID == membre }

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	l, err := m.a.Q.TaillesFamille(ctx, c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	par := map[int64]donnees.Taille{}
	for _, t := range l {
		par[t.MembreID] = t
	}
	v := struct {
		Fiches            []fiche
		CourtMax, NoteMax int
	}{CourtMax: courtMax, NoteMax: noteMax}
	for _, mb := range membres {
		f := fiche{Membre: mb, T: par[mb.ID], Texte: Texte(par[mb.ID]), Modifiable: peut(c, mb.ID)}
		if f.Texte != "" {
			le := c.Heure(f.T.ModifieLe)
			f.Le = appli.DateCourte(le, c.Maintenant())
			f.Revoir = mb.Role != appli.RoleParent && c.Maintenant().Sub(le) > aRevoir
		}
		v.Fiches = append(v.Fiches, f)
	}
	m.a.Afficher(w, r, c, "tailles/liste", "Tailles", "", v)
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	mb := appli.MembresParID(membres)[id]
	if mb == nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce membre n'est plus dans la famille.")
		return
	}
	if !peut(c, id) {
		m.a.Echec(w, r, http.StatusForbidden, "Demandez à un parent, ou à "+mb.Nom+".")
		return
	}
	champ := func(nom string) string { return strings.Join(strings.Fields(r.PostFormValue(nom)), " ") }
	t := donnees.EnregistrerTaillesParams{MembreID: id, FamilleID: c.Famille.ID, Haut: champ("haut"), Bas: champ("bas"),
		Chaussures: champ("chaussures"), Note: champ("note"), ModifieLe: time.Now().Unix()}
	for _, s := range []string{t.Haut, t.Bas, t.Chaussures} {
		if utf8.RuneCountInString(s) > courtMax {
			m.a.Echec(w, r, http.StatusBadRequest, "Une taille : 20 caractères au plus. Le reste va dans la note.")
			return
		}
	}
	if utf8.RuneCountInString(t.Note) > noteMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Note trop longue (120 caractères).")
		return
	}
	if t.Haut+t.Bas+t.Chaussures+t.Note == "" {
		err = m.a.Q.SupprimerTailles(ctx, donnees.SupprimerTaillesParams{MembreID: id, FamilleID: c.Famille.ID})
	} else {
		err = m.a.Q.EnregistrerTailles(ctx, t)
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Tailles de "+mb.Nom+" notées ✓")
	m.a.Rediriger(w, r, "/tailles")
}
