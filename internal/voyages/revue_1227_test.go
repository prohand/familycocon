// SPDX-License-Identifier: GPL-3.0-or-later

package voyages

import (
	"testing"

	"familycocon/internal/essai"
)

// Des affaires écrites, puis une liste toute prête (même formulaire) : les
// deux vont dans la valise.
func TestTexteEtListeToutePrete(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO voyages (id, famille_id, nom, emoji, du, au, cree_le) VALUES (1, 1, 'Mer', '🧳', '2027-07-01', '2027-07-08', 1)"); err != nil {
		t.Fatal(err)
	}
	marie.Get("/voyages/1")
	marie.Post("/voyages/1/valise", map[string]string{"texte": "Doudou lapin", "modele": modeles[0].Cle})
	var ecrit, tout int
	if err := a.DB.QueryRow("SELECT count(CASE WHEN texte = 'Doudou lapin' THEN 1 END), count(*) FROM voyages_valise").Scan(&ecrit, &tout); err != nil {
		t.Fatal(err)
	}
	if ecrit != 1 || tout != 1+len(modeles[0].Affaires) {
		t.Errorf("écrit : %d, en tout : %d", ecrit, tout)
	}
}
