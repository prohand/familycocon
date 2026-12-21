// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func TestLienTelZeroEntreParentheses(t *testing.T) {
	for s, v := range map[string]string{
		"+33 (0)6 12 34 56 78": "+33612345678", "(+33) (0) 6 12 34 56 78": "+33612345678",
		"06 12 34 56 78": "0612345678", "0033 (0)612345678": "0033612345678",
	} {
		if l := LienTel(s); l != v {
			t.Errorf("%s : %s, attendu %s", s, l, v)
		}
	}
}

// Fusion : un second numéro qui n'a plus de case libre n'est pas perdu.
func TestFusionSansPerte(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/contacts/nouveau")
	_, page := marie.Post("/contacts", map[string]string{"nom": "Hélène Dupont", "telephone": "06 12 34 56 78", "notes": "Sonner deux fois"})
	garde := essai.Trouver(t, page, `action="/contacts/(\d+)/favori"`)
	_, page = marie.Post("/contacts", map[string]string{"nom": "Hélène Dupont", "telephone": "07 98 76 54 32", "notes": "Allergie aux noix"})
	autre := essai.Trouver(t, page, `action="/contacts/(\d+)/favori"`)
	if code, _ := marie.Post("/contacts/"+garde+"/fusionner", map[string]string{"autre": autre}); code != 200 {
		t.Fatalf("fusion : %d", code)
	}
	_, page = marie.Get("/contacts/" + garde)
	for _, x := range []string{"06 12 34 56 78", "07 98 76 54 32", "Sonner deux fois", "Allergie aux noix"} {
		if !strings.Contains(page, x) {
			t.Errorf("perdu à la fusion : %s", x)
		}
	}
}
