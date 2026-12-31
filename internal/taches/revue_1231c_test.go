// SPDX-License-Identifier: GPL-3.0-or-later

package taches

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Une tâche « une fois » cochée reste cochée jusqu'à minuit, même quand la
// famille a aussi une tâche de tous les jours. Avant : la page la montrait
// encore à faire, et la retoucher ne changeait rien.
func TestTacheUneFoisResteCochee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/taches/nouvelle")
	marie.Post("/taches", map[string]string{"titre": "Appeler le plombier", "repetition": "unique"})
	marie.Post("/taches", map[string]string{"titre": "Mettre la table", "repetition": "jour"})
	u := fmt.Sprintf("/taches/%d", idTache(t, a, "Appeler le plombier"))
	code, page := marie.Post(u+"/faire", nil)
	if code != 200 {
		t.Fatal(code, page)
	}
	_, relue := marie.Get("/taches?pour=0")
	for quand, p := range map[string]string{"juste après": page, "page rechargée": relue} {
		if !strings.Contains(p, `aria-label="Décocher Appeler le plombier"`) {
			t.Errorf("%s : la tâche cochée est montrée à faire", quand)
		}
		if !strings.Contains(p, "J&#39;ai fait Mettre la table") && !strings.Contains(p, "J'ai fait Mettre la table") {
			t.Errorf("%s : l'autre tâche n'est plus à faire", quand)
		}
	}
}
