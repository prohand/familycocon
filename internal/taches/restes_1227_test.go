// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"testing"

	"familycocon/internal/essai"
)

// Dix suppressions au même instant : jamais d'erreur 500.
func TestSuppressionsSimultanees(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO taches (id, famille_id, titre, emoji, cree_par, cree_le) VALUES (1, 1, 'Pain', '🍞', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	marie.Get("/taches")
	marie.SupprimerEnsemble(a, "/taches/1/supprimer")
}
