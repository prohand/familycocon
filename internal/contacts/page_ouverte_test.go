// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"testing"

	"familycocon/internal/essai"
)

// Un contact mis en favori pendant qu'un autre le corrige reste en favori.
func TestPageOuverteGardeLeFavori(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	marie.Get("/contacts/nouveau")
	marie.Post("/contacts", map[string]string{"nom": "Dr Petit", "relation": "autre"})
	lire := func(veut int) {
		t.Helper()
		var n int
		if err := a.DB.QueryRow("SELECT favori FROM contacts WHERE id = 1").Scan(&n); err != nil || n != veut {
			t.Errorf("favori : %d (%v), attendu %d", n, err, veut)
		}
	}
	_, page := marie.Get("/contacts/1/modifier")
	paul.Get("/contacts")
	paul.Post("/contacts/1/favori", map[string]string{"favori": "1"})
	lire(1)
	v := essai.Formulaire(t, page, "/contacts/1")
	v.Set("nom", "Changé")
	if code, p := marie.PostValeurs("/contacts/1", v); code != 200 {
		t.Fatal(code, p)
	}
	lire(1)
	// Changé exprès : pris.
	_, page = marie.Get("/contacts/1/modifier")
	v = essai.Formulaire(t, page, "/contacts/1")
	v.Del("favori")
	marie.PostValeurs("/contacts/1", v)
	lire(0)
}
