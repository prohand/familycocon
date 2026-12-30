// SPDX-License-Identifier: GPL-3.0-or-later

package covoiturage

import (
	"testing"

	"familycocon/internal/essai"
)

// Enregistrer sans rien changer : ce trajet suit toujours le tour.
func TestRevueTrajetInchange(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant()
	planTest(t, a.Q, parJour, auj.Format(formatJour))
	for _, x := range []struct {
		qui  string
		veut int
	}{{"2", 0}, {"1", 1}, {"2", 1}} { // demain, c'est à la famille 2
		marie.Post("/covoiturage/1/fois", map[string]string{"jour": auj.AddDate(0, 0, 1).Format(formatJour), "sens": "aller", "qui": x.qui})
		var n int
		if err := a.DB.QueryRow("SELECT count(*) FROM covoiturages_fois").Scan(&n); err != nil || n != x.veut {
			t.Errorf("famille %s : %d exception, attendu %d (%v)", x.qui, n, x.veut, err)
		}
	}
}
