// FamilyCocon : le seul JavaScript écrit à la main (le reste, c'est htmx).
// Notifications en bas de l'écran, bouton « Copier », temps réel.

// Safari avant la version 16 : pas de form.requestSubmit(). Un bouton
// d'envoi caché, touché par le script, fait la même chose (htmx compris).
if (window.HTMLFormElement && !HTMLFormElement.prototype.requestSubmit) {
  HTMLFormElement.prototype.requestSubmit = function () {
    var b = document.createElement("button");
    b.type = "submit";
    b.hidden = true;
    this.appendChild(b);
    b.click();
    this.removeChild(b);
  };
}

(function () {
  "use strict";

  // Petite notification en bas de l'écran ; disparaît toute seule.
  // annuler : adresse du bouton « Annuler » (suppression rattrapable).
  var zone = null; // l'endroit des notifications
  function toast(texte, erreur, couleur, initiale, annuler) {
    zone = document.getElementById("toasts") || zone;
    if (!zone || !texte) return;
    var t = document.createElement("div");
    t.className = "toast" + (erreur ? " erreur" : "");
    // Une erreur est annoncée tout de suite aux lecteurs d'écran, et reste
    // plus longtemps à l'écran.
    if (erreur) t.setAttribute("role", "alert");
    if (couleur) {
      var a = document.createElement("span");
      a.className = "avatar petit c" + couleur;
      a.textContent = initiale || "";
      t.appendChild(a);
    }
    t.appendChild(document.createTextNode(texte));
    if (annuler) boutonAnnuler(t, annuler);
    // Fenêtre ouverte par-dessus la page : le message va dedans, sinon il est
    // caché derrière. Il revient dans la page quand elle se ferme (ou si elle a
    // disparu avec son bloc).
    var fen = Array.prototype.slice.call(document.querySelectorAll("dialog[open]")).pop();
    if (fen && zone.parentNode !== fen) {
      fen.appendChild(zone);
      fen.addEventListener("close", function () { if (fen.contains(zone)) document.body.appendChild(zone); }, { once: true });
    } else if (!zone.isConnected) document.body.appendChild(zone);
    zone.appendChild(t);
    retirerPlusTard(t);
    while (zone.children.length > 3) zone.firstChild.remove();
  }
  window.fcToast = toast;
  // Bouton « Annuler » d'une notification.
  function boutonAnnuler(t, annuler) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "toast-action";
    b.textContent = "Annuler";
    b.addEventListener("click", function () {
      b.disabled = true;
      fetch(annuler, { method: "POST", credentials: "same-origin", headers: { "X-Jeton": jetonPage(), "HX-Request": "true" } })
        .then(function (r) {
          t.remove();
          if (r.ok) toast("Remis ✓");
          else toast("Trop tard pour annuler", true);
        }).catch(function () {
          b.disabled = false; // on peut réessayer
          toast("Pas de réseau : réessayez dans un instant", true);
        });
    });
    t.appendChild(b);
    t.classList.add("avec-action");
  }
  function jetonPage() {
    try { return JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) { return ""; }
  }

  // Double clic : les boutons d'un formulaire sont désactivés pendant
  // l'envoi (pas de dépense ou de produit ajouté deux fois).
  function boutons(e) {
    var elt = e.detail && e.detail.elt;
    if (!elt || !elt.tagName) return [];
    // Recherche ou filtre : rien n'est créé, on peut le changer et le renvoyer.
    if (elt.tagName === "FORM" && elt.method === "get" && !elt.hasAttribute("hx-post")) return [];
    if (elt.tagName === "FORM") return elt.querySelectorAll("button");
    return elt.tagName === "BUTTON" ? [elt] : [];
  }
  document.addEventListener("htmx:beforeRequest", function (e) {
    boutons(e).forEach(function (b) {
      if (!b.disabled) { b.disabled = true; b.setAttribute("data-envoi", "1"); }
    });
  });
  // Réponse « va à telle page » : les boutons restent désactivés pendant que
  // cette page charge (réseau lent : on touchait deux fois, tout était créé en
  // double). Ils sont rendus si elle n'arrive pas, ou si on revient en arrière.
  var suite = [];
  function rendre(l) { l.forEach(function (b) { b.disabled = false; b.removeAttribute("data-envoi"); }); }
  ["htmx:sendError", "htmx:responseError", "htmx:timeout", "htmx:sendAbort"].forEach(function (n) {
    document.addEventListener(n, function () { rendre(suite); suite = []; });
  });
  window.addEventListener("pageshow", function () { rendre(suite); suite = []; });
  // Recherche ou filtre changé pendant que le premier était en route (réseau
  // lent) : le dernier choix gagne. htmx le mettait en attente, puis l'oubliait.
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (f.method === "get" && !f.hasAttribute("hx-post")) f.setAttribute("hx-sync", "this:replace");
  }, true);
  document.addEventListener("htmx:afterRequest", function (e) {
    var x = e.detail && e.detail.xhr;
    if (x && x.status === 204 && !x.fcReste && (x.getResponseHeader("HX-Location") || x.getResponseHeader("HX-Redirect"))) {
      suite = Array.prototype.filter.call(boutons(e), function (b) { return b.getAttribute("data-envoi"); });
      return;
    }
    boutons(e).forEach(function (b) {
      if (b.getAttribute("data-envoi")) { b.disabled = false; b.removeAttribute("data-envoi"); }
    });
  });

  // Bloc « data-maj-prudent » (fiche avec des formulaires) : pas de
  // rechargement automatique pendant que quelqu'un y écrit ou a déplié un
  // formulaire, sa saisie serait perdue. La mise à jour bloquée est rattrapée dès
  // que le bloc est libre (formulaire replié, champ quitté sans rien changer).
  // Avec une valeur (data-maj-prudent=".edition-produit") : seulement quand
  // un élément de ce genre est dans le bloc (liste de courses : un produit
  // en modification ; ses rayons dépliés et ses cases ne comptent pas).
  function occupe(b) {
    // Une ligne qu'on est en train de glisser : le bloc remplacé, elle serait
    // rangée n'importe où (à la fin).
    if (b.querySelector(".en-glisse")) return true;
    var choix = b.getAttribute("data-maj-prudent");
    if (choix) return !!b.querySelector(choix);
    var actif = document.activeElement;
    // Une case qui s'envoie dès qu'on la touche (note à cases) n'est pas une saisie.
    var ecrit = actif && b.contains(actif) && /^(INPUT|TEXTAREA|SELECT)$/.test(actif.tagName) &&
      !actif.matches("input[type=checkbox][hx-post]");
    return ecrit || deplie(b);
  }
  document.addEventListener("htmx:beforeRequest", function (e) {
    var b = e.detail && e.detail.elt;
    if (!b || !b.hasAttribute || !b.hasAttribute("data-maj-prudent")) return;
    if (occupe(b)) {
      e.preventDefault();
      b.setAttribute("data-en-retard", "");
    } else b.removeAttribute("data-en-retard");
  });
  // Occupé entre la demande et la réponse (réseau lent) : la réponse est
  // laissée de côté, et redemandée quand le bloc est libre.
  document.addEventListener("htmx:beforeSwap", function (e) {
    var r = e.detail && e.detail.requestConfig, b = r && r.elt;
    if (!e.detail.shouldSwap || !b || !b.hasAttribute || !b.hasAttribute("data-maj-prudent") || !document.contains(b) || !occupe(b)) return;
    e.detail.shouldSwap = false;
    b.setAttribute("data-en-retard", "");
  });
  // « maj-tout » : écouté par tous ces blocs (comme après une coupure).
  function rattraper() {
    setTimeout(function () {
      document.querySelectorAll("[data-maj-prudent][data-en-retard]").forEach(function (b) {
        // Sans valeur : un champ changé puis quitté compte aussi.
        if (occupe(b) || (!b.getAttribute("data-maj-prudent") && change(b))) return;
        b.removeAttribute("data-en-retard");
        htmx.trigger(document.body, "maj-tout");
      });
    }, 300);
  }
  document.addEventListener("toggle", rattraper, true);
  document.addEventListener("focusout", rattraper);
  document.addEventListener("pointerup", rattraper); // fin d'un glisser
  document.addEventListener("pointercancel", rattraper);
  // Un bloc replié ouvert à la main bloque le rechargement. Un bloc que le
  // serveur envoie déjà ouvert (formulaire d'une fiche vide, liste filtrée)
  // ne le bloque que si quelque chose y a été changé : sinon la page ne se
  // mettrait plus jamais à jour toute seule.
  function deplie(b) {
    var ds = b.querySelectorAll("details[open]");
    for (var i = 0; i < ds.length; i++) {
      if (!ds[i].hasAttribute("data-ouvert-serveur") || change(ds[i])) return true;
    }
    return false;
  }
  function change(d) {
    var cs = d.querySelectorAll("input, textarea, select");
    for (var i = 0; i < cs.length; i++) {
      var c = cs[i];
      if (c.type === "hidden") continue;
      if (c.type === "checkbox" || c.type === "radio") { if (c.checked !== c.defaultChecked) return true; continue; }
      if (c.tagName === "SELECT") {
        // Sans option « selected » écrite, le navigateur prend la première.
        var def = 0;
        for (var j = 0; j < c.options.length; j++) if (c.options[j].defaultSelected) { def = j; break; }
        if (c.options.length && c.selectedIndex !== def) return true;
        continue;
      }
      if (c.value !== c.defaultValue) return true;
    }
    return false;
  }
  window.fcChange = change; // aussi pour le temps réel, plus bas
  // Blocs envoyés ouverts par le serveur : marqués à l'arrivée.
  document.addEventListener("htmx:load", function (e) {
    var el = e.detail && e.detail.elt;
    if (!el || !el.querySelectorAll) return;
    if (el.matches && el.matches("details[open]")) el.setAttribute("data-ouvert-serveur", "");
    el.querySelectorAll("details[open]").forEach(function (d) { d.setAttribute("data-ouvert-serveur", ""); });
  });

  // Réseau coupé ou serveur indisponible (proxy en 502…) : on le dit, au
  // lieu de ne rien faire. Un lien touché sans réseau ouvre la page « hors
  // ligne » du service worker (navigation classique).
  document.addEventListener("htmx:sendError", function (e) {
    var d = e.detail || {};
    var verbe = d.requestConfig && d.requestConfig.verb;
    if (verbe === "get" && d.elt && d.elt.tagName === "A" && d.elt.href && !d.elt.hasAttribute("hx-get")) {
      window.location.href = d.elt.href;
      return;
    }
    toast("Pas de réseau : réessayez dans un instant", true);
  });
  document.addEventListener("htmx:responseError", function (e) {
    var x = e.detail && e.detail.xhr;
    // Les erreurs du serveur FamilyCocon portent déjà leur message (fc-toast).
    if (x && x.getResponseHeader("HX-Trigger")) return;
    if (x && x.status >= 500) toast("Serveur indisponible : réessayez dans un instant", true);
  });

  // Case cochée mais pas enregistrée (pas de réseau, refus du serveur) : elle
  // revient comme avant. Refusée parce que la note a changé : on la relit.
  function decocher(e) {
    var c = e.detail && e.detail.elt, x = e.detail && e.detail.xhr;
    if (!c || !c.matches || !c.matches("input[type=checkbox][hx-post]")) return;
    c.checked = c.defaultChecked;
    if (x && x.status === 409 && c.closest("#cases-note")) htmx.trigger(document.body, "maj-notes");
  }
  document.addEventListener("htmx:sendError", decocher);
  document.addEventListener("htmx:timeout", decocher);
  // Pas « htmx:responseError » : il ne vient pas pour un refus (4xx), car
  // base.html fait montrer ces réponses (page d'erreur, formulaire à corriger).
  document.addEventListener("htmx:afterRequest", function (e) {
    var x = e.detail && e.detail.xhr;
    if (x && x.status >= 400) decocher(e);
  });

  // Notification demandée par le serveur (en-tête HX-Trigger : « fc-toast »).
  document.addEventListener("fc-toast", function (e) {
    var d = e.detail || {};
    toast(d.texte, d.erreur, d.couleur, d.initiale, d.annuler);
  });

  // Retrait d'une notification après son animation de sortie (app.css :
  // 4,5 s, ou 7,5 s pour une erreur ou un « Annuler »). Programmé une seule
  // fois par notification (data-retrait).
  function retirerPlusTard(t) {
    if (t.hasAttribute("data-retrait")) return;
    t.setAttribute("data-retrait", "1");
    var long = t.classList.contains("erreur") || t.classList.contains("avec-action");
    setTimeout(function () { t.remove(); }, long ? 8200 : 5200);
  }
  // Notification écrite dans la page par le serveur (après une redirection,
  // ou page changée par htmx) : retirée de la même façon.
  function nettoyer() {
    document.querySelectorAll("#toasts .toast[data-annuler]").forEach(function (t) {
      var adresse = t.getAttribute("data-annuler");
      t.removeAttribute("data-annuler"); // un seul bouton
      boutonAnnuler(t, adresse);
    });
    document.querySelectorAll("#toasts .toast").forEach(retirerPlusTard);
  }
  document.addEventListener("DOMContentLoaded", nettoyer);
  document.addEventListener("htmx:afterSettle", nettoyer);

  // Bouton « Envoyer » : data-partager="#id-du-champ" ouvre le menu de
  // partage du téléphone (SMS, messagerie). Caché si l'appareil n'en a pas.
  function boutonsPartage() {
    if (!navigator.share) return;
    document.querySelectorAll("[data-partager][hidden]").forEach(function (b) { b.hidden = false; });
  }
  document.addEventListener("DOMContentLoaded", boutonsPartage);
  document.addEventListener("htmx:afterSettle", boutonsPartage);
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-partager]");
    if (!b || !navigator.share) return;
    var champ = document.querySelector(b.getAttribute("data-partager"));
    // Refus ou retour en arrière : rien à dire.
    if (champ) navigator.share({ title: b.getAttribute("data-titre") || "", url: champ.value }).catch(function () {});
  });

  // Bouton « Copier » : data-copier="#id-du-champ".
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-copier]");
    if (!b) return;
    var champ = document.querySelector(b.getAttribute("data-copier"));
    if (!champ) return;
    champ.select();
    var fait = function () { toast("Copié ✓"); };
    if (navigator.clipboard) {
      navigator.clipboard.writeText(champ.value).then(fait, function () { document.execCommand("copy"); fait(); });
    } else {
      document.execCommand("copy");
      fait();
    }
  });
})();

// Temps réel : une connexion /direct par page (EventSource se reconnecte
// tout seul). Message « fc » : { module, texte, auteur, couleur, initiale }.
//   - module : la page se met à jour (événement « maj-<module> » sur body,
//     écouté par les blocs htmx : hx-trigger="maj-courses from:body") ;
//   - texte : notification, sauf pour son auteur.
(function () {
  "use strict";
  var source = null;
  function saisieEnCours() {
    var a = document.activeElement;
    // L'éditeur de texte (notes, recettes…) n'est pas un champ ordinaire ; et
    // un formulaire rempli compte même si le curseur n'y est plus.
    return !!(a && (a.isContentEditable || (/^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName) && a.value))) || window.fcChange(document);
  }
  window.fcSaisie = saisieEnCours;
  function connecter() {
    var url = document.body && document.body.getAttribute("data-direct");
    if (!url || source || !window.EventSource) return;
    source = new EventSource(url);
    source.addEventListener("open", function () { document.dispatchEvent(new Event("fc-direct-ouvert")); });
    source.addEventListener("error", function () {
      document.dispatchEvent(new Event("fc-direct-erreur"));
      // Réponse d'erreur (le proxy dit 502 pendant que l'appli redémarre) : le
      // navigateur ne réessaie plus jamais. Une tablette toujours allumée ne
      // recevait plus rien : nouvel essai toutes les 30 secondes.
      if (!source || source.readyState !== 2) return;
      source = null;
      setTimeout(connecter, 30000);
    });
    source.addEventListener("fc", function (e) {
      var m;
      try { m = JSON.parse(e.data); } catch (_) { return; }
      var moi = document.body.getAttribute("data-membre");
      // Modules de la famille changés par un parent : tuiles, barre du bas et
      // pages changent ; la page est rechargée (sauf pendant une saisie).
      if (m.module === "famille" && String(m.auteur) !== moi) {
        if (saisieEnCours()) window.fcToast("Les réglages de la famille ont changé : visibles à la prochaine page.");
        else window.location.reload();
        return;
      }
      if (m.module && window.htmx) {
        htmx.trigger(document.body, "maj-" + m.module, m);
        htmx.trigger(document.body, "maj", m); // n'importe quel module (accueil)
      }
      if (m.texte && String(m.auteur) !== moi) window.fcToast(m.texte, false, m.couleur, m.initiale);
    });
  }
  document.addEventListener("DOMContentLoaded", connecter);
  // Après une coupure (téléphone en veille, réseau perdu), les messages
  // envoyés entre-temps sont perdus : à la reconnexion, tous les blocs de la
  // page se rechargent (« maj-tout »).
  var perdu = false;
  function reprise() {
    if (!perdu) return;
    perdu = false;
    if (window.htmx) htmx.trigger(document.body, "maj-tout", {});
  }
  document.addEventListener("fc-direct-ouvert", reprise);
  document.addEventListener("fc-direct-erreur", function () { perdu = true; });
  // Page mise en arrière-plan longtemps (téléphone) : on rafraîchit au retour.
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden") {
      perdu = true; // le navigateur peut avoir gelé la connexion
      return;
    }
    if (!source || source.readyState === 2) {
      source = null;
      connecter();
    } else if (source.readyState === 1) {
      reprise();
    }
  });
})();

// Appli mise à jour pendant qu'une page était ouverte : htmx ne change que le
// contenu, la page gardait l'ancien style et l'ancien script (accueil tout
// déformé). Si la réponse cite d'autres versions (« app.css?v=… »), on charge
// la page en entier : au prochain lien suivi, ou tout seul quand un bloc se
// met à jour, sauf pendant une saisie. Après un formulaire envoyé, on attend
// le lien suivant : sa notification serait perdue.
(function () {
  "use strict";
  var FICHIERS = /\/statique\/(?:app\.css|js\/app\.js)\?v=\w+/g;
  var versions = function (html) { return (html.match(FICHIERS) || []).join(" "); };
  var chargees = "";
  document.addEventListener("DOMContentLoaded", function () { chargees = versions(document.head.innerHTML); });
  document.addEventListener("htmx:beforeSwap", function (e) {
    var d = e.detail, r = d.requestConfig;
    if (!chargees || !r || r.verb !== "get") return;
    var recues = versions((d.xhr.responseText || "").split("</head>")[0]);
    if (!recues || recues === chargees) return; // un simple morceau de page, ou la même version
    if (d.boosted) {
      d.shouldSwap = false;
      var vers = new URL(d.xhr.responseURL || r.path, location.href);
      if (vers.pathname + vers.search === location.pathname + location.search) { location.reload(); return; }
      if (d.elt && d.elt.hash) vers.hash = d.elt.hash;
      location.assign(vers.href);
    } else if (/^maj/.test((r.triggeringEvent || {}).type || "") && !window.fcSaisie()) {
      d.shouldSwap = false;
      location.reload();
    }
  });
})();

// Lien suivi vers une autre page (navigation hx-boost) : la nouvelle page
// s'ouvre en haut, comme une navigation normale. « scrollIntoViewOnBoost »
// reste coupé : après un formulaire envoyé, la page garde sa position.
(function () {
  var avant = "";
  document.addEventListener("htmx:beforeRequest", function (e) {
    if (e.detail && e.detail.boosted) avant = location.pathname;
  });
  document.addEventListener("htmx:afterSwap", function (e) {
    var d = e.detail || {}, a = d.elt;
    if (!d.boosted || !d.requestConfig || d.requestConfig.verb !== "get") return;
    if (!a || a.tagName !== "A" || (a.getAttribute("href") || "").indexOf("#") >= 0) return;
    var vers = "";
    try { vers = new URL(a.href, location.href).pathname; } catch (_) { return; }
    if (vers !== avant) window.scrollTo(0, 0);
  });
})();

// Ce qui a été tapé dans un champ pendant que son envoi était en route
// (réseau lent) : « Pain » envoyé, « PainLait » à l'écran : « Lait ».
window.fcReste = function (champ, conf) {
  var v = champ.value, envoye = conf && conf.parameters ? conf.parameters[champ.name] : null;
  if (typeof envoye !== "string" || envoye === "") return v;
  if (v === envoye) return "";
  return v.indexOf(envoye) === 0 && !/\s/.test(v.charAt(envoye.length)) ? v.slice(envoye.length) : v;
};

// Champ d'un bloc qui se recharge (data-garder-saisie, avec un id) : ce qu'on
// y écrit reste quand quelqu'un d'autre change le bloc. htmx remet le curseur.
(function () {
  "use strict";
  var garde = null;
  document.addEventListener("htmx:beforeSwap", function (e) {
    garde = null;
    var c = e.detail.target && e.detail.target.querySelector && e.detail.target.querySelector("[data-garder-saisie]");
    if (!c || !c.value) return;
    var conf = e.detail.requestConfig, sien = conf && conf.elt && conf.elt === c.form;
    garde = { id: c.id, texte: sien ? window.fcReste(c, conf) : c.value };
  });
  document.addEventListener("htmx:afterSwap", function () {
    var c = garde && document.getElementById(garde.id);
    if (c && garde.texte) c.value = garde.texte;
    garde = null;
  });
})();

// Case cochée au clavier : son bloc est remplacé, et le navigateur oubliait où
// on en était (il fallait retraverser toute la page). Le curseur revient sur
// l'élément qui a le même id ; s'il est parti dans un bloc replié (produit
// pris), sur le suivant du même genre (« coche-produit-… »), sinon le dernier.
(function () {
  "use strict";
  var ids = [];
  document.addEventListener("htmx:beforeRequest", function (e) {
    var x = e.detail.elt;
    if (!x || !x.id || x !== document.activeElement || !x.matches("button, input[type=checkbox]")) return;
    var tous = Array.from(document.querySelectorAll('[id^="' + x.id.replace(/\d+$/, "") + '"]')).map(function (y) { return y.id; });
    var i = tous.indexOf(x.id);
    ids = tous.slice(i).concat(tous.slice(0, i).reverse());
  });
  document.addEventListener("htmx:afterSettle", function () {
    var l = ids, a = document.activeElement;
    ids = [];
    if (a && a !== document.body) return;
    for (var i = 0; i < l.length; i++) {
      var x = document.getElementById(l[i]);
      if (x) x.focus({ preventScroll: true }); // sans effet dans un bloc replié
      if (x && document.activeElement === x) return;
    }
  });
})();

// Page avec un texte à enregistrer (form[data-garde-saisie] : note, tâche) et
// d'autres formulaires autour (pièce jointe, rappel, modèle) : les envoyer
// change de page, le texte pas enregistré serait perdu. On demande d'abord.
// dans : seulement les formulaires de ce bloc.
window.fcPasEnregistre = function (sauf, dans) {
  return Array.prototype.some.call((dans || document).querySelectorAll("form[data-garde-saisie]"), function (f) { return f !== sauf && window.fcChange(f); });
};
window.fcPerdSaisie = function (sauf, dans) {
  return window.fcPasEnregistre(sauf, dans) && !window.confirm("Votre texte n'est pas encore enregistré : il sera perdu. Continuer quand même ?");
};
document.addEventListener("submit", function (e) {
  var f = e.target;
  if (f.hasAttribute("hx-post")) return; // recharge un bloc seulement
  if (f.hasAttribute("data-demande")) { f.removeAttribute("data-demande"); return; }
  if (window.fcPerdSaisie(f)) { e.preventDefault(); e.stopImmediatePropagation(); }
}, true);
// Un lien suivi (« ＋ Créer » une catégorie, le menu du bas) la perdrait aussi.
document.addEventListener("htmx:beforeRequest", function (e) {
  var d = e.detail;
  if (d.boosted && d.elt && d.elt.tagName === "A" && window.fcPerdSaisie()) e.preventDefault();
});
// Liste en mode « Ranger » : ↑, ✕, « Terminé »… rechargent le bloc, un élément
// modifié sans toucher ✓ serait perdu.
document.addEventListener("htmx:confirm", function (e) {
  var elt = e.detail.elt, b = elt && elt.closest && elt.closest(".en-rangement");
  if (b && window.fcPerdSaisie(elt, b)) e.preventDefault();
});

