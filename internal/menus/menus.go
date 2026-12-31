// SPDX-License-Identifier: GPL-3.0-or-later

// Package menus : les menus de la semaine (midi et soir). Chaque plat a sa
// liste d'ingrédients, qu'un clic ajoute à la liste de courses. Les plats
// sont retenus comme recettes : la prochaine fois, leurs ingrédients
// reviennent tout seuls.
//
// Droits : tout le monde propose un plat ; seuls les parents vident un créneau.
package menus

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"familycocon/internal/allergies"
	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/dehors"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
	"familycocon/internal/reserves"
)

// Module : le module Menus.
type Module struct {
	a       *appli.App
	client  *http.Client // lecture d'une recette sur un site (voir importer.go)
	import1 sync.Mutex   // une lecture à la fois
}

const mod = "menus"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a, client: dehors.Client(importPermettreLocal, importDelai)}
	a.Route("GET /menus", mod, appli.Membre, m.page)
	a.AjouterRecherche(mod, m.chercher)
	a.Route("GET /menus/contenu", mod, appli.Membre, m.contenu)
	m.brancherRecettes()
	a.Route("POST /menus/semaine/courses", mod, appli.Membre, m.semaineAuxCourses)
	a.Route("GET /menus/{jour}/{moment}", mod, appli.Membre, m.formulaire)
	a.Route("POST /menus/{jour}/{moment}", mod, appli.Membre, m.enregistrer)
	a.Route("POST /menus/{jour}/{moment}/courses", mod, appli.Membre, m.auxCourses)
	a.Route("POST /menus/{jour}/{moment}/vider", mod, appli.Parent, m.vider)

	a.AjouterResume(mod, m.resume)
	a.AjouterSemaine(mod, 2, m.semaine)
	a.AjouterProgramme(mod, m.programme)
	a.AjouterTableau(appli.BlocAccueil{Module: mod, Ordre: 2, Rendre: m.blocTableau})
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🍽️", Texte: "Un repas", URL: "/menus"})
}

// Creneau : un repas (midi ou soir) d'un jour.
type Creneau struct {
	Jour   string // 2026-11-22
	Moment string // midi | soir
	Repas  *donnees.Repas
	NbIngr int
	Alerte string // « Léa : arachide »
}

// Libelle : « ☀️ Midi », « 🌙 Soir ».
func (c Creneau) Libelle() string {
	if c.Moment == "midi" {
		return "☀️ Midi"
	}
	return "🌙 Soir"
}

type jourMenu struct {
	Cle        string
	Titre      string
	Aujourdhui bool
	Passe      bool // jour déjà passé de la semaine en cours (replié sur téléphone)
	Midi, Soir Creneau
	Absents    string // « sans Léa et Paul »
}

type vueMenus struct {
	Titre         string
	Ref           string
	Precedent     string
	Suivant       string
	Jours         []jourMenu
	AjoutPossible int             // plats dont les ingrédients ne sont pas encore dans les courses
	Courses       bool            // module Courses activé
	Listes        []donnees.Liste // listes de courses (s'il y en a plusieurs)
	Liste         int64           // la dernière choisie sur cet appareil
	Idees         []idee          // « Pas mangé depuis longtemps »
	Allergies     bool            // un plat de la semaine pose problème
	Passes        string          // « Lundi au samedi : passés » : jours repliés (semaine en cours)
}

