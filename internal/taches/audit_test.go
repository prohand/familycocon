// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Un enfant ne peut plus passer en « Moi seul » une tâche partagée qu'il a
// créée : il pouvait ensuite la supprimer, sans que ses parents la voient.
// Dans l'autre sens (sa tâche privée devient partagée), rien ne change.
func TestEnfantNePrivePas(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	lea.Get("/taches/nouvelle")
	lea.Post("/taches", map[string]string{"titre": "Arroser", "repetition": "jour", "visibilite": "famille"})
	if _, p := lea.Get("/taches/1/modifier"); strings.Contains(p, "Moi seul") {
		t.Error("« Moi seul » proposé à l'enfant")
	}
	lea.Post("/taches/1", map[string]string{"titre": "Arroser", "repetition": "jour", "visibilite": "privee"})
	if _, p := marie.Get("/taches"); !strings.Contains(p, "Arroser") {
		t.Fatal("tâche partagée cachée aux parents par un enfant")
	}
	if code, _ := lea.Post("/taches/1/supprimer", nil); code != 403 {
		t.Fatalf("tâche partagée supprimée par un enfant : %d", code)
	}
	lea.Post("/taches", map[string]string{"titre": "Journal", "repetition": "jour", "visibilite": "privee"})
	lea.Post("/taches/2", map[string]string{"titre": "Journal", "repetition": "jour", "visibilite": "famille"})
	if _, p := marie.Get("/taches"); !strings.Contains(p, "Journal") {
		t.Error("tâche privée jamais partagée")
	}
	// Un parent garde le choix pour ses propres tâches.
	marie.Post("/taches", map[string]string{"titre": "Surprise", "repetition": "jour", "visibilite": "famille"})
	marie.Post("/taches/3", map[string]string{"titre": "Surprise", "repetition": "jour", "visibilite": "privee"})
	if _, p := lea.Get("/taches"); strings.Contains(p, "Surprise") {
		t.Error("un parent ne peut plus rendre sa tâche privée")
	}
}
