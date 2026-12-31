// SPDX-License-Identifier: GPL-3.0-or-later

package rangements

import (
	"testing"

	"familycocon/internal/essai"
)

// Tout le carton est déplacé au garage pendant qu'un autre note un détail sur
// la perceuse : elle ne revient pas à l'ancien endroit.
func TestPageOuverteGardeLEndroit(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/rangements")
	marie.Post("/rangements", map[string]string{"quoi": "Perceuse\nNiveau", "lieu": "Carton 3"})
	_, page := marie.Get("/rangements/1")
	paul.Get("/rangements")
	paul.Post("/rangements/deplacer", map[string]string{"ancien": "Carton 3", "lieu": "Garage"})
	v := essai.Formulaire(t, page, "/rangements/1")
	v.Set("note", "sans les mèches")
	if code, p := marie.PostValeurs("/rangements/1", v); code != 200 {
		t.Fatal(code, p)
	}
	lire := func(veut string) {
		t.Helper()
		var lieu string
		if err := a.DB.QueryRow("SELECT lieu FROM rangements WHERE id = 1 AND note <> ''").Scan(&lieu); err != nil || lieu != veut {
			t.Errorf("rangée : %q (%v), attendu %q", lieu, err, veut)
		}
	}
	lire("Garage")
	v.Set("lieu", "Cave") // changé exprès : pris
	marie.PostValeurs("/rangements/1", v)
	lire("Cave")
}
