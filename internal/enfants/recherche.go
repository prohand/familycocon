// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"context"
	"strconv"

	"familycocon/internal/appli"
	"familycocon/internal/texte"
)

// chercher : recherche globale (missions et récompenses en cours). Comme
// dans l'espace enfants : un parent voit les missions de tous les enfants,
// un enfant seulement les siennes ; les récompenses sont à tous. Les listes
// sont courtes : le tri se fait ici.
func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	parent := c.EstParent()
	missions, err := m.a.Q.MissionsActives(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	var noms map[int64]string // prénom de chaque enfant (pour un parent)
	if parent {
		membres, err := m.a.Membres(ctx, c)
		if err != nil {
			return nil, err
		}
		noms = make(map[int64]string, len(membres))
		for _, mb := range membres {
			noms[mb.ID] = mb.Nom
		}
	}
	var out []appli.Resultat
	for _, mi := range missions {
		if (!parent && mi.EnfantID != c.Membre.ID) || !texte.Contient(mi.Titre, q) {
			continue
		}
		r := appli.Resultat{Emoji: mi.Emoji, Titre: mi.Titre, Detail: "Mission · " + appli.Pluriel(mi.Etoiles, "étoile", "étoiles"), URL: "/enfants"}
		if parent {
			r.Detail += " · " + noms[mi.EnfantID]
			r.URL = "/enfants/missions/" + strconv.FormatInt(mi.ID, 10)
		}
		out = append(out, r)
	}
	recompenses, err := m.a.Q.RecompensesActives(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	for _, re := range recompenses {
		if !texte.Contient(re.Titre, q) {
			continue
		}
		r := appli.Resultat{Emoji: re.Emoji, Titre: re.Titre, Detail: "Récompense · " + appli.Pluriel(re.Prix, "étoile", "étoiles"), URL: "/enfants"}
		if parent {
			r.URL = "/enfants/recompenses/" + strconv.FormatInt(re.ID, 10)
		}
		out = append(out, r)
	}
	return out, nil
}
