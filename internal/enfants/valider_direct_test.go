// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Un parent valide directement une mission que l'enfant n'a pas cochée :
// les étoiles sont gagnées tout de suite, une seule fois.
func TestValiderDirectement(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	idLea := ""
	var idLeaN int64
	membres, _ := a.Q.MembresDeFamille(t.Context(), 1)
	for _, m := range membres {
		if m.Nom == "Léa" {
			idLea, idLeaN = strconv.FormatInt(m.ID, 10), m.ID
		}
	}
	solde := func() int64 {
		g, _ := a.Q.EtoilesGagnees(t.Context(), idLeaN)
		b, _ := a.Q.EtoilesBonus(t.Context(), idLeaN)
		return g + b
	}
	marie.Post("/enfants/missions", map[string]string{"enfant": idLea, "titre": "Ranger sa chambre", "etoiles": "3", "categorie": "menage", "repetition": "jour"})
	marie.Post("/enfants/missions", map[string]string{"enfant": idLea, "titre": "Faire son lit", "etoiles": "1", "categorie": "menage", "repetition": "jour"})

	_, p := marie.Get("/enfants/enfant/" + idLea)
	chambre := essai.Trouver(t, p, `(?s)Ranger sa chambre.*?/enfants/missions/(\d+)/valider`)
	lit := essai.Trouver(t, p, `(?s)Faire son lit.*?/enfants/missions/(\d+)/valider`)
	if !strings.Contains(p, "✓ Faite : +3 ⭐") {
		t.Fatal("bouton « Faite » absent")
	}
	// Pas pour l'enfant.
	if _, p := lea.Get("/enfants"); strings.Contains(p, "/valider\"") {
		t.Fatal("bouton montré à l'enfant")
	}
	if code, _ := lea.Post("/enfants/missions/"+chambre+"/valider", nil); code == 200 || solde() != 0 {
		t.Fatal("un enfant valide sa mission")
	}

	marie.Htmx = true
	if code, _ := marie.Post("/enfants/missions/"+chambre+"/valider", nil); code != 200 || solde() != 3 {
		t.Fatalf("validation directe : %d, solde %d", code, solde())
	}
	if !strings.Contains(marie.EnTetes.Get("HX-Trigger"), "+3") {
		t.Fatalf("message : %s", marie.EnTetes.Get("HX-Trigger"))
	}
	// Double envoi : rien de plus ; la carte est validée, l'enfant ne la
	// coche plus.
	marie.Post("/enfants/missions/"+chambre+"/valider", nil)
	if solde() != 3 {
		t.Fatalf("validée deux fois : %d", solde())
	}
	lea.Htmx = true
	if _, frag := lea.Post("/enfants/missions/"+chambre+"/faire", nil); !strings.Contains(frag, "🌟 +3 étoiles !") || solde() != 3 {
		t.Fatalf("mission validée recochée : solde %d", solde())
	}

	// Cochée par l'enfant (à valider) : le parent peut aussi la valider ici.
	lea.Post("/enfants/missions/"+lit+"/faire", nil)
	marie.Post("/enfants/missions/"+lit+"/valider", nil)
	if solde() != 4 {
		t.Fatalf("mission à valider : solde %d", solde())
	}
	// Plus rien à valider chez le parent.
	marie.Htmx = false
	if _, p := marie.Get("/enfants"); strings.Contains(p, "/enfants/validations/") {
		t.Fatal("mission encore à valider")
	}

	// Marquée « pas faite » : plus de validation directe.
	marie.Post("/enfants/missions", map[string]string{"enfant": idLea, "titre": "Devoirs", "etoiles": "2", "categorie": "devoirs", "repetition": "jour"})
	_, p = marie.Get("/enfants/enfant/" + idLea)
	devoirs := essai.Trouver(t, p, `(?s)Devoirs.*?/enfants/missions/(\d+)/valider`)
	marie.Post("/enfants/missions/"+devoirs+"/pasfaite", nil)
	marie.Post("/enfants/missions/"+devoirs+"/valider", nil)
	if solde() != 2 { // 4 − 2
		t.Fatalf("pas faite puis validée : solde %d", solde())
	}
}
