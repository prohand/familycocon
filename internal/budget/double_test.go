// SPDX-License-Identifier: GPL-3.0-or-later

package budget

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"familycocon/internal/essai"
)

// Dix envois au même instant : une seule opération.
func TestEnvoisSimultanes(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/budget")
	corps := url.Values{"montant": {"12"}, "categorie": {"courses"}, "libelle": {"Pain"}, "jour": {essai.Maintenant().Format("2006-01-02")}}.Encode()
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest("POST", srv.URL+"/budget", strings.NewReader(corps))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("X-Jeton", marie.Jeton)
			if rep, err := marie.C.Do(req); err == nil {
				_ = rep.Body.Close()
			}
		}()
	}
	wg.Wait()
	if n := compterOps(t, a.Q); n != 1 {
		t.Errorf("%d opérations", n)
	}
}
