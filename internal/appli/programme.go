// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import (
	"context"
	"sort"
	"time"
)

// Programme : ce qui attend la personne qui garde les enfants (page de la
// baby-sitter, internal/urgence/soiree.go) : l'heure du judo, le dîner, les
// médicaments. Chaque module donne ses lignes, et seulement ce qui concerne
// les enfants : cette page est lue sans compte.

// LigneProgramme : une ligne du programme.
type LigneProgramme struct {
	Quand time.Time // sert à trier et à ranger par jour
	Heure string    // « 18 h 30 » (vide : dans la journée)
	Emoji string
	Texte string
	Note  string
	Fait  bool // médicament déjà donné
}

// ProgrammeFunc : les lignes d'un module, de debut à fin.
type ProgrammeFunc func(ctx context.Context, c *Contexte, debut, fin time.Time) ([]LigneProgramme, error)

// AjouterProgramme : le module donne ses lignes.
func (a *App) AjouterProgramme(module string, f ProgrammeFunc) { a.programmes[module] = f }

// Programme : les lignes de ces modules, dans l'ordre des heures. c : le
// parent qui a fait le lien. Un module coupé ne donne rien.
func (a *App) Programme(ctx context.Context, c *Contexte, debut, fin time.Time, modules ...string) ([]LigneProgramme, error) {
	var out []LigneProgramme
	for _, module := range modules {
		f := a.programmes[module]
		if f == nil || !c.Voit(module) {
			continue
		}
		l, err := f(ctx, c, debut, fin)
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Quand.Before(out[j].Quand) })
	return out, nil
}
