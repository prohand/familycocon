// SPDX-License-Identifier: GPL-3.0-or-later

// Package medicaments : les prises du jour à cocher, un rappel à l'heure, et
// ce qu'il reste dans la boîte. Pour les parents seulement (module
// « Parents » du catalogue : pages, échéances et rappels compris).
//
// L'appli note ce qui est écrit sur l'ordonnance, rien de plus : aucun
// conseil de dose.
package medicaments

import (
	"context"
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

// Module : le module Médicaments.
type Module struct{ a *appli.App }

const mod = "medicaments"

// Bornes.
const (
	medicamentsMax = 100 // par famille
	nomMax         = 60
	doseMax        = 40
	noteMax        = 300
	heuresMax      = 6 // prises par jour
	tousLesMax     = 60
	stockMax       = 9999
	joursPrises    = 400 // historique gardé
	// joursAvantFin : prévenir quand il reste moins de prises que pour ces
	// jours-là ; stockBas : la même chose pour un « si besoin ».
	joursAvantFin = 5
	stockBas      = 3
)

const formatJour = "2006-01-02"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /medicaments", mod, appli.Parent, m.page)
	a.Route("GET /medicaments/nouveau", mod, appli.Parent, m.formulaire)
	a.Route("POST /medicaments", mod, appli.Parent, m.creer)
	a.Route("GET /medicaments/{id}", mod, appli.Parent, m.formulaire)
	a.Route("POST /medicaments/{id}", mod, appli.Parent, m.modifier)
	a.Route("POST /medicaments/{id}/prise", mod, appli.Parent, m.prise)
	a.Route("POST /medicaments/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.AjouterMinute(m.envoyerRappels)
	a.AjouterMinute(m.menage)
	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 1, Rendre: m.blocAccueil})
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "💊", Texte: "Un médicament", URL: "/medicaments/nouveau", Parents: true})
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		return q.SupprimerMedicamentsMembre(ctx, donnees.SupprimerMedicamentsMembreParams{FamilleID: famille, MembreID: membre})
	})
}

// ---------- Calculs (sans la base) ----------

