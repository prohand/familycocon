// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	pageMax      = 4 << 20 // 4 Mo : page du site
	imageMax     = 8 << 20 // 8 Mo : photo
	importDelai  = 15 * time.Second
	importAgent  = "FamilyCocon (recettes)"
	photoCote    = 900 // pixels : affichée au plus en largeur de page
	profondeurLD = 12  // imbrication lue dans le JSON
)

// importPermettreLocal : les tests lisent un serveur sur 127.0.0.1.
var importPermettreLocal = false

// recetteLue : ce qu'on a trouvé sur la page.
type recetteLue struct {
	Nom, Ingredients, Preparation string
	Personnes, Minutes            int64
	Image                         string
}

var reScript = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)

var errPasDeRecette = errors.New("ce site ne donne pas sa recette dans un format lisible : recopiez-la à la main")

// lireRecette : la première recette de la page.
func lireRecette(page []byte, adresse string) (*recetteLue, error) {
	texte := string(page)
	if !utf8.ValidString(texte) { // vieille page en latin-1
		r := make([]rune, len(page))
		for i, b := range page {
			r[i] = rune(b)
		}
		texte = string(r)
	}
	for _, m := range reScript.FindAllStringSubmatch(texte, 200) {
		if !strings.Contains(strings.ToLower(m[1]), "ld+json") {
			continue
		}
		var v any
		if err := json.Unmarshal([]byte(nettoyerJSON(m[2])), &v); err != nil {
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

var reBalise = regexp.MustCompile(`<[^<>]*>`)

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
		s := ingredient(propre(x, 300))
		if s == "" || len(l) == ingredientsMax || taille+utf8.RuneCountInString(s)+1 > 2000 {
			continue
		}
		taille += utf8.RuneCountInString(s) + 1
		l = append(l, s)
	}
	rec.Ingredients = strings.Join(l, "\n")
	rec.Preparation = preparation(o["recipeInstructions"])
	if rec.Minutes = minutes(o["totalTime"]); rec.Minutes == 0 {
		rec.Minutes = min(minutes(o["prepTime"])+minutes(o["cookTime"]), minutesMax)
	}
	return rec
}

var (
	reCollee = regexp.MustCompile(`(?i)^(` + motifNombre + `)(kg|gr|g|mg|cl|dl|ml|l)\b`)
	reDebut  = regexp.MustCompile(`^(` + motifNombre + `)`)
)

// ingredient : une ligne que les courses savent lire (« 200g de farine » →
// « 200 g de farine », « ½ citron » → « 1/2 citron »), jamais trop longue.
func ingredient(s string) string {
	s = strings.TrimSpace(strings.TrimLeft(s, "-•*·–— "))
	s = reCollee.ReplaceAllString(s, "$1 $2")
	if m := reDebut.FindString(s); m != "" && strings.ContainsAny(m, "½¼¾⅓⅔⅛/ \u00a0") {
		if n, ok := nombre(m); ok && n > 0 && !estFractionSimple(m) {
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
		n := min(utf8.RuneCountInString(s)-10, 80)
		if n < 10 {
			return ""
		}
		s = strings.TrimSpace(string([]rune(s)[:n]))
	}
	return s
}

func estFractionSimple(s string) bool {
	return !strings.ContainsAny(s, "½¼¾⅓⅔⅛ \u00a0")
}

var reEtape = regexp.MustCompile(`^(?:(?:[ée]tape\s*)?\d+\s*[.):-]\s*)`)

// preparation : les étapes, en liste numérotée (texte mis en forme des
// recettes). Une section (« Pour la pâte ») devient un petit titre.
func preparation(v any) string {
	var b strings.Builder
	n, seule := 0, len(liste(v)) == 1
	ajouter := func(ligne string) {
		if utf8.RuneCountInString(b.String())+utf8.RuneCountInString(ligne)+1 <= preparationMax {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(ligne)
		}
	}
	etape := func(s string) {
		if s = strings.TrimSpace(reEtape.ReplaceAllString(s, "")); s != "" {
			n++
			ajouter(strconv.Itoa(n) + ". " + riche.Echapper(s))
		}
	}
	var lire func(v any, niveau int)
	lire = func(v any, niveau int) {
		if niveau > profondeurLD {
			return
		}
		switch x := v.(type) {
		case string:
			// Tout dans un seul texte : une étape par ligne ou paragraphe.
			for _, l := range regexp.MustCompile(`(?i)\r?\n|<br\s*/?>|</p>|</li>`).Split(x, -1) {
				etape(propre(l, 1500))
			}
		case []any:
			for _, y := range x {
				lire(y, niveau+1)
			}
		case map[string]any:
			if sous := x["itemListElement"]; sous != nil {
				// Une seule section : son nom n'apprend rien (souvent celui du plat).
				if nom := propre(x["name"], 120); nom != "" && !seule {
					n = 0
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
	return b.String()
}

var (
	reNombre    = regexp.MustCompile(`\d+`)
	rePersonnes = regexp.MustCompile(`(?i)personne|part|portion|convive|gens|pers|serv|people|assiette`)
)

// nbPersonnes : « 4 personnes », « 4 », 4, ["4", "4 parts"] → 4. « 12
// cookies » : pas un nombre de personnes (0).
func nbPersonnes(v any) int64 {
	for _, x := range liste(v) {
		s := propre(x, 60)
		chiffres := reNombre.FindString(s)
		if chiffres == "" || (strings.TrimSpace(s) != chiffres && !rePersonnes.MatchString(s)) {
			continue
		}
		if n, ok := lirePersonnes(chiffres); ok && n > 0 {
			return n
		}
	}
	return 0
}

const minutesMax = 7 * 24 * 60

var reDuree = regexp.MustCompile(`^P(?:(\d{1,3})D)?T?(?:(\d{1,4})H)?(?:(\d{1,5})M)?`)

// minutes : durée ISO 8601 (« PT1H30M » → 90) ; 0 : inconnue.
func minutes(v any) int64 {
	s, _ := v.(string)
	m := reDuree.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(s)))
	if m == nil {
		return 0
	}
	n := func(i int) int64 { k, _ := strconv.ParseInt(m[i], 10, 64); return k }
	return min(n(1)*24*60+n(2)*60+n(3), minutesMax)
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
	texte := "Recette reprise ✓ Relisez-la avant de cuisiner."
	if rec.Image != "" {
		if err := m.importerPhoto(ctx, c.Famille.ID, cle, rec.Image); err != nil {
			m.a.Journal.Info("recette : photo non reprise", "site", dehors.Hote(rec.Image), "erreur", err)
			texte = "Recette reprise ✓ (sans la photo). Relisez-la avant de cuisiner."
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
