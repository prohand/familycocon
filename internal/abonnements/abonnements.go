// SPDX-License-Identifier: GPL-3.0-or-later

// Package abonnements : Netflix, téléphone, box, assurance… Chaque
// abonnement est une opération qui revient dans le budget (paquet budget),
// avec en plus la fin d'engagement, la page de gestion et des notes.
// On voit le coût par mois et par an, et un rappel arrive avant un
// renouvellement annuel ou la fin d'un engagement.
//
// Réservé aux parents, comme le budget. Un abonnement peut être privé :
// il est alors dans le budget perso de son propriétaire, qui seul le voit
// (et reçoit ses rappels).
package abonnements

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"sort"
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

const mod = "abonnements"

// Emojis proposés.
// Un autre peut être écrit (« Autre »).
var Emojis = []string{
	"📺", "🎵", "📱", "🌐", "☁️", "🎮", "📰", "🏋️", "🛡️", "💡", "🚗", "📦",
	"🎬", "🎧", "📚", "💧", "🔥", "🏠", "🏦", "💳", "🧾", "🐶", "🍽️", "⚽",
}

// Module : les abonnements.
type Module struct {
	a *appli.App
	// liste : les abonnements lus une seule fois par requête (sur l'accueil,
	// la tuile et « À venir » demandent la même liste).
	memoListe appli.MemoRequete[[]donnees.ListeAbonnementsRow]
}

// abonnements : la liste vue par ce membre (les privés des autres non),
// lue une fois par requête.
func (m *Module) abonnements(ctx context.Context, c *appli.Contexte) ([]donnees.ListeAbonnementsRow, error) {
	return m.memoListe.Lire(c, func() ([]donnees.ListeAbonnementsRow, error) {
		return m.a.Q.ListeAbonnements(ctx, donnees.ListeAbonnementsParams{FamilleID: c.Famille.ID, Membre: c.Membre.ID})
	})
}

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /abonnements", mod, appli.Parent, m.liste)
	a.Route("GET /abonnements/nouveau", mod, appli.Parent, m.formulaire)
	a.Route("POST /abonnements", mod, appli.Parent, m.enregistrer)
	a.Route("GET /abonnements/{id}", mod, appli.Parent, m.formulaire)
	a.Route("POST /abonnements/{id}", mod, appli.Parent, m.enregistrer)
	a.Route("POST /abonnements/{id}/resilier", mod, appli.Parent, m.resilier)
	a.Route("POST /abonnements/{id}/reprendre", mod, appli.Parent, m.reprendre)
	a.Route("POST /abonnements/{id}/supprimer", mod, appli.Parent, m.supprimer)

	a.AjouterResume(mod, m.resume)
	a.AjouterEcheances(mod, m.echeances)
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "📺", Texte: "Un abonnement", URL: "/abonnements/nouveau"})
}

// ---------- Liste ----------

// Ligne : un abonnement dans la liste.
type Ligne struct {
	donnees.ListeAbonnementsRow
	Frequence  string // « Chaque mois »
	Actuel     int64  // prix du jour (le nouveau, dès que sa date est arrivée)
	ParMois    int64
	ParAn      int64
	Prochain   string // « 5 décembre », avec l'année si ce n'est pas celle-ci
	Engagement string // « Engagé jusqu'au 30 juin 2027 », si l'engagement court encore
	Bientot    bool   // fin d'engagement dans moins de 60 jours
	Resilie    bool
	Lien       template.URL // page de gestion
	Prix       *changement  // prix changé depuis un an (nil : non)
	NouveauDes string       // date du nouveau montant prévu (« 01/01/2027 »), ou « »
}

// groupe : les abonnements d'une catégorie et ce qu'ils coûtent par mois.
type groupe struct {
	Titre   string // vide : une seule liste, sans titre
	Perso   bool   // tous privés : pas de 🔒 sur chaque ligne
	ParMois int64
	L       []Ligne
}