// heuresDe : « 08:00,20:00 » → les heures (vide : « si besoin »).
func heuresDe(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// prevues : les heures de prise ce jour-là (aucune hors du traitement).
func prevues(x donnees.Medicament, jour string) []string {
	if jour < x.Du || (x.Au != "" && jour > x.Au) {
		return nil
	}
	if x.TousLes > 1 {
		du, err1 := time.Parse(formatJour, x.Du)
		j, err2 := time.Parse(formatJour, jour)
		if err1 != nil || err2 != nil || int64(j.Sub(du).Hours()/24)%x.TousLes != 0 {
			return nil
		}
	}
	return heuresDe(x.Heures)
}

// fini : le traitement est terminé.
func fini(x donnees.Medicament, jour string) bool { return x.Au != "" && jour > x.Au }

// finStock : le dernier jour couvert par ce qu'il reste (faux : stock pas
// suivi, « si besoin », ou assez pour finir le traitement). prises : déjà
// prises aujourd'hui.
func finStock(x donnees.Medicament, aujourdhui time.Time, prises int) (time.Time, bool) {
	if x.Stock < 0 || x.Heures == "" {
		return time.Time{}, false
	}
	reste := int(x.Stock)
	j, _ := time.Parse(formatJour, repetition.CleJour(aujourdhui)) // sans fuseau : des jours entiers
	for i := range 1000 {
		cle := repetition.CleJour(j)
		if fini(x, cle) {
			return time.Time{}, false
		}
		n := len(prevues(x, cle))
		if i == 0 {
			n = max(0, n-prises)
		}
		if n > reste {
			return j.AddDate(0, 0, -1), true
		}
		reste -= n
		j = j.AddDate(0, 0, 1)
	}
	return time.Time{}, false // assez pour des années
}

// ---------- Page ----------

// prise : une prise du jour (ou « si besoin »).
type prise struct {
	donnees.Medicament
	Membre *donnees.Membre
	Heure  string
	Faite  bool
	Retard bool   // l'heure est passée
	Par    string // qui l'a cochée
}

// ligne : un médicament de la liste.
type ligne struct {
	donnees.Medicament
	Membre   *donnees.Membre
	Quand    string // « 08:00 et 20:00, jusqu'au 24/12 », « Si besoin »
	Reste    string // « Reste 12 prises »
	Bas      bool   // bientôt fini : à racheter
	Derniere string // si besoin : « Dernière prise : aujourd'hui à 14:20 »
	Fini     bool
}

type vue struct {
	Jour       string // 2026-12-24
	Titre      string // « Jeudi 24 décembre »
	Prises     []prise
	Reste      int // pas encore cochées
	SiBesoin   []ligne
	Libres     []prise // « si besoin » pris aujourd'hui
	Lignes     []ligne
	Termines   []ligne
	DeLAccueil bool
}

// quand : le rythme d'un médicament, en clair.
func quand(x donnees.Medicament, maintenant time.Time) string {
	t := "Si besoin"
	if h := heuresDe(x.Heures); len(h) > 0 {
		t = strings.Join(h, ", ")
		if x.TousLes > 1 {
			t += ", tous les " + strconv.FormatInt(x.TousLes, 10) + " jours"
		}
	}
	date := func(s string) string {
		j, _ := time.Parse(formatJour, s)
		return appli.DateCourte(j, maintenant)
	}
	if x.Du > repetition.CleJour(maintenant) {
		t += ", à partir du " + date(x.Du)
	}
	if x.Au != "" {
		t += ", jusqu'au " + date(x.Au)
	}
	return t
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte) (*vue, error) {
	l, err := m.a.Q.MedicamentsFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	maintenant := c.Maintenant()
	auj, heure := repetition.CleJour(maintenant), maintenant.Format("15:04")
	v := &vue{Jour: auj, Titre: appli.DateLongue(maintenant)}
	if len(l) == 0 {
		return v, nil
	}
	faites, err := m.a.Q.PrisesDepuis(ctx, donnees.PrisesDepuisParams{FamilleID: c.Famille.ID, Depuis: auj})
	if err != nil {
		return nil, err
	}
	dernieres, err := m.a.Q.DernieresPrises(ctx, c.Famille.ID)
	if err != nil {
		return nil, err
	}
	derniere := map[int64]int64{}
	for _, d := range dernieres {
		derniere[d.MedicamentID] = d.PrisLe
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	for _, x := range l {
		mb := parID[x.MembreID]
		if mb == nil {
			continue
		}
		miennes := map[string]string{} // heure → qui l'a cochée
		for _, f := range faites {
			if f.MedicamentID == x.ID && f.Jour == auj {
				miennes[f.Heure] = ""
				if p := parID[f.Par.Int64]; f.Par.Valid && p != nil {
					miennes[f.Heure] = p.Nom
				}
			}
		}
		lg := ligne{Medicament: x, Membre: mb, Quand: quand(x, maintenant), Fini: fini(x, auj)}
		heures := prevues(x, auj)
		for _, h := range heures {
			par, ok := miennes[h]
			p := prise{Medicament: x, Membre: mb, Heure: h, Faite: ok, Par: par, Retard: !ok && h < heure}
			if !ok {
				v.Reste++
			}
			v.Prises = append(v.Prises, p)
			delete(miennes, h)
		}
		if x.Stock >= 0 {
			lg.Reste = "Reste " + appli.Pluriel(x.Stock, "prise", "prises")
			if x.Heures == "" {
				lg.Bas = x.Stock <= stockBas
			} else if j, ok := finStock(x, maintenant, len(heures)-restantes(v.Prises, x.ID)); ok {
				lg.Bas = repetition.CleJour(j) < repetition.CleJour(maintenant.AddDate(0, 0, joursAvantFin))
				if j.Before(jourSeul(maintenant)) {
					lg.Reste += " : plus assez pour aujourd'hui"
				} else {
					lg.Reste += ", jusqu'au " + appli.DateCourte(j, maintenant)
				}
			}
			lg.Bas = lg.Bas && !lg.Fini
		}
		switch {
		case lg.Fini:
			v.Termines = append(v.Termines, lg)
			continue
		case x.Heures == "" && auj >= x.Du:
			if t := derniere[x.ID]; t > 0 {
				d := time.Unix(t, 0).In(c.Lieu)
				lg.Derniere = "Dernière prise : " + appli.JourProche(d, maintenant) + " à " + d.Format("15:04")
			}
			v.SiBesoin = append(v.SiBesoin, lg)
			for h, par := range miennes {
				v.Libres = append(v.Libres, prise{Medicament: x, Membre: mb, Heure: h, Faite: true, Par: par})
			}
		}
		v.Lignes = append(v.Lignes, lg)
	}
	parHeure := func(a, b prise) int { return strings.Compare(a.Heure, b.Heure) }
	slices.SortStableFunc(v.Prises, parHeure)
	slices.SortStableFunc(v.Libres, parHeure)
	return v, nil
}

// restantes : les prises de ce médicament pas encore cochées aujourd'hui.
func restantes(l []prise, id int64) int {
	n := 0
	for _, p := range l {
		if p.ID == id && !p.Faite {
			n++
		}
	}
	return n
}

// jourSeul : le jour de t, sans heure ni fuseau (comme finStock).
func jourSeul(t time.Time) time.Time {
	j, _ := time.Parse(formatJour, repetition.CleJour(t))
	return j
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Afficher(w, r, c, "medicaments/liste", "Médicaments", mod, v)
}

// ---------- Prises ----------

// prise : coche (fait=1) ou décoche une prise d'aujourd'hui. Sans heure,
// pour un « si besoin » : maintenant. Le stock suit.
func (m *Module) prise(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, ok := m.medicament(w, r, c)
	if !ok {
		return
	}
	maintenant := c.Maintenant()
	auj, heure, fait := repetition.CleJour(maintenant), r.PostFormValue("heure"), r.PostFormValue("fait") == "1"
	if j := r.PostFormValue("jour"); j != "" && j != auj {
		m.a.Echec(w, r, http.StatusBadRequest, "La journée a changé : rechargez la page.")
		return
	}
	switch {
	case x.Heures == "" && fait:
		if auj < x.Du || fini(x, auj) {
			m.a.Echec(w, r, http.StatusBadRequest, "Ce traitement n'est pas en cours.")
			return
		}
		heure = maintenant.Format("15:04")
	case x.Heures != "" && !slices.Contains(prevues(x, auj), heure):
		m.a.Echec(w, r, http.StatusBadRequest, "Cette prise n'est pas prévue aujourd'hui.")
		return
	}
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		var n int64
		var err error
		delta := int64(1)
		if fait {
			delta = -1
			n, err = q.NoterPrise(ctx, donnees.NoterPriseParams{MedicamentID: x.ID, Jour: auj, Heure: heure, PrisLe: maintenant.Unix(), Par: appli.IDMembre(c)})
		} else {
			n, err = q.RetirerPrise(ctx, donnees.RetirerPriseParams{MedicamentID: x.ID, Jour: auj, Heure: heure})
		}
		if err != nil || n == 0 {
			return err // déjà coché (ou décoché) par l'autre parent : le stock ne bouge pas deux fois
		}
		return q.BougerStock(ctx, donnees.BougerStockParams{Delta: delta, ID: x.ID, FamilleID: c.Famille.ID})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	if r.PostFormValue("retour") == "accueil" {
		m.a.Rediriger(w, r, "/")
		return
	}
	m.a.Rediriger(w, r, "/medicaments")
}

// ---------- Formulaire ----------

type formMedicament struct {
	Nouveau                  bool
	M                        donnees.Medicament
	Heures                   []string // toujours heuresMax cases
	Membres                  []donnees.Membre
	Stock                    string
	NomMax, DoseMax, NoteMax int
	TousLesMax, StockMax     int
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f := formMedicament{Nouveau: r.PathValue("id") == "", Membres: membres, Heures: make([]string, heuresMax),
		NomMax: nomMax, DoseMax: doseMax, NoteMax: noteMax, TousLesMax: tousLesMax, StockMax: stockMax}
	titre := "Nouveau médicament"
	if f.Nouveau {
		f.M = donnees.Medicament{MembreID: c.Membre.ID, TousLes: 1, Du: repetition.CleJour(c.Maintenant()), Stock: -1}
	} else {
		x, ok := m.medicament(w, r, c)
		if !ok {
			return
		}
		f.M, titre = x, x.Nom
		copy(f.Heures, heuresDe(x.Heures))
	}
	if f.M.Stock >= 0 {
		f.Stock = strconv.FormatInt(f.M.Stock, 10)
	}
	m.a.Afficher(w, r, c, "medicaments/formulaire", titre, mod, f)
}

// medicament : le médicament {id} de la famille. Répond s'il n'existe pas.
func (m *Module) medicament(w http.ResponseWriter, r *http.Request, c *appli.Contexte) (donnees.Medicament, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	x, err := m.a.Q.MedicamentParID(r.Context(), donnees.MedicamentParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Ce médicament n'est plus dans la liste.")
		return x, false
	}
	return x, true
}

// entier : un nombre du formulaire ; vide : defaut ; illisible : -2.
func entier(s string, defaut int64) int64 {
	if s = strings.TrimSpace(s); s == "" {
		return defaut
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return -2
	}
	return n
}

// lire : les champs du formulaire ; msg : ce qui ne va pas.
func (m *Module) lire(r *http.Request, c *appli.Contexte) (x donnees.Medicament, msg string) {
	x.Nom = strings.Join(strings.Fields(r.PostFormValue("nom")), " ")
	x.Dose = strings.Join(strings.Fields(r.PostFormValue("dose")), " ")
	x.Note = strings.TrimSpace(r.PostFormValue("note"))
	x.Du, x.Au = r.PostFormValue("du"), r.PostFormValue("au")
	x.TousLes, x.Stock = entier(r.PostFormValue("tous_les"), 1), entier(r.PostFormValue("stock"), -1)
	x.MembreID, _ = strconv.ParseInt(r.PostFormValue("membre"), 10, 64)
	if mb, err := m.a.Q.MembreParID(r.Context(), donnees.MembreParIDParams{ID: x.MembreID, FamilleID: c.Famille.ID}); err != nil || mb.Actif == 0 {
		return x, "Pour qui ?"
	}
	var heures []string
	for _, h := range r.PostForm["heure"] {
		if h == "" || slices.Contains(heures, h) {
			continue
		}
		if _, err := time.Parse("15:04", h); err != nil || len(h) != 5 {
			return x, "Heure invalide."
		}
		heures = append(heures, h)
	}
	if len(heures) > heuresMax {
		return x, "6 prises par jour au plus."
	}
	slices.Sort(heures)
	x.Heures = strings.Join(heures, ",")
	valide := func(s string) bool {
		j, err := time.Parse(formatJour, s)
		return err == nil && j.Year() >= 2000 && j.Year() <= 2100
	}
	switch n := utf8.RuneCountInString(x.Nom); {
	case n < 1 || n > nomMax:
		return x, "Le nom doit faire entre 1 et 60 caractères."
	case utf8.RuneCountInString(x.Dose) > doseMax:
		return x, "Dose trop longue (40 caractères)."
	case utf8.RuneCountInString(x.Note) > noteMax:
		return x, "Note trop longue (300 caractères)."
	case x.TousLes < 1 || x.TousLes > tousLesMax:
		return x, "Tous les combien de jours ? (1 à 60)"
	case x.Stock < -1 || x.Stock > stockMax:
		return x, "Nombre de prises restantes invalide."
	case !valide(x.Du) || (x.Au != "" && !valide(x.Au)):
		return x, "Date invalide."
	case x.Au != "" && x.Au < x.Du:
		return x, "La fin doit être après le début."
	}
	return x, ""
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, msg := m.lire(r, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterMedicaments(ctx, c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= medicamentsMax {
		m.a.Echec(w, r, http.StatusBadRequest, "Il y a déjà 100 médicaments : supprimez-en d'abord.")
		return
	}
	if err := m.a.Q.CreerMedicament(ctx, donnees.CreerMedicamentParams{FamilleID: c.Famille.ID, MembreID: x.MembreID, Nom: x.Nom, Dose: x.Dose,
		Heures: x.Heures, TousLes: x.TousLes, Du: x.Du, Au: x.Au, Stock: x.Stock, Note: x.Note, CreeLe: time.Now().Unix()}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" ajouté ✓")
	m.a.Rediriger(w, r, "/medicaments")
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ancien, ok := m.medicament(w, r, c)
	if !ok {
		return
	}
	x, msg := m.lire(r, c)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if err := m.a.Q.ModifierMedicament(r.Context(), donnees.ModifierMedicamentParams{MembreID: x.MembreID, Nom: x.Nom, Dose: x.Dose, Heures: x.Heures,
		TousLes: x.TousLes, Du: x.Du, Au: x.Au, Stock: x.Stock, Note: x.Note, ID: ancien.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, "/medicaments")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, ok := m.medicament(w, r, c)
	if !ok {
		return
	}
	if err := m.a.Q.SupprimerMedicament(r.Context(), donnees.SupprimerMedicamentParams{ID: x.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, x.Nom+" supprimé")
	m.a.Rediriger(w, r, "/medicaments")
}
