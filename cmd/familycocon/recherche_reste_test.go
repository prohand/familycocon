// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

// Plus de 8 réponses : la page dit qu'il en reste, dans tous les modules.
func TestRechercheDitQuIlEnReste(t *testing.T) {
	_, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	marie := essai.Famille(t, srv)
	auj := essai.Maintenant().Format("2006-01-02")
	for i := 1; i <= 10; i++ {
		marie.Post("/budget", map[string]string{"montant": fmt.Sprint(i), "categorie": "loisirs", "libelle": fmt.Sprintf("Piscine %d", i), "jour": auj})
		marie.Post("/cadeaux", map[string]string{"pour": "1", "titre": fmt.Sprintf("Roman %d", i)})
		marie.Post("/prets", map[string]string{"objet": fmt.Sprintf("Perceuse %d", i), "qui": "Marc"})
		marie.Post("/contacts", map[string]string{"nom": fmt.Sprintf("Durand %d", i)})
	}
	for _, q := range []string{"perceuse", "piscine", "roman", "durand"} {
		_, page := marie.Get("/chercher?q=" + q)
		if n := strings.Count(page, `<a class="ligne"`); n != 8 {
			t.Errorf("%s : %d résultats montrés, attendu 8", q, n)
		}
		if !strings.Contains(page, "ajoutez un mot pour trouver les autres") {
			t.Errorf("%s : 10 réponses, 8 montrées, rien ne dit qu'il en reste", q)
		}
	}
}
