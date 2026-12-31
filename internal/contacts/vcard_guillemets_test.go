// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"strings"
	"testing"
)

// vCard 4 : « : » et « ; » dans un paramètre entre guillemets (étiquette
// d'adresse, RFC 6350) ne sont pas la fin du nom ni un nouveau paramètre.
func TestVCardGuillemets(t *testing.T) {
	carte := "BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Zoé Petit\r\n" +
		"ADR;LABEL=\"Zoé Petit : 3 rue des Lilas; Lyon\";TYPE=home:;;3 rue des Lilas;Lyon;;69003;France\r\nEND:VCARD\r\n"
	l, err := lireVCards(t.Context(), strings.NewReader(carte))
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	if voulu := "3 rue des Lilas\n69003 Lyon\nFrance"; l[0].adresse != voulu {
		t.Errorf("adresse %q, attendu %q", l[0].adresse, voulu)
	}
}
