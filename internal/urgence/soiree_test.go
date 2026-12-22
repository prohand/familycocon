// SPDX-License-Identifier: GPL-3.0-or-later

package urgence

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"familycocon/internal/agenda"
	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"familycocon/internal/medicaments"
	"familycocon/internal/menus"
	"familycocon/internal/wifi"
)

// Le lien de la baby-sitter : lu sans compte, ne montre que ce que le parent
// a choisi, s'arrête à l'heure, quand il est coupé ou quand le parent part.
func TestLienBabySitter(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		Brancher(a)
		agenda.Brancher(a)
		menus.Brancher(a)
		medicaments.Brancher(a)
		wifi.Brancher(a)
	})
	marie := essai.Famille(t, srv)
	lea := essai.Enfant(t, srv, marie, "Léa")
	ctx := t.Context()
	f, _ := a.Q.FamilleParID(ctx, 1)
	lieu, _ := time.LoadLocation(f.Fuseau)
	auj := time.Now().In(lieu)
	jour, demain := auj.Format("2006-01-02"), auj.AddDate(0, 0, 1).Format("2006-01-02")

	marie.Get("/urgence/modifier")
	marie.Post("/urgence", map[string]string{"adresse": "3 rue des Lilas", "joindre": "Maman : 06 11 22 33 44", "sante_2": "Asthme léger"})
	marie.Post("/wifi", map[string]string{"nom": "Invites", "cle": "motdepasse-essai"})
	journee := func(titre, membre string) {
		x := map[string]string{"titre": titre, "journee": "1", "date": jour, "date_fin": jour}
		if membre != "" {
			x["membre_"+membre] = "1"
		}
		if code, _ := marie.Post("/agenda", x); code != 200 {
			t.Fatalf("événement %s : %d", titre, code)
		}
	}
	journee("Kermesse", "2")
	journee("Coloscopie", "1")
	for _, q := range []string{
		"INSERT INTO repas (famille_id, jour, moment, nom, ingredients, cree_le) VALUES (1, '" + jour + "', 'soir', 'Gratin', '', 0), (1, '" + demain + "', 'midi', 'Soupe', '', 0)",
		"INSERT INTO medicaments (famille_id, membre_id, nom, dose, heures, tous_les, du, au, stock, note, rappele, cree_le) VALUES (1, 2, 'Sirop', '1 dose', '23:59', 1, '" + jour + "', '', -1, '', '', 0), (1, 1, 'Pilule', '', '23:59', 1, '" + jour + "', '', -1, '', '', 0)",
	} {
		if _, err := a.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}

	// Réservé aux parents ; champs vérifiés.
	if code, _ := lea.Get("/urgence/soiree"); code != http.StatusForbidden {
		t.Errorf("Léa ouvre la page des liens : %d", code)
	}
	lea.Get("/urgence")
	if code, _ := lea.Post("/urgence/soiree", map[string]string{"nom": "Zoé", "duree": "12"}); code != http.StatusForbidden {
		t.Errorf("Léa crée un lien : %d", code)
	}
	marie.Get("/urgence/soiree")
	for nom, x := range map[string]map[string]string{"sans nom": {"duree": "12"}, "durée": {"nom": "Zoé", "duree": "9000"}, "consignes": {"nom": "Zoé", "duree": "12", "consignes": strings.Repeat("a", soirConsignes+1)}} {
		if code, _ := marie.Post("/urgence/soiree", x); code != 400 {
			t.Errorf("%s accepté : %d", nom, code)
		}
	}
	creer := func(x map[string]string) string {
		t.Helper()
		code, p := marie.Post("/urgence/soiree", x)
		if code != 200 {
			t.Fatalf("création : %d", code)
		}
		return "/soiree/" + essai.Trouver(t, p, `/soiree/([A-Za-z0-9_-]{43})"`)
	}
	tout := creer(map[string]string{"nom": "Zoé", "duree": "24", "consignes": "Au lit à 20 h <script>x</script>", "wifi": "1", "programme": "1", "medicaments": "1"})
	peu := creer(map[string]string{"nom": "Tom", "duree": "12"})
	// Montré une seule fois, jamais gardé en clair.
	if _, p := marie.Get("/urgence/soiree"); strings.Contains(p, tout[8:]) || !strings.Contains(p, "pas encore ouvert") {
		t.Error("le lien est montré deux fois")
	}
	inconnu := essai.NouveauNavigateur(t, srv)
	code, p := inconnu.Get(tout)
	if code != 200 {
		t.Fatalf("page : %d", code)
	}
	for _, x := range []string{"Bonjour Zoé", "Au lit à 20 h &lt;script&gt;", "Kermesse (Léa)", "Gratin", "Sirop", "motdepasse-essai", "3 rue des Lilas", "Asthme léger", `href="tel:112"`} {
		if !strings.Contains(p, x) {
			t.Errorf("il manque %q", x)
		}
	}
	// Rien des parents, aucun formulaire, aucun lien vers l'appli.
	for _, x := range []string{"Coloscopie", "Pilule", "<form", `href="/urgence`, `href="/moi"`, "data-membre"} {
		if strings.Contains(p, x) {
			t.Errorf("de trop : %q", x)
		}
	}
	if _, p := inconnu.Get(peu); strings.Contains(p, "motdepasse-essai") || strings.Contains(p, "Kermesse") || strings.Contains(p, "Gratin") || strings.Contains(p, "Sirop") || !strings.Contains(p, "3 rue des Lilas") {
		t.Error("montre plus que ce qui est choisi")
	}
	// Le lien n'ouvre rien d'autre.
	if _, p := inconnu.Get("/urgence"); strings.Contains(p, "3 rue des Lilas") {
		t.Error("le lien ouvre une session")
	}
	if _, p := marie.Get("/urgence/soiree"); !strings.Contains(p, "ouvert aujourd") {
		t.Error("ouverture notée")
	}
	rep, err := srv.Client().Get(srv.URL + peu)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if h := rep.Header; h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(h.Get("X-Robots-Tag"), "noindex") {
		t.Errorf("en-têtes : %v", h)
	}
	// Prise cochée : « déjà donné ».
	if _, err := a.DB.Exec("INSERT INTO medicaments_prises (medicament_id, jour, heure, par, pris_le) VALUES (1, '" + jour + "', '23:59', 1, 0)"); err != nil {
		t.Fatal(err)
	}
	if _, p := inconnu.Get(tout); !strings.Contains(p, "déjà donné") {
		t.Error("prise déjà donnée")
	}
	// Mauvais jetons, lien coupé, expiré, parent parti.
	perdu := func(nom, chemin string) {
		t.Helper()
		if code, p := inconnu.Get(chemin); code != 404 || strings.Contains(p, "Lilas") || !strings.Contains(p, "112") {
			t.Errorf("%s : %d", nom, code)
		}
	}
	perdu("jeton court", "/soiree/abc")
	perdu("jeton faux", "/soiree/"+strings.Repeat("A", 43))
	marie.Post("/urgence/soiree/2/couper", nil)
	perdu("coupé", peu)
	if _, err := a.DB.Exec("UPDATE soirees SET expire_le = ? WHERE id = 1", time.Now().Unix()-1); err != nil {
		t.Fatal(err)
	}
	perdu("expiré", tout)
	encore := creer(map[string]string{"nom": "Zoé", "duree": "12"})
	if _, err := a.DB.Exec("UPDATE membres SET role = 'enfant' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	perdu("plus parent", encore)
}
