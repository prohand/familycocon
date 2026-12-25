// SPDX-License-Identifier: GPL-3.0-or-later

package courses

import (
	"bufio"
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
)

func nouvelleFamille(t *testing.T) (*appli.App, *essai.Navigateur, string) {
	t.Helper()
	a, srv := essai.NouvelleApp(t, Brancher)
	n := essai.Famille(t, srv)
	code, page := n.Get("/courses")
	if code != 200 || !strings.Contains(page, "La liste est vide") {
		t.Fatalf("page courses : %d", code)
	}
	id := essai.Trouver(t, page, `/courses/liste/(\d+)/produits`)
	return a, n, id
}

func TestAjouterCocherVider(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	n.Htmx = true
	code, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "2 baguettes"})
	if code != 200 || !strings.Contains(frag, "Baguettes") || !strings.Contains(frag, "🥖") || strings.Contains(frag, "<html") {
		t.Fatalf("ajout : %d\n%s", code, frag)
	}
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "1 kg de pommes"})
	// Rayon choisi à la main : retenu pour la prochaine fois.
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Truc mystère", "rayon": "maison"})
	_, frag = n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "truc mystère"})
	if strings.Count(frag, `data-rayon="maison"`) != 1 || strings.Contains(frag, `data-rayon="autre"`) {
		t.Fatal("rayon choisi non retenu")
	}
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	if code, frag := n.Post("/courses/produit/"+pid+"/cocher", map[string]string{"pris": "1"}); code != 200 || !strings.Contains(frag, "1 pris sur 3") {
		t.Fatalf("cocher : %d\n%s", code, frag)
	}
	// Cocher deux fois « pris » ne décoche pas.
	if _, frag := n.Post("/courses/produit/"+pid+"/cocher", map[string]string{"pris": "1"}); !strings.Contains(frag, "1 pris sur 3") {
		t.Fatal("double clic : état inversé")
	}
	// L'accueil résume.
	n.Htmx = false
	if _, page := n.Get("/"); !strings.Contains(page, "2 produits à prendre") {
		t.Fatal("résumé de la tuile absent")
	}
	n.Htmx = true
	if _, frag := n.Post("/courses/liste/"+id+"/vider", nil); !strings.Contains(frag, "0 pris sur 2") {
		t.Fatalf("vider :\n%s", frag)
	}
}

func TestModifierProduit(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	n.Htmx = true
	_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Saumon"})
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	if _, frag := n.Get("/courses/produit/" + pid + "/modifier"); !strings.Contains(frag, `class="edition-produit"`) || strings.Contains(frag, "maj-courses") {
		t.Fatal("formulaire de modification absent (ou rechargement automatique actif)")
	}
	if _, frag := n.Post("/courses/produit/"+pid, map[string]string{"nom": "Saumon fumé", "quantite": "4 tranches", "rayon": "frais"}); !strings.Contains(frag, "Saumon fumé") || !strings.Contains(frag, `data-rayon="frais"`) {
		t.Fatalf("modification :\n%s", frag)
	}
	if code, _ := n.Post("/courses/produit/"+pid, map[string]string{"nom": "X", "rayon": "lune"}); code != 400 {
		t.Fatalf("rayon inconnu accepté : %d", code)
	}
}

func TestEnfantNeSupprimePas(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	parent := essai.Famille(t, srv)
	_, page := parent.Get("/courses")
	id := essai.Trouver(t, page, `/courses/liste/(\d+)/produits`)
	lea := essai.Enfant(t, srv, parent, "Léa")
	lea.Get("/courses")
	lea.Htmx = true
	code, frag := lea.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Chocolat"})
	if code != 200 || !strings.Contains(frag, "Chocolat") {
		t.Fatalf("un enfant doit pouvoir ajouter : %d", code)
	}
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	if code, _ := lea.Post("/courses/produit/"+pid+"/supprimer", nil); code != http.StatusForbidden {
		t.Fatalf("suppression par un enfant : %d", code)
	}
	if code, _ := lea.Post("/courses/liste/"+id+"/vider", nil); code != http.StatusForbidden {
		t.Fatalf("vidage par un enfant : %d", code)
	}
	if _, frag := lea.Get("/courses/produit/" + pid + "/modifier"); strings.Contains(frag, "/supprimer") {
		t.Fatal("bouton Supprimer montré à un enfant")
	}
}