func lignes(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "-•*")); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte, ref time.Time) (*vueMenus, error) {
	lundi := repetition.Lundi(ref)
	dimanche := lundi.AddDate(0, 0, 6)
	v := &vueMenus{
		Ref:       repetition.CleJour(lundi),
		Precedent: repetition.CleJour(lundi.AddDate(0, 0, -7)),
		Suivant:   repetition.CleJour(lundi.AddDate(0, 0, 7)),
		Courses:   c.Actif("courses"),
		Titre:     fmt.Sprintf("Semaine du %s %s", appli.QuantiemeFR(lundi), appli.MoisFR(lundi.Month())),
	}
	repas, err := m.a.Q.RepasPeriode(ctx, donnees.RepasPeriodeParams{FamilleID: c.Famille.ID, Du: repetition.CleJour(lundi), Au: repetition.CleJour(dimanche)})
	if err != nil {
		return nil, err
	}
	absences, err := m.a.AbsencesDepuis(ctx, c.Famille.ID, repetition.CleJour(lundi))
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	aujourdhui := repetition.CleJour(c.Maintenant())
	personnes := m.allergiques(ctx, c)
	var entiers map[string]string
	if len(personnes) > 0 {
		entiers = m.entiersParPlat(ctx, c.Famille.ID)
	}
	trouver := func(jour, moment string) Creneau {
		cr := Creneau{Jour: jour, Moment: moment}
		for i := range repas {
			if repas[i].Jour == jour && repas[i].Moment == moment {
				cr.Repas = &repas[i]
				cr.NbIngr = len(lignes(repas[i].Ingredients))
				if cr.Alerte = allergies.Texte(allergies.Chercher(personnes, repas[i].Nom, avecEntiers(repas[i].Ingredients, entiers[courses.Cle(repas[i].Nom)]))); cr.Alerte != "" {
					v.Allergies = true
				}
				// Un repas déjà passé n'a plus besoin de courses.
				if cr.NbIngr > 0 && repas[i].DansCourses == 0 && jour >= aujourdhui {
					v.AjoutPossible++
				}
			}
		}
		return cr
	}
	// Semaine en cours : les jours déjà passés se replient (« Lundi, mardi :
	// passés ▸ ») pour que le jour courant se voie sans défiler. Une semaine
	// passée, ouverte exprès, reste entière.
	enCours := aujourdhui >= v.Ref && aujourdhui <= repetition.CleJour(dimanche)
	var passes []string
	for j := lundi; !j.After(dimanche); j = j.AddDate(0, 0, 1) {
		cle := repetition.CleJour(j)
		jm := jourMenu{
			Cle: cle, Titre: appli.TitreJour(j), Aujourdhui: cle == aujourdhui, Passe: enCours && cle < aujourdhui,
			Midi: trouver(cle, "midi"), Soir: trouver(cle, "soir"),
		}
		// Pour combien de personnes cuisiner.
		var noms []string
		for _, x := range absences.Du(cle) {
			if mb := parID[x.MembreID]; mb != nil {
				noms = append(noms, mb.Nom)
			}
		}
		if len(noms) > 0 {
			jm.Absents = "sans " + appli.Enumerer(noms)
		}
		if jm.Passe {
			passes = append(passes, appli.JourFR(j))
		}
		v.Jours = append(v.Jours, jm)
	}
	// Des idées, pour une semaine qui reste à remplir.
	if aujourdhui <= repetition.CleJour(dimanche) {
		if v.Idees, err = m.idees(ctx, c, personnes); err != nil {
			return nil, err
		}
	}
	switch n := len(passes); {
	case n == 1:
		v.Passes = "Lundi : passé"
	case n == 2:
		v.Passes = "Lundi et mardi : passés"
	case n > 2:
		v.Passes = "Lundi au " + passes[n-1] + " : passés"
	}
	return v, nil
}

func reference(r *http.Request, c *appli.Contexte) time.Time {
	q := r.URL.Query().Get("date")
	if q == "" {
		q = r.PostFormValue("date")
	}
	if d, err := time.ParseInLocation("2006-01-02", q, c.Lieu); err == nil && anneeValide(d) {
		return d
	}
	return c.Maintenant()
}

// anneeValide : mêmes bornes que l'agenda (1900 à 2200).
func anneeValide(t time.Time) bool { return t.Year() >= 1900 && t.Year() <= 2200 }

// recettesMax : recettes retenues par famille (suggestions).
const recettesMax = 2000

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c, reference(r, c))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v.Listes, v.Liste = m.listes(r, c)
	m.a.Afficher(w, r, c, "menus/semaine", "Menus", mod, v)
}

func (m *Module) renvoyer(w http.ResponseWriter, r *http.Request, c *appli.Contexte, ref time.Time) {
	if !appli.EstFragment(r) {
		m.a.Rediriger(w, r, "/menus?date="+repetition.CleJour(ref))
		return
	}
	v, err := m.vue(r.Context(), c, ref)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v.Listes, v.Liste = m.listes(r, c)
	m.a.Fragment(w, r, c, "menus/semaine", "menus", v)
}

