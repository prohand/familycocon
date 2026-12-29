// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"slices"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Un nom de plus de 80 lettres, importé deux fois : un seul contact.
func TestImportNomLong(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/contacts")
	carte := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:" + strings.Repeat("Association ", 9) + "\r\nTEL:0612345678\r\nEND:VCARD\r\n"
	for range 2 {
		if code, p := marie.PostFichiers("/contacts/import", nil, essai.Fichier{Champ: "fichier", Nom: "a.vcf", Contenu: []byte(carte)}); code != 200 {
			t.Fatalf("%d %s", code, p)
		}
	}
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM contacts WHERE nom LIKE 'Association%'").Scan(&n); err != nil || n != 1 {
		t.Errorf("%d contacts %v", n, err)
	}
}

// Fusion : un texte sans numéro dans une case de téléphone n'est pas perdu.
func TestFusionTexteSansNumero(t *testing.T) {
	g := donnees.Contact{Telephone: "06 12 34 56 78"}
	reste := numerosFusion(&g, donnees.Contact{Telephone: "voir Marie", TelFixe: "0612345678", TelTravail: "Voir marie "})
	if !slices.Contains([]string{g.TelFixe, g.TelTravail}, "voir Marie") || len(reste) != 0 {
		t.Errorf("%+v %q", g, reste)
	}
	g = donnees.Contact{Telephone: "1", TelFixe: "2", TelTravail: "3"}
	if reste := numerosFusion(&g, donnees.Contact{TelFixe: "poste interne"}); !slices.Equal(reste, []string{"poste interne"}) {
		t.Errorf("cases pleines : %q", reste)
	}
}
