// SPDX-License-Identifier: GPL-3.0-or-later

package courriel

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"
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
	m, err := Lire(context.Background(), strings.NewReader(multi))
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
	if len(m.Pieces) != 1 || m.Pieces[0].Nom != "facture.pdf" || m.Pieces[0].Num != 1 || len(m.Images) != 0 {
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
	m, err := Lire(context.Background(), strings.NewReader(src))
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
	m, err := Lire(context.Background(), strings.NewReader("From: a@b.fr\nSubject: Coucou\n\nÀ demain !\n"))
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

// pngDe : une image PNG de l × h pixels, en base64.
func pngDe(t *testing.T, l, h int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, l, h))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

// Images : celle placée dans le texte (cid, sans nom) et celle jointe sont
// montrées ; un pixel « mouchard » est ignoré ; Extraire rend la bonne,
// décodée.
func TestImages(t *testing.T) {
	src := "From: a@b.fr\r\nSubject: Photos\r\nContent-Type: multipart/related; boundary=\"rel\"\r\n\r\n" +
		"--rel\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Regarde</p><img src=\"cid:logo\">\r\n" +
		"--rel\r\nContent-Type: image/png\r\nContent-ID: <logo>\r\nContent-Transfer-Encoding: base64\r\n\r\n" + pngDe(t, 40, 30) + "\r\n" +
		"--rel\r\nContent-Type: image/gif\r\nContent-Transfer-Encoding: base64\r\n\r\nR0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==\r\n" +
		"--rel\r\nContent-Type: image/png; name=\"vacances.png\"\r\nContent-Disposition: attachment; filename=\"vacances.png\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" + pngDe(t, 64, 48) + "\r\n" +
		"--rel--\r\n"
	m, err := Lire(context.Background(), strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Images) != 2 || m.Images[0].Nom != "image-1.png" || m.Images[1].Nom != "vacances.png" || m.Images[1].Num != 3 || len(m.Pieces) != 0 {
		t.Fatalf("images : %+v / pièces : %+v", m.Images, m.Pieces)
	}
	if m.Texte != "Regarde" {
		t.Fatalf("texte : %q", m.Texte)
	}
	err = Extraire(context.Background(), strings.NewReader(src), 3, func(p Piece, corps io.Reader) error {
		c, _, err := image.DecodeConfig(corps)
		if err != nil || c.Width != 64 || p.Type != "image/png" {
			t.Fatalf("image extraite : %+v %v %+v", c, err, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Extraire(context.Background(), strings.NewReader(src), 9, func(Piece, io.Reader) error { return nil }); err != ErrIntrouvable {
		t.Fatalf("rang inconnu : %v", err)
	}
}

// Fichier piégé : des mégaoctets d'en-têtes (mail.ReadMessage les gardait
// tous en mémoire) : refusé sans être lu.
func TestEntetesTropLongs(t *testing.T) {
	var b strings.Builder
	b.WriteString("From: a@b.fr\n")
	for i := 0; b.Len() < 2<<20; i++ {
		b.WriteString("X-" + strings.Repeat("a", 10) + ": b\n")
	}
	b.WriteString("\nTexte")
	if _, err := Lire(context.Background(), strings.NewReader(b.String())); err != ErrEntetes {
		t.Fatalf("Lire : %v, voulu ErrEntetes", err)
	}
	if err := Extraire(context.Background(), strings.NewReader(b.String()), 1, func(Piece, io.Reader) error { return nil }); err != ErrEntetes {
		t.Fatalf("Extraire : %v, voulu ErrEntetes", err)
	}
	// Un message normal (en-têtes courts) est toujours lu.
	if m, err := Lire(context.Background(), strings.NewReader(multi)); err != nil || m.Objet == "" {
		t.Fatalf("message normal : %v %q", err, m.Objet)
	}
}

// Des milliers de parties : seules les premières sont parcourues.
func TestPartiesBornees(t *testing.T) {
	var b strings.Builder
	b.WriteString("From: a@b.fr\nContent-Type: multipart/mixed; boundary=x\n\n")
	for i := 0; i < 2000; i++ {
		b.WriteString("--x\nContent-Type: application/octet-stream\nContent-Disposition: attachment; filename=f.bin\n\nabc\n")
	}
	b.WriteString("--x--\n")
	m, err := Lire(context.Background(), strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Pieces) != piecesMax {
		t.Fatalf("%d pièces", len(m.Pieces))
	}
	// Au-delà de partiesMax : introuvable.
	err = Extraire(context.Background(), strings.NewReader(b.String()), partiesMax+10, func(Piece, io.Reader) error { return nil })
	if err != ErrIntrouvable {
		t.Fatalf("pièce %d : %v", partiesMax+10, err)
	}
}

// Images d'Internet (billet et son QR code) : repérées à leur place dans
// le texte ; mouchards, images cachées, petites icônes, cid: et data:
// ignorés. Préférées au texte brut quand le HTML en a.
func TestImagesInternet(t *testing.T) {
	eml := "From: billets@exemple.fr\r\nSubject: Billet\r\nContent-Type: multipart/alternative; boundary=\"b\"\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nVotre billet (texte)\r\n" +
		"--b\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
		`<p>Votre billet</p><img src="https://exemple.fr/qr.png?t=1&amp;x=2" alt="QR code" width="100%">` +
		`<p>Imprimer <img src="https://exemple.fr/icone.png" style="max-width: 100%; width: 15px"></p>` +
		`<img src='http://exemple.fr/logo.png'>` +
		`<img src="https://pisteur.exemple/o.gif" width="1" height="1">` +
		`<img src="https://pisteur.exemple/p.gif" style="display: none">` +
		`<img src="cid:abc"><img src="data:image/png;base64,AAAA"><img data-src="https://x.fr/y.png">` +
		`<img src="javascript:alert(1)"><img src="https://exemple.fr/a b.png">` +
		"<p>\x00 0 \x00 Fin</p>\r\n--b--\r\n"
	m, err := Lire(context.Background(), strings.NewReader(eml))
	if err != nil {
		t.Fatal(err)
	}
	if m.Distantes != 2 || len(m.Morceaux) != 5 {
		t.Fatalf("morceaux : %+v", m.Morceaux)
	}
	if m.Morceaux[0].Texte != "Votre billet" || m.Morceaux[1].Adresse != "https://exemple.fr/qr.png?t=1&x=2" || m.Morceaux[1].Nom != "QR code" ||
		m.Morceaux[2].Texte != "Imprimer" || m.Morceaux[3].Adresse != "https://exemple.fr/logo.png" || m.Morceaux[3].Nom != "Image" ||
		m.Morceaux[4].Texte != "0 Fin" {
		t.Fatalf("morceaux : %+v", m.Morceaux)
	}
	if m.Texte != "Votre billet\nImprimer\n0 Fin" {
		t.Fatalf("texte : %q", m.Texte)
	}
	// Sans image d'Internet : le texte brut reste préféré.
	m, _ = Lire(context.Background(), strings.NewReader(strings.Replace(eml, "<img", "<x", -1)))
	if m.Texte != "Votre billet (texte)" || m.Distantes != 0 {
		t.Fatalf("texte brut : %q %+v", m.Texte, m.Morceaux)
	}
}

// Places : l'attente d'une place s'arrête avec la requête, et Extraire rend
// la sienne avant l'envoi de la pièce au navigateur.
func TestPlaces(t *testing.T) {
	// Toutes les places prises : une requête abandonnée n'attend pas.
	var rendre []func()
	for range cap(places) {
		l, err := prendrePlace(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		rendre = append(rendre, l)
	}
	ctx, annuler := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer annuler()
	debut := time.Now()
	if _, err := Lire(ctx, strings.NewReader(multi)); err == nil || time.Since(debut) > 5*time.Second {
		t.Fatalf("attente sans fin : %v", err)
	}
	for _, l := range rendre {
		l()
		l() // deux fois : sans effet
	}
	if len(places) != 0 {
		t.Fatalf("%d places encore prises", len(places))
	}
	// Pendant f (copie vers le navigateur), toutes les places sont libres.
	src := "From: a@b.fr\r\nSubject: P\r\nContent-Type: multipart/mixed; boundary=\"b\"\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nSalut\r\n" +
		"--b\r\nContent-Type: application/pdf; name=\"a.pdf\"\r\n\r\n%PDF-1.4\r\n--b--\r\n"
	err := Extraire(context.Background(), strings.NewReader(src), 1, func(Piece, io.Reader) error {
		if len(places) != 0 {
			t.Errorf("place gardée pendant l'envoi (%d prises)", len(places))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(places) != 0 {
		t.Fatalf("%d places encore prises après Extraire", len(places))
	}
}
