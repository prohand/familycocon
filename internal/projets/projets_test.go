// SPDX-License-Identifier: GPL-3.0-or-later

package projets

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"familycocon/internal/suivi"
)

func brancher(a *appli.App) { Brancher(a, suivi.Brancher(a)) }

func TestProjet(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")

	objectif := time.Now().AddDate(0, 0, 20).Format("2006-01-02")
	marie.Get("/projets/nouveau")
	code, page := marie.Post("/projets", map[string]string{"nom": "Vacances en Bretagne", "emoji": "🏖️", "couleur": "4",
		"objectif": objectif, "budget": "1 200,00", "description": "Une semaine à la mer"})
	if code != 200 || !strings.Contains(page, "🏖️ Vacances en Bretagne") || !strings.Contains(page, "Objectif") {
		t.Fatalf("création : %d\n%s", code, page)
	}
	id := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	// Pas un emoji : remplacé ; un emoji hors de la grille (« Autre ») : gardé.
	if _, page := marie.Post("/projets", map[string]string{"nom": "X", "emoji": "<b>"}); !strings.Contains(page, "🎯 X") {
		t.Fatal("texte accepté comme emoji")
	}
	if _, page := marie.Post("/projets", map[string]string{"nom": "Y", "emoji": "🦄"}); !strings.Contains(page, "🦄 Y") {
		t.Fatal("emoji « Autre » refusé")
	}
	if _, page := marie.Get("/projets/nouveau"); !strings.Contains(page, `<template id="grille-emojis">`) || !strings.Contains(page, `data-choix-emoji`) {
		t.Fatal("grille des emojis absente du formulaire")
	}

	// Étapes : une datée pour Léa, une sans date.
	demain := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	_, page = marie.Get("/projets/" + id)
	idLea := essai.Trouver(t, page, `<option value="(\d+)">Léa</option>`)
	marie.Post("/projets/"+id+"/etapes", map[string]string{"texte": "Réserver le gîte", "jour": demain, "membre": idLea})
	_, page = marie.Post("/projets/"+id+"/etapes", map[string]string{"texte": "Faire les valises"})
	if !strings.Contains(page, "Réserver le gîte") || !strings.Contains(page, `max="2" value="0"`) {
		t.Fatalf("étapes :\n%s", page)
	}
	// « À venir » : l'étape et l'objectif.
	if _, page := marie.Get("/"); !strings.Contains(page, "Réserver le gîte · Vacances en Bretagne") || !strings.Contains(page, "Objectif : Vacances en Bretagne") {
		t.Fatal("rappels absents de l'accueil")
	}

	// Léa coche une étape ; elle ne peut pas en supprimer.
	etape := essai.Trouver(t, page, `action="/projets/etapes/(\d+)/cocher"`)
	if code, page := lea.Post("/projets/etapes/"+etape+"/cocher", map[string]string{"faite": "1"}); code != 200 || !strings.Contains(page, `max="2" value="1"`) {
		t.Fatalf("cocher : %d", code)
	}
	// Double clic (même état demandé) : reste cochée.
	if _, page := lea.Post("/projets/etapes/"+etape+"/cocher", map[string]string{"faite": "1"}); !strings.Contains(page, `max="2" value="1"`) {
		t.Fatal("double clic : décochée")
	}
	if code, _ := lea.Post("/projets/etapes/"+etape+"/supprimer", nil); code != http.StatusForbidden {
		t.Fatalf("suppression enfant : %d", code)
	}

	// Dépense au carnet : budget mis à jour.
	_, page = marie.Post("/suivi/projets/"+id+"/carnet", map[string]string{"libelle": "Acompte du gîte", "jour": time.Now().Format("2006-01-02"), "montant": "300"})
	if !strings.Contains(page, "Acompte du gîte") || !strings.Contains(page, "Reste 900,00") {
		t.Fatalf("dépense :\n%s", page)
	}
	// La liste montre le dépensé et le budget.
	if _, liste := marie.Get("/projets"); !strings.Contains(liste, "300,00") || !strings.Contains(liste, "1 200,00") && !strings.Contains(liste, "1\u202f200,00") {
		t.Fatalf("budget absent de la liste :\n%s", liste)
	}
	// Les montants sont cachés aux enfants (le budget leur est fermé) ; s'ils
	// modifient le projet ou une dépense, rien n'est effacé.
	if _, page := lea.Get("/projets/" + id); strings.Contains(page, "300,00") || strings.Contains(page, "Budget") || !strings.Contains(page, "Acompte du gîte") {
		t.Fatalf("montants visibles par un enfant :\n%s", page)
	}
	if _, liste := lea.Get("/projets"); strings.Contains(liste, "300,00") {
		t.Fatal("dépensé visible dans la liste pour un enfant")
	}
	ligne := essai.Trouver(t, page, `action="/suivi/carnet/(\d+)"`)
	lea.Post("/suivi/carnet/"+ligne, map[string]string{"libelle": "Acompte", "jour": time.Now().Format("2006-01-02")})
	if _, page := marie.Get("/projets/" + id); !strings.Contains(page, "Reste 900,00") || !strings.Contains(page, "Acompte") {
		t.Fatalf("montant effacé par la correction d'un enfant :\n%s", page)
	}
	// Pas d'échéances pour les projets.
	if strings.Contains(page, "Ajouter une échéance") {
		t.Fatal("bloc échéances affiché")
	}
	if code, _ := marie.Post("/suivi/projets/"+id+"/echeances", map[string]string{"libelle": "X", "jour": demain}); code != http.StatusNotFound {
		t.Fatalf("échéance de projet acceptée : %d", code)
	}

	// Terminer : le projet passe dans « Terminés », les rappels disparaissent.
	marie.Post("/projets/"+id+"/terminer", nil)
	if _, page := marie.Get("/projets"); !strings.Contains(page, "Terminés (1)") {
		t.Fatalf("terminés :\n%s", page)
	}
	if _, page := marie.Get("/"); strings.Contains(page, "Vacances en Bretagne") {
		t.Fatal("rappel d'un projet terminé")
	}

	// Suppression : parent seulement.
	if code, _ := lea.Post("/projets/"+id+"/supprimer", nil); code != http.StatusForbidden {
		t.Fatalf("suppression enfant : %d", code)
	}
	if code, _ := marie.Post("/projets/"+id+"/supprimer", nil); code != 200 {
		t.Fatalf("suppression : %d", code)
	}
	if code, _ := marie.Get("/projets/" + id); code != http.StatusNotFound {
		t.Fatalf("toujours là : %d", code)
	}
}

