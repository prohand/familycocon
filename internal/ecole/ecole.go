// SPDX-License-Identifier: GPL-3.0-or-later

// Package ecole : l'emploi du temps des enfants. Des cours par jour de la
// semaine, toutes les semaines ou une sur deux (semaines A et B), masqués
// pendant les vacances et les jours fériés (donnés par l'agenda). Avec les
// devoirs (devoirs.go) et les affaires à prendre (sac.go).
//
// Droits : toute la famille voit l'emploi du temps ; un parent modifie celui
// de chaque enfant, un enfant le sien.
package ecole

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
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
)

// Module : le module Emploi du temps.
type Module struct{ a *appli.App }

const mod = "ecole"

// Bornes.
const (
	coursMax = 80 // par enfant
	nomMax   = 40
	salleMax = 30
)

const formatJour = "2006-01-02"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /ecole", mod, appli.Membre, m.page)
	a.Route("GET /ecole/contenu", mod, appli.Membre, m.contenu)
	a.Route("GET /ecole/nouveau", mod, appli.Membre, m.formulaire)
	a.Route("POST /ecole", mod, appli.Membre, m.creer)
	a.Route("POST /ecole/semaines", mod, appli.Membre, m.reglerSemaines)
	a.Route("POST /ecole/sac", mod, appli.Membre, m.sac)
	a.Route("GET /ecole/devoirs", mod, appli.Membre, m.pageDevoirs)
	a.Route("POST /ecole/devoirs", mod, appli.Membre, m.creerDevoir)
	a.Route("GET /ecole/devoirs/{id}", mod, appli.Membre, m.formulaireDevoir)
	a.Route("POST /ecole/devoirs/{id}/modifier", mod, appli.Membre, m.modifierDevoir)
	a.Route("POST /ecole/devoirs/{id}/cocher", mod, appli.Membre, m.cocherDevoir)
	a.Route("POST /ecole/devoirs/{id}/supprimer", mod, appli.Membre, m.supprimerDevoir)
	// Papiers à rendre (papiers.go).
	a.Route("GET /ecole/papiers", mod, appli.Membre, m.pagePapiers)
	a.Route("POST /ecole/papiers", mod, appli.Membre, m.creerPapier)
	a.Route("POST /ecole/papiers/{id}/rendre", mod, appli.Membre, m.rendrePapier)
	a.Route("POST /ecole/papiers/{id}/supprimer", mod, appli.Membre, m.supprimerPapier)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterMinute(m.rappelerPapiers)
	a.Route("GET /ecole/{id}", mod, appli.Membre, m.formulaire)
	a.Route("POST /ecole/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /ecole/{id}/supprimer", mod, appli.Membre, m.supprimer)
	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 1, Rendre: m.blocAccueil})
	a.AjouterTableau(appli.BlocAccueil{Module: mod, Ordre: 2, Rendre: m.blocTableau})
	a.AjouterDemain(mod, 1, m.demain)
	a.AjouterCalendrier(mod, m.calendrier)
	a.AjouterMinute(m.rappelerSacs)
	a.AjouterMinute(m.menage)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "🎒", Texte: "Un cours", URL: "/ecole/nouveau"})
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "📚", Texte: "Un devoir", URL: "/ecole/devoirs"})
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "📝", Texte: "Un papier à rendre", URL: "/ecole/papiers"})
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		if err := q.SupprimerCoursMembre(ctx, donnees.SupprimerCoursMembreParams{FamilleID: famille, MembreID: membre}); err != nil {
			return err
		}
		if err := q.SupprimerDevoirsMembre(ctx, donnees.SupprimerDevoirsMembreParams{FamilleID: famille, MembreID: membre}); err != nil {
			return err
		}
		if err := q.SupprimerPapiersEcoleMembre(ctx, donnees.SupprimerPapiersEcoleMembreParams{FamilleID: famille, MembreID: membre}); err != nil {
			return err
		}
		if err := q.SupprimerSacsMembre(ctx, donnees.SupprimerSacsMembreParams{FamilleID: famille, MembreID: membre}); err != nil {
			return err
		}
		return q.RetirerSemaineEcole(ctx, donnees.RetirerSemaineEcoleParams{FamilleID: famille, MembreID: membre})
	})
}

