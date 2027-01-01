// SPDX-License-Identifier: GPL-3.0-or-later

package foyer

import (
	"context"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"familycocon/internal/appli"
	"familycocon/internal/donnees"
	"familycocon/internal/graphique"
	"familycocon/internal/suivi"
)

// Santé : une fiche par membre de la famille (réservé aux parents).
//   - rendez-vous et rappels (dentiste, vaccins, ophtalmo…) : échéances du
//     suivi, avec « C'est fait » qui écrit au carnet de santé ;
//   - taille et poids : une petite table (sante_mesures), la plus récente
//     en tête ;
//   - ordonnances, carnet de vaccination scanné : documents de la fiche.
// Les allergies et traitements restent sur la fiche urgence (lue par la
// baby-sitter) : la fiche santé y renvoie, sans les copier.
//
// L'objet du suivi est le membre lui-même (objet_id = son numéro) : rien
// à créer. Quand il quitte la famille, ses échéances, son carnet et ses
// mesures partent avec lui (AjouterDepart).

const modSante = "sante"

func (m *Module) brancherSante() {
	a := m.a
	a.Route("GET /sante", modSante, appli.Parent, m.listeSante)
	a.Route("GET /sante/{id}", modSante, appli.Parent, m.ficheSante)
	a.Route("POST /sante/{id}/mesures", modSante, appli.Parent, m.ajouterMesure)
	a.Route("POST /sante/mesures/{id}/supprimer", modSante, appli.Parent, m.supprimerMesure)

	m.s.Enregistrer(suivi.Objet{
		Module: modSante, Emoji: "🩺", Categorie: "sante",
		Modeles: []suivi.Modele{{Libelle: "Dentiste", Mois: 6}, {Libelle: "Médecin traitant", Mois: 12}, {Libelle: "Vaccin", Mois: 0},
			{Libelle: "Rappel de vaccin", Mois: 120}, {Libelle: "Ophtalmologue", Mois: 24}, {Libelle: "Pédiatre", Mois: 6},
			{Libelle: "Orthodontiste", Mois: 3}, {Libelle: "Gynécologue", Mois: 12}, {Libelle: "Kinésithérapeute", Mois: 0}},
		Nom: func(ctx context.Context, famille, id int64) (string, bool) {
			x, err := a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: id, FamilleID: famille})
			return x.Nom, err == nil
		},
		Noms: func(ctx context.Context, famille int64) (map[int64]string, error) {
			l, err := a.Q.MembresDeFamille(ctx, famille)
			noms := make(map[int64]string, len(l))
			for _, x := range l {
				noms[x.ID] = x.Nom
			}
			return noms, err
		},
		URL: func(id int64) string { return fmt.Sprintf("/sante/%d", id) },
	})
	a.AjouterResume(modSante, func(ctx context.Context, c *appli.Contexte) appli.Resume {
		alertes := m.alertes(ctx, c, modSante)
		l, err := a.Membres(ctx, c)
		if err != nil {
			return appli.Resume{}
		}
		for _, x := range l {
			if al := alertes[x.ID]; al != "" {
				return appli.Resume{Info: x.Nom + " : " + al, Badge: 1}
			}
		}
		return appli.Resume{Info: "Rendez-vous, vaccins"}
	})
	// Un membre qui quitte la famille : ses échéances, son carnet, ses
	// mesures et les documents de sa fiche partent avec lui. Il reste en
	// base (désactivé) : « ON DELETE CASCADE » ne joue pas, d'où les
	// requêtes ici.
	a.AjouterDepart(func(ctx context.Context, q *donnees.Queries, famille, membre int64) error {
		if err := q.SupprimerMesuresMembre(ctx, donnees.SupprimerMesuresMembreParams{FamilleID: famille, MembreID: membre}); err != nil {
			return err
		}
		if err := q.DetacherJointsObjet(ctx, donnees.DetacherJointsObjetParams{FamilleID: famille, Module: modSante, ObjetID: membre}); err != nil {
			return err
		}
		return m.s.SupprimerObjet(ctx, q, famille, modSante, membre)
	})
}

// LigneMesure : une mesure montrée sur la fiche.
type LigneMesure struct {
	ID            int64
	Jour, An      string // « 12/03 », « 2026 »
	Taille, Poids string // « 1,12 m », « 18,4 kg » (vides : pas mesuré)
	Age           string // âge à la date de la mesure (« 4 ans »)
}

// VueMesures : la partie « Taille et poids » de la fiche santé.
type VueMesures struct {
	MembreID   int64
	Aujourdhui string
	Lignes     []LigneMesure
	// Courbes de croissance (vides : moins de deux mesures).
	GTaille, GPoids template.HTML
	Revoir          string // « 5 cm de plus depuis que ses tailles de vêtements sont notées »
}

// grandiMm : au-delà, la fiche propose de revoir les tailles de vêtements.
const grandiMm = 40

