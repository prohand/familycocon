// SPDX-License-Identifier: GPL-3.0-or-later

package tududi

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Lecture de la sauvegarde de Tududi (Sauvegarde & Restauration), un fichier
// .json.gz. Forme lue dans le code de Tududi 1.9 et 2.2 :
//
//	{"version", "format", "exported_at", "user": {…},
//	 "data": {"areas": […], "projects": […], "tasks": […], "notes": […], …},
//	 "instance": {…}}
//
// « user » contient des jetons (Telegram) et « instance » les autres comptes
// du serveur, avec leurs empreintes de mots de passe : du premier, seul le
// fuseau horaire est gardé ; la lecture s'arrête avant le second.
//
// Les sauvegardes d'avant le format 2 relient les choses par leur numéro
// (« project_id »), les autres par leur identifiant (« project_uid »).

// --- Valeurs lues sans se plaindre : d'une version à l'autre, un nombre
// devient du texte, une liste est écrite comme du texte… ---

type texte string

func (t *texte) UnmarshalJSON(b []byte) error {
	var s string
	switch {
	case b[0] == '"':
		_ = json.Unmarshal(b, &s)
	case b[0] != '{' && b[0] != '[' && string(b) != "null":
		s = string(b)
	}
	*t = texte(nettoyer(s))
	return nil
}

// nettoyer : fins de ligne simples, sans caractère de contrôle.
func nettoyer(s string) string {
	return strings.Map(func(r rune) rune {
		if (r < ' ' && r != '\n' && r != '\t') || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// nombre : ok faux si la valeur manque.
type nombre struct {
	v  float64
	ok bool
}

func (n *nombre) UnmarshalJSON(b []byte) error {
	s := strings.ToLower(strings.Trim(string(b), `" `))
	// Priorités écrites en toutes lettres dans les vieilles versions.
	if v, connu := map[string]float64{"low": 0, "medium": 1, "high": 2}[s]; connu {
		*n = nombre{v, true}
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v != v || v < -1e12 || v > 1e12 {
		v, err = 0, strconv.ErrSyntax
	}
	*n = nombre{v, err == nil}
	return nil
}

func (n nombre) entier() int { return int(n.v) }

type vrai bool

func (v *vrai) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	*v = vrai(s == "true" || s == "1")
	return nil
}

// nombres et textes : une liste, ou une liste écrite comme du texte.
type (
	nombres []nombre
	textes  []texte
)

func contenuListe(b []byte) []byte {
	if b[0] == '"' {
		var s string
		_ = json.Unmarshal(b, &s)
		b = []byte(strings.TrimSpace(s))
	}
	if len(b) == 0 || b[0] != '[' {
		return []byte("[]")
	}
	return b
}

func (l *nombres) UnmarshalJSON(b []byte) error {
	var x []nombre
	_ = json.Unmarshal(contenuListe(b), &x)
	*l = x
	return nil
}

func (l *textes) UnmarshalJSON(b []byte) error {
	var x []texte
	_ = json.Unmarshal(contenuListe(b), &x)
	*l = x
	return nil
}

// instant : une date et une heure ; zéro si elle manque.
type instant struct{ time.Time }

func (i *instant) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `" `)
	i.Time = time.Time{}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999 -07:00", "2006-01-02 15:04:05.999", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil && t.Year() >= 1990 && t.Year() <= 2200 {
			i.Time = t.UTC()
			break
		}
	}
	return nil
}

// --- Ce qui est repris ---

type base struct {
	ID      nombre  `json:"id"`
	UID     texte   `json:"uid"`
	Cree    instant `json:"created_at"`
	Cree2   instant `json:"createdAt"`
	Change  instant `json:"updated_at"`
	Change2 instant `json:"updatedAt"`
}

// cle : ce qui la distingue d'une sauvegarde à l'autre.
func (b base) cle() string {
	if b.UID != "" {
		return string(b.UID)
	}
	return "n" + strconv.Itoa(b.ID.entier())
}

func premier(l ...instant) time.Time {
	for _, i := range l {
		if !i.IsZero() {
			return i.Time
		}
	}
	return time.Time{}
}

func (b base) cree() time.Time   { return premier(b.Cree, b.Cree2) }
func (b base) change() time.Time { return premier(b.Change, b.Change2, b.Cree, b.Cree2) }

type pieceLue struct {
	Nom     texte `json:"original_filename"`
	Donnees texte `json:"data"` // « #3 » : voir filtre
}

type fait struct {
	Le     instant `json:"completed_at"`
	Saute  vrai    `json:"skipped"`
	Valeur nombre  `json:"value"`
}

