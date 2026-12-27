// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Recherche par numéro : chaque numéro à part, avec son « + ».
func TestChercherNumeroParNumero(t *testing.T) {
	ct := donnees.Contact{Nom: "Paul", Telephone: "06 12 34 56 78", TelFixe: "+33 1 44 55 66 77"}
	if !correspond(ct, "+331 44 55") {
		t.Error("numéro fixe international introuvable")
	}
	if !correspond(ct, "061234") {
		t.Error("mobile introuvable")
	}
	if correspond(ct, "7833") {
		t.Error("trouvé à cheval sur deux numéros")
	}
}

// Naissance du jour : le jour est celui de la famille, pas celui de Londres.
func TestNaissanceJourDeLaFamille(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	// Un fuseau où ce n'est pas le même jour qu'en UTC, à toute heure.
	fuseau := "Pacific/Kiritimati" // UTC+14
	if time.Now().UTC().Hour() < 10 {
		fuseau = "Pacific/Pago_Pago" // UTC-11
	}
	if _, err := a.DB.Exec(`UPDATE familles SET fuseau = ?`, fuseau); err != nil {
		t.Fatal(err)
	}
	lieu, err := time.LoadLocation(fuseau)
	if err != nil {
		t.Fatal(err)
	}
	auj := time.Now().In(lieu)
	creer := func(nom string, j time.Time) int {
		code, _ := marie.Post("/contacts", map[string]string{"nom": nom, "relation": "famille", "naissance": j.Format("2006-01-02")})
		return code
	}
	if code := creer("Bébé", auj); code != http.StatusOK {
		t.Errorf("né aujourd'hui : %d", code)
	}
	if code := creer("Futur", auj.AddDate(0, 0, 1)); code != http.StatusBadRequest {
		t.Errorf("né demain : %d", code)
	}
}

// Fiche : le bouton SMS ne va jamais vers un numéro fixe.
func TestSmsAuPortableSeulement(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	_, page := marie.Post("/contacts", map[string]string{"nom": "Mamie", "relation": "famille", "tel_fixe": "01 44 55 66 77"})
	if !strings.Contains(page, `href="tel:0144556677"`) || strings.Contains(page, `href="sms:`) {
		t.Error("fixe : bouton Appeler attendu, sans SMS")
	}
	_, page = marie.Post("/contacts", map[string]string{"nom": "Paul", "relation": "ami", "telephone": "06 12 34 56 78", "tel_fixe": "01 44 55 66 78"})
	if !strings.Contains(page, `href="sms:0612345678"`) {
		t.Error("portable : bouton SMS attendu")
	}
}
