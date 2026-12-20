// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Accueil : un module encore vide (« Aucune note ») a une petite tuile, en
// bas ; dès la première note, il reprend sa grande tuile.
func TestAccueilPetiteTuile(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	_, page := marie.Get("/")
	if !strings.Contains(page, `class="tuile petite notes"`) || strings.Contains(page, `class="tuile notes"`) {
		t.Fatal("module vide : petite tuile attendue")
	}
	marie.Post("/notes", map[string]string{"titre": "Code du wifi", "texte": "cocon-2026"})
	_, page = marie.Get("/")
	if !strings.Contains(page, `class="tuile notes"`) || strings.Contains(page, `tuile petite notes`) {
		t.Fatal("module utilisé : grande tuile attendue")
	}
}
