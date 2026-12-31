// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"testing"

	"familycocon/internal/essai"
)

// Marie écrit la préparation du gratin pendant que Paul ajoute la muscade
// depuis le repas du soir : la muscade reste.
func TestPageOuverteGardeLesIngredients(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/menus/recettes")
	marie.Post("/menus/recettes", map[string]string{"nom": "Gratin", "ingredients": "Pommes de terre\nCrème"})
	_, page := marie.Get("/menus/recettes/modifier?cle=gratin")
	soir := "/menus/" + essai.Maintenant().Format("2006-01-02") + "/soir"
	paul.Get(soir)
	paul.Post(soir, map[string]string{"nom": "Gratin", "ingredients": "Pommes de terre\nCrème\nMuscade"})
	lire := func(veut, preparation string) {
		t.Helper()
		var ingr, prep string
		if err := a.DB.QueryRow("SELECT ingredients, preparation FROM recettes").Scan(&ingr, &prep); err != nil || ingr != veut || prep != preparation {
			t.Errorf("ingrédients %q, préparation %q (%v), attendu %q", ingr, prep, err, veut)
		}
	}
	lire("Pommes de terre\nCrème\nMuscade", "")
	v := essai.Formulaire(t, page, "/menus/recettes/modifier")
	v.Set("preparation", "Au four, 1 h")
	if code, p := marie.PostValeurs("/menus/recettes/modifier", v); code != 200 {
		t.Fatal(code, p)
	}
	lire("Pommes de terre\nCrème\nMuscade", "Au four, 1 h")
	// Changés exprès : pris.
	v.Set("ingredients", "Pommes de terre")
	marie.PostValeurs("/menus/recettes/modifier", v)
	lire("Pommes de terre", "Au four, 1 h")
}
