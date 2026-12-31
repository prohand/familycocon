// SPDX-License-Identifier: GPL-3.0-or-later

package reserves

import (
	"testing"

	"familycocon/internal/essai"
	"familycocon/internal/repetition"
)

// Fiche ouverte pendant qu'un autre congèle le produit, ou l'ouvre :
// enregistrer le détail ne le remet pas au frigo avec son ancienne date.
func TestFicheOuverteGardeCongeleEtOuvert(t *testing.T) {
	jour := func(n int) string { return repetition.CleJour(essai.Maintenant().AddDate(0, 0, n)) }
	for _, x := range []struct {
		action, lieu, limite, congele string
	}{{"congeler", "congelateur", "", jour(0)}, {"ouvrir", "frigo", jour(3), ""}} {
		a, srv := essai.NouvelleApp(t, Brancher)
		marie := essai.Famille(t, srv)
		paul := essai.Parent(t, srv, marie, "Paul")
		marie.Get("/reserves")
		marie.Post("/reserves", map[string]string{"nom": "Poulet", "lieu": "frigo", "nombre": "1", "limite": jour(5)})
		_, page := marie.Get("/reserves/1")
		paul.Get("/reserves/1")
		if code, p := paul.Post("/reserves/1/"+x.action, map[string]string{"jours": "3"}); code != 200 {
			t.Fatal(code, p)
		}
		v := essai.Formulaire(t, page, "/reserves/1")
		v.Set("detail", "pour 4")
		if code, p := marie.PostValeurs("/reserves/1", v); code != 200 {
			t.Fatal(code, p)
		}
		r, err := a.Q.ReservesFamille(t.Context(), 1)
		if err != nil || len(r) != 1 {
			t.Fatal(err, r)
		}
		if r[0].Lieu != x.lieu || r[0].Limite != x.limite || r[0].CongeleLe != x.congele || r[0].Detail != "pour 4" {
			t.Errorf("%s : %s, limite %q, congelé %q ; attendu %s, %q, %q", x.action, r[0].Lieu, r[0].Limite, r[0].CongeleLe, x.lieu, x.limite, x.congele)
		}
		// Sorti du congélateur exprès : pris.
		_, page = marie.Get("/reserves/1")
		v = essai.Formulaire(t, page, "/reserves/1")
		v.Set("lieu", "placard")
		marie.PostValeurs("/reserves/1", v)
		if r, _ = a.Q.ReservesFamille(t.Context(), 1); r[0].Lieu != "placard" || r[0].CongeleLe != "" {
			t.Errorf("%s : endroit choisi non pris (%s)", x.action, r[0].Lieu)
		}
	}
}
