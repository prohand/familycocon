// SPDX-License-Identifier: GPL-3.0-or-later

// Package voyages : dates, voyageurs, réservations, valise et budget sur une
// seule page. Chaque voyageur est noté absent pendant le voyage (agenda,
// tâches à tour de rôle, sac d'école) : l'absence suit les dates.
//
// Droits : toute la famille voit les voyages et fait la valise ; un parent
// crée, modifie, supprime et note les réservations. Les prix et le budget ne
// sont montrés qu'aux parents.
package voyages

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/budget"
	"familycocon/internal/contacts"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Voyages.
type Module struct{ a *appli.App }

const mod = "voyages"

// Bornes.
const (
	voyagesMax = 200 // par famille
	resasMax   = 60  // par voyage
	nomMax     = 60
	adresseMax = 200
	notesMax   = 5000
	titreMax   = 80
	refMax     = 60
	joursMax   = 366
)

const formatJour = "2006-01-02"

// emojis proposés pour un voyage.
var emojis = []string{"🧳", "✈️", "🚆", "🚗", "🏖️", "🏔️", "🎿", "🏕️", "🏙️", "🏰", "🎡", "👵", "🚢", "🌍"}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /voyages", mod, appli.Membre, m.liste)
	a.Route("GET /voyages/nouveau", mod, appli.Parent, m.formulaire)
	a.Route("POST /voyages", mod, appli.Parent, m.creer)
	a.Route("GET /voyages/{id}", mod, appli.Membre, m.fiche)
	a.Route("GET /voyages/{id}/modifier", mod, appli.Parent, m.formulaire)
	a.Route("POST /voyages/{id}", mod, appli.Parent, m.modifier)
	a.Route("POST /voyages/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.Route("POST /voyages/{id}/resas", mod, appli.Parent, m.creerResa)
	a.Route("POST /voyages/resas/{id}/supprimer", mod, appli.Parent, m.supprimerResa)
	a.Route("POST /voyages/{id}/valise", mod, appli.Membre, m.remplirValise)
	a.Route("POST /voyages/affaires/{id}/cocher", mod, appli.Membre, m.cocherAffaire)
	a.Route("POST /voyages/affaires/{id}/supprimer", mod, appli.Membre, m.supprimerAffaire)
	// Pièces jointes (billets, réservations) : toute la famille les voit, un
	// parent en ajoute et en retire.
	a.AjouterJoints(mod, func(ctx context.Context, c *appli.Contexte, id int64) (bool, bool) {
		_, err := a.Q.VoyageParID(ctx, donnees.VoyageParIDParams{ID: id, FamilleID: c.Famille.ID})
		return err == nil, err == nil && c.EstParent()
	})
	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🧳", Texte: "Un voyage", URL: "/voyages/nouveau", Parents: true})
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, _, membre int64) error {
		if err := q.RetirerVoyageur(ctx, membre); err != nil {
			return err
		}
		return q.SupprimerAffairesMembre(ctx, sql.NullInt64{Int64: membre, Valid: true})
	})
}

func adresse(id int64) string { return "/voyages/" + strconv.FormatInt(id, 10) }

// ---------- Liste ----------

// carte : un voyage dans la liste.
type carte struct {
	donnees.Voyage
	Dates     string // « Du 12 au 15 mars »
	Quand     string // « Dans 12 jours », « En ce moment »
	Voyageurs []*donnees.Membre
}

type vueListe struct {
	AVenir, Passes []carte
}

// enCarte : avec les dates en clair.
func enCarte(v donnees.Voyage, maintenant time.Time) carte {
	k := carte{Voyage: v, Dates: appli.Periode(v.Du, v.Au, maintenant)}
	auj := repetition.CleJour(maintenant)
	du, err := time.ParseInLocation(formatJour, v.Du, maintenant.Location())
	switch {
	case err != nil || v.Au < auj:
	case v.Du <= auj:
		k.Quand = "En ce moment"
	default:
		// « Dans 12 jours », même au-delà d'une semaine : on compte les dodos.
		n := int(du.Sub(time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, maintenant.Location())).Hours()/24 + 0.5)
		if k.Quand = "Dans " + appli.Pluriel(n, "jour", "jours"); n == 1 {
			k.Quand = "Demain"
		}
	}
	return k
}

