// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"net/http"
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// Papiers : réservés aux parents ; la date de fin donne deux échéances
// (renouvellement quelques mois avant, fin de validité).
func TestPapiers(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if code, _ := lea.Get("/papiers"); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("papiers ouverts à un enfant : %d", code)
	}
	fin := essai.Maintenant().AddDate(2, 0, 0).Format("2006-01-02")
	code, page := marie.Post("/papiers", map[string]string{"genre": "passeport", "membre_id": "0", "titulaire": "Mamie",
		"fin": fin, "avance_mois": "3", "numero": "12AB34567"})
	if code != 200 || !strings.Contains(page, "Passeport de Mamie") {
		t.Fatalf("création : %d\n%s", code, page)
	}
	if !strings.Contains(page, "Demander le renouvellement") || !strings.Contains(page, "Fin de validité") {
		t.Fatal("échéances absentes")
	}
	if strings.Contains(page, "Carnet") {
		t.Fatal("papier : pas de carnet attendu")
	}
	id := essai.Trouver(t, page, `action="/papiers/(\d+)/supprimer"`)
	// Sans date de fin : plus d'échéance.
	_, page = marie.Post("/papiers/"+id, map[string]string{"genre": "passeport", "membre_id": "0", "titulaire": "Mamie", "fin": "", "avance_mois": "3"})
	if strings.Contains(page, "Fin de validité") || !strings.Contains(page, "Sans date de fin") {
		t.Fatal("échéances non retirées")
	}
	// Genre inconnu, avance hors bornes : refusés.
	if code, _ := marie.Post("/papiers", map[string]string{"genre": "fusee", "avance_mois": "3"}); code != 400 {
		t.Fatalf("genre inconnu : %d", code)
	}
	if code, _ := marie.Post("/papiers", map[string]string{"genre": "cni", "avance_mois": "40"}); code != 400 {
		t.Fatalf("avance : %d", code)
	}
}

// Santé : une fiche par membre (parents) ; taille et poids notés et
// affichés ; échéances du suivi.
func TestSante(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	if code, _ := lea.Get("/sante"); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Fatalf("santé ouverte à un enfant : %d", code)
	}
	_, page := marie.Get("/sante")
	id := essai.Trouver(t, page, `href="/sante/(\d+)">\s*<span class="grand-emoji">[^<]*</span>\s*<b>Léa`)
	if code, _ := marie.Post("/sante/"+id+"/mesures", map[string]string{"jour": essai.Maintenant().Format("2006-01-02"), "taille": "112,5", "poids": "18,4"}); code != 200 {
		t.Fatalf("mesure : %d", code)
	}
	_, page = marie.Get("/sante/" + id)
	if !strings.Contains(page, "1,13 m") || !strings.Contains(page, "18,4 kg") {
		t.Fatalf("mesure non affichée :\n%s", page)
	}
	if code, _ := marie.Post("/sante/"+id+"/mesures", map[string]string{"jour": essai.Maintenant().Format("2006-01-02")}); code != 400 {
		t.Fatalf("mesure vide acceptée : %d", code)
	}
	if code, _ := marie.Post("/sante/"+id+"/mesures", map[string]string{"jour": essai.Maintenant().Format("2006-01-02"), "poids": "abc"}); code != 400 {
		t.Fatalf("poids invalide accepté : %d", code)
	}
	if code, _ := marie.Get("/sante/999999"); code != http.StatusNotFound {
		t.Fatalf("membre inconnu : %d", code)
	}
}

func TestMetresKilos(t *testing.T) {
	for _, c := range []struct {
		mm   int64
		want string
	}{{850, "85 cm"}, {1120, "1,12 m"}, {1005, "1,01 m"}, {0, ""}} {
		if got := metres(c.mm); got != c.want {
			t.Errorf("metres(%d) = %q, attendu %q", c.mm, got, c.want)
		}
	}
	if got := kilos(18440); got != "18,4 kg" {
		t.Errorf("kilos : %q", got)
	}
}

// Renouvellement dont la date est déjà passée, papier encore valable :
// l'échéance est pour aujourd'hui (pas perdue).
func TestPapierRenouvellementEnRetard(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	fin := essai.Maintenant().AddDate(0, 1, 0).Format("2006-01-02")
	_, page := marie.Post("/papiers", map[string]string{"genre": "cni", "membre_id": "0", "titulaire": "Paul", "fin": fin, "avance_mois": "3"})
	if !strings.Contains(page, "Demander le renouvellement") {
		t.Fatalf("renouvellement perdu :\n%s", page)
	}
}