func TestAutreFamilleIsolee(t *testing.T) {
	_, srv := essai.NouvelleApp(t, Brancher)
	n := essai.Famille(t, srv)
	_, page := n.Get("/courses")
	id := essai.Trouver(t, page, `/courses/liste/(\d+)/produits`)
	n.Htmx = true
	_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Pain"})
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	// Un inconnu (sans session) ne peut rien faire.
	x := essai.NouveauNavigateur(t, srv)
	x.Htmx = true
	if code, _ := x.Post("/courses/produit/"+pid+"/cocher", map[string]string{"pris": "1"}); code != http.StatusUnauthorized {
		t.Fatalf("sans session : %d", code)
	}
}

func TestModuleDesactive(t *testing.T) {
	_, n, _ := nouvelleFamille(t)
	n.Get("/famille")
	n.Post("/famille/modules", map[string]string{"module_agenda": "1"})
	if code, _ := n.Get("/courses"); code != http.StatusNotFound {
		t.Fatalf("module désactivé accessible : %d", code)
	}
}

// Temps réel : Thomas a la page ouverte, Marie ajoute du pain.
func TestTempsReel(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	_, page := marie.Get("/courses")
	id := essai.Trouver(t, page, `/courses/liste/(\d+)/produits`)

	ctx, annuler := context.WithTimeout(context.Background(), 5*time.Second)
	defer annuler()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/direct", nil)
	rep, err := marie.C.Do(req) // même famille (ici, même navigateur)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	if rep.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("type %q", rep.Header.Get("Content-Type"))
	}
	lecteur := bufio.NewReader(rep.Body)
	// Attendre l'abonnement avant de publier.
	for i := 0; i < 100 && a.Direct.Nombre() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	marie.Htmx = true
	marie.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "pain"})
	for {
		ligne, err := lecteur.ReadString('\n')
		if err != nil {
			t.Fatalf("pas de message reçu : %v", err)
		}
		if strings.HasPrefix(ligne, "data: ") {
			if !strings.Contains(ligne, `"module":"courses"`) || !strings.Contains(ligne, "Marie a ajouté « Pain » 🥖") {
				t.Fatalf("message inattendu : %s", ligne)
			}
			break
		}
	}
}

