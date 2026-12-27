// SPDX-License-Identifier: GPL-3.0-or-later

package allergies

import "testing"

// « Sucre glace » n'est pas de la glace : pas d'alerte « lait ».
func TestSucreGlace(t *testing.T) {
	l := []Personne{Pour(lea, "lait", "")}
	if a := Chercher(l, "Meringues", "100 g de sucre glace"); len(a) != 0 {
		t.Errorf("sucre glace : %+v", a)
	}
	for _, x := range []string{"glace à la vanille", "sucre glace et beurre"} {
		if len(Chercher(l, "", x)) == 0 {
			t.Errorf("%s : pas d'alerte", x)
		}
	}
}
