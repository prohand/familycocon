// SPDX-License-Identifier: GPL-3.0-or-later

// Package courriel lit un message enregistré (.eml) pour le montrer dans
// la visionneuse des pièces jointes : expéditeur, destinataires, date,
// objet, texte, et les fichiers joints au message (images montrées, les
// autres à télécharger). Bibliothèque standard seulement. Le texte rendu
// est du texte brut (une version HTML est réduite à son texte) : la page
// l'échappe, aucun HTML du message n'est jamais affiché tel quel.
package courriel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"html"
	"image"
	_ "image/gif" // tailles des images (DecodeConfig)
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Bornes.
const (
	lectureMax    = 12 << 20 // octets lus dans le fichier (pièces jointes : 10 Mo au plus)
	texteOctets   = 4 << 20  // octets lus pour le texte
	texteMax      = 100_000  // caractères de texte montrés
	profondeurMax = 6        // parties imbriquées
	piecesMax     = 50
	partiesMax    = 500       // parties parcourues : au-delà, le reste est ignoré
	entetesMax    = 256 << 10 // octets d'en-têtes du message
	imageMin      = 16        // pixels : plus petit, une image est un « espaceur » ou un mouchard
)

// Piece : un fichier joint au message (ou une image placée dans son texte).
type Piece struct {
	Num   int    // rang dans le message (1, 2…) : /joints/{id}/courriel/{num}
	Nom   string // nom du fichier (inventé s'il n'en a pas)
	Type  string // type annoncé (image/jpeg…)
	Image bool   // image à montrer (JPEG, PNG, GIF, WebP)
}

// Message : ce que la visionneuse montre.
type Message struct {
	De, A, Cc, Objet string
	Date             time.Time
	Texte            string  // texte brut
	Images           []Piece // images à montrer
	Pieces           []Piece // autres fichiers (à télécharger)
	Coupe            bool    // texte trop long (ou message trop gros) : coupé
}

// typesImages : les images que le navigateur affiche.
var typesImages = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}

// EstImage : ce type est-il une image montrable ?
func EstImage(typ string) bool { return typesImages[typ] != "" }

// ErrIntrouvable : pas de pièce à ce rang.
var ErrIntrouvable = errors.New("pièce introuvable")

// places : deux messages lus à la fois au plus, pour tout le serveur
// (comme photo.Decoder) : des ouvertures en même temps ne s'additionnent
// pas en mémoire. Extraire rend sa place dès que la pièce est trouvée :
// l'envoi au navigateur (lent sur un téléphone) ne bloque pas les autres.
var places = make(chan struct{}, 2)

