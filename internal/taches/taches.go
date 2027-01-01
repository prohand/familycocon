// SPDX-License-Identifier: GPL-3.0-or-later

// Package taches : tâches ménagères de la famille. Une tâche est confiée à
// un membre (ou à tout le monde), revient selon une règle (une fois, chaque
// jour, certains jours, chaque semaine) ; on la coche quand elle est faite,
// et l'historique dit qui a fait quoi.
//
// Droits : tout le monde crée et coche ; on ne décoche que ce qu'on a coché
// soi-même (un parent peut tout décocher) ; seuls les parents suppriment
// (et l'auteur d'une tâche privée, que personne d'autre ne voit).
package taches

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/repetition"
	"familycocon/internal/riche"
)

// Module : le module Tâches.
type Module struct {
	a *appli.App
	// duJour : tâches à faire aujourd'hui, gardées le temps d'une requête.
	duJour appli.MemoRequete[[]ligneTache]
}

const mod = "taches"

// Brancher ajoute les routes du module.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /taches", mod, appli.Membre, m.page)
	a.Route("GET /taches/contenu", mod, appli.Membre, m.contenu)
	a.Route("GET /taches/nouvelle", mod, appli.Membre, m.formulaire)
	a.Route("POST /taches", mod, appli.Membre, m.creer)
	a.AccepterJointsCreation("/taches")
	a.Route("GET /taches/{id}/modifier", mod, appli.Membre, m.formulaire)
	a.Route("POST /taches/{id}", mod, appli.Membre, m.modifier)
	a.Route("POST /taches/{id}/faire", mod, appli.Membre, m.faire)
	a.Route("POST /taches/{id}/defaire", mod, appli.Membre, m.defaire)
	a.Route("POST /taches/{id}/etat", mod, appli.Membre, m.changerEtat) // vue kanban
	a.Route("POST /taches/{id}/passer", mod, appli.Membre, m.passer)
	a.Route("POST /taches/{id}/reporter", mod, appli.Membre, m.reporter)
	a.Route("POST /taches/{id}/etapes/{etape}", mod, appli.Membre, m.cocherEtape)
	a.Route("GET /taches/minuteur", mod, appli.Membre, m.minuteur)
	a.Route("POST /taches/rapide", mod, appli.Membre, m.ajoutRapide)
	a.Route("POST /taches/{id}/supprimer", mod, appli.Membre, m.supprimer) // voir supprimable
	a.Route("GET /taches/categories", mod, appli.Membre, m.pageCategories)
	a.Route("POST /taches/categories", mod, appli.Membre, m.categoriesPost)
	// Modèles, copie, commentaires.
	a.Route("GET /taches/modeles", mod, appli.Membre, m.pageModeles)
	a.Route("GET /taches/maison", mod, appli.Membre, m.pageMaison)
	a.Route("POST /taches/maison", mod, appli.Membre, m.ajouterMaison)
	a.Route("POST /taches/modeles", mod, appli.Membre, m.modelesPost)
	a.Route("POST /taches/{id}/modele", mod, appli.Membre, m.garderModele)
	a.Route("GET /taches/{id}/commentaires", mod, appli.Membre, m.commentaires)
	a.Route("POST /taches/{id}/commentaires", mod, appli.Membre, m.commenter)
	a.Route("POST /taches/{id}/commentaires/{commentaire}/supprimer", mod, appli.Membre, m.retirerCommentaire)
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		if err := departTour(ctx, q, famille, membre); err != nil {
			return err
		}
		if err := q.SupprimerCategoriesTachesMembre(ctx, donnees.SupprimerCategoriesTachesMembreParams{FamilleID: famille, PersoDe: membre}); err != nil {
			return err
		}
		return q.SupprimerModelesPrivesMembre(ctx, donnees.SupprimerModelesPrivesMembreParams{FamilleID: famille,
			CreePar: sql.NullInt64{Int64: membre, Valid: true}})
	})
	a.AjouterMinute(m.envoyerRappels)
	a.AjouterJour(m.menageRappels)
	// Corbeille : la tâche reste dans sa table (l'historique « Qui a fait
	// quoi » la cite), seulement cachée.
	a.AjouterCorbeille(appli.GenreCorbeille{Cle: mod, Emoji: "✅", Nom: "Tâche", Module: mod, Table: "taches", Max: tachesMax, Douce: true,
		Voir: func(c *appli.Contexte) bool { return c.Voit(mod) },
		URL:  func(int64) string { return "/taches" },
		Remis: func(ctx context.Context, q *donnees.Queries, famille, id int64) error {
			return q.OublierAssigneParti(ctx, donnees.OublierAssignePartiParams{ID: id, FamilleID: famille})
		},
		Efface: func(ctx context.Context, q *donnees.Queries, famille, id int64) error {
			if err := q.ViderTacheRetiree(ctx, donnees.ViderTacheRetireeParams{ID: id, FamilleID: famille}); err != nil {
				return err
			}
			if err := q.SupprimerEtapesRetiree(ctx, donnees.SupprimerEtapesRetireeParams{ID: id, FamilleID: famille}); err != nil {
				return err
			}
			return q.SupprimerCommentairesRetiree(ctx, donnees.SupprimerCommentairesRetireeParams{ID: id, FamilleID: famille})
		}})
	// Pièces jointes : vues par ceux qui voient la tâche, ajoutées par ceux
	// qui peuvent la modifier.
	a.AjouterJoints(mod, func(ctx context.Context, c *appli.Contexte, id int64) (bool, bool) {
		t, err := a.Q.TacheParID(ctx, donnees.TacheParIDParams{ID: id, FamilleID: c.Famille.ID})
		if err != nil || !m.visible(ctx, c, t) {
			return false, false
		}
		return true, modifiable(c, t)
	})

	a.AjouterResume(mod, m.resume)
	a.AjouterBloc(appli.BlocAccueil{Module: mod, Ordre: 2, Rendre: m.blocAccueil})
	a.AjouterTableau(appli.BlocAccueil{Module: mod, Ordre: 3, Rendre: m.blocTableau})
	a.AjouterAction(appli.Ajout{Module: mod, Emoji: "✅", Texte: "Une tâche", URL: "/taches/nouvelle"})
	a.AjouterRecherche(mod, m.chercher)
	a.AjouterCalendrier(mod, m.calendrier)
	a.AjouterDemain(mod, 3, m.demain)
}

