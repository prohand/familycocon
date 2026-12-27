// SPDX-License-Identifier: GPL-3.0-or-later

package riche

import (
	"strings"
	"testing"
)

// Un « < » qui n'ouvre pas une balise ne fait pas perdre le texte collé.
func TestCollageInferieurGarde(t *testing.T) {
	for texte, attendu := range map[string]string{
		"**Dose** : 5 ml si poids < 10 kg, 7 ml si > 10 kg":           "**Dose** : 5 ml si poids < 10 kg, 7 ml si > 10 kg",
		"**Site** : <https://exemple.fr/a_b>":                         "**Site** : https://exemple.fr/a_b",
		"**Contact** : Jean <jean@exemple.fr>":                        "**Contact** : Jean <jean@exemple.fr>",
		`<p class="x">un <span style="color:red">mot</span></p><br/>`: "un mot",
		"<!-- caché --><o:p>**un**</o:p><!DOCTYPE html>":              "**un**",
		"<ul>\n<li>pain</li></ul>":                                    "- pain",
	} {
		if got := DepuisCollage(texte); got != attendu {
			t.Errorf("DepuisCollage(%q) = %q, attendu %q", texte, got, attendu)
		}
	}
}

// Une adresse avec des parenthèses (Wikipédia) reste entière dans un lien.
func TestLienAvecParentheses(t *testing.T) {
	const u = "https://fr.wikipedia.org/wiki/Mercure_(planète)"
	h := string(HTML("voir [Mercure]("+u+") ici", Options{}))
	if !strings.Contains(h, `href="`+u+`"`) || !strings.Contains(h, ">Mercure</a> ici") {
		t.Errorf("lien coupé : %s", h)
	}
	if s := Simple("voir [Mercure](" + u + ") ici"); s != "voir Mercure ici" {
		t.Errorf("texte simple : %q", s)
	}
	// Une parenthèse jamais fermée : comme avant ; une autour du lien aussi.
	for texte, attendu := range map[string]string{
		"[a](https://a.fr/(b) c":        `<a href="https://a.fr/(b" target="_blank" rel="noopener noreferrer">a</a> c`,
		"([a](https://a.fr/b)) c":       `(<a href="https://a.fr/b" target="_blank" rel="noopener noreferrer">a</a>) c`,
		"[a](https://a.fr/(b) et (c) d": `<a href="https://a.fr/(b" target="_blank" rel="noopener noreferrer">a</a> et (c) d`,
	} {
		if h := string(HTML(texte, Options{})); !strings.Contains(h, attendu) {
			t.Errorf("%q : %s", texte, h)
		}
	}
}
