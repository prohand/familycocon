// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Deux tâches du même nom : cacher l'une ne touche pas aux nouvelles de l'autre.
func TestRevueActiviteMemeTitre(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	voir := func(n *essai.Navigateur, quoi string) bool {
		_, p := n.Get("/activite")
		return strings.Contains(p, quoi)
	}
	marie.Post("/taches", map[string]string{"titre": "Vaisselle", "repetition": "jour"})
	lea.Post("/taches/1/faire", nil)
	if !voir(marie, "a fait « Vaisselle »") {
		t.Fatal("pas dans l'activité")
	}
	// Léa a aussi sa tâche à elle, du même nom ; elle la modifie.
	lea.Get("/taches/nouvelle")
	lea.Post("/taches", map[string]string{"titre": "Vaisselle", "repetition": "jour", "visibilite": "privee"})
	var pr int
	a.DB.QueryRow("SELECT privee FROM taches WHERE id = 2").Scan(&pr)
	lea.Post("/taches/2", map[string]string{"titre": "Vaisselle", "repetition": "semaine", "visibilite": "privee"})
	if !voir(marie, "a fait « Vaisselle »") {
		t.Errorf("privee=%d : la tâche de la famille a disparu de l'activité de Marie", pr)
	}
	// Tâche « parents seulement », et une tâche privée de Léa du même nom.
	marie.Post("/taches", map[string]string{"titre": "Cadeau", "repetition": "unique", "visibilite": "parents"})
	if voir(lea, "Cadeau") {
		t.Fatal("déjà visible")
	}
	lea.Post("/taches", map[string]string{"titre": "Cadeau", "repetition": "unique", "visibilite": "privee"})
	lea.Post("/taches/4", map[string]string{"titre": "Cadeau", "repetition": "jour", "visibilite": "privee"})
	if voir(lea, "Marie a ajouté la tâche « Cadeau »") {
		t.Error("Léa voit la nouvelle réservée aux parents")
	}
	if !voir(marie, "Marie a ajouté la tâche « Cadeau »") {
		t.Error("et Marie ne la voit plus")
	}
	// Celle de la famille devient privée : même l'autre parent ne la voit plus.
	paul := essai.Parent(t, srv, marie, "Paul")
	if !voir(paul, "a fait « Vaisselle »") {
		t.Fatal("Paul ne voit rien")
	}
	marie.Post("/taches/1", map[string]string{"titre": "Vaisselle", "repetition": "jour", "visibilite": "privee"})
	if voir(paul, "a fait « Vaisselle »") || !voir(marie, "a fait « Vaisselle »") {
		t.Error("tâche devenue privée")
	}
}
