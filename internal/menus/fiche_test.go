// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"familycocon/internal/courses"
	"familycocon/internal/essai"
)

func TestAdapterLigne(t *testing.T) {
	for _, x := range []struct {
		ligne    string
		de, pour int64
		veut     string
	}{
		{"200 g de farine", 4, 6, "300 g de farine"},
		{"200g de farine", 4, 6, "300g de farine"},
		{"1 500 g de farine", 4, 6, "2250 g de farine"},
		{"1\u202f500\u202fg de farine", 4, 6, "2250\u00a0g de farine"},
		{"1 kg de pommes de terre", 4, 6, "1,5 kg de pommes de terre"},
		{"50 cl de crème", 4, 3, "37,5 cl de crème"},
		{"3 œufs", 4, 6, "5 œufs"},
		{"1 oignon", 4, 2, "1/2 oignon"},
		{"1/2 citron", 4, 8, "1 citron"},
		{"½ citron", 2, 6, "1,5 citron"},
		{"1 ½ gousse", 2, 4, "3 gousse"},
		{"2 à 3 gousses d'ail", 4, 8, "4 à 6 gousses d'ail"},
		{"2-3 carottes", 4, 8, "4-6 carottes"},
		{"333 g de sucre", 4, 5, "415 g de sucre"},
		{"Sel", 4, 8, "Sel"},
		{"Une pincée de sel", 4, 8, "Une pincée de sel"},
		{"7up", 4, 8, "7up"},
		{"1/0 truc", 4, 8, "1/0 truc"},
		{"3 œufs", 0, 6, "3 œufs"},
		{"3 œufs", 4, 4, "3 œufs"},
		{"4", 4, 8, "8"},
		{"", 4, 8, ""},
	} {
		if v := adapterLigne(x.ligne, x.de, x.pour); v != x.veut {
			t.Errorf("adapterLigne(%q, %d, %d) = %q, attendu %q", x.ligne, x.de, x.pour, v, x.veut)
		}
	}
	// Une ligne adaptée reste lisible par les courses.
	if nom, q := courses.Analyser(adapterLigne("1 kg de pommes", 4, 6)); nom != "Pommes" || q != "1,5 kg" {
		t.Errorf("courses : %q %q", nom, q)
	}
}

// ficheDe : crée une recette et rend l'adresse de sa fiche.
func ficheDe(t *testing.T, n *essai.Navigateur, champs map[string]string) string {
	t.Helper()
	n.Get("/menus/recettes")
	if code, page := n.Post("/menus/recettes", champs); code != 200 {
		t.Fatalf("recette : %d\n%s", code, page)
	}
	return "/menus/recettes/voir?cle=" + url.QueryEscape(courses.Cle(champs["nom"]))
}

