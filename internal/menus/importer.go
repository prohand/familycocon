// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"familycocon/internal/allergies"
	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/dehors"
	"familycocon/internal/donnees"
	"familycocon/internal/photo"
	"familycocon/internal/riche"
)

// Import d'une recette depuis l'adresse d'un site. La plupart des sites de
// cuisine donnent leur recette aux moteurs de recherche dans un bloc JSON
// caché de la page (« JSON-LD », vocabulaire schema.org/Recipe) : c'est lui
// qui est lu, jamais la mise en page. Un site qui ne le donne pas : message
// clair, la recette se tape à la main.
//
// Lecture protégée (jamais le réseau interne) : voir internal/dehors. Le
// texte reçu est traité comme du texte simple : aucune balise ne passe.

const (
	pageMax      = 4 << 20   // 4 Mo : page du site
	blocMax      = 512 << 10 // 512 Ko : un bloc JSON de la page (une recette en fait 5 à 50)
	imageMax     = 8 << 20   // 8 Mo : photo
	importDelai  = 15 * time.Second
	importAgent  = "FamilyCocon (recettes)"
	photoCote    = 900  // pixels : affichée au plus en largeur de page
	profondeurLD = 12   // imbrication lue dans le JSON
	notesMax     = 2500 // caractères de noteEntiers
)

// importPermettreLocal : les tests lisent un serveur sur 127.0.0.1.
var importPermettreLocal = false

// recetteLue : ce qu'on a trouvé sur la page.
type recetteLue struct {
	Nom, Ingredients, Preparation string
	Personnes, Minutes            int64
	Image                         string
	Entiers                       []string // ingrédients raccourcis ou pas repris, en entier
	Suite                         bool     // la fin de la préparation n'a pas été reprise
}

var reScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)

var errPasDeRecette = errors.New("ce site ne donne pas sa recette dans un format lisible : recopiez-la à la main")

// lireRecette : la première recette de la page.
func lireRecette(page []byte, adresse string) (*recetteLue, error) {
	for _, m := range reScript.FindAllStringSubmatch(string(page), 200) {
		if !strings.Contains(strings.ToLower(m[1]), "ld+json") {
			continue
		}
		// Un bloc énorme (page piégée) prend 20 fois sa taille en mémoire une
		// fois lu : sauté.
		if len(m[2]) > blocMax {
			continue
		}
		var v any
		if err := json.Unmarshal([]byte(nettoyerJSON(blocUTF8(m[2]))), &v); err != nil {
			continue // un autre bloc de la page est peut-être bon
		}
		if o := trouverRecette(v, 0); o != nil {
			if rec := convertir(o, adresse); rec.Nom != "" && rec.Ingredients+rec.Preparation != "" {
				return rec, nil
			}
		}
	}
	return nil, errPasDeRecette
}

