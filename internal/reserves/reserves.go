// SPDX-License-Identifier: GPL-3.0-or-later

// Package reserves : ce qu'il reste au congélateur, au frigo ou dans les
// placards, avec une date limite. « Fini » retire le produit et l'ajoute à
// la liste de courses.
//
// Droits : toute la famille voit, ajoute, modifie et retire.
package reserves

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/courses"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Réserves.
type Module struct {
	a   *appli.App
	off *openFoodFacts // nil : option coupée (FC_OPENFOODFACTS)
}

const mod = "reserves"

// Bornes.
const (
	reservesMax = 500 // par famille
	nomMax      = 80
	detailMax   = 40
	nombreMax   = 999
	joursAlerte = 3 // « à manger vite »
	seuilMax    = 99
)

const formatJour = "2006-01-02"

// lieu : un endroit de la maison.
type lieu struct{ Cle, Nom, Emoji string }

var lieux = []lieu{
	{"congelateur", "Congélateur", "🧊"},
	{"frigo", "Frigo", "🥛"},
	{"placard", "Placards", "🥫"},
	{"cave", "Cave, garage", "📦"},
}

func lieuConnu(cle string) bool {
	return slices.ContainsFunc(lieux, func(l lieu) bool { return l.Cle == cle })
}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	if a.Config.OpenFoodFacts {
		m.off = nouvelOpenFoodFacts()
	}
	a.Route("GET /reserves", mod, appli.Membre, m.page)
	a.Route("GET /reserves/contenu", mod, appli.Membre, m.contenu)
	a.Route("GET /reserves/ranger", mod, appli.Membre, m.pageRanger)
	a.Route("POST /reserves/ranger", mod, appli.Membre, m.ranger)
	a.Route("GET /reserves/code", mod, appli.Membre, m.code)
	a.Route("POST /reserves/scanner", mod, appli.Membre, m.scanner)
	a.Route("GET /reserves/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("POST /reserves", mod, appli.Membre, m.creer)
	a.Route("GET /reserves/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /reserves/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /reserves/{id}/nombre", mod, appli.Membre, m.nombre)
	a.Route("POST /reserves/{id}/fini", mod, appli.Membre, m.fini)
	a.Route("POST /reserves/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.Route("GET /reserves/bilan", mod, appli.Membre, m.pageBilan)
	a.Route("POST /reserves/{id}/jeter", mod, appli.Membre, m.jeter)
	a.Route("POST /reserves/{id}/ouvrir", mod, appli.Membre, m.ouvrir)
	a.Route("POST /reserves/{id}/congeler", mod, appli.Membre, m.congeler)
	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🧊", Texte: "Une réserve", URL: "/reserves/nouveau"})
}

// ligne : un produit de la réserve.
type ligne struct {
	donnees.Reserve
	Quand  string // « À manger demain », « Jusqu'au 12/03 », « Date dépassée (12/03) »
	Presse bool   // date passée ou dans les 3 jours
	Etat   string // « Ouvert le 24/12 », « Congelé le 12/12 »
	Ou     string // l'endroit, dans « À finir » (« 🥛 Frigo »)
}

// Infos : ce qui est écrit sous le nom, à part la date limite.
func (l ligne) Infos() string {
	return strings.Join(slices.DeleteFunc([]string{l.Ou, l.Detail, l.Etat}, func(s string) bool { return s == "" }), " · ")
}

type groupe struct {
	lieu
	Lignes []ligne
}

type vue struct {
	Lieux   []lieu
	Lieu    string  // filtre (vide : tout)
	AFinir  []ligne // date passée ou proche : en haut, plus dans leur endroit
	Groupes []groupe
	Total   int
	Courses bool // « Fini » ajoute aux courses
	Menus   bool // lien « Que cuisiner avec ? »
}

// enLigne : avec la date limite écrite en clair.
func enLigne(x donnees.Reserve, maintenant time.Time) ligne {
	l := ligne{Reserve: x, Etat: etat(x, maintenant)}
	j, err := time.ParseInLocation(formatJour, x.Limite, maintenant.Location())
	if err != nil {
		return l
	}
	auj := repetition.CleJour(maintenant)
	switch {
	case x.Limite < auj:
		l.Quand, l.Presse = "Date dépassée ("+appli.DateCourte(j, maintenant)+")", true
	case x.Limite <= repetition.CleJour(maintenant.AddDate(0, 0, joursAlerte)):
		l.Quand, l.Presse = "À finir : "+appli.Minuscule(appli.Quand(j, maintenant)), true
	default:
		l.Quand = "Jusqu'au " + appli.DateCourte(j, maintenant)
	}
	return l
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte, r *http.Request) (*vue, error) {
	l, err := m.a.Q.ReservesFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	v := &vue{Lieux: lieux, Total: len(l), Courses: c.Voit("courses"), Menus: c.Voit("menus")}
	if f := r.FormValue("lieu"); lieuConnu(f) {
		v.Lieu = f
	}
	maintenant := c.Maintenant()
	for _, x := range lieux {
		if v.Lieu != "" && v.Lieu != x.Cle {
			continue
		}
		g := groupe{lieu: x}
		for _, y := range l {
			if y.Lieu != x.Cle {
				continue
			}
			if z := enLigne(y, maintenant); z.Presse {
				z.Ou = x.Emoji + " " + x.Nom
				v.AFinir = append(v.AFinir, z)
			} else {
				g.Lignes = append(g.Lignes, z)
			}
		}
		if len(g.Lignes) > 0 {
			v.Groupes = append(v.Groupes, g)
		}
	}
	slices.SortStableFunc(v.AFinir, func(a, b ligne) int { return strings.Compare(a.Limite, b.Limite) })
	return v, nil
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c, r)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "reserves/liste", "Réserves", mod, v)
}

