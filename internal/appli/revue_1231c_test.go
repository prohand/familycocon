// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"familycocon/web"
)

// Tous les blocs de l'accueil qui se replient sont gardés repliés. Avant :
// covoiturage, poubelles et souvenirs étaient refusés, et se rouvraient à
// chaque page.
func TestTousLesBlocsRepliesGardes(t *testing.T) {
	a, _, n := familleTest(t)
	n.get("/moi")
	blocs := regexp.MustCompile(`data-bloc="([a-z-]+)"`)
	vus := 0
	err := fs.WalkDir(web.Fichiers, "gabarits", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return err
		}
		b, err := fs.ReadFile(web.Fichiers, p)
		if err != nil {
			return err
		}
		for _, m := range blocs.FindAllStringSubmatch(string(b), -1) {
			vus++
			code, _ := n.post("/moi/accueil/replie", map[string]string{"bloc": m[1], "replie": "1"})
			if code != http.StatusNoContent || !contexteDe(t, a, "marie").Replie(m[1]) {
				t.Errorf("%s : bloc « %s » pas gardé replié (%d)", p, m[1], code)
			}
		}
		return nil
	})
	if err != nil || vus < 9 {
		t.Fatalf("%d blocs trouvés, %v", vus, err)
	}
}
