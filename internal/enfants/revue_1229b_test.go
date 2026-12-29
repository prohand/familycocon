// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"testing"

	"familycocon/internal/essai"
)

func TestRevueMissionDeuxFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	f := map[string]string{"enfant": "2", "titre": "Ranger", "etoiles": "3", "categorie": "menage", "repetition": "jour"}
	marie.Post("/enfants/missions", f)
	marie.Post("/enfants/missions/1/valider", nil)
	f["repetition"] = "semaine"
	marie.Post("/enfants/missions/1", f)
	code, _ := marie.Post("/enfants/missions/1/valider", nil)
	var n int
	a.DB.QueryRow("SELECT COALESCE(sum(etoiles),0) FROM missions_faites").Scan(&n)
	if n != 3 {
		t.Errorf("code %d : %d étoiles, attendu 3", code, n)
	}
}
