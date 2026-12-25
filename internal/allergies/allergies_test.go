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
		// Champ : tous les séparateurs, les précisions, les vraies négations.
		{"Arachides - kiwi", "", "arachide, kiwi"},
		{"Arachides. Kiwi", "", "arachide, kiwi"},
		{"Kiwi ou lait", "", "kiwi, lait"},
		{"Kiwi & lait", "", "kiwi, lait"},
		{"Kiwi ET lait", "", "kiwi, lait"},
		{"petits-suisses", "", "lait"},
		{"noix de St. Jacques", "", "mollusques"},
		{"kiwi (choc anaphylactique)", "", "kiwi"},
		{"allergie sévère au kiwi", "", "kiwi"},
		{"très allergique au kiwi", "", "kiwi"},
		{"kiwi cru", "", "kiwi"},
		{"pas de kiwi", "", "kiwi"},
		{"1. kiwi 2. lait", "", "kiwi, lait"},
		{"fruits secs", "", "fruits à coque"},
		{"lait et beurre de cacahuète", "", "lait, arachide"},
		{"lait (sauf fromage), kiwi", "", "lait, kiwi"},
		{"Aucune", "", ""},
		{"Pas d'allergie connue", "", ""},
		{"plus allergique aux œufs, lait", "", "lait"},
		{"lait mais pas le beurre, arachide", "", "lait, arachide"},
		{"Cœliaque", "", "gluten"},
		// Santé : listes, exceptions, négations.
		{"", "Allergies :\n- arachide\n- œuf", "arachide, œuf"},
		{"", "Allergies\narachide\n\nœufs et crème\nTraitement : sirop de noisette", "arachide, œuf, lait"},
		{"", "Allergies : arachide\nœuf", "arachide, œuf"},
		{"", "Allergies. Arachide", "arachide"},
		{"", "Allergies :\n- arachide : choc\nLait : boutons\n- soja", "arachide, lait, soja"},
		{"", "Allergique au lait ; œufs", "lait, œuf"},
		{"", "Allergique aux crevettes et aux noisettes", "crustacés, fruits à coque"},
		{"", "Allergique au lait de vache : lui donner du lait d'amande", "lait"},
		{"", "Allergique au lait : lui donner du lait de soja", "lait"},
		{"", "Allergies : ne jamais donner d'arachides", "arachide"},
		{"", "Allergique au lait de vache et au lait de soja", "soja, lait"},
		{"", "Allergique au lait et au beurre de cacahuète", "arachide, lait"},
		{"", "Allergique aux noix et à la noix de coco", "fruits à coque"},
		{"", "Allergique aux noix de coco", ""},
		{"", "Pas d'allergie sauf aux arachides", "arachide"},
		{"", "Pas d'allergie (sauf arachide)", "arachide"},
		{"", "Allergique au lait (pas d'allergie aux œufs)", "lait"},
		{"", "Allergique au lait (pas aux œufs), arachide", "lait, arachide"},
		{"", "Allergique au lait et pas aux œufs", "lait"},
		{"", "Allergique au lait, pas aux œufs (cuits), arachide", "lait, arachide"},
		{"", "Allergique au lait,\narachide", "lait, arachide"},
		{"", "Allergique : gonfle quand elle mange des noix", "fruits à coque"},
		{"", "Allergique au lait, ne supporte pas les œufs", "lait, œuf"},
		{"", "Allergique au lait mais tolère le beurre cuit", "lait"},
		{"", "Pas d'allergie, boit du lait, mange des œufs", ""},
		{"", "Plus allergique aux œufs", ""},
		{"", "Allergie au pollen, crème pour l'eczéma", ""},
		{"", "Allergique aux arachides, boit du lait le soir", "arachide"},
		{"", "Maladie cœliaque", "gluten"},
		{"", "APLV", "lait"},
		{"", "Pas cœliaque", ""},
		{"", "Aime le lait et les œufs", ""},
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
		// Accents décomposés (copiés d'un Mac ou de certains sites).
		{"gluten", "Pain", "500 g de ble\u0301", "500 g de ble\u0301"},
		{"lait", "Tarte", "cre\u0300me*", "cre\u0300me*"},
		{"gluten", "Tarte", "farine sans gluten ou farine de blé", "farine sans gluten ou farine de blé"},
		{"kiwi (choc anaphylactique)", "Salade", "1 kiwi", "1 kiwi"},
		{"fruits secs", "Salade", "100 g d'amandes", "100 g d'amandes"},
		{"fruits à coque", "Salade", "fruits secs", "fruits secs"},
		{"mollusques", "Salade", "pétoncles", "pétoncles"},
		{"arachide", "Salade", "cacahouettes", "cacahouettes"},
		{"gluten", "Soupe", "vermicelles de riz", ""},
		{"gluten", "Porridge", "lait d'avoine", "lait d'avoine"},
		{"poisson", "Goûter", "2 barres de céréales\nbarquette de fraises", ""},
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

// Aliments courants : chacun réveille son allergie.
func TestAlimentsCourants(t *testing.T) {
	for champ, plats := range map[string][]string{
		"poisson": {"Daurade au four", "Soles meunières", "Merlan", "Bar grillé", "Sushis", "Haddock"},
		"lait":    {"Gorgonzola", "Gouda", "Skyr", "Munster", "Tomme de Savoie", "Panna cotta"},
		"gluten":  {"Vermicelles", "Linguine", "Cookies", "Burger", "Naans", "Sandwichs", "Éclairs"},
		"œuf":     {"Macarons", "Crème brûlée", "Soufflé"},
	} {
		for _, plat := range plats {
			if len(Chercher([]Personne{Pour(lea, champ, "")}, plat, "")) == 0 {
				t.Errorf("%s : rien pour « %s »", champ, plat)
			}
		}
	}
}