// blocUTF8 : le bloc en UTF-8. Regardé seul : un caractère coupé ailleurs dans
// la page (description, publicité) ne dit rien de lui. Pas de l'UTF-8 : vieille
// page en Windows-1252 (Latin-1, avec « œ » et « ’ »), sauf si ses autres
// accents sont de l'UTF-8 : le site a coupé un texte au milieu d'un « é ».
func blocUTF8(s string) string {
	bons, mauvais := 0, 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			mauvais++
		} else if n > 1 {
			bons++
		}
		i += n
	}
	if bons >= mauvais {
		return strings.ToValidUTF8(s, "")
	}
	var b strings.Builder
	b.Grow(len(s) + len(s)/8)
	for i := range len(s) {
		if c := s[i]; c >= 0x80 && c <= 0x9F {
			b.WriteRune(windows1252[c-0x80])
		} else {
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

// windows1252 : les caractères 0x80 à 0x9F (le reste est comme latin-1).
var windows1252 = []rune("€ ‚ƒ„…†‡ˆ‰Š‹Œ Ž  ‘’“”•–—˜™š›œ žŸ")

// nettoyerJSON : des sites laissent de vrais retours à la ligne dans les
// textes, ou entourent le bloc d'un commentaire.
func nettoyerJSON(s string) string {
	s = strings.TrimSpace(s)
	for _, x := range []string{"<!--", "//<![CDATA[", "<![CDATA["} {
		s = strings.TrimSpace(strings.TrimPrefix(s, x))
	}
	for _, x := range []string{"-->", "//]]>", "]]>"} {
		s = strings.TrimSpace(strings.TrimSuffix(s, x))
	}
	return strings.Map(func(r rune) rune {
		if r < ' ' {
			return ' '
		}
		return r
	}, s)
}

// trouverRecette : le premier objet « Recipe », où qu'il soit rangé (seul,
// dans une liste, dans « @graph »…).
func trouverRecette(v any, niveau int) map[string]any {
	if niveau > profondeurLD {
		return nil
	}
	switch x := v.(type) {
	case []any:
		for _, y := range x {
			if o := trouverRecette(y, niveau+1); o != nil {
				return o
			}
		}
	case map[string]any:
		for _, t := range liste(x["@type"]) {
			if s, _ := t.(string); s == "Recipe" || strings.HasSuffix(s, "/Recipe") {
				return x
			}
		}
		for _, cle := range []string{"@graph", "mainEntity", "mainEntityOfPage", "itemListElement", "item"} {
			if o := trouverRecette(x[cle], niveau+1); o != nil {
				return o
			}
		}
	}
	return nil
}

// liste : une valeur seule devient une liste d'un élément.
func liste(v any) []any {
	switch x := v.(type) {
	case nil:
		return nil
	case []any:
		return x
	}
	return []any{v}
}

// reBalise : une vraie balise (une lettre après « < ») : « < 100 °C puis > 40 °C »
// reste.
var reBalise = regexp.MustCompile(`<!--.*?-->|</?[a-zA-Z!][^<>]*>`)

// propre : texte simple sur une ligne, sans balise ni entité (« &eacute; »),
// de n caractères au plus.
func propre(v any, n int) string {
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case float64:
		s = strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return ""
	}
	// Deux fois : des sites écrivent « &amp;eacute; ».
	s = reBalise.ReplaceAllString(html.UnescapeString(html.UnescapeString(s)), " ")
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if utf8.RuneCountInString(s) > n {
		s = strings.TrimSpace(string([]rune(s)[:n-1])) + "…"
	}
	return s
}

func convertir(o map[string]any, adresse string) *recetteLue {
	rec := &recetteLue{Nom: propre(o["name"], 80), Personnes: nbPersonnes(o["recipeYield"]), Image: imageRecette(o["image"], adresse)}
	ingr := o["recipeIngredient"]
	if ingr == nil {
		ingr = o["ingredients"] // ancien nom
	}
	var l []string
	taille := 0
	for _, x := range liste(ingr) {
		entier := propre(x, 300)
		s, coupe := ingredient(entier)
		if entier == "" || s == "" && !coupe {
			continue
		}
		if s == "" || len(l) == ingredientsMax || taille+utf8.RuneCountInString(s)+1 > 2000 {
			rec.Entiers = append(rec.Entiers, entier)
			continue
		}
		if coupe {
			rec.Entiers = append(rec.Entiers, entier)
		}
		taille += utf8.RuneCountInString(s) + 1
		l = append(l, s)
	}
	rec.Ingredients = strings.Join(l, "\n")
	// Ce qui ne tient pas dans les limites est écrit à la fin de la préparation :
	// rien n'est coupé sans le dire (un allergène peut s'y cacher).
	note := noteEntiers(rec.Entiers)
	rec.Preparation, rec.Suite = preparation(o["recipeInstructions"], preparationMax-utf8.RuneCountInString(note)-1)
	rec.Preparation = strings.TrimSpace(rec.Preparation + "\n" + note)
	if rec.Minutes = minutes(o["totalTime"]); rec.Minutes == 0 {
		rec.Minutes = min(minutes(o["prepTime"])+minutes(o["cookTime"]), minutesMax)
	}
	return rec
}

// titreEntiers : le titre au-dessus des ingrédients recopiés en entier. Les
// allergies les relisent là (voir avecEntiers) : ne pas le changer.
const titreEntiers = "### Ingrédients à lire en entier"

// avecEntiers : les ingrédients, et ceux recopiés en entier à la fin de la
// préparation. Pour les allergies : la ligne raccourcie a pu perdre « amandes ».
func avecEntiers(ingredients, preparation string) string {
	_, note, ok := strings.Cut(preparation, titreEntiers)
	if !ok {
		return ingredients
	}
	for _, l := range strings.Split(note, "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		l, puce := strings.CutPrefix(l, "- ")
		if !puce {
			break // la note est finie : une étape écrite dessous n'en est pas une ligne
		}
		ingredients += "\n" + strings.ReplaceAll(l, "\\", "") // sans les « \ » de riche.Echapper
	}
	return ingredients
}

// entiersParPlat : pour les repas prévus, qui n'ont pas la préparation : la
// préparation des recettes concernées, par clé.
func (m *Module) entiersParPlat(ctx context.Context, famille int64) map[string]string {
	l, err := m.a.Q.RecettesAvecNote(ctx, donnees.RecettesAvecNoteParams{FamilleID: famille, Note: titreEntiers})
	if err != nil {
		m.a.Journal.Error("menus : ingrédients en entier illisibles", "erreur", err)
	}
	out := map[string]string{}
	for _, x := range l {
		out[x.Cle] = x.Preparation
	}
	return out
}

// alertesPlat : les allergies que réveille un plat prévu ou en cours de saisie.
func (m *Module) alertesPlat(ctx context.Context, c *appli.Contexte, nom, ingredients string) []allergies.Alerte {
	personnes := m.allergiques(ctx, c)
	if len(personnes) == 0 {
		return nil
	}
	return allergies.Chercher(personnes, nom, avecEntiers(ingredients, m.entiersParPlat(ctx, c.Famille.ID)[courses.Cle(nom)]))
}

// noteEntiers : les ingrédients raccourcis ou pas repris, pour la préparation.
func noteEntiers(l []string) string {
	if len(l) == 0 {
		return ""
	}
	note := titreEntiers
	for _, x := range l {
		ligne := "\n- " + riche.Echapper(x)
		if utf8.RuneCountInString(note+ligne) > notesMax {
			return note + "\n- … (la suite est sur le site)"
		}
		note += ligne
	}
	return note
}

// coupures : ce qui manque dans la recette reprise (vide : rien).
func (rec *recetteLue) coupures() string {
	var l []string
	if n := len(rec.Entiers); n > 0 {
		l = append(l, appli.Pluriel(n, "ingrédient trop long ou en trop", "ingrédients trop longs ou en trop")+" (voir la fin de la préparation)")
	}
	if rec.Suite {
		l = append(l, "préparation coupée")
	}
	return strings.Join(l, ", ")
}

var (
	reCollee = regexp.MustCompile(`(?i)^(` + courses.MotifNombre + `)(kg|gr|g|mg|cl|dl|ml|l)\b`)
	reDebut  = regexp.MustCompile(`^(` + courses.MotifNombre + `)`)
)

// ingredient : une ligne que les courses savent lire (« 200g de farine » →
// « 200 g de farine », « ½ citron » → « 1/2 citron »), jamais trop longue
// (coupe : il a fallu la raccourcir).
func ingredient(s string) (ligne string, coupe bool) {
	s = strings.TrimSpace(strings.TrimLeft(s, "-•*·–— "))
	s = strings.ReplaceAll(s, "\u2044", "/") // « 1⁄2 » écrit avec la barre des fractions
	s = courses.Milliers(s)
	s = reCollee.ReplaceAllString(s, "$1 $2")
	if m := reDebut.FindString(s); m != "" && strings.ContainsAny(m, "½¼¾⅓⅔⅛/ \u00a0") {
		if n, ok := courses.Nombre(m); ok && n > 0 && !estFractionSimple(m) {
			t := strconv.FormatFloat(float64(int(n*100+0.5))/100, 'f', -1, 64)
			for f, v := range map[string]float64{"1/2": 0.5, "1/4": 0.25, "3/4": 0.75, "1/3": 1.0 / 3, "2/3": 2.0 / 3} {
				if d := n - v; d < 0.001 && d > -0.001 {
					t = f
				}
			}
			reste := s[len(m):]
			if reste != "" && !strings.HasPrefix(reste, " ") {
				reste = " " + reste
			}
			s = strings.Replace(t, ".", ",", 1) + reste
		}
	}
	// Trop long pour un produit : coupé à la fin du nom.
	for i := 0; i < 8 && s != "" && !courses.SaisieValide(s); i++ {
		coupe = true
		n := min(utf8.RuneCountInString(s)-10, 80)
		if n < 10 {
			return "", true
		}
		s = strings.TrimSpace(string([]rune(s)[:n]))
	}
	return s, coupe
}

func estFractionSimple(s string) bool {
	return !strings.ContainsAny(s, "½¼¾⅓⅔⅛ \u00a0")
}

var reEtape = regexp.MustCompile(`(?i)^(?:([ée]tape\s*)\d{1,2}\s*[.):–-]?|\d{1,2}\s*([.):–-]))(\s*)`)

// sansNumero : l'étape sans son numéro (« 1. », « 2) », « Étape 3 : »).
// « 10-15 minutes » et « 1.5 l d'eau » ne sont pas des numéros.
func sansNumero(s string) string {
	m := reEtape.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	reste := s[len(m[0]):]
	chiffre := reste != "" && reste[0] >= '0' && reste[0] <= '9'
	if m[1] == "" && chiffre && (m[3] == "" || m[2] == "-" || m[2] == "–") {
		return s
	}
	return reste
}

// reLignes : ce qui sépare deux étapes dans un seul texte.
var reLignes = regexp.MustCompile(`(?i)\r?\n|<br\s*/?>|</p>|</li>`)

// preparation : les étapes, en liste numérotée (texte mis en forme des
// recettes). Une section (« Pour la pâte ») devient un petit titre. coupee :
// tout ne tient pas en n caractères ; la fin le dit.
func preparation(v any, n int) (texte string, coupee bool) {
	const suite = "\n… (la suite est sur le site)"
	place := n - utf8.RuneCountInString(suite)
	var b strings.Builder
	num, seule := 0, len(liste(v)) == 1
	ajouter := func(ligne string) {
		if coupee = coupee || utf8.RuneCountInString(b.String())+utf8.RuneCountInString(ligne)+1 > place; coupee {
			return
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(ligne)
	}
	etape := func(s string) {
		if s = strings.TrimSpace(sansNumero(s)); s != "" {
			num++
			ajouter(strconv.Itoa(num) + ". " + riche.Echapper(s))
		}
	}
	var lire func(v any, niveau int)
	lire = func(v any, niveau int) {
		if niveau > profondeurLD || coupee { // coupée : la suite ne sera pas gardée
			return
		}
		switch x := v.(type) {
		case string:
			// Tout dans un seul texte : une étape par ligne ou paragraphe
			// (balises parfois écrites « &lt;p&gt; »).
			for _, l := range reLignes.Split(html.UnescapeString(x), -1) {
				etape(propre(l, 1500))
			}
		case []any:
			for _, y := range x {
				lire(y, niveau+1)
			}
		case map[string]any:
			// Liste vide (« [] ») : une étape ordinaire, son texte est à côté.
			if sous := x["itemListElement"]; len(liste(sous)) > 0 {
				// Une seule section : son nom n'apprend rien (souvent celui du plat).
				if nom := propre(x["name"], 120); nom != "" && !seule {
					num = 0
					ajouter("### " + riche.Echapper(nom))
				}
				lire(sous, niveau+1)
				return
			}
			s := propre(x["text"], 1500)
			if s == "" {
				s = propre(x["name"], 1500)
			}
			etape(s)
		}
	}
	lire(v, 0)
	if coupee {
		b.WriteString(suite)
	}
	return b.String(), coupee
}

const motPersonnes = `(?:personne|part|portion|convive|gens|pers|serv|people|assiette)`

var (
	reNombre = regexp.MustCompile(`\d+`)
	// « 8 parts », « 4 à 6 personnes » (le premier), « 6 belles portions ».
	reTant      = regexp.MustCompile(`(?i)(\d+)(?:\s*(?:à|a|ou|-|–|to)\s*\d+)?\s*(?:\p{L}+\s+)?` + motPersonnes)
	rePersonnes = regexp.MustCompile(`(?i)` + motPersonnes)
)

// nbPersonnes : « 4 personnes », « 4 », 4, ["1", "1 gâteau (8 parts)"] → 8.
// « 12 cookies », même avec « 12 » tout seul à côté : pas un nombre de
// personnes (0).
func nbPersonnes(v any) int64 {
	seul, objets := "", map[string]bool{}
	for _, x := range liste(v) {
		s := strings.TrimSpace(propre(x, 200))
		chiffres := reNombre.FindString(s)
		if m := reTant.FindStringSubmatch(s); m != nil {
			chiffres = m[1]
		} else if chiffres == s {
			if seul == "" {
				seul = s
			}
			continue
		} else if !rePersonnes.MatchString(s) {
			objets[chiffres] = true
			continue
		}
		if n, ok := lirePersonnes(chiffres); ok && n > 0 {
			return n
		}
	}
	if n, ok := lirePersonnes(seul); ok && !objets[seul] {
		return n
	}
	return 0
}

const minutesMax = 7 * 24 * 60

var (
	reJours  = regexp.MustCompile(`^P(?:(\d{1,4})Y)?(?:(\d{1,4})M)?(?:(\d{1,4})W)?(?:(\d{1,4})D)?$`)
	reHeures = regexp.MustCompile(`^(?:(\d{1,6}(?:[.,]\d+)?)H)?(?:(\d{1,6}(?:[.,]\d+)?)M)?(?:(\d{1,8}(?:[.,]\d+)?)S)?$`)
)

// minutes : durée ISO 8601 (« PT1H30M » → 90, « P0Y0M0DT0H35M0S » → 35,
// « PT5400S » → 90) ; 0 : inconnue. Le « T » oublié (« P1H30M ») passe aussi.
func minutes(v any) int64 {
	s, _ := v.(string)
	date, heure, avecT := strings.Cut(strings.ToUpper(strings.TrimSpace(s)), "T")
	if !avecT && strings.HasPrefix(date, "P") && reHeures.MatchString(date[1:]) {
		date, heure = "P", date[1:]
	}
	j, h := reJours.FindStringSubmatch(date), reHeures.FindStringSubmatch(heure)
	if j == nil || h == nil {
		return 0
	}
	total := 0.0
	for i, vaut := range []float64{365 * 24 * 60, 30 * 24 * 60, 7 * 24 * 60, 24 * 60} {
		n, _ := strconv.ParseFloat(j[i+1], 64) // vide : 0
		total += n * vaut
	}
	for i, vaut := range []float64{60, 1, 1.0 / 60} {
		n, _ := strconv.ParseFloat(strings.Replace(h[i+1], ",", ".", 1), 64)
		total += n * vaut
	}
	return int64(min(math.Round(total), minutesMax))
}

// imageRecette : l'adresse de la photo ; de préférence une que le serveur
// sait lire (JPEG ou PNG).
func imageRecette(v any, adresse string) string {
	base, err := url.Parse(adresse)
	if err != nil {
		return ""
	}
	premiere := ""
	for _, x := range liste(v) {
		s, _ := x.(string)
		if o, ok := x.(map[string]any); ok {
			for _, y := range liste(o["url"]) {
				if s, _ = y.(string); s != "" {
					break
				}
			}
		}
		u, err := base.Parse(strings.TrimSpace(html.UnescapeString(s)))
		if s == "" || err != nil {
			continue
		}
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".jpg", ".jpeg", ".png":
			return u.String()
		}
		if premiere == "" {
			premiere = u.String()
		}
	}
	return premiere
}

// importer : POST /menus/recettes/importer : la recette du site est
// enregistrée tout de suite (avec sa photo), à relire ensuite. Un nom déjà
// pris n'écrase rien. Une seule lecture à la fois sur le serveur.
func (m *Module) importer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	// « lien » (page Recettes), ou un texte partagé depuis le téléphone.
	saisi := strings.TrimSpace(r.PostFormValue("lien"))
	if saisi == "" {
		saisi = premierLien(r.PostFormValue("texte") + "\n" + r.PostFormValue("titre"))
	}
	lien, message := dehors.Lien(saisi, importPermettreLocal)
	if message != "" {
		m.a.Echec(w, r, http.StatusBadRequest, message)
		return
	}
	if !m.import1.TryLock() {
		m.a.Echec(w, r, http.StatusTooManyRequests, "Une autre recette est en train d'être lue : réessayez dans un instant.")
		return
	}
	defer m.import1.Unlock()
	ctx := r.Context()
	page, err := dehors.Lire(ctx, m.client, lien, importAgent, "text/html, */*;q=0.5", pageMax)
	var rec *recetteLue
	if err == nil {
		rec, err = lireRecette(page, lien)
	}
	if err != nil {
		m.a.Journal.Info("recette : import impossible", "site", dehors.Hote(lien), "erreur", err)
		m.a.Echec(w, r, http.StatusBadRequest, "Recette non reprise : "+err.Error()+".")
		return
	}
	cle := courses.Cle(rec.Nom)
	err = m.nouvelleRecette(ctx, donnees.CreerRecetteParams{FamilleID: c.Famille.ID, Cle: cle, Nom: rec.Nom, Ingredients: rec.Ingredients,
		Preparation: rec.Preparation, Personnes: rec.Personnes, Minutes: rec.Minutes, Source: lien, VuLe: time.Now().Unix()})
	if m.echecNouvelle(w, r, err, rec.Nom) {
		return
	}
	fin := ". Relisez-la avant de cuisiner."
	if x := rec.coupures(); x != "" {
		fin = " ⚠️ En partie : " + x + "."
	}
	// Un allergène dans un ingrédient raccourci ou pas repris : dit tout de suite.
	if x := allergies.Texte(allergies.Chercher(m.allergiques(ctx, c), "", strings.Join(rec.Entiers, "\n"))); x != "" {
		fin = " ⚠️ Allergie : " + x + "." + fin
	}
	texte := "Recette reprise ✓" + fin
	if rec.Image != "" {
		if err := m.importerPhoto(ctx, c.Famille.ID, cle, rec.Image); err != nil {
			m.a.Journal.Info("recette : photo non reprise", "site", dehors.Hote(rec.Image), "erreur", err)
			texte = "Recette reprise ✓ (sans la photo)" + fin
		}
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, adresseRecette(cle))
}