func TestFichePourCombien(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	fiche := ficheDe(t, marie, map[string]string{"nom": "Crêpes", "ingredients": "250 g de farine\n4 œufs", "personnes": "4", "minutes": "95", "preparation": "1. Mélanger\n2. Cuire"})
	_, page := marie.Get(fiche)
	for _, x := range []string{"4 personnes", "1 h 35", "<li>250 g de farine</li>", "Mélanger", "pour=5"} {
		if !strings.Contains(page, x) {
			t.Fatalf("fiche sans %q :\n%s", x, page)
		}
	}
	if _, page = marie.Get(fiche + "&pour=8"); !strings.Contains(page, "<li>500 g de farine</li>") || !strings.Contains(page, `name="pour" value="8"`) || !strings.Contains(page, "recette pour 4") {
		t.Fatalf("fiche pour 8 :\n%s", page)
	}
	for _, x := range []string{"0", "-1", "51", "abc"} {
		if _, page = marie.Get(fiche + "&pour=" + x); !strings.Contains(page, "4 personnes") {
			t.Errorf("pour=%s pris en compte", x)
		}
		if x != "0" {
			if code, _ := marie.Post("/menus/recettes", map[string]string{"nom": "Autre", "personnes": x}); code != 400 {
				t.Errorf("%s personnes accepté : %d", x, code)
			}
		}
	}
	if _, page = marie.Get(fiche + "&pour=1"); strings.Contains(page, "pour=0") {
		t.Error("bouton − jusqu'à zéro personne")
	}
	// Prévu pour 8 : le repas est adapté, la recette ne bouge pas, même si le
	// repas est ensuite modifié.
	cle := courses.Cle("Crêpes")
	marie.Post("/menus/recettes/prevoir", map[string]string{"cle": cle, "jour": "2026-12-02", "moment": "soir", "pour": "8"})
	if _, page = marie.Get("/menus/2026-12-02/soir"); !strings.Contains(page, "500 g de farine") || !strings.Contains(page, "Quantités pour 8 personnes") {
		t.Fatalf("repas adapté :\n%s", page)
	}
	marie.Post("/menus/2026-12-02/soir", map[string]string{"nom": "Crêpes", "ingredients": "500 g de farine\n8 œufs\nCidre"})
	var ingr string
	if err := a.DB.QueryRow(`SELECT ingredients FROM recettes WHERE cle = ?`, cle).Scan(&ingr); err != nil || ingr != "250 g de farine\n4 œufs" {
		t.Errorf("recette changée par un repas adapté : %q %v", ingr, err)
	}
	// Un autre plat dans ce créneau : plus de nombre de personnes.
	marie.Post("/menus/2026-12-02/soir", map[string]string{"nom": "Soupe", "ingredients": "3 poireaux"})
	if _, page = marie.Get("/menus/2026-12-02/soir"); strings.Contains(page, "Quantités pour") {
		t.Error("nombre de personnes gardé pour un autre plat")
	}
	if _, page = marie.Get("/chercher?q=farine"); !strings.Contains(page, "/menus/recettes/voir?cle=") {
		t.Error("recette absente de la recherche")
	}
}

