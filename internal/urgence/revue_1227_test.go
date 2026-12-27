// SPDX-License-Identifier: GPL-3.0-or-later

package urgence

import (
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Une fiche vieille de deux ans dit son année : elle a l'air à jour sinon.
func TestFicheAncienneDitLAnnee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/urgence/modifier")
	marie.Post("/urgence", map[string]string{"adresse": "1 rue des Lilas"})
	ancien := essai.Maintenant().AddDate(-2, 0, 0)
	if _, err := a.DB.Exec("UPDATE urgence SET modifie_le = ?", ancien.Unix()); err != nil {
		t.Fatal(err)
	}
	_, p := marie.Get("/urgence")
	if _, s, _ := strings.Cut(p, "Mise à jour le "); !strings.Contains(s[:min(60, len(s))], strconv.Itoa(ancien.Year())) {
		t.Errorf("sans l'année : %.60s", s)
	}
}
