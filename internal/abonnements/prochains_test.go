// SPDX-License-Identifier: GPL-3.0-or-later

package abonnements

import (
	"strings"
	"testing"
	"time"

	"familycocon/internal/essai"
)

func TestImage(t *testing.T) {
	for _, x := range [][3]string{
		{"📺", "Opérateur/Forfait mobile", "📱"}, {"📺", "Hébergeur/Serveur mail", "🖥️"}, {"📺", "Domaine exemple.fr", "🌐"},
		{"📺", "Électricité", "💡"}, {"📺", "Films", "📺"}, {"🎬", "Internet", "🎬"}, {"📺", "Boxe", "📺"}, {"📺", "", "📺"},
	} {
		if e := image(x[0], x[1]); e != x[2] {
			t.Errorf("%s : %s, attendu %s", x[1], e, x[2])
		}
	}
}

// 30 prochains jours : dans l'ordre des dates, chaque fois comptée, le
// nouveau montant à partir de sa date, rien au-delà ni d'aujourd'hui.
func TestProchains(t *testing.T) {
	auj := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	li := func(nom, freq, debut string, montant int64) Ligne {
		var x Ligne
		x.Libelle, x.ListeAbonnementsRow.Frequence, x.Debut, x.Montant = nom, freq, debut, montant
		return x
	}
	hausse := li("Box", "mois", "2027-01-04", 3000)
	hausse.NouveauMontant, hausse.NouveauLe = 3500, "2027-01-01"
	fini := li("Fini", "mois", "2027-01-10", 9900)
	fini.Fin = "2027-01-05"
	l, total := prochains([]Ligne{hausse, li("Panier", "semaine", "2026-12-29", 100), li("Loin", "annee", "2027-01-26", 5000), li("Dernier", "annee", "2027-01-25", 700),
		li("Retard", "annee", "2026-12-20", 800), fini}, auj)
	var noms []string
	for _, x := range l {
		noms = append(noms, x.Libelle+" "+x.Jour[5:])
	}
	if s := strings.Join(noms, ", "); s != "Panier 12-29, Box 01-04, Panier 01-05, Panier 01-12, Panier 01-19, Dernier 01-25" {
		t.Errorf("prélèvements : %s", s)
	}
	if total != 3500+4*100+700 {
		t.Errorf("total : %d", total)
	}
	if l[0].Date != "Dans 3 jours · 29/12" {
		t.Errorf("date : %s", l[0].Date)
	}
}

// Une seule catégorie : les communs, puis les privés, avec leur total. L'autre
// parent ne voit ni les privés, ni leur montant.
func TestCommunsPuisPerso(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := func(n int) string { return essai.Maintenant().AddDate(0, 0, n).Format("2006-01-02") }
	creer := func(nom, montant, prive string) {
		if code, _ := marie.Post("/abonnements", map[string]string{"nom": nom, "montant": montant, "frequence": "mois", "prochain": jour(3), "prive": prive}); code != 200 {
			t.Fatalf("%s : %d", nom, code)
		}
	}
	creer("Fibre", "40", "")
	creer("Films", "10", "")
	if _, p := marie.Get("/abonnements"); strings.Contains(p, "👪 Communs") || !strings.Contains(p, "30 prochains jours") || !strings.Contains(p, "Dans 3 jours") {
		t.Error("que des communs : une simple liste")
	}
	creer("Serveur", "7", "1")
	_, p := marie.Get("/abonnements")
	if i, j := strings.Index(p, "👪 Communs<small>50,00"), strings.Index(p, "🔒 Perso<small>7,00"); i < 0 || j < i {
		t.Errorf("groupes : %d %d\n%s", i, j, p)
	}
	if !strings.Contains(p, "57,00") {
		t.Error("total")
	}
}
