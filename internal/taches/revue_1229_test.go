// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Tâche reportée à « Ce soir », puis son heure changée : la nouvelle heure
// compte, le report au même jour reste.
func TestHeureApresCeSoir(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Arroser", "repetition": "jour"})
	id := idTache(t, a, "Arroser")
	auj := repetition.CleJour(essai.Maintenant())
	if _, err := a.DB.Exec("UPDATE taches SET reporte_cle = ?, reporte_au = ?, reporte_heure = '19:00' WHERE id = ?", auj, auj, id); err != nil {
		t.Fatal(err)
	}
	lire := func() donnees.Tache {
		x, err := a.Q.TacheParID(t.Context(), donnees.TacheParIDParams{ID: id, FamilleID: 1})
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	adresse := fmt.Sprintf("/taches/%d", id)
	marie.Post(adresse, map[string]string{"titre": "Arroser les fleurs", "repetition": "jour"})
	if x := lire(); x.Titre != "Arroser les fleurs" || x.ReporteHeure != "19:00" {
		t.Fatalf("titre seul : %+v", x)
	}
	marie.Post(adresse, map[string]string{"titre": "Arroser", "repetition": "jour", "rappel": "20:30"})
	if x := lire(); x.Rappel != "20:30" || x.ReporteHeure != "" || x.ReporteAu != auj || x.ReporteCle != auj {
		t.Errorf("heure changée : %+v", x)
	}
}
