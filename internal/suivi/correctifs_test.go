// SPDX-License-Identifier: GPL-3.0-or-later

package suivi

import (
	"testing"
	"time"

	"familycocon/internal/donnees"
)

// Après un plein partiel, on ne sait pas ce qu'il restait : le premier plein
// complet sert de départ, pas le partiel.
func TestConsommationPartielEnPremier(t *testing.T) {
	l := consommations([]donnees.PleinsPeriodeObjetRow{
		{ID: 1, Jour: "2026-01-01", Km: 1000, Litres: 1000, Libelle: "Plein partiel"},
		{ID: 2, Jour: "2026-01-10", Km: 1100, Litres: 4000},
		{ID: 3, Jour: "2026-01-20", Km: 1600, Litres: 3000},
	})
	if len(l) != 1 {
		t.Fatalf("%d consommations (attendu 1) : %+v", len(l), l)
	}
}

func TestLireKm(t *testing.T) {
	for s, v := range map[string]int64{"45 000": 45000, "45\u202f000 km": 45000, "": 0, "85000KM": 85000} {
		if km, ok := LireKm(s); !ok || km != v {
			t.Errorf("%q : %d %v", s, km, ok)
		}
	}
	for _, s := range []string{"-3", "9000000", "abc"} {
		if _, ok := LireKm(s); ok {
			t.Errorf("%q accepté", s)
		}
	}
}

// La période d'avant s'arrête au même jour du mois.
func TestPeriodeAvantMemeJour(t *testing.T) {
	auj := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	debut, fin, cle, _ := periode(Periode3Mois, "", "", auj, "")
	d, f, _, ok := avant(cle, debut, fin)
	if !ok || d.Format("2006-01-02") != "2026-07-01" || f.Format("2006-01-02") != "2026-09-21" {
		t.Fatalf("avant : %v → %v", d, f)
	}
}
