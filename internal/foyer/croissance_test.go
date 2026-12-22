// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestGrandi(t *testing.T) {
	m := func(jour string, mm int64) donnees.SanteMesure { return donnees.SanteMesure{Jour: jour, TailleMm: mm} }
	l := []donnees.SanteMesure{m("2026-12-01", 1180), m("2026-10-01", 0), m("2026-06-01", 1130), m("2026-01-01", 1100)}
	for notees, veut := range map[string]string{"2026-06-15": "5 cm de plus", "2026-02-01": "8 cm de plus", "2026-12-10": "", "2025-01-01": ""} {
		if got := grandi(l, notees); !strings.HasPrefix(got, veut) || (veut == "" && got != "") {
			t.Errorf("tailles notées le %s : %q", notees, got)
		}
	}
	if got := grandi([]donnees.SanteMesure{m("2026-12-01", 1130), m("2026-06-01", 1100)}, "2026-07-01"); got != "" {
		t.Errorf("3 cm : %q", got)
	}
}

func TestCourbesDeCroissance(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/sante/2")
	if _, p := marie.Post("/sante/2/mesures", map[string]string{"jour": "2025-01-10", "taille": "110", "poids": "18,4"}); strings.Contains(p, "g-ligne") {
		t.Error("courbe avec un seul point")
	}
	_, p := marie.Post("/sante/2/mesures", map[string]string{"jour": "2026-01-10", "taille": "116"})
	if strings.Count(p, "g-ligne") != 1 || strings.Contains(p, "g-moyenne") || !strings.Contains(p, "10/01/2026 : 1,16 m") {
		t.Error("courbe de la taille, sans moyenne, et pas de courbe du poids")
	}
}
