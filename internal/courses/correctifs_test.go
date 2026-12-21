// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import "testing"

func TestDifference(t *testing.T) {
	for _, c := range []struct {
		a, b, d string
		ok      bool
	}{{"2", "3", "1", true}, {"500 g", "750 g", "250 g", true}, {"3", "2", "", true}, {"2", "1 kg", "", false}} {
		if d, ok := Difference(c.a, c.b); d != c.d || ok != c.ok {
			t.Errorf("%q → %q : %q %v", c.a, c.b, d, ok)
		}
	}
}

// Les mots du dictionnaire qui finissent par « s » sont reconnus.
func TestDevinerPluriels(t *testing.T) {
	for _, mot := range []string{"Chips", "Houmous"} {
		if r, _ := Deviner(mot); r == "autre" {
			t.Errorf("%s : rayon inconnu", mot)
		}
	}
}