// Formulaires d'ajout rapide (data-vider) : vidés après l'envoi, le curseur
// reste dans le champ pour enchaîner (« pain », « lait », « œufs »…).
document.addEventListener("htmx:afterRequest", function (e) {
  var f = e.detail.elt;
  if (!e.detail.successful || !f || !f.matches || !f.matches("form[data-vider]")) return;
  // Refus du serveur (4xx, « Liste pleine »…) : la saisie reste, à corriger.
  if (!e.detail.xhr || e.detail.xhr.status >= 300) return;
  var champ = f.querySelector("input:not([type=hidden]), textarea");
  var reste = champ ? window.fcReste(champ, e.detail.requestConfig) : "";
  f.reset();
  if (!champ) return;
  if (reste) champ.value = reste;
  champ.focus();
});

// Échéance choisie parmi les modèles (« Contrôle technique ») : sa
// fréquence (« Tous les 2 ans ») est choisie toute seule ; on peut la changer.
document.addEventListener("input", function (e) {
  var champ = e.target;
  if (!champ.matches || !champ.matches("input[data-modele]") || !champ.list || !champ.form) return;
  var choix = champ.form.querySelector("select[name=repetition_mois]");
  if (!choix) return;
  for (var i = 0; i < champ.list.options.length; i++) {
    var o = champ.list.options[i];
    if (o.value === champ.value) {
      // Fréquence absente de la liste : « Une fois » plutôt que celle du
      // modèle choisi juste avant.
      var mois = o.getAttribute("data-mois");
      choix.value = choix.querySelector("option[value='" + mois + "']") ? mois : "0";
      return;
    }
  }
});

// Carte de fidélité à la caisse : l'écran reste allumé tant que la carte
// est affichée (Wake Lock, si le navigateur le permet).
(function () {
  "use strict";
  var verrou = null;
  function mettreAJour() {
    var voulu = document.visibilityState === "visible" && document.querySelector("[data-ecran-allume]");
    if (voulu && !verrou && navigator.wakeLock) {
      navigator.wakeLock.request("screen").then(function (v) {
        verrou = v;
        v.addEventListener("release", function () { verrou = null; });
      }).catch(function () {});
    } else if (!voulu && verrou) {
      verrou.release().catch(function () {});
      verrou = null;
    }
  }
  document.addEventListener("DOMContentLoaded", mettreAJour);
  document.addEventListener("htmx:afterSettle", mettreAJour);
  document.addEventListener("visibilitychange", mettreAJour);
})();

// Photo réduite dans le navigateur avant l'envoi (cote : plus grand côté),
// en JPEG : légère sur une connexion mobile, sous la limite d'envoi.
window.fcReduirePhoto = function (fichier, cote) {
  return createImageBitmap(fichier).then(function (img) {
    var r = Math.min(1, cote / Math.max(img.width, img.height));
    var c = document.createElement("canvas");
    c.width = Math.round(img.width * r);
    c.height = Math.round(img.height * r);
    var x = c.getContext("2d");
    // Le JPEG n'a pas de transparence : sans fond blanc, elle devient noire
    // (capture ou logo en PNG illisible).
    x.fillStyle = "#fff";
    x.fillRect(0, 0, c.width, c.height);
    x.drawImage(img, 0, 0, c.width, c.height);
    return new Promise(function (ok) {
      // Photo très détaillée (feuillage…) : le serveur refuse plus de 1 Mo.
      c.toBlob(function (b) { if (b && b.size > 1000000) c.toBlob(ok, "image/jpeg", 0.6); else ok(b); }, "image/jpeg", 0.85);
    });
  });
};

// Carnet : photo d'un ticket ou d'une facture jointe à une ligne
// (input[data-piece] = adresse d'envoi). La page est rechargée ensuite.
var photosEnRoute = 0, photoRatee = false;
document.addEventListener("change", function (e) {
  var p = e.target;
  if (!p.matches || !p.matches("input[data-piece]") || !p.files || !p.files[0]) return;
  if (window.fcPerdSaisie()) { p.value = ""; return; }
  if (!window.createImageBitmap) { window.fcToast("Photo non prise en charge par ce navigateur", true); return; }
  var jeton = "";
  try { jeton = JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) {}
  // Quand la photo est arrivée, la page est rechargée. Sauf si on est déjà
  // ailleurs, ou si on s'est mis à écrire : ce qu'on tape serait perdu.
  var page = window.fcPage(), sale = window.fcPasEnregistre();
  if (!photosEnRoute) photoRatee = false;
  photosEnRoute++;
  window.fcToast("Envoi de la photo…");
  window.fcReduirePhoto(p.files[0], 1600).then(function (blob) {
    return fetch(p.getAttribute("data-piece"), { method: "POST", credentials: "same-origin",
      headers: { "X-Jeton": jeton, "Content-Type": "image/jpeg" }, body: blob });
  }).then(function (rep) {
    if (!rep.ok) throw new Error("refusée");
    photosEnRoute--;
    var ici = window.fcPage() === page, ecrit = ici && !sale && window.fcPasEnregistre();
    // Une autre photo encore en route : recharger l'arrêterait.
    if (!ici || ecrit || photosEnRoute || photoRatee) {
      window.fcToast(ecrit ? "Photo envoyée ✓ Enregistrez maintenant votre texte." : "Photo envoyée ✓");
    } else window.location.reload();
  }).catch(function () {
    photosEnRoute--;
    photoRatee = true; // le message reste : pas de rechargement par une autre photo
    window.fcToast("Photo non envoyée", true);
  });
  p.value = "";
});

// Notes : dans le texte (textarea[data-liste]), Entrée au bout d'une ligne
// « [ ] … », « [x] … » ou « - … » commence la ligne suivante pareil (une
// nouvelle case, une nouvelle puce). Entrée sur une case vide l'enlève et
// termine la liste.
document.addEventListener("keydown", function (e) {
  var t = e.target;
  if (e.key !== "Enter" || e.shiftKey || e.isComposing || !t.matches || !t.matches("textarea[data-liste]")) return;
  if (t.selectionStart !== t.selectionEnd) return;
  var v = t.value, pos = t.selectionStart;
  var debut = v.lastIndexOf("\n", pos - 1) + 1;
  var ligne = v.slice(debut, pos);
  var m = /^(\s*(?:[-*] )?)(\[[ xX]\] ?)?(.*)$/.exec(ligne);
  if (!m || (!m[2] && !/[-*] $/.test(m[1]))) return;
  e.preventDefault();
  var marque = m[1] + (m[2] ? "[ ] " : "");
  if (m[3].trim() === "") {
    // Ligne vide : fin de la liste.
    t.value = v.slice(0, debut) + v.slice(pos);
    t.selectionStart = t.selectionEnd = debut;
    return;
  }
  t.value = v.slice(0, pos) + "\n" + marque + v.slice(pos);
  t.selectionStart = t.selectionEnd = pos + 1 + marque.length;
});

// Budget, nouvelle opération : un libellé déjà tapé (« Carrefour ») choisit
// tout seul sa catégorie de la dernière fois (option data-cat de la liste),
// tant qu'on n'a pas touché soi-même une catégorie. Majuscules et accents
// à part. Une catégorie cachée derrière « Voir toutes » apparaît alors (CSS).
(function () {
  function plier(t) { return (t || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[’‘ʼ]/g, "'").toLowerCase().trim(); }
  document.addEventListener("change", function (e) {
    var r = e.target;
    if (r.matches && r.matches("input[name=categorie]") && e.isTrusted && r.form) r.form.setAttribute("data-cat-choisie", "");
  });
  document.addEventListener("input", function (e) {
    var champ = e.target;
    if (!champ.matches || !champ.matches("input[data-cat-auto]") || !champ.form || champ.form.hasAttribute("data-cat-choisie")) return;
    var liste = champ.list, info = champ.parentNode.querySelector(".cat-auto");
    if (!liste) return;
    var v = plier(champ.value), cat = "";
    for (var i = 0; i < liste.options.length; i++) {
      if (plier(liste.options[i].value) === v) { cat = liste.options[i].getAttribute("data-cat"); break; }
    }
    var radio = cat && champ.form.querySelector('input[name=categorie][value="' + cat + '"]');
    if (!radio) { if (info) info.hidden = true; return; }
    radio.checked = true;
    if (info) {
      var emoji = radio.parentNode.querySelector("b"), e2 = emoji ? emoji.textContent : "";
      info.textContent = e2 + " " + radio.parentNode.textContent.replace(e2, "").trim() + " : comme la dernière fois";
      info.hidden = false;
    }
  });
})();

// Accueil : un bloc du jour replié ou déplié (details.bloc-pliable) est
// gardé pour le membre (POST /moi/accueil/replie), d'un appareil à l'autre.
// « toggle » ne remonte pas : écouté à la capture. Le navigateur l'envoie
// aussi au chargement d'un bloc ouvert : rien n'est envoyé si l'état est
// celui déjà enregistré (data-etat).
document.addEventListener("toggle", function (e) {
  var d = e.target;
  if (!d.matches || !d.matches("details.bloc-pliable[data-bloc]")) return;
  // data-etat : l'état enregistré (écrit par le serveur, puis ici).
  var ouvert = d.open ? "1" : "0";
  if (d.getAttribute("data-etat") === ouvert) return;
  d.setAttribute("data-etat", ouvert);
  var jeton = "";
  try { jeton = JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) {}
  fetch("/moi/accueil/replie", {
    method: "POST", credentials: "same-origin",
    headers: { "X-Jeton": jeton, "Content-Type": "application/x-www-form-urlencoded" },
    body: "bloc=" + encodeURIComponent(d.getAttribute("data-bloc")) + "&replie=" + (d.open ? "0" : "1")
  }).catch(function () {});
}, true);

// Véhicule : reprise d'une sauvegarde Fuelio (input[data-fuelio] = adresse
// d'envoi). Le fichier part tel quel (il peut peser des centaines de Mo,
// photos comprises) ; l'avancement s'affiche, puis la fiche est rechargée
// avec le bilan. Même envoi pour une sauvegarde de Tududi (input[data-tududi]).
document.addEventListener("change", function (e) {
  var p = e.target;
  if (!p.matches || !p.matches("input[data-fuelio], input[data-tududi]") || !p.files || !p.files[0]) return;
  var jeton = "";
  try { jeton = JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) {}
  var x = new XMLHttpRequest();
  var palier = -1, page = window.fcPage();
  // Budget choisi dans le même bloc (« 💶 Pleins et dépenses au budget »).
  var tududi = p.hasAttribute("data-tududi");
  var adresse = p.getAttribute(tududi ? "data-tududi" : "data-fuelio");
  var bloc = p.closest("details");
  var budget = bloc && bloc.querySelector("select[data-fuelio-budget]");
  if (budget) adresse += "?budget=" + encodeURIComponent(budget.value);
  x.open("POST", adresse);
  x.setRequestHeader("X-Jeton", jeton);
  x.setRequestHeader("HX-Request", "true");
  x.setRequestHeader("Content-Type", "application/octet-stream");
  x.upload.onprogress = function (ev) {
    if (!ev.lengthComputable) return;
    var pc = Math.floor(ev.loaded * 10 / ev.total) * 10;
    if (pc === palier) return;
    palier = pc;
    window.fcToast(pc < 100 ? "Envoi du fichier… " + pc + " %" : tududi ? "Lecture de la sauvegarde… (patientez)" : "Lecture des pleins et des photos… (patientez)");
  };
  x.onload = function () {
    // L'envoi peut durer des minutes : on est peut-être ailleurs, en train d'écrire.
    if (x.status >= 200 && x.status < 300 && window.fcPage() !== page) { window.fcToast(tududi ? "Tududi repris ✓ (bilan dans les notes)" : "Sauvegarde Fuelio reprise ✓"); return; }
    if (x.status >= 200 && x.status < 300) { window.location.assign(x.getResponseHeader("HX-Location") || window.location.href); return; }
    var msg = "Reprise impossible";
    try { msg = JSON.parse(x.getResponseHeader("HX-Trigger"))["fc-toast"].texte || msg; } catch (_) {}
    window.fcToast(msg, true);
  };
  x.onerror = function () { window.fcToast("Envoi interrompu", true); };
  window.fcToast("Envoi du fichier…");
  x.send(p.files[0]);
  p.value = "";
});

// Pleins : « Scanner le ticket ». Le texte de la photo est lu dans le
// téléphone par Tesseract.js (chargé au premier scan seulement, depuis
// /ocr/v7, puis gardé par le navigateur), puis envoyé au serveur qui y
// trouve la date, les litres et les prix (/suivi/ticket). Les champs se
// remplissent et sont surlignés ; la photo réduite part avec le plein.
(function () {
  "use strict";
  var OCR = "/ocr/v7/";
  var script = null;
  function jeton() {
    try { return JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) { return ""; }
  }
  function chargerTesseract() {
    if (!script) script = new Promise(function (ok, ko) {
      var s = document.createElement("script");
      s.src = OCR + "tesseract.min.js";
      s.onload = ok;
      s.onerror = function () { script = null; ko(new Error("Lecteur indisponible")); };
      document.head.appendChild(s);
    });
    return script;
  }
  // La zone du ticket dans la photo : le papier (blanc) et l'encre (noire)
  // sont gris, le fond (table, tissu de couleur) ne l'est souvent pas. Un
  // fond coloré et texturé brouille la lecture : on ne garde que les
  // colonnes, puis les lignes, faites surtout de gris. Fond gris ou blanc :
  // rien n'est écarté, toute la photo est lue (comme avant).
  function zone(img) {
    var k = 200 / Math.max(img.width, img.height);
    var w = Math.round(img.width * k), h = Math.round(img.height * k);
    var c = document.createElement("canvas");
    c.width = w;
    c.height = h;
    var x = c.getContext("2d");
    x.drawImage(img, 0, 0, w, h);
    var d = x.getImageData(0, 0, w, h).data;
    function gris(i, j) {
      var p = (j * w + i) * 4;
      return Math.max(d[p], d[p + 1], d[p + 2]) - Math.min(d[p], d[p + 1], d[p + 2]) < 40;
    }
    // La plus longue suite de colonnes (ou de lignes) grises à plus de 60 %,
    // mesurée dans la zone z ; z entière si aucune.
    function plage(z, colonnes) {
      var n = colonnes ? z.w : z.h, m = colonnes ? z.h : z.w, mieux = [0, n], deb = -1;
      for (var i = 0; i <= n; i++) {
        var g = 0;
        for (var j = 0; i < n && j < m; j++) {
          if (colonnes ? gris(z.x + i, z.y + j) : gris(z.x + j, z.y + i)) g++;
        }
        if (g > m * 0.6) {
          if (deb < 0) deb = i;
        } else if (deb >= 0) {
          if (i - deb > mieux[1] - mieux[0] || mieux[1] - mieux[0] === n) mieux = [deb, i];
          deb = -1;
        }
      }
      return mieux;
    }
    var z = { x: 0, y: 0, w: w, h: h };
    // Colonnes, lignes, puis colonnes encore (ticket couché ou debout).
    [true, false, true].forEach(function (colonnes) {
      var p = plage(z, colonnes);
      if (colonnes) { z.x += p[0]; z.w = p[1] - p[0]; } else { z.y += p[0]; z.h = p[1] - p[0]; }
    });
    // Zone trop petite : sans doute une erreur, on lit toute la photo.
    if (z.w < w / 10 || z.h < h / 10) return { x: 0, y: 0, w: img.width, h: img.height };
    // Un léger retrait (1 px de l'image réduite) : le bord du ticket, avec
    // son ombre et un reste de fond, gêne aussi la lecture.
    return { x: (z.x + 1) / k, y: (z.y + 1) / k, w: (z.w - 2) / k, h: (z.h - 2) / k };
  }
  // La zone z de l'image, tournée (degrés) et mise à la taille voulue
  // (plus grand côté).
  function dessiner(img, z, rot, cote) {
    var r = cote / Math.max(z.w, z.h);
    var w = Math.round(z.w * r), h = Math.round(z.h * r);
    var c = document.createElement("canvas");
    var quart = rot % 180 !== 0;
    c.width = quart ? h : w;
    c.height = quart ? w : h;
    var x = c.getContext("2d");
    x.translate(c.width / 2, c.height / 2);
    x.rotate(rot * Math.PI / 180);
    x.drawImage(img, z.x, z.y, z.w, z.h, -w / 2, -h / 2, w, h);
    return c;
  }
  function analyser(texte) {
    return fetch("/suivi/ticket", { method: "POST", credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Jeton": jeton() }, body: JSON.stringify({ texte: texte }) })
      .then(function (rep) { if (!rep.ok) throw new Error("refusé"); return rep.json(); });
  }
  function trouves(t) { return [t.litres, t.montant, t.prixLitre].filter(Boolean).length; }
  async function lireTicket(fichier) {
    await chargerTesseract();
    var img = await createImageBitmap(fichier);
    var worker = await Tesseract.createWorker("fra", 1, { workerPath: OCR + "worker.min.js",
      corePath: OCR + "tesseract-core-simd-lstm.js", langPath: OCR, workerBlobURL: false });
    try {
      var z = zone(img);
      // Photo en largeur : le ticket est sans doute couché (un quart de tour).
      var sens = img.width > img.height ? [90, 270, 0] : [0, 180];
      var texte = "", res = null, rot = sens[0];
      for (var i = 0; i < sens.length; i++) {
        var t = (await worker.recognize(dessiner(img, z, sens[i], 1600))).data.text;
        var r = await analyser(t);
        if (!res || trouves(r) > trouves(res)) { res = r; texte = t; rot = sens[i]; }
        if (trouves(r) >= 2) break;
      }
      // Date, carburant ou nombres manquants : une seconde lecture, plus
      // grande, en « une colonne de texte de tailles variées » (mode 4 de
      // Tesseract) : elle lit aussi les lignes en gros caractères
      // (« SP98 EXC ») que la première saute parfois.
      if (trouves(res) >= 1 && (!res.complet || !res.jour || !res.carburant)) {
        await worker.setParameters({ tessedit_pageseg_mode: "4" });
        var t2 = (await worker.recognize(dessiner(img, z, rot, 2400))).data.text;
        res = await analyser(texte + "\n" + t2);
      }
      return res;
    } finally {
      worker.terminate();
    }
  }
  function remplir(f, res) {
    var n = 0;
    [["jour", res.jour], ["litres", res.litres], ["montant", res.montant], ["carburant", res.carburant], ["note", res.note]].forEach(function (x) {
      var champ = f.querySelector("[name=" + x[0] + "]");
      if (!champ || !x[1] || (x[0] === "note" && champ.value)) return;
      if (champ.type === "radio") {
        // Choix en boutons (carburant) : celui lu sur le ticket.
        var r = f.querySelector("[name=" + x[0] + "][value='" + x[1].replace(/'/g, "") + "']");
        if (!r) return;
        r.checked = true;
        r.closest("label").classList.add("lu");
      } else {
        champ.value = x[1];
        champ.classList.add("lu");
      }
      champ.dispatchEvent(new Event("input", { bubbles: true }));
      n++;
    });
    return n;
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-scanner-ticket]");
    if (!b) return;
    var photo = b.parentNode.querySelector("[data-photo-ticket]");
    if (photo) photo.click();
  });
  ["input", "change"].forEach(function (type) {
    document.addEventListener(type, function (e) {
      if (!e.isTrusted) return;
      if (e.target.classList && e.target.classList.contains("lu")) e.target.classList.remove("lu");
      var lbl = e.target.type === "radio" && e.target.form && e.target.form.querySelector("label.lu [name=" + e.target.name + "]");
      if (lbl) lbl.closest("label").classList.remove("lu");
    });
  });
  document.addEventListener("change", function (e) {
    var p = e.target;
    if (!p.matches || !p.matches("[data-photo-ticket]") || !p.files || !p.files[0]) return;
    var f = p.closest("form"), fichier = p.files[0];
    var etat = f.querySelector("[data-etat-ticket]"), bouton = f.querySelector("[data-scanner-ticket]");
    p.value = "";
    if (!window.createImageBitmap || !window.WebAssembly) { window.fcToast("Lecture impossible sur ce navigateur : remplissez à la main", true); return; }
    bouton.disabled = true;
    etat.textContent = "Lecture du ticket… (quelques secondes ; la première fois, le lecteur se télécharge : 2 Mo)";
    // La photo réduite, jointe au plein à l'enregistrement.
    window.fcReduirePhoto(fichier, 1200).then(function (blob) {
      var lecteur = new FileReader();
      lecteur.onload = function () {
        var url = String(lecteur.result);
        f.querySelector("[name=ticket]").value = url.slice(url.indexOf(",") + 1);
        var ap = f.querySelector("[data-apercu-ticket]");
        ap.src = url;
        ap.hidden = false;
      };
      lecteur.readAsDataURL(blob);
    });
    lireTicket(fichier).then(function (res) {
      var n = remplir(f, res);
      etat.textContent = n ? "Lu sur le ticket : vérifiez les champs surlignés, puis tapez le kilométrage. La photo sera jointe au plein."
        : "Ticket illisible : remplissez à la main (la photo sera jointe au plein).";
      window.fcToast(n ? "Ticket lu ✓" : "Ticket illisible", !n);
      var km = f.querySelector("[name=km]");
      if (km && n) km.focus();
    }).catch(function () {
      etat.textContent = "Lecture impossible sur ce téléphone : remplissez à la main (la photo sera jointe au plein).";
      window.fcToast("Lecture impossible", true);
    }).finally(function () { bouton.disabled = false; });
  });
})();

// Carte de fidélité : « Scanner la carte ». La caméra filme et le code est
// lu en direct : par le lecteur du navigateur (BarcodeDetector, Android),
// sinon (iPhone…) par zxing-wasm dans un worker (/ocr/zxing319/lecteur.js :
// QR code, PDF417, Aztec, EAN, Code 128…). Caméra refusée : une photo, lue
// par zxing-wasm puis, en dernier recours, par le serveur (EAN, Code 128).
// Le numéro et le type de code sont remplis tout seuls ; rien n'est gardé.
// Réserves : le même bouton lit le code-barres d'un produit (data-produit :
// où demander le nom que la famille lui a donné).
(function () {
  "use strict";
  var types = { ean_13: "ean13", ean_8: "ean8", upc_a: "upca", code_128: "code128", code_39: "code39", code_93: "code93",
    codabar: "codabar", itf: "itf", qr_code: "qr", data_matrix: "datamatrix", pdf417: "pdf417", aztec: "aztec" };
  var typesZx = { EAN13: "ean13", EAN8: "ean8", UPCA: "upca", Code128: "code128", Code39: "code39", Code93: "code93",
    Codabar: "codabar", ITF: "itf", QRCode: "qr", DataMatrix: "datamatrix", PDF417: "pdf417", Aztec: "aztec" };
  var noms = { ean13: "EAN-13", ean8: "EAN-8", upca: "UPC-A", code128: "Code 128", code39: "Code 39", code93: "Code 93",
    codabar: "Codabar", itf: "ITF", qr: "QR code", datamatrix: "Data Matrix", pdf417: "PDF417", aztec: "Aztec" };
  function jeton() {
    try { return JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) { return ""; }
  }
  function produit(f, adresse, numero) {
    var champ = f.querySelector("[name=code]"), nom = f.querySelector("[name=nom]");
    var info = f.querySelector("[data-format-lu]");
    fetch(adresse + "?code=" + encodeURIComponent(numero), { credentials: "same-origin" }).then(function (rep) {
      if (!rep.ok) throw new Error();
      return rep.json();
    }).then(function (j) {
      if (!f.isConnected) return;
      if (!j.code) { window.fcToast("Ce n'est pas le code-barres d'un produit", true); return; }
      champ.value = j.code;
      if (!j.nom) {
        info.textContent = "Nouveau code : écrivez le nom, il sera retenu.";
        nom.value = ""; nom.focus();
        return;
      }
      nom.value = j.nom;
      f.querySelector("[name=detail]").value = j.detail;
      var seuil = f.querySelector("[name=seuil]");
      if (seuil) seuil.value = j.seuil || "";
      if (j.source) { // trouvé sur Internet : à relire, l'endroit reste à choisir
        info.textContent = "Trouvé sur " + j.source + (j.marque ? " (" + j.marque + ")" : "") + " : corrigez le nom si besoin.";
        nom.focus();
        return;
      }
      f.querySelectorAll("[name=lieu]").forEach(function (l) { l.checked = l.value === j.lieu; });
      info.textContent = "Reconnu : " + j.nom;
      window.fcToast(j.nom + " ✓");
    }).catch(function () { window.fcToast("Produit non retrouvé : écrivez son nom", true); });
  }
  function remplir(f, numero, type) {
    var b = f.querySelector("[data-scanner]");
    if (b && b.dataset.produit) { produit(f, b.dataset.produit, numero); return; }
    // Codabar : sans les lettres de début et de fin (A à D), comme le numéro
    // imprimé ; le dessin les remet.
    if (type === "codabar" && /^[A-D].+[A-D]$/i.test(numero)) numero = numero.slice(1, -1);
    var champ = f.querySelector("[name=numero]");
    if (champ) champ.value = numero;
    var choix = f.querySelector("[name=format]");
    var t = choix && choix.querySelector("option[value='" + type + "']") ? type : "auto";
    if (choix) choix.value = t;
    var info = f.querySelector("[data-format-lu]");
    if (info) info.textContent = "Code lu : " + (noms[t] || "détecté tout seul");
    window.fcToast("Carte lue ✓");
  }

  // Lecteur zxing-wasm (worker unique, chargé au premier scan). lire(image)
  // → promesse de {texte, format} ou null.
  var zx = null, zxCasse = false;
  function zxing() {
    if (zx) return zx;
    if (zxCasse || !window.Worker || !window.WebAssembly) return null;
    var w = new Worker("/ocr/zxing319/lecteur.js");
    var attente = null;
    w.onmessage = function (e) {
      var r = attente; attente = null;
      if (!r) return;
      var c = e.data && e.data.codes && e.data.codes[0];
      r(c ? { texte: c.texte, format: typesZx[c.format] || "auto" } : null);
    };
    // Lecteur qui ne charge pas (réseau, navigateur) : plus utilisé, la
    // photo part au serveur (sinon « Lecture de la photo… » sans fin).
    w.onerror = function () {
      zxCasse = true; zx = null;
      var r = attente; attente = null; if (r) r(null);
      w.terminate();
    };
    zx = {
      lire: function (image) {
        return new Promise(function (ok) {
          if (zxCasse || attente) { ok(null); return; } // une lecture à la fois
          attente = ok;
          w.postMessage(image, [image.data.buffer]);
          setTimeout(function () { if (attente === ok) { attente = null; ok(null); } }, 15000);
        });
      }
    };
    return zx;
  }
  // Une image (vidéo ou photo) en ImageData, 1 600 px au plus.
  function pixels(source, l, h) {
    var k = Math.min(1, 1600 / Math.max(l, h));
    var c = document.createElement("canvas");
    c.width = Math.round(l * k); c.height = Math.round(h * k);
    var x = c.getContext("2d", { willReadFrequently: true });
    x.fillStyle = "#fff"; // image transparente (PNG) : fond blanc, pas noir
    x.fillRect(0, 0, c.width, c.height);
    x.drawImage(source, 0, 0, c.width, c.height);
    return x.getImageData(0, 0, c.width, c.height);
  }

  // Photo : zxing-wasm, sinon le serveur.
  function envoyer(f, fichier) {
    if (!window.createImageBitmap) { window.fcToast("Photo non prise en charge : tapez le numéro", true); return; }
    window.fcToast("Lecture de la photo…");
    var lecteur = zxing();
    var d = lecteur ? createImageBitmap(fichier).then(function (bmp) { return lecteur.lire(pixels(bmp, bmp.width, bmp.height)); }).catch(function () { return null; })
                    : Promise.resolve(null);
    d.then(function (code) {
      if (code) { remplir(f, code.texte, code.format); return; }
      return window.fcReduirePhoto(fichier, 1280).then(function (blob) {
        return fetch(f.querySelector("[data-scanner]").dataset.scanner || "/fidelite/scanner", { method: "POST", credentials: "same-origin",
          headers: { "X-Jeton": jeton(), "Content-Type": "image/jpeg" }, body: blob });
      }).then(function (rep) {
        return rep.json().then(function (j) { if (!rep.ok) throw new Error(j.erreur || "Code non lu"); return j; });
      }).then(function (j) { remplir(f, j.numero, j.format); });
    }).catch(function (e) { window.fcToast((e && e.message) || "Code non lu", true); });
  }

  // Caméra allumée : sa fonction d'arrêt. Quitter la page sans « Annuler »
  // (retour arrière, lien, appli mise en arrière-plan) éteint la caméra.
  var enCours = null;
  function eteindre() { if (enCours) enCours(); }
  window.addEventListener("pagehide", eteindre);
  window.addEventListener("popstate", eteindre);
  document.addEventListener("htmx:beforeHistorySave", eteindre); // lien suivi (hx-boost)
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden") eteindre();
  });

  // Caméra en direct : lecteur du navigateur, ou zxing-wasm image par image.
  function direct(f, photo) {
    var detecteur = null, lecteur = null;
    if ("BarcodeDetector" in window) { try { detecteur = new BarcodeDetector(); } catch (_) { detecteur = null; } }
    if (!detecteur) lecteur = zxing();
    if (!detecteur && !lecteur) { photo.click(); return; }
    navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment", width: { ideal: 1920 } } }).then(function (flux) {
      // Page quittée pendant la demande d'autorisation : caméra éteinte.
      if (!f.isConnected || document.visibilityState === "hidden") {
        flux.getTracks().forEach(function (t) { t.stop(); });
        return;
      }
      eteindre(); // une seule caméra à la fois
      var d = document.createElement("dialog");
      d.className = "scanner";
      var v = document.createElement("video");
      v.setAttribute("playsinline", "");
      v.muted = true;
      v.srcObject = flux;
      var b = document.createElement("button");
      b.type = "button";
      b.className = "bouton secondaire";
      b.textContent = "Annuler";
      var aide = document.createElement("p");
      aide.textContent = f.querySelector("[data-produit]") ? "Visez le code-barres du produit" : "Visez le code de la carte (code-barres, QR code…)";
      d.appendChild(aide); d.appendChild(v); d.appendChild(b);
      document.body.appendChild(d);
      d.showModal();
      v.play().catch(function () {});
      var fini = false;
      function arreter() {
        if (fini) return;
        fini = true;
        if (enCours === arreter) enCours = null;
        flux.getTracks().forEach(function (t) { t.stop(); });
        if (d.open) d.close();
        d.remove();
      }
      enCours = arreter;
      b.addEventListener("click", arreter);
      d.addEventListener("cancel", arreter);
      // Deux lectures pareilles de suite : une image bougée peut donner un
      // mauvais numéro (ITF, Code 39 et Codabar n'ont pas de clé de contrôle).
      var vu = "";
      function trouve(texte, type) {
        if (vu !== type + " " + texte) { vu = type + " " + texte; setTimeout(chercher, 80); return; }
        arreter(); remplir(f, texte, type);
      }
      function chercher() {
        if (fini) return;
        // Formulaire disparu (page changée par htmx) : caméra éteinte.
        if (!f.isConnected) { arreter(); return; }
        if (detecteur) {
          detecteur.detect(v).then(function (codes) {
            if (fini) return;
            if (codes.length) { trouve(codes[0].rawValue, types[codes[0].format] || "auto"); return; }
            setTimeout(chercher, 250);
          }).catch(function () { setTimeout(chercher, 500); });
          return;
        }
        if (!v.videoWidth) { setTimeout(chercher, 300); return; }
        lecteur.lire(pixels(v, v.videoWidth, v.videoHeight)).then(function (code) {
          if (fini) return;
          if (code) { trouve(code.texte, code.format); return; }
          setTimeout(chercher, 200);
        });
      }
      chercher();
    }).catch(function () { photo.click(); }); // caméra refusée : une photo
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-scanner]");
    if (!b) return;
    var f = b.closest("form");
    var photo = f && f.querySelector("[data-photo]");
    if (!photo) return;
    if (navigator.mediaDevices && navigator.mediaDevices.getUserMedia) direct(f, photo);
    else photo.click();
  });
  document.addEventListener("change", function (e) {
    var p = e.target;
    if (!p.matches || !p.matches("[data-photo]") || !p.files || !p.files[0]) return;
    envoyer(p.closest("form"), p.files[0]);
    p.value = "";
  });
})();