// courbes : la taille et le poids dans le temps. l : la plus récente d'abord.
func (v *VueMesures) courbes(l []donnees.SanteMesure) {
	var taille, poids []graphique.Point
	for _, x := range slices.Backward(l) {
		j, err := time.Parse("2006-01-02", x.Jour)
		if err != nil {
			continue
		}
		if x.TailleMm > 0 {
			taille = append(taille, graphique.Point{Date: j, Valeur: float64(x.TailleMm)})
		}
		if x.PoidsG > 0 {
			poids = append(poids, graphique.Point{Date: j, Valeur: float64(x.PoidsG)})
		}
	}
	date := func(t time.Time) string { return t.Format("01/2006") }
	if len(taille) > 1 {
		v.GTaille = graphique.Evolution("Taille", taille, func(f float64) string { return metres(int64(f)) }, date)
	}
	if len(poids) > 1 {
		v.GPoids = graphique.Evolution("Poids", poids, func(f float64) string { return kilos(int64(f)) }, date)
	}
}

// grandi : ce que l'enfant a pris depuis que ses tailles de vêtements ont été
// notées (vide : pas assez, ou pas de tailles notées).
func grandi(l []donnees.SanteMesure, notees string) string {
	var avant, dernier int64
	for _, x := range l { // la plus récente d'abord
		if x.TailleMm == 0 {
			continue
		}
		if dernier == 0 {
			dernier = x.TailleMm
		}
		if x.Jour <= notees {
			avant = x.TailleMm
			break
		}
	}
	if avant == 0 || dernier-avant < grandiMm {
		return ""
	}
	return strconv.FormatInt((dernier-avant)/10, 10) + " cm de plus depuis que ses tailles de vêtements sont notées."
}

// metres : 1120 mm → « 1,12 m » ; 850 → « 85 cm ».
func metres(mm int64) string {
	if mm <= 0 {
		return ""
	}
	// Arrondi d'abord : 996 mm donnait « 100 cm » au lieu de « 1,00 m ».
	cm := (mm + 5) / 10
	if cm < 100 {
		return strconv.FormatInt(cm, 10) + " cm"
	}
	return fmt.Sprintf("%d,%02d m", cm/100, cm%100)
}

// kilos : 18400 g → « 18,4 kg ».
func kilos(g int64) string {
	if g <= 0 {
		return ""
	}
	d := (g + 50) / 100
	return fmt.Sprintf("%d,%d kg", d/10, d%10)
}

// lireDecimal : « 1,12 », « 112 », « 18.4 » → nombre × facteur, arrondi.
// Vide : 0. ok = faux si ce n'est pas un nombre.
func lireDecimal(s string, facteur float64) (int64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return 0, true
	}
	f, err := strconv.ParseFloat(s, 64)
	// « nan » et « inf » sont lus par ParseFloat : refusés aussi.
	if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) || f > 1e6 {
		return 0, false
	}
	return int64(f*facteur + 0.5), true
}

func (m *Module) listeSante(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	l, err := m.a.Membres(ctx, c)
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	v := vueListe{Titre: "Santé", Emoji: "🩺", Module: modSante,
		Vide: "Une fiche par membre : rendez-vous et vaccins rappelés, taille et poids."}
	alertes := m.alertes(ctx, c, modSante)
	for _, x := range l {
		detail := age(x.Naissance, c.Maintenant())
		v.Elements = append(v.Elements, Element{URL: fmt.Sprintf("/sante/%d", x.ID), Membre: &x, Nom: x.Nom, Detail: detail, Alerte: alertes[x.ID]})
	}
	m.a.Afficher(w, r, c, "foyer/liste", "Santé", modSante, v)
}

func (m *Module) ficheSante(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: idDe(r), FamilleID: c.Famille.ID})
	if err != nil {
		m.a.PageErreur(w, r, c, http.StatusNotFound, "Membre introuvable", "Ce membre ne fait plus partie de la famille.")
		return
	}
	v := vueFiche{Retour: "/sante", TitreRetour: "Santé", Emoji: "🩺", Nom: x.Nom, Sous: age(x.Naissance, c.Maintenant()),
		TitreSuivi: "Rendez-vous à venir", TitreCarnet: "Carnet de santé"}
	l, err := m.a.Q.MesuresMembre(ctx, donnees.MesuresMembreParams{FamilleID: c.Famille.ID, MembreID: x.ID})
	if err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	vm := &VueMesures{MembreID: x.ID, Aujourdhui: c.Maintenant().Format("2006-01-02")}
	naissance, errN := time.Parse("2006-01-02", x.Naissance)
	for _, me := range l {
		lm := LigneMesure{ID: me.ID, Taille: metres(me.TailleMm), Poids: kilos(me.PoidsG)}
		if j, err := time.Parse("2006-01-02", me.Jour); err == nil {
			lm.Jour, lm.An = j.Format("02/01"), j.Format("2006")
			if errN == nil && !j.Before(naissance) {
				lm.Age = age(x.Naissance, j)
			}
		}
		vm.Lignes = append(vm.Lignes, lm)
	}
	vm.courbes(l)
	if x.Role != appli.RoleParent {
		tailles, err := m.a.Q.TaillesFamille(ctx, c.Famille.ID)
		if err != nil {
			m.a.ErreurInterne(w, r, err)
			return
		}
		if i := slices.IndexFunc(tailles, func(t donnees.Taille) bool { return t.MembreID == x.ID }); i >= 0 {
			vm.Revoir = grandi(l, c.Heure(tailles[i].ModifieLe).Format("2006-01-02"))
		}
	}
	v.Mesures = vm
	m.afficherFiche(w, r, c, modSante, x.ID, v)
}

