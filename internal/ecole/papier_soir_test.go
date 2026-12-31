// SPDX-License-Identifier: GPL-3.0-or-later

package ecole

import (
	"testing"
	"time"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Un papier pour demain, noté après le rappel de 18 h : il est rappelé ce soir,
// qu'un autre papier attende déjà ou non.
func TestPapierNoteApres18h(t *testing.T) {
	for _, autre := range []bool{false, true} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		lea := essai.Enfant(t, srv, marie, "Léa")
		ctx, auj := t.Context(), essai.Maintenant()
		cle := func(j int) string { return repetition.CleJour(auj.AddDate(0, 0, j)) }
		m := &Module{a: a}
		lea.Get("/ecole/papiers")
		if autre {
			lea.Post("/ecole/papiers", map[string]string{"enfant": "2", "quoi": "Photo", "jour": cle(2)})
		}
		m.rappelerPapiers(ctx, time.Date(auj.Year(), auj.Month(), auj.Day(), 18, 0, 0, 0, auj.Location()))
		if code, _ := lea.Post("/ecole/papiers", map[string]string{"enfant": "2", "quoi": "Autorisation", "jour": cle(1)}); code != 200 {
			t.Fatal(code)
		}
		// soirDe : nil quand le rappel de ce soir est déjà noté comme parti.
		c, err := m.soirDe(ctx, 1, "papiers-ecole:", time.Date(auj.Year(), auj.Month(), auj.Day(), 18, 31, 0, 0, auj.Location()))
		if err != nil || c == nil {
			t.Errorf("autre papier en attente : %v ; aucun rappel ce soir pour l'autorisation de demain (%v)", autre, err)
		}
	}
}
