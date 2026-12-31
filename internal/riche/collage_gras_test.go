// SPDX-License-Identifier: GPL-3.0-or-later

package riche

import (
	"strings"
	"testing"
)

// Du gras sur plusieurs lignes, ou vide (invitations de Google Agenda) : aucun
// signe « ** » ou « ++ » ne reste à l'écran.
func TestCollageGrasSurPlusieursLignes(t *testing.T) {
	for html, attendu := range map[string]string{
		"<b>Programme<br>Matin : piscine</b><br>Fin":             "**Programme**\n**Matin : piscine**\nFin",
		"<html-blob><u></u>Rendez-vous<u></u><br></html-blob>":   "Rendez-vous",
		"<b><p>Un</p><p>Deux</p></b>":                            "**Un**\n**Deux**",
		"<b><ul><li>Bottes</li><li>Gants</li></ul></b>":          "- **Bottes**\n- **Gants**",
		"<i>Lieu : </i>Salle 3 <b>à 9 h</b>":                     "_Lieu :_ Salle 3 **à 9 h**",
		"<b><u>Important</u></b><s>annulé</s> <code>a\nb</code>": "**++Important++**~~annulé~~ `a`\n`b`",
	} {
		obtenu := DepuisCollage(html)
		if obtenu != attendu {
			t.Errorf("%s\n obtenu  %q\n attendu %q", html, obtenu, attendu)
		}
		if h := string(HTML(obtenu, Options{})); strings.Contains(h, "**") || strings.Contains(h, "++") {
			t.Errorf("%s : signes à l'écran : %s", html, h)
		}
	}
}
