// SPDX-License-Identifier: GPL-3.0-or-later

package menus

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"familycocon/internal/allergies"
	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
	"familycocon/internal/reserves"
	"familycocon/internal/texte"
)

// Recettes et petits outils des menus :
//   - choisir une recette connue remplit ses ingrédients (htmx) ;
//   - cases « déjà à la maison » avant d'envoyer aux courses ;
//   - « Reprendre la semaine dernière » ;
//   - page Recettes : créer une recette (sans prévoir de repas), la prévoir
//     à un jour et un repas, corriger nom, ingrédients et préparation
//     (texte mis en forme), oublier une recette.

func (m *Module) brancherRecettes() {
	a := m.a
	a.Route("GET /menus/ingredients", mod, appli.Membre, m.ingredientsRecette)
	a.Route("POST /menus/semaine/reprendre", mod, appli.Membre, m.reprendreSemaine)
	a.Route("GET /menus/recettes", mod, appli.Membre, m.pageRecettes)
	a.Route("POST /menus/recettes", mod, appli.Membre, m.creerRecette)
	a.Route("GET /menus/recettes/nouvelle", mod, appli.Membre, m.formulaireRecette)
	a.Route("GET /menus/recettes/modifier", mod, appli.Membre, m.formulaireRecette)
	a.Route("POST /menus/recettes/modifier", mod, appli.Membre, m.modifierRecette)
	a.Route("POST /menus/recettes/prevoir", mod, appli.Membre, m.prevoirRecette)
	a.Route("GET /menus/recettes/voir", mod, appli.Membre, m.voirRecette)
	a.Route("GET /menus/recettes/cuisiner", mod, appli.Membre, m.cuisiner)
	a.Route("POST /menus/recettes/favori", mod, appli.Membre, m.preferer)
	a.Route("GET /menus/recettes/photo", mod, appli.Membre, m.voirPhoto)
	a.Route("POST /menus/recettes/photo", mod, appli.Membre, m.ajouterPhoto)
	a.Route("POST /menus/recettes/photo/retirer", mod, appli.Membre, m.retirerPhoto)
	a.Route("POST /menus/recettes/importer", mod, appli.Membre, m.importer)
	a.AjouterPartage(appli.Partage{Module: mod, Emoji: "📖", Texte: "En recette (lien d'un site de cuisine)", URL: "/menus/recettes/importer", Poster: true})
	a.Route("POST /menus/recettes/oublier", mod, appli.Parent, m.oublierRecette)
}

// ingredientsRecette : le champ « ingrédients », rempli avec ceux de la
// recette choisie s'il est encore vide, ou s'il contient toujours ceux du
// plat d'avant (« ingredients_avant », sans retouche) : sinon le nouveau plat
// garderait les ingrédients de l'ancien, et sa recette avec. Un texte tapé à
// la main n'est jamais écrasé.
func (m *Module) ingredientsRecette(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	q := r.URL.Query()
	ingr := q.Get("ingredients")
	avant := strings.Join(lignes(q.Get("ingredients_avant")), "\n")
	if saisi := strings.Join(lignes(ingr), "\n"); saisi == "" || saisi == avant {
		if rec, err := m.a.Q.RecetteParCle(r.Context(), donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: courses.Cle(q.Get("nom"))}); err == nil && (saisi == "" || rec.Ingredients != "") {
			ingr, avant = rec.Ingredients, rec.Ingredients
		}
	}
	m.a.Fragment(w, r, c, "menus/repas", "champ-ingredients", champIngredients{ingr, avant,
		m.alertesPlat(r.Context(), c, q.Get("nom"), ingr)})
}

// champIngredients : le texte du champ, ce qu'il contenait avant retouche, et
// les allergies que le plat réveille.
type champIngredients struct {
	Texte, Avant string
	Alertes      []allergies.Alerte
}

