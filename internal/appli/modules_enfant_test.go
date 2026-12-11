// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"familycocon/internal/donnees"
)

// Un parent cache des modules à un enfant : tuiles, pages et notifications
// disparaissent pour lui seul ; le parent voit toujours tout.
func TestModulesCachesEnfant(t *testing.T) {
	a, _, marie := familleTest(t)
	// Une page du module Notes (les modules ne sont pas branchés ici).
	a.Route("GET /essai-notes", "notes", Membre, func(w http.ResponseWriter, r *http.Request, c *Contexte) {
		_, _ = w.Write([]byte("page des notes"))
	})
	marie.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	_, page := marie.get("/famille")
	if !strings.Contains(page, "Ce que Léa voit") || !strings.Contains(page, `name="module_notes"`) {
		t.Fatal("choix des modules de l'enfant absent de la page Famille")
	}
	id := regexp.MustCompile(`/famille/membres/(\d+)/modules`).FindStringSubmatch(page)[1]

	// Un parent n'a pas ce choix (il voit toujours tout).
	if code, _ := marie.post("/famille/membres/1/modules", map[string]string{}); code != http.StatusNotFound {
		t.Fatalf("modules d'un parent : %d", code)
	}
	// Léa ne garde que Courses et Agenda.
	if code, page := marie.post("/famille/membres/"+id+"/modules", map[string]string{"module_courses": "1", "module_agenda": "1"}); code != 200 || !strings.Contains(page, "Modules de Léa enregistrés") {
		t.Fatalf("enregistrement : %d", code)
	}
	lea, err := a.Q.MembreParID(t.Context(), donneesMembre(2))
	if err != nil {
		t.Fatal(err)
	}
	caches := ModulesCaches(lea)
	if !caches["notes"] || !caches["enfants"] || caches["courses"] || caches["agenda"] || caches["budget"] {
		t.Fatalf("modules cachés : %q", lea.ModulesCaches)
	}

	// Notes désactivé pour la famille puis réactivé : toujours caché à Léa.
	var actifs = map[string]string{}
	for _, m := range Catalogue {
		if m.Cle != "notes" {
			actifs["module_"+m.Cle] = "1"
		}
	}
	marie.get("/famille")
	marie.post("/famille/modules", actifs)
	marie.post("/famille/membres/"+id+"/modules", map[string]string{"module_courses": "1", "module_agenda": "1"})
	actifs["module_notes"] = "1"
	marie.post("/famille/modules", actifs)
	lea, _ = a.Q.MembreParID(t.Context(), donneesMembre(2))
	if !ModulesCaches(lea)["notes"] {
		t.Fatalf("choix perdu : %q", lea.ModulesCaches)
	}

	// Le parent voit toujours Notes.
	if code, body := marie.get("/essai-notes"); code != 200 || body != "page des notes" {
		t.Fatalf("parent : %d", code)
	}
	// Léa se connecte sur l'appareil de confiance.
	marie.get("/moi")
	marie.post("/deconnexion", nil)
	marie.get("/connexion")
	if code, page := marie.post("/connexion/enfant/"+id, map[string]string{"pin": "1234"}); code != 200 || !strings.Contains(page, "Bonjour Léa") {
		t.Fatalf("connexion de Léa : %d", code)
	}
	_, page = marie.get("/")
	if strings.Contains(page, `class="tuile notes"`) || !strings.Contains(page, `class="tuile courses"`) {
		t.Fatal("tuiles de Léa fausses")
	}
	if code, page := marie.get("/essai-notes"); code != http.StatusNotFound || !strings.Contains(page, "pas ouvert pour toi") {
		t.Fatalf("page cachée ouverte à Léa : %d", code)
	}
	// Léa ne peut pas changer ses modules.
	if code, _ := marie.post("/famille/membres/"+id+"/modules", map[string]string{"module_notes": "1"}); code != http.StatusForbidden {
		t.Fatalf("un enfant change ses modules : %d", code)
	}
}

// Temps réel : pas de notification à l'écran d'un enfant pour un module
// qui lui est caché ; sa page se met quand même à jour.
func TestDirectModuleCache(t *testing.T) {
	d := nouveauDirect()
	enfant, parent := d.abonner(1, 10, map[string]bool{"notes": true}), d.abonner(1, 20, nil)
	d.Publier(1, Message{Module: "notes", Texte: "Marie a écrit une note"})
	if m := string(<-enfant); strings.Contains(m, "Marie a écrit") || !strings.Contains(m, `"module":"notes"`) {
		t.Fatalf("enfant : %s", m)
	}
	if m := string(<-parent); !strings.Contains(m, "Marie a écrit") {
		t.Fatalf("parent : %s", m)
	}
}

// Rappel du matin : sans les lignes des modules cachés.
func TestSansCaches(t *testing.T) {
	ech := []Echeance{{Module: "anniversaires"}, {Module: "animaux"}}
	e, l := sansCaches(ech, []string{"a", "b"}, map[string]bool{"animaux": true})
	if len(e) != 1 || len(l) != 1 || l[0] != "a" {
		t.Fatalf("%v %v", e, l)
	}
	if e, _ := sansCaches(ech, []string{"a", "b"}, nil); len(e) != 2 {
		t.Fatal("rien de caché : tout reste")
	}
}

func donneesMembre(id int64) donnees.MembreParIDParams {
	return donnees.MembreParIDParams{ID: id, FamilleID: 1}
}

// Rappel « juste avant » de l'agenda (module « rappels ») : pas envoyé à un
// enfant à qui l'agenda est caché.
func TestCacheOrigine(t *testing.T) {
	if !cache("notes,agenda", "rappels", "agenda") {
		t.Fatal("rappel de l'agenda envoyé à un enfant qui ne voit pas l'agenda")
	}
	if cache("notes", "rappels", "agenda") || cache("", "rappels", "") {
		t.Fatal("rappel retenu sans raison")
	}
	if !cache("taches", "taches", "") {
		t.Fatal("module caché non retenu")
	}
}
