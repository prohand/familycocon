// SPDX-License-Identifier: GPL-3.0-or-later

package courriel

import (
	"strings"
	"testing"
)

// Un message courant : multipart (texte + HTML) et un PDF joint, en-têtes
// encodés, texte en quoted-printable.
const multi = "From: =?UTF-8?Q?L=C3=A9a_Martin?= <lea@exemple.fr>\r\n" +
	"To: marie@exemple.fr\r\n" +
	"Subject: =?UTF-8?B?RmFjdHVyZSDDqXTDqQ==?=\r\n" +
	"Date: Tue, 1 Dec 2026 10:30:00 +0100\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=\"ext\"\r\n\r\n" +
	"--ext\r\n" +
	"Content-Type: multipart/alternative; boundary=\"alt\"\r\n\r\n" +
	"--alt\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n\r\n" +
	"Bonjour,=0D=0Avoici la facture de l'=C3=A9t=C3=A9.\r\n" +
	"--alt\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n\r\n" +
	"<p>Bonjour</p>\r\n" +
	"--alt--\r\n" +
	"--ext\r\n" +
	"Content-Type: application/pdf; name=\"facture.pdf\"\r\n" +
	"Content-Disposition: attachment; filename=\"facture.pdf\"\r\n" +
	"Content-Transfer-Encoding: base64\r\n\r\n" +
	"JVBERi0xLjQK\r\n" +
	"--ext--\r\n"

func TestMultipart(t *testing.T) {
	m, err := Lire(strings.NewReader(multi))
	if err != nil {
		t.Fatal(err)
	}
	if m.De != "Léa Martin <lea@exemple.fr>" || m.A != "marie@exemple.fr" || m.Objet != "Facture été" {
		t.Fatalf("en-têtes : %+v", m)
	}
	if m.Date.IsZero() || m.Date.Day() != 1 {
		t.Fatalf("date : %v", m.Date)
	}
	if !strings.Contains(m.Texte, "facture de l'été") || strings.Contains(m.Texte, "<p>") {
		t.Fatalf("texte : %q", m.Texte)
	}
	if len(m.Pieces) != 1 || m.Pieces[0] != "facture.pdf" {
		t.Fatalf("pièces : %v", m.Pieces)
	}
}

// HTML seul, en windows-1252 (déclaré latin-1) : réduit à son texte, sans
// script ni style.
func TestHTMLLatin1(t *testing.T) {
	src := "From: banque@exemple.fr\nSubject: Relev\xe9\nContent-Type: text/html; charset=iso-8859-1\n\n" +
		"<html><head><style>p{color:red}</style></head><body><script>alert(1)</script>" +
		"<p>Votre relev\xe9 est disponible&nbsp;: 12&nbsp;\x80</p><ul><li>un</li><li>deux</li></ul>" +
		"<a href=\"https://exemple.fr\">Voir</a></body></html>\n"
	m, err := Lire(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.Texte, "alert") || strings.Contains(m.Texte, "color") || strings.Contains(m.Texte, "<") {
		t.Fatalf("HTML mal réduit : %q", m.Texte)
	}
	if !strings.Contains(m.Texte, "Votre relevé est disponible : 12 €") || !strings.Contains(m.Texte, "• un\n") || !strings.Contains(m.Texte, "Voir") {
		t.Fatalf("texte : %q", m.Texte)
	}
}

// Message simple, sans MIME : le corps tel quel.
func TestSimple(t *testing.T) {
	m, err := Lire(strings.NewReader("From: a@b.fr\nSubject: Coucou\n\nÀ demain !\n"))
	if err != nil || m.Texte != "À demain !" || m.Objet != "Coucou" {
		t.Fatalf("%+v %v", m, err)
	}
}

func TestDebut(t *testing.T) {
	for _, c := range []struct {
		debut string
		ok    bool
	}{
		{"Return-Path: <a@b.fr>\r\nReceived: …", true},
		{"From - Tue Dec 01 2026\nFrom: a@b.fr", true},
		{"\xef\xbb\xbfFrom: a@b.fr", true},
		{"<html><script>x</script>", false},
		{"bonjour tout le monde", false},
		{"", false},
	} {
		if Debut([]byte(c.debut)) != c.ok {
			t.Errorf("Debut(%q) != %v", c.debut, c.ok)
		}
	}
}
