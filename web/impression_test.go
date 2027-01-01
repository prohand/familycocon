// SPDX-License-Identifier: GPL-3.0-or-later

package web

import (
	"os"
	"strings"
	"testing"
)

// Sur le papier : ni produit déjà pris, ni flèche, ni « ＋ Prévoir ».
func TestImpression(t *testing.T) {
	b, err := os.ReadFile("statique/app.css")
	if err != nil {
		t.Fatal(err)
	}
	// Le grand bloc d'impression : de son ouverture à sa fermeture.
	_, bloc, ok := strings.Cut(string(b), "@media print {\n")
	if !ok {
		t.Fatal("bloc d'impression absent")
	}
	bloc, _, _ = strings.Cut(bloc, "\n}\n")
	for _, r := range []string{".ligne-produit:has(input:checked)", ".fleche,", ".vide-plat { visibility: hidden; }"} {
		if !strings.Contains(bloc, r) {
			t.Errorf("règle d'impression absente : %s", r)
		}
	}
}