// calendrier : les tâches des jours affichés dans l'agenda :
//   - chaque jour, certains jours, le 15 du mois, tous les 10 jours : à
//     leurs jours ;
//   - une fois, avec une date : ce jour-là ;
//   - « 3 mois après la dernière fois » : le prochain jour prévu ;
//   - chaque semaine, quinzaine, mois, avec un rappel : le jour où il part
//     (premier jour de la période) ;
//   - une fois reportée : le jour du report, plus à son jour d'origine.
//
// Les autres (une fois sans date, semaine sans rappel…) n'ont pas de jour
// précis. L'heure du rappel suit le titre (« Poubelles · ⏰ 18:00 »).
func (m *Module) calendrier(ctx context.Context, c *appli.Contexte, debut, fin time.Time) ([]appli.ElementJour, error) {
	depuis := debutDuJour(c)
	taches, err := m.a.Q.TachesActives(ctx, donnees.TachesActivesParams{FamilleID: c.Famille.ID, MembreID: moi(c), Parent: estParent(c), Depuis: depuis})
	if err != nil {
		return nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, err
	}
	parID := appli.MembresParID(membres)
	trs, err := m.toursFamille(ctx, c.Famille.ID, repetition.CleJour(debut))
	if err != nil {
		return nil, err
	}
	// Règle et jour de création : calculés une fois par tâche (et pas une
	// fois par jour affiché).
	derns, err := m.dernieresFaites(ctx, c.Famille.ID, 0, c.Lieu)
	if err != nil {
		return nil, err
	}
	type tacheDuJour struct {
		t     donnees.Tache
		regle repetition.Regle
		cree  string
		// report : la fois reportée (jour et clé) ; vide : aucune.
		reportAu, reportCle string
		reportNumero        int64
		// apres : le prochain jour d'une tâche « … après la dernière fois ».
		apres string
		dern  derniere
	}
	var duJour []tacheDuJour
	for _, t := range taches {
		x := tacheDuJour{t: t, regle: repetition.Lire(t.Repetition), cree: repetition.CleJour(c.Heure(t.CreeLe)), dern: derns[t.ID]}
		p := passageDuJour(t, x.regle, c.Maintenant(), x.dern)
		if p.Reporte {
			x.reportAu, x.reportCle, x.reportNumero = p.Jour, p.Cle, p.Numero
		}
		switch {
		case x.regle.Type == repetition.Jour || x.regle.Type == repetition.Jours:
		case x.regle.Type == repetition.Unique && t.DateRappel != "":
		case x.regle.Type == repetition.Apres:
			if x.reportAu == "" {
				x.apres = echeanceApres(x.regle, x.dern, c.Maintenant())
			}
		case x.regle.Datee():
		case x.regle.Repete() && t.Rappel != "":
		case x.reportAu != "":
		default:
			continue
		}
		duJour = append(duJour, x)
	}
	if len(duJour) == 0 {
		return nil, nil
	}
	var out []appli.ElementJour
	var faitesCles []string   // occurrences à vérifier (déjà faites ?)
	var cleDe []string        // occurrence de chaque élément de out
	var ids []int64           // tâche de chaque élément de out
	vues := map[string]bool{} // occurrences déjà demandées
	for j := debut; j.Before(fin); j = j.AddDate(0, 0, 1) {
		cle := repetition.CleJour(j)
		for _, x := range duJour {
			occ, aFaire := x.regle.Occurrence(j)
			var membre *donnees.Membre
			switch {
			case x.reportAu == cle:
				occ, membre = x.reportCle, assigneNumero(x.t, x.reportNumero, cle, parID, trs)
			case x.reportCle != "" && occ == x.reportCle:
				continue // reportée : plus à son jour d'origine
			case x.regle.Type == repetition.Apres:
				if cle != x.apres {
					continue
				}
				occ, membre = "a"+strconv.FormatInt(x.dern.Nombre, 10), assigneNumero(x.t, x.dern.Nombre, cle, parID, trs)
			case x.regle.Type == repetition.Jour || x.regle.Type == repetition.Jours:
				// Rien avant le jour où la tâche a été créée.
				if !aFaire || cle < x.cree {
					continue
				}
			case x.regle.Datee():
				if d, ok := x.regle.Debut(j); !ok || repetition.CleJour(d) != cle {
					continue
				}
			case x.regle.Type == repetition.Unique:
				if cle != x.t.DateRappel {
					continue
				}
			default:
				// Le premier jour de la période seulement (et rien sans rappel).
				if hier, _ := x.regle.Occurrence(j.AddDate(0, 0, -1)); hier == occ || cle < x.cree || x.t.Rappel == "" {
					continue
				}
			}
			e := appli.ElementJour{Jour: cle, Emoji: x.t.Emoji, Titre: x.t.Titre, URL: "/taches", Module: mod}
			heure := x.t.Rappel
			if x.reportAu == cle && x.t.ReporteHeure != "" {
				heure = x.t.ReporteHeure // reportée à « Ce soir »
			}
			if heure != "" {
				e.Titre += " · ⏰ " + heure
			}
			if e.Membre = membre; membre == nil {
				e.Membre = assigneLe(x.t, x.regle, j, parID, trs)
			}
			e.PourParents = e.Membre == nil && x.t.PourParents == 1
			out = append(out, e)
			ids = append(ids, x.t.ID)
			cleDe = append(cleDe, occ)
			if !vues[occ] {
				vues[occ] = true
				faitesCles = append(faitesCles, occ)
			}
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	// Déjà faites ? (clé de l'occurrence : le jour, la semaine, « unique »…)
	faites, err := m.a.Q.TachesFaitesOccurrences(ctx, donnees.TachesFaitesOccurrencesParams{FamilleID: c.Famille.ID, Occurrences: faitesCles, Depuis: depuis})
	if err != nil {
		return nil, err
	}
	fait := map[string]bool{}
	for _, f := range faites {
		fait[strconv.FormatInt(f.TacheID, 10)+"|"+f.Occurrence] = true
	}
	for i := range out {
		out[i].Faite = fait[strconv.FormatInt(ids[i], 10)+"|"+cleDe[i]]
	}
	return out, nil
}

// emojis : mots-clés → emoji (le premier trouvé l'emporte).
var emojis = []struct{ mot, emoji string }{
	{"poubelle", "🗑️"}, {"vaisselle", "🍽️"}, {"lave-vaisselle", "🍽️"}, {"table", "🍽️"},
	{"linge", "🧺"}, {"lessive", "🧺"}, {"repass", "👕"}, {"aspirateur", "🧹"}, {"balai", "🧹"},
	{"serpill", "🧽"}, {"menage", "🧽"}, {"ménage", "🧽"}, {"salle de bain", "🛁"}, {"toilette", "🚽"},
	{"litière", "🐈"}, {"litiere", "🐈"}, {"lit", "🛏️"}, {"chambre", "🧸"}, {"jouet", "🧸"}, {"range", "📦"}, {"courses", "🛒"},
	{"chien", "🐕"}, {"chat", "🐈"}, {"chaton", "🐈"}, {"poisson", "🐠"}, {"plante", "🪴"},
	{"arros", "🪴"}, {"jardin", "🌳"}, {"tondre", "🌱"}, {"devoir", "📚"}, {"lecture", "📖"},
	{"lire", "📖"}, {"dent", "🪥"}, {"douche", "🚿"}, {"bain", "🛁"}, {"cuisine", "🍳"},
	{"repas", "🍝"}, {"voiture", "🚗"}, {"vitre", "🪟"}, {"poussière", "🪶"}, {"frigo", "🧊"},
	{"piano", "🎹"}, {"musique", "🎵"}, {"sport", "⚽"}, {"cartable", "🎒"},
	{"vacances", "🧳"}, {"valise", "🧳"}, {"rentrée", "🎒"}, {"rentree", "🎒"}, {"anniversaire", "🎂"}, {"invité", "🍽️"},
}

// emojiDefaut : aucun mot connu dans le titre.
const emojiDefaut = "✅"

// image : l'emoji à montrer devant le titre. Rien pour celui par défaut : un ✅
// à côté d'une tâche pas faite laisse croire qu'elle l'est.
func image(emoji string) string {
	if emoji == emojiDefaut {
		return ""
	}
	return emoji
}

// Image : la même chose, pour les gabarits.
func (l ligneTache) Image() string { return image(l.Emoji) }

// DevinerEmoji : un emoji qui va avec le titre (✅ par défaut).
func DevinerEmoji(titre string) string {
	t := strings.ToLower(titre)
	for _, e := range emojis {
		if commenceMot(t, e.mot) {
			return e.emoji
		}
	}
	return emojiDefaut
}

// motsEntiers : mots trop courts pour être cherchés au début d'un autre
// (« lit » dans « litre », « chat » dans « chatouille »).
var motsEntiers = map[string]bool{"lit": true, "chat": true}

// commenceMot : un mot de t commence-t-il par mot ? (« achats » n'est pas un
// chat, « politesse » n'est pas un lit.)
func commenceMot(t, mot string) bool {
	for de := 0; ; {
		i := strings.Index(t[de:], mot)
		if i < 0 {
			return false
		}
		i += de
		avant, _ := utf8.DecodeLastRuneInString(t[:i])
		suite := strings.TrimPrefix(t[i+len(mot):], "s")
		apres, _ := utf8.DecodeRuneInString(suite)
		if !unicode.IsLetter(avant) && (!motsEntiers[mot] || !unicode.IsLetter(apres)) {
			return true
		}
		de = i + len(mot)
	}
}

// ligneTache : une tâche et son état pour la période en cours.
type ligneTache struct {
	donnees.Tache
	Regle     repetition.Regle
	Assigne   *donnees.Membre   // à qui revient la tâche aujourd'hui
	Tour      []*donnees.Membre // tour de rôle (vide : pas de tour)
	Remplace  *donnees.Membre   // celui dont c'était le tour, absent ce jour-là
	Faite     bool
	ParQui    *donnees.Membre
	FaiteLe   string // « 18:42 »
	FaiteJour string // « 2026-11-22 »
	AFaire    bool   // due aujourd'hui (ou cette semaine, ou pas encore faite)
	// AVenir : tâche « une fois » prévue un autre jour (sa date est plus
	// tard) : dans « Les autres jours », pas dans celles du jour (accueil),
	// mais on peut déjà la cocher.
	AVenir bool
	// Etape : où elle en est (vue kanban) : afaire, encours, attente ou fait.
	Etape string
	// Cle : la fois montrée, renvoyée par la coche (« fois »).
	Cle string
	// Retard : prévue un jour précis, déjà passé, et pas faite.
	Retard     bool
	Jour       string // jour prévu (« 2026-12-24 » ; vide : aucun)
	Modifiable bool
	Decochable bool
	Categorie  string // « 🧹 Ménage » (vide : sans catégorie)
	Rappel     string // « ⏰ 18:00 », « 📅 demain » (vide : ni jour ni rappel)
	Cachee     bool   // réservée aux parents (la tâche ou sa catégorie)
	Joints     []appli.Joint
	Resume     string // première ligne de la description, en texte simple
	// Tour de rôle : le membre suivant, et « ⏭️ Passer au suivant » permis
	// (tâche du jour pas faite ; celui dont c'est le tour, ou un parent).
	Suivant    *donnees.Membre
	PeutPasser bool
	Reports    []choixReport // « Ce soir », « Demain »… (vide : pas permis)
	// ReportDate : une date au choix est possible, de ReportMin à ReportMax
	// (vide : sans limite).
	ReportDate           bool
	ReportMin, ReportMax string
	Etapes               []Etape // sous-tâches
	NbCochees            int
	NbCommentaires       int64
}

type score struct {
	Membre donnees.Membre
	Nombre int
}

type ligneHisto struct {
	Titre, Emoji, Heure string
	ParQui              *donnees.Membre
	// Passe : un tour passé (de De à A, par ParQui), pas une tâche faite.
	Passe bool
	De, A *donnees.Membre
}

type jourHisto struct {
	Jour   string
	Lignes []ligneHisto
}

type vueTaches struct {
	Pour       int64          // filtre par membre (0 : tout le monde)
	Categorie  int64          // filtre par catégorie (0 : toutes ; -1 : sans)
	Cat        string         // la même, pour les adresses (« 3 », « sans », vide)
	Voir       string         // « partagees », « privees », « enfants » ou vide
	Nombres    map[string]int // tâches de chaque filtre « Voir » (clé : sa valeur)
	Categories []Categorie
	Membres    []donnees.Membre
	Retard     []ligneTache // prévues un jour passé, pas faites
	AFaire     []ligneTache
	Faites     []ligneTache
	PlusTard   []groupeJours // pas aujourd'hui, par proximité
	Scores     []score
	Histo      []jourHisto
	Formulaire *formTache
	// Filtres repliés dans « 🔎 Filtrer » : ouverts quand un filtre vient
	// d'être choisi (il est dans l'adresse) ; Resume : les filtres actifs.
	FiltresOuverts bool
	Resume         string
	NbFiltres      int
	// Kanban : la vue en colonnes (nil : la liste).
	Kanban []colonne
	// AutresJours : tâches qui reviennent un autre jour, pas dans le kanban.
	AutresJours int
	NomPour     string // membre filtré (« Ajouter une tâche pour Léa… »)
}

// tachesMax : tâches en cours par famille ; descriptionMax : caractères
// de la description.
const (
	tachesMax      = 500
	descriptionMax = 2000
)

// debutDuJour : aujourd'hui à minuit, heure de la famille (secondes Unix).
func debutDuJour(c *appli.Contexte) int64 {
	t := c.Maintenant()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, c.Lieu).Unix()
}

// supprimable : un parent supprime tout ; les autres, seulement leurs
// tâches privées (personne d'autre ne les voit, ni ne pourrait les retirer).
func supprimable(c *appli.Contexte, t donnees.Tache) bool {
	return c.EstParent() || (t.Privee == 1 && t.CreePar.Valid && t.CreePar.Int64 == c.Membre.ID)
}

// modifiable : un parent modifie tout ; les autres, les tâches qu'ils ont créées.
func modifiable(c *appli.Contexte, t donnees.Tache) bool {
	return appli.PeutModifier(c, t.CreePar.Int64, t.CreePar.Valid)
}

// membresTour : les membres du tour de rôle, dans l'ordre (ceux qui ont
// quitté la famille sont sautés).
func membresTour(t donnees.Tache, parID map[int64]*donnees.Membre) []*donnees.Membre {
	if t.Tour == "" {
		return nil
	}
	var out []*donnees.Membre
	for _, x := range strings.Split(t.Tour, ",") {
		if id, err := strconv.ParseInt(x, 10, 64); err == nil && parID[id] != nil {
			out = append(out, parID[id])
		}
	}
	return out
}

// assigneLe : à qui revient la tâche le jour j (tour de rôle, avec ses
// tours passés et les absences, ou membre choisi ; nil : tout le monde).
func assigneLe(t donnees.Tache, regle repetition.Regle, j time.Time, parID map[int64]*donnees.Membre, s tours) *donnees.Membre {
	return assigneNumero(t, regle.Numero(j), repetition.CleJour(j), parID, s)
}

// assigneNumero : comme assigneLe, pour l'occurrence de ce rang, faite le
// jour jour (2026-12-24).
func assigneNumero(t donnees.Tache, numero int64, jour string, parID map[int64]*donnees.Membre, s tours) *donnees.Membre {
	if tour := membresTour(t, parID); len(tour) > 0 {
		qui, _, _ := s.place(t.ID, tour, numero, jour)
		return qui
	}
	if t.AssigneA.Valid {
		return parID[t.AssigneA.Int64]
	}
	return nil
}

// etat : les tâches actives de la famille et leur état aujourd'hui.
func (m *Module) etat(ctx context.Context, c *appli.Contexte) ([]ligneTache, map[int64]*donnees.Membre, []donnees.Membre, error) {
	depuis := debutDuJour(c)
	taches, err := m.a.Q.TachesActives(ctx, donnees.TachesActivesParams{FamilleID: c.Famille.ID, MembreID: moi(c), Parent: estParent(c), Depuis: depuis})
	if err != nil {
		return nil, nil, nil, err
	}
	membres, err := m.a.Membres(ctx, c)
	if err != nil {
		return nil, nil, nil, err
	}
	parID := appli.MembresParID(membres)
	trs, err := m.toursFamille(ctx, c.Famille.ID, repetition.CleJour(c.Maintenant()))
	if err != nil {
		return nil, nil, nil, err
	}
	derns, err := m.dernieresFaites(ctx, c.Famille.ID, 0, c.Lieu)
	if err != nil {
		return nil, nil, nil, err
	}
	etapes, err := m.etapesFamille(ctx, c.Famille.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	comms, err := m.a.Q.NombreCommentairesTaches(ctx, c.Famille.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	nbComms := make(map[int64]int64, len(comms))
	for _, x := range comms {
		nbComms[x.TacheID] = x.Nombre
	}
	maintenant := c.Maintenant()
	aujourdhui := repetition.CleJour(maintenant)
	var lignes []ligneTache
	cles := map[string]bool{}
	passages := make([]passage, 0, len(taches)) // la fois en cours, par ligne
	for _, t := range taches {
		l := ligneTache{Tache: t, Regle: repetition.Lire(t.Repetition)}
		p := passageDuJour(t, l.Regle, maintenant, derns[t.ID])
		l.AFaire, l.AVenir, l.Jour, l.Cle = p.AFaire, p.AVenir, p.Jour, p.Cle
		cles[p.Cle] = true
		passages = append(passages, p)
		jour := jourFait(p, aujourdhui)
		l.Assigne, l.Tour = assigneNumero(t, p.Numero, jour, parID, trs), membresTour(t, parID)
		if len(l.Tour) > 1 {
			l.Suivant, _ = trs.suivant(t.ID, l.Tour, p.Numero, jour)
			if qui, prevu, _ := trs.place(t.ID, l.Tour, p.Numero, jour); qui.ID != prevu.ID {
				l.Remplace = prevu
			}
		}
		l.Modifiable = modifiable(c, t)
		l.Rappel = texteQuand(t, l.Regle, p, maintenant)
		l.Etapes, l.NbCochees = etapesDe(etapes[t.ID], p.Cle)
		l.NbCommentaires = nbComms[t.ID]
		l.Etape = etapeKanban(t, p.Cle)
		lignes = append(lignes, l)
	}
	if len(cles) > 0 {
		var liste []string
		for k := range cles {
			liste = append(liste, k)
		}
		faites, err := m.a.Q.TachesFaitesOccurrences(ctx, donnees.TachesFaitesOccurrencesParams{FamilleID: c.Famille.ID, Occurrences: liste, Depuis: depuis})
		if err != nil {
			return nil, nil, nil, err
		}
		// Rangées par tâche et occurrence : une recherche directe par ligne.
		type cleFaite struct {
			tache      int64
			occurrence string
		}
		parCle := make(map[cleFaite]donnees.TacheFaite, len(faites))
		for _, f := range faites {
			parCle[cleFaite{f.TacheID, f.Occurrence}] = f
		}
		for i := range lignes {
			f, ok := parCle[cleFaite{lignes[i].ID, passages[i].Cle}]
			if !ok {
				continue
			}
			lignes[i].Faite, lignes[i].Etape = true, etapeFait
			lignes[i].FaiteLe = c.Heure(f.FaitLe).Format("15:04")
			lignes[i].FaiteJour = repetition.CleJour(c.Heure(f.FaitLe))
			lignes[i].Decochable = decochable(c, f)
			if f.FaitPar.Valid {
				lignes[i].ParQui = parID[f.FaitPar.Int64]
			}
		}
	}
	// « ⏭️ Passer au suivant » : tâche du jour à tour de rôle, pas faite.
	for i := range lignes {
		l := &lignes[i]
		// Règle datée (le 15 du mois) faite un autre jour, ou fois reportée
		// déjà faite : plus rien jusqu'à la prochaine fois, dont le jour est
		// montré dans « Les autres jours ».
		if l.Faite && l.FaiteJour != aujourdhui && (l.Regle.Datee() || (passages[i].Reporte && l.Regle.Type == repetition.Jours)) {
			l.Faite, l.AFaire, l.AVenir, l.Jour = false, false, false, ""
			l.Etapes, l.NbCochees, l.Etape = nil, 0, etapeAFaire
			p := passage{}
			if l.Regle.Type != repetition.Jours {
				suivant := l.Regle.Suivant(maintenant)
				if l.Regle.CleDebut(suivant) == passages[i].Cle {
					suivant = l.Regle.Suivant(suivant) // faite en avance
				}
				p.Jour = repetition.CleJour(suivant)
				l.Jour = p.Jour
				l.Assigne, l.Remplace = assigneNumero(l.Tache, l.Regle.Numero(suivant), p.Jour, parID, trs), nil
			}
			l.Rappel = texteQuand(l.Tache, l.Regle, p, maintenant)
		}
		l.Retard = !l.Faite && passages[i].enRetard(maintenant) && l.AFaire
		if l.Modifiable && !l.Faite {
			p := passage{Cle: passages[i].Cle, AFaire: l.AFaire, AVenir: l.AVenir}
			l.Reports = choixReports(l.Regle, p, maintenant)
			if l.ReportMax, l.ReportDate = limiteReport(l.Regle, p, maintenant); l.ReportDate {
				l.ReportMin = repetition.CleJour(maintenant.AddDate(0, 0, 1))
			}
		}
		l.PeutPasser = l.Suivant != nil && l.Assigne != nil && l.AFaire && !l.AVenir && !l.Faite &&
			(c.EstParent() || l.Assigne.ID == c.Membre.ID)
	}
	return lignes, parID, membres, nil
}

// pourMembre : la tâche concerne-t-elle ce membre (ou tout le monde) ?
// Une tâche confiée à un membre retiré de la famille revient à tout le monde ;
// une tâche « Parents » concerne chaque parent.
func pourMembre(l ligneTache, id int64, parID map[int64]*donnees.Membre) bool {
	if id == 0 {
		return true
	}
	if l.Assigne == nil && l.PourParents == 1 {
		return parID[id] != nil && parID[id].Role == appli.RoleParent
	}
	return l.Assigne == nil || l.Assigne.ID == id
}

// Filtre « Voir » : toutes, partagées, privées, ou (parents) celles que
// les enfants voient.
const (
	voirPartagees = "partagees"
	voirPrivees   = "privees"
	voirEnfants   = "enfants"
)

// lireVoir : le filtre « voir » (« enfants » : parents seulement).
func lireVoir(v string, c *appli.Contexte) string {
	switch v {
	case voirPartagees, voirPrivees:
		return v
	case voirEnfants:
		if c.EstParent() {
			return v
		}
	}
	return ""
}

// dansVoir : la tâche est-elle dans le filtre « voir » ?
func dansVoir(l ligneTache, voir string, parID map[int64]*donnees.Membre) bool {
	switch voir {
	case voirPartagees:
		return l.Privee == 0
	case voirPrivees:
		return l.Privee == 1
	case voirEnfants:
		return vueParEnfant(l.Tache, l.Cachee, parID)
	}
	return true
}

// Adresse : la liste avec ces filtres (pour les liens des pastilles).
func (v *vueTaches) Adresse(pour int64, cat, voir string) string {
	q := url.Values{}
	q.Set("pour", strconv.FormatInt(pour, 10))
	if cat != "" {
		q.Set("cat", cat)
	}
	if voir != "" {
		q.Set("voir", voir)
	}
	return "/taches?" + q.Encode()
}

// dansCategorie : la tâche est-elle dans ce filtre (0 : toutes ; -1 : sans) ?
func dansCategorie(t donnees.Tache, cat int64) bool {
	switch {
	case cat == 0:
		return true
	case cat < 0:
		return !t.CategorieID.Valid
	}
	return t.CategorieID.Valid && t.CategorieID.Int64 == cat
}

// trierAFaire : les tâches en retard, puis les importantes, puis les autres
// (dans l'ordre où elles ont été créées).
func trierAFaire(l []ligneTache) {
	poids := func(t ligneTache) int {
		n := 0
		if !t.Retard {
			n += 2
		}
		if t.Important == 0 {
			n++
		}
		return n
	}
	sort.SliceStable(l, func(i, j int) bool {
		if a, b := poids(l[i]), poids(l[j]); a != b {
			return a < b
		}
		return l[i].Retard && l[i].Jour < l[j].Jour
	})
}

// groupeJours : des tâches de « Les autres jours » sous un même titre.
type groupeJours struct {
	Titre string // vide : un seul groupe, pas de titre
	Loin  bool   // replié (dans plus de 30 jours)
	L     []ligneTache
}

// grouperJours : les tâches sans date (certains jours de la semaine)
// d'abord, puis les datées, de la plus proche à la plus lointaine, en trois
// groupes.
func grouperJours(l []ligneTache, maintenant time.Time) []groupeJours {
	sort.SliceStable(l, func(i, j int) bool { return l[i].Jour < l[j].Jour })
	semaine := repetition.CleJour(maintenant.AddDate(0, 0, 7))
	mois := repetition.CleJour(maintenant.AddDate(0, 0, 30))
	gs := []groupeJours{{Titre: "Certains jours"}, {Titre: "7 prochains jours"}, {Titre: "30 prochains jours"}, {Titre: "Plus tard", Loin: true}}
	for _, x := range l {
		i := 3
		switch {
		case x.Jour == "":
			i = 0
		case x.Jour <= semaine:
			i = 1
		case x.Jour <= mois:
			i = 2
		}
		gs[i].L = append(gs[i].L, x)
	}
	gs = slices.DeleteFunc(gs, func(g groupeJours) bool { return len(g.L) == 0 })
	if len(gs) == 1 { // rien à séparer, rien à replier
		gs[0].Loin = false
		if gs[0].Titre == "Certains jours" {
			gs[0].Titre = ""
		}
	}
	return gs
}

func (m *Module) vue(ctx context.Context, c *appli.Contexte, pour, cat int64, voir string, kanban bool) (*vueTaches, error) {
	lignes, parID, membres, err := m.etat(ctx, c)
	if err != nil {
		return nil, err
	}
	cats, err := m.categories(ctx, c)
	if err != nil {
		return nil, err
	}
	nomCat := map[int64]string{}
	catParents := map[int64]bool{}
	for i := range cats {
		cats[i].Active = cats[i].ID == cat
		nomCat[cats[i].ID] = cats[i].Etiquette()
		catParents[cats[i].ID] = cats[i].Parents
	}
	joints, err := m.a.JointsParObjet(ctx, c, mod)
	if err != nil {
		return nil, err
	}
	// Filtre gardé par l'appareil sur un membre qui a quitté la famille :
	// tout le monde (sinon une liste vide, sans pastille allumée).
	if pour != 0 && parID[pour] == nil {
		pour = 0
	}
	v := &vueTaches{Pour: pour, Categorie: cat, Cat: paramCategorie(cat), Voir: voir, Categories: cats, Membres: membres, Nombres: map[string]int{}}
	aujourdhui := repetition.CleJour(c.Maintenant())
	var plusTard []ligneTache
	for _, l := range lignes {
		if !pourMembre(l, pour, parID) || !dansCategorie(l.Tache, cat) {
			continue
		}
		l.Categorie = nomCat[l.CategorieID.Int64]
		l.Joints = joints[l.ID]
		l.Resume = resumeDescription(l.Description)
		l.Cachee = l.Privee == 0 && (l.Parents == 1 || catParents[l.CategorieID.Int64])
		// Une tâche « une fois » faite un autre jour n'est plus montrée.
		if l.Faite && !l.Regle.Repete() && l.FaiteJour != aujourdhui {
			continue
		}
		// Nombres du filtre « Voir » (avec les autres filtres).
		for _, x := range []string{"", voirPartagees, voirPrivees, voirEnfants} {
			if dansVoir(l, x, parID) {
				v.Nombres[x]++
			}
		}
		if !dansVoir(l, voir, parID) {
			continue
		}
		switch {
		case l.Faite:
			v.Faites = append(v.Faites, l)
		case l.Retard:
			v.Retard = append(v.Retard, l)
		case l.AFaire && !l.AVenir:
			v.AFaire = append(v.AFaire, l)
		default:
			plusTard = append(plusTard, l)
		}
	}
	trierAFaire(v.Retard)
	trierAFaire(v.AFaire)
	if kanban {
		// Ni scores ni historique : le tableau seul.
		v.Kanban = colonnes(v, plusTard, c.Maintenant())
		v.resumer()
		return v, nil
	}
	v.PlusTard = grouperJours(plusTard, c.Maintenant())
	// Historique : 7 jours ; scores : depuis lundi.
	maintenant := c.Maintenant()
	debut := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, c.Lieu).AddDate(0, 0, -6)
	lundi := repetition.Lundi(maintenant)
	histo, err := m.a.Q.HistoriqueTaches(ctx, donnees.HistoriqueTachesParams{FamilleID: c.Famille.ID, FaitLe: debut.Unix(), MembreID: moi(c), Parent: estParent(c)})
	if err != nil {
		return nil, err
	}
	// Scores comptés en SQL : l'historique affiché, lui, est limité à 100 lignes.
	scores, err := m.a.Q.ScoresTaches(ctx, donnees.ScoresTachesParams{FamilleID: c.Famille.ID, FaitLe: lundi.Unix(), MembreID: moi(c), Parent: estParent(c)})
	if err != nil {
		return nil, err
	}
	compte := map[int64]int{}
	for _, sc := range scores {
		compte[sc.FaitPar.Int64] = int(sc.Nombre)
	}
	// Tours passés : mêlés aux tâches faites, du plus récent au plus ancien.
	passes, quandPasses, err := m.histoPasses(ctx, c, debut.Unix(), parID)
	if err != nil {
		return nil, err
	}
	ajouter := func(quand int64, lh ligneHisto) {
		jour := jourLisible(c.Heure(quand), maintenant)
		if len(v.Histo) == 0 || v.Histo[len(v.Histo)-1].Jour != jour {
			v.Histo = append(v.Histo, jourHisto{Jour: jour})
		}
		v.Histo[len(v.Histo)-1].Lignes = append(v.Histo[len(v.Histo)-1].Lignes, lh)
	}
	k := 0
	for _, h := range histo {
		for k < len(passes) && quandPasses[k] >= h.FaitLe {
			ajouter(quandPasses[k], passes[k])
			k++
		}
		lh := ligneHisto{Titre: h.Titre, Emoji: h.Emoji, Heure: c.Heure(h.FaitLe).Format("15:04")}
		if h.FaitPar.Valid {
			lh.ParQui = parID[h.FaitPar.Int64]
		}
		ajouter(h.FaitLe, lh)
	}
	for ; k < len(passes); k++ {
		ajouter(quandPasses[k], passes[k])
	}
	for _, mb := range membres {
		if n := compte[mb.ID]; n > 0 {
			v.Scores = append(v.Scores, score{Membre: mb, Nombre: n})
		}
	}
	sort.SliceStable(v.Scores, func(i, j int) bool { return v.Scores[i].Nombre > v.Scores[j].Nombre })
	v.resumer()
	return v, nil
}

// jourLisible : « Aujourd'hui », « Hier », « Mardi 17 ».
func jourLisible(t, maintenant time.Time) string {
	switch repetition.CleJour(t) {
	case repetition.CleJour(maintenant):
		return "Aujourd'hui"
	case repetition.CleJour(maintenant.AddDate(0, 0, -1)):
		return "Hier"
	}
	return appli.TitreJour(t)
}

func lirePour(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get("pour"), 10, 64)
	return n
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	// Le filtre « pour qui » est gardé par l'appareil (comme celui de
	// l'agenda) : on retrouve la vue choisie en revenant.
	pour := lirePour(r)
	if r.URL.Query().Has("pour") {
		m.a.PoserPreference(w, "taches_pour", strconv.FormatInt(pour, 10))
	} else if n, err := strconv.ParseInt(m.a.LirePreference(r, "taches_pour"), 10, 64); err == nil {
		pour = n
	}
	v, err := m.vue(r.Context(), c, pour, lireFiltreCategorie(r.URL.Query().Get("cat")), lireVoir(r.URL.Query().Get("voir"), c), m.enKanban(w, r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v.FiltresOuverts = filtreDansAdresse(r.URL.Query())
	m.a.Afficher(w, r, c, "taches/liste", "Tâches", mod, v)
}

func (m *Module) renvoyer(w http.ResponseWriter, r *http.Request, c *appli.Contexte, pour, cat int64, voir string) {
	if !appli.EstFragment(r) {
		http.Redirect(w, r, "/taches", http.StatusSeeOther)
		return
	}
	v, err := m.vue(r.Context(), c, pour, cat, voir, m.enKanban(w, r))
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Fragment(w, r, c, "taches/liste", "taches", v)
}

func (m *Module) contenu(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	m.renvoyer(w, r, c, lirePour(r), lireFiltreCategorie(r.URL.Query().Get("cat")), lireVoir(r.URL.Query().Get("voir"), c))
}

// tache : la tâche {id} de la famille.
func (m *Module) tache(r *http.Request, c *appli.Contexte) (donnees.Tache, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return donnees.Tache{}, sql.ErrNoRows
	}
	t, err := m.a.Q.TacheParID(r.Context(), donnees.TacheParIDParams{ID: id, FamilleID: c.Famille.ID})
	if err == nil && !m.visible(r.Context(), c, t) {
		return donnees.Tache{}, sql.ErrNoRows
	}
	return t, err
}

// formTache : données du formulaire de création / modification.
type formTache struct {
	Tache      donnees.Tache
	Regle      repetition.Regle
	Membres    []donnees.Membre
	Categories []Categorie
	Nouvelle   bool
	DansTour   map[int64]bool // membres du tour de rôle
	Joints     appli.VueJoints
	// Choix « Qui la voit ? » : PeutPriver propose « Moi seul » (à la
	// création, puis selon peutPriver) ; PeutCacher, « Parents seulement »
	// (parents).
	PeutPriver, PeutCacher bool
	CacheeParCategorie     bool   // déjà cachée aux enfants par sa catégorie
	Supprimable            bool   // bouton « Supprimer la tâche »
	Etapes                 string // sous-tâches, une par ligne
	APartir                string // premier jour d'une règle datée
	Copiable               bool   // « Dupliquer » et « Garder comme modèle »
	RappelsCoupes          string // « Notifications non activées… » (vide : ce membre les recevra)
	Origine                string // « modèle « Valise » », « copie de… » (nouvelle tâche)
	// Projets proposés (aucun : le choix n'est pas montré) ; DepuisProjet : la
	// page du projet où revenir ensuite (0 : la liste des tâches).
	Projets      []donnees.ProjetsFamilleRow
	DepuisProjet int64
}

// lireTour : les cases cochées du tour de rôle.
func (f *formTache) lireTour() {
	for _, x := range strings.Split(f.Tache.Tour, ",") {
		if id, err := strconv.ParseInt(x, 10, 64); err == nil {
			f.DansTour[id] = true
		}
	}
}

// tourSeul : il ne reste qu'une personne du tour (les autres ont quitté la
// famille) : le formulaire la propose, elle seule. « À tour de rôle » avec une
// seule case cochée était refusé à l'enregistrement.
func (f *formTache) tourSeul() {
	if f.Tache.Tour == "" {
		return
	}
	var reste []int64
	for _, mb := range f.Membres {
		if f.DansTour[mb.ID] {
			reste = append(reste, mb.ID)
		}
	}
	if len(reste) < 2 {
		f.Tache.Tour, f.Tache.AssigneA = "", sql.NullInt64{}
		if len(reste) == 1 {
			f.Tache.AssigneA = sql.NullInt64{Int64: reste[0], Valid: true}
		}
	}
}

func (m *Module) formulaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	f := &formTache{Nouvelle: r.PathValue("id") == "", DansTour: map[int64]bool{}, PeutPriver: true, PeutCacher: c.EstParent()}
	if f.Nouvelle {
		// Venue d'un filtre de la liste : la tâche y est rangée.
		if id := lireFiltreCategorie(r.URL.Query().Get("cat")); id > 0 {
			f.Tache.CategorieID = sql.NullInt64{Int64: id, Valid: true}
		}
		// Venue d'un modèle, d'une idée ou d'une tâche à copier.
		if err := m.preremplir(r, c, f); errors.Is(err, sql.ErrNoRows) {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Introuvable", "Ce modèle ou cette tâche n'existe plus.")
			return
		} else if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		m.pourProjet(r, c, f)
	} else {
		t, err := m.tache(r, c)
		if err != nil {
			m.a.PageErreur(w, r, c, http.StatusNotFound, "Tâche introuvable", "Cette tâche n'existe plus.")
			return
		}
		if !modifiable(c, t) {
			m.a.PageErreur(w, r, c, http.StatusForbidden, "Réservé aux parents", "Seul un parent (ou qui l'a créée) peut modifier cette tâche.")
			return
		}
		f.Tache, f.Regle = t, repetition.Lire(t.Repetition)
		f.APartir = f.Regle.Depuis
		if f.Etapes, err = m.texteEtapes(r.Context(), t.ID); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		f.PeutPriver = peutPriver(c, t)
		f.CacheeParCategorie = m.categorieParents(r.Context(), t.CategorieID)
		f.Supprimable, f.Copiable = supprimable(c, t), m.copiable(r.Context(), c, t)
		if f.Joints, err = m.a.Joints(r.Context(), c, mod, t.ID, true, "/taches/"+strconv.FormatInt(t.ID, 10)+"/modifier"); err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		f.lireTour()
		if r.URL.Query().Get("depuis") == "projet" {
			f.DepuisProjet = t.ProjetID.Int64
		}
	}
	var err error
	if f.Projets, err = m.projetsProposes(r.Context(), c, f.Tache.ProjetID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if f.Membres, err = m.a.Membres(r.Context(), c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f.tourSeul()
	if f.Categories, err = m.categories(r.Context(), c); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	f.RappelsCoupes = m.a.RappelsCoupes(r.Context(), c, mod)
	titre := "Nouvelle tâche"
	if !f.Nouvelle {
		titre = "Modifier la tâche"
	}
	m.a.Afficher(w, r, c, "taches/formulaire", titre, mod, f)
}

// saisieTache : une tâche lue dans le formulaire.
type saisieTache struct {
	titre   string
	assigne sql.NullInt64
	tour    string  // « 3,5,7 » : à tour de rôle
	pour    []int64 // à notifier (membre choisi, ceux du tour, ou les parents)
	// pourParents : « Parents » (l'un ou l'autre la fait).
	pourParents int64
	description string // facultative (texte mis en forme)
	regle       repetition.Regle
	// Catégorie (nulle : aucune) ; rappel : heure (« 18:00 », vide : aucun)
	// et jour d'une tâche « une fois » (vide : chaque jour jusqu'à ce
	// qu'elle soit faite).
	categorie, projet  sql.NullInt64
	rappel, dateRappel string
	rappelAvant        string // en avance : '', 15min, 1h, veille
	privee, parents    int64  // privée ; réservée aux parents
	important          int64
	etapes             []string // sous-tâches
}

// lireFormulaire : titre, membre (ou tour de rôle) et répétition d'une tâche.
// ancienne : la règle d'avant (tâche modifiée), pour garder son premier jour ;
// projet : son projet d'avant.
func (m *Module) lireFormulaire(r *http.Request, c *appli.Contexte, ancienne repetition.Regle, projet sql.NullInt64) (s saisieTache, msg string) {
	if err := r.ParseForm(); err != nil {
		return s, "Formulaire invalide."
	}
	s.titre = strings.TrimSpace(r.PostForm.Get("titre"))
	if n := utf8.RuneCountInString(s.titre); n < 1 || n > 80 {
		return s, "Le titre doit faire entre 1 et 80 caractères."
	}
	// Le navigateur envoie « \r\n » : un seul signe par fin de ligne, comme il compte.
	s.description = strings.TrimSpace(strings.ReplaceAll(r.PostForm.Get("description"), "\r\n", "\n"))
	if utf8.RuneCountInString(s.description) > descriptionMax {
		return s, fmt.Sprintf("Description : %d caractères au plus.", descriptionMax)
	}
	membre := func(v string) (int64, bool) {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return 0, false
		}
		_, err = m.a.Q.MembreParID(r.Context(), donnees.MembreParIDParams{ID: id, FamilleID: c.Famille.ID})
		return id, err == nil
	}
	switch v := r.PostForm.Get("assigne"); v {
	case "tour":
		// À tour de rôle : deux membres au moins, chacun une fois.
		var ids []string
		vus := map[int64]bool{}
		if len(r.PostForm["tour"]) > 20 {
			return s, "Trop de membres."
		}
		for _, x := range r.PostForm["tour"] {
			id, ok := membre(x)
			if !ok {
				return s, "Membre inconnu."
			}
			if !vus[id] {
				vus[id] = true
				ids = append(ids, strconv.FormatInt(id, 10))
				s.pour = append(s.pour, id)
			}
		}
		if len(ids) < 2 {
			return s, "À tour de rôle : cochez au moins deux personnes."
		}
		s.tour = strings.Join(ids, ",")
	case "parents":
		s.pourParents = 1
		s.pour = m.a.Parents(r.Context(), c)
	case "", "0":
	default:
		id, ok := membre(v)
		if !ok {
			return s, "Membre inconnu."
		}
		s.assigne = sql.NullInt64{Int64: id, Valid: true}
		s.pour = []int64{id}
	}
	var err error
	if s.regle, err = repetition.DepuisFormulaireLibre(r.PostForm, ancienne, repetition.CleJour(c.Maintenant())); err != nil {
		return s, err.Error()
	}
	if s.rappel, s.dateRappel, msg = lireRappel(r.PostForm.Get("rappel"), r.PostForm.Get("date_rappel"), s.regle); msg != "" {
		return s, msg
	}
	if s.rappelAvant, msg = lireRappelAvant(r.PostForm.Get("rappel_avant"), s); msg != "" {
		return s, msg
	}
	if s.etapes, msg = lireEtapes(r.PostForm.Get("etapes")); msg != "" {
		return s, msg
	}
	if r.PostForm.Get("important") == "1" {
		s.important = 1
	}
	s.categorie, s.projet = m.lireCategorie(r, c), m.lireProjet(r, c, projet)
	// « Qui la voit ? » : toute la famille, parents seulement ou moi seul.
	s.privee, s.parents = appli.LireVisibilite(r, c)
	return s, ""
}

func (m *Module) creer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	// Fichiers joints dès la création : les champs sont lus d'abord (voir
	// appli.LireCreation), les fichiers une fois l'objet créé.
	j, err := m.a.LireCreation(r)
	if err != nil {
		m.a.EchecCreation(w, r, err)
		return
	}
	s, msg := m.lireFormulaire(r, c, repetition.Regle{}, sql.NullInt64{})
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	if n, err := m.a.Q.CompterTachesActives(r.Context(), donnees.CompterTachesActivesParams{FamilleID: c.Famille.ID, Depuis: debutDuJour(c)}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= tachesMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d tâches au plus : demandez à un parent d'en supprimer.", tachesMax))
		return
	}
	if s.privee == 1 {
		// Privée : elle revient à celui qui la crée (personne d'autre ne la voit).
		s.assigne, s.tour, s.pour, s.pourParents = moi(c), "", nil, 0
	}
	var t donnees.Tache
	err = m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		var err error
		if t, err = q.CreerTache(r.Context(), donnees.CreerTacheParams{
			FamilleID: c.Famille.ID, Titre: s.titre, Emoji: DevinerEmoji(s.titre), AssigneA: s.assigne, Tour: s.tour,
			Repetition: s.regle.String(), CategorieID: s.categorie, Rappel: s.rappel, DateRappel: s.dateRappel,
			Privee: s.privee, Parents: s.parents, PourParents: s.pourParents, Description: s.description, Important: s.important, RappelAvant: s.rappelAvant, ProjetID: s.projet, CreePar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, CreeLe: time.Now().Unix(),
		}); err != nil {
			return err
		}
		return ecrireEtapes(r.Context(), q, t.ID, s.etapes)
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Confiée à quelqu'un (ou à tour de rôle) : seuls eux sont notifiés.
	m.annoncer(r.Context(), c, t, fmt.Sprintf("%s a ajouté la tâche « %s » %s", c.Membre.Nom, t.Titre, t.Emoji), s.pour)
	m.a.Flash(w, "Tâche ajoutée ✓"+j.Garder(r.Context(), c, mod, t.ID))
	m.a.Rediriger(w, r, retour(r, t.ProjetID))
}

// peutPriver : qui peut passer une tâche en « Moi seul » ? Celui qui l'a
// créée ; si elle est déjà partagée, seulement un parent. Elle disparaît
// pour le reste de la famille, ce qui revient à la supprimer : un enfant
// pouvait ainsi supprimer une tâche partagée (même règle que les notes).
func peutPriver(c *appli.Contexte, t donnees.Tache) bool {
	createur := t.CreePar.Valid && t.CreePar.Int64 == c.Membre.ID
	return createur && (t.Privee == 1 || c.EstParent())
}

func (m *Module) modifier(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	if !modifiable(c, t) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent (ou qui l'a créée) peut la modifier.")
		return
	}
	// Champs pas touchés : la tâche reportée pendant que la page était ouverte
	// garde sa nouvelle date (et son heure, pour « Ce soir »).
	if appli.PasTouche(r, "date_rappel") {
		r.PostForm.Set("date_rappel", t.DateRappel)
	}
	if appli.PasTouche(r, "rappel") {
		r.PostForm.Set("rappel", t.Rappel)
	}
	s, msg := m.lireFormulaire(r, c, repetition.Lire(t.Repetition), t.ProjetID)
	if msg != "" {
		m.a.Echec(w, r, http.StatusBadRequest, msg)
		return
	}
	// Privée : voir peutPriver ; « parents seulement » : un parent. Une tâche privée revient à son créateur.
	if !peutPriver(c, t) {
		s.privee = t.Privee
	}
	if !c.EstParent() {
		s.parents = t.Parents
	}
	// Rangée par quelqu'un d'autre dans une catégorie que ce membre ne voit
	// pas (celles des parents pour un enfant, une catégorie personnelle) :
	// elle y reste.
	if t.CategorieID.Valid && !m.categorieOuverte(r.Context(), c, t.CategorieID.Int64) {
		s.categorie = t.CategorieID
	}
	if s.privee == 1 {
		s.assigne, s.tour, s.pourParents = t.CreePar, "", 0
	}
	regle := s.regle
	membres, err := m.a.Membres(r.Context(), c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if err := m.a.Transaction(r.Context(), func(q *donnees.Queries) error {
		// Le tour relu ici : deux membres qui le changent en même temps ne le
		// décalent pas deux fois.
		avant, err := q.TacheParID(r.Context(), donnees.TacheParIDParams{ID: t.ID, FamilleID: c.Famille.ID})
		if err != nil {
			return err
		}
		if err := q.ModifierTache(r.Context(), donnees.ModifierTacheParams{
			Titre: s.titre, Emoji: DevinerEmoji(s.titre), AssigneA: s.assigne, Tour: s.tour, Repetition: regle.String(),
			CategorieID: s.categorie, Rappel: s.rappel, DateRappel: s.dateRappel, Privee: s.privee, Parents: s.parents,
			PourParents: s.pourParents, Description: s.description, Important: s.important, RappelAvant: s.rappelAvant, ProjetID: s.projet, ID: t.ID, FamilleID: c.Famille.ID,
		}); err != nil {
			return err
		}
		// Autres membres dans le tour : celui dont c'est le tour le garde
		// (une autre répétition, elle, redistribue les tours).
		if regle.String() == avant.Repetition && s.tour != avant.Tour {
			parID := appli.MembresParID(membres)
			if err := garderTour(r.Context(), q, avant, idsTour(avant.Tour, parID), idsTour(s.tour, parID), c.Maintenant()); err != nil {
				return err
			}
		}
		if regle.String() != t.Repetition {
			if err := garderCoche(r.Context(), q, t, regle, c.Maintenant()); err != nil {
				return err
			}
		}
		// « Une fois », déjà faite, à refaire à une nouvelle date.
		if !regle.Repete() && s.dateRappel != t.DateRappel && s.dateRappel >= repetition.CleJour(c.Maintenant()) {
			if err := q.AnnulerFaite(r.Context(), donnees.AnnulerFaiteParams{TacheID: t.ID, Occurrence: repetition.CleUnique}); err != nil {
				return err
			}
		}
		// Autre répétition (ou autre heure que « Ce soir », pour une tâche
		// « une fois ») : le report ne veut plus rien dire.
		if (t.ReporteAu != "" && regle.String() != t.Repetition) || (t.ReporteCle == cleSoir && (regle.Repete() || s.rappel != t.Rappel)) {
			if err := q.ReporterTache(r.Context(), donnees.ReporterTacheParams{DateRappel: s.dateRappel, Rappel: s.rappel, ID: t.ID, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		} else if t.ReporteHeure != "" && s.rappel != t.Rappel {
			// Autre heure pour une tâche reportée à « Ce soir » : le jour du
			// report reste, l'heure écrite remplace celle du soir.
			if err := q.ReporterTache(r.Context(), donnees.ReporterTacheParams{ReporteCle: t.ReporteCle, ReporteAu: t.ReporteAu,
				DateRappel: s.dateRappel, Rappel: s.rappel, ID: t.ID, FamilleID: c.Famille.ID}); err != nil {
				return err
			}
		}
		// Autre heure de rappel, encore à venir : il repart aujourd'hui, même
		// si celui de l'ancienne heure est déjà parti.
		if maintenant := c.Maintenant(); s.rappel != t.Rappel && s.rappel > maintenant.Format(formatHeure) {
			if err := q.OublierRappelTache(r.Context(), donnees.OublierRappelTacheParams{TacheID: t.ID, Jour: repetition.CleJour(maintenant)}); err != nil {
				return err
			}
		}
		if vu, ok := r.PostForm["etapes_vu"]; ok {
			if s.etapes, err = suivreEtapes(r.Context(), q, t.ID, vu[0], s.etapes); err != nil {
				return err
			}
		}
		return ecrireEtapes(r.Context(), q, t.ID, s.etapes)
	}); errors.Is(err, errTropEtapes) {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d sous-tâches au plus, et quelqu'un vient d'en ajouter : rechargez la page.", etapesMax))
		return
	} else if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	if apres, err := m.tache(r, c); err == nil && m.restreinte(r.Context(), t, apres) {
		if err := m.reserverActivite(r.Context(), c, apres, t.Titre); err != nil {
			m.a.Journal.Warn("tâches : nouvelles pas cachées", "erreur", err)
		}
	}
	// Une tâche « une fois » qui devient régulière : sa coche « unique » prend
	// la date du jour où elle a été faite (historique et comptes gardés). Restée
	// « unique », elle ferait disparaître la tâche le jour où elle redeviendrait
	// « une fois » ; oubliée si une coche a déjà cette date.
	if regle.Repete() && !repetition.Lire(t.Repetition).Repete() {
		if x, err := m.a.Q.FaiteParOccurrence(r.Context(), donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: repetition.CleUnique}); err == nil {
			if err := m.a.Q.ChangerPeriodeCoche(r.Context(), donnees.ChangerPeriodeCocheParams{Occurrence: repetition.CleJour(c.Heure(x.FaitLe)), ID: x.ID}); err != nil {
				m.a.Journal.Warn("tâches : ancienne coche non datée", "erreur", err)
			}
		}
		if err := m.a.Q.AnnulerFaite(r.Context(), donnees.AnnulerFaiteParams{TacheID: t.ID, Occurrence: repetition.CleUnique}); err != nil {
			m.a.Journal.Warn("tâches : ancienne coche non effacée", "erreur", err)
		}
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "Tâche enregistrée ✓")
	m.a.Rediriger(w, r, retour(r, t.ProjetID))
}

// garderCoche : la répétition d'une tâche change. Déjà faite dans la période en
// cours de la nouvelle règle, elle le reste (« chaque jour » faite ce matin,
// puis « chaque semaine »).
func garderCoche(ctx context.Context, q *donnees.Queries, t donnees.Tache, regle repetition.Regle, maintenant time.Time) error {
	if !regle.Repete() {
		return nil
	}
	if regle.Type == repetition.Apres {
		// Compte depuis la dernière coche. Celle d'une tâche « une fois » compte
		// aussi : elle prend le numéro de sa fois (voir passageRegle).
		x, err := q.DerniereCoche(ctx, t.ID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && x.Occurrence != repetition.CleUnique) {
			return nil
		} else if err != nil {
			return err
		}
		l, err := q.DernieresFaites(ctx, donnees.DernieresFaitesParams{FamilleID: t.FamilleID, TacheID: t.ID})
		if err != nil || len(l) == 0 {
			return err
		}
		return q.ChangerPeriodeCoche(ctx, donnees.ChangerPeriodeCocheParams{Occurrence: "a" + strconv.FormatInt(l[0].Nombre-1, 10), ID: x.ID})
	}
	p := passageRegle(t, regle, maintenant, derniere{})
	if !p.AFaire || p.AVenir {
		return nil // rien de prévu en ce moment
	}
	x, err := q.DerniereCoche(ctx, t.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // jamais faite
	} else if err != nil {
		return err
	}
	f := passageRegle(t, regle, time.Unix(x.FaitLe, 0).In(maintenant.Location()), derniere{})
	if !f.AFaire || f.AVenir || f.Cle != p.Cle || x.Occurrence == p.Cle {
		return nil
	}
	return q.ChangerPeriodeCoche(ctx, donnees.ChangerPeriodeCocheParams{Occurrence: p.Cle, ID: x.ID})
}

// autreFois : la page montrait une autre fois que celle d'aujourd'hui (restée
// ouverte après minuit) : la coche compterait pour le mauvais jour.
func autreFois(r *http.Request, p passage) bool {
	x := r.PostFormValue("fois")
	return x != "" && x != p.Cle
}

func (m *Module) faire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	p, err := m.passageDe(r.Context(), c, t)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	cle := p.Cle
	if autreFois(r, p) {
		m.a.Echec(w, r, http.StatusConflict, "La page n'est plus à jour : rechargez-la.")
		return
	}
	if !p.AFaire {
		m.a.Echec(w, r, http.StatusBadRequest, "Cette tâche n'est pas prévue aujourd'hui.")
		return
	}
	n, err := m.a.Q.MarquerFaite(r.Context(), donnees.MarquerFaiteParams{
		TacheID: t.ID, Occurrence: cle, FaitPar: sql.NullInt64{Int64: c.Membre.ID, Valid: true}, FaitLe: time.Now().Unix(),
	})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	// Déjà cochée (double clic, deux membres en même temps) : ni annonce ni bravo.
	if n == 1 {
		m.annoncer(r.Context(), c, t, fmt.Sprintf("%s a fait « %s » %s", c.Membre.Nom, t.Titre, t.Emoji), nil)
		if depuisProjet(r, t.ProjetID) {
			m.a.Flash(w, "Bravo "+c.Membre.Nom+" ! 🎉")
		} else {
			appli.Notifier(w, "Bravo "+c.Membre.Nom+" ! 🎉", false)
		}
	}
	if depuisProjet(r, t.ProjetID) {
		m.a.Rediriger(w, r, retour(r, t.ProjetID))
		return
	}
	// Cochée depuis l'accueil : seule la ligne change.
	if r.PostFormValue("depuis") == "accueil" && appli.EstFragment(r) {
		// Cochée juste avant par quelqu'un d'autre : son nom à elle ou lui.
		par := c.Membre.Nom
		if n == 0 {
			par = m.faitePar(r.Context(), c, t.ID, cle)
		}
		m.a.Fragment(w, r, c, "taches/liste", "accueil-tache-faite", struct{ Image, Titre, Par string }{image(t.Emoji), t.Titre, par})
		return
	}
	m.renvoyer(w, r, c, lirePourForm(r), lireFiltreCategorie(r.PostFormValue("cat")), lireVoir(r.PostFormValue("voir"), c))
}

// faitePar : le prénom de qui a coché cette tâche ("" : membre parti).
func (m *Module) faitePar(ctx context.Context, c *appli.Contexte, tache int64, occurrence string) string {
	x, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: tache, Occurrence: occurrence})
	if err != nil || !x.FaitPar.Valid {
		return ""
	}
	mb, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: x.FaitPar.Int64, FamilleID: c.Famille.ID})
	if err != nil {
		return ""
	}
	return mb.Nom
}