// lignesChoisies : les ingrédients cochés (« pas déjà à la maison »),
// seulement parmi ceux du repas.
func lignesChoisies(ingredients string, coches []string) []string {
	var out []string
	for _, l := range lignes(ingredients) {
		if slices.Contains(coches, l) {
			out = append(out, l)
		}
	}
	return out
}

// reprendreSemaine : les repas de la semaine d'avant, dans les créneaux
// encore vides de cette semaine.
func (m *Module) reprendreSemaine(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	ref := reference(r, c)
	lundi := repetition.Lundi(ref)
	avant := lundi.AddDate(0, 0, -7)
	var n int64
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		repas, err := q.RepasPeriode(ctx, donnees.RepasPeriodeParams{FamilleID: c.Famille.ID, Du: repetition.CleJour(avant), Au: repetition.CleJour(avant.AddDate(0, 0, 6))})
		if err != nil {
			return err
		}
		for _, rp := range repas {
			j, err := time.ParseInLocation("2006-01-02", rp.Jour, c.Lieu)
			if err != nil {
				continue
			}
			k, err := q.CopierRepas(ctx, donnees.CopierRepasParams{FamilleID: c.Famille.ID, Jour: repetition.CleJour(j.AddDate(0, 0, 7)),
				Moment: rp.Moment, Nom: rp.Nom, Ingredients: rp.Ingredients, Personnes: rp.Personnes, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()})
			if err != nil {
				return err
			}
			n += k
		}
		return nil
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if n > 0 {
		m.a.Publier(c, mod, "")
	}
	m.dire(w, r, appli.Pluriel(int(n), "repas repris", "repas repris")+" de la semaine dernière")
	m.renvoyer(w, r, c, ref)
}

type ligneRecette struct {
	donnees.Recette
	NbIngr int
	Duree  string
	Alerte string // « Léa : arachide »
	Titre  string // titre de groupe au-dessus de la ligne (« ❤️ Préférées », « B »)
	// Avec ?maison=1 : ce qui est en réserve (à finir d'abord), et le reste.
	Vite, Maison, Manque string
	NbVite, NbManque     int
}

// lettresDes : en dessous de ce nombre de recettes, pas de titre par lettre.
const lettresDes = 12

// vueRecettes : la liste, ou seulement les préférées, ou une recherche.
type vueRecettes struct {
	Lignes     []ligneRecette
	Preferees  bool // filtre en cours
	Recherche  string
	NbPreferes int
	Total      int
	Maison     bool // « Avec ce qu'on a »
	Reserves   bool // le module Réserves est là
}