// mesuresMax : mesures par membre (garde-fou). Pas plus que la fiche n'en
// montre (LIMIT 200 de MesuresMembre) : au-delà, les plus anciennes, cachées,
// ne pouvaient plus être supprimées.
const mesuresMax = 200

func (m *Module) ajouterMesure(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	ctx := r.Context()
	x, err := m.a.Q.MembreParID(ctx, donnees.MembreParIDParams{ID: idDe(r), FamilleID: c.Famille.ID})
	if err != nil {
		m.a.Echec(w, r, http.StatusNotFound, "Membre introuvable.")
		return
	}
	jour := r.PostFormValue("jour")
	if t, err := time.Parse("2006-01-02", jour); err != nil || jour > c.Maintenant().Format("2006-01-02") || t.Year() < 1900 {
		m.a.Echec(w, r, http.StatusBadRequest, "Date invalide.")
		return
	}
	// Taille en centimètres (« 112 », « 112,5 »), poids en kilos (« 18,4 »).
	taille, ok1 := lireDecimal(r.PostFormValue("taille"), 10)
	poids, ok2 := lireDecimal(r.PostFormValue("poids"), 1000)
	if !ok1 || !ok2 || taille > 2600 || poids > 350000 {
		m.a.Echec(w, r, http.StatusBadRequest, "Taille (en cm) ou poids (en kg) invalide.")
		return
	}
	// « 1,12 » tapé en mètres dans le champ en centimètres : 11 mm notés.
	if taille > 0 && taille < 200 {
		m.a.Echec(w, r, http.StatusBadRequest, "La taille se note en centimètres (ex. : 112).")
		return
	}
	if taille == 0 && poids == 0 {
		m.a.Echec(w, r, http.StatusBadRequest, "Notez la taille, le poids, ou les deux.")
		return
	}
	if n, err := m.a.Q.CompterMesuresMembre(ctx, donnees.CompterMesuresMembreParams{FamilleID: c.Famille.ID, MembreID: x.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	} else if n >= mesuresMax {
		m.a.Echec(w, r, http.StatusBadRequest, fmt.Sprintf("%d mesures au plus : supprimez les plus anciennes.", mesuresMax))
		return
	}
	// Double envoi : la même mesure, notée il y a quelques secondes, n'est pas
	// répétée. Vérifié et écrit d'un bloc.
	if err := m.a.Transaction(ctx, func(q *donnees.Queries) error {
		l, err := q.MesuresMembre(ctx, donnees.MesuresMembreParams{FamilleID: c.Famille.ID, MembreID: x.ID})
		if err != nil {
			return err
		}
		maintenant := time.Now().Unix()
		for _, y := range l {
			if y.Jour == jour && y.TailleMm == taille && y.PoidsG == poids && y.CreeLe >= maintenant-10 {
				return nil
			}
		}
		_, err = q.AjouterMesure(ctx, donnees.AjouterMesureParams{FamilleID: c.Famille.ID, MembreID: x.ID, Jour: jour,
			TailleMm: taille, PoidsG: poids, CreeLe: maintenant})
		return err
	}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, modSante, "")
	m.a.Flash(w, "Mesure notée 📏")
	m.a.Rediriger(w, r, fmt.Sprintf("/sante/%d", x.ID))
}

func (m *Module) supprimerMesure(w http.ResponseWriter, r *http.Request, c *appli.Contexte) {
	if err := m.a.Q.SupprimerMesure(r.Context(), donnees.SupprimerMesureParams{ID: idDe(r), FamilleID: c.Famille.ID}); err != nil {
		m.a.ErreurInterne(w, r, err)
		return
	}
	m.a.Publier(c, modSante, "")
	m.a.Flash(w, "Mesure retirée")
	retour := "/sante"
	if id, err := strconv.ParseInt(r.PostFormValue("membre"), 10, 64); err == nil && id > 0 {
		retour = fmt.Sprintf("/sante/%d", id)
	}
	m.a.Rediriger(w, r, retour)
}
