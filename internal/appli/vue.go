// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"familycocon/internal/donnees"
)

// ModuleDef : un module de l'application (une tuile de l'accueil).
type ModuleDef struct {
	Cle     string
	Nom     string
	Emoji   string
	URL     string
	Parents bool // réservé aux parents (budget)
	// Notifie : le module envoie des notifications (Publier avec un texte) ;
	// seuls ceux-là ont un interrupteur dans Moi › Notifications.
	Notifie bool
	// Court : nom court pour la barre du bas (une seule ligne sur un
	// téléphone) ; vide : Nom.
	Court string
}

// NomCourt : le nom montré dans la barre du bas.
func (m ModuleDef) NomCourt() string {
	if m.Court != "" {
		return m.Court
	}
	return m.Nom
}

// Catalogue : tous les modules, dans l'ordre de l'accueil.
var Catalogue = []ModuleDef{
	{Cle: "courses", Nom: "Courses", Emoji: "🛒", URL: "/courses", Notifie: true},
	{Cle: "agenda", Nom: "Agenda", Emoji: "🗓️", URL: "/agenda", Notifie: true},
	{Cle: "taches", Nom: "Tâches", Emoji: "✅", URL: "/taches", Notifie: true},
	{Cle: "menus", Nom: "Menus", Emoji: "🍽️", URL: "/menus", Notifie: true},
	{Cle: "reserves", Nom: "Réserves", Emoji: "🧊", URL: "/reserves"},
	{Cle: "budget", Nom: "Budget", Emoji: "💶", URL: "/budget", Parents: true},
	{Cle: "abonnements", Nom: "Abonnements", Emoji: "📺", URL: "/abonnements", Parents: true},
	{Cle: "frais", Nom: "Frais", Emoji: "💸", URL: "/frais", Parents: true},
	{Cle: "enfants", Nom: "Espace enfants", Court: "Étoiles", Emoji: "⭐", URL: "/enfants", Notifie: true},
	{Cle: "habitudes", Nom: "Habitudes", Emoji: "🌱", URL: "/habitudes"},
	{Cle: "nounou", Nom: "Nounou", Emoji: "🍼", URL: "/nounou", Parents: true},
	{Cle: "ecole", Nom: "Emploi du temps", Court: "Cours", Emoji: "🎒", URL: "/ecole"},
	{Cle: "activites", Nom: "Activités", Emoji: "🥋", URL: "/activites"},
	{Cle: "covoiturage", Nom: "Covoiturage", Court: "Trajets", Emoji: "🚙", URL: "/covoiturage"},
	{Cle: "sondages", Nom: "Sondages", Emoji: "🗳️", URL: "/sondages", Notifie: true},
	{Cle: "cadeaux", Nom: "Cadeaux", Emoji: "🎁", URL: "/cadeaux", Notifie: true},
	{Cle: "fetes", Nom: "Fêtes", Emoji: "🎉", URL: "/fetes", Notifie: true},
	{Cle: "souvenirs", Nom: "Souvenirs", Emoji: "💭", URL: "/souvenirs"},
	{Cle: "notes", Nom: "Notes", Emoji: "📝", URL: "/notes", Notifie: true},
	{Cle: "contacts", Nom: "Contacts", Emoji: "👥", URL: "/contacts"},
	{Cle: "anniversaires", Nom: "Anniversaires", Emoji: "🎂", URL: "/anniversaires"},
	{Cle: "adresses", Nom: "Adresses", Emoji: "📇", URL: "/adresses"},
	{Cle: "fidelite", Nom: "Cartes de fidélité", Court: "Cartes", Emoji: EmojiFidelite, URL: "/fidelite"},
	{Cle: "vehicules", Nom: "Véhicules", Emoji: "🚗", URL: "/vehicules", Parents: true},
	{Cle: "animaux", Nom: "Animaux", Emoji: "🐾", URL: "/animaux"},
	{Cle: "prestataires", Nom: "Prestataires", Emoji: "🧰", URL: "/prestataires"},
	{Cle: "garanties", Nom: "Garanties", Emoji: "🧾", URL: "/garanties"},
	{Cle: "inventaire", Nom: "Inventaire", Emoji: "🏷️", URL: "/inventaire", Parents: true},
	{Cle: "compteurs", Nom: "Compteurs", Emoji: "🔢", URL: "/compteurs"},
	{Cle: "prets", Nom: "Prêts", Emoji: "🤝", URL: "/prets"},
	{Cle: "poubelles", Nom: "Poubelles", Emoji: "🗑️", URL: "/poubelles"},
	{Cle: "colis", Nom: "Colis", Emoji: "📦", URL: "/colis"},
	{Cle: "rangements", Nom: "Où c'est rangé", Court: "Rangé où ?", Emoji: "🗄️", URL: "/rangements"},
	{Cle: "papiers", Nom: "Papiers", Emoji: "🛂", URL: "/papiers", Parents: true},
	{Cle: "sante", Nom: "Santé", Emoji: "🩺", URL: "/sante", Parents: true},
	{Cle: "medicaments", Nom: "Médicaments", Emoji: "💊", URL: "/medicaments", Parents: true},
	{Cle: "voyages", Nom: "Voyages", Emoji: "🧳", URL: "/voyages", Notifie: true},
	{Cle: "projets", Nom: "Projets", Emoji: "🎯", URL: "/projets", Notifie: true},
}