type domaine struct {
	base
	Nom         texte `json:"name"`
	Description texte `json:"description"`
}

type objectif struct {
	base
	Titre   texte   `json:"title"`
	Raison  texte   `json:"why"`
	Duree   texte   `json:"horizon"`
	Pour    instant `json:"target_date"`
	Statut  texte   `json:"status"`
	Domaine texte   `json:"area_uid"`
}

type projet struct {
	base
	Nom         texte      `json:"name"`
	Description texte      `json:"description"`
	Priorite    nombre     `json:"priority"`
	Pour        instant    `json:"due_date_at"`
	Debut       instant    `json:"start_date_at"`
	Modele      vrai       `json:"is_template"`
	Statut      texte      `json:"status"`
	Etat        texte      `json:"state"` // avant « status »
	Fini        instant    `json:"completed_at"`
	DomaineUID  texte      `json:"area_uid"`
	DomaineID   nombre     `json:"area_id"`
	Etiquettes  textes     `json:"tag_uids"`
	Pieces      []pieceLue `json:"attachments"`
}

type tache struct {
	base
	Nom        texte   `json:"name"`
	Note       texte   `json:"note"`
	Pour       instant `json:"due_date"`
	PourHeure  vrai    `json:"due_has_time"`
	PasAvant   instant `json:"defer_until"`
	Debut      instant `json:"start_date"`
	Rappel     instant `json:"reminder_at"`
	Minutes    nombre  `json:"estimated_minutes"`
	Priorite   nombre  `json:"priority"`
	Statut     nombre  `json:"status"`
	Faite      instant `json:"completed_at"`
	Ordre      nombre  `json:"order"`
	Repetition texte   `json:"recurrence_type"`
	Intervalle nombre  `json:"recurrence_interval"`
	Fin        instant `json:"recurrence_end_date"`
	Jour       nombre  `json:"recurrence_weekday"`
	Jours      nombres `json:"recurrence_weekdays"`
	JourMois   nombre  `json:"recurrence_month_day"`
	ApresFaite vrai    `json:"completion_based"`

	ProjetUID  texte      `json:"project_uid"`
	ProjetID   nombre     `json:"project_id"`
	DomaineUID texte      `json:"area_uid"`
	DomaineID  nombre     `json:"area_id"`
	ParentUID  texte      `json:"parent_task_uid"`
	ParentID   nombre     `json:"parent_task_id"`
	SourceUID  texte      `json:"recurring_parent_uid"`
	SourceID   nombre     `json:"recurring_parent_id"`
	Etiquettes textes     `json:"tag_uids"`
	Confiee    texte      `json:"assigned_to"`
	Avec       textes     `json:"involves"`
	Pieces     []pieceLue `json:"attachments"`
	Faits      []fait     `json:"completions"`

	Habitude   vrai    `json:"habit_mode"`
	HabFois    nombre  `json:"habit_target_count"`
	HabRythme  texte   `json:"habit_frequency_period"`
	HabGenre   texte   `json:"habit_polarity"`
	HabUnite   texte   `json:"habit_unit"`
	HabValeur  nombre  `json:"habit_target_value"`
	HabJours   nombres `json:"habit_schedule_days"`
	HabTousLes nombre  `json:"habit_interval_days"`
	HabRappel  texte   `json:"habit_reminder_time"`
}

type note struct {
	base
	Titre      texte      `json:"title"`
	Texte      texte      `json:"content"`
	Epinglee   vrai       `json:"pin_to_sidebar"`
	ProjetUID  texte      `json:"project_uid"`
	ProjetID   nombre     `json:"project_id"`
	Etiquettes textes     `json:"tag_uids"`
	Pieces     []pieceLue `json:"attachments"`
}

type recu struct { // boîte de réception
	base
	Titre  texte      `json:"title"`
	Texte  texte      `json:"content"`
	Statut texte      `json:"status"`
	Pieces []pieceLue `json:"attachments"`
}

type commentaire struct {
	base
	Tache  texte   `json:"task_uid"`
	Texte  texte   `json:"body"`
	Efface instant `json:"deleted_at"`
}

type nomme struct { // étiquette, personne
	base
	Nom texte `json:"name"`
}

// sauvegarde : tout ce qui est lu.
type sauvegarde struct {
	format       int
	fuseau       string
	domaines     []domaine
	objectifs    []objectif
	projets      []projet
	taches       []tache
	notes        []note
	recus        []recu
	commentaires []commentaire
	etiquettes   []nomme
	personnes    []nomme
	vues, liens  int // sans équivalent ici : comptés seulement
	sortis       []fichierSorti
}