// Pièces jointes d'un projet : tous ceux qui le voient ; pas un projet privé
// d'un autre.
func TestJointsProjet(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	_, page := marie.Post("/projets", map[string]string{"nom": "Cuisine", "emoji": "🏠"})
	id := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	_, page = marie.Post("/projets", map[string]string{"nom": "Surprise", "emoji": "🎉", "prive": "1"})
	prive := essai.Trouver(t, page, `action="/projets/(\d+)/etapes"`)
	devis := essai.Fichier{Champ: "fichier", Nom: "devis.pdf", Contenu: []byte("%PDF-1.5\ndevis")}
	if code, _ := lea.PostFichiers("/joints/projets/"+id, map[string]string{"retour": "/projets/" + id}, devis); code != 200 {
		t.Fatalf("envoi par Léa : %d", code)
	}
	if _, page = marie.Get("/projets/" + id); !strings.Contains(page, "devis.pdf") || !strings.Contains(page, "📎 Pièces jointes") {
		t.Fatal("pièce absente de la fiche")
	}
	if code, _ := lea.PostFichiers("/joints/projets/"+prive, nil, devis); code != http.StatusForbidden {
		t.Fatalf("pièce ajoutée au projet privé d'un autre : %d", code)
	}
}

// Un projet créé avec une pièce jointe : la pièce est sur sa fiche.
func TestJointsCreationProjet(t *testing.T) {
	_, srv := essai.NouvelleApp(t, brancher)
	marie := essai.Famille(t, srv)
	if _, p := marie.Get("/projets/nouveau"); !strings.Contains(p, "data-joints-creation") {
		t.Fatal("champ « Pièces jointes » absent de la création")
	}
	code, p := marie.PostFichiers("/projets", map[string]string{"nom": "Cuisine", "emoji": "🍳"},
		essai.Fichier{Champ: "fichier", Nom: "devis.pdf", Contenu: []byte("%PDF-1.4\ndevis")})
	if code != 200 || !strings.Contains(p, "1 pièce jointe 📎") || !strings.Contains(p, "devis.pdf") {
		t.Fatalf("création avec fichier : %d\n%s", code, p)
	}
}
