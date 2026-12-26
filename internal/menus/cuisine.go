// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"cmp"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"familycocon/internal/allergies"
	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
)

// Cuisiner ce qu'on a : les recettes de la famille qui utilisent les
// produits en réserve (ceux à finir d'abord), et la recette pas à pas.

// ---------- « Avec ce qu'on a » ----------

// deBase : toujours à la maison, jamais « à acheter ».
var deBase = map[string]bool{"sel": true, "poivre": true, "eau": true, "sel et poivre": true, "sel, poivre": true}

// memeProduit : l'ingrédient et le produit en réserve sont-ils la même
// chose ? Les clés sont égales, ou l'une précise l'autre : « crème » et
// « crème fraîche ». Mais « lait » n'est pas « lait de coco », ni « pomme »
// « pomme de terre » : après « de », « à »…, c'est un autre produit.
func memeProduit(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if a == b {
		return true
	}
	reste, ok := strings.CutPrefix(b, a+" ")
	if !ok || a == "" {
		return false
	}
	suite, _, _ := strings.Cut(reste, " ")
	return !slices.Contains([]string{"de", "du", "des", "a", "au", "aux", "en"}, suite) && !strings.HasPrefix(suite, "d'")
}

// avecStock : les ingrédients à finir vite, les autres déjà là, et ceux qui
// manquent (noms seuls, sans quantité : l'appli ne compte pas les grammes).
func avecStock(ingredients string, stock map[string]bool) (vite, maison, manque []string) {
	for _, l := range lignes(ingredients) {
		nom, _ := courses.Analyser(l)
		cle := courses.Cle(nom)
		if deBase[cle] {
			continue
		}
		la, presse := false, false
		for x, p := range stock {
			if memeProduit(cle, x) {
				la, presse = true, presse || p
			}
		}
		switch {
		case presse:
			vite = append(vite, nom)
		case la:
			maison = append(maison, nom)
		default:
			manque = append(manque, nom)
		}
	}
	return vite, maison, manque
}

// enListe : « Crème, Lardons, Œufs, Lait… » (quatre noms au plus).
func enListe(l []string) string {
	const vus = 4
	if len(l) > vus {
		return strings.Join(l[:vus], ", ") + "…"
	}
	return strings.Join(l, ", ")
}

// rangerMaison : ce qui sauve le plus de produits d'abord, puis ce qui
// demande le moins d'achats.
func rangerMaison(l []ligneRecette) {
	slices.SortStableFunc(l, func(a, b ligneRecette) int {
		return cmp.Or(b.NbVite-a.NbVite, a.NbManque-b.NbManque, int(b.Favori-a.Favori))
	})
}

// ---------- Pas à pas ----------

var reEtapeNum = regexp.MustCompile(`^\s*\d{1,3}\. `)

// etapesRecette : la préparation coupée en étapes. Avec des lignes
// numérotées, chaque numéro commence une étape ; sinon, une ligne est une
// étape. Un titre va avec l'étape d'après, une puce avec celle d'avant.
func etapesRecette(preparation string) []string {
	var out []string
	l := strings.Split(strings.ReplaceAll(preparation, "\r", ""), "\n")
	numeros := slices.ContainsFunc(l, reEtapeNum.MatchString)
	titre, debut := "", true // debut : avant le premier numéro
	for _, s := range l {
		t := strings.TrimSpace(s)
		num := reEtapeNum.FindString(s)
		puce := strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "• ")
		switch {
		case t == "":
			continue
		case strings.HasPrefix(t, "#"):
			titre += t + "\n"
			continue
		case num != "":
			s, debut = strings.TrimPrefix(s, num), false
		case len(out) > 0 && titre == "" && (puce || numeros && !debut):
			out[len(out)-1] += "\n" + s
			continue
		}
		out = append(out, titre+s)
		titre = ""
	}
	if titre != "" { // titre sans rien après : pas perdu
		out = append(out, strings.TrimSpace(titre))
	}
	return out
}

type vueCuisine struct {
	R            donnees.Recette
	Lignes       []string // ingrédients, pour « Pour » personnes
	Pour         int64
	Etape, Total int    // 0 : les ingrédients à sortir
	Texte        string // l'étape (texte mis en forme)
	Alertes      []allergies.Alerte
	Avant, Apres string // adresses des étapes d'à côté (vide : il n'y en a pas)
}

// adresseEtape : la page d'une étape.
func adresseEtape(cle string, pour int64, etape int) string {
	s := "/menus/recettes/cuisiner?cle=" + url.QueryEscape(cle) + "&etape=" + strconv.Itoa(etape)
	if pour > 0 {
		s += "&pour=" + strconv.FormatInt(pour, 10)
	}
	return s
}

// cuisiner : GET /menus/recettes/cuisiner?cle=…&etape=2 : une étape à la
// fois, en grand, écran allumé (data-ecran-allume, app.js).
func (m *Module) cuisiner(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	rec, ok := m.recette(r, c)
	if !ok {
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Recette introuvable", "Cette recette n'existe plus.")
		return
	}
	etapes := etapesRecette(rec.Preparation)
	if len(etapes) == 0 {
		m.a.Rediriger(w, r, adresseRecette(rec.Cle))
		return
	}
	v := vueCuisine{R: rec, Pour: rec.Personnes, Total: len(etapes)}
	if n, ok := lirePersonnes(r.URL.Query().Get("pour")); ok && n > 0 && rec.Personnes > 0 {
		v.Pour = n
	}
	v.Lignes = lignes(adapter(rec.Ingredients, rec.Personnes, v.Pour))
	n, _ := strconv.Atoi(r.URL.Query().Get("etape"))
	v.Etape = min(max(n, 0), v.Total) // illisible, ou recette raccourcie entre-temps
	if v.Etape == 0 && len(v.Lignes) == 0 {
		v.Etape = 1
	}
	if v.Etape > 1 || v.Etape == 1 && len(v.Lignes) > 0 {
		v.Avant = adresseEtape(rec.Cle, v.Pour, v.Etape-1)
	}
	if v.Etape < v.Total {
		v.Apres = adresseEtape(rec.Cle, v.Pour, v.Etape+1)
	}
	if v.Etape > 0 {
		v.Texte = etapes[v.Etape-1]
	} else {
		v.Alertes = allergies.Chercher(m.allergiques(r.Context(), c), rec.Nom, avecEntiers(rec.Ingredients, rec.Preparation))
	}
	m.a.Afficher(w, r, c, "menus/cuisiner", rec.Nom, mod, v)
}
