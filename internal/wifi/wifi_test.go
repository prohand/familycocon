// SPDX-License-Identifier: GPL-3.0-or-later

package wifi

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

func TestCode(t *testing.T) {
	for _, x := range []struct {
		w       donnees.Wifi
		attendu string
	}{
		{donnees.Wifi{Nom: "Invites", Cle: "essai-essai"}, "WIFI:T:WPA;S:Invites;P:essai-essai;;"},
		{donnees.Wifi{Nom: `Chez;nous`, Cle: `a:b\c,d"e;f`, Cache: 1}, `WIFI:T:WPA;S:Chez\;nous;P:a\:b\\c\,d\"e\;f;H:true;;`},
		{donnees.Wifi{Nom: "Ouvert"}, "WIFI:T:nopass;S:Ouvert;;"},
	} {
		if s := Code(x.w); s != x.attendu {
			t.Errorf("%s, attendu %s", s, x.attendu)
		}
	}
}

func TestWifi(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/wifi")
	lea.Get("/wifi")
	for nom, x := range map[string]map[string]string{"sans nom": {"cle": "essai-essai"}, "clé courte": {"nom": "A", "cle": "court"}, "nom long": {"nom": strings.Repeat("é", 17)}} {
		if code, _ := marie.Post("/wifi", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	if _, p := marie.Post("/wifi", map[string]string{"nom": "Invites", "cle": "essai-essai"}); !strings.Contains(p, "data:image/png;base64,") || !strings.Contains(p, "essai-essai") {
		t.Fatal("QR code")
	}
	if code, p := lea.Get("/wifi"); code != 200 || !strings.Contains(p, "data:image/png") || strings.Contains(p, `name="cle"`) {
		t.Error("Léa montre le code, sans le changer")
	}
	if code, _ := lea.Post("/wifi", map[string]string{"nom": "X"}); code != http.StatusForbidden {
		t.Errorf("Léa change le Wi-Fi : %d", code)
	}
	// Export de la famille : le nom, jamais la clé.
	if code, p := marie.Get("/famille/export.json"); code != 200 || !strings.Contains(p, "Invites") || strings.Contains(p, "essai-essai") {
		t.Errorf("export : %d", code)
	}
	if _, p := marie.Post("/wifi/supprimer", nil); strings.Contains(p, "data:image/png") {
		t.Error("oublié")
	}
}
