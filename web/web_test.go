// SPDX-License-Identifier: GPL-3.0-or-later

package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// Un bloc qui se recharge lui-même (hx-select="#maj") ne doit pas passer
// ses réglages à ses liens : htmx fait hériter hx-select, et un lien
// (navigation hx-boost) ne garderait de la page suivante que son bloc
// « #maj » (page vide s'il n'y en a pas). D'où hx-disinherit, avec le nom
// des réglages : « * » autour d'un bloc couperait aussi hx-boost, et les
// demandes de confirmation (hx-confirm) des formulaires ne s'affichaient plus.
func TestHxSelectSansHeritage(t *testing.T) {
	balise := regexp.MustCompile(`<[a-z]+[^>]*hx-select=[^>]*>`)
	err := fs.WalkDir(Fichiers, "gabarits", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Fichiers, p)
		if err != nil {
			return err
		}
		for _, m := range balise.FindAllString(string(b), -1) {
			if strings.HasPrefix(m, "<button") {
				continue // rien dedans qui hérite
			}
			bloc := strings.HasPrefix(m, "<div") || strings.HasPrefix(m, "<section")
			if bloc && !strings.Contains(m, `hx-disinherit="hx-select hx-swap hx-target"`) || !bloc && !strings.Contains(m, "hx-disinherit=") {
				t.Errorf("%s : hx-select sans le bon hx-disinherit : %.90s…", p, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Garde-fous du navigateur (relecture du 17/12/2026) : si un de ces morceaux
// disparaît, un bogue déjà corrigé revient.
func TestNavigateurGardeFous(t *testing.T) {
	cas := []struct{ fichier, morceau, pourquoi string }{
		{"statique/sw.js", "rep.status === 200", "copie hors ligne : seulement une vraie page (pas un 204 de session expirée)"},
		{"statique/sw.js", "ignoreSearch: true", "hors ligne : version actuelle d'un fichier cité avec un ancien ?v="},
		{"statique/sw.js", `"/statique/js/app.js"`, "app.js gardé à l'installation (secours hors ligne)"},
		{"statique/sw.js", "garderListe(arrivee, rep)", "liste ouverte par la barre du bas (/courses, redirigée) : gardée aussi"},
		{"statique/sw.js", "new Response(html, { headers: entetes })", "copie neuve : une réponse « redirigée » ne s'ouvre pas hors ligne"},
		{"statique/js/app.js", "htmx:historyCacheMiss", "retour arrière vers un courriel avec images : rechargement complet"},
		{"statique/js/app.js", "if (this.status !== 200) location.reload()", "retour arrière après la fin de la session ou sans réseau : pas de page blanche"},
		{"statique/js/app.js", "garder(elt);\n    rejouer();", "courses : une case touchée est mise en file avant l'envoi"},
		{"statique/js/app.js", "b.le > a.le", "courses : case retouchée pendant l'envoi, le dernier état compte"},
		{"statique/js/app.js", `CLE + a.le + ":"`, "courses : une entrée par case touchée, deux onglets ne s'effacent rien"},
		{"statique/js/app.js", "return verrouSimple(f)", "courses sans https : un seul onglet envoie à la fois"},
		{"statique/js/hors-ligne.js", "popstate", "page « Pas de réseau » : « Suivant » montre la bonne page"},
		{"statique/js/app.js", "age(a) > VIEUX", "courses : une vieille case en attente ne recoche pas un produit remis"},
		{"statique/js/app.js", `localStorage.getItem("fc-membre")`, "copies hors ligne effacées quand un autre membre se connecte"},
		{"statique/js/app.js", `t.setAttribute("data-retrait"`, "notification retirée une seule fois, avec la bonne durée"},
		{"statique/js/app.js", "o.tache.destroy()", "PDF libéré quand on quitte la visionneuse"},
		{"statique/js/app.js", "htmx:beforeHistorySave\", eteindre", "caméra du scanner éteinte quand on quitte la page"},
		{"statique/js/app.js", "geste.d !== d", "rayon : seul un toucher change la mémoire (pas un rechargement)"},
		{"statique/js/app.js", `document.addEventListener("htmx:afterSettle", function () { appliquer(); bande(); });`, "courses : cases suivant la file après un rechargement"},
		{"statique/js/app.js", `window.matchMedia("screen and (min-width: 1200px)")`, "colonnes serrées : grand écran seulement, même largeur que app.css"},
		{"statique/js/app.js", "avant.abort()", "réseau lent : la page d'un lien abandonné ne remplace plus la suivante"},
		{"statique/js/app.js", `history.pushState({ htmx: true }, "", ici)`, "bouton Retour avec un texte pas enregistré : on demande d'abord"},
		{"statique/js/app.js", "e.membre === membre()", "minuteur : le titre d'une tâche privée n'est dit qu'à celui qui l'a lancé"},
		{"statique/js/app.js", `f.getAttribute("action") === e.fait`, "minuteur : « C'est fait » pour sa tâche, pas pour une autre"},
		{"statique/js/app.js", `b.querySelector(".en-glisse")`, "glisser-déposer : le bloc ne se recharge pas pendant le geste"},
		{"statique/js/app.js", "if (plusieurs(o))", "éditeur : ☑ et titres sur chaque ligne sélectionnée"},
		{"statique/js/app.js", `document.addEventListener("htmx:confirm"`, "« Ranger » : un élément modifié sans ✓ n'est plus perdu sans rien dire"},
		{"statique/js/app.js", "if (!ailleurs && !ecrit) return;", "envoi lent terminé ailleurs : ce qu'on est en train d'écrire n'est pas remplacé"},
		{"statique/js/app.js", "if (!ici || ecrit || photosEnRoute || photoRatee)", "photo envoyée : pas de rechargement pendant une saisie ou une autre photo"},
		{"statique/js/app.js", "setTimeout(connecter, 30000)", "temps réel : nouvel essai après une réponse d'erreur (proxy en 502)"},
		{"statique/js/app.js", `f.setAttribute("hx-sync", "this:replace")`, "recherche et filtres : le dernier choix gagne sur un réseau lent"},
		{"statique/js/app.js", "if (x && x.status >= 400) decocher(e);", "case refusée (409, 403) : elle ne reste pas cochée à l'écran"},
		{"statique/js/app.js", `querySelectorAll("input[type=file][data-envoi-auto]").forEach(function (c) { c.value = ""; })`, "pièce jointe ratée : le même fichier peut être choisi de nouveau"},
		{"statique/js/app.js", "c.defaultValue = typeof envoye[c.name]", "note bien enregistrée : pas de question « pas encore enregistré » à tort"},
		{"statique/js/app.js", `if (!e.key || e.key === CLE) dessiner();`, "minuteur : même affichage dans deux onglets"},
		{"statique/app.css", "details.rayon:has(li:nth-child(16)) { break-inside: auto; }", "impression : pas de première feuille vide pour un rayon long"},
		{"gabarits/base.html", `"attributesToSettle":["class","width","height"]`, "htmx ne remet pas l'attribut style (refusé par la CSP, et il déferait les colonnes serrées)"},
		{"gabarits/pages/courses/liste.html", `data-maj-prudent=".edition-produit"`, "liste : pas de rechargement pendant une modification"},
	}
	for _, c := range cas {
		b, err := fs.ReadFile(Fichiers, c.fichier)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), c.morceau) {
			t.Errorf("%s : %q absent (%s)", c.fichier, c.morceau, c.pourquoi)
		}
	}
}

// Clavier seul : un champ de fichier « hidden » ne se choisit pas avec Tab. Un
// champ dont seul le nom du bouton est montré doit être invisible (.sr), pas
// caché. (Ceux qu'un vrai bouton ouvre, « Scanner… », restent cachés.)
func TestFichiersAuClavier(t *testing.T) {
	balise := regexp.MustCompile(`<input type="file"[^>]*data-(?:piece|fuelio|tududi)=(?:"[^"]*"|[^ >]*)[^>]*>`)
	n := 0
	err := fs.WalkDir(Fichiers, "gabarits", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Fichiers, p)
		if err != nil {
			return err
		}
		for _, m := range balise.FindAllString(string(b), -1) {
			n++
			if strings.HasSuffix(m, " hidden>") || !strings.Contains(m, `class="sr"`) {
				t.Errorf("%s : champ de fichier hors d'atteinte au clavier : %s", p, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Error("aucun champ de fichier trouvé : test à revoir")
	}
}

// Texte agrandi à 200 % par le navigateur, sur un téléphone : le bloc qui fait
// passer à la ligne ce qui sortait de l'écran (12 pages) reste à la fin de la
// feuille, après les règles qu'il corrige.
func TestTexteAgrandi(t *testing.T) {
	css, err := fs.ReadFile(Fichiers, "statique/app.css")
	if err != nil {
		t.Fatal(err)
	}
	_, bloc, ok := strings.Cut(string(css), "@media (max-width: 19em) {")
	if !ok {
		t.Fatal("bloc du texte agrandi absent")
	}
	for _, x := range []string{".m-ligne", ".pilules.petites.voir .pilule", ".groupe-ajout .actions", ".barre-mois", ".report-date input"} {
		if !strings.Contains(bloc, x) {
			t.Errorf("%s : plus dans le bloc du texte agrandi", x)
		}
	}
	if strings.Count(bloc, "@media") > 0 {
		t.Error("règles ajoutées après le bloc du texte agrandi : elles pourraient l'annuler, à mettre avant")
	}
}
