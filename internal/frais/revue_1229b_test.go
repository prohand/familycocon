// SPDX-License-Identifier: GPL-3.0-or-later

package frais

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Remboursement note par erreur puis retire : la relance doit revenir.
func TestRevueRetourRetire(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	marie.Get("/frais/nouveau")
	marie.Post("/frais", map[string]string{"titre": "Orthodontiste", "montant": "60", "jour": auj.AddDate(0, 0, -40).Format(formatJour), "secu": "1", "mutuelle": "1"})
	var avant, apres string
	_ = a.DB.QueryRow(`SELECT rappel FROM frais`).Scan(&avant)
	marie.Post("/frais/1/retours", map[string]string{"source": "secu", "montant": "16,50", "jour": auj.Format(formatJour)})
	marie.Post("/frais/1/retours/1/supprimer", nil)
	_ = a.DB.QueryRow(`SELECT rappel FROM frais`).Scan(&apres)
	_, p := marie.Get("/frais")
	if avant != apres || !strings.Contains(p, "Toujours rien") {
		t.Errorf("rappel %s -> %s", avant, apres)
	}
}
