// SPDX-License-Identifier: GPL-3.0-or-later

package riche

import "testing"

// Une adresse collée avec du texte mis en forme reste entière : « &section »
// n'est pas « § », « &region » n'est pas « ® ».
func TestCollageAdresseEntiere(t *testing.T) {
	for colle, attendu := range map[string]string{
		"**Réserver** : https://exemple.fr/?id=7&section=2&region=75":      "**Réserver** : https://exemple.fr/?id=7&section=2&region=75",
		`<a href="https://exemple.fr/?id=7&amp;section=2">ici</a>`:         "[ici](https://exemple.fr/?id=7&section=2)",
		"<b>Prix</b> : 3&nbsp;&euro; l&#39;entr&eacute;e, moins de 5 &lt;": "**Prix** : 3 € l'entrée, moins de 5 <",
	} {
		if s := DepuisCollage(colle); s != attendu {
			t.Errorf("%q\nobtenu  %q\nattendu %q", colle, s, attendu)
		}
	}
}

// Markdown d'une autre appli : « #### » devient notre plus petit titre,
// « ***fort*** » du gras italique.
func TestCollageMarkdown(t *testing.T) {
	for colle, attendu := range map[string]string{
		"#### Matériel":           "### Matériel",
		"C'est ***très*** urgent": "C'est **_très_** urgent",
		"**gras** et *penché*":    "**gras** et _penché_",
	} {
		if s := DepuisCollage(colle); s != attendu {
			t.Errorf("%q : %q, attendu %q", colle, s, attendu)
		}
	}
}
