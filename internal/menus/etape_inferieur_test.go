// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"strings"
	"testing"
)

// « < 100 °C puis > 40 °C » n'est pas une balise : la consigne reste entière.
func TestEtapeAvecPlusPetitQue(t *testing.T) {
	page := `<script type="application/ld+json">{"@type":"Recipe","name":"Yaourt","recipeIngredient":["lait"],
"recipeInstructions":["Garder le lait à < 100 °C puis > 40 °C.","Mettre <b>vite</b> au <!-- pub --> frais"]}</script>`
	r, err := lireRecette([]byte(page), "https://exemple.fr/yaourt")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"à < 100 °C puis > 40 °C.", "Mettre vite au frais"} {
		if !strings.Contains(r.Preparation, x) {
			t.Errorf("« %s » absent de %q", x, r.Preparation)
		}
	}
}