// Revue : messages et plafonds.
func TestBornesCourses(t *testing.T) {
	a, n, id := nouvelleFamille(t)
	// Quantité trop longue : le message parle bien de la quantité.
	n.Htmx = true
	req := func(champs map[string]string) (int, string) { return n.Post("/courses/liste/"+id+"/produits", champs) }
	if code, _ := req(map[string]string{"produit": strings.Repeat("9", 40) + " kg de farine"}); code != http.StatusBadRequest {
		t.Fatalf("quantité de 40 chiffres acceptée : %d", code)
	}
	if !SaisieValide("2 kg de farine") || SaisieValide(strings.Repeat("a", 81)) || SaisieValide("  ") {
		t.Fatal("SaisieValide")
	}
	// Liste pleine : refus clair.
	if _, err := a.DB.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO produits (liste_id, nom, quantite, rayon, emoji, cree_le) SELECT ?, 'p' || i, '', 'autre', '', 0 FROM n`, produitsMax, id); err != nil {
		t.Fatal(err)
	}
	if code, _ := req(map[string]string{"produit": "Pain"}); code != http.StatusBadRequest {
		t.Fatalf("liste pleine : %d", code)
	}
	// 50 listes au plus (une existe déjà).
	n.Htmx = false
	for i := 1; i < listesMax; i++ {
		if code, _ := n.Post("/courses/listes", map[string]string{"nom": "Liste"}); code != 200 {
			t.Fatalf("liste %d : %d", i+1, code)
		}
	}
	if code, _ := n.Post("/courses/listes", map[string]string{"nom": "De trop"}); code != http.StatusBadRequest {
		t.Fatalf("51e liste acceptée : %d", code)
	}
	// « Ranger » sans htmx : retour à la page, pas un bloc nu.
	if code, page := n.Post("/courses/liste/"+id+"/vider", nil); code != 200 || !strings.Contains(page, "<html") {
		t.Fatalf("vider sans htmx : %d", code)
	}
}

// Un produit ajouté deux fois ne fait qu'une ligne : la quantité est
// complétée, et un produit déjà pris redevient à prendre.
func TestProduitEnDouble(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	n.Htmx = true
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "2 lait"})
	code, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Lait x3"})
	if code != 200 || strings.Count(frag, ">Lait<") > 1 || !strings.Contains(frag, "0 pris sur 1") || !strings.Contains(frag, ">5<") {
		t.Fatalf("doublon : %d\n%s", code, frag)
	}
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	n.Post("/courses/produit/"+pid+"/cocher", map[string]string{"pris": "1"})
	if _, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "lait"}); !strings.Contains(frag, "0 pris sur 1") {
		t.Fatalf("produit pris remis sur la liste : pas à prendre\n%s", frag)
	}
}

func TestAdditionner(t *testing.T) {
	cas := [][3]string{{"2", "3", "5"}, {"500 g", "250 g", "750 g"}, {"", "2", "2"}, {"2", "", "2"},
		{"2", "1 kg", "2 + 1 kg"}, {"un gros paquet", "deux petits sachets", "un gros paquet + deux petits sachets"},
		{"500 g", "1 kg", "1,5 kg"}, {"1,5 kg + 500 g", "250 g", "2,25 kg"}, {"1,5 kg", "750 g", "2,25 kg"}, {"2,1 kg", "150 g", "2,25 kg"}, {"50 cl", "1 l", "1,5 l"},
		{"10 cl", "25 ml", "125 ml"}, {"1/2", "1", "1,5"}, {"1/3", "2/3", "1"}, {"1 1/2", "½", "2"}, {"2 + 1 kg", "500 g + 1", "3 + 1,5 kg"},
		{"1 boîte", "1 boîte", "2 boîtes"}, {"2 boîtes", "1 boîte", "3 boîtes"},
		{"un gros paquet + deux petits sachets", "12 g", "un gros paquet + deux petits sachets + …"}, {"un gros paquet + deux petits sachets + …", "3", "un gros paquet + deux petits sachets + …"},
		{strings.Repeat("a", 40), "3", strings.Repeat("a", 36) + " + …"}}
	for _, c := range cas {
		if got := Additionner(c[0], c[1]); got != c[2] {
			t.Errorf("Additionner(%q, %q) = %q, attendu %q", c[0], c[1], got, c[2])
		}
	}
}

// « Les habituels » : les produits ajoutés deux fois ou plus, pas déjà
// sur la liste, en haut du bloc ; un toucher les ajoute ; un parent peut
// oublier une suggestion.
func TestHabituels(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	n.Htmx = true
	for i := 0; i < 2; i++ {
		_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Beurre"})
		pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
		n.Post("/courses/produit/"+pid+"/supprimer", nil)
	}
	_, frag := n.Get("/courses/liste/" + id + "/contenu")
	if !strings.Contains(frag, "Les habituels") || !strings.Contains(frag, `aria-label="Ajouter Beurre"`) {
		t.Fatalf("habituels absents :\n%s", frag)
	}
	// Repliable (état gardé par l'appareil, comme les rayons).
	if !strings.Contains(frag, `<details class="habituels" data-rayon="habituels" open>`) {
		t.Fatal("habituels non repliables")
	}
	// Un toucher : le même chemin que l'ajout ; sur la liste, plus proposé.
	if _, frag = n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Beurre"}); strings.Contains(frag, `aria-label="Ajouter Beurre"`) ||
		!strings.Contains(frag, `aria-label="Beurre"`) {
		t.Fatal("produit déjà sur la liste proposé, ou pas ajouté")
	}
	// Pris (coché) : il revient dans les habituels.
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	if _, frag = n.Post("/courses/produit/"+pid+"/cocher", map[string]string{"pris": "1"}); !strings.Contains(frag, `aria-label="Ajouter Beurre"`) {
		t.Fatal("produit pris absent des habituels")
	}
	n.Htmx = false
	if code, _ := n.Post("/courses/oublier", map[string]string{"nom": "BEURRE"}); code != 200 {
		t.Fatalf("oublier : %d", code)
	}
	if _, page := n.Get("/courses/liste/" + id); strings.Contains(page, `<option value="Beurre">`) {
		t.Fatal("suggestion oubliée toujours proposée")
	}
}

// « Les habituels » : 10 au plus, les plus achetés d'abord.
func TestHabituelsPlafond(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	n.Htmx = true
	noms := []string{"Pain", "Lait", "Oeufs", "Riz", "Pates", "Sucre", "Sel", "Huile", "Farine", "Cafe", "The", "Miel"}
	for k, nom := range noms {
		fois := 2
		if k == len(noms)-1 {
			fois = 4 // le miel : le plus acheté
		}
		for i := 0; i < fois; i++ {
			_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": nom})
			pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
			n.Post("/courses/produit/"+pid+"/supprimer", nil)
		}
	}
	_, frag := n.Get("/courses/liste/" + id + "/contenu")
	if c := strings.Count(frag, `aria-label="Ajouter `); c != souventMax {
		t.Fatalf("%d habituels, attendu %d", c, souventMax)
	}
	// Le miel est le premier bouton (les autres, achetés deux fois, suivent ;
	// lesquels restent dépend de la seconde où ils ont été vus).
	if i := strings.Index(frag, `aria-label="Ajouter `); i < 0 || !strings.HasPrefix(frag[i:], `aria-label="Ajouter Miel"`) {
		t.Fatal("le plus acheté n'est pas en tête")
	}
}

