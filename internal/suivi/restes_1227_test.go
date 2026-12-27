// SPDX-License-Identifier: GPL-3.0-or-later

package suivi

import (
	"fmt"
	"testing"

	"familycocon/internal/donnees"
)

// Deux pleins au même kilométrage. Le même jour : un seul arrêt, ses litres
// vont ensemble. Un autre jour : le compteur n'a pas été relevé, les litres
// comptent pour le plein suivant.
func TestPleinsMemeKilometrage(t *testing.T) {
	calculer := func(l ...donnees.PleinsPeriodeObjetRow) string {
		s := ""
		for i := range l {
			l[i].ID = int64(i + 1)
			if l[i].Libelle == "" {
				l[i].Libelle = "Plein"
			}
		}
		for _, x := range consommations(l) {
			s += fmt.Sprintf("%d:%s ", x.id, virgule(x.l100, 1))
		}
		return s
	}
	type p = donnees.PleinsPeriodeObjetRow
	for nom, x := range map[string]struct{ recu, attendu string }{
		"même arrêt": {calculer(p{Jour: "2026-01-01", Km: 1000, Litres: 4000}, p{Jour: "2026-01-10", Km: 2000, Litres: 5000},
			p{Jour: "2026-01-10", Km: 2000, Litres: 1000}, p{Jour: "2026-01-20", Km: 3000, Litres: 6000}), "3:6,0 4:6,0 "},
		"deux premiers": {calculer(p{Jour: "2026-01-01", Km: 1000, Litres: 4000}, p{Jour: "2026-01-01", Km: 1000, Litres: 1000},
			p{Jour: "2026-01-10", Km: 2000, Litres: 6000}), "3:6,0 "},
		"compteur pas relevé": {calculer(p{Jour: "2026-01-01", Km: 1000, Litres: 4000}, p{Jour: "2026-01-10", Km: 1000, Litres: 3000},
			p{Jour: "2026-01-20", Km: 2000, Litres: 3000}), "3:6,0 "},
		"plein puis partiel": {calculer(p{Jour: "2026-01-01", Km: 1000, Litres: 4000}, p{Jour: "2026-01-10", Km: 2000, Litres: 6000},
			p{Jour: "2026-01-10", Km: 2000, Litres: 1000, Libelle: "Plein partiel"}, p{Jour: "2026-01-20", Km: 3000, Litres: 5000}), "2:6,0 4:6,0 "},
	} {
		if x.recu != x.attendu {
			t.Errorf("%s : %q, %q attendu", nom, x.recu, x.attendu)
		}
	}
}