// dire : le petit message de l'action ; il suit la redirection si la page
// entière est rechargée.
func (m *Module) dire(w http.ResponseWriter, r *http.Request, texte string) {
	if appli.EstFragment(r) {
		appli.Notifier(w, texte, false)
		return
	}
	m.a.Flash(w, texte)
}

func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.renvoyer(w, r, c, reference(r, c))
}

// creneau : jour et moment de l'adresse, vérifiés.
func creneau(r *http.Request, c *appli.Contexte) (time.Time, string, bool) {
	j, err := time.ParseInLocation("2006-01-02", r.PathValue("jour"), c.Lieu)
	moment := r.PathValue("moment")
	return j, moment, err == nil && anneeValide(j) && (moment == "midi" || moment == "soir")
}

// aCocher : un ingrédient du repas, à cocher avant l'envoi aux courses.
type aCocher struct {
	Texte     string
	EnReserve bool // il en reste à la maison (module Réserves)
}

type formRepas struct {
	Creneau     Creneau
	Titre       string
	Recettes    []string
	Courses     bool
	Lignes      []aCocher // à cocher avant l'envoi aux courses
	Ingredients string
	Alertes     []allergies.Alerte
	Listes      []donnees.Liste // listes de courses (choix s'il y en a plusieurs)
	Liste       int64           // la dernière choisie sur cet appareil
	Preparation string          // préparation de la recette du plat (texte mis en forme)
	Recette     string          // clé de la recette du plat (lien vers sa fiche)
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	j, moment, ok := creneau(r, c)
	if !ok {
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Créneau inconnu", "Ce repas n'existe pas.")
		return
	}
	f := formRepas{Creneau: Creneau{Jour: repetition.CleJour(j), Moment: moment}, Courses: c.Actif("courses")}
	if rp, err := m.a.Q.RepasDuCreneau(ctx, donnees.RepasDuCreneauParams{FamilleID: c.Famille.ID, Jour: f.Creneau.Jour, Moment: moment}); err == nil {
		f.Creneau.Repas = &rp
		// À cocher : seulement les ingrédients pas encore envoyés aux courses.
		f.Ingredients = rp.Ingredients
		f.Alertes = m.alertesPlat(ctx, c, rp.Nom, rp.Ingredients)
		// Déjà en réserve : montré, mais pas coché.
		maison := reserves.Noms(ctx, m.a, c)
		for _, l := range nouvelles(lignes(rp.Ingredients), rp.Envoyes) {
			nom, _ := courses.Analyser(l)
			f.Lignes = append(f.Lignes, aCocher{Texte: l, EnReserve: maison[courses.Cle(nom)]})
		}
		f.Listes, f.Liste = m.listes(r, c)
		// La préparation de la recette, sous la main pour cuisiner.
		if rec, err := m.a.Q.RecetteParCle(ctx, donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: courses.Cle(rp.Nom)}); err == nil {
			f.Preparation, f.Recette = rec.Preparation, rec.Cle
		}
	}
	f.Titre = appli.TitreJour(j) + ", " + moment
	var err error
	if f.Recettes, err = m.a.Q.RecettesConnues(ctx, c.Famille.ID); err != nil {
		m.a.Journal.Warn("menus : recettes illisibles", "erreur", err) // le formulaire marche sans
	}
	m.a.Afficher(w, r, c, "menus/repas", f.Titre, mod, f)
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	j, moment, ok := creneau(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Créneau inconnu.")
		return
	}
	nom := strings.TrimSpace(r.PostFormValue("nom"))
	ingr := strings.Join(lignes(r.PostFormValue("ingredients")), "\n")
	if n := utf8.RuneCountInString(nom); n < 1 || n > 80 {
		m.a.Echec(w, r, http.StatusBadRequest, "Le nom du plat doit faire entre 1 et 80 caractères.")
		return
	}
	if utf8.RuneCountInString(ingr) > 2000 || len(lignes(ingr)) > 40 {
		m.a.Echec(w, r, http.StatusBadRequest, "40 ingrédients au plus.")
		return
	}
	// Chaque ligne doit pouvoir devenir un produit de la liste de courses.
	for _, l := range lignes(ingr) {
		if !courses.SaisieValide(l) {
			m.a.Echec(w, r, http.StatusBadRequest, "Un ingrédient par ligne, de 80 caractères au plus.")
			return
		}
	}
	cle := courses.Cle(nom)
	rec, err := m.a.Q.RecetteParCle(ctx, donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: cle})
	connue := err == nil
	// Le même plat était déjà prévu là (seule l'écriture du nom a pu changer).
	ancien, err := m.a.Q.RepasDuCreneau(ctx, donnees.RepasDuCreneauParams{FamilleID: c.Famille.ID, Jour: repetition.CleJour(j), Moment: moment})
	memePlat := err == nil && courses.Cle(ancien.Nom) == cle
	// Un autre plat prévu là depuis l'ouverture de la page : jamais écrasé.
	if vu, ok := r.PostForm["nom_avant"]; ok && err == nil && !memePlat && courses.Cle(ancien.Nom) != courses.Cle(vu[0]) {
		m.a.Echec(w, r, http.StatusConflict, "« "+ancien.Nom+" » vient d'être prévu à ce repas : rechargez la page.")
		return
	}
	// Recette connue : on reprend ses ingrédients si le champ est vide, s'il
	// contient encore ceux du plat d'avant (nom changé et enregistré avant que
	// la page ait reçu les nouveaux : ils écrasaient la recette), ou s'il
	// contient ceux de la recette, remis par la page (à adapter au nombre de
	// personnes du repas) ; écrits à la main, ils restent tels quels.
	avant := strings.Join(lignes(r.PostFormValue("ingredients_avant")), "\n")
	if connue && (ingr == "" || !memePlat && ingr == avant && rec.Ingredients != "" || memePlat && ingr == avant && ingr == rec.Ingredients) {
		ingr = rec.Ingredients
		if memePlat { // prévu pour 8 : les quantités de la recette, pour 8
			ingr = adapter(ingr, rec.Personnes, ancien.Personnes)
		}
	} else if _, ok := r.PostForm["ingredients_avant"]; ok && memePlat && ingr == avant {
		ingr = ancien.Ingredients // pas touchés : ceux qu'un autre y a ajoutés entre-temps restent
	}
	if memePlat && ancien.Nom != nom {
		if err := m.a.Q.RenommerRepas(ctx, donnees.RenommerRepasParams{Nom: nom, ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
	}
	rp, err := m.a.Q.EnregistrerRepas(ctx, donnees.EnregistrerRepasParams{
		FamilleID: c.Famille.ID, Jour: repetition.CleJour(j), Moment: moment, Nom: nom, Ingredients: ingr,
		CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix(),
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Repas prévu pour un autre nombre de personnes : ses quantités adaptées
	// ne remplacent pas celles de la recette.
	// Ingrédients pas touchés non plus : la recette a pu être complétée depuis.
	if connue && (rp.Personnes != 0 && rp.Personnes != rec.Personnes || memePlat && ingr == ancien.Ingredients) {
		ingr = rec.Ingredients
	}
	// La recette est retenue (une nouvelle : seulement s'il reste de la place).
	retenir := connue
	if !retenir {
		n, err := m.a.Q.CompterRecettes(ctx, c.Famille.ID)
		retenir = err == nil && n < recettesMax
	}
	if connue && memePlat {
		// Déjà comptée quand il a été prévu.
		if err := m.a.Q.ModifierRecette(ctx, donnees.ModifierRecetteParams{Nom: nom, Ingredients: ingr, FamilleID: c.Famille.ID, Cle: cle}); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
	} else if retenir {
		if err := m.a.Q.RetenirRecette(ctx, donnees.RetenirRecetteParams{FamilleID: c.Famille.ID, Cle: cle, Nom: nom, Ingredients: ingr, VuLe: time.Now().Unix()}); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
	}
	if memePlat {
		m.a.Publier(c, mod, "") // déjà annoncé
	} else {
		m.a.Publier(c, mod, fmt.Sprintf("%s a prévu « %s » 🍽️", c.Membre.Nom, nom))
	}
	bilan := "Repas enregistré ✓"
	if s := allergies.Texte(m.alertesPlat(ctx, c, nom, rp.Ingredients)); s != "" {
		bilan += " ⚠️ Allergie : " + s
	}
	m.a.Flash(w, bilan)
	m.a.Rediriger(w, r, "/menus?date="+repetition.CleJour(j))
}

func (m *Module) vider(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	j, moment, ok := creneau(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Créneau inconnu.")
		return
	}
	if err := m.a.Q.ViderRepas(r.Context(), donnees.ViderRepasParams{FamilleID: c.Famille.ID, Jour: repetition.CleJour(j), Moment: moment}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Créneau vidé")
	m.a.Rediriger(w, r, "/menus?date="+repetition.CleJour(j))
}

// ajouterAuxCourses : les ingrédients d'un repas vont dans la liste de
// courses, une seule fois. Le repas est d'abord marqué « aux courses » : si
// aucune ligne ne change (double clic, deux membres en même temps), rien
// n'est ajouté. q : les requêtes d'une transaction (tout ou rien : liste
// pleine, le repas n'est pas marqué).
// choisis : les ingrédients à ajouter ; liste : la liste de
// courses choisie (0 : la première).
// Repas modifié après un envoi : seules les lignes nouvelles partent (les
// autres sont déjà sur la liste, ou déjà achetées).
func ajouterAuxCourses(ctx context.Context, q *donnees.Queries, c *appli.Contexte, rp donnees.Repas, choisis []string, liste int64) (int, error) {
	marques, err := q.MarquerDansCourses(ctx, donnees.MarquerDansCoursesParams{Envoyes: rp.Ingredients, ID: rp.ID, FamilleID: c.Famille.ID})
	if err != nil || marques == 0 {
		return 0, err
	}
	return courses.AjouterProduitsDans(ctx, q, c, liste, resteAEnvoyer(nouvelles(lignesChoisies(rp.Ingredients, choisis), rp.Envoyes), rp.Ingredients, rp.Envoyes))
}

// saufReserve : les ingrédients d'un repas à envoyer d'un geste, sans ceux
// qui sont déjà en réserve (maison), comme les cases décochées de la page du
// repas. laisses : leurs noms, pour le dire.
func saufReserve(rp donnees.Repas, maison map[string]bool) (choisis, laisses []string) {
	choisis = []string{}
	for _, l := range nouvelles(lignes(rp.Ingredients), rp.Envoyes) {
		if nom, _ := courses.Analyser(l); maison[courses.Cle(nom)] {
			laisses = append(laisses, nom)
		} else {
			choisis = append(choisis, l)
		}
	}
	return choisis, laisses
}

// laissesMax : noms écrits dans un message (il part dans un en-tête HTTP).
const laissesMax = 15

// bilanCourses : « 3 ingrédients ajoutés aux courses 🛒 1 laissé, déjà en
// réserve : Lait ».
func bilanCourses(n int, laisses []string) string {
	s := appli.Pluriel(n, "ingrédient ajouté", "ingrédients ajoutés") + " aux courses 🛒"
	var noms []string
	for _, x := range laisses {
		if !slices.ContainsFunc(noms, func(y string) bool { return courses.Cle(y) == courses.Cle(x) }) {
			noms = append(noms, x)
		}
	}
	if n := len(noms); n > 0 {
		s += " " + appli.Pluriel(n, "laissé", "laissés") + ", déjà en réserve : " + strings.Join(noms[:min(n, laissesMax)], ", ")
		if n > laissesMax {
			s += fmt.Sprintf(" et %d de plus", n-laissesMax)
		}
	}
	return s
}

// resteAEnvoyer : pour un produit déjà envoyé dont la quantité a changé,
// seulement la différence (2 oignons envoyés, 3 maintenant : 1 de plus, pas
// 3 ; moins qu'avant : rien). Un produit écrit sur plusieurs lignes (beurre
// de la pâte, beurre du moule) compte pour leur somme. lg : les lignes à
// envoyer, parmi celles du repas (ingredients).
func resteAEnvoyer(lg []string, ingredients, envoyes string) []string {
	avant, apres, choisi := sommes(lignes(envoyes)), sommes(lignes(ingredients)), sommes(lg)
	var out []string
	fait := map[string]bool{}
	for _, l := range lg {
		nom, _ := courses.Analyser(l)
		cle := courses.Cle(nom)
		if q0, ok := avant[cle]; ok {
			if d, ok := courses.Difference(q0, apres[cle]); ok {
				if d == "" || fait[cle] {
					continue
				}
				fait[cle] = true
				// Une partie seulement des lignes cochée : pas plus qu'elle.
				if trop, ok := courses.Difference(choisi[cle], d); ok && trop != "" {
					d = choisi[cle]
				}
				l = d + " " + nom
			}
		}
		out = append(out, l)
	}
	return out
}

// sommes : la quantité de chaque produit (par clé), toutes lignes réunies.
func sommes(lg []string) map[string]string {
	out := map[string]string{}
	for _, l := range lg {
		nom, qte := courses.Analyser(l)
		cle := courses.Cle(nom)
		out[cle] = courses.Additionner(out[cle], qte)
	}
	return out
}

// nouvelles : les lignes d'ingrédients qui n'étaient pas dans envoyes (les
// ingrédients au dernier envoi aux courses). Même produit et même quantité
// (« 2 oignons », « 2 Oignons ») : déjà envoyé.
func nouvelles(lg []string, envoyes string) []string {
	cle := func(l string) string {
		nom, qte := courses.Analyser(l)
		return courses.Cle(nom) + "|" + strings.ToLower(qte)
	}
	deja := map[string]bool{}
	for _, l := range lignes(envoyes) {
		deja[cle(l)] = true
	}
	var out []string
	for _, l := range lg {
		if !deja[cle(l)] {
			out = append(out, l)
		}
	}
	return out
}

// echecCourses : le message d'un envoi aux courses refusé (liste pleine),
// ou l'erreur interne.
func (m *Module) echecCourses(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, courses.ErrListePleine) {
		m.a.Echec(w, r, http.StatusBadRequest, "La liste de courses est pleine : rangez les produits pris, puis recommencez.")
		return
	}
	m.a.ErreurInterne(w, r, err)
}

func (m *Module) auxCourses(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if !c.Actif("courses") {
		m.a.Echec(w, r, http.StatusBadRequest, "Le module Courses est désactivé.")
		return
	}
	j, moment, ok := creneau(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Créneau inconnu.")
		return
	}
	rp, err := m.a.Q.RepasDuCreneau(ctx, donnees.RepasDuCreneauParams{FamilleID: c.Famille.ID, Jour: repetition.CleJour(j), Moment: moment})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Pas de repas à ce créneau.")
		return
	}
	// Depuis la page du repas : seulement les ingrédients cochés (ceux qui
	// ne sont pas déjà à la maison).
	// Bouton 🛒＋ de la semaine : tous, sauf ce qui est en réserve.
	var choisis, laisses []string
	if r.PostFormValue("choix") == "1" {
		if vu, ok := r.PostForm["vus"]; ok && !slices.Equal(lignes(vu[0]), lignes(rp.Ingredients)) {
			m.a.Echec(w, r, http.StatusConflict, "Les ingrédients viennent de changer : rechargez la page.")
			return
		}
		choisis = append([]string{}, r.PostForm["ingr"]...)
	} else {
		choisis, laisses = saufReserve(rp, reserves.Noms(ctx, m.a, c))
	}
	var n int
	err = m.a.Transaction(ctx, func(q *donnees.Queries) (err error) {
		n, err = ajouterAuxCourses(ctx, q, c, rp, choisis, m.listeChoisie(w, r))
		return err
	})
	if err != nil {
		m.echecCourses(w, r, err)
		return
	}
	if n > 0 {
		m.a.Publier(c, "courses", fmt.Sprintf("%s a ajouté les ingrédients de « %s » aux courses 🛒", c.Membre.Nom, rp.Nom))
	}
	m.a.Publier(c, mod, "")
	m.dire(w, r, bilanCourses(n, laisses))
	m.renvoyer(w, r, c, j)
}

func (m *Module) semaineAuxCourses(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	if !c.Actif("courses") {
		m.a.Echec(w, r, http.StatusBadRequest, "Le module Courses est désactivé.")
		return
	}
	ref := reference(r, c)
	lundi := repetition.Lundi(ref)
	liste := m.listeChoisie(w, r)
	// Lecture et ajouts dans une seule transaction : toute la semaine, ou rien.
	total := 0
	var laisses []string
	maison := reserves.Noms(ctx, m.a, c)
	aujourdhui := repetition.CleJour(c.Maintenant())
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		total, laisses = 0, nil
		repas, err := q.RepasPeriode(ctx, donnees.RepasPeriodeParams{FamilleID: c.Famille.ID, Du: repetition.CleJour(lundi), Au: repetition.CleJour(lundi.AddDate(0, 0, 6))})
		if err != nil {
			return err
		}
		for _, rp := range repas {
			if rp.DansCourses == 1 || rp.Ingredients == "" || rp.Jour < aujourdhui {
				continue
			}
			choisis, l := saufReserve(rp, maison)
			n, err := ajouterAuxCourses(ctx, q, c, rp, choisis, liste)
			if err != nil {
				return err
			}
			total += n
			laisses = append(laisses, l...)
		}
		return nil
	})
	if err != nil {
		m.echecCourses(w, r, err)
		return
	}
	if total > 0 {
		m.a.Publier(c, "courses", fmt.Sprintf("%s a ajouté les ingrédients de la semaine aux courses 🛒", c.Membre.Nom))
	}
	if total+len(laisses) > 0 {
		m.a.Publier(c, mod, "")
	}
	m.dire(w, r, bilanCourses(total, laisses))
	m.renvoyer(w, r, c, ref)
}

