// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"familycocon/internal/essai"
)

// Deux parents (ou deux onglets) changent le fuseau au même moment.
func TestRevueFuseauDeuxFois(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/agenda/nouveau")
	marie.Post("/agenda", map[string]string{"titre": "Vacances", "date": "2027-02-10", "journee": "1"})
	rates := 0
	fuseaux := []string{"America/Martinique", "Europe/Paris"}
	for i := range 10 {
		vers := fuseaux[i%2]
		if _, err := a.DB.Exec(`UPDATE familles SET fuseau = ?`, fuseaux[(i+1)%2]); err != nil {
			t.Fatal(err)
		}
		avant, _ := time.LoadLocation(fuseaux[(i+1)%2])
		if _, err := a.DB.Exec(`UPDATE evenements SET debut = ?, fin = ?`, time.Date(2027, 2, 10, 0, 0, 0, 0, avant).Unix(), time.Date(2027, 2, 11, 0, 0, 0, 0, avant).Unix()); err != nil {
			t.Fatal(err)
		}
		marie.Get("/famille")
		var g sync.WaitGroup
		for range 2 {
			g.Add(1)
			go func() {
				defer g.Done()
				marie.Post("/famille/reglages", map[string]string{"nom": "Martin", "fuseau": vers, "devise": "EUR"})
			}()
		}
		g.Wait()
		var debut int64
		_ = a.DB.QueryRow(`SELECT debut FROM evenements`).Scan(&debut)
		apres, _ := time.LoadLocation(vers)
		if d := time.Unix(debut, 0).In(apres).Format("2006-01-02 15:04"); d != "2027-02-10 00:00" {
			rates++
			t.Logf("essai %d : la journée du 10/02 commence le %s (%s)", i, d, vers)
		}
	}
	if rates > 0 {
		t.Errorf("%d fois sur 10, la journée entière est décalée deux fois", rates)
	}
	_ = io.Discard
	_ = http.StatusOK
}