// Rayons repliés : gardés en mémoire sur cet appareil (la liste est
// rechargée à chaque changement, les rayons repliés le restent).
// Rayon fini (data-fini : tout est pris) : le serveur l'envoie replié, en
// bas. Rouvert à la main, il reste ouvert aux rechargements (un autre
// membre coche) tant qu'il est fini ; le replier ne touche pas à la mémoire
// de l'appareil (sinon il resterait replié une fois de nouveau à remplir).
(function () {
  "use strict";
  var CLE = "fc-rayons-replies";
  var finisOuverts = {}; // rayons finis rouverts à la main (cette visite)
  function lire() {
    try { return JSON.parse(localStorage.getItem(CLE) || "{}"); } catch (_) { return {}; }
  }
  function ecrire(replies) {
    try { localStorage.setItem(CLE, JSON.stringify(replies)); } catch (_) {}
  }
  function appliquer() {
    var replies = lire();
    document.querySelectorAll("details[data-rayon]").forEach(function (d) {
      var cle = d.getAttribute("data-rayon");
      if (d.hasAttribute("data-fini")) {
        if (finisOuverts[cle]) d.setAttribute("open", "");
        return;
      }
      delete finisOuverts[cle]; // plus fini : la prochaine fois, il se repliera
      if (replies[cle]) d.removeAttribute("open");
    });
  }
  // Le navigateur envoie aussi « toggle » pour un rayon ouvert inséré par
  // htmx (liste rechargée) ou replié par appliquer() : ce n'est pas un choix
  // de la personne. Seul un toucher (ou Entrée, Espace : le navigateur en
  // fait un clic) sur le titre du rayon, juste avant, compte.
  var geste = null; // { d : le rayon touché, t : l'heure du toucher }
  document.addEventListener("click", function (e) {
    var s = e.target.closest && e.target.closest("summary");
    var d = s && s.parentElement;
    if (d && d.matches("details[data-rayon]")) geste = { d: d, t: Date.now() };
  }, true);
  document.addEventListener("toggle", function (e) {
    var d = e.target;
    if (!d.matches || !d.matches("details[data-rayon]")) return;
    if (!geste || geste.d !== d || Date.now() - geste.t > 1000) return;
    geste = null;
    var cle = d.getAttribute("data-rayon");
    var replies = lire();
    if (d.hasAttribute("data-fini")) {
      if (!d.open) { delete finisOuverts[cle]; return; }
      finisOuverts[cle] = 1;
      if (replies[cle]) { delete replies[cle]; ecrire(replies); } // ouvert exprès
      return;
    }
    if (d.open) delete replies[cle];
    else replies[cle] = 1;
    ecrire(replies);
  }, true);
  document.addEventListener("DOMContentLoaded", appliquer);
  // Juste après l'insertion (pas de rayon qui s'ouvre puis se referme à
  // l'écran), et encore après la fin de l'échange.
  document.addEventListener("htmx:afterSwap", appliquer);
  document.addEventListener("htmx:afterSettle", appliquer);
})();

// Application installable : service worker (cache des fichiers, page hors
// ligne, notifications push).
if ("serviceWorker" in navigator) {
  window.addEventListener("load", function () {
    navigator.serviceWorker.register("/sw.js").catch(function () {});
  });
}

// Notifications push : bouton « Activer sur cet appareil » (page Moi).
(function () {
  "use strict";
  function jeton() {
    try { return JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) { return ""; }
  }
  function cleBinaire(b64) {
    var s = atob((b64 + "===".slice((b64.length + 3) % 4)).replace(/-/g, "+").replace(/_/g, "/"));
    var out = new Uint8Array(s.length);
    for (var i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
    return out;
  }
  function envoyer(url, abonnement) {
    return fetch(url, {
      method: "POST", credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Jeton": jeton() },
      body: JSON.stringify(abonnement)
    }).then(function (r) { if (!r.ok) throw new Error("refusé"); });
  }
  function etat(texte) {
    var e = document.getElementById("etat-push");
    if (e) e.textContent = texte;
  }
  // Appareil partagé : l'abonnement de ce navigateur suit la personne
  // connectée (une fois par session), pour qu'un enfant ne reçoive pas les
  // notifications d'un parent sur la tablette familiale.
  function rattacher() {
    var membre = document.body.getAttribute("data-membre"), cle = "fc-push-membre";
    // Page de connexion : le serveur a pu oublier cet appareil (nouveau code
    // PIN, mot de passe changé) ; il se redéclare à la prochaine connexion.
    if (!membre) { try { sessionStorage.removeItem(cle); } catch (_) {} return; }
    if (!("serviceWorker" in navigator) || !("PushManager" in window)) return;
    try { if (sessionStorage.getItem(cle) === membre) return; } catch (_) { return; }
    navigator.serviceWorker.ready.then(function (reg) { return reg.pushManager.getSubscription(); }).then(function (ab) {
      if (!ab) return;
      return envoyer("/push/abonnement", ab.toJSON()).then(function () {
        try { sessionStorage.setItem(cle, membre); } catch (_) {}
      });
    }).catch(function () {});
  }
  document.addEventListener("DOMContentLoaded", rattacher);
  // Déconnexion : cet appareil arrête d'abord de recevoir les notifications.
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches || !f.matches("form[data-deconnexion]") || f.getAttribute("data-fait")) return;
    e.preventDefault();
    var finir = function () {
      // Copies hors ligne effacées : la fiche urgence sera regardée de nouveau.
      try { localStorage.removeItem("fc-urgence-gardee"); } catch (_) {}
      f.setAttribute("data-fait", "1"); f.submit();
    };
    if (!("serviceWorker" in navigator) || !("PushManager" in window)) {
      (window.caches ? caches.delete("familycocon-pages") : Promise.resolve()).catch(function () {}).finally(finir);
      return;
    }
    // « ready » ne répond jamais si le service worker n'a pas pu s'installer :
    // après 1,5 s, on déconnecte quand même.
    var delai = new Promise(function (ok) { setTimeout(ok, 1500); });
    var desabonner = navigator.serviceWorker.ready.then(function (reg) { return reg.pushManager.getSubscription(); }).then(function (ab) {
      if (!ab) return;
      return envoyer("/push/desabonnement", ab.toJSON()).finally(function () { return ab.unsubscribe(); });
    }).catch(function () {});
    // La liste de courses gardée pour le mode hors ligne part aussi.
    var oublier = window.caches ? caches.delete("familycocon-pages").catch(function () {}) : Promise.resolve();
    Promise.race([Promise.all([desabonner, oublier]), delai]).finally(function () {
      try { sessionStorage.removeItem("fc-push-membre"); } catch (_) {}
      finir();
    });
  }, true);
  function verifier() {
    var b = document.querySelector("[data-push]");
    if (!b) return;
    if (!("serviceWorker" in navigator) || !("PushManager" in window) || !window.Notification) {
      etat("Ce navigateur ne gère pas les notifications. Sur iPhone : ajoutez d'abord FamilyCocon à l'écran d'accueil (Partager › Sur l'écran d'accueil).");
      b.hidden = true;
      return;
    }
    navigator.serviceWorker.ready.then(function (reg) { return reg.pushManager.getSubscription(); }).then(function (ab) {
      b.setAttribute("data-push", ab ? "desactiver" : "activer");
      b.textContent = ab ? "🔕 Couper sur cet appareil" : "🔔 Activer sur cet appareil";
      // « Changer le mot de passe » : cet appareil-ci garde ses notifications.
      var ici = document.querySelector('form[action="/moi/mdp"] input[name="appareil"]');
      if (ici) ici.value = ab ? ab.endpoint : "";
      if (Notification.permission === "denied") etat("Notifications bloquées dans les réglages du navigateur.");
    });
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-push]");
    if (!b) return;
    e.preventDefault();
    b.disabled = true;
    navigator.serviceWorker.ready.then(function (reg) {
      if (b.getAttribute("data-push") === "desactiver") {
        return reg.pushManager.getSubscription().then(function (ab) {
          if (!ab) return;
          return envoyer("/push/desabonnement", ab.toJSON()).finally(function () { return ab.unsubscribe(); });
        }).then(function () { window.fcToast("Notifications coupées sur cet appareil"); });
      }
      return Notification.requestPermission().then(function (p) {
        if (p !== "granted") throw new Error("permission");
        return fetch("/push/cle", { credentials: "same-origin" }).then(function (r) { return r.text(); });
      }).then(function (cle) {
        return reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: cleBinaire(cle) });
      }).then(function (ab) {
        return envoyer("/push/abonnement", ab.toJSON());
      }).then(function () { window.fcToast("Notifications activées 🔔"); });
    }).catch(function () {
      window.fcToast("Impossible d'activer les notifications", true);
    }).finally(function () { b.disabled = false; verifier(); });
  });
  document.addEventListener("DOMContentLoaded", verifier);
  document.addEventListener("htmx:afterSettle", verifier);
})();

// Passkeys (WebAuthn) : connexion sans mot de passe, second facteur, ajout.
// Le serveur envoie les options en base64url ; le navigateur veut des octets.
(function () {
  "use strict";
  if (!window.PublicKeyCredential) return;
  function enOctets(b64) {
    var s = atob((b64 + "===".slice((b64.length + 3) % 4)).replace(/-/g, "+").replace(/_/g, "/"));
    var o = new Uint8Array(s.length);
    for (var i = 0; i < s.length; i++) o[i] = s.charCodeAt(i);
    return o.buffer;
  }
  function enB64(buf) {
    var o = new Uint8Array(buf), s = "";
    for (var i = 0; i < o.length; i++) s += String.fromCharCode(o[i]);
    return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }
  function jeton() {
    try { return JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) { return ""; }
  }
  function lire(r) {
    return r.json().catch(function () { return {}; }).then(function (d) {
      if (!r.ok) throw new Error(d.erreur || "refusé");
      return d;
    });
  }
  function poster(url, corps) {
    return fetch(url, { method: "POST", credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Jeton": jeton() }, body: JSON.stringify(corps) });
  }
  // Connexion : sans mot de passe (« connexion ») ou second facteur (« verification »).
  function seConnecter(mode) {
    var base = mode === "connexion" ? "/connexion/passkey" : "/connexion/verification";
    return fetch(base + (mode === "connexion" ? "/defi" : "/defi"), { credentials: "same-origin" }).then(lire).then(function (o) {
      o.challenge = enOctets(o.challenge);
      (o.allowCredentials || []).forEach(function (c) { c.id = enOctets(c.id); });
      return navigator.credentials.get({ publicKey: o });
    }).then(function (cred) {
      // La page demandée avant la connexion (une notification touchée).
      var suite = document.querySelector('input[name="suite"]');
      return poster(mode === "connexion" ? "/connexion/passkey?suite=" + encodeURIComponent(suite ? suite.value : "/") : "/connexion/verification/passkey", {
        id: cred.id,
        clientDataJSON: enB64(cred.response.clientDataJSON),
        authenticatorData: enB64(cred.response.authenticatorData),
        signature: enB64(cred.response.signature)
      });
    }).then(lire).then(function (d) { window.location.href = d.suite || "/"; });
  }
  function ajouter() {
    var nom = document.getElementById("nom-passkey");
    var mdp = document.getElementById("mdp-passkey");
    if (mdp && !mdp.value) return Promise.reject(new Error("Tapez votre mot de passe."));
    return creer(fetch("/moi/securite/passkeys/defi", { credentials: "same-origin" }), nom ? nom.value : "", mdp ? mdp.value : "");
  }
  // Remplacer une passkey par une plus solide : le mot de passe part avant la
  // création, car l'appareil efface l'ancienne dès que la nouvelle est créée.
  function remplacer(b) {
    var mdp = b.form.querySelector("[name=mdp]");
    if (!mdp.value) { mdp.focus(); return Promise.reject(new Error("Tapez votre mot de passe.")); }
    return creer(poster("/moi/securite/passkeys/" + b.getAttribute("data-id") + "/remplacer/defi", { mdp: mdp.value }), "", "");
  }
  function creer(options, nom, mdp) {
    return options.then(lire).then(function (o) {
      o.challenge = enOctets(o.challenge);
      o.user.id = enOctets(o.user.id);
      (o.excludeCredentials || []).forEach(function (c) { c.id = enOctets(c.id); });
      return navigator.credentials.create({ publicKey: o });
    }).then(function (cred) {
      return poster("/moi/securite/passkeys", {
        clientDataJSON: enB64(cred.response.clientDataJSON),
        attestationObject: enB64(cred.response.attestationObject),
        nom: nom,
        mdp: mdp
      }).catch(function () { // réseau coupé : l'appareil a la passkey, pas le serveur
        throw new Error("Connexion coupée : passkey non enregistrée. Connectez-vous avec le mot de passe et recommencez.");
      });
    }).then(function (r) {
      if (!r.ok) return lire(r);
      // Pas reload() : la page peut être à une adresse de formulaire
      // (après l'activation de la double authentification).
      window.location.href = "/moi/securite";
    });
  }
  function montrer() {
    document.querySelectorAll("[data-passkey]").forEach(function (b) { b.hidden = false; });
  }
  document.addEventListener("DOMContentLoaded", montrer);
  document.addEventListener("htmx:afterSettle", montrer);
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-passkey]");
    if (!b) return;
    e.preventDefault();
    b.disabled = true;
    var mode = b.getAttribute("data-passkey");
    var action = mode === "ajouter" ? ajouter() : mode === "remplacer" ? remplacer(b) : seConnecter(mode);
    action.catch(function (err) {
      var nom = err && err.name;
      var msg = (err && err.message) || "Passkey refusée.";
      if (nom === "NotAllowedError") msg = mode === "remplacer" ? "Annulé, ou clé plus solide impossible ici. L'ancienne marche toujours." : "Annulé.";
      if (nom === "NotSupportedError" || nom === "ConstraintError") msg = "Cet appareil ne sait pas encore faire cette passkey. Rien n'est changé.";
      if (nom === "InvalidStateError") msg = "Cet appareil a déjà une passkey pour ce compte.";
      if (window.fcToast) window.fcToast(msg, true);
    }).finally(function () { b.disabled = false; });
  });
})();

