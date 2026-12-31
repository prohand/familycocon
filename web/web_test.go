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
