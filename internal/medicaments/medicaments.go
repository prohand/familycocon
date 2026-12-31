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
type Module struct {
	a       *appli.App
	accueil appli.MemoRequete[*vue] // tuile et bloc de l'accueil
}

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
	a.Route("GET /medicaments/imprimer", mod, appli.Parent, m.imprimer)
	a.Route("GET /medicaments/{id}", mod, appli.Parent, m.formulaire)
	a.Route("POST /medicaments/{id}", mod, appli.Parent, m.modifier)
	a.Route("POST /medicaments/{id}/prise", mod, appli.Parent, m.prise)
	a.Route("POST /medicaments/{id}/supprimer", mod, appli.Parent, m.supprimer)
	a.AjouterMinute(m.envoyerRappels)
	a.AjouterJour(m.menage)
	a.AjouterResume(mod, m.resume)
	a.AjouterProgramme(mod, m.programme)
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

// finPrevue : finStock depuis le jour où le stock a été compté. Compté il y a
// 3 jours et rien coché depuis : 3 jours de prises en moins, au lieu d'une fin
// qui recule chaque jour. faites : les prises de ce jour-là (PrisesEtStock).
func finPrevue(x donnees.Medicament, aujourdhui time.Time, faites []donnees.MedicamentPrise) (time.Time, bool) {
	depuis := jourSeul(aujourdhui)
	if j, err := time.Parse(formatJour, x.StockLe); err == nil && j.Before(depuis) {
		depuis = j
	}
	cle := repetition.CleJour(depuis)
	n, heures := 0, prevues(x, cle)
	for _, p := range faites {
		// Heure retirée du traitement : ne compte pas (comme la page).
		if p.MedicamentID == x.ID && p.Jour == cle && slices.Contains(heures, p.Heure) {
			n++
		}
	}
	return finStock(x, depuis, n)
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
	// Après minuit, jusqu'à 4 h : les prises de la veille pas cochées.
	JourVeille string
	Veille     []prise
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
	faites, err := m.a.Q.PrisesEtStock(ctx, donnees.PrisesEtStockParams{FamilleID: c.Famille.ID, Aujourdhui: auj})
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
			} else if j, ok := finPrevue(x, maintenant, faites); ok {
				lg.Bas = repetition.CleJour(j) < repetition.CleJour(maintenant.AddDate(0, 0, joursAvantFin))
				if fin := jourSeul(maintenant); j.Before(fin) && x.Stock > 0 && x.StockLe != "" && x.StockLe < auj {
					// Prises pas cochées : la boîte est sans doute finie.
					le, _ := time.Parse(formatJour, x.StockLe)
					lg.Reste += " le " + appli.DateCourte(le, maintenant) + " : à recompter"
				} else if j.Before(fin) {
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
	// Seulement celles pas cochées : une prise déjà donnée ne doit pas se
	// présenter comme à donner.
	if maintenant := c.Maintenant(); maintenant.Hour() < finVeille {
		v.JourVeille = repetition.CleJour(maintenant.AddDate(0, 0, -1))
		l, err := m.prisesDuJour(r.Context(), c, v, v.JourVeille)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		v.Veille = slices.DeleteFunc(l, func(p prise) bool { return p.Faite })
	}
	m.a.Afficher(w, r, c, "medicaments/liste", "Médicaments", mod, v)
}

// personne : les traitements en cours de quelqu'un, pour le médecin.
type personne struct {
	Membre *donnees.Membre
	Lignes []ligne
}

// imprimer : la liste à donner au médecin ou à la nounou, une feuille par
// personne (?membre= : une seule).
func (m *Module) imprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	v, err := m.vue(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	var tous, l []personne
	for _, x := range v.Lignes {
		i := slices.IndexFunc(tous, func(p personne) bool { return p.Membre.ID == x.MembreID })
		if i < 0 {
			i, tous = len(tous), append(tous, personne{Membre: x.Membre})
		}
		tous[i].Lignes = append(tous[i].Lignes, x)
	}
	choisi, _ := strconv.ParseInt(r.URL.Query().Get("membre"), 10, 64)
	for _, p := range tous {
		if choisi == 0 || p.Membre.ID == choisi {
			l = append(l, p)
		}
	}
	m.a.Afficher(w, r, c, "medicaments/imprimer", "Traitements en cours", mod,
		map[string]any{"Date": appli.DateLongueAn(c.Maintenant(), time.Time{}), "Tous": tous, "Choisi": choisi, "Personnes": l})
}

// ---------- Prises ----------

// finVeille : jusqu'à cette heure, une prise de la veille est encore montrée
// si elle n'est pas cochée, et peut l'être.
const finVeille = 4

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
	jour := auj
	if j := r.PostFormValue("jour"); j == repetition.CleJour(maintenant.AddDate(0, 0, -1)) && maintenant.Hour() < finVeille && x.Heures != "" {
		jour = j // la prise de 23 h, cochée après minuit
	} else if j != "" && j != auj {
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
	case x.Heures != "" && !slices.Contains(prevues(x, jour), heure):
		m.a.Echec(w, r, http.StatusBadRequest, "Cette prise n'est pas prévue aujourd'hui.")
		return
	}
	err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		// Déjà coché (ou décoché) par l'autre parent : le stock ne bouge pas
		// deux fois. Boîte vide : rien à enlever, donc rien à rendre.
		if !fait {
			l, err := q.RetirerPrise(ctx, donnees.RetirerPriseParams{MedicamentID: x.ID, Jour: jour, Heure: heure})
			if err != nil || len(l) == 0 || l[0] == 0 {
				return err
			}
			return q.BougerStock(ctx, donnees.BougerStockParams{Delta: 1, Jour: auj, ID: x.ID, FamilleID: c.Famille.ID})
		}
		y, err := q.MedicamentParID(ctx, donnees.MedicamentParIDParams{ID: x.ID, FamilleID: c.Famille.ID})
		if err != nil {
			return err
		}
		p := donnees.NoterPriseParams{MedicamentID: x.ID, Jour: jour, Heure: heure, PrisLe: maintenant.Unix(), Par: appli.IDMembre(c)}
		if y.Stock > 0 {
			p.Decompte = 1
		}
		if n, err := q.NoterPrise(ctx, p); err != nil || n == 0 || p.Decompte == 0 {
			return err
		}
		return q.BougerStock(ctx, donnees.BougerStockParams{Delta: -1, Jour: auj, ID: x.ID, FamilleID: c.Famille.ID})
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
	Compte                   string // le jour où le stock a été compté (vide : aujourd'hui)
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
		if j, err := time.Parse(formatJour, f.M.StockLe); err == nil && f.M.StockLe < repetition.CleJour(c.Maintenant()) {
			f.Compte = appli.DateCourte(j, c.Maintenant())
		}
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
		Heures: x.Heures, TousLes: x.TousLes, Du: x.Du, Au: x.Au, Stock: x.Stock, StockLe: repetition.CleJour(c.Maintenant()), Note: x.Note, CreeLe: time.Now().Unix()}); err != nil {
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
	// Stock pas touché dans le formulaire : une prise a pu le faire baisser
	// depuis son ouverture.
	garder := int64(0)
	if v, connu := r.PostForm["stock_avant"]; connu && v[0] == r.PostFormValue("stock") {
		garder = 1
	}
	garderDate := garder
	if r.PostFormValue("stock_verifie") == "1" { // le même nombre, recompté aujourd'hui
		garderDate = 0
	}
	err := m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		if err := m.suivrePrises(r.Context(), q, c, ancien, x); err != nil {
			return err
		}
		return q.ModifierMedicament(r.Context(), donnees.ModifierMedicamentParams{GarderStock: garder, GarderDate: garderDate, StockLe: repetition.CleJour(c.Maintenant()), MembreID: x.MembreID, Nom: x.Nom, Dose: x.Dose, Heures: x.Heures,
			TousLes: x.TousLes, Du: x.Du, Au: x.Au, Stock: x.Stock, Note: x.Note, ID: ancien.ID, FamilleID: c.Famille.ID})
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Enregistré ✓")
	m.a.Rediriger(w, r, "/medicaments")
}

