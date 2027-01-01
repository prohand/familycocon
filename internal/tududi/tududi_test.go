// SPDX-License-Identifier: GPL-3.0-or-later

package tududi

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/essai"
	"familycocon/internal/habitudes"
	"familycocon/internal/notes"
	"familycocon/internal/projets"
	"familycocon/internal/repetition"
	"familycocon/internal/suivi"
	"familycocon/internal/taches"
)

type obj = map[string]any

// iso : comme Tududi écrit ses dates.
func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// finDuJour : l'échéance sans heure d'un jour, à l'heure de Paris.
func finDuJour(t *testing.T, jours int) (string, string) {
	t.Helper()
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	j := essai.Maintenant().In(paris).AddDate(0, 0, jours)
	return iso(time.Date(j.Year(), j.Month(), j.Day(), 23, 59, 59, 999e6, paris)), repetition.CleJour(j)
}

var pdf = []byte("%PDF-1.4\nessai\n%%EOF\n")

// exemple : une sauvegarde comme celles de Tududi 2.2 (format 2), et la date
// attendue de sa tâche « Appeler le plombier ».
func exemple(t *testing.T) (obj, string) {
	pour, jour := finDuJour(t, 3)
	hier := iso(time.Now().AddDate(0, 0, -1))
	return obj{
		"version": "2.2.1", "format": 2, "exported_at": hier,
		"user": obj{"uid": "u1", "timezone": "Europe/Paris", "telegram_bot_token": "JETON-SECRET",
			"avatar_image_data": obj{"filename": "a.png", "data": "AAAA"}},
		"data": obj{
			"areas": []any{obj{"id": 1, "uid": "a1", "name": "Maison", "description": nil}},
			"goals": []any{obj{"id": 1, "uid": "g1", "title": "Apprendre le piano", "why": "Pour le plaisir", "status": "active", "horizon": "year", "target_date": "2027-12-31", "area_uid": nil}},
			"tags":  []any{obj{"id": 1, "uid": "e1", "name": "urgent"}},
			"projects": []any{
				obj{"id": 7, "uid": "p1", "name": "Salle de bain", "description": "Refaire *tout*", "status": "in_progress", "area_uid": "a1", "tag_uids": []string{"e1"}, "created_at": hier, "attachments": []any{}},
				obj{"id": 8, "uid": "p2", "name": "Vieux projet", "status": "done", "completed_at": hier, "created_at": hier},
			},
			"tasks": []any{
				obj{"id": 3, "uid": "t1s", "name": "Trouver le numéro", "status": 2, "parent_task_uid": "t1", "parent_task_id": 2, "order": 1},
				obj{"id": 2, "uid": "t1", "name": "Appeler le plombier", "note": "Voir `a<b>` et *vite*", "due_date": pour, "due_has_time": false, "priority": 2, "status": 1,
					"project_uid": "p1", "project_id": 7, "tag_uids": []string{"e1"}, "estimated_minutes": 15, "created_at": hier,
					"attachments": []any{
						obj{"uid": "f1", "original_filename": "devis.pdf", "mime_type": "application/pdf", "data": base64.StdEncoding.EncodeToString(pdf)},
						obj{"uid": "f2", "original_filename": "film.mp4", "data": "AAAA"}}},
				obj{"id": 4, "uid": "t1t", "name": "Préparer les photos", "status": 0, "parent_task_uid": "t1", "parent_task_id": 2, "order": 2},
				obj{"id": 5, "uid": "t2", "name": "Sortir le chien", "status": 0, "recurrence_type": "daily", "recurrence_interval": 1},
				obj{"id": 6, "uid": "t3", "name": "Payer la facture", "status": 2, "completed_at": hier, "project_uid": "p2"},
				obj{"id": 9, "uid": "h1", "name": "Lire", "status": 0, "habit_mode": true, "habit_target_count": 1, "habit_frequency_period": "daily",
					"created_at": iso(time.Now().AddDate(0, 0, -5)), "completions": []any{obj{"completed_at": hier, "skipped": false}}},
			},
			"notes":       []any{obj{"id": 1, "uid": "n1", "title": "Recette", "content": "# Gâteau\n- farine", "project_uid": nil, "created_at": hier, "updated_at": hier}},
			"inbox_items": []any{obj{"id": 1, "uid": "i1", "content": "Idée cadeau", "status": "added"}, obj{"id": 2, "uid": "i2", "content": "Déjà traité", "status": "processed"}},
			"comments":    []any{obj{"uid": "c1", "task_uid": "t1", "body": "Il rappelle demain", "created_at": hier}},
			"views":       []any{obj{"uid": "v1", "name": "Ma vue"}},
			"people":      []any{},
		},
		"instance": obj{"accounts": []any{obj{"account": obj{"password_digest": "EMPREINTE-SECRETE"}}}},
	}, jour
}

