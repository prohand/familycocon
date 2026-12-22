// SPDX-License-Identifier: GPL-3.0-or-later

package tailles

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestTailles(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if code, p := lea.Get("/tailles"); code != 200 || strings.Contains(p, `action="/tailles/1"`) || !strings.Contains(p, `action="/tailles/2"`) {
		t.Fatal("Léa écrit seulement les siennes")
	}
	if code, _ := lea.Post("/tailles/1", map[string]string{"haut": "XXL"}); code != http.StatusForbidden {
		t.Errorf("Léa change celles de Marie : %d", code)
	}
	marie.Get("/tailles")
	if _, p := marie.Post("/tailles/2", map[string]string{"haut": "8 ans", "chaussures": "32", "note": "Gants 5"}); !strings.Contains(p, "Haut 8 ans · Chaussures 32 · Gants 5") || strings.Contains(p, "ça a pu changer") {
		t.Error("tailles notées")
	}
	if code, _ := marie.Post("/tailles/2", map[string]string{"haut": strings.Repeat("x", 21)}); code != 400 {
		t.Errorf("trop long : %d", code)
	}
	if code, _ := marie.Post("/tailles/99", map[string]string{"haut": "M"}); code != http.StatusNotFound {
		t.Errorf("inconnu : %d", code)
	}
	// Notées il y a longtemps : un enfant a grandi.
	if err := a.Q.EnregistrerTailles(t.Context(), donnees.EnregistrerTaillesParams{MembreID: 2, FamilleID: 1, Haut: "8 ans", ModifieLe: time.Now().AddDate(0, -8, 0).Unix()}); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/tailles"); !strings.Contains(p, "ça a pu changer") {
		t.Error("à revoir")
	}
	if _, p := marie.Post("/tailles/2", nil); strings.Contains(p, "8 ans ·") || strings.Contains(p, "noté le") {
		t.Error("tout vidé")
	}
}