// ModulesParDefaut : modules activés pour une nouvelle famille (tous).
func ModulesParDefaut() string {
	var cles []string
	for _, m := range Catalogue {
		cles = append(cles, m.Cle)
	}
	return strings.Join(cles, ",")
}

// Profil : un choix de modules tout prêt, pour ne pas toucher 26 boutons.
type Profil struct {
	Cle, Nom, Aide string
	sans           []string // modules coupés
}

// Profils proposés dans Ma famille. Rien n'est effacé : un module coupé
// garde ses données.
var Profils = []Profil{
	{"essentiel", "🌿 L'essentiel", "courses, agenda, tâches, menus, notes, contacts, poubelles", []string{"reserves", "budget", "abonnements", "frais", "enfants", "habitudes", "nounou", "ecole",
		"activites", "covoiturage", "fetes", "souvenirs", "inventaire", "sondages", "cadeaux", "adresses", "fidelite", "vehicules", "animaux", "prestataires", "garanties", "compteurs", "prets", "colis", "rangements", "papiers", "sante", "medicaments", "voyages", "projets"}},
	{"couple", "💑 Couple", "tout, sauf ce qui concerne les enfants", []string{"enfants", "nounou", "ecole", "covoiturage", "souvenirs"}},
	{"petits", "🧸 Jeunes enfants", "étoiles, école, santé ; sans habitudes ni sondages", []string{"habitudes", "sondages"}},
	{"ados", "🎧 Ados", "devoirs, habitudes, sondages ; sans les étoiles ni la nounou", []string{"enfants", "nounou"}},
	{"tout", "✨ Tout", "tous les modules", nil},
}

// Modules : les clés des modules de ce profil.
func (p Profil) Modules() []string {
	var out []string
	for _, m := range Catalogue {
		if !contient(p.sans, m.Cle) {
			out = append(out, m.Cle)
		}
	}
	return out
}

// ModuleParCle : définition d'un module (ok = faux si la clé est inconnue).
func ModuleParCle(cle string) (ModuleDef, bool) {
	for _, m := range Catalogue {
		if m.Cle == cle {
			return m, true
		}
	}
	return ModuleDef{}, false
}

// Raccourci : une case de la barre du bas.
type Raccourci struct {
	Cle   string
	Nom   string
	Emoji string
	URL   string
}

// NomCourt : le nom montré dans la barre du bas (nom court du module s'il
// en a un : « Étoiles » plutôt que « Espace enfants » sur deux lignes).
func (r Raccourci) NomCourt() string {
	if m, ok := ModuleParCle(r.Cle); ok {
		return m.NomCourt()
	}
	return r.Nom
}

// raccourcisFixes : pages qui ne sont pas des modules.
var raccourcisFixes = []Raccourci{
	{Cle: "accueil", Nom: "Accueil", Emoji: "🏠", URL: "/"},
	{Cle: "moi", Nom: "Moi", Emoji: "👤", URL: "/moi"},
	{Cle: "famille", Nom: "Famille", Emoji: "🏡", URL: "/famille"},
	{Cle: "chercher", Nom: "Chercher", Emoji: "🔎", URL: "/chercher"},
}

// RaccourcisParDefaut : la barre d'un nouveau membre.
const RaccourcisParDefaut = "accueil,agenda,courses,moi"

// RaccourcisEnfant : la barre d'un nouvel enfant.
const RaccourcisEnfant = "accueil,enfants,taches,moi"

// RaccourcisPossibles : ce qu'un membre peut mettre dans sa barre
// (modules activés et permis, plus Accueil, Moi et, pour un parent, Famille).
func RaccourcisPossibles(c *Contexte) []Raccourci {
	var out []Raccourci
	out = append(out, raccourcisFixes[0], raccourcisFixes[1])
	if c.EstParent() {
		out = append(out, raccourcisFixes[2])
	}
	out = append(out, raccourcisFixes[3])
	for _, m := range ModulesVisibles(c) {
		out = append(out, Raccourci{Cle: m.Cle, Nom: m.Nom, Emoji: m.Emoji, URL: m.URL})
	}
	return out
}

