// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"testing"

	"familycocon/internal/essai"
)

// Une tâche « une fois » faite avant-hier, puis rendue régulière : elle est à
// faire, et la coche d'avant-hier reste dans l'historique et les comptes.
func TestUniqueFaiteAvantHierPuisReguliere(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	avantHier := essai.Maintenant().AddDate(0, 0, -2)
	for i, regle := range []map[string]string{
		{"repetition": "jour"},
		{"repetition": "tous", "tous_n": "10", "tous_unite": "j", "a_partir": essai.Maintenant().AddDate(0, 0, 3).Format("2006-01-02")},
	} {
		titre := fmt.Sprintf("Filtre %d", i)
		marie.Post("/taches", map[string]string{"titre": titre, "repetition": "unique"})
		id := idTache(t, a, titre)
		u := fmt.Sprintf("/taches/%d", id)
		marie.Post(u+"/faire", nil)
		if _, err := a.DB.Exec("UPDATE taches_faites SET fait_le = ? WHERE tache_id = ?", avantHier.Unix(), id); err != nil {
			t.Fatal(err)
		}
		regle["titre"] = titre
		if code, p := marie.Post(u, regle); code != 200 {
			t.Fatal(code, p)
		}
		compte := func(quand string, attendu int) {
			t.Helper()
			var n int
			if err := a.DB.QueryRow("SELECT count(*) FROM taches_faites WHERE tache_id = ?", id).Scan(&n); err != nil || n != attendu {
				t.Errorf("%s, %s : %d coche (%v), attendu %d", regle["repetition"], quand, n, err, attendu)
			}
		}
		compte("rendue régulière", 1)
		// De nouveau « une fois » : elle n'est pas déjà faite.
		marie.Post(u, map[string]string{"titre": titre, "repetition": "unique"})
		marie.Post(u+"/faire", nil)
		compte("de nouveau une fois, faite", 2)
	}
}
