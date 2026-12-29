// SPDX-License-Identifier: GPL-3.0-or-later

package riche

import (
	"strings"
	"testing"
)

func TestAdressesEtCrochets(t *testing.T) {
	const u = "https://fr.wikipedia.org/wiki/Mercure_(planète)"
	for texte, attendu := range map[string]string{
		"(voir " + u + ")":                "href=\"" + u + "\"",
		"(voir " + u + ").":               "href=\"" + u + "\"",
		"voir " + u:                       "href=\"" + u + "\"",
		"(https://a.fr/b)":                "href=\"https://a.fr/b\"",
		"[1] et [le site](https://a.fr)":  "[1] et <a href=\"https://a.fr\"",
		"[ ] acheter [ça](https://a.fr)":  "acheter <a href=\"https://a.fr\"",
		"[un [deux] trois](https://a.fr)": ">un [deux] trois</a>",
		// Passage collé de Wikipédia, titre entre crochets.
		"pain[\\[1]](https://a.fr/n)":       ">[1]</a>",
		"[\\[Vidéo] Tarte](https://a.fr/n)": ">[Vidéo] Tarte</a>",
		"[1] et [2]":                        "[1] et [2]",
	} {
		if h := string(HTML(texte, Options{})); !strings.Contains(h, attendu) {
			t.Errorf("%q : %s", texte, h)
		}
	}
}