func (m *Module) pageRecettes(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.a.Q.ToutesRecettes(r.Context(), c.Famille.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueRecettes{Preferees: r.URL.Query().Get("preferees") == "1", Total: len(l)}
	if v.Recherche = strings.TrimSpace(r.URL.Query().Get("q")); utf8.RuneCountInString(v.Recherche) > 60 {
		v.Recherche = string([]rune(v.Recherche)[:60])
	}
	stock, err := reserves.Encore(r.Context(), m.a, c)
	if err != nil {
		m.a.Journal.Warn("menus : réserves illisibles", "erreur", err) // la liste marche sans
	}
	v.Reserves = len(stock) > 0
	v.Maison = c.Voit("reserves") && r.URL.Query().Get("maison") == "1"
	if v.Maison {
		v.Preferees = false
	}
	q := texte.Plier(v.Recherche)
	personnes := m.allergiques(r.Context(), c)
	for _, x := range l {
		v.NbPreferes += int(x.Favori)
		if v.Preferees && x.Favori == 0 || q != "" && !strings.Contains(texte.Plier(x.Nom+"\n"+x.Ingredients), q) {
			continue
		}
		y := ligneRecette{Recette: x, NbIngr: len(lignes(x.Ingredients)), Duree: duree(x.Minutes)}
		if v.Maison {
			vite, maison, manque := avecStock(x.Ingredients, stock)
			if len(vite)+len(maison) == 0 {
				continue
			}
			y.Vite, y.Maison, y.Manque = enListe(vite), enListe(maison), enListe(manque)
			y.NbVite, y.NbManque = len(vite), len(manque)
		}
		y.Alerte = allergies.Texte(allergies.Chercher(personnes, x.Nom, avecEntiers(x.Ingredients, x.Preparation)))
		v.Lignes = append(v.Lignes, y)
	}
	if v.Maison {
		rangerMaison(v.Lignes)
		m.a.Afficher(w, r, c, "menus/recettes", "Recettes", mod, v)
		return
	}
	ranger(v.Lignes, !v.Preferees && q == "")
	m.a.Afficher(w, r, c, "menus/recettes", "Recettes", mod, v)
}

// ranger : l'ordre alphabétique (« Épinards » à E). Avec groupes, les
// préférées d'abord, puis les autres par lettre si la liste est longue.
func ranger(l []ligneRecette, groupes bool) {
	slices.SortStableFunc(l, func(a, b ligneRecette) int {
		if groupes && a.Favori != b.Favori {
			return int(b.Favori - a.Favori)
		}
		return cmp.Compare(texte.Plier(a.Nom), texte.Plier(b.Nom))
	})
	if !groupes {
		return
	}
	avant := ""
	for i, x := range l {
		titre := ""
		switch {
		case x.Favori == 1:
			titre = "❤️ Préférées"
		case len(l) >= lettresDes:
			titre = "#"
			if p, _ := utf8.DecodeRuneInString(texte.Plier(x.Nom)); unicode.IsLetter(p) {
				titre = string(unicode.ToUpper(p))
			}
		case avant != "":
			titre = "Les autres"
		}
		if titre != avant {
			l[i].Titre, avant = titre, titre
		}
	}
}

// premierLibre : le premier repas sans plat à partir de maintenant (le midi
// d'aujourd'hui avant 14 h), sur deux semaines ; sinon ce soir.
func (m *Module) premierLibre(r *http.Request, c *appli.Contexte) (string, string) {
	maintenant := c.Maintenant()
	aujourdhui := repetition.CleJour(maintenant)
	pris := map[string]bool{}
	if repas, err := m.a.Q.RepasPeriode(r.Context(), donnees.RepasPeriodeParams{FamilleID: c.Famille.ID,
		Du: aujourdhui, Au: repetition.CleJour(maintenant.AddDate(0, 0, 13))}); err == nil {
		for _, rp := range repas {
			pris[rp.Jour+" "+rp.Moment] = true
		}
	}
	for i := range 14 {
		jour := repetition.CleJour(maintenant.AddDate(0, 0, i))
		for _, moment := range []string{"midi", "soir"} {
			if i == 0 && moment == "midi" && maintenant.Hour() >= 14 {
				continue
			}
			if !pris[jour+" "+moment] {
				return jour, moment
			}
		}
	}
	return aujourdhui, "soir"
}

// Bornes d'une recette.
const (
	ingredientsMax = 40
	preparationMax = 5000 // caractères (texte mis en forme)
)

// saisie : les champs du formulaire d'une recette.
type saisie struct {
	nom, ingr, prep    string
	personnes, minutes int64
}

// saisieRecette : nom, ingrédients (un par ligne), préparation, nombre de
// personnes et temps du formulaire, vérifiés ; message : la raison d'un refus
// (vide : tout va bien).
func saisieRecette(r *http.Request) (s saisie, message string) {
	s.nom = strings.TrimSpace(r.PostFormValue("nom"))
	s.ingr = strings.Join(lignes(r.PostFormValue("ingredients")), "\n")
	s.prep = strings.TrimSpace(strings.ReplaceAll(r.PostFormValue("preparation"), "\r\n", "\n"))
	if n := utf8.RuneCountInString(s.nom); n < 1 || n > 80 || utf8.RuneCountInString(s.ingr) > 2000 || len(lignes(s.ingr)) > ingredientsMax {
		return s, "Nom (80 caractères) ou ingrédients (40 au plus) invalides."
	}
	if utf8.RuneCountInString(s.prep) > preparationMax {
		return s, "Préparation trop longue (5000 caractères au plus)."
	}
	for _, l := range lignes(s.ingr) {
		if !courses.SaisieValide(l) {
			return s, "Un ingrédient par ligne, de 80 caractères au plus."
		}
	}
	var ok bool
	if s.personnes, ok = lirePersonnes(r.PostFormValue("personnes")); !ok {
		return s, fmt.Sprintf("Nombre de personnes : de 1 à %d.", personnesMax)
	}
	if t := strings.TrimSpace(r.PostFormValue("minutes")); t != "" {
		n, err := strconv.ParseInt(t, 10, 64)
		if err != nil || n < 0 || n > minutesMax {
			return s, "Temps invalide (en minutes)."
		}
		s.minutes = n
	}
	return s, ""
}

type formRecette struct {
	Recette  donnees.Recette
	Nouvelle bool
}

// formulaireRecette : « ＋ Recette » (nouvelle) ou la modification d'une
// recette (?cle=…), sur sa propre page : un seul éditeur de texte à la fois.
func (m *Module) formulaireRecette(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formRecette{Nouvelle: r.URL.Path == "/menus/recettes/nouvelle"}
	titre := "Nouvelle recette"
	if !f.Nouvelle {
		rec, err := m.a.Q.RecetteParCle(r.Context(), donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: r.URL.Query().Get("cle")})
		if err != nil {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Recette introuvable", "Cette recette n'existe plus.")
			return
		}
		f.Recette, titre = rec, rec.Nom
	}
	m.a.Afficher(w, r, c, "menus/recette", titre, mod, f)
}

