// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"testing"

	"familycocon/internal/essai"
)

// Dix suppressions au même instant : jamais d'erreur 500.
func TestSuppressionsSimultanees(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO evenements (id, famille_id, titre, debut, fin, cree_le) VALUES (1, 1, 'Piscine', 1, 2, 1)"); err != nil {
		t.Fatal(err)
	}
	marie.Get("/agenda")
	marie.SupprimerEnsemble(a, "/agenda/1/supprimer")
}
