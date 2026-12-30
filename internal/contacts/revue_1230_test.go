// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Import : une société ou un numéro sans nom est gardé, un fax ne devient pas
// le portable, une note coupée est dite.
func TestRevueImportVCard(t *testing.T) {
	const d, f = "BEGIN:VCARD\r\nVERSION:3.0\r\n", "END:VCARD\r\n"
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	fichier := d + "FN:Papi\r\nNOTE:" + strings.Repeat("mot ", 700) + "FIN\r\n" + f +
		d + "FN:\r\nN:;;;;\r\nORG:Plomberie Durand\r\nTEL;TYPE=WORK:0122222222\r\n" + f +
		d + "N:;;;;\r\nTEL;TYPE=CELL:0633333333\r\n" + f +
		d + "N:;;;;\r\nEMAIL:info@exemple.fr\r\n" + f +
		d + "N:;;;;\r\n" + f + // vide : ignorée
		"BEGIN:VCARD\r\nVERSION:2.1\r\nN:Durand;Paul\r\nTEL;WORK;VOICE:0144444444\r\nTEL;WORK;FAX:0155555555\r\nBDAY:1990-03-05 00:00:00\r\n" + f
	code, p := marie.PostFichiers("/contacts/import", nil, essai.Fichier{Champ: "fichier", Nom: "a.vcf", Contenu: []byte(fichier)})
	if code >= 400 || !strings.Contains(p, "5 contacts importés") || !strings.Contains(p, "coupées pour 1 contact") {
		t.Errorf("code %d, message absent", code)
	}
	for _, nom := range []string{"Papi", "Plomberie Durand", "0633333333", "info@exemple.fr", "Paul Durand"} {
		var n int
		if err := a.DB.QueryRow("SELECT count(*) FROM contacts WHERE nom = ?", nom).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s : %d fois (%v)", nom, n, err)
		}
	}
	var tel, travail, notes, ne string
	if err := a.DB.QueryRow("SELECT telephone, tel_travail, notes, naissance FROM contacts WHERE nom = 'Paul Durand'").Scan(&tel, &travail, &notes, &ne); err != nil {
		t.Fatal(err)
	}
	if tel != "" || travail != "0144444444" || !strings.Contains(notes, "Fax : 0155555555") || ne != "1990-03-05" {
		t.Errorf("tel %q, travail %q, notes %q, né %q", tel, travail, notes, ne)
	}
}