// contenu : la liste seule (rafraîchissement, et réponse des boutons).
func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if !appli.EstFragment(r) {
		m.a.Rediriger(w, r, "/reserves")
		return
	}
	v, err := m.vue(r.Context(), c, r)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "reserves/liste", "reserves", v)
}

type formReserve struct {
	Nouveau                      bool
	R                            donnees.Reserve
	Lieux                        []lieu
	NomMax, DetailMax, NombreMax int
	SeuilMax                     int
	Courses                      bool
	Etat                         string // « Ouvert le 24/12 »
	JoursOuvert                  []int  // « à finir dans » : choix proposés
	Internet                     bool   // code-barres inconnu cherché sur Open Food Facts
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formReserve{Nouveau: r.PathValue("id") == "", Lieux: lieux, NomMax: nomMax, DetailMax: detailMax, NombreMax: nombreMax, SeuilMax: seuilMax, Courses: c.Voit("courses"), JoursOuvert: joursOuvert, Internet: m.off != nil}
	titre := "Nouvelle réserve"
	if f.Nouveau {
		f.R = donnees.Reserve{Lieu: lieux[0].Cle, Nombre: 1}
		if l := r.URL.Query().Get("lieu"); lieuConnu(l) {
			f.R.Lieu = l
		}
	} else {
		x, ok := m.reserve(w, r, c)
		if !ok {
			return
		}
		f.R, titre, f.Etat = x, x.Nom, etat(x, c.Maintenant())
	}
	m.a.Afficher(w, r, c, "reserves/formulaire", titre, mod, f)
}

// reserve : le produit {id} de la famille. Répond s'il n'existe plus.
func (m *Module) reserve(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Reserve, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.ReserveParID(r.Context(), donnees.ReserveParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce produit n'est plus dans les réserves.")
		return x, false
	}
	return x, true
}

