// SPDX-License-Identifier: GPL-3.0-or-later

package appli

import "html/template"

// Icônes des modules, dessinées pour FamilyCocon (SVG écrit dans la page,
// ~0,5 Ko chacune, aucun fichier à charger). Un emoji change d'aspect
// d'un téléphone à l'autre (iPhone, Android, Windows) ; ces dessins sont
// les mêmes partout. Ils remplacent l'emoji du module là où il est montré
// par {{emoji …}} : tuiles, barre du bas, page Ajouter, titres de page.
//
// Style commun : carré de 64, aplats de couleur, coins arrondis. Les traits
// foncés (roues, poignées…) ont la classe « it » (trait) ou « ip » (plein) :
// leur couleur suit le thème (variable --icone-trait dans app.css), pour
// rester visibles en sombre.

// debut : l'ouverture commune de toutes les icônes.
const debut = `<svg class="icone" viewBox="0 0 64 64" aria-hidden="true" focusable="false">`

// dessin : une icône complète à partir de son contenu.
func dessin(contenu string) template.HTML {
	return template.HTML(debut + contenu + `</svg>`) // #nosec G203 -- dessins fixes écrits ici
}

// Couleurs communes (les mêmes que l'appli : corail, jaune, vert, bleu…).
// Écrites en dur dans les dessins ci-dessous pour rester lisibles :
//   corail #E8735A, jaune #FFC94A, vert #5DAE48, bleu #4A90E2,
//   violet #9B6BD6, brun #B07A4F, gris #8A94A6, clair #D6DCE6.

