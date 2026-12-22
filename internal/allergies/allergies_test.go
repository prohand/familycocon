// SPDX-License-Identifier: GPL-3.0-or-later

package allergies

import (
	"testing"

	"familycocon/internal/donnees"
)

var lea = donnees.Membre{ID: 2, Nom: "Léa"}

func TestPour(t *testing.T) {
	for _, x := range []struct{ champ, sante, attendu string }{
		{"Arachides, kiwi et lait", "", "arachide, kiwi, lait"},
		{"allergie aux cacahuètes", "", "arachide"},
		{"noix de coco", "", "noix de coco"},
		{"fruits à coque (noix, amandes)", "", "fruits à coque"},
		{"lactose", "", "lait"},
		{"Fruits de mer", "", "crustacés, mollusques"},
		{"", "Allergique aux arachides. Asthme : Ventoline", "arachide"},
		{"", "Allergique aux œufs, arachides", "œuf, arachide"},
		{"", "Pas d'allergie connue. Boit du lait le soir", ""},
		{"", "Pas d'allergie aux médicaments, allergique au sésame", "sésame"},
		{"", "N'est plus allergique au lait", ""},
		{"", "Aime le poisson\nIntolérance au gluten", "gluten"},
		{"lait", "allergie au lait", "lait"},
		{"", "", ""},
		{" , ; et ", "", ""},
	} {
		if s := Pour(lea, x.champ, x.sante).Noms(); s != x.attendu {
			t.Errorf("%q + %q : %q, attendu %q", x.champ, x.sante, s, x.attendu)
		}
	}
}

func TestChercher(t *testing.T) {
	for _, x := range []struct{ champ, plat, ingredients, attendu string }{
		{"arachide", "Poulet satay", "500 g de poulet\n2 c. à soupe de beurre de cacahuètes", "2 c. à soupe de beurre de cacahuètes"},
		{"arachide", "Poulet", "huile d'arachide", "huile d'arachide"},
		{"lait", "Curry", "40 cl de lait de coco\nbeurre de cacahuète", ""},
		{"lait", "Curry", "lait de coco\n20 cl de crème fraîche", "20 cl de crème fraîche"},
		{"lait", "Gratin dauphinois", "", "Gratin dauphinois"},
		{"gluten", "Pâtes au beurre", "500 g de pâtes sans gluten\nbeurre", ""},
		{"gluten", "Pâtes au beurre", "500 g de pâtes sans gluten\n2 biscuits", "2 biscuits"},
		{"gluten", "Pâtes au beurre", "beurre", "Pâtes au beurre"},
		{"gluten", "Galettes", "farine de sarrasin\neau", ""},
		{"oeuf", "Crêpes", "3 œufs", "3 œufs"},
		{"noix", "Tarte", "1 noix de coco\nnoix de muscade", ""},
		{"noix", "Salade", "Noix concassées", "Noix concassées"},
		{"kiwi", "Salade de fruits", "3 kiwis", "3 kiwis"},
		{"poisson", "Pizza", "anchois", "anchois"},
		{"", "Crêpes", "3 œufs", ""},
	} {
		var l []Personne
		if p := Pour(lea, x.champ, ""); len(p.termes) > 0 {
			l = append(l, p)
		}
		dans := ""
		if a := Chercher(l, x.plat, x.ingredients); len(a) > 0 {
			dans = a[0].Dans
		}
		if dans != x.attendu {
			t.Errorf("%s, %s (%q) : %q, attendu %q", x.champ, x.plat, x.ingredients, dans, x.attendu)
		}
	}
	if s := Texte([]Alerte{{"Léa", "arachide", ""}, {"Léa", "lait", ""}, {"Tom", "œuf", ""}}); s != "Léa : arachide, lait ; Tom : œuf" {
		t.Error(s)
	}
}
