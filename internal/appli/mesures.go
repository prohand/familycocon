// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime/metrics"
	"strings"
	"sync/atomic"
	"time"

	"familycocon/internal/base"
	"familycocon/internal/version"
)

// GET /metrics : l'état du serveur au format texte de Prometheus, écrit à la
// main (la bibliothèque officielle ajouterait plusieurs Mo au binaire).
//
// Protégé par FC_METRICS_JETON (« Authorization: Bearer … ») ; sans ce
// réglage, la page n'existe pas. Que des nombres : aucun nom de famille ni
// de membre, aucune adresse.

// compteurs : ce qui est compté depuis le démarrage.
type compteurs struct {
	requetes [6]atomic.Int64 // par classe de statut (2 : 2xx…)
	pushOK   atomic.Int64
	pushRate atomic.Int64
}

// compterRequete : statut 0 = réponse vide (200).
func (k *compteurs) compterRequete(statut int) {
	if statut == 0 {
		statut = http.StatusOK
	}
	if c := statut / 100; c >= 1 && c < len(k.requetes) {
		k.requetes[c].Add(1)
	}
}

// jetonMetrique : le bon jeton est présenté. Les empreintes ont toujours la
// même longueur : le temps de réponse ne dit rien du jeton.
func (a *App) jetonMetrique(r *http.Request) bool {
	genre, jeton, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	recu, attendu := sha256.Sum256([]byte(strings.TrimSpace(jeton))), sha256.Sum256([]byte(a.Config.JetonMetriques))
	return strings.EqualFold(genre, "Bearer") && subtle.ConstantTimeCompare(recu[:], attendu[:]) == 1
}

func (a *App) metriques(w http.ResponseWriter, r *http.Request) {
	if a.Config.JetonMetriques == "" {
		http.NotFound(w, r)
		return
	}
	if !a.jetonMetrique(r) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
		http.Error(w, "Jeton manquant ou invalide", http.StatusUnauthorized)
		return
	}
	ctx, annuler := context.WithTimeout(r.Context(), 5*time.Second)
	defer annuler()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(a.texteMetriques(ctx)))
}

// texteMetriques : toutes les mesures. Une mesure inconnue (jamais de
// sauvegarde…) n'est pas écrite, plutôt que d'inventer un zéro.
func (a *App) texteMetriques(ctx context.Context) string {
	var b strings.Builder
	entete := func(nom, genre, aide string) { fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", nom, aide, nom, genre) }
	jauge := func(nom, aide string, v int64) {
		entete(nom, "gauge", aide)
		fmt.Fprintf(&b, "%s %d\n", nom, v)
	}
	bool01 := func(v bool) int64 {
		if v {
			return 1
		}
		return 0
	}

	schema, err := base.VersionLue(ctx, a.DB)
	entete("familycocon_info", "gauge", "Version de l'application et du schema de la base.")
	fmt.Fprintf(&b, "familycocon_info{version=%q,schema=\"%d\"} 1\n", version.Version, schema)
	jauge("familycocon_base_ok", "1 si la base repond.", bool01(err == nil))
	jauge("familycocon_demarrage_timestamp_seconds", "Date de demarrage du serveur.", a.Demarre.Unix())
	if t := a.tailleBase(ctx); t > 0 {
		jauge("familycocon_base_octets", "Taille de la base.", t)
	}

	// Lecture sans arrêter le programme (contrairement à ReadMemStats).
	m := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/objects:bytes"}, {Name: "/sched/goroutines:goroutines"}}
	metrics.Read(m)
	for i, x := range []struct{ nom, aide string }{
		{"familycocon_memoire_octets", "Memoire demandee au systeme par Go."},
		{"familycocon_memoire_objets_octets", "Memoire occupee par les objets."},
		{"familycocon_goroutines", "Taches Go en cours."},
	} {
		if m[i].Value.Kind() == metrics.KindUint64 {
			jauge(x.nom, x.aide, int64(m[i].Value.Uint64())) // #nosec G115 -- des octets : loin de la limite
		}
	}
	jauge("familycocon_connexions_direct", "Pages ouvertes (temps reel).", int64(a.Direct.Nombre()))

	entete("familycocon_requetes_total", "counter", "Requetes par classe de statut, depuis le demarrage (5xx : erreurs).")
	for c := 1; c < len(a.compteurs.requetes); c++ {
		fmt.Fprintf(&b, "familycocon_requetes_total{classe=\"%dxx\"} %d\n", c, a.compteurs.requetes[c].Load())
	}
	entete("familycocon_notifications_total", "counter", "Notifications envoyees aux telephones, depuis le demarrage.")
	fmt.Fprintf(&b, "familycocon_notifications_total{resultat=\"ok\"} %d\n", a.compteurs.pushOK.Load())
	fmt.Fprintf(&b, "familycocon_notifications_total{resultat=\"echec\"} %d\n", a.compteurs.pushRate.Load())

	jauge("familycocon_sauvegarde_active", "1 si la sauvegarde automatique est reglee.", bool01(a.Config.SauvegardeA != ""))
	if e, ok := a.DerniereSauvegarde(ctx); ok {
		jauge("familycocon_sauvegarde_timestamp_seconds", "Date de la derniere sauvegarde automatique, reussie ou non.", e.Le)
		jauge("familycocon_sauvegarde_ok", "1 si la derniere sauvegarde a reussi.", bool01(e.OK))
		if e.OK {
			jauge("familycocon_sauvegarde_octets", "Taille de la derniere sauvegarde.", e.Taille)
		}
		if a.Config.S3 != nil && e.Distant != "" {
			jauge("familycocon_copie_distante_ok", "1 si la derniere copie hors de la maison est partie.", bool01(e.Distant == "ok"))
		}
	}
	if e, ok := a.dernierEssai(ctx); ok {
		jauge("familycocon_essai_restauration_timestamp_seconds", "Date du dernier essai de restauration.", e.Le)
		jauge("familycocon_essai_restauration_ok", "1 si la derniere sauvegarde essayee se relit.", bool01(e.OK))
	}
	return b.String()
}
