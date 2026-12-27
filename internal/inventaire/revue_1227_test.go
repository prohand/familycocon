// SPDX-License-Identifier: GPL-3.0-or-later

package inventaire

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// La page à imprimer (pour l'assurance) écrit les dates à la française.
func TestImprimerDateFrancaise(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/inventaire/nouveau")
	marie.Post("/inventaire", map[string]string{"nom": "Télé", "piece": "Salon", "achat": "2025-11-02"})
	marie.Post("/inventaire", map[string]string{"nom": "Lampe", "piece": "Salon"})
	if _, p := marie.Get("/inventaire/imprimer"); !strings.Contains(p, "<td>02/11/2025</td>") || strings.Contains(p, "2025-11-02") {
		t.Error("date d'achat pas à la française")
	}
}
