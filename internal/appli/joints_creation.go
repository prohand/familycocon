// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
)

// Pièces jointes dès la création d'un objet (note, tâche, projet) : le
// formulaire « Nouvelle… » est envoyé en multipart, avec ses fichiers
// « fichier » à la fin. On ne peut attacher un fichier qu'à un objet qui
// existe ; dans l'ordre :
//  1. LireCreation lit les champs (en flux) et s'arrête au premier fichier ;
//  2. le module vérifie les champs et crée l'objet, comme d'habitude
//     (r.PostFormValue marche) ;
//  3. JointsCreation.Garder lit les fichiers et les attache à l'objet.
//
// Les fichiers ne sont jamais gardés en mémoire : écrits sur le disque au fil
// de la lecture (garderJoint), comme avec « 📎 Joindre un fichier ».

// AccepterJointsCreation : ce chemin (POST) crée un objet et peut recevoir
// des fichiers (taille d'envoi des pièces jointes, au lieu de 1 Mio).
func (a *App) AccepterJointsCreation(chemin string) { a.creationsJoints[chemin] = true }

// envoiCreationJoints : un envoi de fichiers vers un chemin de création ?
func (a *App) envoiCreationJoints(r *http.Request) bool {
	if r.Method != http.MethodPost || !a.creationsJoints[r.URL.Path] {
		return false
	}
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return ct == "multipart/form-data"
}

var errChampsTrop = errors.New("formulaire trop gros")

// JointsCreation : les fichiers d'un formulaire de création, pas encore lus.
type JointsCreation struct {
	a       *App
	r       *http.Request
	mr      *multipart.Reader // envoi lu en flux (htmx)
	suivant *multipart.Part   // premier fichier, déjà ouvert
	form    *multipart.Form   // envoi sans JavaScript : déjà lu par Go
	reste   int64             // place restante pour les champs (noms et valeurs)
	champs  int               // champs lus (champsMax au plus)
}

// champsMax : champs d'un formulaire de création (le plus gros en a une
// trentaine).
const champsMax = 200

// LireCreation : lit les champs d'un formulaire de création. Formulaire
// classique (sans fichier) : rien à faire. En multipart, les champs vont
// dans r.PostForm et r.Form, comme avec r.ParseForm.
func (a *App) LireCreation(r *http.Request) (*JointsCreation, error) {
	j := &JointsCreation{a: a, r: r, reste: TailleMaxCorps}
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "multipart/form-data" {
		return j, nil
	}
	if r.MultipartForm != nil {
		// Petit envoi sans JavaScript : Go l'a déjà lu en cherchant le jeton.
		j.form = r.MultipartForm
		return j, nil
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return j, err
	}
	j.mr = mr
	r.PostForm = url.Values{}
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			j.mr = nil // fini : aucun fichier
			break
		}
		if err != nil {
			return j, err
		}
		if p.FormName() == "fichier" && p.FileName() != "" {
			j.suivant = p // les fichiers : lus par Garder
			break
		}
		if err := j.lireChamp(p); err != nil {
			return j, err
		}
	}
	// r.Form : les champs, puis ceux de l'adresse (comme r.ParseForm).
	r.Form = url.Values{}
	for k, v := range r.PostForm {
		r.Form[k] = append([]string(nil), v...)
	}
	for k, v := range r.URL.Query() {
		r.Form[k] = append(r.Form[k], v...)
	}
	return j, nil
}

// lireChamp : un champ texte (1 Mio en tout pour les champs, comme un
// formulaire classique). Un champ fichier vide (rien choisi) est sauté.
func (j *JointsCreation) lireChamp(p *multipart.Part) error {
	defer p.Close()
	if j.champs++; j.champs > champsMax {
		return errChampsTrop
	}
	if p.FileName() != "" || p.FormName() == "fichier" || p.FormName() == "" {
		return nil
	}
	// Le nom compte aussi : 5 champs vides au nom de 9 Mo gardaient 45 Mo
	// en mémoire (r.PostForm).
	nom := int64(len(p.FormName()))
	if nom > j.reste {
		return errChampsTrop
	}
	b, err := io.ReadAll(io.LimitReader(p, j.reste-nom+1))
	if err != nil {
		return err
	}
	if nom+int64(len(b)) > j.reste {
		return errChampsTrop
	}
	j.reste -= nom + int64(len(b))
	j.r.PostForm.Add(p.FormName(), string(b))
	if j.r.Form != nil {
		j.r.Form.Add(p.FormName(), string(b))
	}
	return nil
}

// Garder : lit les fichiers et les attache à l'objet tout juste créé. Rend
// la fin du message à montrer : rien (aucun fichier), « · 2 pièces
// jointes 📎 », ou l'erreur (l'objet, lui, est bien créé : on ne renvoie pas
// d'échec, sinon il serait créé deux fois).
//
// Les champs placés après les fichiers (le bouton cliqué, que htmx ajoute
// à la fin) sont rangés dans r.PostForm : appeler Garder avant de les lire.
func (j *JointsCreation) Garder(ctx context.Context, c *Contexte, module string, objet int64) string {
	if j.form == nil && j.mr == nil {
		return ""
	}
	a := j.a
	if _, modifier := a.droitsJoint(ctx, c, module, objet); !modifier {
		return " · ⚠️ Vous ne pouvez pas ajouter de pièce ici."
	}
	n := 0
	var err error
	if j.form != nil {
		for _, en := range j.form.File["fichier"] {
			var f multipart.File
			if f, err = en.Open(); err != nil {
				break
			}
			err = a.ajouterJoint(ctx, c, module, objet, en.Filename, f)
			_ = f.Close()
			if err != nil {
				break
			}
			n++
		}
	} else {
		p := j.suivant
		for err == nil {
			if p == nil {
				if p, err = j.mr.NextPart(); err != nil {
					if errors.Is(err, io.EOF) {
						err = nil
					}
					break
				}
			}
			if p.FormName() == "fichier" && p.FileName() != "" {
				if err = a.ajouterJoint(ctx, c, module, objet, p.FileName(), p); err == nil {
					n++
				}
				_ = p.Close()
			} else {
				err = j.lireChamp(p)
			}
			p = nil
		}
	}
	if n > 0 {
		a.Journal.Info("pièces jointes ajoutées", "module", module, "objet", objet, "nombre", n, "par", c.Membre.ID)
		a.Publier(c, module, "")
	}
	if err == nil {
		if n == 0 {
			return ""
		}
		return " · " + Pluriel(n, "pièce jointe", "pièces jointes") + " 📎"
	}
	statut, msg := messageJoint(err)
	if statut == http.StatusInternalServerError {
		a.Journal.Error("pièces jointes à la création", "module", module, "objet", objet, "erreur", err)
	}
	if n > 0 {
		msg = Pluriel(n, "pièce jointe gardée", "pièces jointes gardées") + ", puis : " + msg
	}
	return " · ⚠️ " + msg
}

// EchecCreation : le message pour une erreur de LireCreation.
func (a *App) EchecCreation(w http.ResponseWriter, r *http.Request, err error) {
	var trop *http.MaxBytesError
	if errors.Is(err, errChampsTrop) || errors.As(err, &trop) {
		a.Echec(w, r, http.StatusRequestEntityTooLarge, "Envoi trop gros : 5 fichiers de 10 Mo au plus.")
		return
	}
	a.Echec(w, r, http.StatusBadRequest, "Formulaire invalide.")
}