// premierLien : la première adresse http(s) d'un texte partagé.
func premierLien(s string) string {
	for _, mot := range strings.Fields(s) {
		if strings.HasPrefix(mot, "https://") || strings.HasPrefix(mot, "http://") {
			return mot
		}
	}
	return ""
}

func (m *Module) importerPhoto(ctx context.Context, famille int64, cle, adresse string) error {
	lien, message := dehors.Lien(adresse, importPermettreLocal)
	if message != "" {
		return errors.New(message)
	}
	b, err := dehors.Lire(ctx, m.client, lien, importAgent, "image/jpeg, image/png", imageMax)
	if err != nil {
		return err
	}
	return m.poserPhoto(ctx, famille, cle, b)
}

var errRecetteAbsente = errors.New("recette introuvable")

// poserPhoto : la photo (réduite, réécrite en JPEG) remplace celle de la
// recette.
func (m *Module) poserPhoto(ctx context.Context, famille int64, cle string, corps []byte) error {
	jpeg, err := photo.PreparerCote(corps, photoCote)
	if err != nil {
		return err
	}
	nom, err := photo.Ranger(m.a.DossierPieces(), famille, jpeg)
	if err != nil {
		return fmt.Errorf("photo non rangée : %w", err)
	}
	if err := m.changerPhoto(ctx, famille, cle, nom); err != nil {
		_ = photo.Effacer(m.a.DossierPieces(), famille, nom)
		return err
	}
	return nil
}

// changerPhoto : note le nouveau fichier (« » : aucune photo) et efface
// l'ancien.
func (m *Module) changerPhoto(ctx context.Context, famille int64, cle, nom string) error {
	ancien := ""
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		rec, err := q.RecetteParCle(ctx, donnees.RecetteParCleParams{FamilleID: famille, Cle: cle})
		if err != nil {
			return errRecetteAbsente
		}
		ancien = rec.Photo
		_, err = q.PhotoRecette(ctx, donnees.PhotoRecetteParams{Photo: nom, FamilleID: famille, Cle: cle})
		return err
	})
	if err == nil {
		m.effacerPhoto(famille, ancien)
	}
	return err
}

func (m *Module) effacerPhoto(famille int64, nom string) {
	if nom == "" {
		return
	}
	if err := photo.Effacer(m.a.DossierPieces(), famille, nom); err != nil {
		m.a.Journal.Warn("photo de recette non effacée", "fichier", nom, "erreur", err)
	}
}