// grouper : par catégorie du budget, la plus chère d'abord (l'ordre des
// abonnements est gardé dans chacune). Une seule catégorie, ou un seul
// abonnement dans chacune : une simple liste, ou les communs puis les
// privés s'il y a des deux.
func grouper(l []Ligne) []groupe {
	if len(l) == 0 {
		return nil
	}
	var gs []groupe
	rang, parAn := map[string]int{}, map[string]int64{}
	for _, x := range l {
		cat, _ := budget.CategorieParCle(x.Categorie)
		titre := strings.TrimSpace(cat.Emoji + " " + cat.Nom)
		if titre == "" {
			titre = x.Categorie
		}
		i, ok := rang[titre]
		if !ok {
			i = len(gs)
			rang[titre] = i
			gs = append(gs, groupe{Titre: titre})
		}
		gs[i].L = append(gs[i].L, x)
		parAn[titre] += x.ParAn
	}
	if len(gs) == 1 || len(gs) == len(l) {
		return parCompte(l)
	}
	for i := range gs { // comme le total : tiré de l'année, sans centimes perdus
		gs[i].ParMois = parAn[gs[i].Titre] / 12
	}
	sort.SliceStable(gs, func(i, j int) bool { return gs[i].ParMois > gs[j].ParMois })
	return gs
}

// parCompte : les abonnements communs, puis ceux que ce parent est seul à voir.
func parCompte(l []Ligne) []groupe {
	gs := []groupe{{Titre: "👪 Communs"}, {Titre: "🔒 Perso", Perso: true}}
	for _, x := range l {
		i := 0
		if x.PersoDe != 0 {
			i = 1
		}
		gs[i].L = append(gs[i].L, x)
		gs[i].ParMois += x.ParAn
	}
	if len(l) < 3 || len(gs[0].L) == 0 || len(gs[1].L) == 0 {
		return []groupe{{L: l}}
	}
	gs[0].ParMois /= 12
	gs[1].ParMois /= 12
	return gs
}

type vueListe struct {
	Groupes          []groupe      // Actifs, par catégorie
	Prochains, Suite []prelevement // d'ici 30 jours : les premiers, puis les autres
	Total30          int64
	Ecart            int64  // changements de prix depuis un an, sur une année (0 : aucun)
	EcartTexte       string // « +36,00 € »
	Actifs, Resilies []Ligne
	ParMois, ParAn   int64
	Devise           string
	Filtres          []Rangee // rangées de filtres (vide : rien à filtrer)
	Filtre           bool     // un filtre est choisi (totaux de ce filtre)
	NbTous           int      // abonnements en cours, tous filtres retirés
	Resume           string   // filtres choisis (« Assurances · Mois »), pour le titre replié
}

func recurrence(x donnees.ListeAbonnementsRow) donnees.Recurrence {
	return donnees.Recurrence{Montant: x.Montant, Frequence: x.Frequence, Debut: x.Debut, Fin: x.Fin, Faites: x.Faites,
		NouveauMontant: x.NouveauMontant, NouveauLe: x.NouveauLe}
}

func (m *Module) lignes(ctx context.Context, c *appli.Contexte) ([]Ligne, error) {
	// Les prélèvements dus sont d'abord écrits dans le budget.
	if err := budget.GenererSiBesoin(ctx, m.a, c.Famille.ID, c.Maintenant()); err != nil {
		return nil, err
	}
	l, err := m.abonnements(ctx, c)
	if err != nil {
		return nil, err
	}
	auj := repetition.CleJour(c.Maintenant())
	var out []Ligne
	for _, x := range l {
		x.Emoji = image(x.Emoji, x.Libelle)
		// Un nouveau prix compte dès sa date, même si le prélèvement est plus
		// tard (abonnement annuel).
		prix := budget.MontantDu(recurrence(x), auj)
		li := Ligne{ListeAbonnementsRow: x, Frequence: budget.NomFrequence(x.Frequence), Actuel: prix,
			ParMois: budget.ParMois(prix, x.Frequence), ParAn: budget.ParAn(prix, x.Frequence), Lien: contacts.SiteSur(x.Site)}
		if x.NouveauLe > auj {
			li.NouveauDes = budget.DateNouveau(x.NouveauLe, c.Maintenant())
		}
		if j, ok := budget.Prochaine(recurrence(x)); ok {
			li.Prochain = appli.QuantiemeFR(j) + " " + appli.MoisFR(j.Month())
			if j.Year() != c.Maintenant().Year() {
				li.Prochain += " " + strconv.Itoa(j.Year())
			}
		} else {
			li.Resilie = true
		}
		if x.EngagementFin >= auj && !li.Resilie {
			fin, _ := time.Parse("2006-01-02", x.EngagementFin)
			li.Engagement = "Engagé jusqu'au " + appli.QuantiemeFR(fin) + " " + appli.MoisFR(fin.Month()) + " " + strconv.Itoa(fin.Year())
			li.Bientot = x.EngagementFin <= repetition.CleJour(c.Maintenant().AddDate(0, 0, 60))
		}
		out = append(out, li)
	}
	return out, nil
}

