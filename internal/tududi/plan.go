// SPDX-License-Identifier: GPL-3.0-or-later

package tududi

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/habitudes"
	"familycocon/internal/notes"
	"familycocon/internal/projets"
	"familycocon/internal/repetition"
	"familycocon/internal/taches"
)

// Ce qui sera écrit, calculé sans toucher à la base.
//
//	Tududi                      ici (tout est privé)
//	tâche ouverte               tâche ; en cours, en attente : colonnes du kanban
//	sous-tâche                  sous-tâche
//	tâche finie                 une ligne dans une note d'archive
//	projet (sinon domaine)      projet, et catégorie personnelle de ses tâches
//	note                        note
//	boîte de réception          tâche, catégorie « À trier »
//	habitude                    habitude, avec les jours faits
//	objectifs, domaines         une note
//
// Ce qui n'a pas de place ici (étiquettes, temps estimé, personnes…) est
// écrit en clair à la fin du texte.

// Statuts des tâches de Tududi (0 et 6 : à faire).
const (
	statutEnCours = 1
	statutFait    = 2
	statutArchive = 3
	statutAttente = 4
	statutAnnule  = 5
)

const catATrier = "À trier"

type piece struct{ nom, chemin string }

type planNote struct {
	cle, titre, texte string
	epinglee          bool
	cree, change      int64
	pieces            []piece
}

type planEtape struct {
	texte string
	faite bool
}

type planCommentaire struct {
	texte string
	le    int64
}

type planTache struct {
	cle, titre, description string
	entier                  string // description trop longue : tout le texte, dans une note
	categorie               string
	projetCle, projetNom    string // son projet (vide : aucun)
	important               bool
	repetition, date, heure string
	etat                    string // colonne du kanban
	etapes                  []planEtape
	commentaires            []planCommentaire
	cree                    int64
	pieces                  []piece
}

type planProjet struct {
	cle, nom, description, entier, objectif string
	fini, cree                              int64
	pieces                                  []piece
}

type planHabitude struct {
	cle, nom, repetition, rappel string
	cible, cree                  int64
	jours                        map[string]int64
}

// planFini : une tâche finie, pour l'archive.
type planFini struct {
	cle, texte string
	le         int64
}

type plan struct {
	projets   []planProjet
	taches    []planTache
	notes     []planNote
	habitudes []planHabitude
	finis     []planFini
	// Pour le bilan : à vérifier (repris autrement), et pas repris.
	verifier, perdus []string
}

// prepa : le plan en cours de calcul.
type prepa struct {
	*plan
	s             *sauvegarde
	lieu, fuseau  *time.Location // de la famille ; de Tududi
	maintenant    time.Time
	aujourdhui    time.Time // minuit UTC du jour de la famille
	projetDe      map[string]*projet
	domaineDe     map[string]*domaine
	nomDe         map[string]string // étiquettes et personnes
	tacheDe       map[string]*tache
	enfants       map[string][]*tache
	commentairesD map[string][]commentaire
}

// ref : ce qu'une chose désigne, par son identifiant ; par son numéro dans
// les vieilles sauvegardes seulement (ailleurs, un identifiant vide veut dire
// que l'autre n'existe plus).
func (p *prepa) ref(uid texte, id nombre) string {
	if uid != "" {
		return string(uid)
	}
	if p.s.format < 2 && id.ok {
		return "#" + strconv.Itoa(id.entier())
	}
	return ""
}

// indexer range l'élément sous son identifiant et son numéro.
func indexer[T any](m map[string]*T, b base, x *T) {
	if b.UID != "" {
		m[string(b.UID)] = x
	}
	if b.ID.ok {
		m["#"+strconv.Itoa(b.ID.entier())] = x
	}
}