func lirePourForm(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PostFormValue("pour"), 10, 64)
	return n
}

func (m *Module) defaire(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	p, err := m.passageDe(ctx, c, t)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	cle := p.Cle
	revenir := func() {
		if depuisProjet(r, t.ProjetID) {
			m.a.Rediriger(w, r, retour(r, t.ProjetID))
			return
		}
		m.renvoyer(w, r, c, lirePourForm(r), lireFiltreCategorie(r.PostFormValue("cat")), lireVoir(r.PostFormValue("voir"), c))
	}
	if autreFois(r, p) {
		m.a.Echec(w, r, http.StatusConflict, "La page n'est plus à jour : rechargez-la.")
		return
	}
	f, err := m.a.Q.FaiteParOccurrence(ctx, donnees.FaiteParOccurrenceParams{TacheID: t.ID, Occurrence: cle})
	if err != nil {
		revenir() // déjà décochée
		return
	}
	if !decochable(c, f) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut décocher la tâche de quelqu'un d'autre.")
		return
	}
	if err := m.a.Q.AnnulerFaite(ctx, donnees.AnnulerFaiteParams{TacheID: t.ID, Occurrence: cle}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	revenir()
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	t, err := m.tache(r, c)
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Tâche introuvable.")
		return
	}
	if !supprimable(c, t) {
		m.a.Echec(w, r, http.StatusForbidden, "Seul un parent peut supprimer cette tâche.")
		return
	}
	// Privée : elle n'est montrée qu'à son créateur, dans la corbeille aussi.
	ctx, j := r.Context(), appli.Jete{Genre: mod, ID: t.ID, Titre: t.Titre}
	if t.Privee == 1 {
		j.PriveDe = t.CreePar.Int64
	}
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error { return m.a.Jeter(ctx, q, c, j) }); err != nil {
		m.a.EchecJeter(w, r, err)
		return
	}
	m.a.Publier(c, mod, "")
	m.a.Flash(w, "« "+t.Titre+" » mise à la corbeille (30 jours)")
	m.a.Rediriger(w, r, retour(r, t.ProjetID))
}

