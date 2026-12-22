// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"context"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// programme : les repas prévus, pour la page de la baby-sitter. Le repas du
// midi n'est plus montré après 15 h.
func (m *Module) programme(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]appli.LigneProgramme, error) {
	repas, err := m.a.Q.RepasPeriode(ctx, donnees.RepasPeriodeParams{FamilleID: c.Famille.ID, Du: repetition.CleJour(debut), Au: repetition.CleJour(fin)})
	if err != nil {
		return nil, err
	}
	var out []appli.LigneProgramme
	for _, r := range repas {
		j, err := time.ParseInLocation("2006-01-02", r.Jour, c.Lieu)
		if err != nil {
			continue
		}
		l, heure, limite := appli.LigneProgramme{Emoji: "🍽️", Texte: "Déjeuner : " + r.Nom}, 12, 15
		if r.Moment != "midi" {
			l.Texte, heure, limite = "Dîner : "+r.Nom, 19, 24
		}
		a := func(h int) time.Time { return time.Date(j.Year(), j.Month(), j.Day(), h, 0, 0, 0, c.Lieu) }
		if l.Quand = a(heure); l.Quand.Before(fin) && a(limite).After(debut) {
			out = append(out, l)
		}
	}
	return out, nil
}
