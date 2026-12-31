// SPDX-License-Identifier: GPL-3.0-or-later

package contacts

import (
	"strings"
	"testing"

	"familycocon/internal/donnees"
)

// Contact envoyé au téléphone : l'adresse d'un lien de la note part avec lui.
func TestVCardNoteAvecLien(t *testing.T) {
	carte := VCard(donnees.Contact{Nom: "Club", Notes: "**Voir** [les horaires](https://exemple.fr/a_b)"})
	if !strings.Contains(strings.ReplaceAll(carte, "\r\n ", ""), "NOTE:Voir les horaires (https://exemple.fr/a_b)\r\n") {
		t.Errorf("adresse du lien perdue :\n%s", carte)
	}
}
