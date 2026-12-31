// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"testing"

	"familycocon/internal/essai"
)

// La même absence envoyée deux fois (réseau coupé) : une seule, une seule
// nouvelle. Une autre raison ou un autre jour : une de plus.
func TestAbsenceEnvoyeeDeuxFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	cle := func(j int) string { return essai.Maintenant().AddDate(0, 0, j).Format("2006-01-02") }
	compter := func(attendu int) {
		t.Helper()
		for _, table := range []string{"absences", "journal"} {
			var n int
			if err := a.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != attendu {
				t.Errorf("%s : %d (%v), attendu %d", table, n, err, attendu)
			}
		}
	}
	f := map[string]string{"membre": "1", "du": cle(2), "au": cle(4), "motif": "déplacement"}
	marie.Post("/agenda/absences", f)
	marie.Post("/agenda/absences", f)
	compter(1)
	f["motif"] = "chez Mamie"
	marie.Post("/agenda/absences", f)
	compter(2)
}
