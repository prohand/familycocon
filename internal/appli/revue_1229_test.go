// SPDX-License-Identifier: GPL-3.0-or-later

package appli_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"familycocon/web"
)

// Un lien de téléchargement ne passe jamais par htmx : le fichier (un courriel
// piégé, par exemple) serait mis dans la page.
func TestTelechargementsSansBoost(t *testing.T) {
	lien := regexp.MustCompile("(?s)<a [^>]*\\bdownload\\b[^>]*>")
	n := 0
	err := fs.WalkDir(web.Fichiers, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return err
		}
		b, err := fs.ReadFile(web.Fichiers, p)
		for _, l := range lien.FindAllString(string(b), -1) {
			if n++; !strings.Contains(l, "hx-boost=\"false\"") {
				t.Errorf("%s : %s", p, l)
			}
		}
		return err
	})
	if err != nil || n < 6 {
		t.Errorf("%d liens lus, %v", n, err)
	}
}