// lire : les champs du formulaire ; msg : ce qui ne va pas.
func lire(r *http.Request) (x donnees.Reserve, msg string) {
	x.Nom = strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	x.Detail = strings.Join(strings.Fields(r.PostFormValue("detail")), " ")
	x.Lieu, x.Limite = r.PostFormValue("lieu"), r.PostFormValue("limite")
	x.Nombre = 1
	if s := strings.TrimSpace(r.PostFormValue("nombre")); s != "" {
		x.Nombre, _ = strconv.ParseInt(s, 10, 64) // illisible : 0, refusé plus bas
	}
	if s := strings.TrimSpace(r.PostFormValue("seuil")); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 || n > seuilMax {
			return x, "« Racheter quand il n'en reste que… » : un nombre de 0 à 99."
		}
		x.Seuil = n
	}
	switch n := utf8.RuneCountInString(x.Nom); {
	case n < 1 || n > nomMax:
		return x, "Le nom doit faire entre 1 et 80 caractères."
	case utf8.RuneCountInString(x.Detail) > detailMax:
		return x, "Détail trop long (40 caractères)."
	case !lieuConnu(x.Lieu):
		return x, "Endroit inconnu."
	case x.Nombre < 1 || x.Nombre > nombreMax:
		return x, "Le nombre doit être entre 1 et 999."
	}
	if !limiteValide(x.Limite) {
		return x, "Date invalide."
	}
	return x, ""
}

// limiteValide : une date (2026-12-24), ou rien.
func limiteValide(s string) bool {
	if s == "" {
		return true
	}
	j, err := time.Parse(formatJour, s)
	return err == nil && j.Year() >= 2000 && j.Year() <= 2100
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterReserves(ctx, c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= reservesMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 500 produits : retirez-en d'abord.")
		return
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.CreerReserve(ctx, donnees.CreerReserveParams{FamilleID: c.Famille.ID, Nom: x.Nom, Lieu: x.Lieu, Nombre: x.Nombre,
			Detail: x.Detail, Limite: x.Limite, Seuil: x.Seuil, CreeLe: time.Now().Unix()}); err != nil {
			return err
		}
		if x.Seuil > 0 {
			if err := retenir(ctx, q, c, cleNom(x.Nom), x); err != nil {
				return err
			}
		}
		// Code-barres scanné : son nom est retenu pour la prochaine fois.
		if code, ok := lireCode(r.PostFormValue("code")); ok {
			if err := retenir(ctx, q, c, cleCode(code), x); err != nil {
				return err
			}
			return q.OublierReserves(ctx, donnees.OublierReservesParams{FamilleID: c.Famille.ID, Garder: memoiresMax})
		}
		return nil
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" ajouté ✓")
	if r.PostFormValue("encore") == "1" {
		m.a.Rediriger(w, r, "/reserves/nouveau?lieu="+x.Lieu)
		return
	}
	m.a.Rediriger(w, r, "/reserves")
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, ok := m.reserve(w, r, c)
	if !ok {
		return
	}
	x, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	x.ID, x.OuvertLe, x.CongeleLe = ancien.ID, ancien.OuvertLe, ancien.CongeleLe
	// Champ pas touché : ce qui a été pris pendant que la fiche était ouverte
	// reste pris (comme le kilométrage d'un véhicule).
	if r.PostFormValue("nombre_avant") == strconv.FormatInt(x.Nombre, 10) {
		x.Nombre = ancien.Nombre
	}
	// De même s'il vient d'être congelé ou ouvert (endroit, date limite).
	if appli.PasTouche(r, "lieu") {
		x.Lieu = ancien.Lieu
	}
	if appli.PasTouche(r, "limite") {
		x.Limite = ancien.Limite
	}
	if x.Lieu != "congelateur" {
		x.CongeleLe = "" // sorti du congélateur
	}
	texte := "Enregistré ✓"
	if err := m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		if err := ecrire(r.Context(), q, c, x); err != nil {
			return err
		}
		if x.Seuil != ancien.Seuil {
			if err := retenir(r.Context(), q, c, cleNom(x.Nom), x); err != nil {
				return err
			}
		}
		// Moins qu'avant : comme le bouton « − », le produit va aux courses
		// s'il passe au nombre choisi, ou dessous.
		if x.Nombre >= ancien.Nombre || !c.Voit("courses") {
			return nil
		}
		reste, seuil, err := stock(r.Context(), q, c, x)
		if err != nil || seuil == 0 || reste > seuil || reste+ancien.Nombre-x.Nombre <= seuil {
			return err
		}
		texte = "Bientôt fini : " + x.Nom + " ajouté aux courses 🛒"
		return courses.AjouterNom(r.Context(), q, c, x.Nom)
	}); err != nil {
		m.echec(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if texte != "Enregistré ✓" {
		m.a.Publier(c, "courses", "")
	}
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, "/reserves")
}

