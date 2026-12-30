// SPDX-License-Identifier: GPL-3.0-or-later

package projets

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"familycocon/internal/suivi"
)

// Fiche ouverte, projet supprimé par un autre : sa mise à jour toute seule
// reçoit un message, pas une page entière qui viderait la fiche.
func TestRevueFicheSupprimee(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) { Brancher(a, suivi.Brancher(a)) })
	marie := essai.Famille(t, srv)
	code, p := marie.Get("/projets/99")
	if code != http.StatusNotFound || !strings.Contains(p, "plus.") || !strings.Contains(p, "<nav") {
		t.Error("ouverte à la main : la page d'erreur")
	}
	marie.Htmx = true
	if code, p := marie.Get("/projets/99"); code != http.StatusNotFound || p != "" {
		t.Errorf("bloc : %d, %d octets", code, len(p))
	}
}
