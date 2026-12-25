// SPDX-License-Identifier: GPL-3.0-or-later

package fetes

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/texte"
)

// Répondre à une invitation, sans compte.
//
// Sécurité :
//   - le lien porte un jeton de 256 bits, impossible à deviner, pas écrit au
//     journal ; il s'arrête le lendemain de la fête, ou quand un parent le coupe ;
//   - la page montre la fête, jamais la liste des invités ni leurs réponses ;
//   - une réponse ne remplace jamais celle d'un autre : même nom, déjà
//     répondu, elle est ajoutée et le parent voit « en double ? » ;
//   - 80 invités par fête, 20 envois par quart d'heure et par adresse.

const (
	seuilReponses = 20
	// memeReponse : la même réponse, mot pour mot, dans ce délai (secondes),
	// est un double envoi.
	memeReponse = 15 * 60
)

var errComplet = errors.New("liste complète")

type vueReponse struct {
	F                                 donnees.Fete
	Famille, Quand, Avant             string
	X                                 donnees.FeteInvite // ce qui a été tapé
	Choisi                            bool
	Erreur                            string
	Merci                             string // « oui », « non » : réponse notée
	NomMax, AllergMax, TelMax, MotMax int
}

// fete : la fête de ce lien, et un contexte sans membre. Sinon, une page dit
// que le lien ne marche plus.
func (m *Module) fete(w http.ResponseWriter, r *http.Request) (donnees.Fete, *appli.Contexte, bool) {
	// Jamais dans un moteur de recherche, jamais gardée, et l'adresse secrète
	// n'est donnée à aucun autre site. « same-origin » et pas « no-referrer » :
	// avec celui-ci, un ancien téléphone envoie le formulaire sans dire d'où
	// il vient (Origin: null), et la réponse serait refusée.
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	perdu := func() (donnees.Fete, *appli.Contexte, bool) {
		m.a.PageErreur(w, r, nil, http.StatusNotFound, "Ce lien ne marche plus", "La fête est passée, ou le lien a été coupé. Voyez avec les parents qui vous ont invités.")
		return donnees.Fete{}, nil, false
	}
	jeton := r.PathValue("jeton")
	if b, err := base64.RawURLEncoding.DecodeString(jeton); err != nil || len(b) != 32 {
		return perdu()
	}
	f, err := m.a.Q.FeteParJeton(r.Context(), jeton)
	if err != nil {
		return perdu()
	}
	famille, err := m.a.Q.FamilleParID(r.Context(), f.FamilleID)
	if err != nil {
		return perdu()
	}
	c := m.a.NouveauContexte(donnees.Membre{FamilleID: famille.ID}, famille, "", nil)
	if !c.Actif(mod) || f.Jour < aujourdhui(c) {
		return perdu()
	}
	return f, c, true
}

func (m *Module) montrerReponse(w http.ResponseWriter, r *http.Request, c *appli.Contexte, f donnees.Fete, statut int, v vueReponse) {
	v.F, v.Famille, v.Quand = f, c.Famille.Nom, quand(f, c)
	v.NomMax, v.AllergMax, v.TelMax, v.MotMax = nomMax, allergMax, telMax, motMax
	if f.ReponseAvant != "" {
		v.Avant = appli.Minuscule(appli.DateLongueAn(jourDe(f.ReponseAvant, c.Lieu), c.Maintenant()))
	}
	vue := m.a.NouvelleVue(w, r, nil, "Invitation", "")
	vue.Donnees = v
	if err := m.a.Gabarits.Executer(w, statut, "fetes/reponse", "base.html", vue); err != nil {
		m.a.ErreurInterne(w, r, err)
	}
}

func (m *Module) pageReponse(w http.ResponseWriter, r *http.Request) {
	f, c, ok := m.fete(w, r)
	if !ok {
		return
	}
	v := vueReponse{}
	if x := r.URL.Query().Get("merci"); x == "oui" || x == "non" {
		v.Merci = x
	}
	m.montrerReponse(w, r, c, f, http.StatusOK, v)
}

