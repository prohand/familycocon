// SPDX-License-Identifier: GPL-3.0-or-later

// Package wifi : le Wi-Fi des invités, en QR code. Le téléphone de l'invité
// le scanne avec son appareil photo et se connecte, sans rien taper.
//
// Droits : toute la famille montre le code ; seuls les parents le changent.
// La clé n'est jamais écrite dans le journal ni dans l'export de la famille.
package wifi

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"strings"

	"rsc.io/qr"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
)

// Bornes fixées par la norme Wi-Fi (en octets).
const (
	nomMax = 32
	cleMin = 8
	cleMax = 63
)

// Module : la page du Wi-Fi.
type Module struct{ a *appli.App }

// Brancher ajoute la page.
func Brancher(a *appli.App) {
	m := &Module{a: a}
	a.Route("GET /wifi", "", appli.Membre, m.page)
	a.Route("POST /wifi", "", appli.Parent, m.enregistrer)
	a.Route("POST /wifi/supprimer", "", appli.Parent, m.supprimer)
}

// proteger : les caractères qui ont un sens dans le code (\ ; , " :).
var proteger = strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `"`, `\"`, `:`, `\:`)

// Code : le texte du QR code, compris par Android et iOS.
func Code(x donnees.Wifi) string {
	s := "WIFI:"
	if x.Cle == "" {
		s += "T:nopass;S:" + proteger.Replace(x.Nom) + ";"
	} else {
		s += "T:WPA;S:" + proteger.Replace(x.Nom) + ";P:" + proteger.Replace(x.Cle) + ";"
	}
	if x.Cache == 1 {
		s += "H:true;"
	}
	return s + ";"
}

type vue struct {
	W              donnees.Wifi
	Note           bool // un réseau est noté
	QR             template.URL
	NomMax, CleMax int
}

func (m *Module) page(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	x, err := m.a.Q.WifiFamille(r.Context(), c.Famille.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vue{W: x, Note: err == nil, NomMax: nomMax, CleMax: cleMax}
	if v.Note {
		code, err := qr.Encode(Code(x), qr.M)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		code.Scale = 8
		v.QR = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())) // #nosec G203 -- image produite ici
	}
	m.a.Afficher(w, r, c, "wifi/page", "Wi-Fi des invités", "", v)
}

func (m *Module) enregistrer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	// Espaces gardés : ils comptent dans un nom de réseau comme dans une clé.
	x := donnees.EnregistrerWifiParams{FamilleID: c.Famille.ID, Nom: r.PostFormValue("nom"), Cle: r.PostFormValue("cle")}
	if r.PostFormValue("cache") == "1" {
		x.Cache = 1
	}
	switch {
	case strings.TrimSpace(x.Nom) == "" || len(x.Nom) > nomMax:
		m.a.Echec(w, r, http.StatusBadRequest, "Nom du réseau : 32 caractères au plus (un accent compte double).")
		return
	case x.Cle != "" && (len(x.Cle) < cleMin || len(x.Cle) > cleMax):
		m.a.Echec(w, r, http.StatusBadRequest, "Mot de passe du Wi-Fi : de 8 à 63 caractères (vide : réseau ouvert).")
		return
	case strings.ContainsAny(x.Nom+x.Cle, "\r\n\x00"):
		m.a.Echec(w, r, http.StatusBadRequest, "Nom ou mot de passe invalide.")
		return
	}
	if err := m.a.Q.EnregistrerWifi(r.Context(), x); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Wi-Fi enregistré ✓")
	m.a.Rediriger(w, r, "/wifi")
}

func (m *Module) supprimer(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if err := m.a.Q.SupprimerWifi(r.Context(), c.Famille.ID); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Flash(w, "Wi-Fi oublié")
	m.a.Rediriger(w, r, "/wifi")
}