// lire la sauvegarde (.json.gz, ou .json). Les pièces jointes vont dans
// dossier, effacé par l'appelant.
func lire(chemin, dossier string) (*sauvegarde, error) {
	fich, err := os.Open(chemin)
	if err != nil {
		return nil, err
	}
	defer fich.Close() //nolint:errcheck // lecture seule
	br := bufio.NewReaderSize(fich, 64<<10)
	if debut, _ := br.Peek(2); string(debut) == "\x1f\x8b" {
		z, err := gzip.NewReader(br)
		if err != nil {
			return nil, errFormat
		}
		br = bufio.NewReaderSize(z, 64<<10)
	}
	f := &filtre{r: br, dossier: dossier}
	s := &sauvegarde{}
	err = s.lire(json.NewDecoder(f))
	s.sortis = f.sortis
	// Le disque (plein…) n'est pas la faute du fichier envoyé.
	var disque *os.PathError
	switch {
	case err == nil:
		return s, nil
	case errors.Is(f.erreurDefinive, errTropGros), errors.Is(err, errTropGros):
		return nil, errTropGros
	case errors.As(f.erreurDefinive, &disque):
		return nil, f.erreurDefinive
	}
	return nil, errFormat
}

func (s *sauvegarde) lire(d *json.Decoder) error {
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return errFormat
	}
	for d.More() {
		cle, err := d.Token()
		if err != nil {
			return err
		}
		switch cle {
		case "format":
			var n nombre
			if err := decoder(d, &n); err != nil {
				return err
			}
			s.format = n.entier()
		case "user":
			var u struct {
				Fuseau texte `json:"timezone"`
			}
			if err := decoder(d, &u); err != nil {
				return err
			}
			s.fuseau = string(u.Fuseau)
		case "data":
			// Fini ici : « instance » (les autres comptes) n'est pas lu.
			return s.lireDonnees(d)
		default:
			if err := sauter(d); err != nil {
				return err
			}
		}
	}
	return errFormat // pas de « data »
}

func (s *sauvegarde) lireDonnees(d *json.Decoder) error {
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return errFormat
	}
	reste, connu := int64(gardeMax), false
	for d.More() {
		cle, err := d.Token()
		if err != nil {
			return err
		}
		switch cle {
		case "areas":
			err = liste(d, &reste, &s.domaines)
		case "goals":
			err = liste(d, &reste, &s.objectifs)
		case "projects":
			err = liste(d, &reste, &s.projets)
		case "tasks":
			connu = true
			err = liste(d, &reste, &s.taches)
		case "notes":
			err = liste(d, &reste, &s.notes)
		case "inbox_items":
			err = liste(d, &reste, &s.recus)
		case "comments":
			err = liste(d, &reste, &s.commentaires)
		case "tags":
			err = liste(d, &reste, &s.etiquettes)
		case "people":
			err = liste(d, &reste, &s.personnes)
		case "views":
			s.vues, err = compter(d)
		case "task_relations", "relations":
			s.liens, err = compter(d)
		default:
			err = sauter(d)
		}
		if err != nil {
			return err
		}
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if !connu {
		return errFormat
	}
	return nil
}

// decoder : une valeur d'un type inattendu est laissée vide, sans arrêter.
func decoder(d *json.Decoder, v any) error {
	err := d.Decode(v)
	var autre *json.UnmarshalTypeError
	if errors.As(err, &autre) {
		return nil
	}
	return err
}

// liste lit les éléments un par un ; reste : la mémoire encore permise.
func liste[T any](d *json.Decoder, reste *int64, l *[]T) error {
	t, err := d.Token()
	if err != nil || t == nil {
		return err // null : rien
	}
	if t != json.Delim('[') {
		return errFormat
	}
	for d.More() {
		avant := d.InputOffset()
		var x T
		if err := decoder(d, &x); err != nil {
			return err
		}
		// 200 : un élément vide prend aussi de la place.
		if *reste -= d.InputOffset() - avant + 200; *reste < 0 {
			return errTropGros
		}
		*l = append(*l, x)
	}
	_, err = d.Token()
	return err
}

// compter les éléments d'une liste, sans rien garder.
func compter(d *json.Decoder) (int, error) {
	n, prof := 0, 0
	for {
		t, err := d.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return n, err
		}
		switch t {
		case json.Delim('{'), json.Delim('['):
			if prof == 1 {
				n++
			}
			prof++
		case json.Delim('}'), json.Delim(']'):
			prof--
		}
		if prof == 0 {
			return n, nil
		}
	}
}

func sauter(d *json.Decoder) error {
	_, err := compter(d)
	return err
}