// modifiable : un parent, ou l'enfant lui-même.
func modifiable(c *appli.Contexte, eleve int64) bool {
	return c.EstParent() || eleve == c.Membre.ID
}

// planning : tous les cours de la famille.
type planning struct {
	cours  map[int64][]donnees.Cours // par enfant, dans l'ordre des jours et des heures
	lundiA map[int64]string          // un lundi de semaine A (absent : pas de semaines A/B)
	eleves []donnees.Membre          // les enfants, et les autres qui ont des cours
}

func (m *Module) charger(ctx context.Context, c *appli.Contexte) (*planning, error) {
	l, err := m.a.Q.CoursFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	p := &planning{cours: map[int64][]donnees.Cours{}, lundiA: map[int64]string{}}
	for _, x := range l {
		p.cours[x.MembreID] = append(p.cours[x.MembreID], x)
	}
	semaines, err := m.a.Q.SemainesEcole(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range semaines {
		p.lundiA[x.MembreID] = x.LundiA
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, mb := range membres {
		if mb.Role == appli.RoleEnfant || len(p.cours[mb.ID]) > 0 {
			p.eleves = append(p.eleves, mb)
		}
	}
	return p, nil
}

// lettre : « A » ou « B » pour la semaine du jour j ; vide si l'enfant n'a
// pas de semaines A et B. Une semaine sur deux depuis le lundi connu.
func lettre(lundiA string, j time.Time) string {
	ref, err := time.Parse(formatJour, lundiA)
	if err != nil {
		return ""
	}
	// Dates sans fuseau : un changement d'heure ne décale rien.
	l, _ := time.Parse(formatJour, repetition.CleJour(repetition.Lundi(j)))
	if int(l.Sub(ref).Hours()/24/7)%2 == 0 {
		return "A"
	}
	return "B"
}

// du : les cours de cet enfant le jour j (sans regarder les vacances).
func (p *planning) du(eleve int64, j time.Time) []donnees.Cours {
	return filtrer(p.cours[eleve], int64(repetition.NumeroJour(j)), lettre(p.lundiA[eleve], j))
}

// filtrer : les cours d'un jour de la semaine, une semaine A ou B (vide :
// pas de semaines A et B, tous les cours).
func filtrer(l []donnees.Cours, jour int64, semaine string) []donnees.Cours {
	var out []donnees.Cours
	for _, x := range l {
		if x.Jour == jour && (x.Semaine == "" || semaine == "" || x.Semaine == semaine) {
			out = append(out, x)
		}
	}
	return out
}

// Heure : « 08:30 » → « 8 h 30 », « 14:00 » → « 14 h ».
func Heure(s string) string {
	h, mn, ok := strings.Cut(s, ":")
	if !ok {
		return s
	}
	h = strings.TrimPrefix(h, "0")
	if h == "" {
		h = "0"
	}
	if mn == "00" {
		return h + " h"
	}
	return h + " h " + mn
}

// ligneCours : un cours de la page.
type ligneCours struct {
	donnees.Cours
}

// HeureDebut, HeureFin : pour l'affichage.
func (l ligneCours) HeureDebut() string { return Heure(l.Debut) }
func (l ligneCours) HeureFin() string   { return Heure(l.Fin) }

func enLignes(l []donnees.Cours) []ligneCours {
	var out []ligneCours
	for _, x := range l {
		out = append(out, ligneCours{x})
	}
	return out
}

// horaires : « 8 h 30 – 16 h 30 », du premier au dernier cours.
func horaires(l []donnees.Cours) string {
	debut, fin := l[0].Debut, l[0].Fin
	for _, x := range l {
		debut, fin = min(debut, x.Debut), max(fin, x.Fin)
	}
	return Heure(debut) + " – " + Heure(fin)
}

type jourCours struct {
	N          int
	Nom        string // « Lundi »
	Aujourdhui bool
	Cours      []ligneCours
}

type vueEcole struct {
	Eleves   []donnees.Membre
	Eleve    *donnees.Membre
	Peut     bool
	Jours    []jourCours
	Vide     bool
	AB       bool   // l'enfant a des semaines A et B
	Semaine  string // celle montrée
	Courante string // celle en cours
	// ARegler : des cours sont en semaine A ou B, mais on ne sait pas
	// laquelle est en cours.
	ARegler bool
	Conge   string // « Vacances de Noël », « Noël » : pas d'école aujourd'hui
	// SansVacances : aucune zone choisie dans l'agenda (parents seulement).
	SansVacances bool
	Devoirs      int // à faire (si ce membre les voit)
	Papiers      int // à rendre
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte, r *http.Request) (*vueEcole, error) {
	p, err := m.charger(ctx, c)
	if err != nil {
		return nil, err
	}
	v := &vueEcole{Eleves: p.eleves}
	if len(p.eleves) == 0 {
		return v, nil
	}
	// Celui demandé, sinon soi-même, sinon le premier.
	v.Eleve = &p.eleves[0]
	voulu, _ := strconv.ParseInt(r.FormValue("enfant"), 10, 64)
	for _, id := range []int64{c.Membre.ID, voulu} {
		if i := slices.IndexFunc(p.eleves, func(mb donnees.Membre) bool { return mb.ID == id }); i >= 0 {
			v.Eleve = &p.eleves[i]
		}
	}
	id, auj := v.Eleve.ID, c.Maintenant()
	cours := p.cours[id]
	v.Peut, v.Vide = modifiable(c, id), len(cours) == 0
	v.Courante = lettre(p.lundiA[id], auj)
	v.AB = v.Courante != ""
	if v.Semaine = v.Courante; v.AB && (r.FormValue("semaine") == "A" || r.FormValue("semaine") == "B") {
		v.Semaine = r.FormValue("semaine")
	}
	v.ARegler = !v.AB && slices.ContainsFunc(cours, func(x donnees.Cours) bool { return x.Semaine != "" })
	for n := 1; n <= 7; n++ {
		l := filtrer(cours, int64(n), v.Semaine)
		if n > 5 && len(l) == 0 {
			continue // samedi, dimanche : seulement s'il y a cours
		}
		v.Jours = append(v.Jours, jourCours{N: n, Nom: joursLongs[n], Cours: enLignes(l),
			Aujourdhui: n == repetition.NumeroJour(auj) && v.Semaine == v.Courante})
	}
	conges, err := m.conges(ctx, c, auj, 1)
	if err != nil {
		return nil, err
	}
	v.Conge = conges[repetition.CleJour(auj)]
	papiers, err := m.papiers(ctx, c, p)
	if err != nil {
		return nil, err
	}
	for _, x := range papiers {
		if v.Eleve != nil && x.MembreID == v.Eleve.ID && x.RenduLe == 0 {
			v.Papiers++
		}
	}
	if v.Peut {
		l, err := m.devoirs(ctx, c, p, repetition.CleJour(auj))
		if err != nil {
			return nil, err
		}
		for _, d := range l {
			if d.MembreID == id && d.FaitLe == 0 {
				v.Devoirs++
			}
		}
	}
	if c.EstParent() && c.Voit("agenda") {
		l, err := m.a.Q.AbonnementsIcs(ctx, c.Famille.ID)
		if err != nil {
			return nil, err
		}
		v.SansVacances = !slices.ContainsFunc(l, func(x donnees.AgendaAbonnement) bool { return x.Genre == "vacances" })
	}
	return v, nil
}

var joursLongs = []string{"", "Lundi", "Mardi", "Mercredi", "Jeudi", "Vendredi", "Samedi", "Dimanche"}

// conges : les jours sans école, sur n jours à partir de celui de t.
func (m *Module) conges(ctx context.Context, c *appli.Contexte, t time.Time, n int) (map[string]string, error) {
	debut := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return m.a.Conges(ctx, c, debut, debut.AddDate(0, 0, n))
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c, r)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "ecole/semaine", "Emploi du temps", mod, v)
}

