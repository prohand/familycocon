// SPDX-License-Identifier: GPL-3.0-or-later

package riche

import (
	"strings"
	"testing"
)

// Une adresse écrite dans un texte simple garde ses « _ » ; pas de lien dans
// le texte d'un lien.
func TestAdresses(t *testing.T) {
	if s := Echapper("voir https://exemple.fr/a_b_c et *gras*"); s != `voir https://exemple.fr/a_b_c et \*gras\*` {
		t.Errorf("échappé : %s", s)
	}
	h := string(HTML("[https://exemple.fr/un](https://exemple.fr/deux)", Options{}))
	if strings.Count(h, "<a ") != 1 || !strings.Contains(h, "exemple.fr/deux") {
		t.Errorf("lien dans un lien : %s", h)
	}
	if h := string(HTML("[<script>](javascript:alert(1))", Options{})); strings.Contains(h, "<script") || strings.Contains(h, "href=\"javascript") {
		t.Errorf("lien dangereux : %s", h)
	}
}
