// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// La fiche d'un prestataire est un contact : elle se recharge quand le
// carnet change. Pas les autres fiches.
func TestFichePrestataireSuitLeCarnet(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec(`INSERT INTO contacts (id, famille_id, nom, relation, pro, cree_le, modifie_le) VALUES (1, 1, 'Plombier', 'pro', 1, 1, 1);
		INSERT INTO vehicules (id, famille_id, nom, genre, cree_le) VALUES (1, 1, 'Clio', 'voiture', 1)`); err != nil {
		t.Fatal(err)
	}
	for url, attendu := range map[string]bool{"/prestataires/1": true, "/vehicules/1": false} {
		if code, p := marie.Get(url); code != 200 || strings.Contains(p, "maj-contacts from:body") != attendu {
			t.Errorf("%s : %d, maj-contacts attendu : %v", url, code, attendu)
		}
	}
}

// Dix suppressions du même véhicule au même instant : jamais d'erreur 500.
func TestSuppressionsSimultanees(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO vehicules (id, famille_id, nom, genre, cree_le) VALUES (1, 1, 'Clio', 'voiture', 1)"); err != nil {
		t.Fatal(err)
	}
	marie.Get("/vehicules")
	marie.SupprimerEnsemble(a, "/vehicules/1/supprimer")
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM corbeille").Scan(&n); err != nil || n != 1 {
		t.Errorf("%d éléments à la corbeille (%v)", n, err)
	}
}
