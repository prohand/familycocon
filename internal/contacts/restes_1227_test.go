// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"testing"

	"familycocon/internal/essai"
)

// Fusion : « Autres » (contact importé) ne dit rien, la vraie relation reste.
func TestFusionGardeLaVraieRelation(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	for _, x := range []struct{ garde, ancien, attendu string }{
		{"autre", "famille", "famille"}, {"ami", "autre", "ami"}, {"ami", "famille", "ami"}, {"autre", "autre", "autre"},
	} {
		if _, err := a.DB.Exec(`DELETE FROM contacts; INSERT INTO contacts (id, famille_id, nom, relation, cree_le, modifie_le) VALUES (1, 1, 'Anne', ?, 1, 1), (2, 1, 'Anne', ?, 1, 1)`, x.garde, x.ancien); err != nil {
			t.Fatal(err)
		}
		marie.Get("/contacts/1")
		marie.Post("/contacts/1/fusionner", map[string]string{"autre": "2"})
		var s string
		if err := a.DB.QueryRow("SELECT relation FROM contacts").Scan(&s); err != nil || s != x.attendu {
			t.Errorf("%s + %s : %q (%v)", x.garde, x.ancien, s, err)
		}
	}
}

// Dix suppressions de la même fiche au même instant : jamais d'erreur 500.
func TestSuppressionsSimultanees(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO contacts (id, famille_id, nom, relation, cree_le, modifie_le) VALUES (1, 1, 'Anne', 'ami', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	marie.Get("/contacts/1")
	marie.SupprimerEnsemble(a, "/contacts/1/supprimer")
}
