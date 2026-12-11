// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Recherche globale : un parent trouve les missions de tous les enfants et
// les récompenses ; un enfant seulement ses missions (et les récompenses).
func TestChercherEnfants(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	leo := essai.Enfant(t, srv, marie, "Léo")
	membres, _ := a.Q.MembresDeFamille(t.Context(), 1)
	ids := map[string]string{}
	for _, m := range membres {
		ids[m.Nom] = strconv.FormatInt(m.ID, 10)
	}
	marie.Get("/enfants/missions/nouvelle")
	marie.Post("/enfants/missions", map[string]string{"enfant": ids["Léa"], "titre": "Ranger sa chambre", "etoiles": "3", "categorie": "menage", "repetition": "jour"})
	marie.Post("/enfants/missions", map[string]string{"enfant": ids["Léo"], "titre": "Ranger ses jouets", "etoiles": "2", "categorie": "menage", "repetition": "jour"})
	marie.Get("/enfants/recompenses/nouvelle")
	marie.Post("/enfants/recompenses", map[string]string{"titre": "Soirée film", "prix": "5", "emoji": "🎬"})

	// Parent : les deux missions (avec le prénom), liens vers leur fiche.
	_, p := marie.Get("/chercher?q=RANGER")
	if !strings.Contains(p, "Ranger sa chambre") || !strings.Contains(p, "Ranger ses jouets") || !strings.Contains(p, "Léo") ||
		!strings.Contains(p, `href="/enfants/missions/`) {
		t.Fatalf("recherche du parent :\n%s", p)
	}
	if _, p = marie.Get("/chercher?q=soiree"); !strings.Contains(p, "Soirée film") || !strings.Contains(p, "5 étoiles") || !strings.Contains(p, `href="/enfants/recompenses/`) {
		t.Fatalf("récompense du parent :\n%s", p)
	}
	// Enfant : ses missions seulement, liens vers son espace.
	_, p = lea.Get("/chercher?q=ranger")
	if !strings.Contains(p, "Ranger sa chambre") || strings.Contains(p, "Ranger ses jouets") || strings.Contains(p, `href="/enfants/missions/`) {
		t.Fatalf("recherche de Léa :\n%s", p)
	}
	if _, p = leo.Get("/chercher?q=ranger"); strings.Contains(p, "Ranger sa chambre") || !strings.Contains(p, "Ranger ses jouets") {
		t.Fatalf("recherche de Léo :\n%s", p)
	}
	if _, p = leo.Get("/chercher?q=film"); !strings.Contains(p, "Soirée film") || strings.Contains(p, `href="/enfants/recompenses/`) {
		t.Fatalf("récompense vue par Léo :\n%s", p)
	}
}
