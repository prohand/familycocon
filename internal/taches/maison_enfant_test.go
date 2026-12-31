// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Entretien de la maison : une tâche « Parents seulement » n'est pas annoncée
// à un enfant (« déjà dans vos tâches »), il ne la voit pas dans sa liste.
func TestMaisonTacheDesParents(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	_, p := marie.Get("/taches/maison")
	titre := tousLesEntretiens()[0].Titre
	if !strings.Contains(p, titre) {
		t.Fatal("liste absente")
	}
	marie.Post("/taches", map[string]string{"titre": titre, "repetition": "mois"})
	voit := func(n *essai.Navigateur, attendu bool) {
		t.Helper()
		if _, p := n.Get("/taches/maison"); strings.Contains(p, "déjà dans vos tâches") != attendu {
			t.Errorf("« déjà dans vos tâches » : attendu %v", attendu)
		}
	}
	voit(lea, true)
	if _, err := a.DB.Exec("UPDATE taches SET parents = 1"); err != nil {
		t.Fatal(err)
	}
	voit(lea, false)
	voit(marie, true)
}
