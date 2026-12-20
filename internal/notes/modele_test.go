// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Modèles : une note marquée modèle est proposée en haut de la page ; un
// toucher crée une nouvelle note au même titre, cases décochées, qui n'est
// pas un modèle. Seuls ceux qui peuvent modifier la note la marquent.
func TestModeles(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Post("/notes", map[string]string{"titre": "Valise", "texte": "- [x] Maillot\n- [ ] Crème solaire"})
	_, page := marie.Get("/notes")
	id := essai.Trouver(t, page, `href="/notes/(\d+)"`)
	if strings.Contains(page, "Depuis un modèle") {
		t.Fatal("aucun modèle : rangée absente attendue")
	}
	if code, _ := lea.Post("/notes/"+id+"/modele", map[string]string{"modele": "1"}); code != http.StatusForbidden {
		t.Fatalf("enfant non auteur : %d", code)
	}
	if code, _ := marie.Post("/notes/"+id+"/modele", map[string]string{"modele": "1"}); code != 200 {
		t.Fatalf("modèle : %d", code)
	}
	_, page = lea.Get("/notes")
	if !strings.Contains(page, "Depuis un modèle") || !strings.Contains(page, `action="/notes/`+id+`/dupliquer"`) {
		t.Fatalf("rangée des modèles absente :\n%s", page)
	}
	// Avec un filtre ou une recherche : pas de rangée.
	if _, p := lea.Get("/notes?q=valise"); strings.Contains(p, "Depuis un modèle") {
		t.Fatal("rangée montrée pendant une recherche")
	}
	code, p := lea.Post("/notes/"+id+"/dupliquer", nil)
	if code != 200 || strings.Contains(p, "(copie)") || !strings.Contains(p, "Nouvelle note depuis le modèle") {
		t.Fatalf("depuis le modèle : %d\n%s", code, p)
	}
	if strings.Contains(p, "[x]") || strings.Contains(p, `data-cochee="1"`) {
		t.Fatal("cases non décochées")
	}
	// La nouvelle note n'est pas un modèle : un seul modèle proposé.
	_, page = marie.Get("/notes")
	if n := strings.Count(page, `/dupliquer"><input`); n != 1 {
		t.Fatalf("%d modèles proposés, 1 attendu", n)
	}
	marie.Post("/notes/"+id+"/modele", map[string]string{"modele": "0"})
	if _, page = marie.Get("/notes"); strings.Contains(page, "Depuis un modèle") {
		t.Fatal("modèle retiré mais encore proposé")
	}
}