func compresser(t *testing.T, x any) []byte {
	t.Helper()
	b, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	// Dans l'ordre de Tududi (json.Marshal range par ordre alphabétique).
	if o, ok := x.(obj); ok {
		var z bytes.Buffer
		z.WriteByte('{')
		for _, cle := range []string{"version", "format", "exported_at", "user", "data", "instance"} {
			if v, ok := o[cle]; ok {
				if z.Len() > 1 {
					z.WriteByte(',')
				}
				y, _ := json.Marshal(v)
				fmt.Fprintf(&z, "%q:%s", cle, y)
			}
		}
		z.WriteByte('}')
		b = z.Bytes()
	}
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	_, _ = z.Write(b)
	_ = z.Close()
	return out.Bytes()
}

func lireOctets(t *testing.T, b []byte) (*sauvegarde, error) {
	t.Helper()
	d := t.TempDir()
	f := filepath.Join(d, "sauvegarde")
	if err := os.WriteFile(f, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return lire(f, d)
}

func envoyer(t *testing.T, srv string, n *essai.Navigateur, b []byte) (int, string, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", srv+"/moi/tududi", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("HX-Request", "true")
	req.Header.Set("X-Jeton", n.Jeton)
	rep, err := n.C.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = rep.Body.Close()
	return rep.StatusCode, rep.Header.Get("HX-Location"), rep.Header.Get("HX-Trigger")
}

func TestReprise(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		taches.Brancher(a)
		habitudes.Brancher(a)
		notes.Brancher(a)
		projets.Brancher(a, suivi.Brancher(a))
		Brancher(a)
	})
	marie := essai.Famille(t, srv)
	paul := essai.Parent(t, srv, marie, "Paul")
	lea := essai.Enfant(t, srv, marie, "Léa")
	x, jour := exemple(t)
	fichier := compresser(t, x)

	if code, _ := lea.Get("/moi/tududi"); code != 403 {
		t.Errorf("page vue par un enfant : %d", code)
	}
	if code, _, _ := envoyer(t, srv.URL, lea, fichier); code != 403 {
		t.Errorf("reprise par un enfant : %d", code)
	}
	if code, _, _ := envoyer(t, srv.URL, marie, []byte("pas une sauvegarde")); code != 400 {
		t.Errorf("fichier quelconque : %d", code)
	}
	code, vers, msg := envoyer(t, srv.URL, marie, fichier)
	if code >= 300 || !strings.Contains(vers, "/notes/") {
		t.Fatalf("reprise : %d, %q, %s", code, vers, msg)
	}

	// La tâche, avec tout ce qui allait avec.
	var id int64
	var titre, date, desc, etat, etatCle, cat string
	var privee, important, perso int64
	err := a.DB.QueryRow(`SELECT t.id, t.titre, t.date_rappel, t.description, t.etat, t.etat_cle, t.privee, t.important, k.nom, k.perso_de
		FROM taches t JOIN categories_taches k ON k.id = t.categorie_id WHERE t.titre = 'Appeler le plombier'`).
		Scan(&id, &titre, &date, &desc, &etat, &etatCle, &privee, &important, &cat, &perso)
	if err != nil {
		t.Fatal(err)
	}
	if date != jour || etat != "encours" || etatCle != "unique" || privee != 1 || important != 1 || cat != "Salle de bain" || perso == 0 {
		t.Errorf("tâche : date %s (attendu %s), état %s/%s, privée %d, importante %d, catégorie %s (%d)", date, jour, etat, etatCle, privee, important, cat, perso)
	}
	for _, m := range []string{"Voir `a<b>` et _vite_", "Étiquettes : urgent", "Temps estimé : 15 min"} {
		if !strings.Contains(desc, m) {
			t.Errorf("description sans %q : %s", m, desc)
		}
	}
	compter := func(quoi, sql string, attendu int, args ...any) {
		t.Helper()
		var n int
		if err := a.DB.QueryRow(sql, args...).Scan(&n); err != nil {
			t.Fatalf("%s : %v", quoi, err)
		}
		if n != attendu {
			t.Errorf("%s : %d, attendu %d", quoi, n, attendu)
		}
	}
	verifier := func() {
		t.Helper()
		compter("tâches", "SELECT count(*) FROM taches", 3)
		compter("sous-tâches", "SELECT count(*) FROM taches_etapes WHERE tache_id = ?", 2, id)
		compter("sous-tâche faite", "SELECT count(*) FROM taches_etapes WHERE cochee = 'unique' AND texte = 'Trouver le numéro' AND rang = 0", 1)
		compter("commentaires", "SELECT count(*) FROM taches_commentaires WHERE texte = 'Il rappelle demain'", 1)
		compter("chaque jour", "SELECT count(*) FROM taches WHERE titre = 'Sortir le chien' AND repetition = 'jour'", 1)
		compter("projets privés", "SELECT count(*) FROM projets WHERE perso_de > 0", 2)
		compter("projet fini", "SELECT count(*) FROM projets WHERE termine_le > 0 AND nom = 'Vieux projet'", 1)
		compter("habitude", "SELECT count(*) FROM habitudes h JOIN habitudes_jours j ON j.habitude_id = h.id WHERE h.nom = 'Lire'", 1)
		compter("à trier", "SELECT count(*) FROM taches t JOIN categories_taches k ON k.id = t.categorie_id WHERE k.nom = 'À trier'", 1)
		compter("tâche finie", "SELECT count(*) FROM notes WHERE titre = 'Tududi : tâches finies' AND texte LIKE '%Payer la facture (Vieux projet)%'", 1)
		compter("objectifs", "SELECT count(*) FROM notes WHERE titre = 'Objectifs (Tududi)' AND texte LIKE '%Apprendre le piano%'", 1)
		compter("notes pas privées", "SELECT count(*) FROM notes WHERE privee = 0", 0)
		compter("tâches pas privées", "SELECT count(*) FROM taches WHERE privee = 0", 0)
		compter("pièce jointe", "SELECT count(*) FROM pieces_jointes WHERE nom = 'devis.pdf' AND module = 'taches' AND objet_id = ? AND taille = ?", 1, id, len(pdf))
		compter("secrets", "SELECT count(*) FROM notes WHERE texte LIKE '%SECRET%'", 0)
	}
	verifier()

	// Le bilan dit ce qui manque.
	note := vers[strings.Index(vers, "/notes/"):]
	note = strings.TrimRight(strings.SplitN(note, `"`, 2)[0], "}")
	_, page := marie.Get(note)
	for _, m := range []string{"Reprise de Tududi", "film.mp4", "1 vue enregistrée"} {
		if !strings.Contains(page, m) {
			t.Errorf("bilan sans %q", m)
		}
	}
	// Personne d'autre ne voit rien.
	for _, adresse := range []string{"/taches", "/projets", "/notes", "/taches/categories", "/habitudes"} {
		for qui, n := range map[string]*essai.Navigateur{"Paul": paul, "Léa": lea} {
			_, page := n.Get(adresse)
			for _, m := range []string{"plombier", "Salle de bain", "Recette", "À trier", "Tududi", "Sortir le chien"} {
				if strings.Contains(page, m) {
					t.Errorf("%s voit %q dans %s", qui, m, adresse)
				}
			}
		}
	}
	// La page du projet montre ses tâches.
	liees := `SELECT count(*) FROM taches t JOIN projets p ON p.id = t.projet_id WHERE t.titre = 'Appeler le plombier' AND p.nom = 'Salle de bain'`
	compter("tâche liée au projet", liees, 1)
	compter("tâches liées", "SELECT count(*) FROM taches WHERE projet_id IS NOT NULL", 1)
	_, page = marie.Get("/projets/" + essai.Trouver(t, func() string { _, p := marie.Get("/projets"); return p }(), `href="/projets/(\d+)"[^§]*?Salle de bain`))
	if !strings.Contains(page, "Appeler le plombier") {
		t.Error("tâche absente de la page du projet")
	}
	// Reprise faite avec la version d'avant (pas de lien) : la migration le
	// retrouve par le nom de la catégorie, même coupé.
	migration, err := os.ReadFile("../base/migrations/0093_taches_projet.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, relier, _ := strings.Cut(string(migration), "UPDATE taches")
	for _, noms := range [][2]string{{"Salle de bain", "Salle de bain"}, {"Une très longue salle de bain à refaire", couper("Une très longue salle de bain à refaire", taches.CategorieMax)}} {
		for _, q := range []string{"UPDATE taches SET projet_id = NULL", "UPDATE projets SET nom = '" + noms[0] + "' WHERE termine_le = 0",
			"UPDATE categories_taches SET nom = '" + noms[1] + "' WHERE nom <> 'À trier'", "UPDATE taches" + relier} {
			if _, err := a.DB.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		compter("tâche reliée par la migration", "SELECT count(*) FROM taches t JOIN projets p ON p.id = t.projet_id WHERE t.titre = 'Appeler le plombier' AND p.nom = '"+noms[0]+"'", 1)
		compter("tâches reliées", "SELECT count(*) FROM taches WHERE projet_id IS NOT NULL", 1)
	}
	// Le même fichier : rien en double (un bilan de plus).
	if code, _, msg := envoyer(t, srv.URL, marie, fichier); code >= 300 {
		t.Fatalf("seconde reprise : %d %s", code, msg)
	}
	verifier()
	compter("bilans", "SELECT count(*) FROM notes WHERE titre LIKE 'Reprise de Tududi%'", 2)
	// Rien ne reste sur le disque.
	if l, _ := filepath.Glob(filepath.Join(a.Config.Donnees, "tududi-*")); len(l) > 0 {
		t.Errorf("fichiers provisoires : %v", l)
	}
}

// Trop de tâches : rien n'est écrit, pas même la mémoire de la reprise.
func TestRepriseTropDeTaches(t *testing.T) {
	a, srv := essai.NouvelleApp(t, func(a *appli.App) {
		taches.Brancher(a)
		notes.Brancher(a)
		Brancher(a)
	})
	marie := essai.Famille(t, srv)
	var l []any
	for i := range taches.TachesMax + 1 {
		l = append(l, obj{"uid": fmt.Sprint("t", i), "name": "Tâche", "status": 0})
	}
	code, _, msg := envoyer(t, srv.URL, marie, compresser(t, obj{"format": 2, "data": obj{"tasks": l}}))
	if code != 400 || !strings.Contains(msg, "501") {
		t.Errorf("%d %s", code, msg)
	}
	var n int
	_ = a.DB.QueryRow("SELECT (SELECT count(*) FROM taches) + (SELECT count(*) FROM reprises) + (SELECT count(*) FROM notes)").Scan(&n)
	if n != 0 {
		t.Errorf("%d lignes écrites", n)
	}
}

// Vieille sauvegarde : des numéros au lieu des identifiants, des valeurs
// écrites autrement.
func TestVieuxFormat(t *testing.T) {
	s, err := lireOctets(t, compresser(t, obj{"version": "1.0", "user": obj{}, "data": obj{
		"projects": []any{obj{"id": 7, "uid": "p", "name": "Jardin", "state": "completed"}},
		"tasks": []any{
			obj{"id": 1, "uid": "a", "name": "Tondre", "project_id": 7, "priority": "high", "status": 0, "due_date": "2027-03-10T00:00:00.000Z",
				"recurrence_type": "weekly", "recurrence_weekdays": "[1,4]"},
			obj{"id": 2, "uid": "b", "name": "Vider le bac", "parent_task_id": 1, "status": 0},
			obj{"id": 3, "uid": "c", "name": nil, "status": "x", "attachments": "abîmé"},
		}}}))
	if err != nil {
		t.Fatal(err)
	}
	p := preparer(s, time.Date(2027, 3, 9, 12, 0, 0, 0, time.UTC))
	if len(p.taches) != 2 || len(p.projets) != 1 || p.projets[0].fini == 0 {
		t.Fatalf("%+v", p)
	}
	x := p.taches[0]
	if x.categorie != "Jardin" || !x.important || x.repetition != "jours:1,4" || len(x.etapes) != 1 {
		t.Errorf("%+v", x)
	}
	if p.taches[1].titre != "Sans titre" {
		t.Errorf("titre vide : %q", p.taches[1].titre)
	}
}

// Dans une sauvegarde récente, un numéro sans identifiant désigne quelque
// chose qui n'existe plus : pas de mauvais rapprochement.
func TestNumeroSansIdentifiant(t *testing.T) {
	s, err := lireOctets(t, compresser(t, obj{"format": 2, "data": obj{
		"projects": []any{obj{"id": 7, "uid": "p", "name": "Autre"}},
		"tasks":    []any{obj{"id": 1, "uid": "a", "name": "Seule", "project_id": 7, "project_uid": nil}}}}))
	if err != nil {
		t.Fatal(err)
	}
	if p := preparer(s, time.Now()); p.taches[0].categorie != "" {
		t.Errorf("rangée dans %q", p.taches[0].categorie)
	}
}

func TestRepetitions(t *testing.T) {
	jour := func(s string) time.Time {
		x, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	n := func(v int) nombre { return nombre{float64(v), true} }
	auj := jour("2027-01-01") // un vendredi
	for _, c := range []struct {
		nom     string
		t       tache
		depart  string
		attendu string
		ecart   bool
	}{
		{"aucune", tache{Repetition: "none"}, "2027-01-01", "", false},
		{"chaque jour", tache{Repetition: "daily"}, "2026-12-30", "jour", false},
		{"chaque jour, plus tard", tache{Repetition: "daily"}, "2027-02-01", "tous:1j:2027-02-01", false},
		{"tous les 3 jours", tache{Repetition: "daily", Intervalle: n(3)}, "2027-01-02", "tous:3j:2027-01-02", false},
		{"le dimanche", tache{Repetition: "weekly", Jour: n(0)}, "2027-01-01", "tous:1s:2027-01-03", false},
		{"mardi et jeudi", tache{Repetition: "weekly", Jours: nombres{n(2), n(4)}, Jour: n(2)}, "2027-01-05", "jours:2,4", false},
		{"un jour sur la liste", tache{Repetition: "weekly", Jours: nombres{n(2)}, Jour: n(4)}, "2027-01-05", "tous:1s:2027-01-05", false},
		{"une semaine sur deux, deux jours", tache{Repetition: "weekly", Intervalle: n(2), Jours: nombres{n(2), n(4)}}, "2027-01-05", "jours:2,4", true},
		{"le 15", tache{Repetition: "monthly", JourMois: n(15)}, "2027-01-15", "lemois:15:2027-01-15", false},
		{"fin du mois", tache{Repetition: "monthly_last_day"}, "2027-01-31", "lemois:31:2027-01-31", false},
		{"chaque trimestre", tache{Repetition: "monthly", Intervalle: n(3), JourMois: n(10)}, "2027-01-10", "tous:3m:2027-01-10", false},
		{"2e mardi", tache{Repetition: "monthly_weekday", Jour: n(2)}, "2027-01-12", "tous:1m:2027-01-12", true},
		{"après la dernière fois", tache{Repetition: "daily", Intervalle: n(10), ApresFaite: true}, "2027-01-02", "apres:10j:2027-01-02", false},
		{"trop long", tache{Repetition: "daily", Intervalle: n(900)}, "2027-01-02", "tous:365j:2027-01-02", true},
		{"inconnue", tache{Repetition: "lunaire"}, "2027-01-02", "", true},
	} {
		r, ecart := regleDe(c.t, jour(c.depart), auj)
		if r.String() != c.attendu || (ecart != "") != c.ecart {
			t.Errorf("%s : %q (%s), attendu %q", c.nom, r.String(), ecart, c.attendu)
		}
		if relue := repetition.Lire(r.String()); relue.Type != r.Type {
			t.Errorf("%s : %q n'est pas relue", c.nom, r.String())
		}
	}
}

func TestDates(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	ny, _ := time.LoadLocation("America/New_York")
	maintenant := time.Date(2027, 1, 10, 12, 0, 0, 0, paris)
	lireDate := func(s string) (i instant) { _ = i.UnmarshalJSON([]byte(`"` + s + `"`)); return i }
	for _, c := range []struct {
		nom         string
		t           tache
		fuseau      *time.Location
		date, heure string
	}{
		{"fin de journée à Paris", tache{Pour: lireDate("2027-01-20T22:59:59.999Z")}, paris, "2027-01-20", ""},
		{"fin de journée à New York", tache{Pour: lireDate("2027-01-21T04:59:59.999Z")}, ny, "2027-01-20", ""},
		{"minuit UTC", tache{Pour: lireDate("2027-01-20T00:00:00.000Z")}, ny, "2027-01-20", ""},
		{"avec l'heure", tache{Pour: lireDate("2027-01-20T13:30:00.000Z"), PourHeure: true}, paris, "2027-01-20", "14:30"},
		{"rappel le même jour", tache{Pour: lireDate("2027-01-20T22:59:59.999Z"), Rappel: lireDate("2027-01-20T08:00:00.000Z")}, paris, "2027-01-20", "09:00"},
		{"rappel seul", tache{Rappel: lireDate("2027-01-22T08:00:00.000Z")}, paris, "2027-01-22", "09:00"},
		{"pas avant", tache{PasAvant: lireDate("2027-02-01T08:00:00.000Z")}, paris, "2027-02-01", ""},
		{"rappel passé", tache{Rappel: lireDate("2026-01-22T08:00:00.000Z")}, paris, "", ""},
	} {
		p := &prepa{plan: &plan{}, lieu: paris, fuseau: c.fuseau, maintenant: maintenant, aujourdhui: time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)}
		var y planTache
		p.dates(&c.t, &y, func(s string) { t.Errorf("%s : %s", c.nom, s) })
		if y.date != c.date || y.heure != c.heure {
			t.Errorf("%s : %q à %q, attendu %q à %q", c.nom, y.date, y.heure, c.date, c.heure)
		}
	}
}

func TestMarkdown(t *testing.T) {
	for entree, attendu := range map[string]string{
		"*un* **deux** __trois__ _quatre_":   "_un_ **deux** **trois** _quatre_",
		"`<div>` et `a*b*c`":                 "`<div>` et `a*b*c`",
		"```html\n<b>x</b>\n\n  y\n```\nfin": "`<b>x</b>`\n\n  `y`\nfin",
		"- [ ] pain\n- [x] lait":             "- [ ] pain\n- [x] lait",
		"> [!WARNING] chaud":                 "> **Attention** chaud",
		"C++ et https://a.fr/c++":            `C\+\+ et https://a.fr/c++`,
		"[photo 12]":                         `\[photo 12]`,
		"![plan](/api/note/x/fichier/1)":     "🖼️ plan (fichier joint)",
		"un\n\n\ndeux":                       "un\n\n\ndeux",
		"[site](https://exemple.fr)":         "[site](https://exemple.fr)",
		"```\nsans fin":                      "`sans fin`",
	} {
		if s := markdown(entree); s != attendu {
			t.Errorf("%q :\n%q, attendu\n%q", entree, s, attendu)
		}
	}
}

func TestDecouper(t *testing.T) {
	l := decouper("aaaa\nbbbb\ncccccccccccc", 10)
	if strings.Join(l, "|") != "aaaa\nbbbb|cccccccccc|cc" {
		t.Errorf("%q", l)
	}
	if l := decouper("", 10); len(l) != 1 {
		t.Errorf("vide : %q", l)
	}
}

// Longue description : rien ne se perd, le texte entier va dans une note.
func TestTexteLong(t *testing.T) {
	long := strings.Repeat("ligne de texte\n", 400)
	s, err := lireOctets(t, compresser(t, obj{"format": 2, "data": obj{"tasks": []any{obj{"uid": "a", "name": strings.Repeat("é", 100), "note": long}}}}))
	if err != nil {
		t.Fatal(err)
	}
	x := preparer(s, time.Now()).taches[0]
	if longueur(x.titre) > taches.TitreMax || longueur(x.description) > taches.DescriptionMax {
		t.Errorf("titre %d, description %d", longueur(x.titre), longueur(x.description))
	}
	if !strings.Contains(x.entier, strings.TrimSpace(long)) || !strings.Contains(x.entier, strings.Repeat("é", 100)) {
		t.Error("texte entier perdu")
	}
}

// --- Le filtre : les fichiers partent sur le disque, le reste ne bouge pas ---

func TestFichiersSortis(t *testing.T) {
	gros := bytes.Repeat([]byte("x"), fichierMax+1000)
	x := obj{"format": 2, "data": obj{"tasks": []any{obj{"uid": "a", "name": `le mot "data" : "piège"`, "note": "data",
		"attachments": []any{
			obj{"original_filename": "a.pdf", "data": base64.StdEncoding.EncodeToString(pdf)},
			obj{"original_filename": "gros.pdf", "data": base64.StdEncoding.EncodeToString(gros)},
			obj{"original_filename": "absent.pdf", "data": nil},
			obj{"original_filename": "piege.pdf", "data": "../../\"x\\"},
		}}}}}
	s, err := lireOctets(t, compresser(t, x))
	if err != nil {
		t.Fatal(err)
	}
	k := s.taches[0]
	if k.Nom != `le mot "data" : "piège"` || k.Note != "data" {
		t.Errorf("texte changé : %q %q", k.Nom, k.Note)
	}
	if len(s.sortis) != 3 || s.sortis[0].chemin == "" || s.sortis[1].chemin != "" || s.sortis[2].chemin != "" {
		t.Errorf("fichiers : %+v", s.sortis)
	}
	p := preparer(s, time.Now())
	if l := p.taches[0].pieces; len(l) != 4 || l[0].chemin == "" || l[1].chemin != "" || l[2].chemin != "" || l[3].chemin != "" {
		t.Errorf("pièces : %+v", l)
	}
}

func TestFichiersPieges(t *testing.T) {
	gz := func(s string) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		_, _ = z.Write([]byte(s))
		_ = z.Close()
		return b.Bytes()
	}
	trop := strings.Repeat("a", elementMax+1)
	for nom, c := range map[string]struct {
		corps []byte
		err   error
	}{
		"vide":                 {nil, errFormat},
		"pas du JSON":          {[]byte("bonjour"), errFormat},
		"gzip coupé":           {gz(`{"data":{"tasks":[]}}`)[:12], errFormat},
		"sans tâches":          {gz(`{"data":{"notes":[]}}`), errFormat},
		"autre JSON":           {gz(`{"a":1}`), errFormat},
		"une liste":            {gz(`[1,2]`), errFormat},
		"fichier jamais fermé": {gz(`{"data":{"tasks":[{"attachments":[{"data":"AAAA`), errFormat},
		"élément énorme":       {gz(`{"data":{"tasks":[{"name":"` + trop + `"}]}}`), errTropGros},
		"clé énorme":           {gz(`{"` + trop + `":1}`), errTropGros},
		"crochets sans fin":    {gz(`{"x":` + strings.Repeat("[", 100000)), errFormat},
	} {
		if _, err := lireOctets(t, c.corps); !errors.Is(err, c.err) {
			t.Errorf("%s : %v, attendu %v", nom, err, c.err)
		}
	}
	// Une boucle entre sous-tâches ne tourne pas sans fin.
	s, err := lireOctets(t, gz(`{"format":2,"data":{"tasks":[{"uid":"a","name":"A","parent_task_uid":"b"},{"uid":"b","name":"B","parent_task_uid":"c"},{"uid":"c","name":"C","parent_task_uid":"a"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(preparer(s, time.Now()).taches); n != 3 {
		t.Errorf("sous-tâches en rond : %d tâches, attendu 3", n)
	}
}
