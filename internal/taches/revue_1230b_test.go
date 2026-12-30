// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Une tâche gardée comme modèle, puis réservée aux parents : le modèle aussi.
func TestRevueModeleDeTacheCachee(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	f := map[string]string{"titre": "Cacher les cadeaux", "repetition": "unique", "etapes": "Vélo au garage"}
	marie.Post("/taches", f)
	marie.Post("/taches/1/modele", nil)
	voit := func() bool {
		_, p := lea.Get("/taches/modeles")
		_, q := lea.Get("/taches/nouvelle?modele=1")
		return strings.Contains(p, "Cacher les cadeaux") || strings.Contains(q, "Vélo au garage")
	}
	if !voit() {
		t.Fatal("modèle commun : Léa le voit")
	}
	f["visibilite"] = "parents"
	marie.Post("/taches/1", f)
	if voit() {
		t.Error("le modèle montre encore la tâche cachée")
	}
	// Un parent change la visibilité du modèle ; sans la case, elle reste.
	m := map[string]string{"action": "modifier", "id": "1", "titre": "Cacher les cadeaux", "etapes": "Vélo au garage"}
	if marie.Post("/taches/modeles", m); voit() {
		t.Error("modifié sans la case : visible")
	}
	m["avec_parents"] = "1"
	if marie.Post("/taches/modeles", m); !voit() {
		t.Error("case décochée : Léa doit le voir")
	}
}
