// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"context"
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
	if _, p := marie.Get("/papiers/nouveau"); !strings.Contains(p, `value="passeport" data-avance="6"`) {
		t.Error("passeport : rappel conseillé 6 mois avant")
	}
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
	id := essai.Trouver(t, page, `href="/sante/(\d+)">\s*<span class="avatar grand c\d+" aria-hidden="true">L</span>\s*<b>Léa`)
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
	for _, x := range []map[string]string{{"poids": "abc"}, {"poids": "nan"}, {"taille": "inf"}, {"taille": "1,12"}} {
		x["jour"] = essai.Maintenant().Format("2006-01-02")
		if code, _ := marie.Post("/sante/"+id+"/mesures", x); code != 400 {
			t.Fatalf("mesure invalide acceptée %v : %d", x, code)
		}
	}
	if code, _ := marie.Get("/sante/999999"); code != http.StatusNotFound {
		t.Fatalf("membre inconnu : %d", code)
	}
}

func TestMetresKilos(t *testing.T) {
	for _, c := range []struct {
		mm   int64
		want string
	}{{850, "85 cm"}, {1120, "1,12 m"}, {1005, "1,01 m"}, {996, "1,00 m"}, {994, "99 cm"}, {0, ""}} {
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

// Papier supprimé : son document part au ménage et le papier suivant (qui
// reprend son id) ne le montre pas. Membre retiré : ses mesures et les
// documents de sa fiche santé partent aussi (il est désactivé, pas supprimé).
func TestPapiersSanteDocumentsDetaches(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	_, page := marie.Post("/papiers", map[string]string{"genre": "passeport", "membre_id": "0", "titulaire": "Mamie", "avance_mois": "3"})
	id := essai.Trouver(t, page, `action="/papiers/(\d+)/supprimer"`)
	scan := essai.Fichier{Champ: "fichier", Nom: "passeport.pdf", Contenu: []byte("%PDF-1.4\n%%EOF\n")}
	if code, _ := marie.PostFichiers("/joints/papiers/"+id, map[string]string{"retour": "/papiers/" + id}, scan); code != 200 {
		t.Fatalf("envoi du document : %d", code)
	}
	marie.Post("/papiers/"+id+"/supprimer", nil)
	_, page = marie.Post("/papiers", map[string]string{"genre": "cni", "membre_id": "0", "titulaire": "Papi", "avance_mois": "3"})
	if id2 := essai.Trouver(t, page, `action="/papiers/(\d+)/supprimer"`); id2 != id {
		t.Logf("id non repris (%s, %s) : le test vérifie quand même le ménage", id, id2)
	}
	if strings.Contains(page, "passeport.pdf") {
		t.Fatal("le nouveau papier montre le document du papier supprimé")
	}

	// Santé : mesure et document de Léa, puis Léa quitte la famille.
	_, page = marie.Get("/sante")
	idLea := essai.Trouver(t, page, `href="/sante/(\d+)">\s*<span class="avatar grand c\d+" aria-hidden="true">L</span>\s*<b>Léa`)
	marie.Post("/sante/"+idLea+"/mesures", map[string]string{"jour": essai.Maintenant().Format("2006-01-02"), "poids": "18,4"})
	if code, _ := marie.PostFichiers("/joints/sante/"+idLea, map[string]string{"retour": "/sante/" + idLea}, scan); code != 200 {
		t.Fatalf("envoi du document santé : %d", code)
	}
	if code, _ := marie.Post("/famille/membres/"+idLea+"/retirer", nil); code != 200 {
		t.Fatalf("retrait de Léa : %d", code)
	}
	a.EffacerJointsOrphelins(context.Background())
	var n, m int
	if err := a.DB.QueryRow("SELECT count(*) FROM pieces_jointes").Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d document(s) restés (%v)", n, err)
	}
	if err := a.DB.QueryRow("SELECT count(*) FROM sante_mesures").Scan(&m); err != nil || m != 0 {
		t.Fatalf("%d mesure(s) restée(s) (%v)", m, err)
	}
}
