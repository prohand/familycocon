// SPDX-License-Identifier: GPL-3.0-or-later

package agenda

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// Agendas externes piégés (2 Mo, la taille maximale) : ni trop de mémoire,
// ni trop de processeur.
func TestICSPiege(t *testing.T) {
	lieu, _ := time.LoadLocation("Europe/Paris")
	ici := time.Now()
	remplir := func(s string) string { return strings.Repeat(s, icsTailleMax/len(s)) }
	for nom, corps := range map[string]string{
		"fuseau cherché à chaque date": "BEGIN:VEVENT\nDTSTART:20260101\n" + remplir("EXDATE;TZID=America/Argentina/Buenos_Aires:"+strings.Repeat(",", 60000)+"\n"),
		"fuseaux inconnus":             "BEGIN:VEVENT\n" + remplir("DTSTART;TZID=Xx/Yy:20260101T100000\n"),
		"paramètres inutiles":          remplir("UID;A=B:\n"),
		"propriété pleine de « ; »":    remplir("UID" + strings.Repeat(";", 60000) + ":\n"),
		"lignes très courtes":          remplir("UID:\n"),
	} {
		var avant, apres runtime.MemStats
		runtime.ReadMemStats(&avant)
		debut := time.Now()
		if _, err := lireICS(strings.NewReader("BEGIN:VCALENDAR\n"+corps), lieu, ici.AddDate(0, -3, 0), ici.AddDate(0, 18, 0)); err != nil {
			t.Errorf("%s : %v", nom, err)
		}
		duree := time.Since(debut)
		runtime.ReadMemStats(&apres)
		mo := (apres.TotalAlloc - avant.TotalAlloc) >> 20
		t.Logf("%s : %s, %d Mo", nom, duree, mo)
		if duree > 5*time.Second || mo > 120 {
			t.Errorf("%s : %s, %d Mo de mémoire demandés", nom, duree, mo)
		}
	}
}

// Les fuseaux gardés en mémoire ne changent pas l'heure lue.
func TestICSFuseaux(t *testing.T) {
	lieu, _ := time.LoadLocation("Europe/Paris")
	fz := fuseaux{}
	for range 2 {
		for tz, attendu := range map[string]string{"America/New_York": "16:00", "Inconnu/Ici": "10:00", "": "10:00"} {
			if x, _, ok := dateICS(ligneICS{fuseau: tz, valeur: "20260115T100000"}, lieu, fz); !ok || x.Format("15:04") != attendu {
				t.Errorf("%q : %s, attendu %s", tz, x.Format("15:04"), attendu)
			}
		}
	}
	if _, ok := decouperICS("DTSTART;tzid=\"Europe/Paris\";VALUE=DATE:20260101"); !ok {
		t.Error("paramètres refusés")
	}
}
