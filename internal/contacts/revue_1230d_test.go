// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func carteEssai(l ...string) string {
	return "BEGIN:VCARD\r\nVERSION:3.0\r\n" + strings.Join(l, "\r\n") + "\r\nEND:VCARD\r\n"
}

// Les deux parents importent leur carnet : le même numéro, écrit « 06… » chez
// l'un et « +33 6… » chez l'autre, ne fait pas deux fiches ; et on le trouve
// dans les deux écritures.
func TestRevue1230NumeroInternational(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/contacts")
	envoyer := func(s string) string {
		_, p := marie.PostFichiers("/contacts/import", nil, essai.Fichier{Champ: "fichier", Nom: "a.vcf", Contenu: []byte(s)})
		return p
	}
	envoyer(carteEssai("FN:Mamie Jeanne", "TEL;type=CELL:+33 6 12 34 56 78"))
	envoyer(carteEssai("FN:Mamie Jeanne", "TEL;TYPE=CELL:06 12 34 56 78"))
	envoyer(carteEssai("FN:Mamie Jeanne", "TEL;TYPE=CELL:0033612345678"))
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM contacts").Scan(&n); err != nil || n != 1 {
		t.Errorf("Mamie Jeanne : %d fiches (%v)", n, err)
	}
	marie.Post("/contacts", map[string]string{"nom": "Plombier", "telephone": "+33 1 44 55 66 77"})
	if _, p := marie.Get("/contacts?q=" + url.QueryEscape("01 44 55 66 77")); !strings.Contains(p, "Plombier") {
		t.Error("« 01 44 55 66 77 » ne trouve pas « +33 1 44 55 66 77 »")
	}
}

// Nom décomposé (Mac) puis composé : une seule fiche.
func TestRevue1230NomDecompose(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/contacts")
	for _, nom := range []string{"Hélène", "He\u0301le\u0300ne"} {
		marie.PostFichiers("/contacts/import", nil, essai.Fichier{Champ: "fichier", Nom: "a.vcf", Contenu: []byte(carteEssai("FN:"+nom, "TEL:0612345678"))})
	}
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM contacts").Scan(&n); err != nil || n != 1 {
		t.Errorf("Hélène : %d fiches (%v)", n, err)
	}
}

// Une deuxième adresse va dans les notes, comme un numéro en trop.
func TestRevue1230DeuxAdresses(t *testing.T) {
	l, err := lireVCards(t.Context(), strings.NewReader(carteEssai("FN:Léa", "ADR;TYPE=HOME:;;12 rue des Lilas;Lyon;;69000;", "ADR;TYPE=WORK:;;1 place X;Paris;;75001;")))
	if err != nil || len(l) != 1 || !strings.Contains(l[0].notes, "1 place X, 75001 Paris") || strings.Contains(l[0].adresse, "place") {
		t.Errorf("%v %+v", err, l)
	}
}
