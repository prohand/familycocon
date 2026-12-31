// SPDX-License-Identifier: GPL-3.0-or-later

package notes

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Un mot en gras au milieu d'une phrase n'empêche pas de la trouver.
func TestRechercheNoteMotEnGras(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Vacances", "texte": "Prendre la **clé rouge** du garage\nCode ++de la++ porte", "visibilite": "famille"})
	for _, q := range []string{"clé rouge", "la clé", "rouge du garage", "code de la porte"} {
		if _, p := marie.Get("/notes?q=" + strings.ReplaceAll(q, " ", "+")); !strings.Contains(p, "Vacances") {
			t.Errorf("« %s » ne trouve pas la note", q)
		}
	}
}

// « photo » ne trouve pas toutes les notes qui en ont une (« [photo 1] »).
func TestRechercheNotePhoto(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/notes/nouvelle")
	marie.Post("/notes", map[string]string{"titre": "Crêpes", "texte": "Farine", "visibilite": "famille"})
	marie.Post("/notes", map[string]string{"titre": "École", "texte": "Rendre la photo de classe", "visibilite": "famille"})
	// Le repère d'une photo, écrit directement (une vraie photo serait à envoyer).
	if _, err := a.DB.Exec("UPDATE notes SET texte = 'Farine' || char(10) || '[photo 1]' WHERE titre = 'Crêpes'"); err != nil {
		t.Fatal(err)
	}
	_, p := marie.Get("/notes?q=photo")
	if strings.Contains(p, "Crêpes") || !strings.Contains(p, "École") {
		t.Errorf("Crêpes trouvée : %v, École trouvée : %v", strings.Contains(p, "Crêpes"), strings.Contains(p, "École"))
	}
}
