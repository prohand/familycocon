// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

func TestRevueLieuPuisHeure(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	d0 := minuit(essai.Maintenant()).AddDate(0, 0, 1)
	cle := func(j int) string { return d0.AddDate(0, 0, j).Format("2006-01-02") }
	jour := func(j int) string {
		_, page := marie.Get("/agenda?date=" + cle(j))
		return jourDe(t, page, appli.TitreJour(d0.AddDate(0, 0, j)))
	}
	f := map[string]string{"titre": "Judo", "date": cle(0), "heure_debut": "17:00", "heure_fin": "18:00", "lieu": "Gymnase", "repetition": "semaine"}
	marie.Post("/agenda", f)
	// Dans une semaine, seul le lieu change.
	marie.Post("/agenda/1/fois", map[string]string{"jour": cle(7), "titre": "Judo", "date": cle(7), "heure_debut": "17:00", "heure_fin": "18:00", "lieu": "Dojo"})
	// Puis le club avance toute la série à 16 h.
	f["heure_debut"], f["heure_fin"] = "16:00", "17:00"
	marie.Post("/agenda/1", f)
	if j := jour(14); !strings.Contains(j, "16:00") {
		t.Fatal("série", j)
	}
	if j := jour(7); !strings.Contains(j, "Dojo") || !strings.Contains(j, "16:00") {
		t.Errorf("la fois au Dojo est restée à 17 h :\n%s", j)
	}
}