// ModulesVisibles : modules activés que ce membre peut ouvrir.
func ModulesVisibles(c *Contexte) []ModuleDef {
	var out []ModuleDef
	for _, m := range Catalogue {
		if c.Voit(m.Cle) {
			out = append(out, m)
		}
	}
	return out
}

// Raccourcis : les 4 cases de la barre du bas du membre. Un raccourci vers
// un module désactivé est remplacé (par les cases par défaut, puis par les
// autres possibilités) : la barre a toujours 4 cases.
func Raccourcis(c *Contexte) []Raccourci {
	possibles := map[string]Raccourci{}
	ordre := RaccourcisPossibles(c)
	for _, r := range ordre {
		possibles[r.Cle] = r
	}
	var out []Raccourci
	pris := map[string]bool{}
	ajouter := func(cles []string) {
		for _, k := range cles {
			if r, ok := possibles[k]; ok && !pris[k] && len(out) < 4 {
				out = append(out, r)
				pris[k] = true
			}
		}
	}
	ajouter(strings.Split(c.Membre.Raccourcis, ","))
	ajouter(strings.Split(RaccourcisParDefaut, ","))
	for _, r := range ordre {
		ajouter([]string{r.Cle})
	}
	return out
}

// Vue : données de la mise en page commune, plus celles de la page.
type Vue struct {
	Titre   string
	Module  string // module de la page (onglet actif)
	C       *Contexte
	Membres []donnees.Membre // pour l'en-tête (avatars)
	Barre   []Raccourci      // 4 raccourcis : 2 à gauche du « + », 2 à droite
	Flash   string           // notification à afficher au chargement
	Annuler string           // adresse de son bouton « Annuler » (voir FlashAnnulable)
	Chemin  string
	// Adresse : chemin et paramètres de la page ; un bloc s'y recharge
	// lui-même quand un autre membre change quelque chose (hx-get + hx-select).
	Adresse string
	Donnees any
	// Theme : « clair » ou « sombre » choisi dans Moi ; vide : celui du
	// téléphone (attribut data-theme de la page).
	Theme string
	// Texte : « grand » ou « tres-grand » choisi dans Moi ; vide : normal.
	Texte string
}

// Gauche, Droite : les deux moitiés de la barre du bas.
func (v *Vue) Gauche() []Raccourci { return v.Barre[:min(2, len(v.Barre))] }

// Droite : voir Gauche.
func (v *Vue) Droite() []Raccourci { return v.Barre[min(2, len(v.Barre)):] }

// Actif : ce raccourci correspond-il à la page affichée ?
func (v *Vue) Actif(r Raccourci) bool {
	if r.URL == "/" {
		return v.Chemin == "/"
	}
	return v.Chemin == r.URL || strings.HasPrefix(v.Chemin, r.URL+"/")
}

// DansBarre : la page est-elle dans la barre du bas ? Le lien « ‹ Accueil »
// y fait doublon (la barre a déjà Accueil, et le logo y ramène) : il n'est
// montré que sur les autres pages.
func (v *Vue) DansBarre() bool {
	for _, r := range v.Barre {
		if r.URL != "/" && v.Actif(r) {
			return true
		}
	}
	return false
}

// NouvelleVue prépare la mise en page. w peut être nil (fragment : pas de
// notification « flash » à lire).
func (a *App) NouvelleVue(w http.ResponseWriter, r *http.Request, c *Contexte, titre, module string) *Vue {
	v := &Vue{Titre: titre, Module: module, C: c, Chemin: r.URL.Path, Adresse: r.URL.RequestURI(), Theme: a.theme(r), Texte: a.tailleTexte(r)}
	if w == nil {
		return v // fragment : ni en-tête ni barre
	}
	v.Flash = a.lireFlash(w, r)
	v.Annuler = a.lireFlashAnnuler(w, r)
	if c != nil {
		v.Barre = Raccourcis(c)
		v.Membres, _ = a.Membres(context.WithoutCancel(r.Context()), c)
	}
	return v
}

// Themes : choix possibles (vide : automatique).
var Themes = []string{"clair", "sombre"}

// TaillesTexte : choix possibles (vide : normale).
var TaillesTexte = []string{"grand", "tres-grand"}

// tailleTexte : la taille choisie sur cet appareil, vide : normale.
func (a *App) tailleTexte(r *http.Request) string {
	if t := a.LirePreference(r, "texte"); slices.Contains(TaillesTexte, t) {
		return t
	}
	return ""
}

// theme : le thème choisi sur cet appareil (cookie), vide : automatique.
func (a *App) theme(r *http.Request) string {
	t := a.LirePreference(r, "theme")
	for _, x := range Themes {
		if t == x {
			return t
		}
	}
	return ""
}