var iconesModules = map[string]template.HTML{
	// Courses : un chariot avec une pomme et une orange.
	"🛒": dessin(`<circle cx="31" cy="15" r="7" fill="#E8735A"/><circle cx="43" cy="16" r="6" fill="#FFC94A"/>` +
		`<path d="M17 20h40l-6 21H21z" fill="#5DAE48"/>` +
		`<path class="it" d="M5 10h8l7 31h31" fill="none" stroke-width="4.5" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<circle class="ip" cx="24" cy="52" r="5"/><circle class="ip" cx="47" cy="52" r="5"/>`),
	// Agenda : une page de calendrier, un jour entouré.
	"🗓️": dessin(`<rect x="6" y="10" width="52" height="48" rx="8" fill="#fff" stroke="#D6DCE6" stroke-width="2"/>` +
		`<path d="M6 18a8 8 0 0 1 8-8h36a8 8 0 0 1 8 8v7H6z" fill="#4A90E2"/>` +
		`<rect class="ip" x="17" y="4" width="5" height="13" rx="2.5"/><rect class="ip" x="42" y="4" width="5" height="13" rx="2.5"/>` +
		`<g fill="#D6DCE6"><rect x="12" y="31" width="8" height="7" rx="2"/><rect x="22.7" y="31" width="8" height="7" rx="2"/><rect x="44" y="31" width="8" height="7" rx="2"/>` +
		`<rect x="12" y="44" width="8" height="7" rx="2"/><rect x="22.7" y="44" width="8" height="7" rx="2"/><rect x="33.3" y="44" width="8" height="7" rx="2"/></g>` +
		`<rect x="33.3" y="31" width="8" height="7" rx="2" fill="#E8735A"/>`),
	// Tâches : une case cochée.
	"✅": dessin(`<rect x="6" y="6" width="52" height="52" rx="14" fill="#5DAE48"/>` +
		`<path d="M18 33l10 10 18-21" fill="none" stroke="#fff" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/>`),
	// Minuteur : un chronomètre (celui d'Android est si pâle qu'il semble éteint).
	"⏱️": dessin(`<rect x="26" y="3" width="12" height="7" rx="2.5" fill="#E8735A"/><circle cx="32" cy="36" r="21" fill="#fff" stroke="#E8735A" stroke-width="6"/>` +
		`<path class="it" d="M32 24v12l8 5" fill="none" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/>`),
	// Menus : une assiette, une fourchette et un couteau.
	"🍽️": dessin(`<circle cx="32" cy="34" r="19" fill="#fff" stroke="#D6DCE6" stroke-width="2"/><circle cx="32" cy="34" r="12" fill="#FFE7B8"/>` +
		`<path d="M5 8v10a4 4 0 0 0 8 0V8M9 8v50" fill="none" stroke="#8A94A6" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<path d="M57 8c-5 4-6 13-6 21h6z" fill="#8A94A6"/><path d="M57 8v50" stroke="#8A94A6" stroke-width="3.5" stroke-linecap="round"/>`),
	// Budget : un billet et une pièce en euros.
	"💶": dessin(`<rect x="3" y="12" width="42" height="28" rx="5" fill="#5DAE48" transform="rotate(-8 24 26)"/>` +
		`<circle cx="24" cy="26" r="6" fill="#8FD07A" transform="rotate(-8 24 26)"/>` +
		`<circle cx="40" cy="39" r="18" fill="#FFC94A" stroke="#E0A526" stroke-width="3"/>` +
		`<path d="M46 32.3A9 9 0 1 0 46 45.7" fill="none" stroke="#9A6A12" stroke-width="3.5" stroke-linecap="round"/>` +
		`<path d="M30 36.5h11M30 41.5h11" stroke="#9A6A12" stroke-width="3" stroke-linecap="round"/>`),
	// Abonnements : un écran avec le bouton lecture.
	"📺": dessin(`<path class="it" d="M24 5l8 9 8-9" fill="none" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<rect x="5" y="15" width="54" height="37" rx="8" fill="#9B6BD6"/><rect x="10" y="20" width="44" height="27" rx="4" fill="#3B3F4A"/>` +
		`<path d="M28 26v15l12-7.5z" fill="#fff"/><rect class="ip" x="22" y="54" width="20" height="5" rx="2.5"/>`),
	// Espace enfants : une étoile.
	"⭐": dessin(`<path d="M32.0 6.0L39.1 24.3L58.6 25.3L43.4 37.7L48.5 56.7L32.0 46.0L15.5 56.7L20.6 37.7L5.4 25.3L24.9 24.3z" fill="#FFC94A" stroke="#E0A526" stroke-width="3" stroke-linejoin="round"/>` +
		`<path d="M25 33l2.5-5" stroke="#fff" stroke-width="3" stroke-linecap="round" opacity=".7"/>`),
	// Habitudes : une jeune pousse dans son pot.
	"🌱": dessin(`<path d="M32 42V22" stroke="#3F8A30" stroke-width="4.5" stroke-linecap="round"/>` +
		`<path d="M32 28C18 28 11 21 10 8c14 0 22 7 22 20z" fill="#5DAE48"/><path d="M32 24c0-10 7-16 21-16 0 11-8 17-21 16z" fill="#8FD07A"/>` +
		`<rect x="13" y="40" width="38" height="8" rx="3" fill="#C2573F"/><path d="M17 48h30l-3.5 11h-23z" fill="#E8735A"/>`),
	// Emploi du temps : un cartable.
	"🎒": dessin(`<path class="it" d="M24 14v-3a8 8 0 0 1 16 0v3" fill="none" stroke-width="4" stroke-linecap="round"/>` +
		`<rect x="11" y="13" width="42" height="46" rx="12" fill="#4A90E2"/><path d="M11 25a12 12 0 0 1 12-12h18a12 12 0 0 1 12 12v5c-6 5-13 7-21 7s-15-2-21-7z" fill="#7FB2EE"/>` +
		`<rect x="18" y="40" width="28" height="14" rx="4" fill="#FFC94A"/><rect class="ip" x="28" y="32" width="8" height="11" rx="3"/>`),
	// Sondages : une urne et son bulletin.
	"🗳️": dessin(`<path d="M22 6h20v26H22z" fill="#fff" stroke="#D6DCE6" stroke-width="2"/><path d="M27 17l4 4 7-9" fill="none" stroke="#5DAE48" stroke-width="4" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<path d="M12 26h40l5 10H7z" fill="#B58AE3"/><rect x="7" y="35" width="50" height="23" rx="5" fill="#9B6BD6"/><rect class="ip" x="17" y="29" width="30" height="4" rx="2"/>`),
	// Réserves : un flocon sur un congélateur.
	"🧊": dessin(`<rect x="12" y="4" width="40" height="54" rx="8" fill="#4A90E2"/><path d="M12 24h40v-12a8 8 0 0 0-8-8H20a8 8 0 0 0-8 8z" fill="#9CCBF7"/>` +
		`<rect class="ip" x="17" y="12" width="4" height="8" rx="2"/><rect class="ip" x="17" y="29" width="4" height="11" rx="2"/>` +
		`<path d="M36 31v20M27.3 36l17.4 10M44.7 36L27.3 46" stroke="#fff" stroke-width="3.5" stroke-linecap="round"/>`),
	// Compteurs : un cadran et ses chiffres.
	"🔢": dessin(`<circle cx="32" cy="32" r="27" fill="#8A94A6"/><circle cx="32" cy="32" r="21" fill="#fff"/>` +
		`<path d="M18 28a14.5 14.5 0 0 1 28 0" fill="none" stroke="#5DAE48" stroke-width="5" stroke-linecap="round"/><path d="M32 30l8-9" stroke="#E8735A" stroke-width="4" stroke-linecap="round"/>` +
		`<rect x="17" y="35" width="30" height="11" rx="3" fill="#3B3F4A"/><path d="M27 35v11M37 35v11" stroke="#fff" stroke-width="1.5"/><path d="M22 38v5M32 38v5M42 38v5" stroke="#FFC94A" stroke-width="2.5" stroke-linecap="round"/>`),
	// Prêts : un marteau et deux flèches, aller et retour.
	"🤝": dessin(`<path d="M8 20h38M38 11l10 9-10 9" fill="none" stroke="#5DAE48" stroke-width="6" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<path d="M56 45H18M26 36l-10 9 10 9" fill="none" stroke="#E8735A" stroke-width="6" stroke-linecap="round" stroke-linejoin="round"/>`),
	// Frais : une pièce qui revient.
	"💸": dessin(`<path d="M12 40a23 23 0 1 0 4-23" fill="none" stroke="#5DAE48" stroke-width="6" stroke-linecap="round"/><path d="M19 5l-5 13 14 3" fill="none" stroke="#5DAE48" stroke-width="6" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<circle cx="33" cy="32" r="14" fill="#FFC94A"/><path d="M39 26a8 8 0 1 0 0 12M24 30h10M24 34.5h9" fill="none" stroke="#B07A1E" stroke-width="3" stroke-linecap="round"/>`),
	// Nounou : un biberon.
	"🍼": dessin(`<g transform="rotate(28 32 32)"><path d="M27 12c0-4 2-9 5-9s5 5 5 9z" fill="#F29A86"/><rect x="21" y="11" width="22" height="8" rx="3" fill="#E86A92"/>` +
		`<rect x="19" y="19" width="26" height="42" rx="9" fill="#fff" stroke="#D6DCE6" stroke-width="2"/><path d="M20 34h24v18a8 8 0 0 1-8 8h-8a8 8 0 0 1-8-8z" fill="#CFE6FA"/>` +
		`<path d="M38 27h6M38 35h6M38 43h6M38 51h6" stroke="#8A94A6" stroke-width="2.5" stroke-linecap="round"/></g>`),
	// Poubelles : un bac à roulettes.
	"🗑️": dessin(`<path d="M14 22h36l-4 34a4 4 0 0 1-4 3H22a4 4 0 0 1-4-3z" fill="#5DAE48"/><rect x="9" y="13" width="46" height="10" rx="4" fill="#3F8A31"/><rect x="25" y="6" width="14" height="8" rx="3" fill="#3F8A31"/>` +
		`<path d="M26 31v19M38 31v19" stroke="#CFEAC3" stroke-width="4" stroke-linecap="round"/>`),
	// Colis : un carton et son ruban.
	"📦": dessin(`<rect x="7" y="18" width="50" height="39" rx="5" fill="#C99463"/><path d="M12 7h40l5 13H7z" fill="#E0B283"/>` +
		`<path d="M26 7h12v24l-6-4-6 4z" fill="#FFC94A"/><path d="M15 48h13" stroke="#8F6238" stroke-width="4" stroke-linecap="round"/>`),
	// Rangement : un meuble à trois tiroirs.
	"🗄️": dessin(`<rect x="10" y="5" width="44" height="54" rx="6" fill="#4A6FB5"/><rect x="15" y="10" width="34" height="13" rx="3" fill="#CFE0FA"/><rect x="15" y="26" width="34" height="13" rx="3" fill="#CFE0FA"/>` +
		`<rect x="15" y="42" width="34" height="13" rx="3" fill="#CFE0FA"/><path d="M27 16.5h10M27 32.5h10M27 48.5h10" stroke="#4A6FB5" stroke-width="4" stroke-linecap="round"/>`),
	// Médicaments : une gélule et un comprimé.
	"💊": dessin(`<g transform="rotate(-40 27 30)"><rect x="4" y="19" width="46" height="22" rx="11" fill="#fff" stroke="#D6DCE6" stroke-width="2"/><path d="M27 19H15a11 11 0 0 0 0 22h12z" fill="#E8735A"/></g>` +
		`<circle cx="47" cy="46" r="12" fill="#FFC94A"/><path d="M40 50l14-8" stroke="#E0A526" stroke-width="3.5" stroke-linecap="round"/>`),
	// Cadeaux : un paquet et son nœud.
	"🎁": dessin(`<path d="M32 18c-4-12-18-13-18-5 0 5 8 6 18 5zm0 0c4-12 18-13 18-5 0 5-8 6-18 5z" fill="none" stroke="#FFC94A" stroke-width="5" stroke-linejoin="round"/>` +
		`<rect x="9" y="28" width="46" height="30" rx="5" fill="#E8735A"/><rect x="5" y="18" width="54" height="13" rx="4" fill="#F29A86"/><path d="M27 18h10v40H27z" fill="#FFC94A"/>`),
	// Voyages : une valise et son étiquette.
	"🧳": dessin(`<path class="it" d="M23 17v-6a4 4 0 0 1 4-4h10a4 4 0 0 1 4 4v6" fill="none" stroke-width="4.5" stroke-linecap="round"/>` +
		`<rect x="6" y="17" width="52" height="37" rx="8" fill="#B07A4F"/><path d="M17 17h7v37h-7zM40 17h7v37h-7z" fill="#8C5D38"/>` +
		`<rect x="26" y="27" width="12" height="16" rx="3" fill="#FFC94A"/><circle class="ip" cx="17" cy="57" r="3.5"/><circle class="ip" cx="47" cy="57" r="3.5"/>`),
	// Notes : une feuille lignée et un crayon.
	"📝": dessin(`<rect x="8" y="6" width="38" height="52" rx="5" fill="#FFF3B0" stroke="#E6CF6A" stroke-width="2"/>` +
		`<path d="M15 18h24M15 27h24M15 36h14" stroke="#C9A93A" stroke-width="3" stroke-linecap="round"/>` +
		`<g transform="rotate(35 46 38)"><rect x="41.5" y="14" width="9" height="34" rx="2" fill="#E8735A"/><rect x="41.5" y="14" width="9" height="6" rx="2" fill="#8A94A6"/>` +
		`<path d="M41.5 48h9L46 57z" fill="#F4D6A8"/></g>`),
	// Contacts : deux personnes.
	"👥": dessin(`<circle cx="43" cy="22" r="8" fill="#E8735A"/><path d="M29 54c0-9 6-15 14-15s14 6 14 15z" fill="#E8735A"/>` +
		`<circle cx="23" cy="21" r="9.5" fill="#4A90E2"/><path d="M6 56c0-11 7.5-18 17-18s17 7 17 18z" fill="#4A90E2"/>`),
	// Anniversaires : un gâteau et sa bougie.
	"🎂": dessin(`<path d="M32 3c4.5 5 5.5 8.5 0 12-5.5-3.5-4.5-7 0-12z" fill="#FFC94A"/><rect x="29" y="16" width="6" height="14" rx="2" fill="#4A90E2"/>` +
		`<rect x="9" y="29" width="46" height="25" rx="6" fill="#F7A8BE"/>` +
		`<path d="M9 38c4 4 7.5 4 11.5 0s7.5-4 11.5 0 7.5 4 11.5 0 7.5-4 11.5 0" fill="none" stroke="#fff" stroke-width="3.5" stroke-linecap="round"/>` +
		`<rect x="5" y="52" width="54" height="6" rx="3" fill="#B07A4F"/>`),
	// Adresses : un repère sur la carte.
	"📇": dessin(`<ellipse cx="32" cy="57" rx="15" ry="4" fill="#D6DCE6"/>` +
		`<path d="M32 4C21 4 12 13 12 24c0 15 20 33 20 33s20-18 20-33C52 13 43 4 32 4z" fill="#E8735A"/><circle cx="32" cy="24" r="8" fill="#fff"/>`),
	// Véhicules : une voiture vue de côté.
	"🚗": dessin(`<path d="M5 42v-7c0-3 2-5 5-6l8-2 7-9c1.6-2 3.6-3 6-3h10c2.5 0 4.5 1 6 3l6.5 9 5 1.2c3 .8 5.5 3 5.5 6.3V42c0 2-1.5 3-3 3H8c-1.5 0-3-1-3-3z" fill="#E8735A"/>` +
		`<path d="M23 27l5.5-7.5c.6-.8 1.5-1.2 2.5-1.2h5V27zM39 18.3h3c1.2 0 2.2.5 2.8 1.4L50 27H39z" fill="#CFE6FA"/>` +
		`<circle class="ip" cx="18" cy="45" r="7"/><circle cx="18" cy="45" r="3" fill="#D6DCE6"/>` +
		`<circle class="ip" cx="46" cy="45" r="7"/><circle cx="46" cy="45" r="3" fill="#D6DCE6"/>`),
	// Animaux : une patte.
	"🐾": dessin(`<g fill="#B07A4F"><path d="M32 30c-9 0-17 9-17 17 0 6 5 9 10 8 3-.5 4.5-2 7-2s4 1.5 7 2c5 1 10-2 10-8 0-8-8-17-17-17z"/>` +
		`<ellipse cx="14" cy="27" rx="6" ry="7.5" transform="rotate(-25 14 27)"/><ellipse cx="25" cy="15" rx="6" ry="8" transform="rotate(-8 25 15)"/>` +
		`<ellipse cx="39" cy="15" rx="6" ry="8" transform="rotate(8 39 15)"/><ellipse cx="50" cy="27" rx="6" ry="7.5" transform="rotate(25 50 27)"/></g>`),
	// Prestataires : une caisse à outils.
	"🧰": dessin(`<path class="it" d="M23 17v-5c0-2 1.2-3.2 3.2-3.2h11.6c2 0 3.2 1.2 3.2 3.2v5" fill="none" stroke-width="4.5"/>` +
		`<rect x="5" y="17" width="54" height="40" rx="7" fill="#E8735A"/><rect x="5" y="31" width="54" height="4" fill="#C2573F"/>` +
		`<rect x="27" y="27" width="10" height="12" rx="2.5" fill="#FFC94A"/>`),
	// Garanties : un ticket et un bouclier coché.
	"🧾": dessin(`<path d="M10 4h34v54l-5.5-4-5.5 4-5.5-4-5.5 4-5.5-4-6.5 4z" fill="#fff" stroke="#D6DCE6" stroke-width="2" stroke-linejoin="round"/>` +
		`<path d="M17 15h20M17 23h20M17 31h11" stroke="#8A94A6" stroke-width="3" stroke-linecap="round"/>` +
		`<path d="M47 29l12 4.5v9c0 8-6 13-12 15.5-6-2.5-12-7.5-12-15.5v-9z" fill="#5DAE48"/>` +
		`<path d="M41 43l4 4 8-9" fill="none" stroke="#fff" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"/>`),
	// Activités : un kimono et sa ceinture.
	"🥋": dessin(`<path d="M20 8L6 18l5 13 7-3v29h28V28l7 3 5-13L44 8z" fill="#fff" stroke="#D6DCE6" stroke-width="2.5" stroke-linejoin="round"/>` +
		`<path d="M23 8l14 27M41 8L25 35" fill="none" stroke="#8A94A6" stroke-width="3" stroke-linecap="round"/>` +
		`<path d="M18 37h28v7H18z" fill="#4A90E2"/><path d="M30 42l-5 12M34 42l5 12" stroke="#4A90E2" stroke-width="5" stroke-linecap="round"/>`),
	// Covoiturage : une voiture de face et ses passagers.
	"🚙": dessin(`<path d="M12 30l5-15c1-3 3-5 6-5h18c3 0 5 2 6 5l5 15z" fill="#CFE6FA" stroke="#4A90E2" stroke-width="4" stroke-linejoin="round"/>` +
		`<circle cx="25" cy="22" r="5" fill="#E8735A"/><circle cx="39" cy="22" r="5" fill="#FFC94A"/>` +
		`<rect x="6" y="28" width="52" height="21" rx="8" fill="#4A90E2"/><circle cx="16" cy="38" r="4.5" fill="#FFF3C9"/><circle cx="48" cy="38" r="4.5" fill="#FFF3C9"/>` +
		`<rect class="ip" x="10" y="46" width="10" height="12" rx="3"/><rect class="ip" x="44" y="46" width="10" height="12" rx="3"/>`),
	// Fêtes : un ballon et des confettis.
	"🎉": dessin(`<path d="M30 42c-10 0-18-9-18-20S20 4 30 4s18 7 18 18-8 20-18 20z" fill="#E8735A"/><path d="M20 20c0-5 3-8 7-9" fill="none" stroke="#fff" stroke-width="3.5" stroke-linecap="round"/>` +
		`<path d="M26 47l4-6 4 6z" fill="#C2573F"/><path class="it" d="M30 47c-5 5 5 7 0 13" fill="none" stroke-width="3" stroke-linecap="round"/>` +
		`<g stroke-width="5" stroke-linecap="round"><path d="M54 12v5" stroke="#FFC94A"/><path d="M52 32l4 3" stroke="#5DAE48"/><path d="M9 48l4 3" stroke="#4A90E2"/><path d="M48 52l-1 5" stroke="#9B6BD6"/></g>`),
	// Souvenirs : une bulle et un cœur.
	"💭": dessin(`<path d="M32 6C17 6 5 15 5 27c0 7 4 13 10 17l-3 13 14-9c2 .3 4 .4 6 .4 15 0 27-9 27-21.400S47 6 32 6z" fill="#9B6BD6"/>` +
		`<path d="M32 40s-11-6.500-11-14c0-3.500 2.700-6 5.700-6 2.200 0 4.200 1.300 5.300 3.300 1.100-2 3.100-3.300 5.300-3.300 3 0 5.700 2.500 5.700 6C43 33.500 32 40 32 40z" fill="#fff"/>`),
	// Inventaire : une étiquette et un appareil photo.
	"🏷️": dessin(`<path d="M6 10c0-2.500 1.500-4 4-4h20l27 27c1.600 1.600 1.600 4 0 5.600L38.600 57c-1.600 1.600-4 1.600-5.600 0L6 30z" fill="#B07A4F"/>` +
		`<circle cx="18" cy="18" r="5" fill="#fff"/><path d="M26 34l12 12M33 27l12 12" stroke="#fff" stroke-width="3.5" stroke-linecap="round"/>`),
	// Projets : une cible et sa flèche.
	"🎯": dessin(`<circle cx="29" cy="35" r="24" fill="#E8735A"/><circle cx="29" cy="35" r="17" fill="#fff"/><circle cx="29" cy="35" r="10" fill="#E8735A"/><circle cx="29" cy="35" r="4" fill="#fff"/>` +
		`<path class="it" d="M29 35L52 12" stroke-width="3.5" stroke-linecap="round"/><path d="M49 5l2.5 8 8 2.5-6.5 6.5-8-2.5-2.5-8z" fill="#4A90E2"/>`),
	// Papiers : un passeport (couverture, globe, ligne du nom).
	"🛂": dessin(`<rect x="12" y="5" width="40" height="54" rx="6" fill="#7B61C9"/><rect x="12" y="5" width="7" height="54" rx="3" fill="#5A4A9C"/>` +
		`<circle cx="35" cy="26" r="10" fill="none" stroke="#FFD54A" stroke-width="2.5"/>` +
		`<path d="M25 26h20M35 16c-4 4.5-4 15.5 0 20M35 16c4 4.5 4 15.5 0 20" fill="none" stroke="#FFD54A" stroke-width="2"/>` +
		`<rect x="25" y="44" width="20" height="3.5" rx="1.75" fill="#FFD54A"/>`),
	// Santé : un cœur et une croix.
	"🩺": dessin(`<path d="M32 57S6 41 6 22.5C6 14 12.5 8 20 8c5 0 9.5 3 12 7.5C34.5 11 39 8 44 8c7.5 0 14 6 14 14.5C58 41 32 57 32 57z" fill="#E8535F"/>` +
		`<path d="M28 20h8v8h8v8h-8v8h-8v-8h-8v-8h8z" fill="#fff"/>`),
	// Accueil : une maison.
	"🏠": dessin(`<rect x="12" y="28" width="40" height="29" rx="3" fill="#FFE2C6"/>` +
		`<path d="M5 31L32 8l27 23" fill="none" stroke="#E8735A" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<rect x="26" y="38" width="12" height="19" rx="2" fill="#B07A4F"/>`),
	// Famille : une maison avec un cœur.
	"🏡": dessin(`<rect x="12" y="28" width="40" height="29" rx="3" fill="#DDF1D6"/>` +
		`<path d="M5 31L32 8l27 23" fill="none" stroke="#5DAE48" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<path d="M32 51s-10-6-10-12.5c0-3 2.4-5.5 5.2-5.5 2 0 3.8 1.2 4.8 3 1-1.8 2.8-3 4.8-3 2.8 0 5.2 2.5 5.2 5.5C42 45 32 51 32 51z" fill="#E8735A"/>`),
	// Moi : une personne.
	"👤": dessin(`<circle cx="32" cy="21" r="12" fill="#8A94A6"/><path d="M8 58c0-13 11-22 24-22s24 9 24 22z" fill="#8A94A6"/>`),
	// Chercher : une loupe.
	"🔎": dessin(`<circle class="it" cx="27" cy="27" r="16" fill="#CFE6FA" stroke-width="6"/>` +
		`<path class="it" d="M39 39l16 16" stroke-width="8" stroke-linecap="round"/>`),
}
