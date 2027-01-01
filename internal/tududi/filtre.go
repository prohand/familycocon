// SPDX-License-Identifier: GPL-3.0-or-later

package tududi

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Bornes de lecture : un fichier abîmé ou piégé ne remplit ni la mémoire
// (le conteneur a 128 Mo), ni le disque.
const (
	totalMax   = 1 << 30  // octets lus, une fois décompressés
	elementMax = 8 << 20  // un élément (une tâche, une note…), sans ses fichiers
	gardeMax   = 16 << 20 // tout ce qui est gardé en mémoire
	fichierMax = 10 << 20 // une pièce jointe (comme dans l'appli)
	piecesMax  = 5000
)

var (
	errTropGros = errors.New("sauvegarde trop grosse")
	errFormat   = errors.New("pas une sauvegarde Tududi")
)

// fichierSorti : une pièce jointe de la sauvegarde, sortie sur le disque
// (encore en base64 ; chemin vide : trop grosse, ou abîmée).
type fichierSorti struct{ chemin string }

// filtre laisse passer le JSON, sauf les fichiers : Tududi les écrit dans le
// JSON même ("data": "<base64>"), jusqu'à des dizaines de Mo d'un seul
// tenant, que json.Decoder garderait en mémoire. Ici, la valeur de "data"
// part sur le disque, et le JSON ne garde que son numéro ("data": "#3").
type filtre struct {
	r       *bufio.Reader
	dossier string
	sortis  []fichierSorti

	prof           int  // accolades et crochets ouverts
	chaine, echap  bool // dans une chaîne ; juste après un « \ »
	nom            []byte
	suite          int // 1 : la chaîne "data" vient de finir ; 2 : puis « : »
	lus, element   int64
	attente        []byte // à donner avant de lire la suite
	erreurDefinive error
}

func (f *filtre) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(f.attente) > 0 {
			k := copy(p[n:], f.attente)
			f.attente = f.attente[k:]
			n += k
			continue
		}
		if f.erreurDefinive != nil {
			break
		}
		b, err := f.r.ReadByte()
		if err == nil {
			err = f.compter(1)
		}
		if err == nil && f.suite == 2 && !f.chaine && b == '"' {
			f.suite = 0
			err = f.sortir()
			if err == nil {
				continue
			}
		}
		if err != nil {
			f.erreurDefinive = err
			break
		}
		f.suivre(b)
		if f.element++; f.element > elementMax {
			f.erreurDefinive = errTropGros
			break
		}
		p[n] = b
		n++
	}
	if n == 0 && f.erreurDefinive != nil {
		return 0, f.erreurDefinive
	}
	return n, nil
}

func (f *filtre) compter(n int) error {
	if f.lus += int64(n); f.lus > totalMax {
		return errTropGros
	}
	return nil
}

// suivre : où en est-on dans le JSON ?
func (f *filtre) suivre(b byte) {
	if f.chaine {
		switch {
		case f.echap:
			f.echap = false
		case b == '\\':
			f.echap = true
		case b == '"':
			f.chaine = false
			if string(f.nom) == "data" {
				f.suite = 1
			}
			return
		}
		if len(f.nom) < 5 {
			f.nom = append(f.nom, b)
		}
		return
	}
	switch b {
	case ' ', '\t', '\n', '\r':
		return
	case '"':
		f.chaine, f.nom = true, f.nom[:0]
	case ':':
		if f.suite == 1 {
			f.suite = 2
			return
		}
	case '{', '[':
		f.prof++
	case '}', ']':
		f.prof--
	}
	f.suite = 0
	// {"data": {"tasks": [ … : au plus trois niveaux autour d'un élément.
	if f.prof <= 3 && (b == ',' || b == '}' || b == ']' || b == '{' || b == '[') {
		f.element = 0
	}
}

// sortir écrit la chaîne qui commence (son guillemet est déjà lu) dans un
// fichier, et met son numéro à sa place.
func (f *filtre) sortir() error {
	num := len(f.sortis)
	var s fichierSorti
	var w *os.File
	fermer := func() error {
		if w == nil {
			return nil
		}
		err := w.Close()
		w = nil
		return err
	}
	defer fermer() //nolint:errcheck // déjà fermé quand tout va bien
	taille, bon := 0, num < piecesMax
	barres := 0 // « \ » à la suite, juste avant : un guillemet échappé ne ferme pas
	for {
		l, err := f.r.ReadSlice('"')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return err
		}
		if e := f.compter(len(l)); e != nil {
			return e
		}
		texte := l
		if err == nil {
			texte = l[:len(l)-1]
		}
		for _, b := range texte {
			if b == '\\' {
				barres++
				bon = false // jamais de « \ » dans du base64
			} else {
				barres = 0
			}
		}
		fini := err == nil && barres%2 == 0
		if err == nil {
			barres = 0
		}
		if taille += len(texte); taille > fichierMax/3*4+8 {
			bon = false
		}
		if bon && len(texte) > 0 {
			if w == nil {
				s.chemin = filepath.Join(f.dossier, fmt.Sprintf("piece-%d", num))
				if w, err = os.OpenFile(s.chemin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
					return err
				}
			}
			if _, err := w.Write(texte); err != nil {
				return err
			}
		}
		if fini {
			break
		}
	}
	if err := fermer(); err != nil {
		return err
	}
	if !bon && s.chemin != "" {
		if err := os.Remove(s.chemin); err != nil {
			return err
		}
		s.chemin = ""
	}
	if num < piecesMax {
		f.sortis = append(f.sortis, s)
		f.attente = fmt.Appendf(nil, `"#%d"`, num)
	} else {
		f.attente = []byte(`""`)
	}
	return nil
}