func preparer(s *sauvegarde, maintenant time.Time) *plan {
	lieu := maintenant.Location()
	p := &prepa{plan: &plan{}, s: s, lieu: lieu, fuseau: lieu, maintenant: maintenant,
		aujourdhui: time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, time.UTC),
		projetDe:   map[string]*projet{}, domaineDe: map[string]*domaine{}, nomDe: map[string]string{},
		tacheDe: map[string]*tache{}, enfants: map[string][]*tache{}, commentairesD: map[string][]commentaire{}}
	// « Local » serait le fuseau du serveur.
	if l, err := time.LoadLocation(s.fuseau); err == nil && s.fuseau != "" && s.fuseau != "Local" {
		p.fuseau = l
	}
	for i := range s.domaines {
		indexer(p.domaineDe, s.domaines[i].base, &s.domaines[i])
	}
	for i := range s.projets {
		indexer(p.projetDe, s.projets[i].base, &s.projets[i])
	}
	for i := range s.taches {
		indexer(p.tacheDe, s.taches[i].base, &s.taches[i])
	}
	for _, l := range [][]nomme{s.etiquettes, s.personnes} {
		for _, x := range l {
			p.nomDe[string(x.UID)] = string(x.Nom)
		}
	}
	for _, x := range s.commentaires {
		if x.Efface.IsZero() && strings.TrimSpace(string(x.Texte)) != "" {
			p.commentairesD[string(x.Tache)] = append(p.commentairesD[string(x.Tache)], x)
		}
	}
	p.lesProjets()
	p.lesTaches()
	p.lesRecus()
	p.lesNotes()
	p.lesObjectifs()
	if s.vues > 0 {
		p.perdus = append(p.perdus, appli.Pluriel(s.vues, "vue enregistrée", "vues enregistrées"))
	}
	if s.liens > 0 {
		p.perdus = append(p.perdus, appli.Pluriel(s.liens, "lien entre tâches", "liens entre tâches")+" (bloquée par…)")
	}
	return p.plan
}

// --- Petits outils ---

func (p *prepa) pieces(l []pieceLue) []piece {
	var out []piece
	for _, x := range l {
		nom := strings.TrimSpace(string(x.Nom))
		if nom == "" {
			nom = "fichier"
		}
		y := piece{nom: nom}
		if num, ok := strings.CutPrefix(string(x.Donnees), "#"); ok {
			if n, err := strconv.Atoi(num); err == nil && n >= 0 && n < len(p.s.sortis) {
				y.chemin = p.s.sortis[n].chemin
			}
		}
		out = append(out, y)
	}
	return out
}

// noms des étiquettes, des personnes.
func (p *prepa) noms(ids textes) string {
	var l []string
	for _, x := range ids {
		if n := p.nomDe[string(x)]; n != "" {
			l = append(l, uneLigne(n))
		}
	}
	return strings.Join(l, ", ")
}

func ajouterInfo(l *[]string, nom, valeur string) {
	if valeur != "" {
		*l = append(*l, nom+" : "+valeur)
	}
}

func quand(t time.Time, sinon time.Time) int64 {
	if t.IsZero() || t.After(sinon) {
		t = sinon
	}
	return t.Unix()
}

// tenir : la description à garder ; si elle est trop longue, son début, et
// tout le texte à part (il ira dans une note).
func tenir(texte string, titre string, max int) (description, entier string) {
	if longueur(texte) <= max {
		return texte, ""
	}
	fin := "\n\n**Texte entier dans la note « " + uneLigne(titre) + " ».**"
	return couper(texte, max-longueur(fin)) + fin, texte
}

// nomCourt : le titre coupé à max ; s'il l'est, le titre entier va en tête
// du texte.
func nomCourt(nom texte, corps string, max int) (string, string) {
	s := strings.Join(strings.Fields(string(nom)), " ")
	if s == "" {
		s = "Sans titre"
	}
	if longueur(s) <= max {
		return s, corps
	}
	return couper(s, max), strings.TrimSpace(uneLigne(s) + "\n\n" + corps)
}

// --- Projets ---

func (x *projet) fini() bool {
	for _, s := range []texte{x.Statut, x.Etat} {
		if s == "done" || s == "completed" || s == "cancelled" {
			return true
		}
	}
	return false
}

