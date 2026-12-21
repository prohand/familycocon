// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Catégorie des parents supprimée : ses notes restent cachées aux enfants.
// Et une catégorie réservée ne se choisit pas par l'adresse.
func TestCategorieDesParents(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if _, err := a.DB.Exec(`INSERT INTO categories_notes (id, famille_id, nom, parents, cree_le) VALUES (7, 1, 'Secrets', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Idées cadeaux", "texte": "ligne un\r\nligne deux", "categorie": "7"})
	var texte string
	if err := a.DB.QueryRow(`SELECT texte FROM notes`).Scan(&texte); err != nil || texte != "ligne un\nligne deux" {
		t.Errorf("texte gardé : %q %v", texte, err)
	}
	if _, p := lea.Get("/notes/nouvelle?categorie=7"); strings.Contains(p, `value="7"`) || strings.Contains(p, "Secrets") {
		t.Error("catégorie des parents proposée à un enfant")
	}
	if code, _ := marie.Post("/notes/categories", map[string]string{"action": "supprimer", "id": "7"}); code != 200 {
		t.Fatalf("suppression : %d", code)
	}
	if _, p := lea.Get("/notes"); strings.Contains(p, "Idées cadeaux") {
		t.Fatal("la note des parents est visible d'un enfant")
	}
	if _, p := marie.Get("/notes"); !strings.Contains(p, "Idées cadeaux") {
		t.Fatal("note perdue pour les parents")
	}
}
