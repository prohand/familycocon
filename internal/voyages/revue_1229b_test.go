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

// Lea ne part plus / rentree plus tot : son absence est retiree dans l'agenda.
// Une note ajoutee au voyage ne doit pas la remettre.
func TestRevueAbsenceRetiree(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { agenda.Brancher(a); budget.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	auj := essai.Maintenant()
	v := url.Values{"nom": {"Bretagne"}, "du": {auj.AddDate(0, 0, -2).Format(formatJour)}, "au": {auj.AddDate(0, 0, 3).Format(formatJour)}, "voyageur": {"1", "2"}, "emoji": {"🏖️"}}
	marie.Get("/voyages/nouveau")
	marie.PostValeurs("/voyages", v)
	marie.Post("/agenda/absences/2/supprimer", nil)
	l, _ := a.Q.ExportAbsences(t.Context(), 1)
	if len(l) != 1 {
		t.Fatalf("absence pas retiree : %+v", l)
	}
	v.Set("notes", "Code du portail : voir le mail")
	marie.PostValeurs("/voyages/1", v)
	if l, _ = a.Q.ExportAbsences(t.Context(), 1); len(l) != 1 {
		t.Errorf("l'absence de Lea est revenue : %d", len(l))
	}
}

// Voyage commence il y a 5 jours, raccourci : retour hier.
func TestRevueRetourAvance(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) { agenda.Brancher(a); budget.Brancher(a); Brancher(a) })
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	v := url.Values{"nom": {"Bretagne"}, "du": {auj.AddDate(0, 0, -5).Format(formatJour)}, "au": {auj.AddDate(0, 0, 3).Format(formatJour)}, "voyageur": {"1"}, "emoji": {"🏖️"}}
	marie.Get("/voyages/nouveau")
	marie.PostValeurs("/voyages", v)
	v.Set("au", auj.AddDate(0, 0, -1).Format(formatJour))
	marie.PostValeurs("/voyages/1", v)
	if l, _ := a.Q.ExportAbsences(t.Context(), 1); len(l) != 1 {
		t.Errorf("absences passees effacees : %d", len(l))
	}
}