func (m *Module) liste(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	l, err := m.lignes(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if err := m.noterPrix(r.Context(), c, l); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f := lireFiltre(r)
	v := vueListe{Devise: c.Famille.Devise, Filtres: rangees(l, f, membres), Filtre: f.actif()}
	v.Resume = resumeFiltres(v.Filtres)
	for _, x := range l {
		if !x.Resilie {
			v.NbTous++
		}
		if !f.garde(x, "") {
			continue
		}
		if x.Resilie {
			v.Resilies = append(v.Resilies, x)
			continue
		}
		v.Actifs = append(v.Actifs, x)
		v.ParMois += x.ParMois
		v.ParAn += x.ParAn
		if x.Prix != nil {
			v.Ecart += budget.ParAn(x.Prix.Ecart, x.ListeAbonnementsRow.Frequence)
		}
	}
	// Total du mois tiré du total de l'année : arrondir chaque ligne
	// (division entière) faisait perdre quelques centimes.
	v.ParMois = v.ParAn / 12
	v.EcartTexte = ecart(v.Ecart, v.Devise)
	// Les plus chers en haut.
	sort.SliceStable(v.Actifs, func(i, j int) bool { return v.Actifs[i].ParMois > v.Actifs[j].ParMois })
	v.Groupes = grouper(v.Actifs)
	v.Prochains, v.Total30 = prochains(v.Actifs, c.Maintenant())
	// Une seule ligne cachée prendrait autant de place que son bouton.
	if len(v.Prochains) > prochainsVus+1 {
		v.Prochains, v.Suite = v.Prochains[:prochainsVus], v.Prochains[prochainsVus:]
	}
	m.a.Afficher(w, r, c, "abonnements/liste", "Abonnements", mod, v)
}

// ---------- Formulaire ----------

type form struct {
	Nouveau        bool
	A              donnees.Abonnement
	R              donnees.Recurrence
	Montant        string
	Prochain       string
	Resilie        bool
	Lien           template.URL
	Emojis         []string
	Frequences     []budget.Frequence
	Categories     []budget.Categorie
	Membres        []donnees.Membre
	Devise         string
	Paye           int64 // payé depuis le début (prélèvements écrits au budget)
	NbPaye         int64
	NouveauMontant string // nouveau montant prévu (saisie), ou « »
	Prix           []etapePrix
	Delais         any // choix de « Prévenir aussi »
}

func (m *Module) abonnement(r *http.Request, c *appli.Contexte) (donnees.Abonnement, donnees.Recurrence, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	ab, err := m.a.Q.AbonnementParID(r.Context(), donnees.AbonnementParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err != nil {
		return ab, donnees.Recurrence{}, false
	}
	rec, err := m.a.Q.RecurrenceParID(r.Context(), donnees.RecurrenceParIDParams{ID: ab.RecurrenceID, FamilleID: c.Famille.ID})
	// Privé : son propriétaire seul.
	return ab, rec, err == nil && (rec.PersoDe == 0 || rec.PersoDe == c.Membre.ID)
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := form{Nouveau: r.PathValue("id") == "", Emojis: Emojis, Frequences: budget.Frequences, Devise: c.Famille.Devise,
		Delais: delais, A: donnees.Abonnement{Emoji: imageDefaut, Prevenir: prevenirAuto}, R: donnees.Recurrence{Frequence: "mois", Categorie: "abonnements"}}
	for _, cat := range budget.Categories {
		if cat.Sens == "depense" {
			f.Categories = append(f.Categories, cat)
		}
	}
	if !f.Nouveau {
		ab, rec, ok := m.abonnement(r, c)
		if !ok {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Abonnement introuvable", "Cet abonnement n'existe plus.")
			return
		}
		f.A, f.R, f.Lien = ab, rec, contacts.SiteSur(ab.Site)
		f.A.Emoji = image(ab.Emoji, rec.Libelle)
		if t, err := m.a.Q.TotalRecurrence(r.Context(), donnees.TotalRecurrenceParams{FamilleID: c.Famille.ID, RecurrenceID: sql.NullInt64{Int64: rec.ID, Valid: true}}); err == nil {
			f.Paye, f.NbPaye = t.Total, t.Nombre
		}
		if h, err := m.historiquePrix(r.Context(), c, rec); err == nil {
			f.Prix = h
		}
		f.Montant = budget.MontantSaisie(rec.Montant)
		if rec.NouveauLe != "" {
			f.NouveauMontant = budget.MontantSaisie(rec.NouveauMontant)
		}
		if j, ok := budget.Prochaine(rec); ok {
			f.Prochain = repetition.CleJour(j)
		} else {
			f.Resilie = true
		}
	}
	var err error
	if f.Membres, err = m.a.Membres(r.Context(), c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	titre := "Nouvel abonnement"
	if !f.Nouveau {
		titre = f.R.Libelle
	}
	m.a.Afficher(w, r, c, "abonnements/formulaire", titre, mod, f)
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	nom := strings.TrimSpace(r.PostFormValue("nom"))
	notes := strings.TrimSpace(r.PostFormValue("notes"))
	montant, errM := budget.LireMontant(r.PostFormValue("montant"))
	freq, prochain, engagement := r.PostFormValue("frequence"), r.PostFormValue("prochain"), r.PostFormValue("engagement_fin")
	_, okP := budget.LireJour(prochain, c.Maintenant())
	_, okE := budget.LireJour(engagement, c.Maintenant())
	// Abonnement déjà là : un résilié se modifie sans date (rien ne repart :
	// « Reprendre » sert à ça).
	var deja string // nouveau montant déjà prévu (date gardée même passée)
	if r.PathValue("id") != "" {
		if _, rec, ok := m.abonnement(r, c); ok {
			deja = rec.NouveauLe
			if _, actif := budget.Prochaine(rec); !actif {
				// Résilié : rien ne repart (« Reprendre » sert à ça), la
				// fréquence non plus (elle ferait repartir les fois).
				prochain, okP = "", true
				if budget.FrequenceValide(freq) {
					freq = rec.Frequence
				}
			}
		}
	}
	// « Prévenir aussi » : absent (page ouverte avant la mise à jour), rien ne change.
	prevenir, garderPrevenir, okD := int64(prevenirAuto), true, true
	if s := r.PostFormValue("prevenir"); s != "" {
		var err error
		prevenir, err = strconv.ParseInt(s, 10, 64)
		okD, garderPrevenir = err == nil && delaiValide(prevenir), false
	}
	site, siteOk := contacts.NormaliserSite(strings.TrimSpace(r.PostFormValue("site")))
	// Jamais une catégorie de virement (faux virement sans moitié liée).
	cat, catOk := budget.CategorieFormulaire(r.PostFormValue("categorie"))
	msg := ""
	switch {
	case utf8.RuneCountInString(nom) < 1 || utf8.RuneCountInString(nom) > 80:
		msg = "Le nom doit faire entre 1 et 80 caractères."
	case errM != nil:
		msg = errM.Error()
	case !budget.FrequenceValide(freq) || !okP:
		msg = "Indiquez la fréquence et la date du prochain prélèvement."
	case engagement != "" && !okE:
		msg = "Date de fin d'engagement invalide."
	case !okD:
		msg = "Choisissez quand être prévenu."
	case !siteOk:
		msg = "Adresse du site invalide (http ou https)."
	case utf8.RuneCountInString(notes) > 1000:
		msg = "Notes : 1000 caractères au plus."
	}
	nouveau, nouveauLe, msgN := budget.LireNouveauMontant(r, c.Maintenant(), deja)
	if msg == "" {
		msg = msgN
	}
	if !catOk || cat.Sens != "depense" {
		cat, _ = budget.CategorieParCle("abonnements")
	}
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	var membre sql.NullInt64
	if id, _ := strconv.ParseInt(r.PostFormValue("membre"), 10, 64); id > 0 {
		if _, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: id, FamilleID: c.Famille.ID}); err == nil {
			membre = sql.NullInt64{Int64: id, Valid: true}
		}
	}
	emoji := image(appli.LireEmoji(r.PostFormValue("emoji"), imageDefaut), nom)
	auteur := sql.NullInt64{Int64: c.Membre.ID, Valid: true}
	// Privé : dans le budget perso de ce parent, que lui seul voit.
	var perso int64
	if r.PostFormValue("prive") == "1" {
		perso = c.Membre.ID
	}

	var err error
	if r.PathValue("id") == "" {
		if msg := budget.ValiderProchaine(prochain, nil, c.Maintenant()); msg != "" {
			m.a.Echec(w, r, http.StatusBadRequest, msg)
			return
		}
		if msg, err := budget.PlaceRecurrence(ctx, m.a, c.Famille.ID); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		} else if msg != "" {
			m.a.Echec(w, r, http.StatusBadRequest, msg)
			return
		}
		err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
			rec, cree, err := budget.CreerUneFois(ctx, q, donnees.CreerRecurrenceParams{FamilleID: c.Famille.ID, PersoDe: perso, Sens: "depense", Montant: montant,
				Categorie: cat.Cle, Libelle: nom, MembreID: membre, Frequence: freq, Debut: prochain, CreePar: auteur, CreeLe: time.Now().Unix()})
			if err != nil || !cree { // !cree : double envoi, déjà écrit
				return err
			}
			_, err = q.CreerAbonnement(ctx, donnees.CreerAbonnementParams{FamilleID: c.Famille.ID, RecurrenceID: rec.ID, Emoji: emoji,
				EngagementFin: engagement, Site: site, Notes: notes, Prevenir: prevenir, CreeLe: time.Now().Unix()})
			return err
		})
	} else {
		ab, rec, ok := m.abonnement(r, c)
		if !ok {
			m.a.Echec(w, r, http.StatusNotFound, "Abonnement introuvable.")
			return
		}
		if garderPrevenir {
			prevenir = ab.Prevenir
		}
		// Une date de fin est déjà prévue (« Jusqu'au », dans le budget) : une
		// date plus tardive l'arrêterait sans le dire.
		if rec.Fin != "" && prochain > rec.Fin {
			m.a.Echec(w, r, http.StatusBadRequest, "Cet abonnement s'arrête le "+dateFin(rec.Fin)+" : le prochain prélèvement doit être avant.")
			return
		}
		// Nouvelle date ou nouvelle fréquence : on repart de la date donnée
		// (après la dernière déjà passée : rien n'est écrit deux fois).
		debut, faites, msg := budget.Replanifier(rec, prochain, freq, c.Maintenant())
		if msg != "" {
			m.a.Echec(w, r, http.StatusBadRequest, msg)
			return
		}
		err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
			// Rien n'est écrit si un prélèvement a été ajouté au budget depuis la
			// lecture (il serait écrit une seconde fois).
			n, err := q.ModifierRecurrence(ctx, donnees.ModifierRecurrenceParams{Sens: "depense", Montant: montant, Categorie: cat.Cle,
				Libelle: nom, MembreID: membre, Frequence: freq, Debut: debut, Fin: rec.Fin, Faites: faites, NouveauMontant: nouveau, NouveauLe: nouveauLe, AConfirmer: rec.AConfirmer, ID: rec.ID, FamilleID: c.Famille.ID,
				FaitesAvant: rec.Faites})
			if err != nil {
				return err
			}
			if n == 0 {
				return errModifiee
			}
			// Un abonnement commun ne devient jamais privé : il disparaîtrait
			// (avec ses prélèvements passés) de la vue de l'autre parent.
			// Seul un abonnement privé peut revenir au commun (comme les
			// projets : un projet partagé ne redevient pas privé).
			if rec.PersoDe == 0 {
				perso = 0
			}
			// Privé revenu au commun : la récurrence et ses prélèvements déjà
			// écrits changent de budget.
			if perso != rec.PersoDe {
				if err := q.ChangerCompteRecurrence(ctx, donnees.ChangerCompteRecurrenceParams{PersoDe: perso, ID: rec.ID, FamilleID: c.Famille.ID}); err != nil {
					return err
				}
				if err := q.ChangerCompteOccurrences(ctx, donnees.ChangerCompteOccurrencesParams{PersoDe: perso,
					RecurrenceID: sql.NullInt64{Int64: rec.ID, Valid: true}, FamilleID: c.Famille.ID}); err != nil {
					return err
				}
			}
			return q.ModifierAbonnement(ctx, donnees.ModifierAbonnementParams{Emoji: emoji, EngagementFin: engagement, Site: site,
				Notes: notes, Prevenir: prevenir, ID: ab.ID, FamilleID: c.Famille.ID})
		})
		if errors.Is(err, errModifiee) {
			m.a.Echec(w, r, http.StatusConflict, budget.MessageModifiee)
			return
		}
	}
	if err == nil {
		err = budget.Generer(ctx, m.a, c.Famille.ID, c.Maintenant())
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Publier(c, "budget", "")
	m.a.Flash(w, "Abonnement enregistré "+emoji)
	m.a.Rediriger(w, r, "/abonnements")
}