// Fenêtres par-dessus la page (« Ajouter un plein », « Entretien ») :
// data-ouvrir="id" ouvre, data-fermer ferme ; data-auto : ouverte dès
// l'arrivée sur la page (raccourci « Ajouter un plein »). Dans la fenêtre du
// plein : prix au litre calculé, kilométrage comparé au dernier relevé,
// stations proposées en un toucher.
(function () {
  "use strict";
  function ouvrir(d) {
    if (!d || d.open) return;
    if (d.showModal) d.showModal(); else d.setAttribute("open", "");
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-ouvrir]");
    if (b) { e.preventDefault(); ouvrir(document.getElementById(b.getAttribute("data-ouvrir"))); return; }
    var f = e.target.closest && e.target.closest("[data-fermer]");
    if (f) { var d = f.closest("dialog"); if (d) d.close(); return; }
    // Toucher le fond (hors de la fenêtre) la ferme.
    if (e.target.tagName === "DIALOG" && e.target.classList.contains("fenetre")) {
      var r = e.target.getBoundingClientRect();
      if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) e.target.close();
    }
    var p = e.target.closest && e.target.closest("[data-remplir]");
    if (p) {
      var champ = p.closest("form").querySelector("[name=" + p.getAttribute("data-remplir") + "]");
      if (champ) { champ.value = p.getAttribute("data-valeur"); champ.dispatchEvent(new Event("input", { bubbles: true })); }
    }
  });
  function auto() {
    var d = document.querySelector("dialog.fenetre[data-auto]");
    if (!d) return;
    d.removeAttribute("data-auto");
    ouvrir(d);
    // L'adresse perd « ajout=… » : recharger la page ne rouvre pas la fenêtre.
    try {
      var u = new URL(location.href);
      u.searchParams.delete("ajout");
      history.replaceState(history.state, "", u.pathname + u.search + u.hash);
    } catch (_) { /* rien */ }
  }
  document.addEventListener("DOMContentLoaded", auto);
  document.addEventListener("htmx:afterSettle", auto);

  function nombre(v) { return parseFloat(String(v || "").replace(/\s/g, "").replace(",", ".")); }
  function milliers(n) { return String(Math.round(n)).replace(/\B(?=(\d{3})+(?!\d))/g, "\u202f"); }
  document.addEventListener("input", function (e) {
    var f = e.target.form;
    if (!f || !f.classList.contains("ajout-plein")) return;
    var l = nombre(f.litres && f.litres.value), m = nombre(f.montant && f.montant.value);
    var pl = f.querySelector("[data-prix-litre]");
    if (pl) pl.textContent = l > 0 && m > 0 ? "= " + (m / l).toFixed(3).replace(".", ",") + " le litre" : "";
    var etat = f.querySelector("[data-etat-km]"), dernier = parseInt(f.getAttribute("data-dernier-km"), 10) || 0;
    var km = parseInt(String(f.km.value).replace(/\D/g, ""), 10);
    if (!etat || !dernier) return;
    etat.classList.remove("attention");
    if (!km) { etat.textContent = "Dernier relevé : " + milliers(dernier) + " km"; return; }
    var d = km - dernier;
    if (d < 0) { etat.textContent = "⚠️ Moins que le dernier relevé (" + milliers(dernier) + " km) : vérifiez."; etat.classList.add("attention"); }
    else if (d > 3000) { etat.textContent = "⚠️ +" + milliers(d) + " km depuis le dernier relevé : vérifiez."; etat.classList.add("attention"); }
    else etat.textContent = "+" + milliers(d) + " km depuis le dernier relevé ✓";
  });

  // Chiffres : la période choisie, visible dans la rangée de boutons.
  function centrer() {
    document.querySelectorAll(".defile .active").forEach(function (a) {
      var n = a.parentNode;
      n.scrollLeft = a.offsetLeft - n.offsetLeft - (n.clientWidth - a.offsetWidth) / 2;
    });
  }
  document.addEventListener("DOMContentLoaded", centrer);
  document.addEventListener("htmx:afterSettle", centrer);
})();

