// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"context"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Une affaire retirée de la valise par erreur se remet, cochée comme avant.
func TestAffaireAnnulable(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx := context.Background()
	if _, err := a.DB.Exec("INSERT INTO voyages (id, famille_id, nom, emoji, du, au, cree_le) VALUES (1, 1, 'Mer', '🧳', '2027-07-01', '2027-07-08', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := a.Q.RemettreAffaire(ctx, donnees.RemettreAffaireParams{VoyageID: 1, Texte: "Doudou", Pret: 1}); err != nil {
		t.Fatal(err)
	}
	lea.Get("/voyages/1")
	lea.Htmx = true
	if code, _ := lea.Post("/voyages/affaires/1/supprimer", nil); code != 200 {
		t.Fatalf("retirer : %d", code)
	}
	annuler := essai.Trouver(t, lea.EnTetes.Get("HX-Trigger"), `"annuler":"(/annuler/[0-9a-f]{32})"`)
	if code, _ := lea.Post(annuler, nil); code != 204 {
		t.Fatalf("annuler : %d", code)
	}
	var texte string
	var pret int
	if err := a.DB.QueryRow("SELECT texte, pret FROM voyages_valise").Scan(&texte, &pret); err != nil || texte != "Doudou" || pret != 1 {
		t.Fatalf("pas remis : %q, %d, %v", texte, pret, err)
	}
}