// aFaireAujourdhui : tâches dues et pas faites. Sur l'accueil, la tuile
// puis le bloc le demandent pour la même requête : calculé une seule fois.
func (m *Module) aFaireAujourdhui(ctx context.Context, c *appli.Contexte) ([]ligneTache, error) {
	return m.duJour.Lire(c, func() ([]ligneTache, error) {
		lignes, _, _, err := m.etat(ctx, c)
		if err != nil {
			return nil, err
		}
		var out []ligneTache
		for _, l := range lignes {
			if l.AFaire && !l.Faite && !l.AVenir {
				out = append(out, l)
			}
		}
		trierAFaire(out)
		return out, nil
	})
}

func (m *Module) resume(ctx context.Context, c *appli.Contexte) appli.Resume {
	l, err := m.aFaireAujourdhui(ctx, c)
	if err != nil {
		return appli.Resume{}
	}
	if len(l) == 0 {
		return appli.Resume{Info: "Tout est fait 🎉"}
	}
	moi := 0
	for _, t := range l {
		if (t.Assigne != nil && t.Assigne.ID == c.Membre.ID) || (t.Assigne == nil && t.PourParents == 1 && c.EstParent()) {
			moi++
		}
	}
	return appli.Resume{Info: appli.Pluriel(len(l), "à faire", "à faire"), Badge: moi}
}

