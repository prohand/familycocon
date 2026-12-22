// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func TestMetriques(t *testing.T) {
	a, srv, _ := familleTest(t)
	lire := func(autorisation string) (int, string) {
		t.Helper()
		r, _ := http.NewRequest("GET", srv.URL+"/metrics", nil)
		if autorisation != "" {
			r.Header.Set("Authorization", autorisation)
		}
		rep, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer rep.Body.Close()
		b, _ := io.ReadAll(rep.Body)
		return rep.StatusCode, string(b)
	}
	for _, x := range []string{"", "Bearer", "Bearer "} {
		if code, _ := lire(x); code != 404 {
			t.Fatalf("sans réglage, %q : %d", x, code)
		}
	}
	jeton := strings.Repeat("jeton-essai-", 3)
	a.Config.JetonMetriques = jeton
	for _, x := range []string{"", "Bearer", "Bearer faux", "Basic " + jeton, jeton, "Bearer " + jeton + "x"} {
		if code, p := lire(x); code != 401 || strings.Contains(p, "familycocon_") {
			t.Errorf("%q : %d", x, code)
		}
	}
	code, p := lire("Bearer " + jeton)
	if code != 200 || strings.Contains(p, "sauvegarde_timestamp") {
		t.Fatalf("bon jeton : %d", code)
	}
	a.noterSauvegarde(t.Context(), EtatSauvegarde{Le: 1766000000, OK: true, Taille: 4096})
	_, p = lire("Bearer " + jeton)
	for _, x := range []string{"familycocon_base_ok 1", "familycocon_sauvegarde_timestamp_seconds 1766000000", "familycocon_sauvegarde_ok 1", "familycocon_sauvegarde_octets 4096",
		`familycocon_requetes_total{classe="5xx"} 0`, `familycocon_notifications_total{resultat="echec"} 0`, "familycocon_memoire_octets "} {
		if !strings.Contains(p, x) {
			t.Errorf("%q absent", x)
		}
	}
	if n := regexp.MustCompile(`requetes_total\{classe="4xx"\} (\d+)`).FindStringSubmatch(p); n == nil || n[1] == "0" {
		t.Errorf("les refus sont comptés : %v", n)
	}
	// Le format : chaque ligne est un commentaire ou « nom{…} valeur ».
	bonne := regexp.MustCompile(`^(# (HELP|TYPE) [a-z_]+ .+|[a-z_]+(\{[a-z]+="[^"]*"(,[a-z]+="[^"]*")*\})? \d+)$`)
	for l := range strings.Lines(p) {
		if !bonne.MatchString(strings.TrimSuffix(l, "\n")) {
			t.Errorf("ligne invalide : %q", l)
		}
	}
	if strings.Contains(p, "Marie") || strings.Contains(p, "Martin") {
		t.Error("un nom dans les mesures")
	}
}
