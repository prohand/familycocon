// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import "testing"

// Produit renommé dans le même rayon : l'emoji de l'ancien ne reste pas.
func TestEmojiSuitLeNom(t *testing.T) {
	a, n, id := nouvelleFamille(t)
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Bananes"})
	var pid, rayon, avant, apres string
	if err := a.DB.QueryRow("SELECT id, rayon, emoji FROM produits").Scan(&pid, &rayon, &avant); err != nil {
		t.Fatal(err)
	}
	if code, p := n.Post("/courses/produit/"+pid, map[string]string{"nom": "Zorglub", "rayon": rayon}); code != 200 {
		t.Fatalf("%d %s", code, p)
	}
	if err := a.DB.QueryRow("SELECT emoji FROM produits WHERE nom = 'Zorglub'").Scan(&apres); err != nil || apres == avant {
		t.Errorf("emoji %q → %q %v", avant, apres, err)
	}
}
