// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import "testing"

// « 3 x lait » : trois laits, pas trois « X lait ».
func TestRevue1230Fois(t *testing.T) {
	for _, c := range []struct{ saisie, nom, qte string }{
		{"3 x lait", "Lait", "3"}, {"3x lait", "Lait", "3"}, {"lait x 3", "Lait", "3"}, {"Lait X3", "Lait", "3"}, {"Xylitol", "Xylitol", ""}, {"3 x", "X", "3"},
	} {
		if nom, qte := Analyser(c.saisie); nom != c.nom || qte != c.qte {
			t.Errorf("%q → nom %q, quantité %q", c.saisie, nom, qte)
		}
	}
}
