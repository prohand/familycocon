// SPDX-License-Identifier: GPL-3.0-or-later

package rangements

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Un enfant déplace un carton : ce qui lui est caché suit, sans qu'il le sache.
func TestRevueEnfantDeplaceTout(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	marie.Post("/rangements", map[string]string{"quoi": "Guirlande", "lieu": "Carton 3"})
	marie.Post("/rangements", map[string]string{"quoi": "Cadeau de Léa", "lieu": "Carton 3", "parents": "1"})
	marie.Post("/rangements", map[string]string{"quoi": "Secret", "lieu": "Coffre", "parents": "1"})
	_, p := lea.Post("/rangements/deplacer", map[string]string{"ancien": "Carton 3", "lieu": "Grenier"})
	if strings.Contains(p, "objets déplacés") || strings.Contains(p, "2 objets") {
		t.Error("le nombre trahit l'objet caché")
	}
	lea.Post("/rangements/deplacer", map[string]string{"ancien": "Coffre", "lieu": "Grenier"}) // deviné : rien ne bouge
	for quoi, veut := range map[string]string{"Guirlande": "Grenier", "Cadeau de Léa": "Grenier", "Secret": "Coffre"} {
		var ou string
		if err := a.DB.QueryRow("SELECT lieu FROM rangements WHERE quoi = ?", quoi).Scan(&ou); err != nil || ou != veut {
			t.Errorf("%s : %q, attendu %q (%v)", quoi, ou, veut, err)
		}
	}
}
