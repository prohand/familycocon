// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Marie a le repas du soir ouvert ; Paul y ajoute la crème. Marie corrige
// seulement le nom : la crème reste, au repas et dans la recette.
func TestRepasOuvertGardeLesIngredients(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/menus")
	u := "/menus/" + essai.Maintenant().Format("2006-01-02") + "/soir"
	marie.Post(u, map[string]string{"nom": "gratin", "ingredients": "Pommes de terre"})
	_, page := marie.Get(u)
	_, autre := paul.Get(u)
	v := essai.Formulaire(t, autre, u)
	v.Set("ingredients", "Pommes de terre\r\nCrème")
	paul.PostValeurs(u, v)
	v = essai.Formulaire(t, page, u)
	v.Set("nom", "Gratin")
	if code, p := marie.PostValeurs(u, v); code != 200 {
		t.Fatal(code, p)
	}
	var nom, repas, recette string
	if err := a.DB.QueryRow("SELECT nom, ingredients, (SELECT ingredients FROM recettes) FROM repas").Scan(&nom, &repas, &recette); err != nil ||
		nom != "Gratin" || !strings.Contains(repas, "Crème") || !strings.Contains(recette, "Crème") {
		t.Errorf("%s : repas %q, recette %q (%v) : la crème ajoutée par Paul est perdue", nom, repas, recette, err)
	}
	// Retirée exprès : elle s'en va.
	_, page = marie.Get(u)
	v = essai.Formulaire(t, page, u)
	v.Set("ingredients", "Pommes de terre")
	marie.PostValeurs(u, v)
	if _ = a.DB.QueryRow("SELECT ingredients FROM repas").Scan(&repas); repas != "Pommes de terre" {
		t.Errorf("crème retirée exprès : %q", repas)
	}
}