func (p *prepa) lesProjets() {
	for i := range p.s.projets {
		x := &p.s.projets[i]
		if x.Modele {
			p.perdus = append(p.perdus, "Modèle de projet « "+uneLigne(x.Nom)+" »")
			continue
		}
		nom, corps := nomCourt(x.Nom, markdown(string(x.Description)), projets.NomMax)
		var infos []string
		if d := p.domaineDe[p.ref(x.DomaineUID, x.DomaineID)]; d != nil {
			ajouterInfo(&infos, "Domaine", uneLigne(d.Nom))
		}
		ajouterInfo(&infos, "Étiquettes", p.noms(x.Etiquettes))
		if x.Statut == "waiting" || x.Etat == "blocked" {
			ajouterInfo(&infos, "Statut", "en attente")
		}
		if x.Statut == "cancelled" {
			ajouterInfo(&infos, "Statut", "annulé")
		}
		if x.Priorite.ok && x.Priorite.v == 2 {
			ajouterInfo(&infos, "Priorité", "haute")
		}
		if !x.Debut.IsZero() {
			ajouterInfo(&infos, "Début", jourDe(x.Debut, p.fuseau).Format(formatJour))
		}
		y := planProjet{cle: "projet:" + x.cle(), nom: nom, cree: quand(x.cree(), p.maintenant), pieces: p.pieces(x.Pieces)}
		y.description, y.entier = tenir(avecInfos(corps, infos), "Projet : "+nom, projets.DescriptionMax)
		if !x.Pour.IsZero() {
			y.objectif = repetition.CleJour(jourDe(x.Pour, p.fuseau))
		}
		if x.fini() {
			y.fini = quand(premier(x.Fini, instant{x.change()}), p.maintenant)
		}
		p.projets = append(p.projets, y)
	}
}

// --- Tâches ---

func (t *tache) finie() bool {
	return t.Statut.v == statutFait || t.Statut.v == statutArchive || t.Statut.v == statutAnnule
}

// mere : la tâche dont celle-ci est une sous-tâche (nil : aucune).
func (p *prepa) mere(t *tache) *tache {
	m := t
	for range 20 {
		x := p.tacheDe[p.ref(m.ParentUID, m.ParentID)]
		if x == nil {
			if m == t {
				return nil
			}
			return m
		}
		m = x
	}
	return nil // elles tournent en rond (fichier abîmé) : chacune pour elle
}

// rangement : la catégorie d'une tâche, et le nom entier de ce qu'elle désigne.
func (p *prepa) rangement(t *tache) (categorie, genre, entier string) {
	if x := p.projetDe[p.ref(t.ProjetUID, t.ProjetID)]; x != nil {
		genre, entier = "Projet", strings.Join(strings.Fields(string(x.Nom)), " ")
	} else if x := p.domaineDe[p.ref(t.DomaineUID, t.DomaineID)]; x != nil {
		genre, entier = "Domaine", strings.Join(strings.Fields(string(x.Nom)), " ")
	}
	return couper(entier, taches.CategorieMax), genre, entier
}

func (p *prepa) lesTaches() {
	var ouvertes []*tache
	repetees := 0
	for i := range p.s.taches {
		t := &p.s.taches[i]
		if t.Habitude {
			p.uneHabitude(t)
			continue
		}
		if m := p.mere(t); m != nil && !bool(m.Habitude) && (t.finie() || !m.finie()) {
			p.enfants[m.cle()] = append(p.enfants[m.cle()], t)
			continue
		}
		source := p.tacheDe[p.ref(t.SourceUID, t.SourceID)]
		switch {
		case t.finie() && (t.SourceUID != "" || t.SourceID.ok):
			repetees++ // une fois passée d'une tâche répétée
		case t.finie():
			p.uneFinie(t)
		case source != nil && source != t && !source.finie():
			// La même, recopiée par Tududi pour son jour : la tâche répétée suffit.
		default:
			ouvertes = append(ouvertes, t)
		}
	}
	if repetees > 0 {
		p.perdus = append(p.perdus, appli.Pluriel(repetees, "ancienne fois d'une tâche répétée", "anciennes fois de tâches répétées"))
	}
	for _, t := range ouvertes {
		p.uneTache(t)
	}
	// Une sous-tâche est rangée avant sa mère si elle vient avant elle dans le
	// fichier : les tâches finies se complètent une fois tout rangé.
	for i := range p.finis {
		x := &p.finis[i]
		for _, e := range p.enfants[strings.TrimPrefix(x.cle, "tache:")] {
			x.texte += "\n> • " + uneLigne(e.Nom)
		}
	}
}