func imageEssai(t *testing.T, enPNG bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1200, 600))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(3, 3, color.Black)
	var b bytes.Buffer
	var err error
	if enPNG {
		err = png.Encode(&b, img)
	} else {
		err = jpeg.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Page d'un site de cuisine : JSON-LD dans un « @graph », texte avec des
// balises, des entités et un retour à la ligne interdit en JSON.
func pageSite(t *testing.T, image string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"@context": "https://schema.org", "@graph": []any{
		map[string]any{"@type": "WebSite", "name": "Cuisine"},
		map[string]any{"@type": []string{"Recipe", "Thing"}, "name": "Tarte &agrave; l&#39;oignon <script>alert(1)</script>",
			"recipeYield": []string{"6", "6 parts"}, "totalTime": "PT1H05M", "image": map[string]any{"@type": "ImageObject", "url": image},
			"recipeIngredient": []string{"200g de farine", "½ citron", "  3  oignons ", "Sel", strings.Repeat("très ", 30) + "long"},
			"recipeInstructions": []any{
				map[string]any{"@type": "HowToSection", "name": "La pâte", "itemListElement": []any{map[string]any{"@type": "HowToStep", "text": "1. Mélanger *tout*."}, "Laisser reposer."}},
				map[string]any{"@type": "HowToStep", "text": "<p>Cuire.</p>"},
			}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return `<html><head><script>var a = 1;</script><script type="application/ld+json">{cassé</script>
<script data-x="1" type='application/ld+json'>` + strings.Replace(string(b), "Laisser reposer.", "Laisser\nreposer.", 1) + `</script></head><body>…</body></html>`
}

func TestLireRecette(t *testing.T) {
	rec, err := lireRecette([]byte(pageSite(t, "/photos/tarte.jpg")), "https://cuisine.example/tarte?x=1")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Nom != "Tarte à l'oignon alert(1)" || rec.Personnes != 6 || rec.Minutes != 65 || rec.Image != "https://cuisine.example/photos/tarte.jpg" {
		t.Errorf("recette : %+v", rec)
	}
	l := lignes(rec.Ingredients)
	if len(l) != 5 || l[0] != "200 g de farine" || l[1] != "1/2 citron" || l[2] != "3 oignons" || !courses.SaisieValide(l[4]) {
		t.Errorf("ingrédients : %q", l)
	}
	long := strings.Repeat("très ", 30) + "long"
	if veut := "### La pâte\n1. Mélanger \\*tout\\*.\n2. Laisser reposer.\n3. Cuire.\n### Ingrédients à lire en entier\n- " + long; rec.Preparation != veut || rec.coupures() == "" {
		t.Errorf("préparation : %q", rec.Preparation)
	}
	// Une section toute seule porte le nom du plat : pas de titre en double.
	seule := []any{map[string]any{"@type": "HowToSection", "name": "Tarte", "itemListElement": []any{"Cuire."}}}
	if p, _ := preparation(seule, preparationMax); p != "1. Cuire." {
		t.Errorf("section seule : %q", p)
	}
	for _, x := range []string{"", "<html></html>", `<script type="application/ld+json">{"@type":"Recipe"}</script>`,
		`<script type="application/ld+json">{"@type":"Recipe","name":"Vide"}</script>`,
		`<script type="application/ld+json">` + strings.Repeat("[", 5000) + strings.Repeat("]", 5000) + `</script>`} {
		if _, err := lireRecette([]byte(x), "https://x.example/"); err == nil {
			t.Errorf("recette trouvée dans %.60q", x)
		}
	}
	// Tout dans un seul texte, page en latin-1.
	rec, err = lireRecette([]byte("<script type=application/ld+json>{\"@type\":\"Recipe\",\"name\":\"Cr\xeape\",\"recipeYield\":\"12 cookies\",\"recipeInstructions\":\"M\xe9langer.<br>Cuire.\"}</script>"), "https://x.example/")
	if err != nil || rec.Nom != "Crêpe" || rec.Personnes != 0 || rec.Preparation != "1. Mélanger.\n2. Cuire." {
		t.Errorf("vieille page : %+v %v", rec, err)
	}
	for s, n := range map[string]int64{"PT45M": 45, "PT1H30M": 90, "P1DT2H": 1560, "PT0S": 0, "": 0, "45 min": 0, "PT90M": 90,
		"P0Y0M0DT0H35M0S": 35, "PT5400S": 90, "PT1.5H": 90, "P1W": 10080, "P1H30M": 90, "P30M": 30, "PT": 0} {
		if v := minutes(s); v != n {
			t.Errorf("minutes(%q) = %d, attendu %d", s, v, n)
		}
	}
}

// Import de bout en bout : la recette, sa photo réduite, le doublon refusé,
// le ménage du fichier quand elle est oubliée.
func TestImporterRecette(t *testing.T) {
	importPermettreLocal = true
	t.Cleanup(func() { importPermettreLocal = false })
	photoJPEG := imageEssai(t, false)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tarte":
			w.Write([]byte(pageSite(t, "/t.jpg")))
		case "/t.jpg":
			w.Write(photoJPEG)
		case "/sansphoto":
			w.Write([]byte(strings.Replace(pageSite(t, "/absente.webp"), "Tarte", "Quiche", 1)))
		default:
			w.Write([]byte("<html>Bonjour</html>"))
		}
	}))
	defer site.Close()
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/menus/recettes")
	adresse := site.URL
	code, page := marie.Post("/menus/recettes/importer", map[string]string{"lien": adresse + "/tarte"})
	if code != 200 || !strings.Contains(page, "Recette reprise ✓") || !strings.Contains(page, "6 personnes") || !strings.Contains(page, "200 g de farine") ||
		strings.Contains(page, "<script>alert") || !strings.Contains(page, `rel="noopener noreferrer"`) {
		t.Fatalf("import : %d\n%s", code, page)
	}
	fichiers := func() []string {
		l, _ := filepath.Glob(filepath.Join(a.DossierPieces(), "*", "*.jpg"))
		return l
	}
	if l := fichiers(); len(l) != 1 {
		t.Fatalf("photo : %v", l)
	}
	cle := html.UnescapeString(essai.Trouver(t, page, `name="cle" value="([^"]+)"`))
	image1 := "/menus/recettes/photo?cle=" + url.QueryEscape(cle)
	_, corps := marie.Get(image1)
	cfg, _, err := image.DecodeConfig(strings.NewReader(corps))
	if err != nil || cfg.Width != photoCote {
		t.Errorf("photo : %v %v", cfg, err)
	}
	// Le ménage des fichiers non cités garde la photo d'une recette.
	a.EffacerJointsOrphelins(t.Context())
	if len(fichiers()) != 1 {
		t.Error("photo de recette effacée par le ménage")
	}
	for lien, code := range map[string]int{"/tarte": 409, "/vide": 400} {
		if c, _ := marie.Post("/menus/recettes/importer", map[string]string{"lien": adresse + lien}); c != code {
			t.Errorf("%s : %d, attendu %d", lien, c, code)
		}
	}
	// Texte partagé depuis le téléphone, photo illisible : recette quand même.
	if _, page = marie.Post("/menus/recettes/importer", map[string]string{"titre": "Une quiche", "texte": "Regarde : " + adresse + "/sansphoto"}); !strings.Contains(page, "sans la photo") {
		t.Errorf("photo illisible :\n%s", page)
	}
	// Renommée : la photo suit. Oubliée : le fichier part.
	marie.Post("/menus/recettes/modifier", map[string]string{"cle": cle, "nom": "Tarte de Mamie"})
	if c, _ := marie.Get("/menus/recettes/photo?cle=" + url.QueryEscape(courses.Cle("Tarte de Mamie"))); c != 200 {
		t.Errorf("photo perdue : %d", c)
	}
	marie.Post("/menus/recettes/oublier", map[string]string{"cle": courses.Cle("Tarte de Mamie")})
	if l := fichiers(); len(l) != 0 {
		t.Errorf("photo restée : %v", l)
	}
}

