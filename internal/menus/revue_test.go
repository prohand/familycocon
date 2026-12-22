// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"strings"
	"testing"

	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Repas adapté (recette pour 4, prévu pour 8) : ni les ingrédients vidés, ni
// le nom écrit autrement ne changent les quantités ou la recette.
func TestRepasAdapteGarde(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/menus/recettes")
	marie.Post("/menus/recettes", map[string]string{"nom": "Crêpes", "personnes": "4", "ingredients": "250 g de farine\n4 œufs"})
	marie.Post("/menus/recettes/prevoir", map[string]string{"cle": courses.Cle("Crêpes"), "jour": "2026-12-02", "moment": "soir", "pour": "8"})
	verifier := func(etape string) {
		t.Helper()
		rp, err := a.Q.RepasDuCreneau(t.Context(), donnees.RepasDuCreneauParams{FamilleID: 1, Jour: "2026-12-02", Moment: "soir"})
		if err != nil || rp.Personnes != 8 || !strings.Contains(rp.Ingredients, "500 g de farine") {
			t.Errorf("%s, repas : %+v %v", etape, rp, err)
		}
		rec, err := a.Q.RecetteParCle(t.Context(), donnees.RecetteParCleParams{FamilleID: 1, Cle: courses.Cle("Crêpes")})
		if err != nil || !strings.Contains(rec.Ingredients, "250 g de farine") || rec.Compte != 1 {
			t.Errorf("%s, recette : %+v %v", etape, rec, err)
		}
	}
	verifier("prévu")
	marie.Post("/menus/2026-12-02/soir", map[string]string{"nom": "Crêpes", "ingredients": ""})
	verifier("ingrédients vidés")
	marie.Post("/menus/2026-12-02/soir", map[string]string{"nom": "crepes", "ingredients": "500 g de farine\n8 œufs"})
	verifier("autre écriture")
}

// Garde alternée ou voyage : le jour dit qui ne mange pas là.
func TestSansAbsents(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // n° 2
	auj := essai.Maintenant().Format("2006-01-02")
	if _, err := a.DB.Exec("INSERT INTO absences (famille_id, membre_id, du, au, motif, cree_le) VALUES (1, 2, ?, ?, 'Mamie', 0)", auj, auj); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/menus"); strings.Count(p, "🧳 sans Léa") != 1 {
		t.Errorf("%d fois", strings.Count(p, "🧳 sans Léa"))
	}
}