func (p *prepa) uneTache(t *tache) {
	titre, corps := nomCourt(t.Nom, markdown(string(t.Note)), taches.TitreMax)
	t.Note = "" // traduite : ne pas la garder deux fois
	y := planTache{cle: "tache:" + t.cle(), titre: titre, important: t.Priorite.ok && t.Priorite.v == 2,
		cree: quand(t.cree(), p.maintenant), pieces: p.pieces(t.Pieces)}
	ecart := func(s string) { p.verifier = append(p.verifier, "« "+uneLigne(titre)+" » : "+s) }

	var infos []string
	var genre, entier string
	y.categorie, genre, entier = p.rangement(t)
	if x := p.projetDe[p.ref(t.ProjetUID, t.ProjetID)]; x != nil && !bool(x.Modele) {
		y.projetCle = "projet:" + x.cle()
		y.projetNom, _ = nomCourt(x.Nom, "", projets.NomMax)
	}
	if entier != y.categorie {
		ajouterInfo(&infos, genre, uneLigne(entier))
	}
	ajouterInfo(&infos, "Étiquettes", p.noms(t.Etiquettes))
	ajouterInfo(&infos, "Confiée à", p.noms(textes{t.Confiee}))
	ajouterInfo(&infos, "Avec", p.noms(t.Avec))
	if t.Minutes.ok && t.Minutes.v > 0 {
		ajouterInfo(&infos, "Temps estimé", fmt.Sprintf("%d min", t.Minutes.entier()))
	}
	if !t.Debut.IsZero() {
		ajouterInfo(&infos, "Commencer le", jourDe(t.Debut, p.fuseau).Format(formatJour))
	}
	infos = append(infos, p.dates(t, &y, ecart)...)

	// Sous-tâches, dans leur ordre.
	l := p.enfants[t.cle()]
	slices.SortStableFunc(l, func(a, b *tache) int { return int(a.Ordre.v) - int(b.Ordre.v) })
	var suite []string
	for i, e := range l {
		nom := strings.Join(strings.Fields(string(e.Nom)), " ")
		if i < taches.EtapesMax {
			y.etapes = append(y.etapes, planEtape{texte: couper(nom, taches.EtapeMax), faite: e.finie()})
		}
		// Ce qu'une sous-tâche ne peut pas montrer ici.
		var plus []string
		if !e.Pour.IsZero() {
			plus = append(plus, "pour le "+jourDe(e.Pour, p.fuseau).Format(formatJour))
		}
		if x := strings.TrimSpace(markdown(string(e.Note))); x != "" {
			plus = append(plus, x)
		}
		if i >= taches.EtapesMax || longueur(nom) > taches.EtapeMax || len(plus) > 0 {
			ligne := "- " + uneLigne(nom)
			if len(plus) > 0 {
				ligne += " : " + strings.Join(plus, "\n")
			}
			suite = append(suite, ligne)
		}
		y.pieces = append(y.pieces, p.pieces(e.Pieces)...)
		y.commentaires = append(y.commentaires, p.lesCommentaires(e)...)
	}
	if len(suite) > 0 {
		corps = strings.TrimSpace(corps + "\n\n**Sous-tâches :**\n" + strings.Join(suite, "\n"))
	}
	y.commentaires = append(y.commentaires, p.lesCommentaires(t)...)
	slices.SortStableFunc(y.commentaires, func(a, b planCommentaire) int { return int(a.le - b.le) })
	// Trop de commentaires : les plus récents restent, les autres vont dans le texte.
	if n := len(y.commentaires) - taches.CommentairesMax; n > 0 {
		corps += "\n\n**Commentaires :**"
		for _, x := range y.commentaires[:n] {
			corps += "\n" + uneLigne(x.texte)
		}
		y.commentaires = y.commentaires[n:]
	}
	y.description, y.entier = tenir(avecInfos(corps, infos), "Tâche : "+titre, taches.DescriptionMax)
	if y.entier != "" {
		ecart("texte trop long, entier dans une note")
	}
	p.taches = append(p.taches, y)
}

