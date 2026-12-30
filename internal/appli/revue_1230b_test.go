// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"net/http/httptest"
	"testing"
)

// Bouton Retour : htmx redemande la page entière, pas un morceau.
func TestRevueFragmentBoutonRetour(t *testing.T) {
	for entete, veut := range map[string]bool{"": true, "HX-Boosted": false, "HX-History-Restore-Request": false} {
		r := httptest.NewRequest("GET", "/taches/1/commentaires", nil)
		if EstFragment(r) {
			t.Error("sans htmx : jamais un morceau")
		}
		r.Header.Set("HX-Request", "true")
		if entete != "" {
			r.Header.Set(entete, "true")
		}
		if EstFragment(r) != veut {
			t.Errorf("%q : morceau %v", entete, !veut)
		}
	}
}
