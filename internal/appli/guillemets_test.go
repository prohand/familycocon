// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Dans les pages, l'espace des « guillemets » ne se coupe pas.
func TestGuillemetsInsecables(t *testing.T) {
	g, err := ChargerGabarits(fstest.MapFS{
		"base.html":           {Data: []byte(`{{template "contenu" .}}`)},
		"partiels/mot.html":   {Data: []byte(`{{define "mot"}}« partiel »{{end}}`)},
		"pages/essai/un.html": {Data: []byte(`{{define "contenu"}}« page » {{template "mot"}}{{end}}`)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := g.pages["essai/un"].ExecuteTemplate(&b, "contenu", nil); err != nil {
		t.Fatal(err)
	}
	if veut := "«\u00a0page\u00a0» «\u00a0partiel\u00a0»"; b.String() != veut {
		t.Errorf("rendu %q, voulu %q", b.String(), veut)
	}
}
