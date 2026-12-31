// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"testing"

	"familycocon/internal/essai"
)

// Mission de chaque semaine cochée hier : si elle attend encore, ou si elle est
// validée ce matin, puis passe à « une seule fois », elle ne rapporte pas ses
// étoiles deux fois.
func TestMissionCocheeHierDevientUneFois(t *testing.T) {
	for _, valideeAvant := range []bool{true, false} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		lea := essai.Enfant(t, srv, marie, "Léa")
		f := map[string]string{"enfant": "2", "titre": "Ranger le garage", "etoiles": "3", "categorie": "menage", "repetition": "semaine"}
		marie.Post("/enfants/missions", f)
		lea.Get("/enfants")
		if code, p := lea.Post("/enfants/missions/1/faire", nil); code != 200 {
			t.Fatal(code, p)
		}
		hier := essai.Maintenant().AddDate(0, 0, -1)
		if _, err := a.DB.Exec("UPDATE missions_faites SET coche_le = ?", hier.Unix()); err != nil {
			t.Fatal(err)
		}
		valider := func() { marie.Post("/enfants/validations/1/valider", map[string]string{"mission": "1"}) }
		if valideeAvant {
			valider()
		}
		delete(f, "repetition") // « Une seule fois »
		marie.Post("/enfants/missions/1", f)
		if !valideeAvant {
			valider()
		}
		lea.Post("/enfants/missions/1/faire", nil) // plus rien à cocher
		marie.Post("/enfants/missions/1/valider", nil)
		var n int
		if err := a.DB.QueryRow("SELECT coalesce(sum(etoiles), 0) FROM missions_faites WHERE etat = 'validee'").Scan(&n); err != nil || n != 3 {
			t.Errorf("validée avant le changement : %v : %d étoiles (%v), attendu 3", valideeAvant, n, err)
		}
	}
}

// « Une seule fois » cochée hier, rendue quotidienne, puis de nouveau « une
// seule fois » dix jours plus tard : elle est à faire, elle ne disparaît pas.
func TestMissionUneFoisAllerRetour(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	une := map[string]string{"enfant": "2", "titre": "Ranger le garage", "etoiles": "3", "categorie": "menage"}
	jour := map[string]string{"enfant": "2", "titre": "Ranger le garage", "etoiles": "3", "categorie": "menage", "repetition": "jour"}
	marie.Post("/enfants/missions", une)
	lea.Get("/enfants")
	lea.Post("/enfants/missions/1/faire", nil)
	avant := essai.Maintenant().AddDate(0, 0, -10)
	if _, err := a.DB.Exec("UPDATE missions_faites SET coche_le = ?", avant.Unix()); err != nil {
		t.Fatal(err)
	}
	marie.Post("/enfants/missions/1", jour)
	marie.Post("/enfants/validations/1/valider", map[string]string{"mission": "1"})
	if _, err := a.DB.Exec("UPDATE missions_faites SET decide_le = ?", avant.Unix()); err != nil {
		t.Fatal(err)
	}
	marie.Post("/enfants/missions/1", une)
	lea.Get("/enfants")
	var active, etoiles int
	if err := a.DB.QueryRow("SELECT active, (SELECT sum(etoiles) FROM missions_faites) FROM missions").Scan(&active, &etoiles); err != nil || active != 1 || etoiles != 3 {
		t.Errorf("active = %d, %d étoiles (%v), attendu 1 et 3 : la mission a disparu", active, etoiles, err)
	}
}
