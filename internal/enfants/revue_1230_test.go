// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"testing"

	"familycocon/internal/essai"
)

// « Chaque jour », validée hier, devient « chaque mois » : une seule fois les étoiles.
func TestRevueMissionHier(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	f := map[string]string{"enfant": "2", "titre": "Ranger", "etoiles": "3", "categorie": "menage", "repetition": "jour"}
	marie.Post("/enfants/missions", f)
	marie.Post("/enfants/missions/1/valider", nil)
	hier := essai.Maintenant().AddDate(0, 0, -1)
	if _, err := a.DB.Exec("UPDATE missions_faites SET occurrence = ?, coche_le = ?", hier.Format("2006-01-02"), hier.Unix()); err != nil {
		t.Fatal(err)
	}
	f["repetition"] = "mois"
	if hier.Month() != essai.Maintenant().Month() {
		t.Skip()
	}
	marie.Post("/enfants/missions/1", f)
	code, _ := marie.Post("/enfants/missions/1/valider", nil)
	var n int
	a.DB.QueryRow("SELECT COALESCE(sum(etoiles),0) FROM missions_faites").Scan(&n)
	if n != 3 {
		t.Errorf("code %d : %d étoiles pour le mois, attendu 3", code, n)
	}
}
