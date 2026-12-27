// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"fmt"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/essai"
)

// Double envoi : la même mesure n'est notée qu'une fois.
func TestMesureDoubleEnvoi(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/sante/1")
	v := map[string]string{"jour": essai.Maintenant().Format("2006-01-02"), "taille": "112", "poids": "18,4"}
	marie.Post("/sante/1/mesures", v)
	marie.Post("/sante/1/mesures", v)
	v["poids"] = "18,5" // corrigée tout de suite : une autre mesure
	marie.Post("/sante/1/mesures", v)
	var n int
	if err := a.DB.QueryRow("SELECT count(*) FROM sante_mesures").Scan(&n); err != nil || n != 2 {
		t.Errorf("%d mesures, 2 attendues (%v)", n, err)
	}
}

// Garantie finie, « Fin de garantie » jamais cochée : repliée dans la liste,
// elle ne laisse pas non plus une alerte sans fin sur la tuile de l'accueil.
func TestTuileGarantieFinie(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	jour := func(n int) string { return essai.Maintenant().AddDate(0, 0, n).Format("2006-01-02") }
	marie.Get("/garanties/nouvelle")
	marie.Post("/garanties", map[string]string{"nom": "Drone", "achat": jour(-800), "garantie_mois": "24"})
	if _, err := a.DB.Exec(`INSERT INTO echeances (famille_id, module, objet_id, libelle, jour, repetition_mois, cree_le) VALUES (1, 'garanties', 1, 'Fin de garantie', ?, 0, 1)`, jour(-70)); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/"); strings.Contains(p, "⏰ Fin de garantie") {
		t.Error("tuile : alerte d'une garantie finie")
	}
	// Son entretien, lui, est toujours annoncé.
	marie.Post("/suivi/garanties/1/echeances", map[string]string{"libelle": "Entretien", "jour": jour(2)})
	if _, p := marie.Get("/"); !strings.Contains(p, "⏰ Entretien") {
		t.Error("tuile : entretien")
	}
}

// Kilomètres « du … au … » : comptés jour par jour, comme les litres.
func TestKilometresDesDates(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/vehicules/nouveau")
	marie.Post("/vehicules", map[string]string{"nom": "Clio", "genre": "voiture"})
	mois := essai.Maintenant().AddDate(0, -1, -essai.Maintenant().Day()+1).Format("2006-01")
	avant := essai.Maintenant().AddDate(0, -3, 0).Format("2006-01-02")
	for _, x := range []struct {
		jour string
		km   int64
	}{{avant, 10000}, {mois + "-05", 10300}, {mois + "-12", 10800}, {mois + "-25", 11500}} {
		if _, err := a.Q.AjouterCarnet(t.Context(), donnees.AjouterCarnetParams{FamilleID: 1, Module: modVehicules, ObjetID: 1, Jour: x.jour, Libelle: "Plein", Km: x.km, Litres: 3000}); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct {
		du, au string
		km     int64
	}{{"-10", "-15", 500}, {"-01", "-28", 1500}, {"-20", "-28", 700}} {
		_, p := marie.Get(fmt.Sprintf("/vehicules/1?onglet=chiffres&periode=dates&du=%s&au=%s", mois+x.du, mois+x.au))
		if !strings.Contains(p, ">"+appli.Milliers(x.km)+" km<") {
			t.Errorf("du %s au %s : %d km attendus", x.du, x.au, x.km)
		}
	}
}