var (
	errRecetteExiste = errors.New("recette déjà connue")
	errRecettesPlein = errors.New("trop de recettes")
)

// nouvelleRecette : enregistre une recette, sans jamais en écraser une autre
// (errRecetteExiste) ni dépasser recettesMax (errRecettesPlein).
func (m *Module) nouvelleRecette(ctx context.Context, p donnees.CreerRecetteParams) error {
	return m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, err := q.CompterRecettes(ctx, p.FamilleID)
		if err != nil {
			return err
		}
		if n >= recettesMax {
			return errRecettesPlein
		}
		k, err := q.CreerRecette(ctx, p)
		if err == nil && k == 0 {
			return errRecetteExiste
		}
		return err
	})
}

// echecNouvelle : répond à l'erreur de nouvelleRecette (faux : pas d'erreur).
func (m *Module) echecNouvelle(w http.ResponseWriter, r *http.Request, err error, nom string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, errRecetteExiste):
		m.a.Echec(w, r, http.StatusConflict, "« "+nom+" » existe déjà : modifiez-la depuis la page Recettes.")
	case errors.Is(err, errRecettesPlein):
		m.a.Echec(w, r, http.StatusBadRequest, "Trop de recettes : demandez à un parent d'en oublier.")
	default:
		m.a.ErreurInterne(w, r, err)
	}
	return true
}

// creerRecette : une recette retenue sans prévoir de repas (compte 0).
func (m *Module) creerRecette(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	s, message := saisieRecette(r)
	if message != "" {
		m.a.Echec(w, r, http.StatusBadRequest, message)
		return
	}
	cle := courses.Cle(s.nom)
	err := m.nouvelleRecette(r.Context(), donnees.CreerRecetteParams{FamilleID: c.Famille.ID, Cle: cle, Nom: s.nom,
		Ingredients: s.ingr, Preparation: s.prep, Personnes: s.personnes, Minutes: s.minutes, VuLe: time.Now().Unix()})
	if m.echecNouvelle(w, r, err, s.nom) {
		return
	}
	m.a.Flash(w, "Recette « "+s.nom+" » ajoutée ✓")
	m.a.Rediriger(w, r, adresseRecette(cle))
}

