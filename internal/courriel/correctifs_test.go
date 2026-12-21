// SPDX-License-Identifier: GPL-3.0-or-later

package courriel

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

// En-tête sans guillemets : la pièce jointe garde son nom. Marque de début
// de texte : l'objet est lu.
func TestEnTetesMalFormes(t *testing.T) {
	src := "\xef\xbb\xbfSubject: Billets\r\nContent-Type: multipart/mixed; boundary=x\r\n\r\n" +
		"--x\r\nContent-Type: application/pdf; name=Mon billet.pdf\r\nContent-Disposition: attachment; filename=Mon billet.pdf\r\n\r\nabc\r\n--x--\r\n"
	m, err := Lire(context.Background(), strings.NewReader(src))
	if err != nil || m.Objet != "Billets" || len(m.Pieces) != 1 || m.Pieces[0].Nom != "Mon billet.pdf" {
		t.Fatalf("%+v %v", m, err)
	}
}

// En-tête ou balise démesurés : lus vite, sans prendre la mémoire.
func TestCourrielPiege(t *testing.T) {
	piege := strings.Repeat(";a=b", 500_000)
	for nom, src := range map[string]string{
		"en-tête de partie": "Subject: a\r\nContent-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\nContent-Type: text/plain" + piege + "\r\n\r\nabc\r\n--x--\r\n",
		"balise img":        "Subject: a\r\nContent-Type: text/html\r\n\r\n<img src=\"https://exemple.fr/a.png\"" + strings.Repeat(" a=b", 400_000) + ">fin",
	} {
		var avant, apres runtime.MemStats
		runtime.ReadMemStats(&avant)
		debut := time.Now()
		_, _ = Lire(context.Background(), strings.NewReader(src))
		runtime.ReadMemStats(&apres)
		if mo := (apres.TotalAlloc - avant.TotalAlloc) >> 20; mo > 100 || time.Since(debut) > 10*time.Second {
			t.Errorf("%s : %d Mo, %v", nom, mo, time.Since(debut))
		}
	}
}
