// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"familycocon/internal/allergies"
	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// « Pas mangé depuis longtemps » : des idées tirées des recettes de la
// famille, les préférées (❤️) d'abord. Et les alertes d'allergie des plats.

const (
	ideesVues  = 6
	ideesJours = 21 // pas prévu depuis trois semaines au moins
)

// idee : un plat à refaire.
type idee struct {
	donnees.Recette
	Depuis string // « il y a 5 semaines », « jamais prévu »
	Alerte string // « Léa : arachide »
}

// ilYA : 35 jours → « il y a 5 semaines ».
func ilYA(jours int) string {
	switch {
	case jours >= 730:
		return "il y a plus de 2 ans"
	case jours >= 60:
		return "il y a " + appli.Pluriel(jours/30, "mois", "mois")
	case jours >= 14:
		return "il y a " + appli.Pluriel(jours/7, "semaine", "semaines")
	}
	return "il y a " + appli.Pluriel(jours, "jour", "jours")
}

// idees : les plats pas prévus depuis trois semaines, ni à venir. Les
// préférés d'abord, puis les plus anciens.
func (m *Module) idees(ctx context.Context, c *appli.Contexte, personnes []allergies.Personne) ([]idee, error) {
	recettes, err := m.a.Q.ToutesRecettes(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	repas, err := m.a.Q.DerniersRepas(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	dernier := map[string]string{}
	for _, x := range repas {
		if k := courses.Cle(x.Nom); x.Jour > dernier[k] {
			dernier[k] = x.Jour
		}
	}
	maintenant := c.Maintenant()
	auj, _ := time.Parse("2006-01-02", repetition.CleJour(maintenant))
	limite := repetition.CleJour(maintenant.AddDate(0, 0, -ideesJours))
	type candidat struct {
		donnees.Recette
		jour string // vide : jamais prévu
	}
	var l []candidat
	for _, x := range recettes {
		jour := dernier[x.Cle]
		if jour > limite || jour == "" && x.Favori == 0 {
			continue // mangé il y a peu, déjà prévu, ou recette jamais essayée
		}
		l = append(l, candidat{x, jour})
	}
	slices.SortStableFunc(l, func(a, b candidat) int {
		if a.Favori != b.Favori {
			return int(b.Favori - a.Favori)
		}
		return strings.Compare(a.jour, b.jour)
	})
	var out []idee
	for _, x := range l[:min(len(l), ideesVues)] {
		y := idee{Recette: x.Recette, Depuis: "jamais prévu", Alerte: allergies.Texte(allergies.Chercher(personnes, x.Nom, avecEntiers(x.Ingredients, x.Preparation)))}
		if j, err := time.Parse("2006-01-02", x.jour); err == nil {
			y.Depuis = ilYA(int(auj.Sub(j).Hours() / 24))
		}
		out = append(out, y)
	}
	return out, nil
}

// allergiques : les membres à protéger (aucun si la fiche est illisible : le
// journal le dit, les menus s'affichent quand même).
func (m *Module) allergiques(ctx context.Context, c *appli.Contexte) []allergies.Personne {
	l, err := allergies.Famille(ctx, m.a, c)
	if err != nil {
		m.a.Journal.Error("menus : allergies illisibles", "erreur", err)
	}
	return l
}

// preferer : « ❤️ » sur une recette, pour toute la famille.
func (m *Module) preferer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	cle, favori := r.PostFormValue("cle"), int64(0)
	if r.PostFormValue("favori") == "1" {
		favori = 1
	}
	n, err := m.a.Q.PrefererRecette(r.Context(), donnees.PrefererRecetteParams{Favori: favori, FamilleID: c.Famille.ID, Cle: cle})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n == 0 {
		m.a.Echec(w, r, http.StatusNotFound, "Recette introuvable.")
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Rediriger(w, r, adresseRecette(cle))
}
