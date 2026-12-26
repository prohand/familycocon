// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"runtime"
	"strings"
	"testing"
)

// Un bloc JSON énorme prenait plus que la mémoire du conteneur : sauté, et
// la vraie recette plus loin dans la page est lue quand même.
func TestRecettePiegee(t *testing.T) {
	const vraie = `<script type="application/ld+json">{"@type":"Recipe","name":"Soupe","recipeIngredient":["1 poireau"]}</script>`
	piege := `<script type="application/ld+json">[` + strings.Repeat(`{"a":0},`, 3<<20/8) + "0]</script>"
	var avant, apres runtime.MemStats
	runtime.ReadMemStats(&avant)
	rec, err := lireRecette([]byte(piege+vraie), "https://exemple.fr/")
	runtime.ReadMemStats(&apres)
	if err != nil || rec.Nom != "Soupe" {
		t.Fatalf("recette : %v, %v", rec, err)
	}
	if mo := (apres.TotalAlloc - avant.TotalAlloc) >> 20; mo > 30 {
		t.Errorf("%d Mo de mémoire demandés", mo)
	}
}