// dateFin : « 2027-01-05 » → « 05/01/2027 ».
func dateFin(j string) string {
	t, err := time.Parse("2006-01-02", j)
	if err != nil {
		return j
	}
	return t.Format("02/01/2006")
}

// resilier : plus de prélèvement après aujourd'hui ; l'abonnement reste
// dans la liste des résiliés (et ses dépenses passées dans le budget).
func (m *Module) resilier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	_, rec, ok := m.abonnement(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Abonnement introuvable.")
		return
	}
	ctx := r.Context()
	if err := budget.Generer(ctx, m.a, c.Famille.ID, c.Maintenant()); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if err := m.a.Q.ArreterRecurrence(ctx, donnees.ArreterRecurrenceParams{Fin: budget.FinArret(rec, c.Maintenant()), ID: rec.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Publier(c, "budget", "")
	m.a.Flash(w, "« "+rec.Libelle+" » résilié : plus de prélèvement prévu")
	m.a.Rediriger(w, r, "/abonnements")
}

// reprendre : un abonnement résilié repart (on s'est réabonné) à partir de
// la date donnée ; les prélèvements passés ne sont pas réécrits.
func (m *Module) reprendre(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	_, rec, ok := m.abonnement(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Abonnement introuvable.")
		return
	}
	if _, actif := budget.Prochaine(rec); actif {
		m.a.Echec(w, r, http.StatusBadRequest, "Cet abonnement n'est pas résilié.")
		return
	}
	prochain := r.PostFormValue("prochain")
	if msg := budget.ValiderProchaine(prochain, &rec, c.Maintenant()); msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	ctx := r.Context()
	n, err := m.a.Q.ModifierRecurrence(ctx, donnees.ModifierRecurrenceParams{Sens: rec.Sens, Montant: rec.Montant, Categorie: rec.Categorie,
		Libelle: rec.Libelle, MembreID: rec.MembreID, Frequence: rec.Frequence, Fin: "", Faites: 0,
		// Le jour voulu reste (« le 31 » ne devient pas « le 28 »).
		Debut:          budget.DebutGarde(rec.Debut, rec.Frequence, prochain, rec.Frequence),
		NouveauMontant: rec.NouveauMontant, NouveauLe: rec.NouveauLe, AConfirmer: rec.AConfirmer, ID: rec.ID, FamilleID: c.Famille.ID, FaitesAvant: rec.Faites})
	if err == nil && n == 0 {
		m.a.Echec(w, r, http.StatusConflict, budget.MessageModifiee)
		return
	}
	if err == nil {
		err = budget.Generer(ctx, m.a, c.Famille.ID, c.Maintenant())
	}
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Publier(c, "budget", "")
	m.a.Flash(w, "« "+rec.Libelle+" » repris ✓")
	m.a.Rediriger(w, r, "/abonnements")
}

// supprimer : l'abonnement et sa récurrence (les dépenses passées restent).
func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	_, rec, ok := m.abonnement(r, c)
	if !ok {
		m.a.Echec(w, r, http.StatusNotFound, "Abonnement introuvable.")
		return
	}
	if err := m.a.Q.SupprimerRecurrence(r.Context(), donnees.SupprimerRecurrenceParams{ID: rec.ID, FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Publier(c, "budget", "")
	m.a.Flash(w, "« "+rec.Libelle+" » supprimé")
	m.a.Rediriger(w, r, "/abonnements")
}

// errModifiee : la récurrence a changé entre la lecture et l'écriture.
var errModifiee = errors.New("abonnement modifié entre-temps")

// ---------- Accueil et rappels ----------

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.lignes(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	var n int
	var parAn int64 // somme sur l'année, divisée une seule fois (pas de centimes perdus)
	for _, x := range l {
		if !x.Resilie {
			n++
			parAn += x.ParAn
		}
	}
	if n == 0 {
		return appli.Resume{Info: "Aucun abonnement", Vide: true}
	}
	return appli.Resume{Info: appli.Montant(parAn/12, c.Famille.Devise) + " par mois"}
}

// echeances : renouvellement des abonnements trimestriels, semestriels ou annuels, et fins
// d'engagement (le bon moment pour résilier ou renégocier).
// Un abonnement privé ne prévient que son propriétaire (Echeance.Pour).
func (m *Module) echeances(ctx context.Context, f donnees.Famille, debut, fin time.Time) ([]appli.Echeance, error) {
	l, err := m.a.Q.ListeAbonnements(ctx, donnees.ListeAbonnementsParams{FamilleID: f.ID, Membre: int64(-1)})
	if err != nil {
		return nil, err
	}
	du, au := repetition.CleJour(debut), repetition.CleJour(fin)
	var out []appli.Echeance
	for _, x := range l {
		x.Emoji = image(x.Emoji, x.Libelle)
		rec := recurrence(x)
		if _, actif := budget.Prochaine(rec); !actif {
			continue
		}
		// Depuis la dernière occurrence écrite : celle du jour (déjà dans le
		// budget) doit rester dans « À venir » et le rappel du matin.
		if rec.Faites > 0 {
			rec.Faites--
		}
		j, actif := budget.Prochaine(rec)
		if x.Frequence == "annee" || x.Frequence == "semestre" || x.Frequence == "trimestre" {
			// Les occurrences dans la période (souvent une seule).
			for k := 0; k < 5 && repetition.CleJour(j) < au; k++ {
				if cle := repetition.CleJour(j); cle >= du {
					out = append(out, appli.Echeance{Jour: time.Date(j.Year(), j.Month(), j.Day(), 0, 0, 0, 0, debut.Location()),
						Titre: "Renouvellement : " + x.Libelle + " (" + appli.Montant(budget.MontantDu(rec, cle), f.Devise) + ")", Emoji: x.Emoji,
						URL: fmt.Sprintf("/abonnements/%d", x.ID), Module: mod, Pour: x.PersoDe, Avant: avance(x.Prevenir, budget.MontantDu(rec, cle))})
				}
				rec.Faites++
				if j, actif = budget.Prochaine(rec); !actif {
					break
				}
			}
		}
		if x.EngagementFin >= du && x.EngagementFin < au {
			if e, err := time.ParseInLocation("2006-01-02", x.EngagementFin, debut.Location()); err == nil {
				out = append(out, appli.Echeance{Jour: e, Titre: "Fin d'engagement : " + x.Libelle, Emoji: x.Emoji,
					URL: fmt.Sprintf("/abonnements/%d", x.ID), Module: mod, Pour: x.PersoDe, Avant: avance(x.Prevenir, x.Montant)})
			}
		}
	}
	return out, nil
}