// semaine : la phrase du résumé de la semaine (« 3 repas à prévoir ») :
// les créneaux (midi et soir) sans plat de la semaine [debut, fin[.
func (m *Module) semaine(ctx context.Context, c *appli.Contexte, debut, fin time.Time) (string, error) {
	repas, err := m.a.Q.RepasPeriode(ctx, donnees.RepasPeriodeParams{FamilleID: c.Famille.ID,
		Du: repetition.CleJour(debut), Au: repetition.CleJour(fin.AddDate(0, 0, -1))})
	if err != nil {
		return "", err
	}
	creneaux := 0
	for j := debut; j.Before(fin); j = j.AddDate(0, 0, 1) {
		creneaux += 2 // midi et soir
	}
	reste := creneaux - len(repas) // un seul repas par créneau (clé unique)
	if reste <= 0 {
		return "tous les repas prévus", nil
	}
	return appli.Pluriel(reste, "repas à prévoir", "repas à prévoir"), nil
}

// repasDuJour : les deux repas d'aujourd'hui (nil : rien de prévu).
type repasDuJour struct {
	Midi, Soir *donnees.Repas
}

// blocTableau : les repas du jour, sur le tableau de cuisine.
func (m *Module) blocTableau(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	jour := repetition.CleJour(c.Maintenant())
	repas, err := m.a.Q.RepasPeriode(ctx, donnees.RepasPeriodeParams{FamilleID: c.Famille.ID, Du: jour, Au: jour})
	if err != nil {
		return "", err
	}
	var v repasDuJour
	for i := range repas {
		if repas[i].Moment == "midi" {
			v.Midi = &repas[i]
		} else {
			v.Soir = &repas[i]
		}
	}
	return m.a.RendreBloc("menus/semaine", "tableau-menus", c, v)
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	maintenant := c.Maintenant()
	moment, libelle := "soir", "Ce soir"
	if maintenant.Hour() < 14 {
		moment, libelle = "midi", "Ce midi"
	}
	rp, err := m.a.Q.RepasDuCreneau(ctx, donnees.RepasDuCreneauParams{FamilleID: c.Famille.ID, Jour: repetition.CleJour(maintenant), Moment: moment})
	if err != nil {
		return appli.Resume{Info: libelle + " : à prévoir"}
	}
	return appli.Resume{Info: libelle + " : " + rp.Nom}
}