// suivrePrises : une heure est corrigée (08:00 → 08:30). La prise déjà donnée
// aujourd'hui (ou hier, après minuit) passe à la nouvelle heure la plus proche :
// sinon la dose serait redemandée. Moins de prises qu'avant : rien ne bouge
// (celle de midi, retirée, ne doit pas compter pour celle du soir).
func (m *Module) suivrePrises(ctx context.Context, q *donnees.Queries, c *appli.Contexte, ancien, x donnees.Medicament) error {
	avant, apres := heuresDe(ancien.Heures), heuresDe(x.Heures)
	if ancien.Heures == x.Heures || len(avant) == 0 || len(apres) < len(avant) {
		return nil
	}
	hier := repetition.CleJour(c.Maintenant().AddDate(0, 0, -1))
	faites, err := q.PrisesDepuis(ctx, donnees.PrisesDepuisParams{FamilleID: c.Famille.ID, Depuis: hier})
	if err != nil {
		return err
	}
	libres := map[string][]string{} // jour → nouvelles heures pas encore données
	for _, f := range faites {
		if f.MedicamentID == ancien.ID && libres[f.Jour] == nil {
			libres[f.Jour] = slices.Clone(apres)
		}
	}
	for _, f := range faites {
		if f.MedicamentID == ancien.ID {
			libres[f.Jour] = slices.DeleteFunc(libres[f.Jour], func(h string) bool { return h == f.Heure })
		}
	}
	for _, f := range faites {
		l := libres[f.Jour]
		if f.MedicamentID != ancien.ID || !slices.Contains(avant, f.Heure) || slices.Contains(apres, f.Heure) || len(l) == 0 {
			continue
		}
		proche := slices.MinFunc(l, func(a, b string) int { return ecartHeures(a, f.Heure) - ecartHeures(b, f.Heure) })
		if err := q.DeplacerPrise(ctx, donnees.DeplacerPriseParams{Nouvelle: proche, MedicamentID: ancien.ID, Jour: f.Jour, Heure: f.Heure}); err != nil {
			return err
		}
		libres[f.Jour] = slices.DeleteFunc(l, func(h string) bool { return h == proche })
	}
	return nil
}

// ecartHeures : minutes entre « 08:00 » et « 08:30 ».
func ecartHeures(a, b string) int {
	x, _ := time.Parse("15:04", a)
	y, _ := time.Parse("15:04", b)
	return int(x.Sub(y).Abs().Minutes())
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