// « Annuler » après la suppression d'un produit ou des produits pris : ils
// reviennent ; trop tard ou d'une autre famille, rien.
func TestAnnulerSuppression(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	n.Htmx = true
	_, frag := n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "3 yaourts"})
	pid := essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	n.Post("/courses/produit/"+pid+"/supprimer", nil)
	annuler := essai.Trouver(t, n.EnTetes.Get("HX-Trigger"), `"annuler":"(/annuler/[0-9a-f]+)"`)
	if code, _ := n.Post(annuler, nil); code != 204 {
		t.Fatalf("annuler : %d", code)
	}
	if _, frag = n.Get("/courses/liste/" + id + "/contenu"); !strings.Contains(frag, "Yaourts") || !strings.Contains(frag, "<small>3</small>") {
		t.Fatalf("produit non remis :\n%s", frag)
	}
	if code, _ := n.Post(annuler, nil); code != 410 {
		t.Fatalf("annulé deux fois : %d", code)
	}
	// Produits pris retirés puis remis (toujours pris).
	pid = essai.Trouver(t, frag, `/courses/produit/(\d+)/cocher`)
	n.Post("/courses/produit/"+pid+"/cocher", map[string]string{"pris": "1"})
	n.Post("/courses/liste/"+id+"/vider", nil)
	annuler = essai.Trouver(t, n.EnTetes.Get("HX-Trigger"), `"annuler":"(/annuler/[0-9a-f]+)"`)
	n.Post(annuler, nil)
	if _, frag = n.Get("/courses/liste/" + id + "/contenu"); !strings.Contains(frag, "1 pris sur 1") {
		t.Fatalf("produits pris non remis :\n%s", frag)
	}
}

// Texte partagé depuis une autre appli : une ligne = un produit.
func TestPartageVersCourses(t *testing.T) {
	_, n, id := nouvelleFamille(t)
	_, page := n.Get("/partager?titre=Ingr%C3%A9dients&texte=" + url.QueryEscape("- 2 oeufs\n• 250 g farine\nhttps://recette.example"))
	if !strings.Contains(page, "Aux courses") || !strings.Contains(page, `action="/courses/partage"`) {
		t.Fatalf("page Partager :\n%s", page)
	}
	if code, _ := n.Post("/courses/partage", map[string]string{"titre": "", "texte": "- 2 oeufs\n• 250 g farine\nhttps://recette.example"}); code != 200 {
		t.Fatalf("partage : %d", code)
	}
	if _, frag := n.Get("/courses/liste/" + id + "/contenu"); !strings.Contains(frag, "Oeufs") || !strings.Contains(frag, "Farine") || strings.Contains(frag, "recette.example") {
		t.Fatalf("produits partagés :\n%s", frag)
	}
}

