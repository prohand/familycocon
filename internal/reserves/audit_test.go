// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// « Retirer » depuis la fiche se rattrape : bouton « Annuler » sur la page
// suivante, une seule fois.
func TestRetirerAnnulable(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	lea.Get("/reserves")
	lea.Post("/reserves", map[string]string{"nom": "Riz", "lieu": "placard", "nombre": "3"})
	_, p := lea.Post("/reserves/1/supprimer", nil)
	annuler := essai.Trouver(t, p, `data-annuler="(/annuler/[0-9a-f]{32})"`)
	if _, p = lea.Get("/reserves"); strings.Contains(p, "data-annuler") || strings.Contains(p, "Riz") {
		t.Fatal("bouton montré deux fois, ou produit pas retiré")
	}
	if code, _ := lea.Post(annuler, nil); code != 204 {
		t.Fatalf("annuler : %d", code)
	}
	if _, p = marie.Get("/reserves"); !strings.Contains(p, "Riz") {
		t.Fatal("produit pas remis")
	}
	if code, _ := lea.Post(annuler, nil); code != 410 {
		t.Fatalf("annulé deux fois : %d", code)
	}
}