// repondre : POST du formulaire public. L'envoi depuis un autre site est
// déjà refusé (appli.Envelopper).
func (m *Module) repondre(w http.ResponseWriter, r *http.Request) {
	f, c, ok := m.fete(w, r)
	if !ok {
		return
	}
	x, msg := lireInvite(r)
	if msg == "" && x.Reponse == attend {
		msg = "Dites si l'enfant vient ou non."
	}
	if msg != "" {
		m.montrerReponse(w, r, c, f, http.StatusBadRequest, vueReponse{X: x, Erreur: msg})
		return
	}
	fin, _, ok := m.a.Limiteur.Essayer(time.Now(), appli.Limite{Cle: "fete|" + appli.CleIP(m.a.IPClient(r)), Seuil: seuilReponses})
	if !ok {
		m.montrerReponse(w, r, c, f, http.StatusTooManyRequests, vueReponse{X: x, Erreur: "Trop d'envois. Réessayez dans un quart d'heure."})
		return
	}
	fin(true) // chaque envoi compte
	nom, deja, err := m.noterReponse(r.Context(), f, x)
	switch {
	case errors.Is(err, errComplet):
		m.montrerReponse(w, r, c, f, http.StatusBadRequest, vueReponse{X: x, Erreur: "La liste est pleine : répondez directement aux parents."})
		return
	case err != nil:
		m.a.Journal.Error("réponse à une fête", "erreur", err)
		m.montrerReponse(w, r, c, f, http.StatusInternalServerError, vueReponse{X: x, Erreur: "Petit souci : réessayez dans un instant."})
		return
	}
	nouvelle, merci := nom+" vient à « "+f.Titre+" » 🎉", "oui"
	if x.Reponse == vientPas {
		nouvelle, merci = nom+" ne vient pas à « "+f.Titre+" »", "non"
	}
	if !deja {
		m.a.SignalerParents(r.Context(), c, mod, nouvelle, adresse(f.ID))
	}
	http.Redirect(w, r, "/fete/"+f.Jeton+"?merci="+merci, http.StatusSeeOther)
}

// noterReponse : l'invité du même nom qui n'a pas encore répondu ; sinon, une
// nouvelle ligne. Rend le nom gardé dans la liste. deja : cette réponse est
// déjà notée (double envoi), rien n'est écrit.
func (m *Module) noterReponse(ctx context.Context, f donnees.Fete, x donnees.FeteInvite) (nom string, deja bool, err error) {
	nom = x.Nom
	err = m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.InvitesFete(ctx, f.ID)
		if err != nil {
			return err
		}
		maintenant := time.Now().Unix()
		for _, i := range l {
			// Une allergie ou un téléphone laissés vides ont pu garder ce que le parent savait.
			if i.Reponse == x.Reponse && i.ReponduLe > maintenant-memeReponse && texte.Plier(i.Nom) == texte.Plier(x.Nom) &&
				i.Allergies == premier(x.Allergies, i.Allergies) && i.Tel == premier(x.Tel, i.Tel) && i.Mot == x.Mot {
				nom, deja = i.Nom, true
				return nil
			}
		}
		for _, i := range l {
			if i.Reponse == attend && texte.Plier(i.Nom) == texte.Plier(x.Nom) {
				nom = i.Nom
				return q.ModifierInvite(ctx, donnees.ModifierInviteParams{Nom: i.Nom, Reponse: x.Reponse, Allergies: premier(x.Allergies, i.Allergies),
					Tel: premier(x.Tel, i.Tel), Mot: x.Mot, ReponduLe: maintenant, ID: i.ID, FeteID: f.ID})
			}
		}
		if len(l) >= invitesMax {
			return errComplet
		}
		return q.CreerInvite(ctx, donnees.CreerInviteParams{FeteID: f.ID, Nom: x.Nom, Reponse: x.Reponse, Allergies: x.Allergies, Tel: x.Tel, Mot: x.Mot,
			ReponduLe: maintenant, CreeLe: maintenant})
	})
	return nom, deja, err
}

// premier : le premier texte non vide.
func premier(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