// dates : jour, heure, répétition et étape de la tâche ; infos : ce qui reste
// à écrire dans le texte.
func (p *prepa) dates(t *tache, y *planTache, ecart func(string)) (infos []string) {
	depart := p.aujourdhui
	avecDate := true
	switch {
	case !t.Pour.IsZero() && bool(t.PourHeure):
		// Une heure précise : à l'heure de la famille.
		x := t.Pour.In(p.lieu)
		depart, y.heure = time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.UTC), x.Format(formatHeure)
	case !t.Pour.IsZero():
		depart = jourDe(t.Pour, p.fuseau)
	case t.PasAvant.After(p.maintenant):
		depart = jourDe(t.PasAvant, p.fuseau)
	case t.Rappel.After(p.maintenant):
		x := t.Rappel.In(p.lieu)
		depart = time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.UTC)
	default:
		avecDate = false
	}
	if t.Rappel.After(p.maintenant) {
		x := t.Rappel.In(p.lieu)
		if y.heure == "" && repetition.CleJour(x) == repetition.CleJour(depart) {
			y.heure = x.Format(formatHeure)
		} else {
			ajouterInfo(&infos, "Rappel prévu le", x.Format(formatJour+" à "+formatHeure))
			ecart("rappel du " + x.Format(formatJour+" à "+formatHeure) + " noté dans le texte seulement")
		}
	}
	regle, e := regleDe(*t, depart, p.aujourdhui)
	if regle.Repete() && !t.Fin.IsZero() {
		fin := jourDe(t.Fin, p.fuseau)
		if fin.Before(p.aujourdhui) {
			regle, e = repetition.Regle{}, "la répétition était finie : une seule fois ici"
		} else {
			ajouterInfo(&infos, "À répéter jusqu'au", fin.Format(formatJour))
			ecart("se répète sans fin ici (prévu jusqu'au " + fin.Format(formatJour) + ")")
		}
	}
	// Une règle que l'appli ne saurait pas relire deviendrait « une fois ».
	if y.repetition = regle.String(); repetition.Lire(y.repetition).Type != regle.Type {
		y.repetition, e = "", "répétition à refaire"
		regle = repetition.Regle{}
	}
	if e != "" {
		ecart(e)
	}
	if !regle.Repete() && avecDate {
		y.date = repetition.CleJour(depart)
	}
	etape, nom := "", ""
	switch t.Statut.v {
	case statutEnCours:
		etape, nom = taches.EtapeEnCours, "en cours"
	case statutAttente:
		etape, nom = taches.EtapeAttente, "en attente"
	}
	if regle.Repete() {
		// Ici, l'étape vaut pour une fois précise : pour une tâche qui revient, l'écrire.
		ajouterInfo(&infos, "Statut", nom)
	} else {
		y.etat = etape
	}
	return infos
}

func (p *prepa) lesCommentaires(t *tache) []planCommentaire {
	var out []planCommentaire
	for _, x := range p.commentairesD[string(t.UID)] {
		for _, m := range decouper(strings.TrimSpace(string(x.Texte)), taches.CommentaireMax) {
			out = append(out, planCommentaire{texte: m, le: quand(x.cree(), p.maintenant)})
		}
	}
	return out
}

