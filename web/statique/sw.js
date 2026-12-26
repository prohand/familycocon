// Service worker de FamilyCocon (le plus petit possible) :
//   - fichiers statiques (/statique/…?v=…) : gardés en cache, ils ne
//     changent jamais à adresse égale ;
//   - pages : toujours le réseau (données à jour) ; sans réseau, une page
//     « hors ligne » ;
//   - liste de courses : la dernière ouverte est gardée, pour la lire et la
//     cocher au magasin sans réseau (cache vidé à la déconnexion, par
//     app.js, et quand un autre membre se connecte ; les produits cochés
//     hors ligne attendent dans app.js) ;
//   - fiche urgence (/urgence) : gardée de la même façon, pour la lire
//     sans réseau (la baby-sitter, une coupure) ; app.js la relit une fois
//     par jour, même si personne ne l'ouvre ;
//   - notifications push : affichées, et un toucher ouvre la bonne page.
"use strict";
// Le serveur remplace ce nom par la version des fichiers : à chaque mise à
// jour, un nouveau cache est rempli et l'ancien est supprimé (« activate »).
const CACHE = "familycocon-1";
// Pages gardées pour une lecture sans réseau (la liste de courses).
const PAGES = "familycocon-pages";
const LISTE = /^\/courses\/liste\/\d+$/;
const URGENCE = "/urgence";
// Adresse (jamais demandée au serveur) où la page visée par une notification
// est gardée pour app.js.
const CIBLE = "/__cible-notification";

self.addEventListener("install", function (e) {
  // Les deux scripts des pages, sans version : copie de secours pour une page
  // gardée hors ligne qui cite des versions plus anciennes (voir « fetch »).
  e.waitUntil(caches.open(CACHE).then(function (c) {
    return c.addAll(["/hors-ligne", "/statique/app.css", "/statique/img/logo.svg", "/statique/fonts/nunito.woff2",
      "/statique/js/htmx.min.js", "/statique/js/app.js", "/statique/js/hors-ligne.js"]);
  }));
  self.skipWaiting();
});

self.addEventListener("activate", function (e) {
  e.waitUntil(caches.keys().then(function (cles) {
    return Promise.all(cles.filter(function (k) { return k !== CACHE && k !== PAGES; }).map(function (k) { return caches.delete(k); }));
  }).then(function () { return self.clients.claim(); }));
});

self.addEventListener("fetch", function (e) {
  const req = e.request;
  if (req.method !== "GET") return;
  const url = new URL(req.url);
  if (url.origin !== location.origin) return;
  // La page visée par la dernière notification touchée (voir plus bas) :
  // lue une seule fois par app.js, puis oubliée.
  if (url.pathname === CIBLE) {
    e.respondWith(caches.open(PAGES).then(function (c) {
      return c.match(CIBLE).then(function (r) {
        c.delete(CIBLE);
        return r || new Response(null, { status: 204 });
      });
    }));
    return;
  }
  if (url.pathname.startsWith("/statique/")) {
    e.respondWith(caches.match(req).then(function (r) {
      return r || fetch(req).then(function (rep) {
        if (rep.ok && url.search) {
          const copie = rep.clone();
          caches.open(CACHE).then(function (c) { c.put(req, copie); });
        }
        return rep;
      }).catch(function () {
        // Sans réseau, et cette version du fichier n'est pas gardée : la
        // liste gardée avant une mise à jour cite les anciennes adresses
        // (« ?v=… », dont le cache a été supprimé). On donne la version
        // actuelle du même fichier (même chemin, « ?v= » ignoré).
        return caches.open(CACHE).then(function (c) {
          return c.match(req, { ignoreSearch: true });
        }).then(function (r2) { return r2 || Response.error(); });
      });
    }));
    return;
  }
  // Liste ouverte par un lien htmx (hx-boost : page complète) ou relue par
  // app.js pour garder une copie à jour (« X-Hors-Ligne: garder ») : gardée
  // comme une page ouverte directement. « /courses » (barre du bas) mène à
  // une liste : c'est l'adresse d'arrivée qui compte.
  if ((LISTE.test(url.pathname) || url.pathname === "/courses") && (req.headers.get("HX-Boosted") === "true" || req.headers.get("X-Hors-Ligne") === "garder")) {
    e.respondWith(fetch(req).then(function (rep) {
      const arrivee = new URL(rep.url || req.url).pathname;
      if (LISTE.test(arrivee) && pageHtml(rep)) garderListe(arrivee, rep);
      return rep;
    }));
    return;
  }
  // Fiche urgence relue en fond par app.js (une fois par jour) : gardée
  // sans avoir été ouverte.
  if (url.pathname === URGENCE && req.headers.get("X-Hors-Ligne") === "garder") {
    e.respondWith(fetch(req).then(function (rep) {
      if (aGarder(rep)) {
        const copie = rep.clone();
        caches.open(PAGES).then(function (c) { c.put(URGENCE, copie); });
      }
      return rep;
    }));
    return;
  }
  if (req.mode === "navigate") {
    const courses = LISTE.test(url.pathname) || url.pathname === "/courses";
    const urgence = url.pathname === URGENCE;
    e.respondWith(fetch(req).then(function (rep) {
      // Liste de courses ouverte : une copie est gardée (aussi sous /courses,
      // l'adresse de la barre du bas).
      if (aGarder(rep) && LISTE.test(url.pathname)) garderListe(url.pathname, rep);
      // Fiche urgence ouverte : une copie est gardée.
      if (aGarder(rep) && urgence) {
        const copieUrgence = rep.clone();
        caches.open(PAGES).then(function (c) { c.put(URGENCE, copieUrgence); });
      }
      return rep;
    }).catch(function () {
      const secours = (courses || urgence) ? caches.open(PAGES).then(function (c) { return c.match(url.pathname); }) : Promise.resolve(null);
      return secours.then(function (r) { return r || caches.match("/hors-ligne"); });
    }));
  }
});

