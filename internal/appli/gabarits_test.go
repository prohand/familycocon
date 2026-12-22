// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// Une page ne garde que les morceaux dont elle se sert, même appelés par
// un autre morceau ; un morceau inconnu empêche le démarrage.
func TestGabaritsAlleges(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	fs := fstest.MapFS{
		"base.html":           f(`<p>{{template "contenu" .}}</p>`),
		"partiels/a.html":     f(`{{define "a"}}A{{if .}}{{template "b" .}}{{end}}{{end}}{{define "b"}}[{{.}}]{{end}}{{define "seul"}}S{{.}}{{end}}`),
		"pages/m/une.html":    f(`{{define "contenu"}}{{range .}}{{template "a" .}}{{end}}{{end}}{{define "ligne"}}L{{.}}{{end}}`),
		"pages/m/autre.html":  f(`{{define "contenu"}}rien{{end}}`),
		"pages/m/change.html": f(`{{define "b"}}autre{{end}}{{define "contenu"}}{{template "a" "x"}}{{end}}`),
	}
	g, err := ChargerGabarits(fs, nil)
	if err != nil {
		t.Fatal(err)
	}
	rendu := func(page, bloc string, d any) string {
		t.Helper()
		w := httptest.NewRecorder()
		if err := g.Executer(w, 200, page, bloc, d); err != nil {
			t.Fatal(err)
		}
		return w.Body.String()
	}
	for _, x := range []struct {
		page, bloc string
		d          any
		attendu    string
	}{
		{"m/une", "base.html", []string{"<x>"}, "<p>A[&lt;x&gt;]</p>"}, {"m/une", "ligne", 1, "L1"}, {"m/autre", "base.html", nil, "<p>rien</p>"},
		{"m/autre", "seul", 2, "S2"}, {"m/change", "base.html", nil, "<p>Aautre</p>"},
	} {
		if s := rendu(x.page, x.bloc, x.d); s != x.attendu {
			t.Errorf("%s %s : %q", x.page, x.bloc, s)
		}
	}
	if g.pages["m/autre"].Lookup("a") != nil || g.pages["m/une"].Lookup("seul") != nil {
		t.Error("morceau inutile gardé")
	}
	if err := g.Executer(httptest.NewRecorder(), 200, "m/rien", "base.html", nil); err == nil {
		t.Error("page inconnue")
	}
	fs["pages/m/faux.html"] = f(`{{define "contenu"}}{{template "absent"}}{{end}}`)
	if _, err := ChargerGabarits(fs, nil); err == nil || !strings.Contains(err.Error(), "absent") {
		t.Errorf("morceau inconnu : %v", err)
	}
}
