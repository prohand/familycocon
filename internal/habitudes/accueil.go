// SPDX-License-Identifier: GPL-3.0-or-later

package habitudes

import (
	"context"
	"html/template"
	"strconv"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Hors de la page : le bloc de l'accueil et la recherche globale.

// ligneAccueil : une habitude à cocher sur l'accueil.
type ligneAccueil struct {
	donnees.Habitude
	Auj    string // le jour montré, renvoyé par le bouton
	Nombre int64  // fois faites aujourd'hui
	Faite  bool
}

// blocAccueil : mes habitudes prévues aujourd'hui, pas encore faites (cinq au
// plus, comme les tâches). Celles des enfants restent sur la page.
func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	l, err := m.duJour(ctx, c)
	if err != nil {
		return "", err
	}
	auj := c.Maintenant()
	var v []ligneAccueil
	for _, h := range l {
		if _, prevue := repetition.Lire(h.Repetition).Occurrence(auj); !prevue || len(v) == 5 {
			continue
		}
		if h.Fait < h.Cible {
			v = append(v, ligneAccueil{Habitude: donnees.Habitude{ID: h.ID, FamilleID: h.FamilleID, MembreID: h.MembreID, Nom: h.Nom, Emoji: h.Emoji,
				Repetition: h.Repetition, Cible: h.Cible}, Auj: repetition.CleJour(auj), Nombre: h.Fait})
		}
	}
	if len(v) == 0 {
		return "", nil
	}
	return m.a.RendreBloc("habitudes/liste", "accueil-habitudes", c, v)
}

// chercher : recherche globale (les siennes ; celles des enfants aussi pour
// un parent).
func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherHabitudes(ctx, donnees.ChercherHabitudesParams{FamilleID: c.Famille.ID, Motif: q, MembreID: c.Membre.ID, Parent: parent(c)})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, h := range l {
		x := appli.Resultat{Emoji: h.Emoji, Titre: h.Nom, URL: "/habitudes/" + strconv.FormatInt(h.ID, 10)}
		if h.MembreID != c.Membre.ID {
			x.Detail = h.Prenom
		}
		out = append(out, x)
	}
	return out, nil
}