// Le réseau interne n'est jamais lu, ni pour la page ni pour la photo.
func TestImporterReseauInterne(t *testing.T) {
	touche := false
	interne := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { touche = true }))
	defer interne.Close()
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	marie.Get("/menus/recettes")
	for _, l := range []string{interne.URL, "http://localhost/", "http://192.168.1.1/", "file:///etc/passwd", "", "pas un lien"} {
		if c, _ := marie.Post("/menus/recettes/importer", map[string]string{"lien": l}); c != 400 {
			t.Errorf("%q : %d", l, c)
		}
	}
	if touche {
		t.Error("serveur interne contacté")
	}
}

// Photo ajoutée à la main : remplacée, retirée ; image illisible refusée ;
// une autre famille ne la voit pas.
func TestPhotoRecette(t *testing.T) {
	a, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	fiche := ficheDe(t, marie, map[string]string{"nom": "Crêpes"})
	cle := courses.Cle("Crêpes")
	m := &Module{a: a}
	for _, enPNG := range []bool{false, true} {
		if err := m.poserPhoto(t.Context(), 1, cle, imageEssai(t, enPNG)); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := filepath.Glob(filepath.Join(a.DossierPieces(), "1", "*"))
	if len(l) != 1 {
		t.Errorf("ancienne photo restée : %v", l)
	}
	if err := m.poserPhoto(t.Context(), 1, cle, []byte("GIF89a")); err == nil {
		t.Error("fichier illisible accepté")
	}
	if err := m.poserPhoto(t.Context(), 2, cle, imageEssai(t, false)); err == nil {
		t.Error("photo posée sur la recette d'une autre famille")
	}
	if l, _ := os.ReadDir(filepath.Join(a.DossierPieces(), "2")); len(l) != 0 {
		t.Error("fichier resté après un refus")
	}
	if _, page := marie.Get(fiche); !strings.Contains(page, `class="photo-recette"`) {
		t.Error("photo absente de la fiche")
	}
	marie.Post("/menus/recettes/photo/retirer", map[string]string{"cle": cle})
	if c, _ := marie.Get("/menus/recettes/photo?cle=" + url.QueryEscape(cle)); c != 404 {
		t.Errorf("photo retirée encore servie : %d", c)
	}
}

func TestNbPersonnes(t *testing.T) {
	for _, x := range []struct {
		v    any
		veut int64
	}{
		{"1 gâteau (8 parts)", 8}, {"1 tarte de 8 parts", 8}, {"24 cookies (6 personnes)", 6}, {[]any{"1", "8 parts"}, 8}, {[]any{"12", "12 cookies"}, 0},
		{"4 à 6 personnes", 4}, {"Pour 4 personnes", 4}, {"6 belles portions", 6}, {"Nombre de parts : 8", 8}, {"4", 4}, {4.0, 4}, {"Serves 4", 4}, {"12 cookies", 0}, {nil, 0},
	} {
		if n := nbPersonnes(x.v); n != x.veut {
			t.Errorf("%v : %d, attendu %d", x.v, n, x.veut)
		}
	}
}

func TestSansNumero(t *testing.T) {
	for s, veut := range map[string]string{
		"10-15 minutes au four": "10-15 minutes au four", "2 - 3 minutes": "2 - 3 minutes", "1.5 l d'eau": "1.5 l d'eau", "180 : préchauffer": "180 : préchauffer",
		"1. Mélanger": "Mélanger", "1.Mélanger": "Mélanger", "2) 200 g de farine": "200 g de farine", "3 - Cuire": "Cuire", "Étape 1 : mélanger": "mélanger", "étape 2 Cuire": "Cuire", "Cuire": "Cuire",
	} {
		if v := sansNumero(s); v != veut {
			t.Errorf("%q : %q, attendu %q", s, v, veut)
		}
	}
}

// Une recette trop longue : rien n'est coupé sans le dire.
func TestImportCoupe(t *testing.T) {
	var ingr, etapes []any
	for i := range 45 {
		ingr = append(ingr, fmt.Sprintf("%d g de produit%d", i+1, i+1))
	}
	ingr[0] = "200 g de chocolat noir pâtissier fondu doucement au bain-marie puis tiédi, avec des noisettes concassées"
	for range 60 {
		etapes = append(etapes, "Mélanger longtemps. "+strings.Repeat("Encore un peu. ", 10))
	}
	rec := convertir(map[string]any{"name": "Gâteau", "recipeIngredient": ingr, "recipeInstructions": etapes}, "https://x.example/")
	if n := len(lignes(rec.Ingredients)); n != 40 || len(rec.Entiers) != 6 || !rec.Suite {
		t.Fatalf("%d ingrédients, %d en entier, suite %v", n, len(rec.Entiers), rec.Suite)
	}
	for _, x := range []string{"noisettes concassées", "45 g de produit45", "la suite est sur le site"} {
		if !strings.Contains(rec.Preparation, x) {
			t.Errorf("« %s » perdu", x)
		}
	}
	if n := utf8.RuneCountInString(rec.Preparation); n > preparationMax {
		t.Errorf("préparation de %d caractères", n)
	}
	// L'allergène de la partie coupée est encore trouvé, sur la fiche comme dans la semaine.
	if l := avecEntiers(rec.Ingredients, rec.Preparation); strings.Contains(rec.Ingredients, "noisettes") || !strings.Contains(l, "avec des noisettes concassées") {
		t.Errorf("ingrédients pour les allergies :\n%s", l)
	}
	if l := avecEntiers("lait", "1. Cuire.\n"+titreEntiers+"\n\n- petits\\-pois\n\nServir avec des noix"); l != "lait\npetits-pois" {
		t.Errorf("note modifiée à la main : %q", l)
	}
}

// Ingrédient raccourci à l'import : l'allergie est signalée partout.
func TestAllergieIngredientCoupe(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	if _, err := a.DB.Exec("INSERT INTO allergies (membre_id, famille_id, texte) VALUES (1, 1, 'noisettes')"); err != nil {
		t.Fatal(err)
	}
	jour := essai.Maintenant().Format("2006-01-02")
	if _, err := a.DB.Exec(`INSERT INTO recettes (famille_id, cle, nom, ingredients, preparation, favori, vu_le) VALUES (1, ?, 'Fondant', '200 g de chocolat', ?, 1, 1)`,
		courses.Cle("Fondant"), titreEntiers+"\n- 200 g de chocolat avec des noisettes"); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"/menus/recettes", "/menus/recettes/voir?cle=" + courses.Cle("Fondant")} {
		if _, p := marie.Get(u); !strings.Contains(p, "fruits à coque") {
			t.Errorf("%s : allergie absente", u)
		}
	}
	if _, err := a.DB.Exec(`INSERT INTO repas (famille_id, jour, moment, nom, ingredients, cree_le) VALUES (1, ?, 'soir', 'Fondant', '200 g de chocolat', 1)`, jour); err != nil {
		t.Fatal(err)
	}
	if _, p := marie.Get("/menus?date=" + jour); !strings.Contains(p, "fruits à coque") {
		t.Error("semaine : allergie absente")
	}
}