func (m *Module) blocAccueil(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	l, err := m.aFaireAujourdhui(ctx, c)
	if err != nil || len(l) == 0 {
		return "", err
	}
	if len(l) > 5 {
		l = l[:5]
	}
	return m.a.RendreBloc("taches/liste", "accueil-taches", c, l)
}

// tableauTachesMax : tâches montrées sur le tableau de cuisine.
const tableauTachesMax = 12

// blocTableau : les tâches du jour pas encore faites, sur le tableau de
// cuisine (lecture seule ; mêmes droits que l'accueil du membre).
func (m *Module) blocTableau(ctx context.Context, c *appli.Contexte) (template.HTML, error) {
	l, err := m.aFaireAujourdhui(ctx, c)
	if err != nil {
		return "", err
	}
	v := struct {
		Taches []ligneTache
		Plus   int
	}{Taches: l}
	if len(l) > tableauTachesMax {
		v.Taches, v.Plus = l[:tableauTachesMax], len(l)-tableauTachesMax
	}
	return m.a.RendreBloc("taches/liste", "tableau-taches", c, v)
}

// resumeDescription : la première ligne non vide de la description, sans
// mise en forme (montrée sur une ligne, le reste en touchant).
func resumeDescription(d string) string {
	for _, l := range strings.Split(d, "\n") {
		if t := strings.TrimSpace(riche.LigneSimple(l)); t != "" {
			return t
		}
	}
	return ""
}