// nombre : un de plus ou de moins (jamais sous 1 : la dernière part avec
// « Fini »).
func (m *Module) nombre(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.reserve(w, r, c)
	if !ok {
		return
	}
	delta := int64(1)
	if r.PostFormValue("sens") == "moins" {
		delta = -1
	}
	ctx, rachete := r.Context(), false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		n, err := q.CompterReserveAutrement(ctx, donnees.CompterReserveAutrementParams{Delta: delta, ID: x.ID, FamilleID: c.Famille.ID})
		if err != nil || n == 0 || delta > 0 {
			return err
		}
		rachete, err = racheter(ctx, q, c, x)
		return err
	}); err != nil {
		m.echec(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if rachete {
		m.a.Publier(c, "courses", "")
		appli.Notifier(w, "Bientôt fini : "+x.Nom+" ajouté aux courses 🛒", false)
	}
	m.contenu(w, r, c)
}

// fini : il n'y en a plus. Retiré des réserves, et ajouté aux courses (si
// le membre a ce module). « Annuler » le remet dans les réserves.
func (m *Module) fini(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.reserve(w, r, c)
	if !ok {
		return
	}
	texte, ajoute, retires, sortie := x.Nom+" retiré", false, int64(0), int64(0)
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		var err error
		retires, err = q.SupprimerReserve(ctx, donnees.SupprimerReserveParams{ID: x.ID, FamilleID: c.Famille.ID})
		if err != nil || retires == 0 {
			return err // 0 : quelqu'un vient de le retirer, pas deux fois aux courses
		}
		if sortie, err = noterSortie(ctx, q, c, x, x.Nombre, false); err != nil || !c.Voit("courses") {
			return err
		}
		// Il en reste d'autres, avec « Racheter quand il n'en reste que… » :
		// c'est ce nombre qui décide, sauf « Fini, à racheter » (menu « ⋯ »).
		if r.PostFormValue("racheter") != "1" {
			if reste, seuil, err := stock(ctx, q, c, x); err != nil {
				return err
			} else if seuil > 0 && reste > seuil {
				return nil
			}
		}
		ajoute = true
		return courses.AjouterNom(ctx, q, c, x.Nom)
	})
	if err != nil {
		m.echec(w, r, err)
		return
	}
	if ajoute {
		texte = x.Nom + " ajouté aux courses 🛒"
		m.a.Publier(c, "courses", "")
	}
	m.a.Publier(c, mod, "")
	if !appli.EstFragment(r) {
		m.a.Flash(w, texte)
		m.a.Rediriger(w, r, "/reserves")
		return
	}
	if retires > 0 { // sinon l'autre a déjà son « Annuler » : pas de doublon
		m.a.NotifierAnnulable(w, c, mod, texte, m.remettre(x, sortie))
	}
	m.contenu(w, r, c)
}

// remettre : « Annuler » après « Fini » (les courses gardent le produit :
// quelqu'un a pu le cocher ou le changer entre-temps).
// La sortie n'est plus comptée dans le bilan.
func (m *Module) remettre(x donnees.Reserve, sortie int64) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		return m.a.Transaction(ctx, func(q *donnees.Queries) error {
			if err := q.OublierSortie(ctx, donnees.OublierSortieParams{ID: sortie, FamilleID: x.FamilleID}); err != nil {
				return err
			}
			return q.CreerReserve(ctx, copie(x))
		})
	}
}

// copie : de quoi recréer ce produit à l'identique.
func copie(x donnees.Reserve) donnees.CreerReserveParams {
	return donnees.CreerReserveParams{FamilleID: x.FamilleID, Nom: x.Nom, Lieu: x.Lieu, Nombre: x.Nombre, Detail: x.Detail,
		Limite: x.Limite, OuvertLe: x.OuvertLe, CongeleLe: x.CongeleLe, Seuil: x.Seuil, CreeLe: x.CreeLe}
}

