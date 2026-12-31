// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"strings"
	"testing"
)

// La description de la recette, coupée au milieu d'un « é » par le site, est
// dans le même bloc que les ingrédients : ils gardent leurs accents.
func TestRecetteAccentCoupeDansLeBloc(t *testing.T) {
	page := `<script type="application/ld+json">{"@type":"Recipe","name":"Gâteau","description":"Un délicieux g` + "\xc3" +
		`","recipeIngredient":["3 œufs","20 cl de crème"],"recipeInstructions":"Mélanger."}</script>`
	rec, err := lireRecette([]byte(page), "https://exemple.fr/")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Nom != "Gâteau" || !strings.HasPrefix(rec.Ingredients, "3 œufs\n20 cl de crème") {
		t.Errorf("%q : %q, attendu « 3 œufs », « 20 cl de crème »", rec.Nom, rec.Ingredients)
	}
}
