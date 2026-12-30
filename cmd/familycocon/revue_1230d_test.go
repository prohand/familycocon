// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

func toutRevue1230(t *testing.T) (*appli.App, *essai.Navigateur) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		if err := brancherModules(a); err != nil {
			t.Fatal(err)
		}
	})
	return a, essai.Famille(t, srv)
}

// Écrit sur un iPhone (’), cherché sur un Android ou un ordinateur ('), et
// l'inverse.
func TestRevue1230RechercheApostrophe(t *testing.T) {
	_, marie := toutRevue1230(t)
	auj := essai.Maintenant().Format("2006-01-02")
	for _, x := range []struct{ ecrit, cherche string }{{"Réunion de l’école", "l'école"}, {"Anniversaire d'Anna", "d’Anna"}} {
		marie.Get("/agenda/nouveau")
		marie.Post("/agenda", map[string]string{"titre": x.ecrit, "date": auj})
		marie.Post("/notes", map[string]string{"titre": x.ecrit, "texte": "…"})
		marie.Post("/contacts", map[string]string{"nom": x.ecrit})
		_, p := marie.Get("/chercher?q=" + url.QueryEscape(x.cherche))
		for _, module := range []string{`href="/agenda/`, `href="/notes/`, `href="/contacts/`} {
			if !strings.Contains(p, module) {
				t.Errorf("écrit %q, cherché %q : rien dans %s", x.ecrit, x.cherche, module)
			}
		}
		for _, page := range []string{"/contacts?q=", "/notes?q="} {
			if _, p := marie.Get(page + url.QueryEscape(x.cherche)); strings.Count(p, strings.Fields(x.ecrit)[0]) == 0 {
				t.Errorf("écrit %q, cherché %q : pas sur %s", x.ecrit, x.cherche, page)
			}
		}
	}
}

// Plus de 8 réponses : la page le dit.
func TestRevue1230RechercheCoupee(t *testing.T) {
	_, marie := toutRevue1230(t)
	marie.Get("/taches")
	for i := range 12 {
		if code, _ := marie.Post("/notes", map[string]string{"titre": fmt.Sprintf("Vaccin numero%02d", i), "texte": "…"}); code != 200 {
			t.Fatal(code)
		}
	}
	_, p := marie.Get("/chercher?q=vaccin")
	n := 0
	for i := range 12 {
		if strings.Contains(p, fmt.Sprintf("numero%02d", i)) {
			n++
		}
	}
	if n != 8 || !strings.Contains(p, "Seuls les 8 premiers") {
		t.Errorf("%d notes sur 12, sans le dire", n)
	}
}

// Un plat prévu huit fois cache sa recette dans la recherche.
func TestRevue1230RecetteCachee(t *testing.T) {
	_, marie := toutRevue1230(t)
	marie.Get("/menus")
	if code, p := marie.Post("/menus/recettes", map[string]string{"nom": "Pâtes au pesto", "ingredients": "500 g de pâtes"}); code != 200 {
		t.Fatal(code, p)
	}
	for i := range 8 {
		j := essai.Maintenant().AddDate(0, 0, i).Format("2006-01-02")
		if code, p := marie.Post("/menus/"+j+"/soir", map[string]string{"nom": "Pâtes au beurre"}); code != 200 {
			t.Fatal(code, p)
		}
	}
	_, p := marie.Get("/chercher?q=" + url.QueryEscape("pâtes"))
	if !strings.Contains(p, "Pâtes au pesto") {
		t.Error("la recette « Pâtes au pesto » n'est pas trouvée")
	}
}

// Description tout juste à la limite, avec des retours à la ligne : le
// navigateur compte 1 par retour, mais envoie « \r\n » en multipart.
func TestRevue1230DescriptionALaLimite(t *testing.T) {
	_, marie := toutRevue1230(t)
	texte := strings.Repeat(strings.Repeat("a", 98)+"\n", 20) + strings.Repeat("b", 20) // 2000 pour maxlength
	envoi := strings.ReplaceAll(texte, "\n", "\r\n")
	for _, adresse := range []string{"/taches", "/projets"} {
		marie.Get(adresse)
		code, p := marie.PostFichiers(adresse, map[string]string{"titre": "Ranger", "nom": "Ranger", "description": envoi, "repetition": ""})
		if code >= 400 {
			i := strings.Index(p, "2000")
			t.Errorf("%s : refusé (%d) alors que le champ acceptait : %s", adresse, code, p[max(0, i-60):min(len(p), i+60)])
		}
	}
}

// Carnet de plus de 100 lignes (un fil par repas, une visite…) : la page
// dit que le reste n'est pas montré.
func TestRevue1230CarnetCoupe(t *testing.T) {
	a, marie := toutRevue1230(t)
	marie.Get("/vehicules/nouveau")
	marie.Post("/vehicules", map[string]string{"nom": "Clio"})
	jour := essai.Maintenant()
	for i := range 103 {
		if _, err := a.DB.Exec(`INSERT INTO carnet (famille_id, module, objet_id, jour, libelle, montant, cree_le) VALUES (1, 'vehicules', 1, ?, ?, 1000, 1)`,
			jour.AddDate(0, 0, -i).Format("2006-01-02"), fmt.Sprintf("Entretien numero%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	_, p := marie.Get("/vehicules/1")
	if strings.Contains(p, "numero099") && !strings.Contains(p, "numero102") {
		if !strings.Contains(p, "Les 100 lignes les plus récentes") {
			t.Error("103 lignes : 100 montrées, sans le dire")
		}
	} else {
		t.Error("pas de coupe à 100 ?", strings.Contains(p, "numero099"), strings.Contains(p, "numero102"))
	}
}

// Ordre alphabétique avec accents : « Émile » avant « Zoé ».
func TestRevue1230TriAccents(t *testing.T) {
	_, marie := toutRevue1230(t)
	for _, m := range []struct{ adresse, champ string }{{"/animaux", "nom"}, {"/vehicules", "nom"}, {"/fidelite", "enseigne"}} {
		marie.Get(m.adresse)
		for _, n := range []string{"Zebulon", "Éclair", "Fripon"} {
			marie.Post(m.adresse, map[string]string{m.champ: n, "nom": n, "enseigne": n, "espece": "chat", "code": "123456", "numero": "123456"})
		}
		_, p := marie.Get(m.adresse)
		e, f, z := strings.Index(p, "Éclair"), strings.Index(p, "Fripon"), strings.Index(p, "Zebulon")
		if e < 0 || f < 0 || z < 0 {
			t.Errorf("%s : %d %d %d", m.adresse, e, f, z)
			continue
		}
		if e > f {
			t.Errorf("%s : « Éclair » après « Fripon » (et Zebulon : %v)", m.adresse, e > z)
		}
	}
}