// prevoirRecette : « Prévoir ce plat » depuis une recette, au jour et au
// repas choisis. Un repas déjà prévu n'est jamais écrasé.
func (m *Module) prevoirRecette(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	rec, err := m.a.Q.RecetteParCle(ctx, donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: r.PostFormValue("cle")})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Recette introuvable.")
		return
	}
	j, err := time.ParseInLocation("2006-01-02", r.PostFormValue("jour"), c.Lieu)
	moment := r.PostFormValue("moment")
	if err != nil || !anneeValide(j) || (moment != "midi" && moment != "soir") {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un jour et un repas.")
		return
	}
	// Pour combien ? Quantités adaptées si la recette dit pour combien elle est.
	pour, ok := lirePersonnes(r.PostFormValue("pour"))
	if !ok {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("Nombre de personnes : de 1 à %d.", personnesMax))
		return
	}
	if rec.Personnes == 0 || pour == rec.Personnes {
		pour = 0
	}
	jour := repetition.CleJour(j)
	quand := appli.TitreJour(j) + ", " + moment
	occupe := func(nom string) {
		m.a.Echec(w, r, http.StatusConflict, quand+" : « "+nom+" » est déjà prévu. Choisissez un autre repas.")
	}
	if rp, err := m.a.Q.RepasDuCreneau(ctx, donnees.RepasDuCreneauParams{FamilleID: c.Famille.ID, Jour: jour, Moment: moment}); err == nil {
		occupe(rp.Nom)
		return
	}
	var k int64
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// CopierRepas n'écrit que dans un créneau vide (k = 0 sinon : prévu
		// par quelqu'un d'autre entre-temps).
		k, err = q.CopierRepas(ctx, donnees.CopierRepasParams{FamilleID: c.Famille.ID, Jour: jour, Moment: moment, Nom: rec.Nom,
			Ingredients: adapter(rec.Ingredients, rec.Personnes, pour), Personnes: pour, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix()})
		if err != nil || k == 0 {
			return err
		}
		return q.RetenirRecette(ctx, donnees.RetenirRecetteParams{FamilleID: c.Famille.ID, Cle: rec.Cle, Nom: rec.Nom,
			Ingredients: rec.Ingredients, VuLe: time.Now().Unix()})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if k == 0 {
		occupe("un autre plat")
		return
	}
	m.a.PublierLien(c, mod, fmt.Sprintf("%s a prévu « %s » 🍽️", c.Membre.Nom, rec.Nom), "/menus?date="+jour, nil)
	bilan := "« " + rec.Nom + " » prévu : " + quand + " ✓"
	if s := allergies.Texte(allergies.Chercher(m.allergiques(ctx, c), rec.Nom, avecEntiers(rec.Ingredients, rec.Preparation))); s != "" {
		bilan += " ⚠️ Allergie : " + s
	}
	m.a.Flash(w, bilan)
	m.a.Rediriger(w, r, "/menus?date="+jour)
}

// modifierRecette : nom, ingrédients et préparation d'une recette retenue.
// Renommée, sa clé suit le nouveau nom (le repas tapé sous ce nom retrouve
// ses ingrédients) ; un nom déjà pris par une autre recette est refusé. Les
// repas prévus prennent le nouveau nom et gardent leurs ingrédients.
func (m *Module) modifierRecette(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	cle := r.PostFormValue("cle")
	s, message := saisieRecette(r)
	if message != "" {
		m.a.Echec(w, r, http.StatusBadRequest, message)
		return
	}
	ctx := r.Context()
	nouvelle := courses.Cle(s.nom)
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Pas touchés : ceux qu'un autre a changés entre-temps (au repas du soir)
		// restent.
		if appli.PasTouche(r, "ingredients") {
			rec, err := q.RecetteParCle(ctx, donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: cle})
			if err != nil {
				return err
			}
			s.ingr = rec.Ingredients
		}
		if err := renommerRecette(ctx, q, c, cle, nouvelle, s.nom, s.ingr); err != nil {
			return err
		}
		// Le reste suit la recette (sous sa nouvelle clé).
		return q.CompleterRecette(ctx, donnees.CompleterRecetteParams{Preparation: s.prep, Personnes: s.personnes, Minutes: s.minutes, FamilleID: c.Famille.ID, Cle: nouvelle})
	})
	if errors.Is(err, sql.ErrNoRows) {
		m.a.Echec(w, r, http.StatusNotFound, "Recette introuvable.")
		return
	}
	if errors.Is(err, errRecetteExiste) {
		m.a.Echec(w, r, http.StatusConflict, "Une recette porte déjà ce nom.")
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Recette enregistrée ✓")
	m.a.Rediriger(w, r, adresseRecette(nouvelle))
}