func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if !appli.EstFragment(r) {
		http.Redirect(w, r, "/ecole", http.StatusSeeOther)
		return
	}
	v, err := m.vue(r.Context(), c, r)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "ecole/semaine", "ecole", v)
}

// adresse : la page de cet enfant.
func adresse(eleve int64) string { return "/ecole?enfant=" + strconv.FormatInt(eleve, 10) }

// cours : le cours {id}, si ce membre peut le modifier. Répond sinon.
func (m *Module) cours(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Cours, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.CoursParID(r.Context(), donnees.CoursParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce cours n'existe plus.")
		return x, false
	}
	if !modifiable(c, x.MembreID) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou l'enfant lui-même) peut modifier cet emploi du temps.")
		return x, false
	}
	return x, true
}

type formCours struct {
	Nouveau bool
	Cours   donnees.Cours
	Eleves  []donnees.Membre // à la création : pour qui
	Jours   []string
	NomMax  int
	Retour  string
	// AffairesMax : longueur des affaires à prendre.
	AffairesMax int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := formCours{Nouveau: r.PathValue("id") == "", Jours: joursLongs, NomMax: nomMax, AffairesMax: affairesMax, Retour: "/ecole"}
	titre := "Nouveau cours"
	if f.Nouveau {
		p, err := m.charger(r.Context(), c)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		for _, mb := range p.eleves {
			if modifiable(c, mb.ID) {
				f.Eleves = append(f.Eleves, mb)
			}
		}
		q := r.URL.Query()
		f.Cours = donnees.Cours{Jour: 1}
		if n, err := strconv.ParseInt(q.Get("jour"), 10, 64); err == nil && n >= 1 && n <= 7 {
			f.Cours.Jour = n
		}
		if heureValide(q.Get("debut")) {
			f.Cours.Debut = q.Get("debut")
		}
		if s := q.Get("semaine"); s == "A" || s == "B" {
			f.Cours.Semaine = s
		}
		voulu, _ := strconv.ParseInt(q.Get("enfant"), 10, 64)
		for i, mb := range f.Eleves {
			if i == 0 || mb.ID == voulu {
				f.Cours.MembreID = mb.ID
			}
		}
	} else {
		x, ok := m.cours(w, r, c)
		if !ok {
			return
		}
		f.Cours, titre = x, x.Nom
	}
	if f.Cours.MembreID != 0 {
		f.Retour = adresse(f.Cours.MembreID)
	}
	m.a.Afficher(w, r, c, "ecole/formulaire", titre, mod, f)
}

