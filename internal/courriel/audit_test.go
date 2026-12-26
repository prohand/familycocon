// SPDX-License-Identifier: GPL-3.0-or-later

package courriel

import (
	"context"
	"runtime"
	"strings"
	"testing"
)

// Un message au texte énorme : la fin n'est pas lue, c'est dit, et la
// mémoire demandée reste loin des 128 Mo du conteneur.
func TestTexteEnorme(t *testing.T) {
	for _, typ := range []string{"text/plain; charset=latin1", "text/html; charset=latin1"} {
		src := "From: a@b.fr\r\nSubject: Gros\r\nContent-Type: " + typ + "\r\n\r\nDebut du message " + strings.Repeat("\xe9", 8<<20)
		var avant, apres runtime.MemStats
		runtime.ReadMemStats(&avant)
		m, err := Lire(context.Background(), strings.NewReader(src))
		runtime.ReadMemStats(&apres)
		if err != nil || !m.Coupe || !strings.HasPrefix(m.Texte, "Debut du message") {
			t.Fatalf("%s : %v, coupé %v", typ, err, m.Coupe)
		}
		if mo := (apres.TotalAlloc - avant.TotalAlloc) >> 20; mo > 60 {
			t.Errorf("%s : %d Mo de mémoire demandés", typ, mo)
		}
	}
}

// Un message HTML coupé au milieu d'une balise : la balise n'est pas
// montrée comme du texte.
func TestCoupeDansUneBalise(t *testing.T) {
	src := "From: a@b.fr\r\nContent-Type: text/html\r\n\r\nBonjour <a title=\"" + strings.Repeat("x", 2<<20) + "\">fin</a>"
	m, err := Lire(context.Background(), strings.NewReader(src))
	if err != nil || !m.Coupe || m.Texte != "Bonjour" {
		t.Fatalf("%v, coupé %v, %d caractères", err, m.Coupe, len(m.Texte))
	}
}