// Notes : éditeur de texte (textarea[data-editeur] = numéro de la note,
// vide pour une nouvelle). Le serveur donne le contenu déjà mis en forme
// (<template data-editeur-contenu>) ; à chaque frappe, l'éditeur réécrit
// le texte simple de la note dans le textarea (caché), avec ses signes :
// « # titre », « **gras** », « - puce », « [ ] case », « [photo 12] »… (voir
// internal/notes/format.go). Sans JavaScript, le textarea s'affiche tel quel.
//   - barre d'outils fixe en haut : annuler, gras, italique, souligné,
//     barré, code, cases, puces, numéros, titres, citation, lien, photo,
//     séparation ;
//   - une image collée ou glissée est envoyée (réduite) et posée au
//     curseur ; un texte copié d'une page garde gras, listes et liens ;
//   - Entrée au bout d'une case : la suivante ; sur une case vide : fin ;
//   - un lien touché propose de l'ouvrir.
(function () {
  "use strict";
  function jeton() {
    try { return JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) { return ""; }
  }
  var BLOCS = /^(DIV|P|H[1-6]|UL|OL|LI|BLOCKQUOTE|HR|FIGURE|PRE|SECTION|ARTICLE|HEADER|FOOTER|TABLE|TR)$/;

  // --- Du contenu de l'éditeur au texte de la note -------------------------

  // Le texte tel quel, ses signes précédés d'un « \ » (sauf dans les adresses).
  function echap(t) {
    return t.split(/(https?:\/\/[^\s<>"]+)/).map(function (x, i) {
      if (i % 2) return x;
      return x.replace(/\\/g, "\\\\").replace(/([*_`[])/g, "\\$1").replace(/~~/g, "\\~\\~").replace(/\+\+/g, "\\+\\+");
    }).join("");
  }
  // Une ligne de texte qui ressemblerait à un titre, une puce… : « \ » devant.
  function debut(l) { return /^\s*(#{1,6} |>|[-•] |\d+\. |-{3,}\s*$)/.test(l) ? "\\" + l.replace(/^\s+/, "") : l; }
  function entoure(signe, dedans) {
    var m = /^(\s*)([\s\S]*?)(\s*)$/.exec(dedans);
    return m[2] ? m[1] + signe + m[2] + signe + m[3] : dedans;
  }
  // Italique au milieu d'un mot (« c_ami_on ») : le signe ne serait pas compris
  // (comme dans « un_nom_de_fichier »). Le mot entier passe en italique.
  // suivre : le texte s, puis celui de l'élément c.
  function suivre(s, c) {
    var m = inl(c), avant = c.previousSibling, q;
    while (avant && avant.nodeType === 3 && avant.nodeValue === "") avant = avant.previousSibling;
    if (italique(c) && /^_[\s\S]*_$/.test(m) && (q = /[\p{L}\p{Nd}]+$/u.exec(s))) {
      return s.slice(0, -q[0].length) + "_" + q[0] + m.slice(1);
    }
    if (avant && italique(avant) && /_$/.test(s) && (q = /^[\p{L}\p{Nd}]+/u.exec(m))) {
      return s.slice(0, -1) + q[0] + "_" + m.slice(q[0].length);
    }
    return s + m;
  }
  function italique(n) { return n.tagName === "I" || n.tagName === "EM"; }
  function enLigne(n) {
    var s = "";
    n.childNodes.forEach(function (c) { s = suivre(s, c); });
    return s;
  }
  // Une adresse avec des « _ » dans un texte en italique : elle reste à côté
  // (« _voir_ https://…/Jean_Dupont »), sinon ses « _ » fermeraient l'italique.
  function enItalique(dedans) {
    var l = dedans.split(/(\[(?:\\.|[^\]\\])*\]\([^)\s]*\)|https?:\/\/[^\s]+)/);
    if (!l.some(function (x, i) { return i % 2 && /_/.test(x.replace(/\\_/g, "")); })) return entoure("_", dedans);
    return l.map(function (x, i) { return i % 2 ? x : entoure("_", x); }).join("");
  }
  function inl(c) {
    if (c.nodeType === 3) return echap(c.nodeValue.replace(/[\r\n]+/g, " ").replace(/\u00a0/g, " "));
    if (c.nodeType !== 1) return "";
    var t = c.tagName;
    if (t === "BR") return " ";
    if (t === "INPUT" || c.classList.contains("coche-note") || c.classList.contains("bulle-lien")) return "";
    if (t === "B" || t === "STRONG") return entoure("**", enLigne(c));
    if (t === "I" || t === "EM") return enItalique(enLigne(c));
    if (t === "U" || t === "INS") return entoure("++", enLigne(c));
    if (t === "S" || t === "STRIKE" || t === "DEL") return entoure("~~", enLigne(c));
    if (t === "CODE" || t === "KBD") { var x = c.textContent.replace(/`/g, "'").replace(/\s+/g, " "); return x.trim() ? "`" + x + "`" : x; }
    if (t === "A") {
      var h = c.getAttribute("href") || "", txt = enLigne(c);
      if (!/^(https?:\/\/|mailto:)[^\s"'<>]+$/.test(h)) return txt;
      if (!c.textContent.trim()) return ""; // lien vidé : il ne revient pas
      return c.textContent.trim() === h ? h : "[" + txt + "](" + h + ")";
    }
    // Deux lignes dans un titre : pas de mots collés.
    return BLOCS.test(t) ? (c.previousSibling ? " " : "") + enLigne(c) + (c.nextSibling ? " " : "") : enLigne(c);
  }
  // Le texte d'une ligne de liste ; les listes du dedans vont dans « listes »
  // (écrites après, une ligne par élément), les paragraphes sont séparés.
  function ligneListe(n, listes) {
    var s = "";
    n.childNodes.forEach(function (c) {
      var bloc = c.nodeType === 1 && BLOCS.test(c.tagName);
      if (bloc && s && !/\s$/.test(s)) s += " ";
      if (bloc && /^[UO]L$/.test(c.tagName)) listes.push(c);
      else if (bloc) s += ligneListe(c, listes) + " ";
      else s = suivre(s, c);
    });
    return s;
  }
  // Une note n'a qu'un niveau de liste : celles du dedans suivent leur ligne.
  function liste(n, out) {
    var k = parseInt(n.getAttribute("start"), 10) || 1;
    Array.prototype.forEach.call(n.children, function (li) {
      if (/^[UO]L$/.test(li.tagName)) { liste(li, out); return; }
      var dedans = [], l = ligneListe(li, dedans).trim();
      if (l) out.push((n.tagName === "UL" ? "- " : (k++) + ". ") + l);
      dedans.forEach(function (d) { liste(d, out); });
    });
  }
  // Les lignes d'un élément qui contient des blocs (l'éditeur, une div…).
  function blocs(racine, out) {
    var ligne = null;
    function finir() { if (ligne !== null) { out.push(debut(ligne)); ligne = null; } }
    racine.childNodes.forEach(function (n) {
      if (n.nodeType === 3) {
        if (n.nodeValue.replace(/[\r\n]/g, "") !== "") ligne = suivre(ligne || "", n);
        return;
      }
      if (n.nodeType !== 1) return;
      var t = n.tagName;
      if (n.classList.contains("photo-attente")) { finir(); return; } // photo en route
      if (n.hasAttribute("data-photo")) { finir(); out.push("[photo " + n.getAttribute("data-photo") + "]"); return; }
      if (n.hasAttribute("data-case")) {
        finir();
        out.push((n.getAttribute("data-cochee") === "1" ? "[x] " : "[ ] ") + enLigne(n).trim());
        return;
      }
      if (t === "BR") { if (ligne === null) out.push(""); else finir(); return; }
      if (t === "HR") { finir(); out.push("---"); return; }
      if (/^H[1-6]$/.test(t)) {
        finir();
        var titre = enLigne(n).trim();
        out.push(titre && "###".slice(0, Math.min(3, +t[1])) + " " + titre);
        return;
      }
      if (t === "UL" || t === "OL") {
        finir();
        liste(n, out);
        return;
      }
      if (t === "BLOCKQUOTE") {
        finir();
        var sous = [];
        blocs(n, sous);
        // Un titre, une liste, une photo n'existent pas dans une citation : ils
        // en sortent (« \ » devant : du texte qui y ressemble seulement).
        sous.forEach(function (l) {
          out.push(/^(#{1,3} |- |\d+\. |\[[ x]\] |\[photo \d+\]|---$)/.test(l) ? l : l ? "> " + l : ">");
        });
        return;
      }
      if (BLOCS.test(t)) {
        finir();
        var d = [];
        blocs(n, d);
        if (!d.length) d.push("");
        d.forEach(function (l) { out.push(l); });
        return;
      }
      ligne = suivre(ligne || "", n);
    });
    finir();
  }
  // Après un collage, chaque bloc (paragraphe, liste, titre…) redevient un
  // enfant direct de l'éditeur (le navigateur les imbrique dans la ligne).
  function aplatir(ed) {
    Array.prototype.slice.call(ed.children).forEach(function (n) {
      if (!/^(DIV|P)$/.test(n.tagName) || n.hasAttribute("data-case") || n.hasAttribute("data-photo")) return;
      if (!Array.prototype.some.call(n.children, function (c) { return BLOCS.test(c.tagName); })) return;
      var morceaux = [], ligne = null;
      Array.prototype.slice.call(n.childNodes).forEach(function (c) {
        if (c.nodeType === 1 && BLOCS.test(c.tagName)) { ligne = null; morceaux.push(c); return; }
        if (c.nodeType === 1 && c.tagName === "BR") { ligne = null; return; }
        if (!ligne) { ligne = document.createElement("div"); morceaux.push(ligne); }
        ligne.appendChild(c);
      });
      morceaux.forEach(function (m) { ed.insertBefore(m, n); });
      ed.removeChild(n);
      aplatir(ed);
    });
  }
  function texte(ed) {
    var l = [];
    blocs(ed, l);
    while (l.length && l[l.length - 1] === "") l.pop();
    return l.join("\n");
  }

  // --- Coller : seulement une mise en forme simple, sûre -------------------

  var GARDE = { B: "b", STRONG: "b", I: "i", EM: "i", U: "u", S: "s", STRIKE: "s", DEL: "s", CODE: "code",
    H1: "h1", H2: "h2", H3: "h3", H4: "h3", H5: "h3", H6: "h3", UL: "ul", OL: "ol", LI: "li",
    BLOCKQUOTE: "blockquote", P: "div", DIV: "div", BR: "br", HR: "hr", A: "a", PRE: "div", TR: "div", TABLE: "div" };
  // La mise en forme écrite en style (Google Docs, Word…) : gras, italique,
  // souligné, barré ; « font-weight: normal » annule un <b>.
  // (L'attribut est lu comme du texte : la CSP de la page empêche le
  // navigateur d'appliquer les styles collés.)
  function styles(n) {
    var a = (n.getAttribute("style") || "").toLowerCase(), l = [];
    var val = function (nom) { var m = new RegExp("(?:^|;)\\s*" + nom + "\\s*:\\s*([^;!]+)").exec(a); return m ? m[1].trim() : ""; };
    var g = val("font-weight");
    if (g === "bold" || g === "bolder" || +g >= 600) l.push("b");
    if (val("font-style") === "italic") l.push("i");
    var d = val("text-decoration") + " " + val("text-decoration-line");
    if (/underline/.test(d)) l.push("u");
    if (/line-through/.test(d)) l.push("s");
    return { ajout: l, sansGras: g === "normal" || g === "lighter" || (g !== "" && +g < 600) };
  }
  function nettoyer(src, dst) {
    src.childNodes.forEach(function (n) {
      if (n.nodeType === 3) { dst.appendChild(document.createTextNode(n.nodeValue)); return; }
      if (n.nodeType !== 1 || /^(SCRIPT|STYLE|META|LINK|TITLE|NOSCRIPT|TEMPLATE|IFRAME|OBJECT|SVG|BUTTON|INPUT|SELECT|TEXTAREA)$/.test(n.tagName)) return;
      // Photo d'une note (coupée, puis collée) ; « paste » écarte celles d'une autre.
      if (n.hasAttribute("data-photo")) {
        if (/^\d+$/.test(n.getAttribute("data-photo"))) dst.appendChild(figure(n.getAttribute("data-photo")));
        return;
      }
      // Case copiée d'une note : elle reste une case, cochée ou non.
      if (n.hasAttribute("data-case")) {
        var k = caseVide("");
        k.removeChild(k.firstChild);
        k.setAttribute("data-cochee", n.getAttribute("data-cochee") === "1" ? "1" : "0");
        dst.appendChild(k);
        nettoyer(n, k);
        return;
      }
      var tag = GARDE[n.tagName], st = styles(n);
      if (tag === "b" && st.sansGras) tag = null; // Google Docs : <b style="font-weight:normal"> autour de tout
      // Gras, italique… donnés par le style : des balises autour du contenu.
      var ici = dst;
      st.ajout.forEach(function (t) { if (t !== tag) { var x = document.createElement(t); ici.appendChild(x); ici = x; } });
      // Tableau : une espace entre deux cases de texte (« Lundi Pâtes »).
      if (/^T[DH]$/.test(n.tagName) && n.previousElementSibling && !n.querySelector("p, div, ul, ol, h1, h2, h3")) dst.appendChild(document.createTextNode(" "));
      if (!tag) { nettoyer(n, ici); return; }
      var e = document.createElement(tag);
      if (tag === "a") {
        var h = n.getAttribute("href") || "";
        if (!/^(https?:\/\/|mailto:)/.test(h)) { nettoyer(n, ici); return; }
        e.setAttribute("href", h);
      }
      ici.appendChild(e);
      nettoyer(n, e);
    });
  }
  // Les balises qui portent une mise en forme (pas seulement des lignes).
  var MISE_EN_FORME = "[data-case], [data-photo], b, i, u, s, code, a, h1, h2, h3, ul, ol, blockquote, hr";
  // Un texte brut qui porte déjà des balises (« <b>…</b> ») ou des signes
  // de mise en forme (« **gras** », « # titre », « - [ ] case »…).
  var BALISES = /<\/?(b|strong|i|em|u|s|a|p|div|br|ul|ol|li|h[1-6]|blockquote|code|span)\b[^>]*>/i;
  var SIGNES = /\*\*[^*\n]+\*\*|~~[^~\n]+~~|\+\+[^+\n]+\+\+|(^|\n)\s*#{1,3} \S|(^|\n)\s*(?:[-*] )?\[[ xX]\] |\[[^\]\n]+\]\((?:https?:\/\/|mailto:)|(^|[\s(])_[^_\n]+_(?=$|[\s.,;:!?)])|(^|\n)\s*> \S|`[^`\n]+`/;

  // --- Petits outils de sélection --------------------------------------------

  function blocCurseur(ed) {
    var s = window.getSelection();
    if (!s.rangeCount) return null;
    var n = s.getRangeAt(0).startContainer;
    if (n === ed) return ed.childNodes[s.getRangeAt(0).startOffset] || ed.lastChild;
    while (n && n.parentNode !== ed) n = n.parentNode;
    return n;
  }
  function curseurAuBout(el) {
    var r = document.createRange();
    r.selectNodeContents(el);
    r.collapse(false);
    var s = window.getSelection();
    s.removeAllRanges();
    s.addRange(r);
  }
  function ligneVide() { var d = document.createElement("div"); d.appendChild(document.createElement("br")); return d; }
  // Pose un bloc après celui du curseur (à sa place s'il est vide), et
  // une ligne vide après, où l'on continue d'écrire.
  function poser(ed, el, apres) {
    var l = apres && apres.parentNode === ed ? apres : blocCurseur(ed);
    if (l && l.parentNode === ed && l.nodeType === 1 && !l.hasAttribute("data-photo") && l.tagName !== "HR" && l.textContent === "" && !l.querySelector("img")) {
      ed.replaceChild(el, l);
    } else if (l && l.parentNode === ed) {
      ed.insertBefore(el, l.nextSibling);
    } else {
      ed.appendChild(el);
    }
    var suite = el.nextSibling;
    if (!suite || suite.nodeType !== 1 || suite.hasAttribute("data-photo") || suite.tagName === "HR") {
      suite = ligneVide();
      ed.insertBefore(suite, el.nextSibling);
    }
    return suite;
  }
  function figure(id) {
    var f = document.createElement("figure");
    f.className = "photo-texte";
    f.contentEditable = "false";
    f.setAttribute("data-photo", id);
    f.setAttribute("draggable", "false");
    f.innerHTML = '<img alt="Photo de la note" draggable="false"><span class="outils-photo">' +
      '<button type="button" class="monter-photo" aria-label="Monter la photo">↑</button>' +
      '<button type="button" class="descendre-photo" aria-label="Descendre la photo">↓</button>' +
      '<button type="button" class="retirer-photo" aria-label="Retirer la photo du texte">✕</button></span>';
    f.querySelector("img").src = "/notes/photos/" + id;
    return f;
  }
  // Une photo ou une séparation n'est pas une ligne où l'on écrit : il en
  // faut toujours une avant (en tête) et après (à la fin, entre deux photos),
  // sinon le curseur ne peut pas y aller.
  function figee(n) { return n && n.nodeType === 1 && (n.hasAttribute("data-photo") || n.tagName === "HR"); }
  function garantirLignes(ed) {
    if (figee(ed.firstChild)) ed.insertBefore(ligneVide(), ed.firstChild);
    Array.prototype.slice.call(ed.children).forEach(function (n) {
      if (figee(n) && (!n.nextSibling || figee(n.nextSibling))) ed.insertBefore(ligneVide(), n.nextSibling);
    });
  }
  function caseVide(texte) {
    var d = document.createElement("div");
    d.className = "case-note";
    d.setAttribute("data-case", "");
    d.setAttribute("data-cochee", "0");
    if (texte) d.appendChild(document.createTextNode(texte)); else d.appendChild(document.createElement("br"));
    return d;
  }

  var OUTILS = [
    ["undo", "↶", "Annuler"], ["redo", "↷", "Refaire"], null,
    ["bold", "<b>G</b>", "Gras"], ["italic", "<i>I</i>", "Italique"], ["underline", "<u>S</u>", "Souligné"],
    ["strikeThrough", "<s>B</s>", "Barré"], ["code", "&lt;/&gt;", "Code"], null,
    ["case", "☑", "Case à cocher"], ["insertUnorderedList", "•≡", "Liste à puces"], ["insertOrderedList", "1≡", "Liste numérotée"], null,
    ["h1", "T1", "Titre"], ["h2", "T2", "Sous-titre"], ["h3", "T3", "Petit titre"], ["blockquote", "❝", "Citation"], null,
    ["lien", "🔗", "Lien"], ["photo", "📷", "Photo ici"], ["hr", "―", "Ligne de séparation"]
  ];

  function monter(t) {
    if (t.hasAttribute("data-editeur-pret")) return;
    // Le contenu mis en forme : juste après le textarea (ou dans le formulaire, pour une note).
    var modele = t.nextElementSibling;
    if (!modele || !modele.matches("template[data-editeur-contenu]")) modele = t.form && t.form.querySelector("template[data-editeur-contenu]");
    if (!modele) return;
    var avecPhotos = t.hasAttribute("data-editeur"); // les notes seulement
    t.setAttribute("data-editeur-pret", "");
    var lecture = t.disabled || !!t.closest("fieldset[disabled]");
    var id = t.getAttribute("data-editeur");
    var ed = document.createElement("div");
    ed.className = "editeur-note" + (avecPhotos ? "" : " court");
    ed.contentEditable = lecture ? "false" : "true";
    ed.setAttribute("role", "textbox");
    ed.setAttribute("aria-multiline", "true");
    ed.setAttribute("aria-label", "Texte de la note");
    ed.appendChild(modele.content.cloneNode(true));
    if (!ed.firstChild) ed.appendChild(ligneVide());
    garantirLignes(ed);
    t.hidden = true;
    // Hors du <label> du textarea (un clic dans un label irait au textarea caché).
    var lieu = t.closest("label") || t;
    lieu.parentNode.insertBefore(ed, lieu.nextSibling);
    if (lecture) {
      ed.querySelectorAll("button").forEach(function (x) { x.hidden = true; });
      return;
    }
    var barre = document.createElement("div");
    barre.className = "barre-note";
    barre.setAttribute("role", "toolbar");
    barre.setAttribute("aria-label", "Mise en forme");
    OUTILS.forEach(function (o) {
      if (o && o[0] === "photo" && !avecPhotos) return;
      if (!o) { var sep = document.createElement("span"); sep.className = "sep"; barre.appendChild(sep); return; }
      var b = document.createElement("button");
      b.type = "button";
      b.setAttribute("data-outil", o[0]);
      b.setAttribute("aria-label", o[2]);
      b.title = o[2];
      b.innerHTML = o[1];
      barre.appendChild(b);
    });
    var fichier = document.createElement("input");
    fichier.type = "file";
    fichier.accept = "image/*";
    fichier.multiple = true;
    fichier.hidden = true;
    barre.appendChild(fichier);
    lieu.parentNode.insertBefore(barre, ed);

    var photos = {}; // les photos de cette note, même retirées du texte
    ed.querySelectorAll("figure[data-photo]").forEach(function (f) { photos[f.getAttribute("data-photo")] = true; });
    var maj = function () { t.value = texte(ed); etape(); };

    // ↶ ↷ : nos propres étapes. Celles du navigateur ignorent ce que le script
    // change (cases, photos) : « ↶ » juste après « ☑ » effaçait une lettre.
    var etapes = [], ou = -1, frappe = false, derniereFrappe = 0;
    function contenu() {
      var k = ed.cloneNode(true);
      k.querySelectorAll(".bulle-lien, .photo-attente").forEach(function (x) { x.remove(); });
      return k.innerHTML;
    }
    // Le curseur : le chemin depuis l'éditeur (rang de chaque bloc), puis la place.
    function placeCurseur() {
      var s = window.getSelection(), l = [];
      if (!s.rangeCount || !ed.contains(s.focusNode)) return null;
      for (var n = s.focusNode; n !== ed; n = n.parentNode) l.unshift(Array.prototype.indexOf.call(n.parentNode.childNodes, n));
      return { chemin: l, place: s.focusOffset };
    }
    function remettreCurseur(c) {
      if (!c) return;
      var n = ed;
      c.chemin.forEach(function (i) { n = n.childNodes[i] || n; });
      var r = document.createRange();
      r.setStart(n, Math.min(c.place, n.nodeType === 3 ? n.length : n.childNodes.length));
      r.collapse(true);
      var s = window.getSelection();
      s.removeAllRanges();
      s.addRange(r);
    }
    // Ce qu'on tape d'affilée est une seule étape ; 60 au plus.
    function etape() {
      var h = contenu(), tape = frappe, m = Date.now();
      frappe = false;
      if (ou >= 0 && etapes[ou].h === h) return;
      var suite = tape && ou > 0 && etapes[ou].tape && m - derniereFrappe < 1000 && etapes[ou].n < 30;
      etapes.length = ou + 1;
      if (suite) etapes[ou] = { h: h, c: placeCurseur(), tape: true, n: etapes[ou].n + 1 };
      else etapes.push({ h: h, c: placeCurseur(), tape: tape, n: 1 });
      if (etapes.length > 60) etapes.shift();
      ou = etapes.length - 1;
      derniereFrappe = m;
    }
    function reprendre(sens) {
      if (ed.querySelector(".photo-attente")) { window.fcToast("Attendez la fin de l'envoi de la photo"); return; }
      maj(); // la dernière frappe
      var e = etapes[ou + sens];
      if (!e) return;
      ou += sens;
      bulle = null; // partie avec le contenu
      ed.innerHTML = e.h;
      e.h = contenu(); // relu, le navigateur l'écrit parfois autrement
      remettreCurseur(e.c);
      derniere = null;
      derniereFrappe = 0;
      t.value = texte(ed);
    }
    // Chaque étape garde le dernier curseur qu'on y a eu : ↶ le remet là.
    function noterCurseur() {
      if (!ed.isConnected) { document.removeEventListener("selectionchange", noterCurseur); return; } // page quittée
      var c = etapes[ou] && placeCurseur();
      if (c) etapes[ou].c = c;
    }
    document.addEventListener("selectionchange", noterCurseur);
    ed.addEventListener("keydown", noterCurseur); // « selectionchange » arrive parfois après la frappe
    ed.addEventListener("beforeinput", function (e) {
      noterCurseur();
      if (e.inputType !== "historyUndo" && e.inputType !== "historyRedo") return;
      e.preventDefault();
      reprendre(e.inputType === "historyUndo" ? -1 : 1);
    });
    ed.addEventListener("keydown", function (e) {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || !/^[zy]$/i.test(e.key)) return;
      e.preventDefault();
      reprendre(e.key.toLowerCase() === "y" || e.shiftKey ? 1 : -1);
    });
    ed.addEventListener("input", function (e) { frappe = /^(insertText|insertCompositionText|delete)/.test(e.inputType || ""); });
    ed.addEventListener("input", function () { garantirLignes(ed); });
    var derniere = null; // bloc du curseur avant de toucher un bouton
    var memo = function () { var b = blocCurseur(ed); if (b) derniere = b; };
    ed.addEventListener("input", maj);
    ed.addEventListener("keyup", memo);
    ed.addEventListener("mouseup", memo);
    ed.addEventListener("blur", maj);
    // « Enregistrer » pendant l'envoi d'une photo : elle manquerait. On prévient ;
    // un second appui enregistre sans elle (réseau trop lent).
    var prevenu = false;
    t.form.addEventListener("submit", function (e) {
      if (!ed.querySelector(".photo-attente") || prevenu) return;
      prevenu = true;
      e.preventDefault();
      e.stopImmediatePropagation();
      window.fcToast("Photo en cours d'envoi : attendez un peu, ou touchez encore pour enregistrer sans elle", true);
    }, true);
    t.form.addEventListener("submit", maj);
    try { document.execCommand("defaultParagraphSeparator", false, "div"); } catch (_) { /* rien */ }
    try { document.execCommand("styleWithCSS", false, false); } catch (_) { /* rien */ }

    // Coller : les images sont envoyées ; le reste, nettoyé.
    ed.addEventListener("paste", function (e) {
      var cd = e.clipboardData;
      if (!cd) return;
      var images = Array.prototype.filter.call(cd.files || [], function (f) { return /^image\//.test(f.type); });
      e.preventDefault();
      var html = cd.getData("text/html"), brut = cd.getData("text/plain");
      var src = html && new DOMParser().parseFromString(html, "text/html").body;
      // Excel, Word… : du texte, et son image à côté. Le texte d'abord.
      if (images.length && !(src && src.textContent.trim())) { memo(); images.forEach(function (f) { envoyer(f); }); return; }
      // Texte qui porte des signes ou des balises écrits en clair (Méli-Mélo :
      // « **<u>Pneu :</u>** », « ![](attachment:680) ») : le serveur le met en forme.
      var aSignes = function (t) { return SIGNES.test(t) || BALISES.test(t) || /!\[[^\]\n]*\]\(/.test(t); };
      if (html) {
        var propre = document.createElement("div");
        nettoyer(src, propre);
        // Seulement les photos de cette note, et pas deux fois la même.
        propre.querySelectorAll("figure[data-photo]").forEach(function (f) {
          var p = f.getAttribute("data-photo");
          if (!photos[p] || ed.querySelector('figure[data-photo="' + p + '"]')) f.remove();
        });
        if (!propre.querySelector(MISE_EN_FORME)) {
          var lignes = brut || propre.innerText || propre.textContent;
          if (aSignes(lignes)) { collerSignes(lignes); return; }
        }
        if (propre.querySelector("[data-case], [data-photo]")) collerBlocs(propre);
        else {
          if (propre.querySelectorAll("div, h1, h2, h3, ul, ol, blockquote, hr").length > 1) ligneLibre();
          document.execCommand("insertHTML", false, propre.innerHTML);
        }
        aplatir(ed);
        garantirLignes(ed);
        maj();
      } else if (aSignes(brut)) {
        collerSignes(brut);
      } else {
        if (/\n./.test(brut)) ligneLibre();
        document.execCommand("insertText", false, brut);
        maj();
      }
    });
    // Plusieurs lignes à coller par-dessus tout le texte (ou sur une ligne vide) :
    // si celle qui reste est un titre, une liste, une citation ou une case, elle
    // redevient une ligne simple, sinon tout prendrait sa forme.
    function ligneLibre() {
      if (!window.getSelection().isCollapsed) document.execCommand("delete", false, null);
      var b = blocCurseur(ed);
      if (!b || b.nodeType !== 1 || b.parentNode !== ed || figee(b) || b.textContent.trim() !== "") return;
      if (b.tagName === "DIV" && !b.hasAttribute("data-case")) return;
      var v = ligneVide();
      ed.replaceChild(v, b);
      curseurAuBout(v);
    }
    // Des cases ou des photos : posées ligne par ligne sous le curseur
    // (« insertHTML » les collerait toutes dans la même ligne).
    function collerBlocs(propre) {
      if (!window.getSelection().isCollapsed) document.execCommand("delete", false, null);
      var apres = blocCurseur(ed), vide = apres && apres.textContent === "" && !figee(apres) && !(apres.querySelector && apres.querySelector("img")) ? apres : null;
      var ligne = null, fin = null;
      Array.prototype.slice.call(propre.childNodes).forEach(function (x) {
        if (x.nodeType === 1 && BLOCS.test(x.tagName)) { ligne = null; fin = x; }
        else {
          if (!ligne && x.nodeType === 3 && x.nodeValue.trim() === "") return;
          if (ligne) { ligne.appendChild(x); return; }
          fin = ligne = document.createElement("div");
          ligne.appendChild(x);
        }
        ed.insertBefore(fin, apres ? apres.nextSibling : null);
        apres = fin;
      });
      if (vide && fin) vide.remove();
      garantirLignes(ed);
      if (fin) curseurAuBout(figee(fin) ? fin.nextSibling : fin);
    }
    // Texte avec des signes (« **gras** »…) : le serveur le met en forme
    // comme une note enregistrée (même règles), puis il est inséré.
    function collerSignes(brut) {
      var r = window.getSelection().rangeCount ? window.getSelection().getRangeAt(0).cloneRange() : null;
      fetch("/riche/apercu", { method: "POST", credentials: "same-origin",
        headers: { "X-Jeton": jeton(), "Content-Type": "application/json" }, body: JSON.stringify({ texte: brut }) })
        .then(function (rep) { if (!rep.ok) throw new Error("refusé"); return rep.text(); })
        .then(function (h) {
          ed.focus();
          if (r) { var s = window.getSelection(); s.removeAllRanges(); s.addRange(r); }
          // Une seule ligne de texte : collée dans la ligne en cours.
          var une = /^<div>(?:(?!<div|<\/div>)[\s\S])*<\/div>$/.test(h);
          var recu = document.createElement("div");
          recu.innerHTML = h;
          if (recu.querySelector("[data-case], [data-photo]")) collerBlocs(recu);
          else {
            if (!une) ligneLibre();
            document.execCommand("insertHTML", false, une ? h.slice(5, -6) : h);
          }
          aplatir(ed);
          garantirLignes(ed);
          maj();
        })
        .catch(function () { document.execCommand("insertText", false, brut); maj(); });
    }
    // Une photo de la note ne se glisse pas (↑ ↓ la déplacent).
    ed.addEventListener("dragstart", function (e) { if (e.target.closest && e.target.closest("figure[data-photo]")) e.preventDefault(); });
    // Glisser une image dans la note.
    ed.addEventListener("dragover", function (e) { if (e.dataTransfer && Array.prototype.some.call(e.dataTransfer.types, function (x) { return x === "Files"; })) e.preventDefault(); });
    ed.addEventListener("drop", function (e) {
      var fs = e.dataTransfer && Array.prototype.filter.call(e.dataTransfer.files || [], function (f) { return /^image\//.test(f.type); });
      if (!fs || !fs.length) return;
      e.preventDefault();
      if (document.caretRangeFromPoint) {
        var r = document.caretRangeFromPoint(e.clientX, e.clientY);
        if (r) { var s = window.getSelection(); s.removeAllRanges(); s.addRange(r); memo(); }
      }
      // Chaque photo se pose sous la précédente (« derniere »), dans l'ordre.
      fs.forEach(function (f) { envoyer(f); });
    });
    // Cases cochées dans l'éditeur ; ✕ d'une photo ; lien touché.
    ed.addEventListener("change", maj);
    var bulle = null;
    function fermerBulle() { if (bulle) { bulle.remove(); bulle = null; } }
    ed.addEventListener("click", function (e) {
      fermerBulle();
      // Toucher la case (à gauche de la ligne) : cochée / décochée.
      var cs = e.target.closest && e.target.closest("[data-case]");
      if (cs && e.clientX - cs.getBoundingClientRect().left < 30) {
        e.preventDefault();
        cs.setAttribute("data-cochee", cs.getAttribute("data-cochee") === "1" ? "0" : "1");
        maj();
        return;
      }
      var mv = e.target.closest(".monter-photo, .descendre-photo");
      if (mv) {
        e.preventDefault();
        var fg = mv.closest("figure"), haut = mv.classList.contains("monter-photo");
        // Saute par-dessus le bloc voisin (une ligne vide comprise).
        var voisin = haut ? fg.previousElementSibling : fg.nextElementSibling;
        if (voisin) {
          if (haut) ed.insertBefore(fg, voisin); else ed.insertBefore(fg, voisin.nextSibling);
          garantirLignes(ed);
          maj();
          fg.scrollIntoView({ block: "nearest" });
        }
        return;
      }
      var x = e.target.closest(".retirer-photo");
      if (x) {
        e.preventDefault();
        var f = x.closest("figure");
        f.parentNode.removeChild(f);
        garantirLignes(ed);
        maj();
        window.fcToast("Photo retirée du texte : elle reste en bas de la note");
        return;
      }
      if (e.target.closest("figure[data-photo]")) { e.preventDefault(); return; }
      var a = e.target.closest("a[href]");
      if (a && !a.closest("figure")) {
        e.preventDefault();
        bulle = document.createElement("span");
        bulle.className = "bulle-lien";
        bulle.contentEditable = "false";
        var o = document.createElement("a");
        o.href = a.href;
        o.target = "_blank";
        o.rel = "noopener noreferrer";
        o.textContent = "↗ Ouvrir le lien";
        bulle.appendChild(o);
        a.parentNode.insertBefore(bulle, a.nextSibling);
      }
    });
    // On écrit après avoir touché un lien : la bulle s'en va, sinon le texte
    // irait dedans et ne serait pas enregistré.
    ed.addEventListener("keydown", fermerBulle);
    // Entrée au bout d'une case : la suivante ; sur une case vide : fin.
    // Maj+Entrée fait comme Entrée : un saut dans la ligne serait perdu à
    // l'enregistrement (une note s'écrit ligne par ligne).
    ed.addEventListener("keydown", function (e) {
      if (e.key !== "Enter" || e.isComposing) return;
      var l = blocCurseur(ed);
      if (!l || l.nodeType !== 1 || !l.hasAttribute("data-case")) {
        if (e.shiftKey) { e.preventDefault(); document.execCommand("insertParagraph", false, null); }
        return;
      }
      var s = window.getSelection(), r = document.createRange();
      r.selectNodeContents(l);
      r.setEnd(s.getRangeAt(0).startContainer, s.getRangeAt(0).startOffset);
      if (r.toString().length !== l.textContent.length) {
        // Au milieu de la case : le navigateur la coupe en deux, et la copie
        // garde la coche. Seul le premier morceau écrit reste coché.
        var avant = l.previousSibling, apres = l.nextSibling;
        if (e.shiftKey) { e.preventDefault(); document.execCommand("insertParagraph", false, null); }
        setTimeout(function () {
          var n = avant ? avant.nextSibling : ed.firstChild, deja = false;
          for (; n && n !== apres; n = n.nextSibling) {
            if (n.nodeType !== 1 || !n.hasAttribute("data-case") || n.getAttribute("data-cochee") !== "1") continue;
            if (deja || n.textContent.trim() === "") n.setAttribute("data-cochee", "0");
            else deja = true;
          }
          maj();
        }, 0);
        return;
      }
      e.preventDefault();
      if (l.textContent.trim() === "") {
        var v = ligneVide();
        ed.replaceChild(v, l);
        curseurAuBout(v);
      } else {
        var n = caseVide("");
        ed.insertBefore(n, l.nextSibling);
        curseurAuBout(n);
      }
      maj();
    });

    // La barre : le curseur reste dans le texte.
    barre.addEventListener("mousedown", function (e) { if (e.target.closest("button")) e.preventDefault(); });
    barre.addEventListener("click", function (e) {
      var b = e.target.closest("button[data-outil]");
      if (!b) return;
      var o = b.getAttribute("data-outil");
      if (document.activeElement !== ed && o !== "photo") { ed.focus(); if (derniere && derniere.parentNode === ed) curseurAuBout(derniere); }
      if (plusieurs(o)) { maj(); memo(); return; }
      var bl = blocCurseur(ed);
      switch (o) {
        case "h1": case "h2": case "h3": case "blockquote":
          var deja = bl && bl.nodeType === 1 && (bl.tagName === o.toUpperCase() || (o === "blockquote" && bl.closest && bl.closest("blockquote")));
          // Une ligne de liste en sort d'abord (un titre dans une puce serait perdu).
          if (bl && /^[UO]L$/.test(bl.tagName)) puces(bl.tagName === "UL" ? "insertUnorderedList" : "insertOrderedList");
          document.execCommand("formatBlock", false, deja ? "div" : o);
          break;
        case "case":
          if (bl && bl.nodeType === 1 && bl.hasAttribute("data-case")) {
            ligneSimple(bl);
          } else if (bl && bl.parentNode === ed && bl.nodeType === 1 && (/^[UO]L$/.test(bl.tagName) || bl.querySelector("ul, ol"))) {
            // Liste à puces : une case par puce (celles du dessous aussi).
            var ici = window.getSelection().anchorNode, but = null;
            ici = ici && (ici.nodeType === 1 ? ici : ici.parentElement);
            ici = ici && ici.closest("li");
            enCases(bl, function (k, puce) { ed.insertBefore(k, bl); if (puce && puce === ici || !but) but = k; });
            ed.removeChild(bl);
            if (but) curseurAuBout(but);
          } else if (bl && bl.parentNode === ed && bl.nodeType === 1 && /^(DIV|P|H[1-6])$/.test(bl.tagName)) {
            var c = caseVide("");
            c.removeChild(c.lastChild); // la ligne garde son texte (ou son <br>)
            enfants(bl, c);
            if (!c.firstChild) c.appendChild(document.createElement("br"));
            ed.replaceChild(c, bl);
            curseurAuBout(c);
          } else {
            var c2 = caseVide("");
            poser(ed, c2, bl);
            curseurAuBout(c2);
          }
          break;
        case "code":
          var s = window.getSelection();
          if (!s.rangeCount || s.isCollapsed) { window.fcToast("Sélectionnez d'abord le texte"); return; }
          var dans = s.anchorNode && s.anchorNode.parentElement && s.anchorNode.parentElement.closest("code");
          if (dans && ed.contains(dans)) {
            dans.replaceWith(document.createTextNode(dans.textContent));
          } else {
            var code = document.createElement("code");
            code.textContent = s.toString();
            var r = s.getRangeAt(0);
            r.deleteContents();
            r.insertNode(code);
          }
          break;
        case "lien":
          var sel = window.getSelection().toString();
          var u = window.prompt("Adresse du lien (https://…)", /^https?:\/\//.test(sel) ? sel : "https://");
          if (!u || !/^(https?:\/\/|mailto:)\S+$/.test(u.trim())) return;
          if (sel) document.execCommand("createLink", false, u.trim());
          else document.execCommand("insertText", false, u.trim());
          break;
        case "hr":
          var hr = document.createElement("hr");
          hr.contentEditable = "false";
          curseurAuBout(poser(ed, hr, bl));
          break;
        case "photo":
          if (!id) {
            // Note pas encore enregistrée : elle l'est d'abord (la photo a besoin d'elle).
            maj();
            window.fcToast("La note s'enregistre d'abord ; touchez ensuite de nouveau 📷");
            var sv = t.form.querySelector("button[name=suite]");
            if (sv) sv.click(); else t.form.requestSubmit();
            return;
          }
          fichier.click();
          return;
        case "undo": case "redo":
          reprendre(o === "undo" ? -1 : 1);
          memo();
          return;
        default:
          // Un titre ou une case devient une puce : d'abord une ligne simple
          // (sinon la liste se met dedans, et n'est pas enregistrée).
          if (/List$/.test(o) && bl && bl.nodeType === 1 && bl.parentNode === ed && window.getSelection().isCollapsed &&
              (/^H[1-6]$/.test(bl.tagName) || bl.hasAttribute("data-case"))) ligneSimple(bl);
          if (/List$/.test(o)) puces(o); else document.execCommand(o, false, null);
      }
      maj();
      memo();
    });
    // Liste mise ou enlevée. Chrome remet le curseur au début de la ligne : la
    // suite de la phrase s'écrivait devant (« lait », •, « frais » : « fraislait »).
    function puces(commande) {
      var s = window.getSelection(), seul = s.isCollapsed && ed.contains(s.focusNode), r = document.createRange();
      // La ligne du curseur : la puce, ou la ligne de l'éditeur.
      var ligne = function () { var n = s.focusNode; return n && ((n.nodeType === 1 ? n : n.parentElement).closest("li") || blocCurseur(ed)); };
      if (seul && ligne()) { r.selectNodeContents(ligne()); r.setEnd(s.focusNode, s.focusOffset); }
      var place = r.toString().length;
      document.execCommand(commande, false, null);
      if (!seul || !place || !ligne()) return;
      var textes = document.createTreeWalker(ligne(), NodeFilter.SHOW_TEXT), t;
      while ((t = textes.nextNode())) {
        if (place <= t.length) { s.collapse(t, place); return; }
        place -= t.length;
      }
    }
    // Plusieurs lignes sélectionnées : ☑ et T1 à T3 se mettent sur chacune (la
    // première seulement devenait une case ; un titre les collait en une ligne).
    // Vrai : tout est fait. Faux : au bouton de faire comme d'habitude.
    function plusieurs(o) {
      var l = lignesChoisies(), titre = /^h[1-3]$/.test(o), k = o === "case";
      if (l.length < 2) return false;
      if (o === "code") { window.fcToast("Le code se met sur une seule ligne à la fois"); return true; }
      var forme = function (n) { return n.hasAttribute("data-case") || /^H[1-6]$/.test(n.tagName); };
      if (!titre && !k) {
        // Puces, numéros, citation : d'abord des lignes simples, comme pour une seule.
        if (!/List$|^blockquote$/.test(o) || !l.some(forme)) return false;
        choisir(l.map(function (n) { return forme(n) ? changer(n, document.createElement("div")) : n; }));
        return false;
      }
      // Toutes le sont déjà : elles redeviennent des lignes simples.
      var pareil = function (n) { return k ? n.hasAttribute("data-case") : n.tagName === o.toUpperCase(); };
      var deja = l.every(pareil), faites = [];
      l.forEach(function (n) {
        if (!deja && pareil(n)) { faites.push(n); return; }
        if (forme(n) || /^(DIV|P)$/.test(n.tagName) && !n.querySelector("ul, ol")) {
          faites.push(changer(n, k && !deja ? caseVide("") : document.createElement(deja ? "div" : o)));
        } else if (k && n.tagName !== "BLOCKQUOTE") {
          enCases(n, function (x) { ed.insertBefore(x, n); faites.push(x); });
          ed.removeChild(n);
        } else faites.push(n); // une liste ou une citation reste comme elle est
      });
      choisir(faites);
      return true;
    }
    // Les lignes où du texte est sélectionné (pas celle que la sélection ne fait
    // que toucher, après un triple clic).
    function lignesChoisies() {
      var s = window.getSelection();
      if (!s.rangeCount || s.isCollapsed || !ed.contains(s.anchorNode)) return [];
      var r = s.getRangeAt(0);
      return Array.prototype.filter.call(ed.children, function (n) {
        if (figee(n) || n.classList.contains("photo-attente") || !r.intersectsNode(n)) return false;
        var x = document.createRange();
        x.selectNodeContents(n);
        if (r.compareBoundaryPoints(Range.START_TO_START, x) > 0) x.setStart(r.startContainer, r.startOffset);
        if (r.compareBoundaryPoints(Range.END_TO_END, x) < 0) x.setEnd(r.endContainer, r.endOffset);
        return x.toString() !== "";
      });
    }
    // De la première à la dernière de ces lignes : sélectionnées.
    function choisir(l) {
      var r = document.createRange(), s = window.getSelection();
      r.setStart(l[0], 0);
      r.setEnd(l[l.length - 1], l[l.length - 1].childNodes.length);
      s.removeAllRanges();
      s.addRange(r);
    }
    // Le contenu de la ligne n passe dans l'élément x, qui prend sa place.
    function changer(n, x) {
      x.textContent = "";
      enfants(n, x);
      ed.replaceChild(x, n);
      return x;
    }
    // enCases : le contenu d'une liste, puce par puce ; un texte à côté de la
    // liste (dans le même bloc) reste une ligne.
    function enCases(n, donner) {
      var ligne = null, puce = n.tagName === "LI";
      Array.prototype.slice.call(n.childNodes).forEach(function (x) {
        if (x.nodeType === 1 && /^([UO]L|LI)$/.test(x.tagName)) { ligne = null; enCases(x, donner); return; }
        if (/^[UO]L$/.test(n.tagName)) return; // espaces entre deux puces
        if (!ligne) {
          ligne = puce ? caseVide("") : document.createElement("div");
          if (puce) ligne.removeChild(ligne.firstChild);
          donner(ligne, puce ? n : null);
        }
        ligne.appendChild(x);
      });
    }
    // ligneSimple : un titre ou une case redevient une ligne de texte.
    function ligneSimple(l) {
      var p = document.createElement("div");
      enfants(l, p);
      if (!p.firstChild) p.appendChild(document.createElement("br"));
      ed.replaceChild(p, l);
      curseurAuBout(p);
    }
    function enfants(de, vers) {
      Array.prototype.slice.call(de.childNodes).forEach(function (x) {
        if (x.nodeType === 1 && x.classList.contains("coche-note")) return;
        vers.appendChild(x);
      });
    }
    fichier.addEventListener("change", function () {
      // Pas « forEach(envoyer) » : le rang de la photo serait pris pour sa place.
      Array.prototype.forEach.call(fichier.files || [], function (f) { envoyer(f); });
      fichier.value = "";
    });
    function envoyer(f, ou) {
      if (!avecPhotos) { window.fcToast("Les photos se mettent dans les notes", true); return; }
      if (!id) { window.fcToast("Enregistrez d'abord la note (📷), puis collez la photo", true); return; }
      if (!window.createImageBitmap) { window.fcToast("Photo non prise en charge par ce navigateur", true); return; }
      var attente = document.createElement("div");
      attente.contentEditable = "false";
      attente.className = "photo-attente";
      attente.textContent = "⏳ Envoi de la photo…";
      poser(ed, attente, ou || derniere || blocCurseur(ed));
      derniere = attente;
      window.fcReduirePhoto(f, 1600).then(function (blob) {
        return fetch("/notes/" + id + "/photos?place=1", { method: "POST", credentials: "same-origin",
          headers: { "X-Jeton": jeton(), "Content-Type": "image/jpeg" }, body: blob });
      }).then(function (rep) {
        if (!rep.ok) return rep.text().then(function () { throw new Error("refusée"); });
        return rep.json();
      }).then(function (r) {
        var fig = figure(String(r.id));
        photos[r.id] = true;
        ed.replaceChild(fig, attente);
        garantirLignes(ed);
        derniere = fig.nextSibling; // la ligne sous la photo : on y écrit
        ed.focus();
        curseurAuBout(derniere);
        maj();
        window.fcToast("Photo ajoutée : pensez à enregistrer la note");
      }).catch(function () {
        if (attente.parentNode) attente.parentNode.removeChild(attente);
        window.fcToast("Photo non envoyée", true);
      });
    }
    // Photo du bas de la note : « Dans le texte ».
    document.querySelectorAll("[data-placer]").forEach(function (b) {
      b.hidden = false;
      b.addEventListener("click", function () {
        var f = figure(b.getAttribute("data-placer"));
        photos[b.getAttribute("data-placer")] = true;
        derniere = poser(ed, f, derniere || ed.lastChild);
        garantirLignes(ed);
        var p = b.closest(".piece");
        if (p) p.parentNode.removeChild(p);
        maj();
        window.fcToast("Photo placée : pensez à enregistrer la note");
      });
    });
    maj();
    t.defaultValue = t.value; // l'éditeur n'écrit pas toujours les signes pareil : rien n'a changé
  }
  function tout() { document.querySelectorAll("textarea[data-editeur], textarea[data-riche]").forEach(monter); }
  document.addEventListener("DOMContentLoaded", tout);
  document.addEventListener("htmx:afterSettle", tout);
})();

// Note à cases : cocher (ajouter, ranger…) change le texte de la note. Le
// formulaire « Modifier… » est alors relu, sinon « Enregistrer » remettrait
// l'ancien texte (et le serveur refuserait : la note a changé). Pas s'il est
// ouvert avec une saisie en cours : celle-ci n'est pas perdue.
(function () {
  "use strict";
  var demandee = "";
  document.addEventListener("input", function (e) {
    var f = e.target.closest && e.target.closest("form.note-edition");
    if (f) f.setAttribute("data-saisie", "");
  });
  // Aussi ce qui a changé sans être tapé (☑, une photo placée, ↶).
  function enSaisie(f) { return f.hasAttribute("data-saisie") || window.fcChange(f); }
  // Une saisie commencée pendant que le formulaire arrivait : on la garde.
  document.addEventListener("htmx:beforeSwap", function (e) {
    var c = e.detail.target, f = c && c.matches && c.matches("details.modifier-liste") && c.querySelector("form.note-edition");
    if (f && enSaisie(f)) { e.detail.shouldSwap = false; demandee = ""; }
  });
  document.addEventListener("htmx:afterSettle", function () {
    var bloc = document.getElementById("cases-note");
    var form = document.querySelector("form.note-edition");
    var champ = form && form.querySelector("input[name=version]");
    var d = form && form.closest("details.modifier-liste");
    if (!bloc || !champ || !d) return;
    var v = bloc.getAttribute("data-version");
    if (!v || v === champ.value || v === demandee) return;
    if (enSaisie(form)) return;
    demandee = v;
    var ouvert = d.open;
    htmx.ajax("GET", location.pathname + location.search, { target: "details.modifier-liste", select: "details.modifier-liste", swap: "outerHTML" })
      .then(function () {
        var n = document.querySelector("details.modifier-liste");
        if (n && ouvert) n.open = true;
      });
  });
})();

// Graphiques (svg.graphique, dessinés par le serveur) : un toucher ou la
// souris montre un repère et une bulle (date et valeur du point le plus
// proche, ou détail de la barre). Chaque point ou barre porte data-info.
(function () {
  "use strict";
  var NS = "http://www.w3.org/2000/svg";
  function cibles(svg) {
    var l = [];
    svg.querySelectorAll("circle[data-info]").forEach(function (c) {
      l.push({ x: +c.getAttribute("cx"), y: +c.getAttribute("cy"), info: c.getAttribute("data-info"), el: c });
    });
    svg.querySelectorAll("g[data-info]").forEach(function (g) {
      l.push({ x: +g.getAttribute("data-x"), y: null, info: g.getAttribute("data-info"), el: g });
    });
    return l;
  }
  function montrer(svg, e) {
    var l = svg._cibles || (svg._cibles = cibles(svg));
    if (!l.length) return;
    var r = svg.getBoundingClientRect(), vb = svg.viewBox.baseVal;
    var x = (e.clientX - r.left) * vb.width / r.width;
    var près = l[0];
    l.forEach(function (c) { if (Math.abs(c.x - x) < Math.abs(près.x - x)) près = c; });
    var h = vb.height;
    var rep = svg.querySelector(".g-repere");
    if (!rep) { rep = document.createElementNS(NS, "line"); rep.setAttribute("class", "g-repere"); svg.appendChild(rep); }
    rep.setAttribute("x1", près.x); rep.setAttribute("x2", près.x);
    rep.setAttribute("y1", 10); rep.setAttribute("y2", h - 22);
    var pt = svg.querySelector(".g-actif");
    if (près.y !== null) {
      if (!pt) { pt = document.createElementNS(NS, "circle"); pt.setAttribute("class", "g-actif"); pt.setAttribute("r", 5); svg.appendChild(pt); }
      pt.setAttribute("cx", près.x); pt.setAttribute("cy", près.y);
    } else if (pt) pt.remove();
    svg.querySelectorAll(".g-barre.choisie").forEach(function (g) { g.classList.remove("choisie"); });
    if (près.y === null) près.el.classList.add("choisie");
    var cadre = svg.parentNode, bulle = cadre.querySelector(".bulle-graphique");
    if (!bulle) { bulle = document.createElement("div"); bulle.className = "bulle-graphique"; bulle.setAttribute("aria-live", "polite"); cadre.appendChild(bulle); }
    bulle.textContent = près.info;
    bulle.hidden = false;
    var rc = cadre.getBoundingClientRect();
    var px = r.left - rc.left + près.x * r.width / vb.width;
    var w = bulle.offsetWidth, max = cadre.clientWidth - w - 4;
    bulle.style.left = Math.max(4, Math.min(max, px - w / 2)) + "px";
    bulle.style.top = Math.max(2, r.top - rc.top - bulle.offsetHeight + 4) + "px"; // juste au-dessus du dessin
  }
  function cacher(svg) {
    var x = svg.querySelector(".g-repere"); if (x) x.remove();
    var p = svg.querySelector(".g-actif"); if (p) p.remove();
    svg.querySelectorAll(".g-barre.choisie").forEach(function (g) { g.classList.remove("choisie"); });
    var b = svg.parentNode.querySelector(".bulle-graphique"); if (b) b.hidden = true;
  }
  document.addEventListener("pointermove", function (e) {
    var svg = e.target.closest && e.target.closest("svg.graphique");
    if (svg && e.pointerType === "mouse") montrer(svg, e);
  });
  document.addEventListener("pointerdown", function (e) {
    var svg = e.target.closest && e.target.closest("svg.graphique");
    document.querySelectorAll("svg.graphique").forEach(function (s) { if (s !== svg) cacher(s); });
    if (svg) montrer(svg, e);
  });
  document.addEventListener("pointerout", function (e) {
    var svg = e.target.closest && e.target.closest("svg.graphique");
    if (svg && e.pointerType === "mouse" && !svg.contains(e.relatedTarget)) cacher(svg);
  });
  // Glisser le doigt le long de la courbe.
  document.addEventListener("touchmove", function (e) {
    var svg = e.target.closest && e.target.closest("svg.graphique");
    if (svg && e.touches[0]) montrer(svg, e.touches[0]);
  }, { passive: true });
})();

// Choix de l'emoji d'une catégorie de notes : le bouton [data-choix-emoji]
// ouvre la grille (<template id="grille-emojis">) sous sa ligne
// ([data-lieu-emojis]) ; un toucher met l'emoji dans le champ caché voisin.
// « Autre » : un emoji écrit au clavier. data-choix-emoji="envoyer" :
// catégorie existante, enregistrée dès le choix.
(function () {
  "use strict";
  var ouverte = null; // { grille, bouton }

  function fermer() {
    if (!ouverte) return;
    ouverte.grille.remove();
    ouverte.bouton.setAttribute("aria-expanded", "false");
    ouverte = null;
  }
  function ouvrir(bouton) {
    var modele = document.getElementById("grille-emojis");
    var lieu = bouton.closest("[data-lieu-emojis]");
    if (!modele || !lieu) return;
    var grille = modele.content.firstElementChild.cloneNode(true);
    var valeur = bouton.parentNode.querySelector("input[name=emoji]").value;
    grille.querySelectorAll("[data-emoji]").forEach(function (b) {
      if (b.getAttribute("data-emoji") === valeur) b.classList.add("choisi");
    });
    lieu.after(grille);
    bouton.setAttribute("aria-expanded", "true");
    ouverte = { grille: grille, bouton: bouton };
  }
  // Met l'emoji dans le champ ; fin : on ferme (et on enregistre si demandé).
  function choisir(emoji, fin) {
    var b = ouverte.bouton;
    b.parentNode.querySelector("input[name=emoji]").value = emoji;
    b.textContent = emoji || "＋";
    b.classList.toggle("vide", !emoji);
    if (!fin) return;
    fermer();
    if (b.getAttribute("data-choix-emoji") === "envoyer" && b.form) b.form.requestSubmit();
    else b.focus();
  }

  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-choix-emoji]");
    if (b) {
      var deja = ouverte && ouverte.bouton === b;
      fermer();
      if (!deja) ouvrir(b);
      return;
    }
    if (!ouverte) return;
    var x = e.target.closest("[data-emoji]");
    if (x && ouverte.grille.contains(x)) { choisir(x.getAttribute("data-emoji"), true); return; }
    // Toucher ailleurs ferme la grille.
    if (!ouverte.grille.contains(e.target)) fermer();
  });
  document.addEventListener("input", function (e) {
    if (ouverte && e.target.matches("[data-emoji-autre]")) choisir(e.target.value.trim(), false);
  });
  document.addEventListener("keydown", function (e) {
    if (!ouverte) return;
    if (e.key === "Escape") { var b = ouverte.bouton; fermer(); b.focus(); return; }
    // Entrée dans « Autre » : valider sans envoyer le formulaire d'ajout.
    if (e.key === "Enter" && e.target.matches("[data-emoji-autre]")) {
      e.preventDefault();
      choisir(e.target.value.trim(), true);
    }
  });
  // Page changée par htmx : la grille ouverte disparaît avec elle.
  document.addEventListener("htmx:beforeSwap", fermer);
})();

// Pièces jointes : le fichier choisi part aussitôt (le formulaire est
// envoyé par htmx, avec le fichier). Une liste data-envoi-auto aussi
// (filtre de la recherche du budget).
document.addEventListener("change", function (e) {
  var f = e.target;
  if (f.matches && f.matches("input[type=file][data-envoi-auto]") && f.files.length && f.form) {
    if (window.fcPerdSaisie(f.form)) { f.value = ""; return; }
    f.form.setAttribute("data-demande", ""); // déjà demandé
    f.form.requestSubmit();
  }
  if (f.matches && f.matches("select[data-envoi-auto]") && f.form) f.form.requestSubmit();
});
// Envoi raté (réseau coupé, refus) : le choix est vidé, sinon choisir de nouveau
// le même fichier ne ferait rien (pour le navigateur, rien n'a changé).
document.addEventListener("htmx:afterRequest", function (e) {
  var f = e.detail.elt, x = e.detail.xhr;
  // Pas « successful » : vrai aussi pour un refus (400, 413), voir base.html.
  if (x && x.status >= 200 && x.status < 300 || !f || !f.matches || !f.matches("form")) return;
  f.querySelectorAll("input[type=file][data-envoi-auto]").forEach(function (c) { c.value = ""; });
});

// Notification touchée : si l'appli s'est ouverte ailleurs que sur la page
// visée (iPhone : souvent l'accueil), on y va. Le service worker garde la
// cible une minute et ne la donne qu'une fois.
(function () {
  "use strict";
  if (!navigator.serviceWorker || !navigator.serviceWorker.controller || !window.fetch) return;
  fetch("/__cible-notification", { credentials: "same-origin" }).then(function (r) {
    return r.status === 200 ? r.json() : null;
  }).then(function (j) {
    if (!j || !j.url || Date.now() - j.le > 60000) return;
    var cible = new URL(j.url, location.origin);
    if (cible.origin === location.origin && cible.pathname + cible.search !== location.pathname + location.search) {
      location.replace(cible.pathname + cible.search);
    }
  }).catch(function () {});
})();

// Pièces jointes choisies à la création (note, tâche, projet) : 5 fichiers
// et 10 Mo chacun au plus, vérifiés dès le choix (sinon l'envoi, long sur
// un téléphone, serait refusé à la fin).
document.addEventListener("change", function (e) {
  var f = e.target;
  if (!f.matches || !f.matches("input[data-joints-creation]") || !f.files) return;
  var gros = false;
  for (var i = 0; i < f.files.length; i++) if (f.files[i].size > 10 * 1024 * 1024) gros = true;
  if (f.files.length > 5 || gros) {
    window.fcToast(gros ? "Fichier trop gros : 10 Mo au plus" : "5 fichiers au plus", true);
    f.value = "";
  }
});

// Visionneuse des pièces jointes : un PDF (div[data-pdf]) est dessiné page
// par page par PDF.js 6.5 (Mozilla, Apache-2.0), chargé à la demande depuis
// /ocr/pdfjs65/ (~700 Ko, une seule fois). Un PDF affiché dans un cadre ne
// montre que sa première page sur iPhone ; ouvert à part, il n'a ni croix
// ni retour dans l'appli installée. Seules les pages proches de l'écran
// sont dessinées (les autres sont effacées) : un long PDF ne remplit pas la
// mémoire du téléphone.
(function () {
  "use strict";
  var DOSSIER = "/ocr/pdfjs65/";
  var bibliotheque = null;
  function charger() {
    if (!bibliotheque) {
      bibliotheque = import(DOSSIER + "pdf.min.mjs").then(function (m) {
        m.GlobalWorkerOptions.workerSrc = DOSSIER + "pdf.worker.min.mjs";
        return m;
      });
      bibliotheque.catch(function () { bibliotheque = null; });
    }
    return bibliotheque;
  }

  // PDF ouverts : { zone, tache (chargement PDF.js), obs (pages surveillées) }.
  // Avec hx-boost, la page n'est pas rechargée quand on la quitte : le PDF
  // (souvent des dizaines de Mo en mémoire) est libéré à la main.
  var ouverts = [];
  function liberer() {
    ouverts = ouverts.filter(function (o) {
      if (document.body.contains(o.zone)) return true;
      if (o.obs) o.obs.disconnect();
      o.tache.destroy().catch(function () {}); // ferme aussi le document
      return false;
    });
  }

  function ouvrir(zone) {
    if (zone.getAttribute("data-pret")) return;
    zone.setAttribute("data-pret", "1");
    var etat = zone.querySelector("[data-pdf-etat]");
    var echec = function () {
      etat.textContent = "Ce PDF ne s'ouvre pas ici : téléchargez-le avec ⬇️.";
    };
    var o = { zone: zone, tache: null, obs: null };
    charger().then(function (pdfjs) {
      if (!document.body.contains(zone)) throw new Error("page quittée");
      o.tache = pdfjs.getDocument({
        url: zone.getAttribute("data-pdf"),
        wasmUrl: DOSSIER,
        useSystemFonts: true,
        enableXfa: false
      });
      ouverts.push(o);
      return o.tache.promise;
    }).then(function (doc) {
      // 500 pages montrées au plus : un PDF piégé de 100 000 pages minuscules
      // figerait le téléphone. La suite est dans le fichier téléchargé.
      var montrees = Math.min(doc.numPages, 500);
      etat.textContent = doc.numPages > montrees ? montrees + " premières pages sur " + doc.numPages + " (le reste : bouton ⬇️)"
        : doc.numPages > 1 ? doc.numPages + " pages" : "";
      return doc.getPage(1).then(function (p1) {
        var v1 = p1.getViewport({ scale: 1 });
        var pages = [];
        for (var n = 1; n <= montrees; n++) {
          var cadre = document.createElement("div");
          cadre.className = "page-pdf";
          // Hauteur réservée (proportions de la 1re page) : la page ne saute
          // pas quand les autres se dessinent.
          cadre.style.aspectRatio = v1.width + " / " + v1.height;
          cadre.setAttribute("data-num", n);
          cadre.appendChild(document.createElement("canvas"));
          zone.appendChild(cadre);
          pages.push(cadre);
        }
        surveiller(doc, pages, o);
      });
    }).catch(echec);
  }

  // Dessine les pages proches de l'écran, efface les lointaines.
  function surveiller(doc, pages, o) {
    var taches = {};
    function dessiner(cadre) {
      var n = +cadre.getAttribute("data-num");
      if (taches[n]) return;
      taches[n] = "attente";
      doc.getPage(n).then(function (page) {
        if (taches[n] !== "attente") return;
        var v = page.getViewport({ scale: 1 });
        cadre.style.aspectRatio = v.width + " / " + v.height;
        // Assez fin pour zoomer un peu (×1,5), sans dépasser 2 500 px de large.
        var finesse = Math.min(window.devicePixelRatio || 1, 2) * 1.5;
        var echelle = Math.min(cadre.clientWidth * finesse, 2500) / v.width;
        var vue = page.getViewport({ scale: echelle });
        var canvas = cadre.querySelector("canvas");
        canvas.width = Math.floor(vue.width);
        canvas.height = Math.floor(vue.height);
        var t = page.render({ canvas: canvas, canvasContext: canvas.getContext("2d"), viewport: vue });
        taches[n] = t;
        t.promise.catch(function () {});
      }).catch(function () {}); // PDF libéré entre-temps (page quittée)
    }
    function effacer(cadre) {
      var n = +cadre.getAttribute("data-num");
      var t = taches[n];
      if (t && t.cancel) t.cancel();
      delete taches[n];
      var canvas = cadre.querySelector("canvas");
      canvas.width = 0;
      canvas.height = 0;
    }
    if (!window.IntersectionObserver) {
      pages.forEach(dessiner);
      return;
    }
    var obs = new IntersectionObserver(function (entrees) {
      entrees.forEach(function (e) { (e.isIntersecting ? dessiner : effacer)(e.target); });
    }, { rootMargin: "150% 0px" });
    o.obs = obs;
    pages.forEach(function (p) { obs.observe(p); });
  }

  function tout() { liberer(); document.querySelectorAll("div[data-pdf]").forEach(ouvrir); }
  document.addEventListener("DOMContentLoaded", tout);
  // Page changée par htmx (lien, retour arrière) : un PDF qui n'est plus à
  // l'écran est libéré, un nouveau est ouvert.
  document.addEventListener("htmx:afterSwap", liberer);
  document.addEventListener("htmx:historyRestore", liberer);
  document.addEventListener("htmx:afterSettle", tout);
})();

// Budget (11/12/2026) : catégorie devinée d'après un libellé NOUVEAU
// (« Essence Total » → Transport), avec les mots de chaque catégorie
// (data-mots, écrits par le serveur : internal/budget/deviner.go, même
// recherche que DevinerCategorie). Un libellé déjà vu garde la priorité :
// le bloc « comme la dernière fois », plus haut, s'en occupe. Rien ne va :
// la catégorie de départ revient. Jamais si on a choisi soi-même une
// catégorie.
(function () {
  function plier(t) {
    return (t || "").normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase()
      .replace(/œ/g, "oe").replace(/æ/g, "ae").replace(/ß/g, "ss");
  }
  // Le libellé en mots : lettres et chiffres seulement.
  function mots(t) { return plier(t).replace(/[^a-z0-9]+/g, " ").trim().split(" ").filter(Boolean); }
  // Le même mot, ou son pluriel en -s / -x.
  function meme(m, c) { return m === c || m === c + "s" || m === c + "x"; }
  // Le premier mot du libellé qui fait deviner une catégorie l'emporte ;
  // à la même place, le mot cherché le plus long.
  function deviner(form, libelle) {
    var m = mots(libelle), radios = form.querySelectorAll("input[name=categorie][data-mots]");
    for (var i = 0; i < m.length; i++) {
      var trouve = null, long = 0;
      for (var r = 0; r < radios.length; r++) {
        var liste = radios[r].getAttribute("data-mots").split("|");
        for (var k = 0; k < liste.length; k++) {
          var c = liste[k].split(" "), ok = c.length > long && i + c.length <= m.length;
          for (var j = 0; ok && j < c.length; j++) ok = meme(m[i + j], c[j]);
          if (ok) { trouve = radios[r]; long = c.length; }
        }
      }
      if (trouve) return trouve;
    }
    return null;
  }
  document.addEventListener("input", function (e) {
    var champ = e.target;
    if (!champ.matches || !champ.matches("input[data-cat-auto]") || !champ.form || champ.form.hasAttribute("data-cat-choisie")) return;
    var form = champ.form, info = champ.parentNode.querySelector(".cat-auto"), v = mots(champ.value).join(" ");
    // Libellé déjà vu (liste des libellés) : choisi plus haut.
    var liste = champ.list;
    for (var i = 0; liste && i < liste.options.length; i++) {
      if (mots(liste.options[i].value).join(" ") === v && info && !info.hidden) return;
    }
    var radio = deviner(form, champ.value);
    if (radio) {
      radio.checked = true;
      if (info) {
        var b = radio.parentNode.querySelector("b"), emoji = b ? b.textContent : "";
        info.textContent = emoji + " " + radio.parentNode.textContent.replace(emoji, "").trim() + " : d'après le libellé";
        info.hidden = false;
      }
      return;
    }
    if (info) info.hidden = true;
    // Rien de deviné : la catégorie cochée au départ (attribut checked).
    var depart = form.querySelector("input[name=categorie][checked]");
    if (depart) depart.checked = true;
  });
})();

// Courses sans réseau (11/12/2026, refait le 25/12/2026) : au magasin, un
// produit touché se coche tout de suite à l'écran. L'action (« pris » ou
// « plus pris ») est d'abord écrite dans une file (localStorage), puis
// envoyée, et n'en sort qu'une fois reçue par le serveur : ni un réseau qui
// ne répond pas, ni une page fermée, ni une liste rechargée entre-temps ne la
// perdent. Le serveur reçoit l'état voulu, pas « inverser » : renvoyer une
// action déjà faite ne change rien. Une bande dit ce qui attend, seulement
// hors ligne ou si l'envoi traîne : « Hors ligne : 3 changements à envoyer ».
(function () {
  "use strict";
  var ANCIENNE = "fc-courses-file"; // la file d'avant le 25/12/2026, en une seule liste
  var CLE = "fc-courses:"; // début du nom de chaque entrée (voir lire)
  var RECHARGE = "fc-courses-recharge"; // page rechargée une fois (jeton périmé)
  var COCHER = /^\/courses\/produit\/\d+\/cocher$/;
  var LISTE = /^\/courses\/liste\/\d+$/;
  var LENT = 3000; // attente avant de montrer la bande (ms)
  var DELAI = 10000; // un envoi sans réponse est abandonné, puis refait (ms)
  var VIEUX = 12 * 3600 * 1000; // plus vieux : jamais envoyé (voir oublierVieilles)
  var envoi = false; // un envoi de la file en cours
  var encore = false; // demandé pendant un envoi : à refaire juste après
  var fini = false; // le serveur a répondu « session terminée »
  var secours = []; // la file, si localStorage est refusé
  var minuteur = null; // renvoi de la file programmé (voir programmer)

  function membre() { return document.body.getAttribute("data-membre") || ""; }
  function jeton() {
    try { return JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) { return ""; }
  }
  // La file : { cle, url, ne, pris, membre, le } (ne : heure où le produit a
  // été écrit, son numéro peut resservir ; le : heure du toucher), la plus
  // ancienne d'abord. Chaque toucher a sa propre entrée de localStorage : deux
  // onglets qui écrivent au même instant ne s'effacent rien. Produit touché
  // deux fois : seul le dernier compte.
  function toutes() {
    var l = secours.slice();
    try {
      for (var i = 0; i < localStorage.length; i++) {
        var cle = localStorage.key(i);
        if (cle.indexOf(CLE) !== 0) continue;
        try {
          var a = JSON.parse(localStorage.getItem(cle));
          if (a && a.url) { a.cle = cle; l.push(a); }
        } catch (_) {}
      }
    } catch (_) {}
    return l.sort(function (a, b) { return a.le - b.le; });
  }
  function lire() {
    var l = toutes();
    return l.filter(function (a, i) { return !l.slice(i + 1).some(function (b) { return b.url === a.url; }); });
  }
  function ajouter(a) {
    a.cle = CLE + a.le + ":" + a.membre + ":" + a.url;
    try { localStorage.setItem(a.cle, JSON.stringify(a)); } catch (_) { secours.push(a); }
  }
  // Faite ou abandonnée : cette action, et les plus anciennes du même produit.
  function retirer(a) {
    toutes().forEach(function (b) {
      if (b.url !== a.url || b.le > a.le) return;
      try { localStorage.removeItem(b.cle); } catch (_) {}
      secours = secours.filter(function (c) { return c.cle !== b.cle; });
    });
  }
  // File écrite par la version d'avant : reprise une fois.
  try {
    (JSON.parse(localStorage.getItem(ANCIENNE)) || []).forEach(function (a, i) {
      ajouter({ url: a.url, pris: a.pris, membre: a.membre, le: a.le || Date.now() + i });
    });
    localStorage.removeItem(ANCIENNE);
  } catch (_) {}
  function age(a) { return Date.now() - a.le; }
  // Seulement les actions du membre connecté (appareil partagé).
  function miennes() {
    var m = membre();
    return lire().filter(function (a) { return a.membre === m; });
  }
  // L'adresse d'envoi d'une case, si c'est un produit des courses.
  function adresse(elt) {
    var u = elt && elt.getAttribute && elt.getAttribute("hx-post");
    return u && COCHER.test(u) ? u : "";
  }

  // Mise en file : une seule action par produit (la dernière compte).
  function garder(elt) {
    // Toujours après la dernière, même si l'horloge du téléphone a reculé.
    var l = toutes(), le = Math.max(Date.now(), l.length ? l[l.length - 1].le + 1 : 0);
    ajouter({ url: adresse(elt), ne: elt.getAttribute("data-ne"), pris: elt.checked ? "1" : "0", membre: membre(), le: le });
    bande();
    setTimeout(bande, LENT + 100);
    compter();
  }

  // « 3 pris sur 12 » et la barre, recomptés à l'écran.
  function compter() {
    var l = document.getElementById("liste-courses");
    if (!l) return;
    var cases = l.querySelectorAll(".ligne-produit input[type=checkbox]");
    var pris = 0;
    cases.forEach(function (c) { if (c.checked) pris++; });
    var texte = l.querySelector(".avancement"), barre = l.querySelector("progress.progres");
    if (texte) texte.textContent = pris + " pris sur " + cases.length;
    if (barre) { barre.max = cases.length; barre.value = pris; }
    // Le compte de chaque rayon (« 1/2 »).
    l.querySelectorAll("details.rayon").forEach(function (d) {
      var c = d.querySelectorAll(".ligne-produit input[type=checkbox]"), n = 0, s = d.querySelector("summary .compte");
      c.forEach(function (x) { if (x.checked) n++; });
      if (s) s.textContent = n + "/" + c.length;
    });
  }

  // Liste plus ancienne que la file (copie du service worker, rechargement
  // pendant un envoi) : les cases suivent la file.
  function appliquer() {
    miennes().forEach(function (a) {
      var c = document.querySelector('input[hx-post="' + a.url + '"]');
      if (c && (!a.ne || a.ne === c.getAttribute("data-ne"))) c.checked = a.pris === "1";
    });
    if (miennes().length) compter();
  }

  // La bande en haut de la page (et le minuteur de renvoi, file non vide).
  // Rien pour un envoi normal, qui dure moins d'une seconde.
  function bande() {
    var l = miennes(), n = l.length;
    if (n) programmer();
    var b = document.getElementById("bande-hors-ligne");
    if (!n || (navigator.onLine && !fini && !l.some(function (a) { return age(a) >= LENT; }))) {
      if (b) b.remove();
      return;
    }
    if (!b) {
      b = document.createElement("div");
      b.id = "bande-hors-ligne";
      b.className = "bande-hors-ligne";
      b.setAttribute("role", "status");
      (document.getElementById("contenu") || document.body).prepend(b);
    }
    b.textContent = (!navigator.onLine ? "Hors ligne : " : fini ? "Session terminée, reconnectez-vous : " : "En attente : ") + n +
      (n > 1 ? " changements à envoyer" : " changement à envoyer");
  }

  // La copie de la liste gardée par le service worker est remise à jour
  // quand on quitte l'appli (on range le téléphone pour entrer au magasin).
  function garderPage() {
    if (!LISTE.test(location.pathname) || !navigator.onLine) return;
    fetch(location.pathname, { credentials: "same-origin", headers: { "X-Hors-Ligne": "garder" } }).catch(function () {});
  }

  // Une action de la veille n'est plus envoyée : le produit a pu être acheté
  // puis remis sur la liste, il ne faut pas le recocher. On le dit.
  function oublierVieilles() {
    var vieilles = lire().filter(function (a) { return age(a) > VIEUX; });
    if (!vieilles.length) return;
    var n = miennes().length;
    vieilles.forEach(retirer);
    bande();
    n -= miennes().length;
    if (!n) return;
    window.fcToast(n > 1 ? n + " cases cochées il y a longtemps n'ont pas pu être envoyées : vérifiez la liste."
      : "Une case cochée il y a longtemps n'a pas pu être envoyée : vérifiez la liste.", true);
    relire();
  }
  // Un peu plus tard : une liste qui vient d'arriver n'écoute « maj-courses »
  // qu'une fois installée par htmx (quelques millisecondes après).
  function relire() {
    setTimeout(function () {
      if (document.querySelector("#liste-courses[hx-get]")) htmx.trigger(document.body, "maj-courses");
    }, 150);
  }
  // La liste renvoyée par le serveur remplace celle de l'écran, si c'est la
  // même (pas de hx-get : un produit est en modification, on n'y touche pas).
  function montrer(html) {
    var l = document.getElementById("liste-courses"), u = l && l.getAttribute("hx-get");
    if (u && html.indexOf('hx-get="' + u + '"') >= 0) htmx.swap(l, html, { swapStyle: "outerHTML" });
  }

  // Envoi de la file, une action après l'autre, par un seul onglet à la fois
  // (sinon un ancien « pris » pourrait arriver après un « plus pris »).
  function rejouer() {
    if (envoi) { encore = true; return; }
    if (!navigator.onLine || !miennes().length) return;
    envoi = true;
    encore = false;
    verrou(vider).then(function () {
      envoi = false;
      if (encore) rejouer();
    });
  }
  // navigator.locks n'existe qu'en https (sinon : verrouSimple). Un onglet
  // endormi peut garder le verrou : au bout de 15 secondes, on s'en passe.
  function verrou(f) {
    if (!navigator.locks) return verrouSimple(f);
    var c = new AbortController(), t = setTimeout(function () { c.abort(); }, 15000);
    return navigator.locks.request("fc-courses", { signal: c.signal }, function () {
      clearTimeout(t);
      return f();
    }).catch(f);
  }
  // Sans https : un mot dans localStorage, rafraîchi tant que l'onglet envoie,
  // périmé après 5 secondes (onglet fermé). Relu un peu après avoir été
  // écrit : si deux onglets l'écrivent ensemble, le dernier gagne.
  function verrouSimple(f) {
    var CLE2 = "fc-courses-verrou", moi = Math.random().toString(36).slice(2), fin = Date.now() + 15000;
    function lu() { try { return JSON.parse(localStorage.getItem(CLE2)) || {}; } catch (_) { return {}; } }
    function tenir() { try { localStorage.setItem(CLE2, JSON.stringify({ qui: moi, le: Date.now() })); return true; } catch (_) { return false; } }
    return new Promise(function (ok) {
      (function essayer() {
        var v = lu();
        if (v.qui && v.qui !== moi && Math.abs(Date.now() - v.le) < 5000 && Date.now() < fin) { setTimeout(essayer, 200); return; }
        if (!tenir()) { ok(); return; }
        setTimeout(function () { if (lu().qui === moi || Date.now() >= fin) ok(); else essayer(); }, 60);
      })();
    }).then(function () {
      var r = setInterval(tenir, 1500);
      return f().finally(function () {
        clearInterval(r);
        if (lu().qui === moi) localStorage.removeItem(CLE2);
      });
    });
  }
  function envoyer(a) {
    var c = new AbortController(), t = setTimeout(function () { c.abort(); }, DELAI);
    return fetch(a.url, {
      method: "POST", credentials: "same-origin", signal: c.signal,
      headers: { "X-Jeton": jeton(), "HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded" },
      body: "pris=" + a.pris + (a.ne ? "&ne=" + a.ne : "")
    }).then(function (rep) {
      return rep.text().then(function (html) { return { statut: rep.status, html: html, message: rep.headers.get("HX-Trigger") }; });
    }).finally(function () { clearTimeout(t); });
  }
  function vider() {
    oublierVieilles();
    var a = miennes()[0];
    if (!a) return Promise.resolve();
    return envoyer(a).then(function (r) {
      // Session terminée : la file attend la reconnexion.
      fini = r.statut === 401;
      if (fini) { bande(); return; }
      // Jeton refusé : page gardée d'une ancienne session. On recharge une
      // fois (page neuve, jeton neuf), puis l'action est abandonnée.
      if (r.statut === 403 && !sessionStorage.getItem(RECHARGE)) {
        sessionStorage.setItem(RECHARGE, "1");
        location.reload();
        return;
      }
      // Serveur indisponible ou trop occupé : on réessaiera.
      if (r.statut >= 500 || r.statut === 429) { bande(); return; }
      // Fait, ou refusé pour de bon (produit retiré entre-temps…) : suivante.
      // Case retouchée pendant l'envoi : son nouvel état reste dans la file.
      sessionStorage.removeItem(RECHARGE);
      retirer(a);
      bande();
      if (r.statut >= 400 && age(a) < 2 * DELAI) {
        try { htmx.trigger(document.body, "fc-toast", JSON.parse(r.message)["fc-toast"]); } catch (_) {}
      }
      if (miennes().length) return vider();
      if (r.statut < 300) montrer(r.html); else relire();
      if (age(a) >= LENT) garderPage(); // la copie hors ligne aussi
    }, bande);
  }

  // Une case touchée : jamais envoyée par htmx, toujours par la file.
  document.addEventListener("htmx:beforeRequest", function (e) {
    var elt = e.detail && e.detail.elt;
    if (!adresse(elt)) return;
    e.preventDefault();
    garder(elt);
    rejouer();
  });
  // La file a changé dans un autre onglet.
  window.addEventListener("storage", function (e) {
    if (!e.key || e.key.indexOf(CLE) === 0) { appliquer(); bande(); }
  });

  // Quand renvoyer la file ? Le navigateur croit souvent avoir du réseau
  // alors qu'il passe mal (magasin) : l'événement « online » ne suffit pas.
  //   - au retour du réseau, et au chargement d'une page ;
  //   - après chaque échange htmx réussi (le réseau remarche) ;
  //   - quand l'appli revient à l'écran ;
  //   - toutes les 20 secondes tant que la file n'est pas vide.
  function programmer() {
    if (minuteur || !miennes().length) return;
    minuteur = setTimeout(function () {
      minuteur = null;
      rejouer();
      programmer();
    }, 20000);
  }
  window.addEventListener("online", rejouer);
  window.addEventListener("offline", bande);
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden") garderPage();
    else rejouer();
  });
  document.addEventListener("htmx:afterRequest", function (e) {
    if (e.detail && e.detail.successful) rejouer();
  });
  document.addEventListener("DOMContentLoaded", function () { appliquer(); bande(); rejouer(); });
  // Liste rechargée par htmx (un autre membre coche, retour du réseau) :
  // elle vient du serveur, qui n'a pas encore reçu la file ; les cases
  // suivent la file en attente.
  document.addEventListener("htmx:afterSwap", appliquer); // dès l'insertion
  document.addEventListener("htmx:afterSettle", function () { appliquer(); bande(); });
})();

// Glisser-déposer (11/12/2026) : ranger une liste au doigt ou à la souris
// (Pointer Events, sans bibliothèque). Balisage :
//   - le conteneur : data-glisser="adresse" (POST « ordre » = les id dans le
//     nouvel ordre) ; data-glisser-cible="#bloc" : la réponse remplace ce
//     bloc ; data-glisser-formulaire : le conteneur est un formulaire,
//     envoyé en entier (champ « ordre » mis à jour, action=glisser) ;
//   - chaque élément : data-glisser-id="…", et une poignée .poignee.
// Seule la poignée lance un glisser (touch-action: none dans le CSS) :
// ailleurs, le doigt fait défiler la page comme d'habitude. Un élément ne
// bouge que parmi ses voisins qui se suivent (pas par-dessus un
// paragraphe). Les boutons ↑ ↓ restent (clavier, lecteurs d'écran).
(function () {
  "use strict";
  var g = null; // le glisser en cours : { el, boite, depart, id }

  // L'élément et ses voisins qui se suivent, dans l'ordre de la page.
  function groupe(el) {
    var l = [el], x = el;
    while ((x = x.previousElementSibling) && x.hasAttribute("data-glisser-id")) l.unshift(x);
    x = el;
    while ((x = x.nextElementSibling) && x.hasAttribute("data-glisser-id")) l.push(x);
    return l;
  }
  function ids(l) { return l.map(function (x) { return x.getAttribute("data-glisser-id"); }); }

  // Formulaire (Mon accueil) : champ « ordre » et flèches du premier et du
  // dernier à jour.
  function formulaire(b) {
    if (!b.hasAttribute("data-glisser-formulaire")) return;
    var l = Array.prototype.slice.call(b.querySelectorAll("[data-glisser-id]"));
    var champ = b.querySelector("input[name=ordre]");
    if (champ) champ.value = ids(l).join(",");
    l.forEach(function (x, i) {
      var m = x.querySelector('button[value^="monter:"]'), d = x.querySelector('button[value^="descendre:"]');
      if (m) m.disabled = i === 0;
      if (d) d.disabled = i === l.length - 1;
    });
  }

  // Envoi refusé ou impossible : chacun reprend sa place.
  function remettre(c) {
    var l = groupe(c.el), apres = l[l.length - 1].nextSibling, parent = c.el.parentNode;
    c.depart.forEach(function (x) { parent.insertBefore(x, apres); });
    formulaire(c.boite);
  }

  function envoyer(c) {
    var b = c.boite, l = groupe(c.el), corps;
    if (b.classList.contains("en-rangement") && window.fcPerdSaisie(null, b)) { remettre(c); return; }
    formulaire(b);
    if (b.hasAttribute("data-glisser-formulaire")) {
      corps = new URLSearchParams(new FormData(b));
      corps.set("action", "glisser");
    } else {
      corps = new URLSearchParams();
      corps.set("ordre", ids(l).join(","));
      // Notes : chaque ligne telle qu'affichée (le serveur vérifie qu'elle
      // n'a pas changé entre-temps).
      l.forEach(function (x) {
        var a = x.querySelector("input[name=avant]");
        if (a) corps.append("avant", a.value);
      });
    }
    var jeton = "";
    try { jeton = JSON.parse(document.body.getAttribute("hx-headers"))["X-Jeton"]; } catch (_) {}
    fetch(b.getAttribute("data-glisser"), {
      method: "POST", credentials: "same-origin", body: corps,
      headers: { "X-Jeton": jeton, "HX-Request": "true", "Content-Type": "application/x-www-form-urlencoded" }
    }).then(function (rep) {
      if (!rep.ok) throw rep;
      var cible = b.getAttribute("data-glisser-cible");
      if (cible && rep.status === 200) {
        return rep.text().then(function (html) { htmx.swap(cible, html, { swapStyle: "outerHTML" }); });
      }
    }).catch(function (rep) {
      remettre(c);
      var msg = "Pas de réseau : l'ordre n'est pas enregistré";
      try { msg = JSON.parse(rep.headers.get("HX-Trigger"))["fc-toast"].texte; } catch (_) {}
      if (window.fcToast) window.fcToast(msg, true);
    });
  }

  document.addEventListener("pointerdown", function (e) {
    var p = e.target.closest && e.target.closest(".poignee");
    var el = p && p.closest("[data-glisser-id]");
    var boite = el && el.closest("[data-glisser]");
    if (!boite || g || e.button > 0) return;
    e.preventDefault(); // ni sélection de texte, ni défilement
    try { p.setPointerCapture(e.pointerId); } catch (_) {}
    g = { el: el, boite: boite, depart: groupe(el), id: e.pointerId };
    el.classList.add("en-glisse");
  });

  document.addEventListener("pointermove", function (e) {
    if (!g || e.pointerId !== g.id) return;
    e.preventDefault();
    var y = e.clientY, autres = groupe(g.el).filter(function (x) { return x !== g.el; });
    if (!autres.length) return;
    // Le premier voisin dont le milieu est sous le doigt : l'élément passe
    // devant lui ; aucun : il va après le dernier.
    var devant = null;
    for (var i = 0; i < autres.length; i++) {
      var r = autres[i].getBoundingClientRect();
      if (y < r.top + r.height / 2) { devant = autres[i]; break; }
    }
    var dernier = autres[autres.length - 1];
    if (devant && g.el.nextElementSibling !== devant) devant.before(g.el);
    else if (!devant && dernier.nextElementSibling !== g.el) dernier.after(g.el);
    // Près du bord de l'écran : la page défile.
    if (y < 60) window.scrollBy(0, -12);
    else if (y > window.innerHeight - 60) window.scrollBy(0, 12);
  });

  function fin(e) {
    if (!g || e.pointerId !== g.id) return;
    var c = g;
    g = null;
    c.el.classList.remove("en-glisse");
    if (e.type === "pointercancel") { remettre(c); return; }
    if (ids(groupe(c.el)).join() !== ids(c.depart).join()) envoyer(c);
  }
  document.addEventListener("pointerup", fin);
  document.addEventListener("pointercancel", fin);
})();

// Tâches, vue kanban (01/01/2027) : une carte glissée par sa poignée ⠿ change
// de colonne (POST /taches/12/etat). Balisage : [data-kanban] le tableau,
// [data-colonne="encours"] ses colonnes, [data-carte="12"] les cartes, avec les
// valeurs à envoyer dans data-valeurs. Les flèches de la carte font la même
// chose (clavier, lecteurs d'écran).
(function () {
  "use strict";
  var g = null; // la carte en cours : { el, tableau, id, x, y, vers }
  var defile = 0; // défilement du tableau, remis après une mise à jour

  function survoler(col) {
    if (g.vers === col) return;
    if (g.vers) g.vers.classList.remove("survol");
    g.vers = col;
    if (col) col.classList.add("survol");
  }

  document.addEventListener("pointerdown", function (e) {
    var p = e.target.closest && e.target.closest(".poignee");
    var el = p && p.closest("[data-carte]");
    if (!el || g || e.button > 0) return;
    e.preventDefault();
    try { p.setPointerCapture(e.pointerId); } catch (_) {}
    var t = el.closest("[data-kanban]");
    g = { el: el, tableau: t, id: e.pointerId, x: e.clientX + t.scrollLeft + window.scrollX, y: e.clientY + window.scrollY, vers: null };
    el.classList.add("en-glisse"); // bloque aussi la mise à jour automatique
  });

  document.addEventListener("pointermove", function (e) {
    if (!g || e.pointerId !== g.id) return;
    e.preventDefault();
    // Près d'un bord : le tableau (sur le côté) ou la page défile.
    var r = g.tableau.getBoundingClientRect();
    if (e.clientX < r.left + 40) g.tableau.scrollLeft -= 14;
    else if (e.clientX > r.right - 40) g.tableau.scrollLeft += 14;
    if (e.clientY < 80) window.scrollBy(0, -12);
    else if (e.clientY > window.innerHeight - 90) window.scrollBy(0, 12);
    g.el.style.transform = "translate(" + (e.clientX + g.tableau.scrollLeft + window.scrollX - g.x) + "px," + (e.clientY + window.scrollY - g.y) + "px)";
    // La colonne sous le doigt, à n'importe quelle hauteur.
    var col = Array.prototype.find.call(g.tableau.querySelectorAll("[data-colonne]"), function (c) {
      var b = c.getBoundingClientRect();
      return e.clientX >= b.left && e.clientX <= b.right;
    });
    survoler(col && col !== g.el.closest("[data-colonne]") ? col : null);
  });

  function fin(e) {
    if (!g || e.pointerId !== g.id) return;
    var c = g, vers = g.vers;
    survoler(null);
    g = null;
    c.el.classList.remove("en-glisse");
    c.el.style.transform = "";
    if (e.type === "pointercancel" || !vers) return;
    var valeurs = JSON.parse(c.el.getAttribute("data-valeurs"));
    valeurs.etat = vers.getAttribute("data-colonne");
    htmx.ajax("POST", "/taches/" + c.el.getAttribute("data-carte") + "/etat", { source: c.el, target: "#taches", swap: "outerHTML", values: valeurs });
  }
  document.addEventListener("pointerup", fin);
  document.addEventListener("pointercancel", fin);

  // Le tableau remplacé garde la colonne affichée (téléphone).
  document.addEventListener("scroll", function (e) {
    if (e.target.matches && e.target.matches("[data-kanban]")) defile = e.target.scrollLeft;
  }, true);
  document.addEventListener("htmx:afterSwap", function (e) {
    var t = document.querySelector("[data-kanban]");
    if (!t) { defile = 0; return; }
    if (e.detail && e.detail.target && e.detail.target.id === "taches") t.scrollLeft = defile;
  });
})();

// Retour arrière vers un courriel affiché avec ses images d'Internet
// (/joints/12/voir?images=1) : htmx ne garde pas de copie des pages
// (historyCacheSize à 0, base.html) et redemande la page par htmx ; le
// serveur ne montre alors que le bouton « Afficher les images ». La page
// est rechargée en entier à la place : les images reviennent.
(function () {
  "use strict";
  function avecImages(chemin) {
    var u;
    try { u = new URL(chemin, location.href); } catch (_) { return false; }
    return /^\/joints\/\d+\/voir$/.test(u.pathname) && u.searchParams.get("images") === "1";
  }
  // L'adresse de la page affichée (au « Retour », la barre d'adresse a déjà changé).
  var ici = location.href;
  ["htmx:pushedIntoHistory", "htmx:replacedInHistory", "htmx:historyRestore"].forEach(function (n) {
    document.addEventListener(n, function () { ici = location.href; });
  });
  // Avant la demande à htmx (événement annulable) : un seul chargement.
  document.addEventListener("htmx:historyCacheMiss", function (e) {
    // Texte pas enregistré : on demande, comme pour un lien. Non : on reste, et
    // la page reprend sa place après celle où l'on allait.
    if (window.fcPerdSaisie()) {
      e.preventDefault();
      history.pushState({ htmx: true }, "", ici);
      return;
    }
    if (avecImages(e.detail && e.detail.path)) {
      e.preventDefault();
      location.reload();
      return;
    }
    // Page redemandée mais pas reçue (session finie : réponse vide ; page
    // supprimée ; pas de réseau) : rechargée en entier. On voit alors la page
    // de connexion, l'erreur ou la copie hors ligne, pas une page blanche.
    var secours = function () { if (this.status !== 200) location.reload(); };
    e.detail.xhr.addEventListener("load", secours);
    e.detail.xhr.addEventListener("error", secours);
  });
  // Page reprise d'une copie gardée par htmx (si la copie est réactivée un
  // jour) : rechargée aussi.
  document.addEventListener("htmx:historyRestore", function (e) {
    if (e.detail && e.detail.cacheMiss) return;
    if (avecImages(location.pathname + location.search)) location.reload();
  });
})();

// La dernière page demandée gagne. Réseau lent : « Budget » touché, puis
// « Agenda » (ou Retour) ; la réponse du budget, arrivée après, prenait la place
// de l'agenda, sous l'adresse de l'agenda. La demande d'avant est arrêtée.
(function () {
  "use strict";
  var enRoute = null; // la dernière page demandée
  var choisie = null; // la même, sans celles où un formulaire envoyé mène tout seul
  function seule(x) {
    var avant = enRoute;
    enRoute = x;
    if (avant && avant !== x && avant.readyState !== 4) avant.abort();
  }
  document.addEventListener("htmx:beforeSend", function (e) {
    var d = e.detail;
    if (d.target !== document.body || d.requestConfig.verb !== "get") return;
    if (d.elt !== document.body) choisie = d.xhr;
    seule(d.xhr);
  });
  // Écrit après l'autre écouteur de cet événement, qui peut l'annuler.
  document.addEventListener("htmx:historyCacheMiss", function (e) {
    if (!e.defaultPrevented) seule(choisie = e.detail.xhr);
  });
  window.fcPage = function () { return enRoute; }; // change à chaque page demandée

  // Envoi lent (pièce jointe, formulaire) dont la réponse dit « va à telle
  // page » : si on a demandé une autre page depuis, ou commencé à écrire, on n'y
  // va pas. Avant : ce qu'on était en train de taper était perdu.
  // (Écouté sur l'élément : la page d'où il vient a pu disparaître.)
  document.addEventListener("htmx:beforeSend", function (e) {
    var d = e.detail, x = d.xhr, f = d.elt, avant = choisie, sale = window.fcPasEnregistre(f);
    if (d.requestConfig.verb === "get") return;
    f.addEventListener("htmx:beforeOnLoad", function (r) {
      if (r.detail.xhr !== x || x.status !== 204 || !x.getResponseHeader("HX-Location")) return;
      if (f.matches("form[data-garde-saisie]")) enregistre(f, d.requestConfig.parameters);
      var ailleurs = choisie !== avant && (choisie.readyState !== 4 || !f.isConnected);
      var ecrit = !sale && window.fcPasEnregistre(f);
      if (!ailleurs && !ecrit) return;
      r.preventDefault();
      x.fcReste = true; // ses boutons sont rendus tout de suite
      if (!ailleurs) window.fcToast("Envoyé ✓ Enregistrez maintenant votre texte.");
    });
  });
  // Formulaire bien enregistré : ce qu'il a envoyé n'est plus « à enregistrer »
  // (un lien touché avant l'arrivée de la page suivante posait la question).
  function enregistre(f, envoye) {
    f.querySelectorAll("input, textarea, select").forEach(function (c) {
      if (c.type === "checkbox" || c.type === "radio") c.defaultChecked = c.checked;
      else if (c.tagName === "SELECT") Array.prototype.forEach.call(c.options, function (o) { o.defaultSelected = o.selected; });
      else if (c.type !== "hidden" && c.type !== "file") c.defaultValue = typeof envoye[c.name] === "string" ? envoye[c.name] : c.value;
    });
  }
})();

// Papiers : choisir le genre (passeport, permis…) règle tout seul le délai
// conseillé pour le rappel du renouvellement (data-avance de l'option).
document.addEventListener("change", function (e) {
  var g = e.target;
  if (!g.matches || !g.matches("select[data-avance-papier]")) return;
  var o = g.selectedOptions[0], a = g.form && g.form.elements.avance_mois;
  if (o && a && o.dataset.avance) a.value = o.dataset.avance;
});

// Appareil partagé : les copies hors ligne (liste de courses, fiche urgence)
// sont celles d'un seul membre. Elles sont effacées dès qu'un autre se
// connecte, et sur la page de connexion (session finie sans « Déconnexion »).
// Les cases en attente restent : elles portent le nom de leur auteur, et ne
// partent que s'il se reconnecte (voir « Courses sans réseau »).
//
// Fiche urgence gardée sans réseau même si personne ne l'a ouverte : une
// fois par jour, à l'ouverture de l'appli, elle est relue en fond (le
// service worker en garde la copie, voir sw.js). Une coupure de réseau le
// jour où on en a besoin ne l'empêche plus de s'afficher.
(function () {
  var membre = document.body.getAttribute("data-membre");
  var cle = "fc-urgence-gardee", jour = 24 * 3600 * 1000;
  var avant = null, pret = Promise.resolve();
  try { avant = localStorage.getItem("fc-membre"); } catch (_) {}
  // Première fois (rien de retenu) : pas depuis une page qui est peut-être
  // elle-même la copie hors ligne, on l'effacerait sans réseau.
  var copie = /^\/(courses(\/liste\/\d+)?|urgence)$/.test(location.pathname);
  if (membre ? membre !== avant && (avant || !copie) : /^\/connexion(\/|$)/.test(location.pathname)) {
    try {
      localStorage.removeItem(cle);
      if (membre) localStorage.setItem("fc-membre", membre);
    } catch (_) {}
    if (window.caches) pret = caches.delete("familycocon-pages").catch(function () {});
  }
  if (!membre || !("serviceWorker" in navigator) || !navigator.serviceWorker.controller || !navigator.onLine) return;
  try {
    if (Date.now() - Number(localStorage.getItem(cle) || 0) < jour) return;
  } catch (_) { return; }
  pret.then(function () {
    return fetch("/urgence", { credentials: "same-origin", headers: { "X-Hors-Ligne": "garder" } });
  }).then(function (r) {
    // Noté seulement si la fiche est bien arrivée : sinon, nouvel essai à la
    // prochaine page.
    if (r.ok && !r.redirected) localStorage.setItem(cle, String(Date.now()));
  }).catch(function () {});
})();

// Bouton « Imprimer » (data-imprimer) : la fiche urgence. Pas de script
// dans la page (CSP stricte) : écouté ici.
document.addEventListener("click", function (e) {
  if (e.target.closest && e.target.closest("[data-imprimer]")) window.print();
});
// Avant l'impression, les rayons de la liste de courses encore à faire sont
// ouverts (un rayon replié n'aurait que son titre sur le papier).
// Après l'impression, ceux qui étaient repliés le redeviennent.
var ouvertsPourImprimer = [];
window.addEventListener("beforeprint", function () {
  document.querySelectorAll("details.rayon:not(.fini)").forEach(function (d) {
    if (!d.open) { ouvertsPourImprimer.push(d); d.open = true; }
  });
});
window.addEventListener("afterprint", function () {
  ouvertsPourImprimer.forEach(function (d) { d.open = false; });
  ouvertsPourImprimer = [];
});

// Tableau de cuisine (/tableau, data-tableau) :
//   - l'heure (data-horloge, fuseau de la famille dans data-fuseau) avance
//     toute seule ; le reste de la page se recharge par le temps réel ;
//   - l'écran reste allumé tant que la page est affichée (Wake Lock, si le
//     navigateur le permet) ;
//   - bouton « Plein écran » (data-plein-ecran).
(function () {
  "use strict";
  function horloge() {
    document.querySelectorAll("[data-horloge]").forEach(function (h) {
      var o = { hour: "2-digit", minute: "2-digit" };
      var f = h.getAttribute("data-fuseau");
      if (f) o.timeZone = f;
      try { h.textContent = new Date().toLocaleTimeString("fr-FR", o); } catch (_) {}
    });
  }
  setInterval(horloge, 10000);
  document.addEventListener("htmx:afterSettle", horloge);

  var verrou = null;
  function eveil() {
    var sur = !!document.querySelector("[data-tableau]");
    if (!sur && verrou) {
      verrou.release().catch(function () {});
      verrou = null;
      return;
    }
    if (!sur || verrou || !navigator.wakeLock || document.visibilityState !== "visible") return;
    navigator.wakeLock.request("screen").then(function (v) {
      verrou = v;
      v.addEventListener("release", function () { if (verrou === v) verrou = null; });
    }).catch(function () {});
  }
  document.addEventListener("DOMContentLoaded", eveil);
  document.addEventListener("htmx:afterSettle", eveil);
  document.addEventListener("visibilitychange", eveil); // rendu par le navigateur quand l'onglet est caché

  document.addEventListener("click", function (e) {
    if (!e.target.closest || !e.target.closest("[data-plein-ecran]")) return;
    var d = document.documentElement;
    if (document.fullscreenElement) document.exitFullscreen().catch(function () {});
    else if (d.requestFullscreen) d.requestFullscreen().catch(function () {});
  });
})();

// Blocs repliés qui restent ouverts quand leur page se recharge toute seule
// (sous-tâches qu'on coche une à une) : data-garder-ouvert="nom unique".
(function () {
  "use strict";
  var ouverts = [];
  document.addEventListener("htmx:beforeSwap", function () {
    ouverts = Array.from(document.querySelectorAll("details[data-garder-ouvert][open]"))
      .map(function (d) { return d.getAttribute("data-garder-ouvert"); });
  });
  document.addEventListener("htmx:afterSwap", function () {
    if (!ouverts.length) return;
    document.querySelectorAll("details[data-garder-ouvert]").forEach(function (d) {
      if (ouverts.indexOf(d.getAttribute("data-garder-ouvert")) >= 0) d.open = true;
    });
  });
})();

// Petits menus (« ⋯ », « ✅ Toutes ▾ ») : un seul ouvert à la fois, fermé
// quand on touche ailleurs, qu'on choisit, ou avec Échap.
(function () {
  "use strict";
  function fermer(sauf) {
    document.querySelectorAll("details.menu-choix[open]").forEach(function (d) { if (d !== sauf) d.open = false; });
  }
  document.addEventListener("click", function (e) {
    var d = e.target.closest && e.target.closest("details.menu-choix");
    fermer(d && !e.target.closest(".choix") ? d : null);
  });
  document.addEventListener("keydown", function (e) {
    var d = e.key === "Escape" && document.querySelector("details.menu-choix[open]");
    if (!d) return;
    d.open = false;
    d.querySelector("summary").focus();
  });
})();

// Minuteur (/taches/minuteur, data-minuteur) : tout se passe ici, le serveur
// n'en sait rien. L'heure de fin est gardée par l'appareil (localStorage) :
// on peut changer de page dans l'appli, il sonne quand même.
//   état : { duree, reste } en pause ; { duree, fin } en marche (en ms) ;
//   titre, fait : la tâche et l'adresse de son « C'est fait » ; membre : qui l'a
//   lancé (appareil partagé : le titre d'une tâche privée n'est dit qu'à lui).
(function () {
  "use strict";
  var CLE = "fc-minuteur", son = null, titrePage = null;
  function lire() {
    try { return JSON.parse(localStorage.getItem(CLE)) || null; } catch (_) { return null; }
  }
  function ecrire(e) {
    try { if (e) localStorage.setItem(CLE, JSON.stringify(e)); else localStorage.removeItem(CLE); } catch (_) {}
  }
  function bloc() { return document.querySelector("[data-minuteur]"); }
  function membre() { return document.body.getAttribute("data-membre") || ""; }
  function deux(n) { return (n < 10 ? "0" : "") + n; }
  function texte(ms) {
    var s = Math.max(0, Math.ceil(ms / 1000)), h = Math.floor(s / 3600);
    return (h ? h + ":" + deux(Math.floor(s / 60) % 60) : Math.floor(s / 60)) + ":" + deux(s % 60);
  }
  function choisie(b) {
    var libre = parseInt(b.querySelector("[data-libre]").value, 10);
    var r = b.querySelector("input[name=duree]:checked");
    var mn = libre >= 1 ? Math.min(libre, 180) : parseInt(r ? r.value : "15", 10);
    return mn * 60000;
  }
  // Le navigateur n'autorise le son qu'après un toucher : préparé à
  // « Démarrer », joué à la fin.
  function preparerSon() {
    var A = window.AudioContext || window.webkitAudioContext;
    if (!A) return;
    try { son = son || new A(); if (son.state === "suspended") son.resume(); } catch (_) {}
  }
  function sonner() {
    if (navigator.vibrate) { try { navigator.vibrate([300, 150, 300, 150, 600]); } catch (_) {} }
    if (!son) return;
    for (var i = 0; i < 6; i++) {
      var o = son.createOscillator(), g = son.createGain(), t = son.currentTime + i * 0.45;
      o.frequency.value = i % 2 ? 660 : 880;
      g.gain.setValueAtTime(0.0001, t);
      g.gain.exponentialRampToValueAtTime(0.35, t + 0.03);
      g.gain.exponentialRampToValueAtTime(0.0001, t + 0.38);
      o.connect(g); g.connect(son.destination);
      o.start(t); o.stop(t + 0.4);
    }
  }
  function dessiner() {
    var b = bloc(), e = lire();
    if (!b) {
      titrePage = null;
      return;
    }
    if (titrePage === null) titrePage = document.title;
    var reste = !e ? choisie(b) : e.fin ? e.fin - Date.now() : e.reste;
    b.querySelector("[data-temps]").textContent = texte(reste);
    b.querySelector("[data-progres]").value = e ? Math.min(100, 100 * (e.duree - reste) / e.duree) : 0;
    b.querySelector("[data-durees]").hidden = !!e;
    b.querySelector("[data-action=zero]").hidden = !e;
    b.querySelector("[data-action=marche]").textContent = !e ? "▶️ Démarrer" : e.fin ? "⏸️ Pause" : "▶️ Reprendre";
    document.title = e && e.fin ? texte(reste) + " · " + titrePage : titrePage;
  }
  function battre() {
    var e = lire();
    if (e && e.fin && Date.now() >= e.fin) {
      ecrire(null);
      var b = bloc();
      // Fini depuis longtemps (appli fermée entre-temps) : dit, sans sonner.
      if (Date.now() - e.fin < 60000) sonner();
      window.fcToast("⏱️ C'est fini !" + (e.titre && e.membre === membre() ? " " + e.titre : ""));
      if (b) {
        b.querySelector("[data-fin]").hidden = false;
        var f = b.querySelector("[data-fait]");
        // La page d'une autre tâche : pas de « C'est fait » pour elle.
        if (f && f.getAttribute("action") === e.fait) f.hidden = false;
      }
      dessiner();
    } else if (e && e.fin && bloc()) {
      dessiner();
    }
  }
  document.addEventListener("click", function (ev) {
    var a = ev.target.closest && ev.target.closest("[data-minuteur] [data-action]");
    if (!a) return;
    var b = bloc(), e = lire();
    if (a.getAttribute("data-action") === "zero") {
      ecrire(null);
    } else if (!e) {
      preparerSon();
      b.querySelector("[data-fin]").hidden = true;
      var d = choisie(b), f = b.querySelector("[data-fait]");
      if (f) f.hidden = true;
      ecrire({ duree: d, fin: Date.now() + d, titre: b.getAttribute("data-titre"), fait: f ? f.getAttribute("action") : "", membre: membre() });
    } else if (e.fin) {
      e.reste = Math.max(0, e.fin - Date.now());
      delete e.fin;
      ecrire(e);
    } else {
      preparerSon();
      e.fin = Date.now() + e.reste;
      delete e.reste;
      ecrire(e);
    }
    dessiner();
  });
  document.addEventListener("input", function (ev) {
    var x = ev.target;
    if (!x.closest || !x.closest("[data-minuteur]")) return;
    if (x.name === "duree") bloc().querySelector("[data-libre]").value = "";
    dessiner();
  });
  document.addEventListener("DOMContentLoaded", dessiner);
  document.addEventListener("htmx:afterSettle", dessiner);
  // Mis en pause ou remis à zéro dans un autre onglet : même affichage ici.
  window.addEventListener("storage", function (e) { if (!e.key || e.key === CLE) dessiner(); });
  setInterval(battre, 500);
})();

/* Menus : le plat change, ses ingrédients et l'alerte allergie reviennent du
   serveur. Ce qu'on a tapé entre-temps dans le champ est gardé, le curseur
   aussi (sinon le clavier du téléphone se fermait). */
(function () {
  "use strict";
  var garde = null;
  var champ = function () { return document.querySelector("#champ-ingredients textarea"); };
  document.addEventListener("htmx:beforeSwap", function (e) {
    var t = champ();
    garde = null;
    if (!t || e.detail.target.id !== "champ-ingredients") return;
    var envoye = e.detail.requestConfig.parameters.ingredients || "";
    garde = { texte: t.value !== envoye ? t.value : null, actif: document.activeElement === t, debut: t.selectionStart, fin: t.selectionEnd };
  });
  document.addEventListener("htmx:afterSwap", function () {
    var t = champ();
    if (!garde || !t) return;
    if (garde.texte !== null) t.value = garde.texte;
    if (garde.actif) {
      t.focus({ preventScroll: true });
      if (garde.texte !== null) t.setSelectionRange(garde.debut, garde.fin);
    }
    garde = null;
  });
})();

/* Grand écran, « Colonnes serrées » : app.css met les cartes côte à côte dans
   une grille, mais chaque rangée y prend la hauteur de sa plus grande carte :
   il restait de grands trous. Ici, chaque carte va dans la colonne la moins
   haute, juste sous la précédente. La grille est découpée en rangées de 4 px,
   et une carte en occupe autant qu'il faut. Sans ce script : les trous, rien
   de plus. Une carte ouverte ou rechargée garde sa colonne. */
(function () {
  "use strict";
  if (!window.ResizeObserver) return;
  var RANGEE = 4;
  var grand = window.matchMedia("screen and (min-width: 1200px)"); // comme app.css
  var GRILLES = "main.conteneur, main.conteneur > div[id], main.conteneur > form:not(.carte), #liste-courses, .urgence, .blocs-accueil";
  var memoire = {}; // colonnes choisies, par grille de la page
  var garnies = new WeakSet(); // grilles déjà serrées
  var suivies = new WeakSet(); // cartes dont on suit la hauteur

  function serrer(g, cle) {
    var s = getComputedStyle(g);
    var nb = grand.matches && s.display === "grid" ? s.gridTemplateColumns.split(" ").length : 1;
    if (nb < 2 && !garnies.has(g)) return;
    var i, enfants = Array.prototype.slice.call(g.children);
    enfants.forEach(function (e) { e.style.gridRow = e.style.gridColumn = ""; });
    if (nb < 2) { g.style.gridAutoRows = ""; garnies.delete(g); return; }

    // Tout mesurer d'abord, tout écrire ensuite (un seul calcul de la page).
    var cartes = enfants.map(function (e) {
      var c = getComputedStyle(e);
      if (c.display === "none" || c.position === "absolute" || c.position === "fixed") return null;
      return { el: e, large: c.gridColumnEnd === "-1", ordre: +c.order,
        rangees: Math.max(1, Math.ceil((e.offsetHeight + parseFloat(c.marginTop) + parseFloat(c.marginBottom)) / RANGEE)) };
    }).filter(Boolean).sort(function (a, b) { return a.ordre - b.ordre; }); // « order » de app.css
    var avant = memoire[cle];
    if (!avant || avant.nb !== nb || avant.colonnes.length !== cartes.length) avant = null;
    var bas = [], colonnes = [];
    for (i = 0; i < nb; i++) bas.push(1);
    cartes.forEach(function (x, n) {
      var c = 0;
      if (x.large) {
        x.debut = Math.max.apply(null, bas);
        for (i = 0; i < nb; i++) bas[i] = x.debut + x.rangees;
      } else {
        // À peu près égales (8 px) : la plus à gauche, dans l'ordre de lecture.
        if (avant) c = avant.colonnes[n];
        else for (i = 1; i < nb; i++) if (bas[i] < bas[c] - 2) c = i;
        x.debut = bas[c];
        bas[c] += x.rangees;
      }
      x.colonne = c;
      colonnes.push(c);
    });
    memoire[cle] = { nb: nb, colonnes: colonnes };
    garnies.add(g);
    g.style.gridAutoRows = RANGEE + "px";
    cartes.forEach(function (x) {
      x.el.style.gridRow = x.debut + " / span " + x.rangees;
      if (!x.large) x.el.style.gridColumn = String(x.colonne + 1);
      if (!suivies.has(x.el)) { suivies.add(x.el); hauteurs.observe(x.el); }
    });
  }
  // Les grilles du dedans d'abord : leur hauteur compte pour celle du dehors.
  function tout() {
    var l = Array.prototype.slice.call(document.querySelectorAll(GRILLES));
    for (var i = l.length - 1; i >= 0; i--) serrer(l[i], i + (l[i].id || l[i].className));
  }
  var hauteurs = new ResizeObserver(tout);
  document.addEventListener("DOMContentLoaded", tout);
  window.addEventListener("resize", tout);
  document.addEventListener("htmx:afterSwap", function (e) {
    if (e.detail.target === document.body) memoire = {}; // autre page
    tout();
  });
})();

// Bouton « Retour » du téléphone : la page revient où on l'avait laissée
// (longues listes), pas en haut.
(function () {
  "use strict";
  var CLE = "fc-defilement:";
  document.addEventListener("htmx:beforeHistorySave", function (e) {
    try { sessionStorage.setItem(CLE + e.detail.path, String(window.scrollY)); } catch (_) {}
  });
  document.addEventListener("htmx:historyRestore", function (e) {
    var y = null;
    try { y = sessionStorage.getItem(CLE + location.pathname + location.search); } catch (_) {}
    if (y) window.scrollTo(0, Number(y));
  });
})();
