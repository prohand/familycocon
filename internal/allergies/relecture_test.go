// SPDX-License-Identifier: GPL-3.0-or-later

package allergies

import (
	"strings"
	"testing"
)

// Phrases de tous les jours dans « Santé » et « Allergies » : une alerte
// oubliée est pire qu'une alerte de trop.
func TestPhrasesCourantes(t *testing.T) {
	noms := func(l []terme) string {
		var out []string
		for _, x := range l {
			out = append(out, x.nom)
		}
		return strings.Join(out, ", ")
	}
	for texte, veut := range map[string]string{
		"N'est plus allergique aux œufs mais toujours à l'arachide": "arachide",
		"Plus allergique au lait, mais allergique au soja":          "soja",
		"Pas d'allergie, mais asthme":                               "",
		"Arachide, lait : allergique":                               "arachide, lait",
		"Ne pas donner de lait, allergique":                         "lait",
		"Boit du lait, allergique aux œufs":                         "œuf",
		"Aime le lait. Allergique":                                  "",
		"Arachide, lait : pas allergique":                           "",
		"Allergie croisée bouleau - pomme - noisette":               "fruits à coque",
		"Pas d'autre allergie que le lait":                          "lait",
		"Aucune allergie alimentaire. Allergique aux poils de chat": "",
	} {
		if l := noms(lireSante(texte)); l != veut {
			t.Errorf("santé %q : %q, attendu %q", texte, l, veut)
		}
	}
	for texte, veut := range map[string]string{
		"Kiwi.Sésame":                 "kiwi, sésame",
		"noix de St.Jacques, moules":  "mollusques, mollusques",
		"pas de noix, pas d'arachide": "fruits à coque, arachide",
		"RAS":                         "",
	} {
		if l := noms(lireChamp(texte)); l != veut {
			t.Errorf("champ %q : %q, attendu %q", texte, l, veut)
		}
	}
}
