// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"net/http"
	"strings"
	"testing"
)

// abonnerTest : un appareil abonné aux notifications, écrit directement en base.
func abonnerTest(t *testing.T, a *App, membre int64, adresse string) {
	t.Helper()
	if _, err := a.DB.Exec("INSERT INTO abonnements_push (membre_id, adresse, p256dh, auth, cree_le) VALUES (?, ?, x'01', x'02', 1)", membre, adresse); err != nil {
		t.Fatal(err)
	}
}

// abonnes : les adresses encore abonnées, dans l'ordre.
func abonnes(t *testing.T, a *App) string {
	t.Helper()
	var s string
	if err := a.DB.QueryRow("SELECT coalesce(group_concat(adresse, ' '), '') FROM (SELECT adresse FROM abonnements_push ORDER BY adresse)").Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Mot de passe changé : les autres appareils (dont le téléphone perdu) ne
// reçoivent plus de notifications ; celui-ci et les autres membres, si.
func TestMotDePasseChangeCoupeNotifications(t *testing.T) {
	a, _, marie := familleTest(t)
	marie.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	moi, lea := membreID(t, a, "marie"), int64(2)
	abonnerTest(t, a, moi, "https://push.example/ici")
	abonnerTest(t, a, moi, "https://push.example/perdu")
	abonnerTest(t, a, lea, "https://push.example/tablette")
	_, page := marie.get("/moi")
	if !strings.Contains(page, `name="appareil"`) {
		t.Error("formulaire : l'appareil n'est pas dit")
	}
	changer := func(actuel, nouveau, appareil string) string {
		t.Helper()
		code, page := marie.post("/moi/mdp", map[string]string{"actuel": actuel, "nouveau": nouveau, "nouveau2": nouveau, "appareil": appareil})
		if code != http.StatusOK || !strings.Contains(page, "Mot de passe changé") {
			t.Fatalf("mot de passe : %d", code)
		}
		return page
	}
	page = changer("un grand nid douillet", "un petit nid tranquille", "https://push.example/ici")
	if s := abonnes(t, a); s != "https://push.example/ici https://push.example/tablette" {
		t.Errorf("abonnés : %q", s)
	}
	if !strings.Contains(page, "notifications") {
		t.Error("le message ne parle pas des notifications")
	}
	// Appareil inconnu (sans JavaScript) : aucun n'est gardé.
	changer("un petit nid tranquille", "un grand nid douillet", "")
	if s := abonnes(t, a); s != "https://push.example/tablette" {
		t.Errorf("abonnés : %q", s)
	}
}

// Nouveau code PIN : les appareils de l'enfant ne reçoivent plus rien.
func TestNouveauPinCoupeNotifications(t *testing.T) {
	a, _, marie := familleTest(t)
	marie.post("/famille/enfants", map[string]string{"prenom": "Léa", "pin": "1234"})
	abonnerTest(t, a, membreID(t, a, "marie"), "https://push.example/marie")
	abonnerTest(t, a, 2, "https://push.example/perdu")
	marie.get("/famille")
	_, page := marie.post("/famille/membres/2/pin", map[string]string{"pin": "4321"})
	if !strings.Contains(page, "Nouveau code de Léa") || !strings.Contains(page, "sans notifications") {
		t.Error("message")
	}
	if s := abonnes(t, a); s != "https://push.example/marie" {
		t.Errorf("abonnés : %q", s)
	}
}

// Passkey déjà supprimée (page ouverte sur deux appareils) : on le dit.
func TestPasskeyDejaSupprimee(t *testing.T) {
	a, _, marie := familleTest(t)
	if _, err := a.DB.Exec("INSERT INTO passkeys (id, membre_id, identifiant, cle_publique, algorithme, domaine, nom, cree_le) VALUES (1, 1, x'01', x'02', -7, 'localhost', 'Téléphone', 1)"); err != nil {
		t.Fatal(err)
	}
	marie.get("/moi/securite")
	for _, attendu := range []string{"Passkey supprimée", "déjà supprimée"} {
		if _, page := marie.post("/moi/securite/passkeys/1/supprimer", map[string]string{"mdp": "un grand nid douillet"}); !strings.Contains(page, attendu) {
			t.Errorf("« %s » attendu", attendu)
		}
	}
}