// heureValide : « 08:30 ».
func heureValide(s string) bool {
	_, err := time.Parse("15:04", s)
	return err == nil && len(s) == 5
}

// lire : les champs d'un cours ; msg : ce qui ne va pas.
func lire(r *http.Request) (x donnees.Cours, msg string) {
	x.Nom = strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	x.Salle = strings.Join(strings.Fields(r.PostFormValue("salle")), " ")
	x.Affaires = strings.Join(strings.Fields(r.PostFormValue("affaires")), " ")
	x.Debut, x.Fin, x.Semaine = r.PostFormValue("debut"), r.PostFormValue("fin"), r.PostFormValue("semaine")
	x.Jour, _ = strconv.ParseInt(r.PostFormValue("jour"), 10, 64)
	switch n := utf8.RuneCountInString(x.Nom); {
	case n < 1 || n > nomMax:
		return x, "Le nom du cours doit faire entre 1 et 40 caractères."
	case utf8.RuneCountInString(x.Salle) > salleMax:
		return x, "Salle trop longue (30 caractères)."
	case utf8.RuneCountInString(x.Affaires) > affairesMax:
		return x, "Affaires à prendre : 120 caractères au plus."
	case x.Jour < 1 || x.Jour > 7:
		return x, "Jour invalide."
	case !heureValide(x.Debut) || !heureValide(x.Fin):
		return x, "Heure invalide."
	case x.Fin <= x.Debut:
		return x, "La fin doit être après le début."
	case x.Semaine != "" && x.Semaine != "A" && x.Semaine != "B":
		return x, "Semaine inconnue."
	}
	return x, ""
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	eleve, _ := strconv.ParseInt(r.PostFormValue("enfant"), 10, 64)
	mb, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: eleve, FamilleID: c.Famille.ID})
	if err != nil || mb.Actif == 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un enfant.")
		return
	}
	if !modifiable(c, eleve) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou l'enfant lui-même) peut modifier cet emploi du temps.")
		return
	}
	x, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterCours(ctx, donnees.CompterCoursParams{FamilleID: c.Famille.ID, MembreID: eleve}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= coursMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 80 cours : supprimez-en un d'abord.")
		return
	}
	if err := m.a.Q.CreerCours(ctx, donnees.CreerCoursParams{FamilleID: c.Famille.ID, MembreID: eleve, Jour: x.Jour, Debut: x.Debut, Fin: x.Fin,
		Nom: x.Nom, Salle: x.Salle, Semaine: x.Semaine, Affaires: x.Affaires, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" ajouté ("+appli.Minuscule(joursLongs[x.Jour])+" à "+Heure(x.Debut)+") ✓")
	if r.PostFormValue("encore") == "1" {
		// Le cours suivant : même jour, à la suite.
		m.a.Rediriger(w, r, adresseNouveau(eleve, x))
		return
	}
	m.a.Rediriger(w, r, adresse(eleve))
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, ok := m.cours(w, r, c)
	if !ok {
		return
	}
	x, msg := lire(r)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierCours(r.Context(), donnees.ModifierCoursParams{Jour: x.Jour, Debut: x.Debut, Fin: x.Fin, Nom: x.Nom, Salle: x.Salle,
		Semaine: x.Semaine, Affaires: x.Affaires, ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Cours enregistré ✓")
	m.a.Rediriger(w, r, adresse(ancien.MembreID))
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.cours(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerCours(r.Context(), donnees.SupprimerCoursParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" supprimé")
	m.a.Rediriger(w, r, adresse(x.MembreID))
}

// reglerSemaines : « cette semaine est une semaine A » (ou B, ou pas de
// semaines A et B).
func (m *Module) reglerSemaines(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	eleve, _ := strconv.ParseInt(r.PostFormValue("enfant"), 10, 64)
	mb, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: eleve, FamilleID: c.Famille.ID})
	if err != nil || mb.Actif == 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Choisissez un enfant.")
		return
	}
	if !modifiable(c, eleve) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou l'enfant lui-même) peut modifier cet emploi du temps.")
		return
	}
	lundi, texte := repetition.Lundi(c.Maintenant()), ""
	switch r.PostFormValue("choix") {
	case "":
		texte = "Même emploi du temps toutes les semaines ✓"
		err = m.a.Q.RetirerSemaineEcole(ctx, donnees.RetirerSemaineEcoleParams{FamilleID: c.Famille.ID, MembreID: eleve})
	case "A", "B":
		texte = "Cette semaine est une semaine " + r.PostFormValue("choix") + " ✓"
		if r.PostFormValue("choix") == "B" {
			lundi = lundi.AddDate(0, 0, -7)
		}
		err = m.a.Q.ReglerSemaineEcole(ctx, donnees.ReglerSemaineEcoleParams{MembreID: eleve, FamilleID: c.Famille.ID, LundiA: repetition.CleJour(lundi)})
	default:
		m.a.Echec(w, r, http.StatusBadRequest, "Choix inconnu.")
		return
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, texte)
	m.a.Rediriger(w, r, adresse(eleve))
}

// chercher : recherche globale (nom du cours).
func (m *Module) chercher(ctx context.Context, c *appli.Contexte, q string) ([]appli.Resultat, error) {
	l, err := m.a.Q.ChercherCours(ctx, donnees.ChercherCoursParams{FamilleID: c.Famille.ID, Motif: q})
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	var out []appli.Resultat
	for _, x := range l {
		out = append(out, appli.Resultat{Emoji: "🎒", Titre: x.Nom, URL: adresse(x.MembreID),
			Detail: x.Prenom + ", " + appli.Minuscule(joursLongs[x.Jour]) + " à " + Heure(x.Debut)})
	}
	devoirs, err := m.chercherDevoirs(ctx, c, q)
	return append(out, devoirs...), err
}
