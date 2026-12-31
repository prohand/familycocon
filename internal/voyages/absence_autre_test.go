// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"net/url"
	"testing"

	"familycocon/internal/agenda"
	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/essai"
)

// Léa est rentrée plus tôt : son absence est retirée dans l'agenda. Paul
// rejoint le voyage (mêmes dates) : l'absence de Léa ne doit pas revenir.
func TestAbsenceRetireeAvecVoyageurEnPlus(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { agenda.Brancher(a); budget.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa") // membre 2
	essai.Parent(t, srv, marie, "Paul")
	auj := essai.Maintenant()
	v := url.Values{"nom": {"Bretagne"}, "du": {auj.AddDate(0, 0, -2).Format(formatJour)}, "au": {auj.AddDate(0, 0, 3).Format(formatJour)},
		"voyageur": {"1", "2"}, "emoji": {"🏖️"}}
	absents := func() (ids []int64) {
		t.Helper()
		l, err := a.Q.ExportAbsences(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range l {
			ids = append(ids, x.MembreID)
		}
		return ids
	}
	marie.Get("/voyages/nouveau")
	marie.PostValeurs("/voyages", v)
	marie.Post("/agenda/absences/2/supprimer", nil)
	if l := absents(); len(l) != 1 || l[0] != 1 {
		t.Fatalf("l'absence de Léa n'est pas retirée : %v", l)
	}
	v["voyageur"] = []string{"1", "2", "3"}
	if code, page := marie.PostValeurs("/voyages/1", v); code != 200 {
		t.Fatalf("%d %s", code, page)
	}
	if l := absents(); len(l) != 2 || l[0] != 1 || l[1] != 3 {
		t.Errorf("absents : membres %v, attendu [1 3] (celle de Léa est revenue)", l)
	}
	// De nouvelles dates : tout est refait, Léa comprise.
	v.Set("au", auj.AddDate(0, 0, 5).Format(formatJour))
	marie.PostValeurs("/voyages/1", v)
	if l := absents(); len(l) != 3 {
		t.Errorf("nouvelles dates : membres %v, attendu les trois", l)
	}
}