// uneFinie : une ligne dans l'archive ; une note à elle si elle a des fichiers.
func (p *prepa) uneFinie(t *tache) {
	le := premier(t.Faite, instant{t.change()})
	_, _, rang := p.rangement(t)
	ligne := "- " + uneLigne(t.Nom)
	if !le.IsZero() {
		ligne = "- " + le.In(p.lieu).Format(formatJour) + " : " + uneLigne(t.Nom)
	}
	if rang != "" {
		ligne += " (" + uneLigne(rang) + ")"
	}
	switch t.Statut.v {
	case statutArchive:
		ligne += ", archivée"
	case statutAnnule:
		ligne += ", annulée"
	}
	corps := markdown(string(t.Note))
	t.Note = ""
	if l := p.pieces(t.Pieces); len(l) > 0 {
		titre, texte := nomCourt(t.Nom, corps, notes.TitreMax)
		p.notes = append(p.notes, planNote{cle: "fichiers:" + t.cle(), titre: titre, texte: avecInfos(texte, []string{"Tâche finie dans Tududi."}),
			cree: quand(t.cree(), p.maintenant), change: quand(le, p.maintenant), pieces: l})
	} else if corps != "" {
		ligne += "\n> " + strings.ReplaceAll(corps, "\n", "\n> ")
	}
	p.finis = append(p.finis, planFini{cle: "tache:" + t.cle(), texte: ligne, le: quand(le, p.maintenant)})
}

func (p *prepa) lesRecus() {
	for _, x := range p.s.recus {
		switch x.Statut {
		case "deleted", "trashed", "processed":
			continue
		}
		contenu := strings.TrimSpace(string(x.Texte))
		nom, corps, _ := strings.Cut(contenu, "\n")
		if t := strings.TrimSpace(string(x.Titre)); t != "" && t != contenu {
			nom, corps = t, contenu
		}
		titre, corps := nomCourt(texte(nom), markdown(corps), taches.TitreMax)
		y := planTache{cle: "recu:" + x.cle(), titre: titre, categorie: catATrier, cree: quand(x.cree(), p.maintenant), pieces: p.pieces(x.Pieces)}
		y.description, y.entier = tenir(corps, "Tâche : "+titre, taches.DescriptionMax)
		p.taches = append(p.taches, y)
	}
}

// --- Notes, objectifs ---

func (p *prepa) lesNotes() {
	for i, x := range p.s.notes {
		p.s.notes[i] = note{} // traduite : la mémoire est rendue au fur et à mesure
		titre, corps := "", markdown(string(x.Texte))
		if strings.TrimSpace(string(x.Titre)) != "" || corps == "" {
			titre, corps = nomCourt(x.Titre, corps, notes.TitreMax)
		}
		var infos []string
		if y := p.projetDe[p.ref(x.ProjetUID, x.ProjetID)]; y != nil {
			ajouterInfo(&infos, "Projet", uneLigne(y.Nom))
		}
		ajouterInfo(&infos, "Étiquettes", p.noms(x.Etiquettes))
		p.notes = append(p.notes, planNote{cle: "note:" + x.cle(), titre: titre, texte: avecInfos(corps, infos), epinglee: bool(x.Epinglee),
			cree: quand(x.cree(), p.maintenant), change: quand(x.change(), p.maintenant), pieces: p.pieces(x.Pieces)})
	}
}

func (p *prepa) lesObjectifs() {
	var b strings.Builder
	statuts := map[texte]string{"active": "en cours", "achieved": "atteint", "paused": "en pause", "dropped": "abandonné"}
	for _, x := range p.s.objectifs {
		b.WriteString("## " + uneLigne(x.Titre) + "\n")
		var infos []string
		ajouterInfo(&infos, "Statut", statuts[x.Statut])
		ajouterInfo(&infos, "Durée", map[texte]string{"season": "une saison", "year": "une année"}[x.Duree])
		if !x.Pour.IsZero() {
			ajouterInfo(&infos, "Pour le", x.Pour.Format(formatJour))
		}
		if d := p.domaineDe[string(x.Domaine)]; d != nil {
			ajouterInfo(&infos, "Domaine", uneLigne(d.Nom))
		}
		b.WriteString(avecInfos(markdown(string(x.Raison)), infos) + "\n\n")
	}
	if b.Len() > 0 {
		p.notes = append(p.notes, planNote{cle: "objectifs", titre: "Objectifs (Tududi)", texte: b.String(),
			cree: p.maintenant.Unix(), change: p.maintenant.Unix()})
	}
	b.Reset()
	for _, x := range p.s.domaines {
		if s := markdown(string(x.Description)); strings.TrimSpace(s) != "" {
			b.WriteString("## " + uneLigne(x.Nom) + "\n" + s + "\n\n")
		}
	}
	if b.Len() > 0 {
		p.notes = append(p.notes, planNote{cle: "domaines", titre: "Domaines (Tududi)", texte: b.String(),
			cree: p.maintenant.Unix(), change: p.maintenant.Unix()})
	}
}

