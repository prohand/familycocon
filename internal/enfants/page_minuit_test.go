// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// L'espace de Léa est resté ouvert après minuit : ses boutons parlent de la
// mission d'hier. Appuyer ne valide pas celle d'aujourd'hui.
func TestMissionPageDeLaVeille(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/enfants")
	marie.Post("/enfants/missions", map[string]string{"titre": "Ranger", "enfant": "2", "etoiles": "2", "categorie": "menage", "repetition": "jour"})
	_, page := lea.Get("/enfants")
	hier := repetition.CleJour(essai.Maintenant().AddDate(0, 0, -1))
	// Les champs du bouton, tels que la page d'hier les montrait.
	champs := map[string]string{}
	if x := regexp.MustCompile(`/enfants/missions/1/faire"[^>]*?fois[^>]*?(\d{4}-\d\d-\d\d)`).FindStringSubmatch(page); x != nil {
		champs["fois"] = strings.ReplaceAll(x[1], repetition.CleJour(essai.Maintenant()), hier)
	}
	compter := func() (n int) {
		if err := a.DB.QueryRow("SELECT count(*) FROM missions_faites").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	code, _ := lea.Post("/enfants/missions/1/faire", champs)
	if n := compter(); n != 0 || code != http.StatusConflict {
		t.Errorf("Léa, page d'hier : réponse %d, %d mission(s) cochée(s) pour aujourd'hui (attendu 409, 0)", code, n)
	}
	for _, geste := range []string{"valider", "pasfaite"} {
		if code, _ := marie.Post("/enfants/missions/1/"+geste, map[string]string{"fois": hier}); code != http.StatusConflict {
			t.Errorf("Marie, page d'hier, %s : réponse %d (attendu 409)", geste, code)
		}
	}
	// Page rechargée : la mission du jour se coche.
	if code, _ := lea.Post("/enfants/missions/1/faire", map[string]string{"fois": repetition.CleJour(essai.Maintenant())}); code != 200 || compter() != 1 {
		t.Errorf("page du jour : réponse %d, %d mission(s) cochée(s) (attendu 200, 1)", code, compter())
	}
}
