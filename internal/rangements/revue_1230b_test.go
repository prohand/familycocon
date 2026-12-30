// SPDX-License-Identifier: GPL-3.0-or-later

package rangements

import (
	"testing"

	"familycocon/internal/essai"
)

// Une seule ligne, réservée aux parents : la tuile d'un enfant reste vide.
func TestRevueTuileEnfant(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	essai.Enfant(t, srv, marie, "Léa")
	marie.Post("/rangements", map[string]string{"quoi": "Cadeaux", "lieu": "Grenier", "parents": "1"})
	f, _ := a.Q.FamilleParID(t.Context(), 1)
	mb, _ := a.Q.MembresDeFamille(t.Context(), 1)
	for _, x := range mb {
		if r := (&Module{a: a}).resume(t.Context(), a.NouveauContexte(x, f, "", nil)); r.Vide != (x.Nom == "Léa") {
			t.Errorf("%s : %+v", x.Nom, r)
		}
	}
}