// Réponse à garder comme copie hors ligne : une vraie page (200, HTML).
// Pas une session expirée (204 + HX-Redirect, ou redirection vers la
// connexion) : elle remplacerait la bonne copie par du vide.
function aGarder(rep) {
  return !rep.redirected && pageHtml(rep);
}
function pageHtml(rep) {
  return rep.status === 200 && (rep.headers.get("Content-Type") || "").indexOf("text/html") === 0;
}

// Une copie de la liste de courses, sous son adresse et sous /courses.
// Recopiée dans une réponse neuve : le navigateur refuse d'ouvrir une page
// marquée « redirigée » (/courses → /courses/liste/3).
function garderListe(chemin, rep) {
  const entetes = rep.headers;
  rep.clone().text().then(function (html) {
    return caches.open(PAGES).then(function (c) {
      c.put(chemin, new Response(html, { headers: entetes }));
      c.put("/courses", new Response(html, { headers: entetes }));
    });
  }).catch(function () {});
}

self.addEventListener("push", function (e) {
  let d = {};
  try { d = e.data ? e.data.json() : {}; } catch (_) { d = { texte: e.data && e.data.text() }; }
  e.waitUntil(self.registration.showNotification(d.titre || "FamilyCocon", {
    body: d.texte || "",
    icon: "/statique/img/icone-192.png",
    // Badge : silhouette blanche sur fond transparent (barre d'état Android).
    badge: "/statique/img/badge-96.png",
    tag: d.groupe || "familycocon",
    renotify: true,
    data: { url: d.url || "/" }
  }));
});

self.addEventListener("notificationclick", function (e) {
  e.notification.close();
  // Seulement une page de l'appli (jamais un autre site, même si le contenu
  // de la notification était faux).
  let cible = new URL((e.notification.data && e.notification.data.url) || "/", location.origin);
  if (cible.origin !== location.origin) cible = new URL("/", location.origin);
  cible = cible.href;
  // Sur iPhone, l'appli fermée s'ouvre souvent sur sa page de départ (l'accueil)
  // au lieu de la page demandée : la cible est gardée une minute, et app.js
  // y va dès que l'appli s'ouvre.
  const garder = caches.open(PAGES).then(function (c) {
    return c.put(CIBLE, new Response(JSON.stringify({ url: cible, le: Date.now() }), { headers: { "Content-Type": "application/json" } }));
  });
  e.waitUntil(garder.then(function () { return self.clients.matchAll({ type: "window", includeUncontrolled: true }); }).then(function (fenetres) {
    // Une fenêtre déjà sur la bonne page : on la montre.
    for (const f of fenetres) {
      if (f.url === cible && "focus" in f) return f.focus();
    }
    // Sinon une fenêtre de l'appli suivie par ce service worker change de
    // page (navigate() échoue sur une fenêtre qu'il ne suit pas) ; à défaut,
    // une nouvelle fenêtre s'ouvre.
    for (const f of fenetres) {
      if ("navigate" in f && "focus" in f) {
        return f.navigate(cible).then(function (g) { return (g || f).focus(); })
          .catch(function () { return self.clients.openWindow(cible); });
      }
    }
    return self.clients.openWindow(cible);
  }));
});
