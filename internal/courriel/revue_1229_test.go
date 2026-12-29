// SPDX-License-Identifier: GPL-3.0-or-later

package courriel

import (
	"context"
	"strings"
	"testing"
)

func enParties(genre string, parties ...string) string {
	return "Subject: x\r\nMIME-Version: 1.0\r\nContent-Type: multipart/" + genre + "; boundary=\"" + genre + "\"\r\n\r\n--" + genre + "\r\n" +
		strings.Join(parties, "\r\n--"+genre+"\r\n") + "\r\n--" + genre + "--\r\n"
}

// Mail (iPhone, Mac) coupe le texte autour d'une photo ou d'un PDF : tout est
// montré, pas seulement le début.
func TestTexteApresUnePiece(t *testing.T) {
	const (
		debut = "Content-Type: text/plain\r\n\r\nVoici la photo"
		photo = "Content-Type: application/pdf; name=\"a.pdf\"\r\nContent-Disposition: inline; filename=\"a.pdf\"\r\n\r\n%PDF"
		fin   = "Content-Type: text/plain\r\n\r\nRendez-vous à 14 h"
		pageD = "Content-Type: text/html; charset=utf-8\r\n\r\n<p>Voici <b>la photo</b></p>"
		pageF = "Content-Type: text/html; charset=utf-8\r\n\r\n<p>Rendez-vous à 14 h</p>"
	)
	alternative := strings.SplitN(enParties("alternative", debut, pageD), "MIME-Version: 1.0\r\n", 2)[1]
	for nom, message := range map[string]string{
		"texte":                      enParties("mixed", debut, photo, fin),
		"html":                       enParties("mixed", pageD, photo, pageF),
		"alternative puis texte":     enParties("mixed", alternative, photo, fin),
		"alternative puis page HTML": enParties("mixed", alternative, photo, pageF),
	} {
		m, err := Lire(context.Background(), strings.NewReader(message))
		if err != nil {
			t.Fatal(nom, err)
		}
		if strings.Count(m.Texte, "la photo") != 1 || strings.Count(m.Texte, "Rendez-vous à 14 h") != 1 || len(m.Pieces) != 1 || m.Pieces[0].Num != 1 {
			t.Errorf("%s : %q, %d pièces", nom, m.Texte, len(m.Pieces))
		}
	}
	// Les deux formes d'un même texte ne sont pas mises bout à bout.
	m, _ := Lire(context.Background(), strings.NewReader(enParties("alternative", debut, pageD)))
	if strings.Count(m.Texte, "photo") != 1 {
		t.Errorf("texte en double : %q", m.Texte)
	}
	// Mail (Mac) : le texte entier, puis la page coupée autour du PDF. Rien
	// en double, où que soit le PDF.
	entier := "Content-Type: text/plain\r\n\r\nVoici la photo\r\nRendez-vous à 14 h"
	for _, parties := range [][]string{{pageD, photo, pageF}, {photo, pageD, pageF}} {
		page := strings.SplitN(enParties("mixed", parties...), "MIME-Version: 1.0\r\n", 2)[1]
		m, err := Lire(context.Background(), strings.NewReader(enParties("alternative", entier, page)))
		if err != nil || strings.Count(m.Texte, "la photo") != 1 || strings.Count(m.Texte, "Rendez-vous") != 1 || len(m.Pieces) != 1 {
			t.Errorf("Mail sur Mac : %q %v", m.Texte, err)
		}
	}
	// La limite vaut pour tout le message.
	long := "Content-Type: text/plain\r\n\r\n" + strings.Repeat("a", texteOctets*3/4)
	m, _ = Lire(context.Background(), strings.NewReader(enParties("mixed", long, photo, long, photo, long)))
	if len(m.Texte) > texteOctets+2000 || !strings.Contains(m.Texte, "aaa") {
		t.Errorf("%d octets", len(m.Texte))
	}
}
