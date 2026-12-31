// SPDX-License-Identifier: GPL-3.0-or-later

package donnees

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Une liste (sqlc.slice) s'allonge à l'envoi : « IN (?) » devient « IN (?,?,?) ».
// Un argument numéroté écrit après elle (« ?3 ») recevrait alors la deuxième
// valeur de la liste, sans aucune erreur. La liste va donc en dernier.
func TestListeEnDernierArgument(t *testing.T) {
	fichiers, err := filepath.Glob("*_gen.go")
	if err != nil || len(fichiers) == 0 {
		t.Fatal("requêtes introuvables", err)
	}
	requete := regexp.MustCompile("(?s)= `-- name: (\\w+)([^`]*)`")
	apres := regexp.MustCompile(`(?s)/\*SLICE:\w+\*/\?.*\?`)
	for _, f := range fichiers {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range requete.FindAllStringSubmatch(string(b), -1) {
			if apres.MatchString(m[2]) {
				t.Errorf("%s, %s : un argument après la liste (sqlc.slice) : la mettre en dernier", f, m[1])
			}
		}
	}
}
