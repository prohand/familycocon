// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"strings"
	"testing"
)

// pageRecette : une page de site avec ce bloc JSON-LD.
func pageRecette(tete, bloc string) []byte {
	return []byte(`<html><head>` + tete + `<script type="application/ld+json">` + bloc + `</script></head></html>`)
}

// Un caractère coupé ailleurs dans la page (description, publicité) ne change
// pas les accents de la recette ; une vieille page en Windows-1252 garde ses
// « œ » et ses « ’ » (« œufs » devenait « ufs » : plus d'alerte d'allergie).
func TestImportAccents(t *testing.T) {
	const bloc = `{"@type":"Recipe","name":"Crêpes légères","recipeIngredient":["3 œufs","1 pincée de sel"],"recipeInstructions":"Mélanger l’œuf."}`
	vieux := strings.NewReplacer("œ", "\x9c", "’", "\x92", "ê", "\xea", "é", "\xe9", "è", "\xe8").Replace(bloc)
	for nom, page := range map[string][]byte{
		"UTF-8, description coupée": pageRecette("<meta name=\"description\" content=\"La p\xc3\">", bloc),
		"Windows-1252":              pageRecette("", vieux),
	} {
		rec, err := lireRecette(page, "https://exemple.fr/r")
		if err != nil {
			t.Fatalf("%s : %v", nom, err)
		}
		if rec.Nom != "Crêpes légères" || rec.Ingredients != "3 œufs\n1 pincée de sel" || rec.Preparation != "1. Mélanger l’œuf." {
			t.Errorf("%s : %q / %q / %q", nom, rec.Nom, rec.Ingredients, rec.Preparation)
		}
	}
}

// Étapes : une liste « itemListElement » vide à côté du texte ne le fait plus
// disparaître ; des paragraphes écrits « &lt;p&gt; » restent des étapes.
func TestImportEtapes(t *testing.T) {
	for nom, etapes := range map[string]string{
		"liste vide":        `[{"@type":"HowToStep","text":"Mélanger.","itemListElement":[]},{"@type":"HowToStep","text":"Cuire.","itemListElement":[]}]`,
		"balises échappées": `"&lt;p&gt;Mélanger.&lt;/p&gt;&lt;p&gt;Cuire.&lt;/p&gt;"`,
	} {
		rec, err := lireRecette(pageRecette("", `{"@type":"Recipe","name":"Gâteau","recipeIngredient":["3 oeufs"],"recipeInstructions":`+etapes+`}`), "https://exemple.fr/r")
		if err != nil {
			t.Fatal(err)
		}
		if rec.Preparation != "1. Mélanger.\n2. Cuire." {
			t.Errorf("%s : %q", nom, rec.Preparation)
		}
	}
}

// « 1⁄2 » avec la barre des fractions (« &frasl; ») est une quantité.
func TestImportBarreDeFraction(t *testing.T) {
	if s, _ := ingredient(propre("1&frasl;2 oignon", 300)); s != "1/2 oignon" {
		t.Errorf("%q", s)
	}
}
