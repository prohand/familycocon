// SPDX-License-Identifier: GPL-3.0-or-later

package frais

import (
	"testing"

	"familycocon/internal/essai"
)

// Montant corrigé dans Budget, puis titre changé dans Frais.
func TestRevueFraisReprendMontant(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().AddDate(0, 0, -3).Format("2006-01-02")
	marie.Get("/frais")
	marie.Post("/frais", map[string]string{"titre": "Dentiste", "montant": "60", "jour": jour, "membre": "1", "secu": "1", "budget": "1"})
	marie.Get("/budget/1")
	marie.Post("/budget/1", map[string]string{"montant": "65", "categorie": "sante", "jour": jour, "libelle": "Dentiste"})
	var m int64
	_ = a.DB.QueryRow(`SELECT montant FROM operations`).Scan(&m)
	c, _ := marie.Post("/frais/1", map[string]string{"titre": "Dentiste (carie)", "montant": "60", "jour": jour, "membre": "1", "secu": "1"})
	_ = a.DB.QueryRow(`SELECT montant FROM operations`).Scan(&m)
	if m != 6500 {
		t.Errorf("titre changé dans Frais (code %d) : budget %d, attendu 6500", c, m)
	}
	// Le montant change ici : le budget suit.
	marie.Post("/frais/1", map[string]string{"titre": "Dentiste (carie)", "montant": "70", "jour": jour, "membre": "1", "secu": "1"})
	if _ = a.DB.QueryRow(`SELECT montant FROM operations`).Scan(&m); m != 7000 {
		t.Errorf("montant changé dans Frais : budget %d", m)
	}
}
