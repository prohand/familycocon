// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Semaine en cours : les jours passés sont repliés sur une ligne ; le lien
// « Aujourd'hui » n'est là que pour revenir d'une autre semaine.
func TestJoursPassesEtAujourdhui(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	maintenant := essai.Maintenant()
	passes := int(maintenant.Weekday()+6) % 7 // depuis lundi
	retour := `">Aujourd'hui</a>`

	_, page := marie.Get("/agenda")
	if n := strings.Count(page, " passe\"") + strings.Count(page, " passe vide\""); n != passes {
		t.Errorf("%d jours passés, attendu %d", n, passes)
	}
	if replies := strings.Contains(page, `class="jours-passes"`); replies != (passes > 0) {
		t.Errorf("repli des jours passés : %v, attendu %v", replies, passes > 0)
	}
	if strings.Contains(page, retour) {
		t.Error("lien « Aujourd'hui » alors qu'on y est déjà")
	}

	// Une autre semaine : entière, avec le lien pour revenir.
	_, page = marie.Get("/agenda?date=" + maintenant.AddDate(0, 0, -14).Format("2006-01-02"))
	if strings.Contains(page, `class="jours-passes"`) || strings.Contains(page, " passe vide\"") {
		t.Error("une semaine passée doit rester entière")
	}
	if !strings.Contains(page, retour) {
		t.Error("lien « Aujourd'hui » absent d'une autre semaine")
	}

	// Mois : pas de lien pour ce mois-ci, un lien pour les autres.
	if _, page = marie.Get("/agenda?vue=mois"); strings.Contains(page, retour) {
		t.Error("mois en cours : lien « Aujourd'hui » en trop")
	}
	if _, page = marie.Get("/agenda?vue=mois&date=2020-05-01"); !strings.Contains(page, retour) {
		t.Error("autre mois : lien « Aujourd'hui » absent")
	}
}
