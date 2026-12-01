// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Mission « pas faite » : un parent retire des étoiles pour une mission du
// jour que l'enfant n'a pas faite ; une seule fois, jamais sous zéro, et il
// peut annuler.
func TestMissionPasFaite(t *testing.T) {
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
	// Solde de Léa (étoiles des missions validées + bonus et retraits).
	solde := func() int64 {
		g, _ := a.Q.EtoilesGagnees(t.Context(), idLeaN)
		b, _ := a.Q.EtoilesBonus(t.Context(), idLeaN)
		return g + b
	}
	for _, mi := range []struct{ titre, etoiles string }{{"Ranger sa chambre", "3"}, {"Faire ses devoirs", "2"}, {"Faire son lit", "1"}} {
		marie.Post("/enfants/missions", map[string]string{"enfant": idLea, "titre": mi.titre, "etoiles": mi.etoiles, "categorie": "menage", "repetition": "jour"})
	}
	marie.Post("/enfants/enfant/"+idLea+"/bonus", map[string]string{"etoiles": "5", "motif": "Cadeau"})
	if solde() != 5 {
		t.Fatalf("solde de départ : %d", solde())
	}

	_, p := marie.Get("/enfants/enfant/" + idLea)
	chambre := essai.Trouver(t, p, `(?s)Ranger sa chambre.*?/enfants/missions/(\d+)/pasfaite`)
	devoirs := essai.Trouver(t, p, `(?s)Faire ses devoirs.*?/enfants/missions/(\d+)/pasfaite`)
	lit := essai.Trouver(t, p, `(?s)Faire son lit.*?/enfants/missions/(\d+)/pasfaite`)
	if !strings.Contains(p, `value="3"`) {
		t.Fatal("étoiles de la mission non proposées par défaut")
	}
	// L'enfant ne voit pas le bouton et ne peut pas s'en servir.
	if _, p := lea.Get("/enfants"); strings.Contains(p, "/pasfaite") {
		t.Fatal("bouton « Pas faite » montré à l'enfant")
	}
	if code, _ := lea.Post("/enfants/missions/"+chambre+"/pasfaite", nil); code == 200 {
		t.Fatal("un enfant retire des étoiles")
	}

	// Page de Léa vue par Marie (le fragment renvoyé dépend de la page
	// d'où vient la requête : on relit la page).
	pageLea := func() string {
		marie.Htmx = false
		_, p := marie.Get("/enfants/enfant/" + idLea)
		marie.Htmx = true
		return p
	}

	// Pas faite : −2 ⭐ (le parent a choisi 2 au lieu de 3).
	marie.Htmx = true
	code, _ := marie.Post("/enfants/missions/"+chambre+"/pasfaite", map[string]string{"etoiles": "2"})
	p = pageLea()
	if code != 200 || !strings.Contains(p, "Pas faite : −2 ⭐") || solde() != 3 {
		t.Fatalf("pas faite : %d, solde %d\n%s", code, solde(), p)
	}
	if !strings.Contains(p, "/pasfaite/annuler") {
		t.Fatal("bouton « Annuler » absent")
	}
	if !strings.Contains(p, "Pas faite : Ranger sa chambre") {
		t.Fatal("retrait absent de l'historique")
	}
	// Double envoi : rien de plus.
	marie.Post("/enfants/missions/"+chambre+"/pasfaite", map[string]string{"etoiles": "2"})
	if solde() != 3 {
		t.Fatalf("retiré deux fois : %d", solde())
	}
	// L'enfant ne peut plus la cocher aujourd'hui.
	lea.Htmx = true
	if _, frag := lea.Post("/enfants/missions/"+chambre+"/faire", nil); strings.Contains(frag, "Un parent vérifie") || !strings.Contains(frag, "Pas faite") {
		t.Fatalf("mission pas faite cochée :\n%s", frag)
	}

	// Le parent annule : étoiles rendues, l'enfant peut de nouveau la cocher.
	marie.Post("/enfants/missions/"+chambre+"/pasfaite/annuler", nil)
	if strings.Contains(pageLea(), "Pas faite : −") || solde() != 5 {
		t.Fatalf("annulation : solde %d", solde())
	}
	if _, frag := lea.Post("/enfants/missions/"+chambre+"/faire", nil); !strings.Contains(frag, "Un parent vérifie") {
		t.Fatal("mission non cochable après annulation")
	}
	// Cochée (à valider) : plus de retrait possible.
	marie.Post("/enfants/missions/"+chambre+"/pasfaite", nil)
	if solde() != 5 {
		t.Fatalf("retrait sur une mission cochée : %d", solde())
	}

	// Jamais sous zéro : 20 demandées, 5 retirées.
	code, _ = marie.Post("/enfants/missions/"+devoirs+"/pasfaite", map[string]string{"etoiles": "20"})
	if code != 200 || solde() != 0 {
		t.Fatalf("retrait plafonné : %d, solde %d", code, solde())
	}
	if !strings.Contains(marie.EnTetes.Get("HX-Trigger"), "que 5") {
		t.Fatalf("message : %s", marie.EnTetes.Get("HX-Trigger"))
	}
	// Plus d'étoile : refusé.
	if code, _ := marie.Post("/enfants/missions/"+lit+"/pasfaite", nil); code != 400 || solde() != 0 {
		t.Fatalf("retrait sans étoile : %d, solde %d", code, solde())
	}
	// Valeur hors limites.
	if code, _ := marie.Post("/enfants/missions/"+lit+"/pasfaite", map[string]string{"etoiles": "0"}); code != 400 {
		t.Fatalf("0 étoile accepté : %d", code)
	}
}