// prendrePlace : attend une place, ou l'abandon de la requête (navigateur
// fermé, page quittée) : une requête abandonnée n'attend pas pour rien.
// liberer rend la place ; l'appeler deux fois ne fait rien de plus.
func prendrePlace(ctx context.Context) (liberer func(), err error) {
	select {
	case places <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	rendue := false
	return func() {
		if !rendue {
			rendue = true
			<-places
		}
	}, nil
}

// Lire : le message, depuis le fichier .eml.
func Lire(ctx context.Context, r io.Reader) (Message, error) {
	var m Message
	liberer, err := prendrePlace(ctx)
	if err != nil {
		return m, err
	}
	defer liberer()
	lr := &io.LimitedReader{R: r, N: lectureMax}
	msg, err := lireEntetes(lr)
	if err != nil {
		return m, err
	}
	m.De = entete(msg.Header.Get("From"))
	m.A = entete(msg.Header.Get("To"))
	m.Cc = entete(msg.Header.Get("Cc"))
	m.Objet = entete(msg.Header.Get("Subject"))
	if d, err := msg.Header.Date(); err == nil {
		m.Date = d
	}
	l := lecteur{lireTexte: true}
	l.piece = func(p Piece, corps io.Reader) bool {
		if p.Image {
			// Pas vraiment une image (son début ne correspond pas) : à
			// télécharger. Toute petite : espaceur ou mouchard, ignorée.
			br := bufio.NewReaderSize(corps, 512)
			debut, _ := br.Peek(512)
			if http.DetectContentType(debut) != p.Type {
				p.Image = false
			} else if !assezGrande(br) {
				return false
			}
		}
		if p.Image && len(m.Images) < piecesMax {
			m.Images = append(m.Images, p)
		} else if !p.Image && len(m.Pieces) < piecesMax {
			m.Pieces = append(m.Pieces, p)
		}
		return false
	}
	l.partie(msg.Header, msg.Body, 0)
	switch {
	case l.texte != "":
		m.Texte = l.texte
	case l.html != "":
		m.Texte = TexteDeHTML(l.html)
	}
	if utf8.RuneCountInString(m.Texte) > texteMax {
		m.Texte = string([]rune(m.Texte)[:texteMax])
		m.Coupe = true
	}
	if lr.N <= 0 {
		m.Coupe = true
	}
	m.Texte = strings.TrimSpace(m.Texte)
	return m, nil
}

// Extraire : la pièce de rang num, décodée, passée à f (lue en flux). La
// place est rendue avant d'appeler f : il ne reste alors que de petits
// tampons de lecture (quelques centaines de Kio) pendant l'envoi.
func Extraire(ctx context.Context, r io.Reader, num int, f func(p Piece, corps io.Reader) error) error {
	liberer, err := prendrePlace(ctx)
	if err != nil {
		return err
	}
	defer liberer()
	msg, err := lireEntetes(&io.LimitedReader{R: r, N: lectureMax})
	if err != nil {
		return err
	}
	trouve := false
	var errF error
	l := lecteur{}
	l.piece = func(p Piece, corps io.Reader) bool {
		if p.Num != num {
			return false
		}
		trouve = true
		liberer()
		errF = f(p, corps)
		return true
	}
	l.partie(msg.Header, msg.Body, 0)
	if !trouve {
		return ErrIntrouvable
	}
	return errF
}

// ErrEntetes : en-têtes du message trop longs (fichier piégé).
var ErrEntetes = errors.New("en-têtes du message trop longs")

// lireEntetes : comme mail.ReadMessage, mais avec 256 Kio d'en-têtes au
// plus. mail.ReadMessage les garde tous en mémoire, sans limite : un
// fichier de 10 Mo fait d'en-têtes prenait plus de 130 Mo (conteneur tué).
func lireEntetes(r io.Reader) (*mail.Message, error) {
	br := bufio.NewReaderSize(r, entetesMax)
	debut, _ := br.Peek(entetesMax)
	// La ligne vide qui sépare les en-têtes du texte doit être dans les
	// 256 premiers Kio.
	if len(debut) == entetesMax && !bytes.Contains(debut, []byte("\n\n")) && !bytes.Contains(debut, []byte("\n\r\n")) {
		return nil, ErrEntetes
	}
	return mail.ReadMessage(br)
}

// assezGrande : une image de plus de 16 × 16 pixels (WebP : on ne sait
// pas lire sa taille, gardée).
func assezGrande(r io.Reader) bool {
	c, _, err := image.DecodeConfig(r)
	return err != nil || (c.Width >= imageMin && c.Height >= imageMin)
}

// lecteur : parcourt les parties du message, toujours dans le même ordre
// (les rangs des pièces sont les mêmes pour Lire et Extraire).
type lecteur struct {
	lireTexte       bool
	texte, html     string
	vuTexte, vuHTML bool
	num             int
	parties         int // parties parcourues (partiesMax au plus)
	fini            bool
	// piece : appelée pour chaque pièce (corps décodé) ; true : arrêter.
	piece func(p Piece, corps io.Reader) bool
}

// partie : une partie (ou le message lui-même) : texte, HTML, fichier
// joint, ou plusieurs parties (multipart/...).
func (l *lecteur) partie(h map[string][]string, corps io.Reader, profondeur int) {
	if l.fini {
		return
	}
	// Un message à des milliers de parties coûtait du processeur et de la
	// mémoire à chaque ouverture : le reste est ignoré (même ordre pour
	// Lire et Extraire, les rangs ne changent pas).
	if l.parties++; l.parties > partiesMax {
		l.fini = true
		return
	}
	get := func(k string) string {
		if v := h[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	typ, params, err := mime.ParseMediaType(get("Content-Type"))
	if err != nil || typ == "" {
		typ, params = "text/plain", map[string]string{}
	}
	disposition, dparams, _ := mime.ParseMediaType(get("Content-Disposition"))
	nom := dparams["filename"]
	if nom == "" {
		nom = params["name"]
	}
	if strings.HasPrefix(typ, "multipart/") {
		if profondeur >= profondeurMax || params["boundary"] == "" {
			return
		}
		mr := multipart.NewReader(corps, params["boundary"])
		for !l.fini {
			p, err := mr.NextRawPart()
			if err != nil {
				return
			}
			l.partie(p.Header, p, profondeur+1)
		}
		return
	}
	texte := typ == "text/plain" || typ == "text/html"
	// Le premier texte et le premier HTML (pas en pièce jointe) : le corps
	// du message.
	if texte && disposition != "attachment" && ((typ == "text/plain" && !l.vuTexte) || (typ == "text/html" && !l.vuHTML)) {
		if typ == "text/plain" {
			l.vuTexte = true
		} else {
			l.vuHTML = true
		}
		if !l.lireTexte {
			return
		}
		b, err := io.ReadAll(io.LimitReader(decodeur(get("Content-Transfer-Encoding"), corps), texteOctets))
		if err != nil && len(b) == 0 {
			return
		}
		if s := versUTF8(b, params["charset"]); typ == "text/plain" {
			l.texte = s
		} else {
			l.html = s
		}
		return
	}
	// Une autre partie textuelle sans nom (calendrier, 2e version du
	// texte…) : sautée.
	if strings.HasPrefix(typ, "text/") && nom == "" && disposition != "attachment" {
		return
	}
	// Une pièce : image (même placée dans le texte) ou fichier joint.
	l.num++
	p := Piece{Num: l.num, Nom: entete(nom), Type: typ, Image: EstImage(typ)}
	p.Nom = strings.NewReplacer("/", "_", "\\", "_").Replace(p.Nom)
	if p.Nom == "" {
		ext := typesImages[typ]
		if ext == "" {
			if typ == "message/rfc822" {
				ext = ".eml"
			} else if exts, _ := mime.ExtensionsByType(typ); len(exts) > 0 {
				ext = exts[0]
			}
		}
		p.Nom = "piece-" + strconv.Itoa(l.num) + ext
		if p.Image {
			p.Nom = "image-" + strconv.Itoa(l.num) + ext
		}
	}
	if l.piece(p, decodeur(get("Content-Transfer-Encoding"), corps)) {
		l.fini = true
	}
}

// decodeur : base64 ou quoted-printable ; le reste est lu tel quel.
func decodeur(encodage string, r io.Reader) io.Reader {
	switch strings.ToLower(strings.TrimSpace(encodage)) {
	case "base64":
		// Le décodeur saute les retours à la ligne (\r, \n).
		return base64.NewDecoder(base64.StdEncoding, r)
	case "quoted-printable":
		return quotedprintable.NewReader(r)
	}
	return r
}

// decodeurMots : les en-têtes encodés (« =?UTF-8?Q?=C3=A9t=C3=A9?= »).
var decodeurMots = mime.WordDecoder{CharsetReader: func(charset string, r io.Reader) (io.Reader, error) {
	b, err := io.ReadAll(io.LimitReader(r, 64<<10))
	if err != nil {
		return nil, err
	}
	return strings.NewReader(versUTF8(b, charset)), nil
}}

// entete : un en-tête lisible (mots encodés décodés, sans saut de ligne).
func entete(v string) string {
	if d, err := decodeurMots.DecodeHeader(v); err == nil {
		v = d
	}
	v = strings.Join(strings.Fields(strings.ToValidUTF8(v, "�")), " ")
	if utf8.RuneCountInString(v) > 1000 {
		v = string([]rune(v)[:1000]) + "…"
	}
	return v
}

// windows1252 : les caractères 0x80 à 0x9F (le reste est comme latin-1).
var windows1252 = [32]rune{
	'€', '�', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '�', 'Ž', '�',
	'�', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '�', 'ž', 'Ÿ',
}

// latin9 : les 8 caractères où iso-8859-15 diffère de latin-1.
var latin9 = map[byte]rune{0xA4: '€', 0xA6: 'Š', 0xA8: 'š', 0xB4: 'Ž', 0xB8: 'ž', 0xBC: 'Œ', 0xBD: 'œ', 0xBE: 'Ÿ'}

// versUTF8 : le texte dans le jeu de caractères annoncé, en UTF-8. Les
// courriels français sont en UTF-8, latin-1, latin-9 ou windows-1252 ;
// un autre jeu est lu comme de l'UTF-8 (caractères invalides remplacés).
func versUTF8(b []byte, charset string) string {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1", "windows-1252", "cp1252":
		// Beaucoup de messages « latin-1 » sont en fait en windows-1252
		// (€, guillemets, apostrophe courbe) : lus comme tels.
		return huitBits(b, nil)
	case "iso-8859-15", "iso8859-15", "latin9", "latin-9":
		return huitBits(b, latin9)
	}
	return strings.ToValidUTF8(string(b), "�")
}

// huitBits : un octet = un caractère (latin-1, avec les caractères de
// windows-1252 de 0x80 à 0x9F, et ceux de « autres » à leur place).
func huitBits(b []byte, autres map[byte]rune) string {
	var s strings.Builder
	s.Grow(len(b) + len(b)/4)
	for _, c := range b {
		if r, ok := autres[c]; ok {
			s.WriteRune(r)
		} else if c >= 0x80 && c < 0xA0 {
			s.WriteRune(windows1252[c-0x80])
		} else {
			s.WriteRune(rune(c))
		}
	}
	return s.String()
}

// Réduction d'un HTML à son texte.
var (
	reBlocsCaches = regexp.MustCompile(`(?is)<(head|style|script|title)\b.*?</(head|style|script|title)\s*>`)
	reCommentaire = regexp.MustCompile(`(?s)<!--.*?-->`)
	reFinLigne    = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|tr|h[1-6]|li|table|blockquote|ul|ol)\s*>`)
	rePuce        = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	reBalise      = regexp.MustCompile(`(?s)<[^>]*>`)
	reBlancs      = regexp.MustCompile(`[ \t\x{00A0}]+`)
	reLignesVides = regexp.MustCompile(`\n{3,}`)
)

// TexteDeHTML : le texte d'un courriel HTML (sans mise en forme).
func TexteDeHTML(h string) string {
	h = reBlocsCaches.ReplaceAllString(h, "")
	h = reCommentaire.ReplaceAllString(h, "")
	h = strings.ReplaceAll(h, "\r", "")
	h = strings.ReplaceAll(h, "\n", " ")
	h = rePuce.ReplaceAllString(h, "\n• ")
	h = reFinLigne.ReplaceAllString(h, "\n")
	h = reBalise.ReplaceAllString(h, "")
	h = html.UnescapeString(h)
	lignes := strings.Split(h, "\n")
	for i, l := range lignes {
		lignes[i] = strings.TrimSpace(reBlancs.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(reLignesVides.ReplaceAllString(strings.Join(lignes, "\n"), "\n\n"))
}

// reEntete : une ligne d'en-tête (« Nom: valeur »).
var reEntete = regexp.MustCompile(`^[!-9;-~]+:`)

// Debut : le début d'un fichier ressemble-t-il à un message (.eml) ?
// Texte (ni binaire ni page web), qui commence par un en-tête (ou par la
// ligne « From … » d'une boîte mbox).
func Debut(b []byte) bool {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	premiere, _, _ := bytes.Cut(b, []byte("\n"))
	return reEntete.Match(premiere) || bytes.HasPrefix(premiere, []byte("From "))
}
