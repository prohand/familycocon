// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// « Ce qui s'est passé » : les nouvelles gardées suivent les mêmes règles que
// les notifications (destinataires, modules visibles).
func TestJournalActivite(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	tom := essai.Enfant(t, srv, marie, "Tom")
	ids := map[string]int64{}
	membres, _ := a.Q.MembresDeFamille(t.Context(), 1)
	for _, m := range membres {
		ids[m.Nom] = m.ID
	}
	marie.Get("/enfants/missions/nouvelle")
	marie.Post("/enfants/missions", map[string]string{"enfant": strconv.FormatInt(ids["Léa"], 10), "titre": "Ranger la chambre",
		"etoiles": "2", "categorie": "menage", "repetition": "jour"})
	_, page := lea.Get("/enfants")
	id := essai.Trouver(t, page, `/enfants/missions/(\d+)/faire`)
	lea.Post("/enfants/missions/"+id+"/faire", nil)

	// Une nouvelle du budget (module que les enfants ne voient pas).
	if err := a.Q.AjouterJournal(t.Context(), donnees.AjouterJournalParams{FamilleID: 1, Module: "budget",
		Texte: "Marie a noté une dépense", Le: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}

	_, page = marie.Get("/activite")
	if !strings.Contains(page, "Léa a fini « Ranger la chambre »") || !strings.Contains(page, "Marie a noté une dépense") ||
		!strings.Contains(page, "Aujourd&#39;hui") {
		t.Fatalf("le parent doit tout voir :\n%s", page)
	}
	// Léa voit sa nouvelle mission, pas l'annonce faite aux parents ni le budget.
	_, page = lea.Get("/activite")
	if !strings.Contains(page, "Nouvelle mission : « Ranger la chambre »") || strings.Contains(page, "Léa a fini") ||
		strings.Contains(page, "dépense") {
		t.Fatalf("Léa : nouvelles mal filtrées :\n%s", page)
	}
	// Tom n'est concerné par rien.
	_, page = tom.Get("/activite")
	if strings.Contains(page, "Ranger la chambre") || strings.Contains(page, "dépense") {
		t.Fatalf("Tom voit une nouvelle qui ne lui est pas destinée :\n%s", page)
	}

	// Les nouvelles de plus de 7 jours sont oubliées à la nouvelle suivante.
	vieux := time.Now().Add(-8 * 24 * time.Hour).Unix()
	a.Q.AjouterJournal(t.Context(), donnees.AjouterJournalParams{FamilleID: 1, Module: "notes", Texte: "Très vieille nouvelle", Le: vieux})
	lea.Post("/enfants/missions/"+id+"/annuler", nil)
	lea.Post("/enfants/missions/"+id+"/faire", nil)
	l, _ := a.Q.LireJournal(t.Context(), donnees.LireJournalParams{FamilleID: 1, Le: 0})
	for _, j := range l {
		if j.Texte == "Très vieille nouvelle" {
			t.Fatal("nouvelle de plus de 7 jours gardée")
		}
	}
}
