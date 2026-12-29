// SPDX-License-Identifier: GPL-3.0-or-later

package fidelite

import (
	"strings"
	"testing"

	"familycocon/internal/essai"

	"familycocon/internal/donnees"
)

func TestTableCode128(t *testing.T) {
	vus := map[string]bool{}
	for i, m := range motifs128 {
		somme := 0
		for _, c := range m {
			somme += int(c - '0')
		}
		attendu := 11
		if i == fin128 {
			attendu = 13
		}
		if somme != attendu {
			t.Errorf("symbole %d (%s) : %d modules", i, m, somme)
		}
		if vus[m] {
			t.Errorf("symbole %d en double", i)
		}
		vus[m] = true
	}
}

// decoder128 relit les largeurs produites (aller-retour) et vérifie la clé.
func decoder128(t *testing.T, l []int) string {
	t.Helper()
	parMotif := map[string]int{}
	for i, m := range motifs128 {
		parMotif[m] = i
	}
	var vals []int
	for i := 0; i+6 <= len(l)-7; i += 6 {
		var b strings.Builder
		for _, w := range l[i : i+6] {
			b.WriteByte(byte('0' + w))
		}
		v, ok := parMotif[b.String()]
		if !ok {
			t.Fatalf("motif inconnu %s", b.String())
		}
		vals = append(vals, v)
	}
	somme := vals[0]
	for i, v := range vals[1 : len(vals)-1] {
		somme += (i + 1) * v
	}
	if somme%103 != vals[len(vals)-1] {
		t.Fatal("clé de contrôle fausse")
	}
	s, ok := texte128(vals[:len(vals)-1])
	if !ok {
		t.Fatalf("symboles illisibles : %v", vals)
	}
	return s
}

