// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"testing"

	"familycocon/internal/essai"
)

// Mission « une seule fois » marquée « pas faite » hier, passée à « chaque
// jour » puis remise à « une seule fois » : elle est de nouveau à faire. Le
// retrait d'hier restait celui de « la seule fois », et la mission disparaissait.
func TestMissionPasFaiteAllerRetour(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	une := map[string]string{"enfant": "2", "titre": "Vider le garage", "etoiles": "2", "categorie": "menage"}
	jour := map[string]string{"enfant": "2", "titre": "Vider le garage", "etoiles": "2", "categorie": "menage", "repetition": "jour"}
	marie.Get("/enfants")
	marie.Post("/enfants/missions", une)
	marie.Post("/enfants/enfant/2/bonus", map[string]string{"etoiles": "5", "motif": "Cadeau"})
	marie.Post("/enfants/missions/1/pasfaite", map[string]string{"etoiles": "2"})
	if _, err := a.DB.Exec(`UPDATE etoiles_bonus SET le = le - 86400 WHERE mission_id IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	// Fiche ouverte la veille, enregistrée aujourd'hui.
	marie.Post("/enfants/missions/1", jour)
	marie.Post("/enfants/missions/1", une)
	marie.Get("/enfants/enfant/2")
	var active, retraits int
	if err := a.DB.QueryRow(`SELECT active, (SELECT count(*) FROM etoiles_bonus WHERE mission_id = 1) FROM missions`).Scan(&active, &retraits); err != nil || active != 1 || retraits != 1 {
		t.Errorf("active = %d, %d retrait (%v), attendu 1 et 1 : la mission a disparu", active, retraits, err)
	}
}