// Fusions : renommer comme un autre produit de la liste (une seule ligne) ;
// déplacer un produit pris vers une liste où il est à prendre (quantité
// inchangée) ; liste pleine mais produit déjà là (accepté) ; « Annuler »
// d'un produit rajouté entre-temps (pas de doublon).
func TestFusionsProduits(t *testing.T) {
	a, n, id := nouvelleFamille(t)
	n.Htmx = true
	compter := func(nom string) int {
		t.Helper()
		var k int
		if err := a.DB.QueryRow(`SELECT count(*) FROM produits WHERE nom = ?`, nom).Scan(&k); err != nil {
			t.Fatal(err)
		}
		return k
	}
	// Renommer.
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Lait demi-écrémé"})
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "Lait"})
	var idLait string
	if err := a.DB.QueryRow(`SELECT id FROM produits WHERE nom = 'Lait'`).Scan(&idLait); err != nil {
		t.Fatal(err)
	}
	n.Post("/courses/produit/"+idLait, map[string]string{"nom": "Lait demi-écrémé", "quantite": "2", "rayon": "frais"})
	if k := compter("Lait demi-écrémé"); k != 1 {
		t.Fatalf("renommé comme un autre : %d lignes", k)
	}

	// Déplacer un produit pris vers une liste où il est à prendre.
	n.Htmx = false
	n.Post("/courses/listes", map[string]string{"nom": "Drive"})
	var drive string
	if err := a.DB.QueryRow(`SELECT id FROM listes WHERE nom = 'Drive'`).Scan(&drive); err != nil {
		t.Fatal(err)
	}
	n.Htmx = true
	n.Post("/courses/liste/"+drive+"/produits", map[string]string{"produit": "1 beurre"})
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "2 beurre"})
	var idBeurre string
	if err := a.DB.QueryRow(`SELECT id FROM produits WHERE nom = 'Beurre' AND liste_id = ?`, id).Scan(&idBeurre); err != nil {
		t.Fatal(err)
	}
	n.Post("/courses/produit/"+idBeurre+"/cocher", map[string]string{"pris": "1"})
	n.Post("/courses/produit/"+idBeurre, map[string]string{"nom": "Beurre", "quantite": "2", "rayon": "frais", "liste": drive})
	var qte string
	if err := a.DB.QueryRow(`SELECT quantite FROM produits WHERE nom = 'Beurre'`).Scan(&qte); err != nil || qte != "1" || compter("Beurre") != 1 {
		t.Fatalf("beurre pris déplacé : quantité %q, %d ligne(s) (%v)", qte, compter("Beurre"), err)
	}

	// « Annuler » d'un produit rajouté entre-temps.
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "3 yaourts"})
	var idY string
	if err := a.DB.QueryRow(`SELECT id FROM produits WHERE nom = 'Yaourts'`).Scan(&idY); err != nil {
		t.Fatal(err)
	}
	n.Post("/courses/produit/"+idY+"/supprimer", nil)
	annuler := essai.Trouver(t, n.EnTetes.Get("HX-Trigger"), `"annuler":"(/annuler/[0-9a-f]+)"`)
	n.Post("/courses/liste/"+id+"/produits", map[string]string{"produit": "2 yaourts"})
	n.Post(annuler, nil)
	if err := a.DB.QueryRow(`SELECT quantite FROM produits WHERE nom = 'Yaourts'`).Scan(&qte); err != nil || qte != "5" || compter("Yaourts") != 1 {
		t.Fatalf("annuler après un nouvel ajout : quantité %q, %d ligne(s) (%v)", qte, compter("Yaourts"), err)
	}
}
