// SPDX-License-Identifier: GPL-3.0-or-later

package rangements

import (
	"html"
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// « Carton #4 » : la page d'un endroit se recharge (un autre membre change
// quelque chose) avec le bon nom, pas « Plus rien ici ».
func TestRechargerNomSpecial(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/rangements/nouveau")
	for _, lieu := range []string{"Carton #4", "Garage & cave", "Boîte + bac"} {
		_, p := marie.Post("/rangements", map[string]string{"quoi": "Guirlandes", "lieu": lieu})
		u, err := url.Parse(html.UnescapeString(essai.Trouver(t, p, `id="maj" hx-get="([^"]*)"`)))
		if err != nil || u.Query().Get("lieu") != lieu {
			t.Errorf("%s : %q %v", lieu, u, err)
			continue
		}
		if _, p := marie.Get(u.RequestURI()); !strings.Contains(p, "Guirlandes") || strings.Contains(p, "Plus rien ici") {
			t.Errorf("%s : objets perdus", lieu)
		}
	}
}
