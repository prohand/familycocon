// SPDX-License-Identifier: GPL-3.0-or-later

package habitudes

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Page restée ouverte après minuit : « J'ai fait » d'hier ne compte pas pour
// aujourd'hui, « une fois de moins » non plus.
func TestHabitudePageDeLaVeille(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/habitudes/nouvelle")
	marie.Post("/habitudes", map[string]string{"nom": "Lire", "repetition": "jour", "cible": "2"})
	auj, hier := repetition.CleJour(essai.Maintenant()), repetition.CleJour(essai.Maintenant().AddDate(0, 0, -1))
	for _, page := range []string{"/habitudes", "/"} {
		if _, p := marie.Get(page); !strings.Contains(p, `"jour": "`+auj+`"`) {
			t.Errorf("%s : le bouton n'envoie pas le jour montré", page)
		}
	}
	nombre := func() (n int) {
		if err := a.DB.QueryRow("SELECT COALESCE(sum(nombre), 0) FROM habitudes_jours WHERE jour = ?", auj).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, x := range []struct {
		geste, jour string
		code, reste int
	}{
		{"plus", hier, http.StatusConflict, 0}, {"plus", auj, http.StatusOK, 1},
		{"moins", hier, http.StatusConflict, 1}, {"moins", auj, http.StatusOK, 0},
	} {
		code, _ := marie.Post("/habitudes/1/"+x.geste, map[string]string{"jour": x.jour})
		if n := nombre(); code != x.code || n != x.reste {
			t.Errorf("%s, page du %s : réponse %d, %d fois aujourd'hui (attendu %d, %d)", x.geste, x.jour, code, n, x.code, x.reste)
		}
	}
}
