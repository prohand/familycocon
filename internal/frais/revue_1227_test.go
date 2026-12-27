// SPDX-License-Identifier: GPL-3.0-or-later

package frais

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Frais partagés : la même cantine, le même jour, pour deux enfants fait
// deux lignes ; le même envoi répété n'en fait qu'une.
func TestPartageDeuxEnfants(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	essai.Enfant(t, srv, marie, "Tom")
	marie.Get("/partages")
	marie.Post("/partages", map[string]string{"nom": "Paul", "part": "50"})
	ligne := map[string]string{"libelle": "Cantine", "montant": "80", "jour": essai.Maintenant().Format(formatJour), "paye": "nous"}
	for _, membre := range []string{"2", "2", "3"} {
		ligne["membre"] = membre
		if code, _ := marie.Post("/partages/1/lignes", ligne); code != 200 {
			t.Fatalf("ligne : %d", code)
		}
	}
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM partages_lignes").Scan(&n); err != nil || n != 2 {
		t.Errorf("%d lignes, 2 attendues (%v)", n, err)
	}
}

// Remboursement au budget alors que le frais n'y est pas : la question posée
// avant de supprimer le frais dit que l'opération part aussi.
func TestSuppressionDitLeBudget(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := essai.Maintenant().Format(formatJour)
	marie.Get("/frais/nouveau")
	marie.Post("/frais", map[string]string{"titre": "Dentiste", "montant": "60", "jour": jour, "secu": "1", "mutuelle": "1"})
	if _, p := marie.Get("/frais/1"); strings.Contains(p, "part aussi") {
		t.Fatal("rien au budget")
	}
	marie.Post("/frais/1/retours", map[string]string{"source": "secu", "montant": "20", "jour": jour, "budget": "1"})
	if _, p := marie.Get("/frais/1"); !strings.Contains(p, "Son remboursement au budget part aussi") {
		t.Error("la question ne parle pas du remboursement au budget")
	}
}
