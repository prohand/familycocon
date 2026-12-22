// SPDX-License-Identifier: GPL-3.0-or-later

package inventaire

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"familycocon/internal/donnees"
	"familycocon/internal/essai"
	"familycocon/internal/photo"
)

func TestInventaire(t *testing.T) {
	a, srv := essai.NouvelleApp(t, Brancher)
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx := t.Context()
	marie.Get("/inventaire/nouveau")
	for _, u := range []string{"/inventaire", "/inventaire/imprimer", "/inventaire/nouveau"} {
		if code, _ := lea.Get(u); code == http.StatusOK {
			t.Errorf("%s ouvert à un enfant", u)
		}
	}
	for nom, x := range map[string]map[string]string{
		"sans nom": {"piece": "Salon"}, "sans pièce": {"nom": "Télé"}, "prix": {"nom": "Télé", "piece": "Salon", "valeur": "cher"}, "date": {"nom": "Télé", "piece": "Salon", "achat": "2999-01-01"},
	} {
		if code, _ := marie.Post("/inventaire", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	marie.Post("/inventaire", map[string]string{"nom": "Télé", "piece": "Salon", "valeur": "499,90", "serie": "SN-42", "achat": "2025-11-02"})
	if _, p := marie.Post("/inventaire", map[string]string{"nom": "Lampe", "piece": "salon", "valeur": "100", "suite": "autre"}); !strings.Contains(p, `value="salon"`) {
		t.Error("« Et un autre » oublie la pièce")
	}
	marie.Post("/inventaire", map[string]string{"nom": "Vélo", "piece": "Garage"})
	_, p := marie.Get("/inventaire")
	if !strings.Contains(p, "599,90") || strings.Count(p, "📍") != 2 || !strings.Contains(p, "3 sans photo, 1 sans prix") {
		t.Error("liste ou total")
	}
	if _, p := marie.Get("/inventaire/imprimer"); !strings.Contains(p, "SN-42") {
		t.Error("page à imprimer")
	}
	if l, _ := lea.Get("/inventaire/1"); l == http.StatusOK {
		t.Error("fiche ouverte à un enfant")
	}

	// Photo : rangée, remplacée, puis effacée avec l'objet.
	m := &Module{a: a}
	fichier := func() string {
		x, _ := a.Q.InventaireParID(ctx, donnees.InventaireParIDParams{ID: 1, FamilleID: 1})
		if x.Photo == "" {
			return ""
		}
		return photo.Chemin(a.DossierPieces(), 1, x.Photo)
	}
	poser := func() {
		t.Helper()
		var b bytes.Buffer
		_ = jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil)
		j, err := photo.PreparerCote(b.Bytes(), photoCote)
		if err != nil {
			t.Fatal(err)
		}
		nom, err := photo.Ranger(a.DossierPieces(), 1, j)
		if err != nil {
			t.Fatal(err)
		}
		x, _ := a.Q.InventaireParID(ctx, donnees.InventaireParIDParams{ID: 1, FamilleID: 1})
		if err := m.changerPhoto(ctx, x, nom); err != nil {
			t.Fatal(err)
		}
	}
	poser()
	premiere := fichier()
	poser()
	seconde := fichier()
	if _, err := os.Stat(premiere); err == nil || premiere == seconde {
		t.Error("ancienne photo gardée")
	}
	if code, _ := marie.Get("/inventaire/1/photo"); code != http.StatusOK {
		t.Errorf("photo : %d", code)
	}
	if code, _ := lea.Get("/inventaire/1/photo"); code == http.StatusOK {
		t.Error("photo ouverte à un enfant")
	}
	connus, _ := a.Q.FichiersConnus(ctx)
	trouve := false
	for _, f := range connus {
		trouve = trouve || f.Fichier == filepath.Base(seconde)
	}
	if !trouve {
		t.Error("le ménage des fichiers ne connaît pas cette photo : elle serait effacée")
	}
	marie.Post("/inventaire/1/supprimer", nil)
	if _, err := os.Stat(seconde); err == nil {
		t.Error("photo gardée après la suppression")
	}

	// Reprendre un achat sous garantie, une seule fois.
	g, err := a.Q.CreerGarantie(ctx, donnees.CreerGarantieParams{FamilleID: 1, Nom: "Lave-linge", Marque: "X", Prix: 40000, Achat: "2026-01-05"})
	if err != nil {
		t.Fatal(err)
	}
	marie.Post("/inventaire/reprendre", map[string]string{"g_1": "1", "piece_1": "Buanderie"})
	if l, _ := a.Q.GarantiesSansInventaire(ctx, 1); len(l) != 0 {
		t.Errorf("achat %d pas repris", g.ID)
	}
	if code, _ := marie.Post("/inventaire/reprendre", map[string]string{"g_1": "1"}); code != 400 {
		t.Errorf("repris deux fois : %d", code)
	}
}
