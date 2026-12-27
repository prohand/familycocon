// SPDX-License-Identifier: GPL-3.0-or-later

package repetition

import "testing"

// Une règle partie avant 2024 tombe le bon jour (elle avait un jour de retard).
func TestDepartAvant2024(t *testing.T) {
	r := Lire("tous:10j:2023-12-20")
	for prevu, suivant := range map[string]string{
		"2023-12-20": "2023-12-30",
		"2023-12-30": "2024-01-09",
		"2026-12-24": "2027-01-03", // 110 fois 10 jours après le départ
	} {
		j := jourTest(t, prevu)
		if d, ok := r.Debut(j); !ok || CleJour(d) != prevu {
			t.Errorf("le %s : prévu le %s, %v", prevu, CleJour(d), ok)
		}
		if s := CleJour(r.Suivant(j)); s != suivant {
			t.Errorf("après le %s : %s, attendu %s", prevu, s, suivant)
		}
	}
	// Tour de rôle : un rang de plus chaque jour, 2023 compris.
	jour := Regle{Type: Jour}
	if a, b := jour.Numero(jourTest(t, "2023-12-30")), jour.Numero(jourTest(t, "2024-01-01")); b-a != 2 {
		t.Errorf("rangs %d et %d", a, b)
	}
}
