// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"testing"

	"familycocon/internal/essai"
)

// « Pas faite » touché deux fois alors que le solde tombe à zéro : la deuxième
// fois ne dit pas « pas d'étoile à retirer ».
func TestPasFaiteDeuxFois(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	marie.Get("/enfants")
	marie.Post("/enfants/missions", map[string]string{"enfant": "2", "titre": "Ranger", "etoiles": "3", "categorie": "menage", "repetition": "jour"})
	marie.Post("/enfants/enfant/2/bonus", map[string]string{"etoiles": "3", "motif": "Cadeau"})
	_, p := marie.Get("/enfants/enfant/2")
	id := essai.Trouver(t, p, "/enfants/missions/(\\d+)/pasfaite")
	marie.Htmx = true
	for i := range 2 {
		if code, p := marie.Post("/enfants/missions/"+id+"/pasfaite", map[string]string{"etoiles": "3"}); code != 200 {
			t.Errorf("fois n° %d : %d %s %s", i+1, code, p, marie.EnTetes.Get("HX-Trigger"))
		}
	}
}
