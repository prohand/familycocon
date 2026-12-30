// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import "testing"

// Moins de personnes : jamais plus d'un ingrédient que dans la recette.
func TestRevue1230PetitesQuantites(t *testing.T) {
	for _, c := range []struct {
		ligne    string
		de, pour int64
		veut     string
	}{
		{"1/4 de chou rouge", 8, 4, "1/4 de chou rouge"},
		{"1/4 de cuillère à café de piment", 6, 4, "1/4 de cuillère à café de piment"},
		{"0,1 g de safran", 6, 4, "0,07 g de safran"},
		{"0,5 g de safran", 6, 4, "0,33 g de safran"},
		{"1/8 de chou", 8, 4, "1/8 de chou"},
		{"1/2 citron", 4, 2, "1/4 citron"},
	} {
		if s := adapterLigne(c.ligne, c.de, c.pour); s != c.veut {
			t.Errorf("%q pour %d → pour %d : %q", c.ligne, c.de, c.pour, s)
		}
	}
}
