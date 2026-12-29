// SPDX-License-Identifier: GPL-3.0-or-later

package allergies

import (
	"testing"

	"familycocon/internal/donnees"
)

// Un aliment hors de la liste est montré comme il est écrit.
func TestNomEcrit(t *testing.T) {
	for texte, veut := range map[string]string{"Maïs, pêche et épinards": "maïs, pêche, épinards", "cassis": "cassis", "bœuf haché": "bœuf haché",
		"pêche, Pêches": "pêche", "arachides, kiwi": "arachide, kiwi"} {
		p := Pour(donnees.Membre{Nom: "Léa"}, texte, "")
		if p.Noms() != veut {
			t.Errorf("%q : %q", texte, p.Noms())
		}
	}
	if l := Chercher([]Personne{Pour(donnees.Membre{Nom: "Léa"}, "maïs", "")}, "Salade", "Maïs doux"); len(l) != 1 || l[0].Quoi != "maïs" {
		t.Errorf("alerte : %+v", l)
	}
}
