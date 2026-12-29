// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Recette renommée alors que le plat est déjà prévu : le repas garde sa
// préparation, son alerte d'allergie, et l'ancienne recette ne revient pas.
func TestRevueRecetteRenommeeRepasPrevu(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO allergies (membre_id, famille_id, texte) VALUES (1, 1, 'noisettes')"); err != nil {
		t.Fatal(err)
	}
	jour := jourAVenir()
	marie.Get("/menus/recettes/nouvelle")
	marie.Post("/menus/recettes", map[string]string{"nom": "Fondant", "ingredients": "200 g de chocolat",
		"preparation": "1. Cuire doucement.\n" + titreEntiers + "\n- 200 g de chocolat avec des noisettes"})
	marie.Post("/menus/recettes/prevoir", map[string]string{"cle": "fondant", "jour": jour, "moment": "soir"})
	_, p := marie.Get("/menus/" + jour + "/soir")
	if !strings.Contains(p, "Cuire doucement") || !strings.Contains(p, "llergie") {
		t.Fatal("départ : préparation et alerte attendues")
	}
	marie.Post("/menus/recettes/modifier", map[string]string{"cle": "fondant", "nom": "Fondant de Mamie", "ingredients": "200 g de chocolat",
		"preparation": "1. Cuire doucement.\n" + titreEntiers + "\n- 200 g de chocolat avec des noisettes"})
	_, p = marie.Get("/menus/" + jour + "/soir")
	if !strings.Contains(p, "Cuire doucement") {
		t.Error("préparation perdue sur le repas prévu")
	}
	if !strings.Contains(p, "llergie") {
		t.Error("alerte d'allergie perdue sur le repas prévu")
	}
	if !strings.Contains(p, "Fondant de Mamie") {
		t.Error("nouveau nom absent du repas prévu")
	}
}
