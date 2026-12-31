// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

// La recherche (🔍) trouve aussi une fiche quand Contacts est éteint :
// Prestataires, Adresses et Anniversaires montrent ces mêmes fiches.
func TestRechercheSansContacts(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/contacts/nouveau")
	marie.Post("/contacts", map[string]string{"nom": "Martin Dupuis", "pro": "1", "metier": "Plombier"})
	marie.Post("/contacts", map[string]string{"nom": "Mamie Dupuis", "adresse": "1 rue des Lilas"})
	for _, x := range []struct {
		modules       string
		martin, mamie int // combien de fois la fiche est proposée
	}{
		{"contacts,adresses,anniversaires,prestataires", 1, 1}, // pas de doublon
		{"prestataires", 1, 0},                                 // Prestataires seul : les pros seulement
		{"adresses", 1, 1},
		{"anniversaires,prestataires", 1, 1},
		{"courses", 0, 0},
	} {
		if _, err := a.DB.Exec("UPDATE familles SET modules = ?", x.modules); err != nil {
			t.Fatal(err)
		}
		_, p := marie.Get("/chercher?q=dupuis")
		if n, k := strings.Count(p, `href="/contacts/1"`), strings.Count(p, `href="/contacts/2"`); n != x.martin || k != x.mamie {
			t.Errorf("%s : Martin (plombier) %d fois, Mamie %d fois ; attendu %d et %d", x.modules, n, k, x.martin, x.mamie)
		}
	}
}
