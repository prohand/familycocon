// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// Gabarits : pages HTML (html/template : tout texte inséré est échappé,
// donc pas d'injection de HTML ou de script par un nom de produit).
//
// Organisation de web/gabarits :
//   - base.html : la mise en page commune (en-tête, barre du bas) ;
//   - partiels/*.html : morceaux réutilisés (avatar, notification…) ;
//   - pages/**.html : une page par fichier ; « pages/courses/liste.html »
//     s'appelle « courses/liste ». Une page définit le bloc « contenu »,
//     et peut définir d'autres blocs renvoyés seuls à htmx (fragments).
type Gabarits struct {
	pages map[string]*template.Template
	// commun : base.html et tous les partiels, pour un morceau partagé
	// demandé seul par une page qui ne s'en sert pas elle-même.
	commun *template.Template
}

// reTemplate : les morceaux qu'un gabarit appelle ({{template "nom" …}}).
var reTemplate = regexp.MustCompile(`\{\{template "([^"]+)"`)

// alleger : la page p (blocs : ce qu'elle définit elle-même) avec les seuls
// morceaux dont elle se sert. Go garde une copie de chaque morceau par page :
// tout copier dans les 80 pages prenait 20 Mio de mémoire.
func alleger(p *template.Template, blocs []string, fonctions template.FuncMap) (*template.Template, error) {
	out := template.New("base.html").Funcs(fonctions)
	vus := map[string]bool{}
	for reste := append([]string{"base.html"}, blocs...); len(reste) > 0; {
		nom := reste[0]
		reste = reste[1:]
		t := p.Lookup(nom)
		if t == nil || t.Tree == nil {
			return nil, fmt.Errorf("morceau de gabarit inconnu : %q", nom)
		}
		if vus[nom] {
			continue
		}
		vus[nom] = true
		if _, err := out.AddParseTree(nom, t.Tree); err != nil {
			return nil, err
		}
		for _, m := range reTemplate.FindAllStringSubmatch(t.Tree.Root.String(), -1) {
			reste = append(reste, m[1])
		}
	}
	return out, nil
}

// guillemets : l'espace des « guillemets » ne se coupe pas, pour ne jamais
// laisser un « seul au bout d'une ligne.
var guillemets = strings.NewReplacer("« ", "«\u00a0", " »", "\u00a0»")

// lireGabarits ajoute ces fichiers à t, chacun sous son nom (comme ParseFS),
// avec des espaces insécables dans les guillemets.
func lireGabarits(t *template.Template, racine fs.FS, fichiers ...string) error {
	for _, p := range fichiers {
		b, err := fs.ReadFile(racine, p)
		if err != nil {
			return err
		}
		cible := t
		if nom := path.Base(p); nom != t.Name() {
			cible = t.New(nom)
		}
		if _, err := cible.Parse(guillemets.Replace(string(b))); err != nil {
			return err
		}
	}
	return nil
}

// ChargerGabarits analyse tous les gabarits au démarrage : une erreur de
// syntaxe empêche le serveur de démarrer (et fait échouer les tests).
func ChargerGabarits(racine fs.FS, fonctions template.FuncMap) (*Gabarits, error) {
	commun := template.New("base.html").Funcs(fonctions)
	partiels, err := fs.Glob(racine, "partiels/*.html")
	if err != nil {
		return nil, err
	}
	if err := lireGabarits(commun, racine, append([]string{"base.html"}, partiels...)...); err != nil {
		return nil, err
	}
	g := &Gabarits{pages: map[string]*template.Template{}, commun: commun}
	err = fs.WalkDir(racine, "pages", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".html" {
			return err
		}
		t, err := commun.Clone()
		if err != nil {
			return err
		}
		// Les blocs de la page elle-même, à part des morceaux partagés.
		seule := template.New(path.Base(p)).Funcs(fonctions)
		if err := lireGabarits(seule, racine, p); err != nil {
			return err
		}
		var blocs []string
		for _, b := range seule.Templates() {
			if b.Tree == nil {
				continue
			}
			blocs = append(blocs, b.Name())
			if _, err := t.AddParseTree(b.Name(), b.Tree); err != nil {
				return err
			}
		}
		if t, err = alleger(t, blocs, fonctions); err != nil {
			return err
		}
		nom := strings.TrimSuffix(strings.TrimPrefix(p, "pages/"), ".html")
		g.pages[nom] = t
		return nil
	})
	return g, err
}

// avec : les gabarits où trouver ce bloc de cette page (nil : page inconnue).
func (g *Gabarits) avec(page, bloc string) *template.Template {
	t, ok := g.pages[page]
	if ok && t.Lookup(bloc) == nil {
		return g.commun
	}
	return t
}

// Executer écrit le bloc nom de la page dans w. Le rendu se fait d'abord en
// mémoire : une erreur donne une vraie page d'erreur, pas une page coupée.
func (g *Gabarits) Executer(w http.ResponseWriter, statut int, page, nom string, donnees any) error {
	t := g.avec(page, nom)
	if t == nil {
		return fmt.Errorf("gabarit inconnu : %s", page)
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, nom, donnees); err != nil {
		return fmt.Errorf("gabarit %s/%s : %w", page, nom, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statut)
	_, err := b.WriteTo(w)
	return err
}

// Existe : la page est-elle connue ? (tests)
func (g *Gabarits) Existe(page string) bool {
	_, ok := g.pages[page]
	return ok
}
