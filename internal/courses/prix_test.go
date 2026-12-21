// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"strings"
	"testing"

	"familycocon/internal/essai"
)

func TestPrixLigne(t *testing.T) {
	for _, x := range []struct {
		prix int64
		qte  string
		veut int64
	}{{110, "", 110}, {110, "3", 330}, {250, "500 g", 250}, {250, "2 + 1 kg", 250}, {0, "4", 0}, {99, "0", 99}} {
		if v := PrixLigne(x.prix, x.qte); v != x.veut {
			t.Errorf("PrixLigne(%d, %q) = %d, attendu %d", x.prix, x.qte, v, x.veut)
		}
	}
}

// Prix : saisi avec le crayon, compté dans le total, retenu pour la
// prochaine fois, gardé quand la quantité change ou quand on annule.
func TestPrixEtTotal(t *testing.T) {
	a, n, id := nouvelleFamille(t)
	n.Htmx = true
	_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "2 yaourts"})
	if strings.Contains(frag, "Total estimé") {
		t.Fatal("total montré sans aucun prix")
	}
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	changer := func(champs map[string]string) (int, string) {
		champs["nom"], champs["rayon"] = "Yaourts", "frais"
		return n.Post("/courses/produit/"+pid, champs)
	}
	for _, mauvais := range []string{"abc", "-2", "99999999"} {
		if code, _ := changer(map[string]string{"quantite": "2", "prix": mauvais}); code != 400 {
			t.Errorf("prix %q accepté : %d", mauvais, code)
		}
	}
	if _, frag = changer(map[string]string{"quantite": "2", "prix": "1,50"}); !strings.Contains(frag, "Total estimé <b>3,00\u00a0€</b>") {
		t.Fatalf("total :\n%s", frag)
	}
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Pain"})
	// Sans le champ (page ouverte avant la mise à jour) : le prix reste.
	if _, frag = changer(map[string]string{"quantite": "3"}); !strings.Contains(frag, "4,50\u00a0€") || !strings.Contains(frag, "1 produit sans prix") {
		t.Fatalf("prix perdu :\n%s", frag)
	}
	// Retiré puis « Annuler » : le prix revient ; rajouté plus tard : retenu.
	n.Post("/courses/produit/"+pid+"/supprimer", nil)
	_, frag = n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "yaourt"})
	if !strings.Contains(frag, "Total estimé <b>1,50\u00a0€</b>") {
		t.Fatalf("prix pas retenu :\n%s", frag)
	}
	pid = essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher"\s+hx-vals[^>]*>\s*<span class="coche"></span>\s*<span class="p-emoji">[^<]*</span>\s*<span class="p-nom">Yaourt`)
	// Champ vidé : plus de prix, ni maintenant ni la prochaine fois.
	if _, frag = changer(map[string]string{"quantite": "", "prix": ""}); strings.Contains(frag, "Total estimé") {
		t.Fatalf("prix pas effacé :\n%s", frag)
	}
	var prix int64
	if err := a.DB.QueryRow(`SELECT prix FROM produits_connus WHERE cle = ?`, Cle("Yaourts")).Scan(&prix); err != nil || prix != 0 {
		t.Errorf("prix encore retenu : %d %v", prix, err)
	}
}

// Deux lignes réunies : le prix saisi n'est pas perdu.
func TestPrixFusion(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	n.Htmx = true
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Lait"})
	_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Beurre"})
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher"\s+hx-vals[^>]*>\s*<span class="coche"></span>\s*<span class="p-emoji">[^<]*</span>\s*<span class="p-nom">Beurre`)
	if _, frag = n.Post("/courses/produit/"+pid, map[string]string{"nom": "Lait", "rayon": "frais", "prix": "1,20"}); strings.Count(frag, `class="ligne-produit"`) != 1 || !strings.Contains(frag, "1,20\u00a0€") {
		t.Fatalf("fusion :\n%s", frag)
	}
}

// Au budget : parents seulement ; dépense « courses » du compte commun,
// une seule fois ; produits pris retirés ; « Annuler » défait tout.
func TestCoursesAuBudget(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	n := essai.Famille(t, srv)
	_, page := n.Get("/courses")
	id := essai.Trouver(t, page, `/courses/liste/(\d+)/produits`)
	lea := essai.Enfant(t, srv, n, "Léa")
	n.Get("/courses")
	n.Htmx, lea.Htmx = true, true
	_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Fromage"})
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	n.Post("/courses/produit/"+pid, map[string]string{"nom": "Fromage", "rayon": "frais", "prix": "4,20"})
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Pain"})
	if _, frag = n.Post("/courses/produit/"+pid+"/cocher", map[string]string{"pris": "1"}); !strings.Contains(frag, "Mettre au budget") {
		t.Fatal("bouton « Mettre au budget » absent")
	}
	if _, f := lea.Get("/courses/liste/" + id + "/contenu"); strings.Contains(f, "Mettre au budget") {
		t.Error("bouton montré à un enfant")
	}
	for _, f := range []func() (int, string){
		func() (int, string) { return lea.Get("/courses/liste/" + id + "/budget") },
		func() (int, string) {
			return lea.Post("/courses/liste/"+id+"/budget", map[string]string{"montant": "5"})
		},
	} {
		if code, _ := f(); code != 403 {
			t.Errorf("enfant accepté : %d", code)
		}
	}
	_, frag = n.Get("/courses/liste/" + id + "/budget")
	if !strings.Contains(frag, `name="montant"`) || !strings.Contains(frag, `value="4,20"`) || strings.Contains(frag, "maj-courses") {
		t.Fatalf("formulaire :\n%s", frag)
	}
	if code, _ := n.Post("/courses/liste/"+id+"/budget", map[string]string{"montant": "0"}); code != 400 {
		t.Errorf("montant nul accepté : %d", code)
	}
	envoi := map[string]string{"montant": "38,75", "libelle": "Courses", "retirer": "1"}
	if _, frag = n.Post("/courses/liste/"+id+"/budget", envoi); strings.Contains(frag, "Fromage</") || !strings.Contains(frag, "Pain") {
		t.Fatalf("produits pris pas retirés :\n%s", frag)
	}
	n.Post("/courses/liste/"+id+"/budget", envoi) // double clic
	var nb, montant, perso int64
	var categorie string
	if err := a.DB.QueryRow(`SELECT count(*), max(montant), max(perso_de), max(categorie) FROM operations`).Scan(&nb, &montant, &perso, &categorie); err != nil {
		t.Fatal(err)
	}
	if nb != 1 || montant != 3875 || perso != 0 || categorie != "courses" {
		t.Errorf("opération : %d × %d, compte %d, %q", nb, montant, perso, categorie)
	}
}
