// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"testing"

	"familycocon/internal/essai"
)

// Une note épinglée pendant qu'un autre la corrige reste épinglée.
func TestPageOuverteGardeLEpingle(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Code du portail", "visibilite": "famille"})
	lire := func(veut int) {
		t.Helper()
		var n int
		if err := a.DB.QueryRow("SELECT epinglee FROM notes WHERE id = 1").Scan(&n); err != nil || n != veut {
			t.Errorf("epinglee : %d (%v), attendu %d", n, err, veut)
		}
	}
	_, page := marie.Get("/notes/1")
	paul.Get("/notes")
	paul.Post("/notes/1/epingler", map[string]string{"epinglee": "1"})
	lire(1)
	v := essai.Formulaire(t, page, "/notes/1")
	v.Set("titre", "Changé")
	if code, p := marie.PostValeurs("/notes/1", v); code != 200 {
		t.Fatal(code, p)
	}
	lire(1)
	// Changé exprès : pris.
	_, page = marie.Get("/notes/1")
	v = essai.Formulaire(t, page, "/notes/1")
	v.Del("epinglee")
	marie.PostValeurs("/notes/1", v)
	lire(0)
}
