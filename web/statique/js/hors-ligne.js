// SPDX-License-Identifier: GPL-3.0-or-later
// Page « Pas de réseau » : elle prend la place de la page demandée. « Suivant »
// ou « Précédent » du navigateur peut alors changer seulement l'adresse (pages
// ouvertes par htmx) : on recharge pour montrer la bonne page.
"use strict";
window.addEventListener("popstate", function () { location.reload(); });