func (m *Module) cartes(ctx context.Context, c *appli.Contexte) ([]carte, error) {
	l, err := m.a.Q.VoyagesFamille(ctx, c.Famille.ID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	voyageurs, err := m.a.Q.VoyageursFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	var out []carte
	for _, v := range l {
		k := enCarte(v, c.Maintenant())
		if !c.EstParent() {
			k.Budget = 0
		}
		for _, x := range voyageurs {
			if mb := parID[x.MembreID]; mb != nil && x.VoyageID == v.ID {
				k.Voyageurs = append(k.Voyageurs, mb)
			}
		}
		out = append(out, k)
	}
	return out, nil
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.cartes(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var v vueListe
	for _, k := range l {
		if k.Quand == "" {
			v.Passes = append(v.Passes, k)
		} else {
			v.AVenir = append(v.AVenir, k)
		}
	}
	slices.Reverse(v.Passes) // le dernier d'abord
	m.a.Afficher(w, r, c, "voyages/liste", "Voyages", mod, v)
}

// ---------- Fiche ----------

// ligneResa : une réservation.
type ligneResa struct {
	donnees.VoyageResa
	Emoji string
	Quand string // « Samedi 12 mars à 09:40 »
}

type vueFiche struct {
	K        carte
	Resas    []ligneResa
	Derniere int64 // numéro de la plus récente (voir creerResa : double envoi)
	Genres   []genreResa
	Valise   []partValise
	Prets    int // affaires prêtes
	Affaires int
	Modeles  []modele
	Reprises []donnees.ValisesAReprendreRow // valises d'autres voyages
	Joints   appli.VueJoints
	Carte    string // plan de l'adresse
	Depense  int64  // total des réservations
	Restant  int64
	Depasse  bool
	Budget   bool // le parent peut écrire une réservation au budget
	TitreMax int
	RefMax   int
	TexteMax int
}

// genreResa : une sorte de réservation.
type genreResa struct{ Cle, Nom, Emoji string }

var genres = []genreResa{
	{"transport", "Transport", "🎫"},
	{"hebergement", "Hébergement", "🛏️"},
	{"activite", "Activité", "🎡"},
	{"autre", "Autre", "📌"},
}

func emojiGenre(cle string) string {
	for _, g := range genres {
		if g.Cle == cle {
			return g.Emoji
		}
	}
	return "📌"
}

// voyage : le voyage {id} de la famille. Répond s'il n'existe pas.
func (m *Module) voyage(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Voyage, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	v, err := m.a.Q.VoyageParID(r.Context(), donnees.VoyageParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce voyage n'existe plus.")
		return v, false
	}
	return v, true
}

func (m *Module) fiche(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.voyage(w, r, c)
	if !ok {
		return
	}
	l, err := m.cartes(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	i := slices.IndexFunc(l, func(k carte) bool { return k.ID == x.ID })
	if i < 0 { // supprimé entre les deux lectures
		m.a.Echec(w, r, http.StatusNotFound, "Ce voyage n'existe plus.")
		return
	}
	v := vueFiche{K: l[i], Genres: genres, Modeles: modeles, Budget: c.Voit("budget"), TitreMax: titreMax, RefMax: refMax, TexteMax: affaireMax}
	if x.Adresse != "" {
		v.Carte = contacts.LienCarte(x.Adresse)
	}
	resas, err := m.a.Q.ResasVoyage(ctx, x.ID)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, y := range resas {
		lg := ligneResa{VoyageResa: y, Emoji: emojiGenre(y.Genre)}
		if j, err := time.Parse(formatJour, y.Jour); err == nil {
			lg.Quand = appli.DateLongueAn(j, c.Maintenant())
			if y.Heure != "" {
				lg.Quand += " à " + y.Heure
			}
		}
		v.Derniere = max(v.Derniere, y.ID)
		v.Depense += y.Prix
		if !c.EstParent() { // les prix : pour les parents
			lg.Prix = 0
		}
		v.Resas = append(v.Resas, lg)
	}
	if !c.EstParent() {
		v.Depense = 0
	}
	v.Restant = v.K.Budget - v.Depense
	if v.Depasse = v.K.Budget > 0 && v.Restant < 0; v.Depasse {
		v.Restant = -v.Restant
	}
	if v.Valise, err = m.valise(ctx, x.ID, v.K.Voyageurs); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if v.Reprises, err = m.a.Q.ValisesAReprendre(ctx, donnees.ValisesAReprendreParams{FamilleID: c.Famille.ID, Sauf: x.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, p := range v.Valise {
		v.Affaires += len(p.Affaires)
		for _, a := range p.Affaires {
			v.Prets += int(a.Pret)
		}
	}
	if v.Joints, err = m.a.Joints(ctx, c, mod, x.ID, c.EstParent(), adresse(x.ID)); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "voyages/fiche", x.Nom, mod, v)
}

// ---------- Création, modification ----------

type formVoyage struct {
	Nouveau                      bool
	V                            donnees.Voyage
	Emojis                       []string
	Budget                       string
	Membres                      []choixVoyageur
	NomMax, AdresseMax, NotesMax int
}

type choixVoyageur struct {
	donnees.Membre
	Part bool
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	f := formVoyage{Nouveau: r.PathValue("id") == "", Emojis: emojis, NomMax: nomMax, AdresseMax: adresseMax, NotesMax: notesMax}
	titre := "Nouveau voyage"
	partants := map[int64]bool{}
	if f.Nouveau {
		f.V = donnees.Voyage{Emoji: emojis[0]}
	} else {
		x, ok := m.voyage(w, r, c)
		if !ok {
			return
		}
		f.V, titre = x, x.Nom
		if x.Budget > 0 {
			f.Budget = budget.MontantSaisie(x.Budget)
		}
		l, err := m.a.Q.VoyageursFamille(ctx, c.Famille.ID)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		for _, y := range l {
			partants[y.MembreID] = partants[y.MembreID] || y.VoyageID == x.ID
		}
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	for _, mb := range membres {
		f.Membres = append(f.Membres, choixVoyageur{Membre: mb, Part: f.Nouveau || partants[mb.ID]})
	}
	m.a.Afficher(w, r, c, "voyages/formulaire", titre, mod, f)
}

// lire : les champs du voyage et ses voyageurs ; msg : ce qui ne va pas.
func (m *Module) lire(r *http.Request, c *appli.Contexte) (v donnees.Voyage, partants []donnees.Membre, msg string, err error) {
	v.Nom = strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	v.Emoji = appli.LireEmoji(r.PostFormValue("emoji"), emojis[0])
	v.Adresse = strings.TrimSpace(r.PostFormValue("adresse"))
	v.Notes = strings.TrimSpace(r.PostFormValue("notes"))
	v.Du, v.Au = r.PostFormValue("du"), r.PostFormValue("au")
	if v.Au == "" {
		v.Au = v.Du // une seule journée
	}
	du, err1 := time.Parse(formatJour, v.Du)
	au, err2 := time.Parse(formatJour, v.Au)
	switch n := utf8.RuneCountInString(v.Nom); {
	case n < 1 || n > nomMax:
		return v, nil, "Le nom doit faire entre 1 et 60 caractères.", nil
	case utf8.RuneCountInString(v.Adresse) > adresseMax:
		return v, nil, "Adresse trop longue (200 caractères).", nil
	case utf8.RuneCountInString(v.Notes) > notesMax:
		return v, nil, "Notes trop longues (5000 caractères).", nil
	case err1 != nil || err2 != nil || du.Year() < 2000 || au.Year() > 2100:
		return v, nil, "Dates invalides.", nil
	case v.Au < v.Du:
		return v, nil, "Le retour doit être après le départ.", nil
	case au.Sub(du).Hours()/24 > joursMax:
		return v, nil, "Un an au plus.", nil
	}
	if s := strings.TrimSpace(r.PostFormValue("budget")); s != "" {
		if v.Budget, err = budget.LireMontantOuZero(s); err != nil {
			return v, nil, "Budget invalide (ex. : 800).", nil
		}
	}
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		return v, nil, "", err
	}
	for _, mb := range membres {
		if slices.Contains(r.PostForm["voyageur"], strconv.FormatInt(mb.ID, 10)) {
			partants = append(partants, mb)
		}
	}
	if len(partants) == 0 {
		return v, nil, "Qui part ? Choisissez au moins une personne.", nil
	}
	return v, partants, "", nil
}

// noterVoyageurs : les voyageurs et leurs absences, refaits à neuf (dates
// ou voyageurs changés). Un voyage déjà fini ne crée plus d'absence, mais
// celles qu'il avait restent (retour avancé, noté le lendemain).
// deja : ceux qui partaient déjà, si les dates n'ont pas changé. Leur absence
// retirée à la main dans l'agenda ne revient pas.
func noterVoyageurs(ctx context.Context, q *donnees.Queries, c *appli.Contexte, v donnees.Voyage, partants []donnees.Membre, deja map[int64]bool) error {
	id := sql.NullInt64{Int64: v.ID, Valid: true}
	if err := q.OublierVoyageurs(ctx, v.ID); err != nil {
		return err
	}
	absents, err := q.AbsencesVoyage(ctx, donnees.AbsencesVoyageParams{FamilleID: c.Famille.ID, VoyageID: id})
	if err != nil {
		return err
	}
	if err := q.SupprimerAbsencesVoyage(ctx, donnees.SupprimerAbsencesVoyageParams{FamilleID: c.Famille.ID, VoyageID: id}); err != nil {
		return err
	}
	for _, mb := range partants {
		if err := q.AjouterVoyageur(ctx, donnees.AjouterVoyageurParams{VoyageID: v.ID, MembreID: mb.ID}); err != nil {
			return err
		}
		if (deja[mb.ID] || v.Au < repetition.CleJour(c.Maintenant())) && !slices.Contains(absents, mb.ID) {
			continue
		}
		if err := q.CreerAbsence(ctx, donnees.CreerAbsenceParams{FamilleID: c.Famille.ID, MembreID: mb.ID, Du: v.Du, Au: v.Au, Motif: v.Nom,
			CreePar: appli.IDMembre(c), CreeLe: time.Now().Unix(), VoyageID: id}); err != nil {
			return err
		}
	}
	return nil
}

// publierDates : l'agenda, le tour de rôle des tâches et l'école changent
// avec les absences.
func (m *Module) publierDates(c *appli.Contexte) {
	for _, x := range []string{"agenda", "taches", "ecole"} {
		m.a.Publier(c, x, "")
	}
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	v, partants, msg, err := m.lire(r, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterVoyages(ctx, c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= voyagesMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 200 voyages : supprimez-en d'abord.")
		return
	}
	deja := false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) (err error) {
		// Double envoi (réseau coupé, on touche de nouveau) : un seul voyage.
		l, err := q.VoyagesFamille(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		for _, x := range l {
			if x.Nom == v.Nom && x.Du == v.Du && x.Au == v.Au && x.CreePar == appli.IDMembre(c) && x.CreeLe >= time.Now().Unix()-60 {
				v.ID, deja = x.ID, true
				return nil
			}
		}
		if v.ID, err = q.CreerVoyage(ctx, donnees.CreerVoyageParams{FamilleID: c.Famille.ID, Nom: v.Nom, Emoji: v.Emoji, Du: v.Du, Au: v.Au,
			Adresse: v.Adresse, Notes: v.Notes, Budget: v.Budget, CreePar: appli.IDMembre(c), CreeLe: time.Now().Unix()}); err != nil {
			return err
		}
		return noterVoyageurs(ctx, q, c, v, partants, nil)
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if deja {
		m.a.Flash(w, "Voyage ajouté "+v.Emoji)
		m.a.Rediriger(w, r, adresse(v.ID))
		return
	}
	m.a.PublierLien(c, mod, "Voyage : "+v.Nom+", "+appli.Minuscule(appli.Periode(v.Du, v.Au, c.Maintenant()))+" "+v.Emoji, adresse(v.ID), nil)
	m.publierDates(c)
	m.a.Flash(w, "Voyage ajouté "+v.Emoji)
	m.a.Rediriger(w, r, adresse(v.ID))
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	ancien, ok := m.voyage(w, r, c)
	if !ok {
		return
	}
	v, partants, msg, err := m.lire(r, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	v.ID = ancien.ID
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.ModifierVoyage(ctx, donnees.ModifierVoyageParams{Nom: v.Nom, Emoji: v.Emoji, Du: v.Du, Au: v.Au, Adresse: v.Adresse,
			Notes: v.Notes, Budget: v.Budget, ID: v.ID, FamilleID: c.Famille.ID}); err != nil {
			return err
		}
		// Mêmes dates, mêmes voyageurs (une note ajoutée) : les absences restent
		// comme elles sont (celle retirée à la main dans l'agenda aussi).
		avant, err := q.VoyageursFamille(ctx, c.Famille.ID)
		if err != nil {
			return err
		}
		partis := map[int64]bool{}
		for _, x := range avant {
			if x.VoyageID == v.ID {
				partis[x.MembreID] = true
			}
		}
		if v.Du != ancien.Du || v.Au != ancien.Au {
			partis = nil // nouvelles dates : toutes les absences sont refaites
		}
		memes := partis != nil && len(partis) == len(partants) &&
			!slices.ContainsFunc(partants, func(mb donnees.Membre) bool { return !partis[mb.ID] })
		if memes {
			return q.RenommerAbsencesVoyage(ctx, donnees.RenommerAbsencesVoyageParams{Motif: v.Nom, FamilleID: c.Famille.ID,
				VoyageID: sql.NullInt64{Int64: v.ID, Valid: true}})
		}
		return noterVoyageurs(ctx, q, c, v, partants, partis)
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	texte := ""
	if v.Du != ancien.Du || v.Au != ancien.Au {
		texte = v.Nom + " : nouvelles dates, " + appli.Minuscule(appli.Periode(v.Du, v.Au, c.Maintenant())) + " " + v.Emoji
	}
	m.a.PublierLien(c, mod, texte, adresse(v.ID), nil)
	m.publierDates(c)
	m.a.Flash(w, "Voyage enregistré ✓")
	m.a.Rediriger(w, r, adresse(v.ID))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, ok := m.voyage(w, r, c)
	if !ok {
		return
	}
	// Réservations, valise et absences partent avec lui (ON DELETE CASCADE) ;
	// les pièces jointes avec le ménage de l'heure.
	ctx := r.Context()
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := appli.DetacherActivite(ctx, q, c.Famille.ID, mod, adresse(v.ID)); err != nil {
			return err
		}
		return q.SupprimerVoyage(ctx, donnees.SupprimerVoyageParams{ID: v.ID, FamilleID: c.Famille.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.publierDates(c)
	m.a.Flash(w, v.Nom+" supprimé")
	m.a.Rediriger(w, r, "/voyages")
}

// ---------- Réservations ----------

func (m *Module) creerResa(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	v, ok := m.voyage(w, r, c)
	if !ok {
		return
	}
	x := donnees.CreerResaParams{VoyageID: v.ID, Genre: r.PostFormValue("genre"), Titre: strings.Join(strings.Fields(r.PostFormValue("titre")), " "),
		Reference: strings.Join(strings.Fields(r.PostFormValue("reference")), " "), Jour: r.PostFormValue("jour"), Heure: r.PostFormValue("heure")}
	msg := ""
	_, errH := time.Parse("15:04", x.Heure)
	j, errJ := time.Parse(formatJour, x.Jour)
	switch n := utf8.RuneCountInString(x.Titre); {
	case !slices.ContainsFunc(genres, func(g genreResa) bool { return g.Cle == x.Genre }):
		msg = "Sorte de réservation inconnue."
	case n < 1 || n > titreMax:
		msg = "La réservation doit faire entre 1 et 80 caractères."
	case utf8.RuneCountInString(x.Reference) > refMax:
		msg = "Référence trop longue (60 caractères)."
	case x.Jour != "" && (errJ != nil || j.Year() < 2000 || j.Year() > 2100):
		msg = "Date invalide."
	case x.Heure != "" && (errH != nil || len(x.Heure) != 5 || x.Jour == ""):
		msg = "Heure invalide (il faut aussi le jour)."
	}
	if s := strings.TrimSpace(r.PostFormValue("prix")); s != "" && msg == "" {
		p, err := budget.LireMontantOuZero(s)
		if err != nil {
			msg = "Prix invalide (ex. : 120 ou 89,90)."
		}
		x.Prix = p
	}
	auBudget := r.PostFormValue("budget") == "1" && x.Prix > 0 && c.Voit("budget")
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	vue, errV := strconv.ParseInt(r.PostFormValue("vue"), 10, 64)
	plein := false
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.ResasVoyage(ctx, v.ID)
		if err != nil {
			return err
		}
		if plein = len(l) >= resasMax; plein {
			return nil
		}
		// La même, notée depuis l'affichage de cette page : double envoi. Deux
		// billets identiques notés l'un après l'autre font bien deux lignes (la
		// page est revenue entre les deux, avec un nouveau numéro).
		if errV == nil && slices.ContainsFunc(l, func(y donnees.VoyageResa) bool {
			return y.ID > vue && y.Genre == x.Genre && y.Titre == x.Titre && y.Jour == x.Jour && y.Heure == x.Heure && y.Reference == x.Reference && y.Prix == x.Prix
		}) {
			return nil
		}
		if auBudget {
			o, err := budget.Ajouter(ctx, q, c, budget.Ecriture{Montant: x.Prix, Categorie: "vacances", Libelle: x.Titre, Jour: repetition.CleJour(c.Maintenant())})
			if err != nil {
				return err
			}
			x.OperationID = sql.NullInt64{Int64: o.ID, Valid: true}
		}
		_, err = q.CreerResa(ctx, x)
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if plein {
		m.a.Echec(w, r, http.StatusBadRequest, "60 réservations au plus par voyage.")
		return
	}
	m.a.Publier(c, mod, "")
	if auBudget {
		m.a.Publier(c, "budget", "")
	}
	m.a.Flash(w, "Réservation notée ✓")
	m.a.Rediriger(w, r, adresse(v.ID))
}

// supprimerResa : avec l'opération écrite au budget, s'il y en a une.
func (m *Module) supprimerResa(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.ResaParID(ctx, donnees.ResaParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Cette réservation n'existe plus.")
		return
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		if err := q.SupprimerResa(ctx, x.ID); err != nil || !x.OperationID.Valid {
			return err
		}
		return q.SupprimerOperation(ctx, donnees.SupprimerOperationParams{ID: x.OperationID.Int64, FamilleID: c.Famille.ID})
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if x.OperationID.Valid {
		m.a.Publier(c, "budget", "")
	}
	m.a.Flash(w, "Réservation supprimée")
	m.a.Rediriger(w, r, adresse(x.VoyageID))
}

// ---------- Ailleurs dans l'appli ----------

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.cartes(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	for _, k := range l { // rangés par date de départ : le premier pas fini
		if k.Quand != "" {
			return appli.Resume{Info: k.Nom + " · " + appli.Minuscule(k.Quand)}
		}
	}
	return appli.Resume{Info: "Aucun de prévu", Vide: len(l) == 0}
}

func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	departs, err := m.a.Q.DepartsPeriode(ctx, donnees.DepartsPeriodeParams{FamilleID: f.ID, Debut: du, Fin: au})
	if err != nil {
		return nil, err
	}
	var out []appli.Echeance
	for _, v := range departs {
		if j, err := time.ParseInLocation(formatJour, v.Du, debut.Location()); err == nil {
			out = append(out, appli.Echeance{Jour: j, Titre: "Départ : " + v.Nom, Emoji: v.Emoji, URL: adresse(v.ID), Module: mod})
		}
	}
	resas, err := m.a.Q.ResasPeriode(ctx, donnees.ResasPeriodeParams{FamilleID: f.ID, Du: du, Au: au})
	if err != nil {
		return nil, err
	}
	for _, x := range resas {
		if j, err := time.ParseInLocation(formatJour, x.Jour, debut.Location()); err == nil {
			t := x.Titre + " · " + x.Voyage
			if x.Heure != "" {
				t = x.Heure + " " + t
			}
			out = append(out, appli.Echeance{Jour: j, Titre: t, Emoji: emojiGenre(x.Genre), URL: adresse(x.VoyageID), Module: mod})
		}
	}
	return out, nil
}

func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherVoyages(ctx, donnees.ChercherVoyagesParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil {
		return nil, err
	}
	var out []appli.Resultat
	for _, v := range l {
		out = append(out, appli.Resultat{Emoji: v.Emoji, Titre: v.Nom, Detail: appli.Minuscule(appli.Periode(v.Du, v.Au, c.Maintenant())), URL: adresse(v.ID)})
	}
	return out, nil
}
