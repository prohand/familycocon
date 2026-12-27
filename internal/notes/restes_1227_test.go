// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"testing"

	"familycocon/internal/essai"
)

// Dix suppressions au même instant : jamais d'erreur 500.
func TestSuppressionsSimultanees(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO notes (id, famille_id, titre, auteur_id, cree_le, modifie_le) VALUES (1, 1, 'Codes', 1, 1, 1)"); err != nil {
		t.Fatal(err)
	}
	marie.Get("/notes")
	marie.SupprimerEnsemble(a, "/notes/1/supprimer")
}