func ecrire(ctx context.Context, q *donnees.Queries, c *appli.Contexte, x donnees.Reserve) error {
	return q.ModifierReserve(ctx, donnees.ModifierReserveParams{Nom: x.Nom, Lieu: x.Lieu, Nombre: x.Nombre, Detail: x.Detail, Limite: x.Limite,
		OuvertLe: x.OuvertLe, CongeleLe: x.CongeleLe, Seuil: x.Seuil, ID: x.ID, FamilleID: c.Famille.ID})
}

// echec : répond à une erreur, avec un message clair si c'est une liste pleine.
func (m *Module) echec(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows): // un autre membre vient de le retirer
		m.a.Echec(w, r, http.StatusNotFound, "Ce produit n'est plus dans les réserves.")
	case errors.Is(err, courses.ErrListePleine):
		m.a.Echec(w, r, http.StatusBadRequest, "La liste de courses est pleine : rangez les produits pris, puis recommencez.")
	case errors.Is(err, errPlein):
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 500 produits en réserve : retirez-en d'abord.")
	default:
		m.a.ErreurInterne(w, r, err)
	}
}

// supprimer : retiré sans rien ajouter aux courses.
func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.reserve(w, r, c)
	if !ok {
		return
	}
	n, err := m.a.Q.SupprimerReserve(r.Context(), donnees.SupprimerReserveParams{ID: x.ID, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if n > 0 { // 0 : quelqu'un vient de le retirer, il a déjà son « Annuler »
		m.a.FlashAnnulable(w, c, mod, x.Nom+" retiré", func(ctx context.Context) error {
			return m.a.Q.CreerReserve(ctx, copie(x))
		})
	}
	m.a.Rediriger(w, r, "/reserves")
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.a.Q.ReservesFamille(ctx, c.Famille.ID)
	if err != nil {
		return appli.Resume{}
	}
	if len(l) == 0 {
		return appli.Resume{Info: "Congélateur, placards", Vide: true}
	}
	presses := 0
	for _, x := range l {
		if enLigne(x, c.Maintenant()).Presse {
			presses++
		}
	}
	if presses > 0 {
		return appli.Resume{Info: appli.Pluriel(presses, "produit à finir", "produits à finir"), Badge: presses}
	}
	return appli.Resume{Info: appli.Pluriel(len(l), "produit", "produits")}
}

// echeances : les dates limites (« À venir », agenda, rappel du matin).
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Q.ReservesLimites(ctx, donnees.ReservesLimitesParams{FamilleID: f.ID, Du: repetition.CleJour(debut), Au: repetition.CleJour(fin)})
	if err != nil {
		return nil, err
	}
	var out []appli.Echeance
	for _, x := range l {
		if j, err := time.ParseInLocation(formatJour, x.Limite, debut.Location()); err == nil {
			out = append(out, appli.Echeance{Jour: j, Titre: "À finir : " + x.Nom, Emoji: "🧊", URL: "/reserves", Module: mod})
		}
	}
	return out, nil
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherReserves(ctx, donnees.ChercherReservesParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		i := slices.IndexFunc(lieux, func(l lieu) bool { return l.Cle == x.Lieu })
		d := lieux[max(i, 0)].Nom + " · " + strconv.FormatInt(x.Nombre, 10)
		if x.Detail != "" {
			d += " × " + x.Detail
		}
		out = append(out, appli.Resultat{Emoji: "🧊", Titre: x.Nom, Detail: d, URL: "/reserves/" + strconv.FormatInt(x.ID, 10)})
	}
	return out, nil
}

// Noms : les produits en réserve de la famille (clé des courses), pour les
// menus : un ingrédient déjà à la maison n'est pas proposé aux courses. Date
// dépassée : il n'est pas compté (à racheter).
func Noms(ctx context.Context, a *appli.App, c *appli.Contexte) map[string]bool {
	if !c.Voit(mod) {
		return nil
	}
	l, err := a.Q.ReservesFamille(ctx, c.Famille.ID)
	if err != nil {
		a.Journal.Warn("réserves illisibles", "erreur", err)
		return nil
	}
	out := map[string]bool{}
	auj := repetition.CleJour(c.Maintenant())
	for _, x := range l {
		if x.Limite == "" || x.Limite >= auj {
			out[courses.Cle(x.Nom)] = true
		}
	}
	return out
}
