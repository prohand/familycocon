// SPDX-License-Identifier: GPL-3.0-or-later

package enfants

import (
	"strconv"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Règle d'argent de poche arrêtée puis remise le même jour : un seul
// versement.
func TestPochePasDeDoubleVersement(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	var n int64
	if err := a.DB.QueryRow(`SELECT id FROM membres WHERE nom = 'Léa'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	id, auj := strconv.FormatInt(n, 10), essai.Maintenant().Format("2006-01-02")
	regle := map[string]string{"montant": "3", "frequence": "semaine", "depuis": auj}
	marie.Get("/enfants")
	marie.Post("/enfants/poche/"+id+"/regle", regle)
	marie.Get("/enfants/enfant/" + id)
	marie.Post("/enfants/poche/"+id+"/regle", map[string]string{"montant": "0", "frequence": "semaine", "depuis": auj})
	marie.Post("/enfants/poche/"+id+"/regle", regle)
	_, p := marie.Get("/enfants/enfant/" + id)
	if k := strings.Count(p, "Argent de poche de la semaine"); k != 1 {
		t.Fatalf("%d versements, 1 attendu", k)
	}
}

// Mission « une fois » marquée pas faite : plus dans la liste le lendemain.
func TestMissionUneFoisPasFaiteArchivee(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	var n int64
	if err := a.DB.QueryRow(`SELECT id FROM membres WHERE nom = 'Léa'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(n, 10)
	marie.Get("/enfants")
	marie.Post("/enfants/missions", map[string]string{"enfant": id, "titre": "Vider le garage", "etoiles": "2", "categorie": "menage", "repetition": ""})
	marie.Post("/enfants/enfant/"+id+"/bonus", map[string]string{"etoiles": "5", "motif": "Cadeau"})
	_, p := marie.Get("/enfants/enfant/" + id)
	mission := essai.Trouver(t, p, `/enfants/missions/(\d+)/pasfaite`)
	if code, _ := marie.Post("/enfants/missions/"+mission+"/pasfaite", map[string]string{"etoiles": "2"}); code != 200 {
		t.Fatalf("pas faite : %d", code)
	}
	if _, p := lea.Get("/enfants"); !strings.Contains(p, "Vider le garage") {
		t.Fatal("disparue le jour même (l'annulation n'est plus possible)")
	}
	// Le lendemain : le retrait est daté de la veille.
	if _, err := a.DB.Exec(`UPDATE etoiles_bonus SET le = le - 86400`); err != nil {
		t.Fatal(err)
	}
	lea.Get("/enfants")
	var active int
	if err := a.DB.QueryRow(`SELECT active FROM missions WHERE id = ?`, mission).Scan(&active); err != nil || active != 0 {
		t.Fatalf("mission encore là le lendemain (%d, %v)", active, err)
	}
}