// renommerRecette : nom et ingrédients de la recette cle ; nouvelle : la clé
// du nouveau nom. Ce nom est déjà celui d'une autre recette : refusé
// (errRecetteExiste), pour ne jamais écraser ses ingrédients ni sa préparation.
func renommerRecette(ctx context.Context, q *donnees.Queries, c *appli.Contexte, cle, nouvelle, nom, ingr string) error {
	if _, err := q.RecetteParCle(ctx, donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: cle}); err != nil {
		return err // recette introuvable (sql.ErrNoRows) : oubliée entre-temps
	}
	if nouvelle == cle {
		return q.ModifierRecette(ctx, donnees.ModifierRecetteParams{Nom: nom, Ingredients: ingr, FamilleID: c.Famille.ID, Cle: cle})
	}
	if _, err := q.RecetteParCle(ctx, donnees.RecetteParCleParams{FamilleID: c.Famille.ID, Cle: nouvelle}); err == nil {
		return errRecetteExiste
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := q.RenommerRecette(ctx, donnees.RenommerRecetteParams{Nouvelle: nouvelle, Nom: nom, Ingredients: ingr,
		FamilleID: c.Famille.ID, Cle: cle}); err != nil {
		return err
	}
	// Les repas retrouvent leur recette par son nom (préparation, allergies).
	repas, err := q.RepasPeriode(ctx, donnees.RepasPeriodeParams{FamilleID: c.Famille.ID, Du: "", Au: "9999"})
	if err != nil {
		return err
	}
	for _, x := range repas {
		if courses.Cle(x.Nom) != cle {
			continue
		}
		if err := q.RenommerRepas(ctx, donnees.RenommerRepasParams{Nom: nom, ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
	}
	return nil
}

// oublierRecette : elle n'est plus proposée (faute de frappe…).
func (m *Module) oublierRecette(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	rec, connue := m.recette(r, c)
	if err := m.a.Q.OublierRecette(r.Context(), donnees.OublierRecetteParams{FamilleID: c.Famille.ID, Cle: rec.Cle}); connue && err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.effacerPhoto(c.Famille.ID, rec.Photo)
	m.a.Flash(w, "Recette oubliée")
	m.a.Rediriger(w, r, "/menus/recettes")
}

// listes : les listes de courses de la famille (vide s'il n'y en a qu'une :
// pas de choix à faire) et la dernière choisie sur cet appareil.
func (m *Module) listes(r *http.Request, c *appli.Contexte) ([]donnees.Liste, int64) {
	if !c.Actif("courses") {
		return nil, 0
	}
	l, err := m.a.Q.ListesDeFamille(r.Context(), c.Famille.ID)
	if err != nil || len(l) < 2 {
		return nil, 0
	}
	choisie, _ := strconv.ParseInt(m.a.LirePreference(r, "menus_liste"), 10, 64)
	return l, choisie
}

// listeChoisie : la liste de courses demandée (champ « liste »), retenue par
// l'appareil pour la prochaine fois ; sans champ, la dernière choisie ; 0 :
// la première liste.
func (m *Module) listeChoisie(w http.ResponseWriter, r *http.Request) int64 {
	id, err := strconv.ParseInt(r.PostFormValue("liste"), 10, 64)
	if err != nil || id <= 0 {
		n, _ := strconv.ParseInt(m.a.LirePreference(r, "menus_liste"), 10, 64)
		return n
	}
	m.a.PoserPreference(w, "menus_liste", strconv.FormatInt(id, 10))
	return id
}
