// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"testing"

	"familycocon/internal/essai"
)

// Une mission de tous les jours, validée il y a dix jours, devient « une seule
// fois » : elle est à faire, elle ne disparaît pas. Validée aujourd'hui, elle
// ne rapporte pas ses étoiles deux fois.
func TestMissionRepeteeDevientUneFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	total := func(attendu int) {
		t.Helper()
		var n int
		if err := a.DB.QueryRow("SELECT coalesce(sum(etoiles), 0) FROM missions_faites WHERE etat = 'validee'").Scan(&n); err != nil || n != attendu {
			t.Errorf("%d étoiles (%v), attendu %d", n, err, attendu)
		}
	}
	f := map[string]string{"enfant": "2", "titre": "Ranger le garage", "etoiles": "3", "categorie": "menage", "repetition": "jour"}
	marie.Post("/enfants/missions", f)
	marie.Post("/enfants/missions/1/valider", nil)
	avant := essai.Maintenant().AddDate(0, 0, -10)
	if _, err := a.DB.Exec("UPDATE missions_faites SET occurrence = ?, coche_le = ?, decide_le = ?", avant.Format("2006-01-02"), avant.Unix(), avant.Unix()); err != nil {
		t.Fatal(err)
	}
	// La même, faite aujourd'hui.
	f["titre"] = "Vider le coffre"
	marie.Post("/enfants/missions", f)
	marie.Post("/enfants/missions/2/valider", nil)
	total(6)

	delete(f, "repetition") // « Une seule fois »
	marie.Post("/enfants/missions/2", f)
	f["titre"] = "Ranger le garage"
	marie.Post("/enfants/missions/1", f)
	lea.Get("/enfants")
	var active int
	if err := a.DB.QueryRow("SELECT active FROM missions WHERE id = 1").Scan(&active); err != nil || active != 1 {
		t.Errorf("mission archivée toute seule : active = %d (%v), attendu 1", active, err)
	}
	marie.Post("/enfants/missions/2/valider", nil)
	total(6) // déjà faite aujourd'hui
	marie.Post("/enfants/missions/1/valider", nil)
	total(9)
}