// --- Habitudes ---

var reHeure = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (p *prepa) uneHabitude(t *tache) {
	nom := strings.Join(strings.Fields(string(t.Nom)), " ")
	if nom == "" {
		nom = "Sans titre"
	}
	if t.HabGenre == "quit" {
		p.perdus = append(p.perdus, "Habitude à arrêter « "+uneLigne(nom)+" » (pas d'équivalent)")
		return
	}
	if t.finie() {
		p.perdus = append(p.perdus, "Habitude archivée « "+uneLigne(nom)+" »")
		return
	}
	ecart := func(s string) { p.verifier = append(p.verifier, "Habitude « "+uneLigne(nom)+" » : "+s) }
	y := planHabitude{cle: "habitude:" + t.cle(), nom: couper(nom, habitudes.NomMax), cible: 1, jours: map[string]int64{}}
	r := repetition.Regle{Type: repetition.Jour}
	quantite := t.HabValeur.ok && t.HabValeur.v > 0
	fois := max(t.HabFois.entier(), 1)
	switch t.HabRythme {
	case "", "daily":
		if !quantite {
			y.cible = int64(min(fois, habitudes.CibleMax))
		}
		nb := 0
		for _, j := range t.HabJours {
			if j.ok && j.v >= 0 && j.v <= 6 {
				r.Jours[(j.entier()+6)%7+1] = true
			}
		}
		for _, ok := range r.Jours {
			if ok {
				nb++
			}
		}
		if nb > 0 && nb < 7 {
			r.Type = repetition.Jours
		} else {
			r.Jours = [8]bool{}
		}
	case "weekly":
		ecart(fmt.Sprintf("%d fois par semaine : chaque jour ici", fois))
	case "monthly":
		ecart(fmt.Sprintf("%d fois par mois : chaque jour ici", fois))
	default:
		ecart(fmt.Sprintf("tous les %d jours : chaque jour ici", max(t.HabTousLes.entier(), 1)))
	}
	y.repetition = r.String()
	if quantite {
		ecart("but de " + strings.TrimSpace(strconv.FormatFloat(t.HabValeur.v, 'f', -1, 64)+" "+uneLigne(t.HabUnite)) + " : fait ou pas fait ici")
	}
	if reHeure.MatchString(string(t.HabRappel)) {
		y.rappel = string(t.HabRappel)
	}
	// Les jours faits.
	cree, somme := t.cree(), map[string]float64{}
	for _, f := range t.Faits {
		if bool(f.Saute) || f.Le.IsZero() || f.Le.After(p.maintenant) {
			continue
		}
		jour := repetition.CleJour(f.Le.In(p.fuseau))
		if cree.IsZero() || f.Le.Before(cree) {
			cree = f.Le.Time // notée après coup : l'habitude commence là
		}
		y.jours[jour] = min(y.jours[jour]+1, y.cible)
		somme[jour] += f.Valeur.v
	}
	if quantite {
		for jour, v := range somme {
			if v < t.HabValeur.v && (t.HabRythme == "" || t.HabRythme == "daily") {
				delete(y.jours, jour) // but pas atteint ce jour-là
			}
		}
	}
	y.cree = quand(cree, p.maintenant)
	p.habitudes = append(p.habitudes, y)
}
