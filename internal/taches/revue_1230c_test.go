// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Rappel de 23 h 55, serveur revenu à 0 h 03 : il part, une seule fois.
func TestRevueRappelAvantMinuit(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	demain := essai.Maintenant().AddDate(0, 0, 1)
	marie.Post("/taches", map[string]string{"titre": "Vannes", "repetition": "unique", "rappel": "23:55", "date_rappel": demain.Format(formatDate)})
	soir := time.Date(demain.Year(), demain.Month(), demain.Day(), 23, 55, 0, 0, demain.Location())
	m := &Module{a: a}
	for _, x := range []struct{ apres, veut int }{{-5, 0}, {8, 1}, {9, 1}, {60 * 24, 1}} {
		m.envoyerRappels(t.Context(), soir.Add(time.Duration(x.apres)*time.Minute))
		var n int
		_ = a.DB.QueryRow("SELECT count(*) FROM taches_rappels").Scan(&n)
		if n != x.veut {
			t.Errorf("%d min après : %d rappel, attendu %d", x.apres, n, x.veut)
		}
	}
}
