// SPDX-License-Identifier: GPL-3.0-or-later

package habitudes

import (
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// « Le lundi », réussie depuis plus longtemps que ce qui est lu : « ou plus »
// chaque jour de la semaine, pas seulement le lundi.
func TestOuPlusCertainsJours(t *testing.T) {
	lundi := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	jours := map[string]int64{}
	for i := -7; i < 900; i++ {
		jours[repetition.CleJour(lundi.AddDate(0, 0, -i))] = 1
	}
	for i := range 7 {
		j := lundi.AddDate(0, 0, i)
		h := donnees.Habitude{Repetition: "jours:1", Cible: 1, CreeLe: 1}
		if l := calculer(h, passe{jours: jours}, j, time.UTC); !l.EtPlus || l.Serie < 57 {
			t.Errorf("%s, ancienne : %d, %v", j.Weekday(), l.Serie, l.EtPlus)
		}
		// Créée il y a 10 semaines : la série est exacte.
		h.CreeLe = lundi.AddDate(0, 0, -70).Unix()
		recents := map[string]int64{}
		for k, n := range jours {
			if k >= repetition.CleJour(lundi.AddDate(0, 0, -70)) {
				recents[k] = n
			}
		}
		if l := calculer(h, passe{jours: recents}, j, time.UTC); l.EtPlus || l.Serie != 11 {
			t.Errorf("%s, récente : %d, %v", j.Weekday(), l.Serie, l.EtPlus)
		}
	}
}
