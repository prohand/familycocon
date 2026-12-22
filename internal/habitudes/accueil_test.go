// SPDX-License-Identifier: GPL-3.0-or-later

package habitudes

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func TestAccueilEtRecherche(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/habitudes/nouvelle")
	lea.Get("/habitudes/nouvelle")
	marie.Post("/habitudes", map[string]string{"nom": "Boire de l'eau", "emoji": "💧", "repetition": "jour", "cible": "2"})
	if code, page := lea.Post("/habitudes", map[string]string{"nom": "Lire au calme", "emoji": "📖", "repetition": "jour", "cible": "1"}); code != 200 || !strings.Contains(page, "Lire au calme") {
		t.Fatalf("habitude de Léa : %d", code)
	}
	const bloc = `data-bloc="habitudes"`
	_, page := marie.Get("/")
	if !strings.Contains(page, bloc) || !strings.Contains(page, "0/2") || strings.Contains(page, "Lire au calme") {
		t.Fatal("bloc de l'accueil de Marie")
	}
	// Cochée depuis l'accueil : la ligne seule revient.
	marie.Htmx = true
	if _, l := marie.Post("/habitudes/1/plus", map[string]string{"depuis": "accueil"}); !strings.Contains(l, "1/2") || !strings.Contains(l, `"depuis": "accueil"`) || strings.Contains(l, `id="habitudes"`) {
		t.Fatalf("1re fois : %s", l)
	}
	if _, l := marie.Post("/habitudes/1/plus", map[string]string{"depuis": "accueil"}); !strings.Contains(l, "2/2") || !strings.Contains(l, `class="fait"`) {
		t.Fatalf("2e fois : %s", l)
	}
	marie.Htmx = false
	if _, page = marie.Get("/"); strings.Contains(page, bloc) {
		t.Fatal("tout est fait : plus de bloc")
	}
	if _, page = marie.Get("/chercher?q=calme"); !strings.Contains(page, "Lire au calme") || !strings.Contains(page, `href="/habitudes/2"`) {
		t.Fatal("recherche : celle de Léa, vue par sa mère")
	}
	if _, page = lea.Get("/chercher?q=boire"); strings.Contains(page, "Boire de l") {
		t.Fatal("recherche : celle de Marie vue par Léa")
	}
}