// Carte Intermarché pas lue en caisse (29/12/2026) : un nombre impair de
// chiffres était écrit un chiffre par symbole, avec des barres trop fines.
func TestCode128Court(t *testing.T) {
	for s, symboles := range map[string]int{ // début, données, clé (sans la fin)
		"2501234567890":       1 + 6 + 2 + 1, // six paires, passage au jeu B, un chiffre
		"3250390040012345678": 1 + 9 + 2 + 1,
		"123456":              1 + 3 + 1,
		"AB123456":            1 + 2 + 1 + 3 + 1,
		"A12B":                1 + 4 + 1, // changer de jeu n'y gagnerait rien
		"\x1d9112345":         1 + 1 + 3 + 2 + 1,
		"\x1d91123\x1d4567":   1 + 1 + 2 + 2 + 1 + 1 + 2 + 1,
	} {
		l, err := Code128(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := decoder128(t, l); got != s {
			t.Errorf("%q relu en %q", s, got)
		}
		if n := (len(l) - 7) / 6; n > symboles {
			t.Errorf("%q : %d symboles, %d attendus au plus", s, n, symboles)
		}
	}
	for _, s := range []string{"", "\x1d", "a\nb"} {
		if _, err := Code128(s); err == nil {
			t.Errorf("%q accepté", s)
		}
	}
}

// Toutes les suites courtes de chiffres et de lettres sont relues pareilles.
func TestCode128AllerRetour(t *testing.T) {
	signes := []byte{'1', '2', 'A', FNC1}
	for n := 1; n <= 7; n++ {
		for k := range 1 << (2 * n) {
			b := make([]byte, n)
			for i := range b {
				b[i] = signes[k>>(2*i)&3]
			}
			if Lisible(string(b)) == "" {
				continue
			}
			l, err := Code128(string(b))
			if err != nil {
				t.Fatalf("%q : %v", b, err)
			}
			if got := decoder128(t, l); got != string(b) {
				t.Fatalf("%q relu en %q", b, got)
			}
		}
	}
}

// Le signe invisible d'un code GS1-128 est gardé dans le code, pas à l'écran.
func TestCarteGS1(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/fidelite/nouvelle")
	code, p := marie.Post("/fidelite", map[string]string{"enseigne": "Magasin", "numero": "\x1d910012345678", "format": "code128", "couleur": "1"})
	if code != 200 || strings.Contains(p, "\x1d") || !strings.Contains(p, `<p class="numero-caisse">910012345678</p>`) {
		t.Errorf("page de la carte (%d)", code)
	}
	var n string
	if err := a.DB.QueryRow("SELECT numero FROM cartes").Scan(&n); err != nil || n != "\x1d910012345678" {
		t.Errorf("numéro gardé : %q (%v)", n, err)
	}
	if _, p := marie.Get("/fidelite/1/modifier"); !strings.Contains(p, "value=\"\x1d910012345678\"") {
		t.Error("le signe est perdu en modifiant la carte")
	}
}

func TestCode128(t *testing.T) {
	for _, s := range []string{"FC-2026-0042", "123456", "ab cd", "1234567", "12 34 AB"} {
		l, err := Code128(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := decoder128(t, l); got != s {
			t.Errorf("%q relu en %q", s, got)
		}
	}
	// « 123456 » : jeu C (3 symboles de données) ; clé connue : 105+12+68+168 = 353 → 44.
	l, _ := Code128("123456")
	if len(l) != 6*(1+3+1)+7 {
		t.Fatalf("jeu C non utilisé : %d largeurs", len(l))
	}
	if _, err := Code128("é"); err == nil {
		t.Fatal("caractère non ASCII accepté")
	}
}

func TestEAN13(t *testing.T) {
	// Exemples réels (clé de contrôle connue).
	for _, s := range []string{"4006381333931", "3017620422003", "5901234123457"} {
		if !EstEAN13(s) {
			t.Errorf("%s refusé", s)
		}
		m, err := EAN13(s)
		if err != nil || len(m) != 95 || !strings.HasPrefix(m, "101") || m[45:50] != "01010" {
			t.Errorf("%s : %d modules", s, len(m))
		}
	}
	if EstEAN13("4006381333932") || EstEAN13("400638133393") {
		t.Fatal("EAN faux accepté")
	}
	// 5901234123457 : chiffre 5 → parité LGGLLG ; premier chiffre codé (9) en L.
	m, _ := EAN13("5901234123457")
	if m[3:10] != eanL[9] || m[10:17] != eanG[0] {
		t.Fatal("parité")
	}
	if FormatAuto("3017620422003") != "ean13" || FormatAuto("CARTE-42") != "code128" {
		t.Fatal("format automatique")
	}
	svg, _ := SVG("3017620422003", "ean13")
	if !strings.Contains(string(svg), `class="barre"`) || strings.Contains(string(svg), "style=") {
		t.Fatal("SVG")
	}
}

// PDF417 (Starbucks…) et Aztec : dessinés en image, plus large que haute
// pour le PDF417.
func TestDessinPDF417Aztec(t *testing.T) {
	v := Dessin(donnees.Carte{Numero: "6323725598157482", Format: "pdf417"})
	if v.Probleme != "" || !strings.HasPrefix(string(v.QR), "data:image/png;base64,") || !v.Large {
		t.Fatalf("PDF417 : %+v", v.Probleme)
	}
	v = Dessin(donnees.Carte{Numero: "17049", Format: "aztec"})
	if v.Probleme != "" || v.QR == "" || v.Large {
		t.Fatalf("Aztec : %+v", v.Probleme)
	}
	if !formatValide("pdf417") || !formatValide("aztec") {
		t.Fatal("formats PDF417 / Aztec refusés")
	}
}

// Formats ajoutés : Code 39, Code 93, Codabar, ITF (SVG), Data Matrix (image).
func TestAutresFormats(t *testing.T) {
	for _, c := range []struct {
		format, numero string
		image          bool
	}{
		{"code39", "CARTE-1234", false}, {"code39", "minuscules", false}, {"code93", "FID 98765", false},
		{"codabar", "123456789", false}, {"codabar", "B123B", false}, {"itf", "12345678901234", false},
		{"datamatrix", "Carte fidelite 4242", true},
	} {
		v := Dessin(donnees.Carte{Numero: c.numero, Format: c.format})
		if v.Probleme != "" || (c.image && v.QR == "") || (!c.image && v.SVG == "") {
			t.Errorf("%s %q : %q", c.format, c.numero, v.Probleme)
		}
	}
	// ITF : un nombre pair de chiffres seulement.
	if v := Dessin(donnees.Carte{Numero: "123", Format: "itf"}); v.Probleme == "" {
		t.Error("ITF impair accepté")
	}
}
