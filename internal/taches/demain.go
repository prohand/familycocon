// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"context"
	"time"

	"familycocon/internal/appli"
)

// demain : résumé du soir : ce que ce membre a à faire ce jour-là (ses tâches
// et celles de tout le monde, pas celles des autres). Les mêmes que dans
// l'agenda : celles qui ont un jour précis.
func (m *Module) demain(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]string, error) {
	l, err := m.calendrier(ctx, c, debut, fin)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range l {
		if e.Faite || (e.Membre != nil && e.Membre.ID != c.Membre.ID) || (e.PourParents && !c.EstParent()) {
			continue
		}
		out = append(out, "✅ "+e.Titre)
	}
	return out, nil
}
