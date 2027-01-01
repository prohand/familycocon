# PROGRES — FamilyCocon

| Étape | État |
|---|---|
| 0. Maquette statique (accueil, courses, logo) | **fait**, validée |
| 1. Socle : config, base, serveur, /health, Docker, CI | **fait** |
| 2. Comptes, rôles, invitations, PIN, réglages (modules, raccourcis) | **fait** |
| 3. Courses + temps réel (SSE) + notifications | **fait** |
| 4. Tâches ménagères | **fait** |
| 5. Agenda (mois, semaine) | **fait** |
| 6. Menus de la semaine → courses | **fait** |
| 7. Budget + courbe SVG | **fait** |
| 8. Espace enfants (étoiles, récompenses) | **fait** |
| 9. PWA + Web Push | **fait** |
| 10. Sauvegarde / restauration, README, mesures finales | **fait** |
| MFA : TOTP, codes de secours, passkeys (v0.2.0) | **fait** |
| Sécurité plus visible (page Moi, conseil sur l'accueil) | **fait** |
| Notes (partagées et privées) | **fait** |
| Anniversaires, Adresses, rappels « À venir » + notification du matin | **fait** |
| Cartes de fidélité | **fait** |
| Véhicules, Animaux, Prestataires (échéances + carnet) | **fait** |
| Projets | **fait** |
| Budget : opérations qui reviennent (automatiques) | **fait** |
| Abonnements (parents), reliés au budget | **fait** |
| Tâches dans l'agenda | **fait** |
| Agenda : plus de répétitions + date de fin | **fait** |
| Contacts (carnet central, vCard, liens avec Prestataires, Animaux, Véhicules, Agenda) | **fait** |
| Revue sécurité, bugs, design, performance (v0.4.3, SPEC § 12) | **fait** |
| Suite de la revue : pages à jour toutes seules, `latest` après la Release, garde sur les modules (v0.4.4, SPEC § 13) | **fait** |
| Revue des fonctions : lot 1 (bugs), lot 2 (petites fonctions), lot 3 (socle et interface), lot 4 (grosses fonctions, module Garanties) (v0.5.0, SPEC § 14) | **fait** |
| Cartes de fidélité : type détecté, scan au téléphone ; avatars des membres (v0.6.0, SPEC § 15) | **fait** |
| Photos des tickets et factures dans le carnet ; reprise depuis Fuelio (v0.6.0, SPEC § 15) | **fait** (essayée par l'utilisateur sur sa vraie sauvegarde) |
| Notes : listes faciles à créer et à remplir, photos (v0.7.0, SPEC § 16) | **fait** |
| Véhicules : onglets Entretien / Pleins, chiffres et 4 graphiques SVG (v0.7.0, SPEC § 17) | **fait** |
| Véhicules réservés aux parents ; « Voir les pleins plus anciens » ; scan du ticket de carburant (v0.7.0, SPEC § 17-18) | **fait** |
| Type de carburant ; budget perso et compte commun, virements ; abonnements et projets privés (v0.7.0, SPEC § 18-19) | **fait** |
| Fiche véhicule : résumé, ajout d'un plein en un geste, onglet Chiffres et périodes ; photos dans le texte des notes (v0.8.0, SPEC § 20) | **fait** |
| Éditeur de texte riche (notes et textes longs, coller des photos) ; graphiques interactifs (v0.9.0, SPEC § 21) | **fait** |
| Listes : onglet, avancement, cochés en bas, ranger (modifier, déplacer, supprimer), rappel à une date (v0.9.3, SPEC § 22) | **fait** |
| Anciens véhicules ; import Fuelio de tous les véhicules d'un coup (v0.9.3, SPEC § 23) | **fait** |
| Catégories de notes (filtre, étiquette, gérées par tous) ; onglet Listes et « Partagées » retirés (v0.9.6, SPEC § 24) | **fait** |
| Grille d'emojis (catégories, projets, abonnements, récompenses) (v0.9.7) | **fait** |
| Notes et catégories « parents seulement » (v0.9.8, SPEC § 25) | **fait** |
| Tâches : rappel à une heure, catégories (v0.9.9, SPEC § 26) | **fait** |
| Tâches privées et « parents seulement » ; filtre « Vues des enfants » (tâches, notes) (v0.9.10, SPEC § 27) | **fait** |
| Pièces jointes (notes, tâches, projets, carnet) (v0.9.10, SPEC § 28) | **fait** |
| Tâches : « Pour qui ? : Parents » (v0.9.11, SPEC § 29) | **fait** |
| Cartes de fidélité aux couleurs de l'enseigne (v0.9.12, SPEC § 30) | **fait** |
| Cartes de fidélité : scan QR / PDF417 / Aztec (iPhone compris), dessin PDF417 et Aztec (v0.9.14, SPEC § 31) | **fait** |
| Revue de sécurité du 28/11/2026 : images piégées, pièces jointes d'un objet supprimé, mémoire, Fuelio, Argon2id, règles plus strictes (SPEC « Revue de sécurité (28/11/2026) ») | **fait** |
| Scan du ticket de carburant : ticket posé sur un fond coloré, ligne du carburant en gros caractères (v0.9.28, SPEC § 18) | **fait** (essayé sur la vraie photo, dans Chromium) |
| Espace enfants : mission « pas faite », étoiles retirées par un parent, annulable ; validation directe par un parent (SPEC « mission pas faite ») | **fait** |
| Pièces jointes dès la création d'une note, d'une tâche ou d'un projet (SPEC « Pièces jointes dès la création », v0.9.31) | **fait** (essayé sur iPhone par l'utilisateur) |
| Visionneuse des pièces jointes (PDF.js, images, « ✕ Fermer ») ; courriels .eml acceptés et lisibles (SPEC « Visionneuse des pièces jointes », v0.9.32) | **fait** (PDF essayé sur iPhone par l'utilisateur) |
| Courriels .eml : images montrées, fichiers du message téléchargeables (SPEC « Courriels .eml : images ») | **fait** (tests ; essai Chromium en iPhone simulé ; à essayer sur iPhone) |
| Modules choisis pour chaque enfant (page Famille ; SPEC « Modules choisis pour chaque enfant ») | **fait** (tests ; essai Chromium) |
| Revue de sécurité du 11/12/2026 : Go 1.27.5, courriels .eml piégés, formulaires de création, PDF de trop de pages (SPEC « Revue de sécurité (11/12/2026) ») | **fait** (tests) |
| Design : contrastes, focus clavier, zones à toucher, pilules, CSS dédoublonné (SPEC « Design : contrastes et zones à toucher ») | **fait** (captures Chromium, clair et sombre) |
| Courses « Les habituels », dupliquer une note, recherche (abonnements, enfants) | **fait** (tests) |
| Budget : catégorie devinée, export CSV, formulaire réordonné | **fait** (tests ; à essayer dans le navigateur) |
| Courses cochées sans réseau ; glisser-déposer (listes, étapes, accueil) | **fait** (tests ; essai Chromium, doigt simulé) |
| Agenda « Qui emmène ? », résumé de la semaine, fiche urgence, tableau de cuisine | **fait** (tests ; essai Chromium) |
| Courriels .eml : images d'Internet (logo, QR code d'un billet) à leur place, sur demande (SPEC « Courriels .eml : images d'Internet ») | **fait** (tests ; essai Chromium en iPhone simulé avec le vrai courriel ; à essayer sur iPhone) |
| Revue des bugs du 17/12/2026 : tout le code relu, ~55 bugs corrigés (2 graves : formulaire lu en mémoire, ZIP Fuelio piégé) (SPEC « Revue des bugs (17/12/2026) ») | **fait** (make verif, make test -race ; essais Chromium : courses hors ligne, rayons, service worker, cases des notes, courriel) |
| « Qui la voit ? » : un seul choix à la place de « Privée » et « Parents seulement » (tâches, notes) (SPEC « Qui la voit ? ») | **fait** (make verif, make test -race ; essai Chromium) |
| Visuel : accueil plus court (petites tuiles), moins de pilules, 9 tailles de texte, icônes dessinées, impression (SPEC « Améliorations visuelles ») | **fait** (tests ; captures Chromium iPhone simulé, clair et sombre) |
| Notes : modèles de listes (SPEC « Notes : modèles de listes ») | **fait** (tests) |
| Papiers et Santé, réservés aux parents (SPEC « Papiers et Santé ») | **fait** (tests ; captures Chromium) |
| Espace enfants : argent de poche (SPEC « Espace enfants : argent de poche ») | **fait** (tests) |
| « Ce qui s'est passé » : nouvelles des 7 derniers jours (SPEC « Ce qui s'est passé ») | **fait** (tests ; capture Chromium) |
| Agendas externes .ics, lecture seule, protégés contre la lecture du réseau interne (SPEC « Agendas externes ») | **fait** (tests avec faux serveur ; à essayer avec le vrai lien de l'école) |
| Budget : import d'un relevé CSV (SPEC « Budget : import d'un relevé CSV ») | **fait** (tests ; capture Chromium ; à essayer avec un vrai relevé de la banque) |
| Sauvegarde chiffrée hors de la maison, stockage S3 (SPEC « Sauvegarde hors de la maison ») | **fait** (tests avec faux service S3 ; signature vérifiée sur l'exemple AWS ; à essayer avec un vrai compartiment) |
| Revue des bugs du 20/12/2026 : ~45 bugs corrigés (départs d'un membre, argent de poche, import CSV, agendas .ics, courses, notes, interface) (SPEC « Revue des bugs (20/12/2026) ») | **fait** (make verif, make test -race ; essais Chromium : 53 pages sans erreur, cases des notes, éditeur, rechargement automatique, défilement) |
| Revue des bugs et de la sécurité du 21/12/2026 : ~65 corrections (agendas et courriels piégés, redirection S3, notes et tâches des parents, budget, menus, véhicules, affichage à 320 px) (SPEC « Revue des bugs et de la sécurité (21/12/2026) ») | **fait** (make verif, make test -race, govulncheck ; tours Chromium : toutes les pages en 320, 390 et 1280 px, clair et sombre, parent et enfant) |
| Affichage : accueil, courses, tâches, menus, tablette, taille du texte (SPEC « Affichage : 6 améliorations ») | **fait** (tests ; captures Chromium) |
| Agenda : vacances scolaires (zone A, B, C, Corse) et jours fériés (SPEC « vacances scolaires et jours fériés ») | **fait** (tests avec un faux serveur, vrai calendrier de la zone A relu par le code ; à essayer sur ton serveur) |
| Corbeille de 30 jours : notes, événements, contacts, véhicules (SPEC « Corbeille ») | **fait** (tests ; captures Chromium) |
| Recettes : fiche, photo, nombre de personnes, reprise depuis un site (SPEC « Recettes complètes ») | **fait** (tests ; captures Chromium ; import : voir « Non vérifié ici ») |
| Projets : épargne (objectif, versements, barre, budget) (SPEC « Épargne d'un projet ») | **fait** (tests ; captures Chromium) |
| Courses : prix, total estimé, envoi au budget (SPEC « Prix aux courses ») | **fait** (tests ; captures Chromium) |
| Essai de restauration de la sauvegarde, chaque semaine, copie S3 comprise (SPEC « Essai de restauration ») | **fait** (tests avec un faux service S3) |
| Tâches : ajout rapide compris, « En retard », importante, reporter, répétitions libres, sous-tâches, minuteur (SPEC « Tâches : ajout rapide, retard… ») | **fait** (make verif, tests -race ; essai Chromium en iPhone simulé, 320 à 1280 px, parent et enfant) |
| Habitudes : jours de suite, calendrier, rappel (SPEC « Habitudes ») | **fait** (tests ; essai Chromium) |
| 8 ajouts : date au choix, rappel en avance, modèles, dupliquer, commentaires, ajout rapide de l'agenda, habitudes sur l'accueil et dans la recherche (SPEC « 2e lot ») | **fait** (tests ; essai Chromium) |
| Absences, emploi du temps, sondages, résumé du soir, conducteur d'une fois, tâches à la corbeille, recherche dans les sous-tâches et commentaires (SPEC « 3e lot ») | **fait** (make verif, tests -race ; essai Chromium de 320 à 1280 px ; notifications : voir « Non vérifié ici ») |
| Réserves, compteurs, prêts, devoirs, sac de demain, médicaments, cadeaux, voyages, `/metrics` (SPEC « 4e lot ») | **fait** (make verif, tests -race ; essai Chromium de 320 à 1280 px ; notifications : voir « Non vérifié ici ») |
| Ranger les courses, code-barres des réserves, garde alternée, cadeaux ↔ anniversaires, valise reprise, coût des compteurs, liste de médicaments, profils (SPEC « 5e lot ») | **fait** (tests ; essai Chromium de 320 à 1280 px) |
| Revue des bugs du 22/12/2026 (SPEC « Revue des bugs (22/12/2026) ») | **fait** (tests -race ; essai Chromium) |
| Frais de santé et partagés, nounou, allergies dans les menus, idées de repas, tailles, Wi-Fi des invités, entretien de la maison (SPEC « 6e lot ») | **fait** (make verif, tests -race ; essai Chromium de 320 à 1280 px ; QR du Wi-Fi relu par un décodeur) |
| Lien pour la baby-sitter, poubelles, colis, où c'est rangé, papiers d'école, courbes de croissance (SPEC « 7e lot ») | **fait** (make verif, tests -race ; essai Chromium de 320 à 1280 px ; notifications et bouton « Envoyer » : voir « Non vérifié ici ») |
| Tri des modules, fêtes, activités, covoiturage, inventaire, souvenirs (SPEC « 8e lot ») | **fait** (make verif, tests -race ; essai Chromium de 320 à 1280 px ; notifications et bouton « Envoyer » : voir « Non vérifié ici ») |
| Notes : liste classée par catégorie ou par date (v0.14.0, SPEC « Notes : classement de la liste ») | **fait** (tests ; essai Chromium de 320 à 1200 px, clair et sombre) |
| Garanties, recettes, tâches, souvenirs, abonnements : listes mieux classées (v0.14.0, SPEC « Listes mieux classées ») | **fait** (tests ; essai Chromium) |
| Revue des bugs du 25/12/2026 : 58 bugs corrigés (v0.14.1, SPEC « Revue des bugs (25/12/2026) ») | **fait** (make verif, tests -race ; essai Chromium : 53 contrôles sur les courses sans réseau et l'appareil partagé, 130 pages sans erreur) |
| Budget plus simple et pages sur toute la largeur d'un grand écran (SPEC « Budget plus simple », « Grand écran ») | **fait** (make verif, tests -race ; essai Chromium : toutes les pages de 320 à 2560 px sans débordement, clair et sombre) |
| Grand écran : trous entre les cartes, champs trop larges, accueil en colonnes, courbes, barre du bas plus fine (SPEC « Grand écran ») | **fait** (make verif, tests -race ; essai Chromium : 105 pages à 390, 1000, 1200, 1280, 1920 et 2560 px, sans débordement ni carte l'une sur l'autre ; thème sombre : 6 pages) |
| Cuisiner ce qu'on a, moins jeter : à finir, ouvert, congelé, jeté et bilan, racheter avant la fin, recettes avec les réserves, pas à pas, plusieurs courses d'un coup, Open Food Facts en option, heure des rappels au choix (v0.16.0, SPEC « Cuisiner ce qu'on a, moins jeter ») | **fait** (make verif, tests -race ; essai Chromium à 320, 360, 390 et 1920 px, thème clair ; Open Food Facts interrogé pour de vrai) |
| Abonnements plus clairs (30 prochains jours, communs et perso, images, prix qui changent, rappel plus tôt), page rechargée après une mise à jour (v0.16.1, SPEC « Abonnements plus clairs ») | **fait** (make verif, tests -race ; essai Chromium de 320 à 2560 px, clair et sombre ; mise à jour jouée avec deux versions) |
| Audit de sécurité du 26/12/2026 : envois sans connexion, images et fichiers piégés, blocage de compte, Nginx, fail2ban (SPEC « Audit de sécurité (26/12/2026) ») | **fait** (tests ; essai Chromium derrière un vrai Nginx) |
| Rappels : urgence haute pour réveiller le téléphone, tâche créée dans la minute du rappel, journal quand personne ne le reçoit, avis sur la fiche si les notifications sont coupées (v0.16.3, SPEC « Rappels qui n'arrivaient pas à l'heure ») | **fait** (tests ; pas essayé sur un vrai téléphone) |
| Revue des bugs du 27/12/2026 : une soixantaine de bugs corrigés, un test par bug ou presque (SPEC « Revue des bugs (27/12/2026) ») | **fait** (make verif, tests -race ; essai Chromium : 365 pages à 390 px clair et 1400 px sombre, 209 pages d'un enfant à 320 px sombre, sans erreur ; case cochée sans réseau, code de secours. Pas essayé sur un vrai téléphone) |
| Pages plus claires (accueil, agenda, tâches, contacts, réserves, couleur du module, bouton d'ajout en haut), notifications coupées sur un appareil perdu, derniers bugs rares (v0.17.0, SPEC « Pages plus claires, appareil perdu ») | **fait** (make verif, tests -race ; essai Chromium : 365 pages à 390 px clair et 1400 px sombre, 209 pages d'un enfant à 320 px, contrastes de 38 modules, texte agrandi. Pas essayé sur un vrai téléphone) |
| Revue du 29/12/2026 : 24 bugs corrigés, bibliothèques à jour, pages plus rapides, codes-barres lisibles en caisse (SPEC « Revue des bugs, bibliothèques, vitesse (29/12/2026) ») | **fait** (make verif, tests -race, govulncheck ; essai Chromium : 240 pages à 390 px sans erreur, 10 types de codes dessinés puis relus. Carte Intermarché pas essayée en vraie caisse) |
| Revue du 29/12/2026, deuxième tour : bugs d'argent, de véhicules, d'école, de navigateur et 4 régressions du premier tour (SPEC « Revue des bugs, deuxième tour (29/12/2026) », migrations 0088 et 0089) | **fait** (make verif, tests -race, govulncheck ; essai Chromium de chaque correction d'affichage, 240 pages à 390 px) |
| Restes de la revue : tâche qui sonnait tous les jours, compteurs changés le jour même, annuler et photos de l'éditeur, page rattrapée après un formulaire ouvert, catégorie cachée (SPEC « Restes corrigés (29/12/2026) », migration 0090) | **fait** (tests -race, 33 essais Chromium, restauration complète, passkey et scan simulés) |
| Revue des bugs, troisième tour : rappels perdus, sauvegarde des photos, tour de rôle, réserves, voyages, éditeur des notes… 30 bugs (SPEC « Revue des bugs, troisième tour ») | **fait** (tests -race, 7 dates, 240 pages et l'éditeur dans Chromium) |
| Revue des bugs, quatrième tour : rappels périmés, dépenses reliées, compteur des véhicules, courses et réserves, nouvelles réservées… (SPEC « Revue des bugs, quatrième tour ») | **fait** (un test par bug, tests -race des paquets touchés, 7 dates, éditeur et formulaires dans Chromium ; les notifications, pas sur un vrai téléphone) |
| Revue des bugs, cinquième tour : voyage caché, contacts cités, modèles de tâches, événement commencé la veille… (SPEC « Revue des bugs, cinquième tour ») | **fait** (un test par bug, tests -race des paquets touchés, 2 dates, formulaires envoyés deux fois en même temps, Chromium) |
| Revue des bugs, sixième tour : serveur éteint la nuit, ajout rapide, montants, imports, tours de rôle… (SPEC « Revue des bugs, sixième tour ») | **fait** (un test par bug, tests -race des paquets touchés, 2 dates, Chromium) |
| Revue des bugs, septième tour : pages restées ouvertes, tâches et missions dont la répétition change, recherche, papiers d'école, recettes d'un site, agendas externes… (SPEC « Revue des bugs, septième tour ») | **fait** (un test par bug, tests -race, Chromium : 873 affichages) |
| Revue des bugs, huitième tour : page de la veille, étoiles en double, droits, passage du temps, contrastes (SPEC « Revue des bugs, huitième tour ») | **fait** (un test par bug, tests -race, Chromium) |
| Médicaments : « Racheter » une seule fois même sans cocher les prises (migration 0091, SPEC « Médicaments : stock compté le… ») | **fait** |
| Tâches : vue kanban au besoin, catégories « Moi seul » (SPEC « Tâches : vue kanban et catégories personnelles », migration 0092) | **fait** (tests -race ; essai Chromium : glisser, téléphone, clair et sombre) |
| Reprise d'une sauvegarde de Tududi, en privé (SPEC « Reprise de Tududi ») | **fait** (tests -race ; essai Chromium ; à essayer avec une vraie sauvegarde) |
| Projets : liste des tâches du projet, lien fait aussi pour les tâches déjà reprises de Tududi (SPEC « Tâches d'un projet », migration 0093) | **fait** (tests ; essai Chromium) |
| Passkeys plus solides : ML-DSA et P-384, type affiché, bouton « Remplacer » (SPEC « Passkeys plus solides ») | **fait** (make verif, tests -race ; essai Chromium avec une clé simulée, ML-DSA compris ; pas essayé sur un vrai téléphone) |

## Mesures

| Date | Étape | Binaire | Image | RAM au repos | RAM en charge |
|---|---|---|---|---|---|
| 22/11/2026 | 1 | 12,7 Mo | 19 Mo (affiché par Docker) | 6,6 Mio | — |
| 22/11/2026 | 10 | 15,7 Mo (amd64), 14,7 Mo (arm64) | ~16 Mo installée (couches), 6,8 Mo compressée | 8,3 Mio au démarrage, 7,3 Mio après usage | 19,4 Mio (30 SSE + 20 clients, 190 req/s à 0,5 cœur, 0 erreur) |
| 22/11/2026 | modules | 16,3 Mo (amd64), 15,3 Mo (arm64) | non remesurée (≈ +0,4 Mo) | +2 Mio environ (10 Mio de mémoire propre contre 8 avant, hors Docker) | — |
| 23/11/2026 | revue v0.4.3 | 16,9 Mo (amd64), contre 16,6 avant | non remesurée | 11,2 Mio de mémoire propre au démarrage, comme avant (hors Docker) | 27,6 Mio de mémoire totale du processus après un parcours de toutes les pages (hors Docker) |
| 23/11/2026 | v0.5.0 (4 lots) | 17,4 Mo (amd64), contre 16,9 avant (+0,6) | non remesurée | 14,2 Mio de mémoire propre au démarrage, contre 11,3 mesurés au même moment pour v0.4.4 (hors Docker) | 16,0 Mio de mémoire propre (31,3 Mio en tout) après un parcours de toutes les pages, contre 12,9 (27,3) pour v0.4.4 |
| 23/11/2026 | v0.6.0 (photos du carnet, Fuelio) | 17,9 Mo (amd64), contre 17,4 pour v0.5.0 | non remesurée | 30 Mio (RSS) au démarrage | 62 Mio (RSS) au plus fort d'une reprise Fuelio de 85 Mo (300 pleins, 12 photos de 12 Mpx, ~10 s), 34 Mio juste après (mémoire rendue au système) |
| 23/11/2026 | v0.6.0, format réel de Fuelio | 17,9 Mo | non remesurée | — | 66 Mio (RSS) au plus fort pour un `.fuelio` de 296 Mo (200 pleins, 40 photos PNG de 7 Mpx dans pictures.data), ~30 s ; 33 Mio juste après ; 287 Mo de disque pris le temps de la reprise |
| 23/11/2026 | v0.7.0 (notes, pleins, graphiques, scan du ticket) | 19,9 Mo (amd64), contre 17,9 pour v0.6.0 (+1,8 Mo : lecteur de tickets compressé, servi depuis le binaire sans être chargé en mémoire) | non remesurée | 33 Mio (RSS) au démarrage, comme v0.6.0 | scan d'un vrai ticket : ~5 s dans le navigateur (le serveur ne fait que l'analyse du texte) |
| 24/11/2026 | v0.9.12+ (catégories, pièces jointes, tâches privées, rappels) | 19,6 Mo (amd64, `-s -w`) | non remesurée (pas de Docker ici) | 40 Mio (RSS) au démarrage sur une base neuve, contre 33 pour v0.7.0 (plus de gabarits et de requêtes) | 42 Mio après 200 pages de connexion ; un envoi de pièce jointe est écrit sur le disque au fil de la lecture (jamais gardé en mémoire) |
| 28/11/2026 | revue de sécurité (v0.9.26+) | 21,6 Mo (amd64, `-s -w`) | non remesurée (pas de Docker ici) | 43 Mio (RSS) au démarrage sur une base neuve, contre 40 pour v0.9.12 (modules ajoutés depuis) | 44 Mio après 100 pages de connexion ; une image refusée ne prend plus de mémoire (en-tête lu seulement) |
| 01/12/2026 | visionneuse PDF.js, courriels .eml (v0.9.32) | 22,4 Mo (amd64, `-s -w`), +0,7 Mo : PDF.js compressé, servi depuis le binaire sans être chargé en mémoire | non remesurée (pas de Docker ici) | 45 Mio (RSS) après 50 pages, base neuve | PDF de 3 pages affiché en ~1 s dans Chromium (iPhone simulé) |
| 11/12/2026 | revue du 11/12 + 10 fonctions (v0.10) | 22,7 Mo (amd64, `-s -w`), +0,3 Mo | non remesurée (pas de Docker ici) | 46 Mio (RSS) au démarrage, base neuve | 50 Mio après 4 parcours de toutes les pages |
| 17/12/2026 | revue des bugs du 17/12 (v0.10.1) | 22,8 Mo (amd64, `-s -w`), +0,1 Mo | non remesurée (pas de Docker ici) | 45 Mio (RSS) au démarrage, base neuve | 46 Mio après 50 pages ; base existante migrée de 61 à 63 sans erreur |
| 20/12/2026 | visuel + 8 fonctions (modèles, papiers, santé, tirelire, journal, .ics, import CSV, S3) | 23,1 Mo (amd64, `-s -w`), contre 22,8 mesurés au même moment pour la version d'avant (+0,3 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 47 Mio (RSS) au démarrage, base neuve, contre 45 pour la version d'avant | 53 Mio après 3 parcours de 18 pages, contre 50 ; base existante migrée de 63 à 68 (en deux fois) sans erreur |
| 20/12/2026 | revue des bugs du 20/12 | 23,2 Mo (amd64, `-s -w`), +0,04 Mo | non remesurée (pas de Docker ici) | 48 Mio (RSS) au démarrage, base neuve, comme la version d'avant mesurée au même moment | 59 Mio après 3 parcours (53 pages) ; base existante migrée de 68 à 69 sans erreur |
| 21/12/2026 | revue des bugs et de la sécurité du 21/12 | 23,2 Mo (amd64, `-s -w`), +0,07 Mo | non remesurée (pas de Docker ici) | 48 Mio (RSS) au démarrage, base neuve, comme la version d'avant mesurée au même moment | 49 Mio après 100 pages de connexion, comme avant (49) ; pas de migration |
| 21/12/2026 | visuel + 6 fonctions (vacances, essai de restauration, prix, épargne, recettes, corbeille) | 23,5 Mo (amd64, `-s -w`), +0,3 Mo, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 49 Mio (RSS) au démarrage, base neuve, contre 48 | 50 Mio après 100 pages ; base existante migrée de 69 à 74 sans erreur |
| 22/12/2026 | tâches (8 fonctions) et habitudes | 23,8 Mo (amd64, `-s -w`), contre 23,5 (+0,23 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 50 Mio (RSS) au démarrage, base neuve, contre 49,5 pour la version d'avant mesurée au même moment | 51 Mio après 100 pages de connexion, contre 50 ; base existante migrée de 74 à 76 sans erreur |
| 22/12/2026 | 8 ajouts (tâches, agenda, habitudes) | 23,9 Mo (amd64, `-s -w`), contre 23,8 (+0,12 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 53 Mio (RSS) au démarrage, base neuve, contre 51 pour la version d'avant mesurée au même moment | 54 Mio après 100 pages de connexion, contre 51 ; base existante migrée de 76 à 77 sans erreur |
| 22/12/2026 | 3e lot (absences, école, sondages, résumé du soir…) | 24,2 Mo (amd64, `-s -w`), contre 23,9 (+0,3 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 55 Mio (RSS) au démarrage, base neuve, contre 51 pour la version d'avant mesurée au même moment | 55 Mio après 100 pages de connexion, contre 52 ; base existante migrée de 77 à 78 sans erreur |
| 22/12/2026 | 4e lot (réserves, compteurs, prêts, devoirs, médicaments, cadeaux, voyages, /metrics) | 24,9 Mo (amd64, `-s -w`), contre 24,2 (+0,7 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 42 Mio (RSS) au démarrage, base neuve, contre 54 pour la version d'avant (63 avant d'alléger les gabarits, voir SPEC) | 43 Mio après 100 pages de connexion, contre 55 ; 49 Mio après 260 pages différentes ; base existante migrée de 78 à 79 sans erreur |
| 22/12/2026 | 5e lot et revue des bugs | 25,1 Mo (amd64, `-s -w`), contre 24,9 (+0,2 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 39 Mio (RSS) au démarrage, base d'essai migrée de 79 à 80 sans erreur | 47 Mio après 260 pages différentes, contre 49 |
| 22/12/2026 | 6e lot (frais, nounou, allergies, tailles, Wi-Fi, entretien) | 25,5 Mo (amd64, `-s -w`), contre 25,1 (+0,4 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 45 Mio (RSS) au démarrage, contre 43 pour la version d'avant mesurée au même moment (moyenne de 5 démarrages chacune) | 54 Mio après un long essai Chromium et 260 pages différentes ; base d'essai migrée de 80 à 81 sans erreur |
| 22/12/2026 | 7e lot (baby-sitter, poubelles, colis, rangement, papiers, croissance) | 25,8 Mo (amd64, `-s -w`), contre 25,5 (+0,4 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 46 Mio (RSS) au démarrage, contre 42 pour la version d'avant mesurée au même moment (moyenne de 5 démarrages chacune, de 43 à 48 et de 40 à 44) | 52 à 54 Mio après l'essai Chromium et 300 pages différentes ; base d'essai migrée de 81 à 82 sans erreur |
| 22/12/2026 | 8e lot (tri, fêtes, activités, covoiturage, inventaire, souvenirs) | 26,3 Mo (amd64, `-s -w`), contre 25,8 (+0,5 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 45 Mio (RSS) au démarrage, contre 43 pour la version d'avant mesurée au même moment (moyenne de 5 démarrages chacune, de 43 à 47 et de 41 à 44) | 58 à 61 Mio après l'essai Chromium (avec l'envoi d'une photo) et 300 pages différentes ; base d'essai migrée de 82 à 83 sans erreur |
| 25/12/2026 | revue des bugs (v0.14.1) | 26,6 Mo (amd64, `-s -w`), contre 26,4 mesurés au même moment pour la version d'avant (+0,2 Mo, aucune dépendance ajoutée) | non remesurée (pas de Docker ici) | 49 Mio (RSS) au démarrage, base neuve, comme la version d'avant mesurée au même moment (5 démarrages chacune, de 48 à 50) | 51 Mio après 100 pages de connexion ; base neuve migrée de 83 à 84 sans erreur |
| 26/12/2026 | budget plus simple, grand écran | 26,6 Mo (amd64, `-s -w`), +0,02 Mo, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 49 Mio (RSS) au démarrage, base neuve, contre 47 pour la version d'avant mesurée au même moment (3 démarrages chacune, de 48 à 49 et de 46 à 48) | 49 Mio après 100 pages de connexion, contre 48 ; pas de migration |
| 26/12/2026 | grand écran, corrections | 26,6 Mo (amd64, `-s -w`), +8 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 49 Mio (RSS) au démarrage, base neuve, contre 48 pour la version d'avant mesurée au même moment (3 démarrages chacune, de 48 à 51 et de 47 à 49) | non remesurée : seuls les pages, le style et le script changent |
| 26/12/2026 | cuisiner ce qu'on a, moins jeter, Open Food Facts en option | 26,7 Mo (amd64, `-s -w`), +0,1 Mo, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 48 Mio (RSS) au démarrage, base neuve, contre 47 pour la version d'avant mesurée au même moment (3 démarrages chacune) | non remesurée ; migrations 0085 et 0086 passées sur une base d'essai |
| 27/12/2026 | revue des bugs du 27/12 | 26,8 Mo (amd64, `-s -w`), +24 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 50 Mio (RSS) au démarrage, base neuve, contre 51 pour la version d'avant mesurée au même moment (3 démarrages chacune, de 50 à 51 et de 51 à 53) | non remesurée |
| 27/12/2026 | pages plus claires, appareil perdu | 26,9 Mo (amd64, `-s -w`), +16 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 51 Mio (RSS) au démarrage, base neuve, contre 51 pour la version d'avant mesurée au même moment (3 démarrages chacune) | non remesurée |
| 29/12/2026 | revue du 29/12 (bugs, bibliothèques, requêtes gardées prêtes) | 26,9 Mo (amd64, `-s -w`), +48 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 53 Mio (RSS) au démarrage, base d'essai, contre 52 pour la v0.17.0 mesurée au même moment (3 démarrages chacune, de 51 à 54 et de 51 à 53) | 79 Mio juste après 73 pages d'affilée, contre 77 (de 78 à 80 et de 76 à 78) ; accueil 6,5 ms contre 11,7, tâches 8,8 contre 16,3 |
| 29/12/2026 | revue du 29/12, deuxième tour | 26,9 Mo (amd64, `-s -w`), +28 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 50 Mio (RSS) au démarrage (les deux migrations comprises), contre 47 pour la version d'avant mesurée au même moment ; 77 contre 76 après 73 pages |
| 29/12/2026 | restes de la revue (migration 0090) | 26,9 Mo (amd64, `-s -w`), +12 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 51 Mio (RSS) au démarrage, contre 50 pour la version d'avant mesurée au même moment ; 77 contre 77 après 73 pages |
| 29/12/2026 | revue des bugs, troisième tour | 27,0 Mo (amd64, `-s -w`), +53 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 55 Mio (RSS) au démarrage, contre 56 pour la version d'avant mesurée au même moment ; 80 contre 81 après 73 pages |
| 30/12/2026 | revue des bugs, quatrième tour | 27,1 Mo (amd64, `-s -w`), +28 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 55 Mio (RSS) au démarrage, contre 55 pour la v0.17.2 mesurée au même moment (3 démarrages chacune) ; 80 contre 80 après 73 pages |
| 30/12/2026 | revue des bugs, cinquième tour | 27,1 Mo (amd64, `-s -w`), +16 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 58 Mio (RSS) au démarrage, contre 59 pour la v0.17.3 mesurée au même moment ; 82 contre 82 après 73 pages |
| 30/12/2026 | revue des bugs, sixième tour | 27,1 Mo (amd64, `-s -w`), pas plus gros, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 52 Mio (RSS) au démarrage ; 78 après 73 pages |
| 31/12/2026 | design et revue des bugs, septième et huitième tours | 27,1 Mo (amd64, `-s -w`), +40 Ko pour les septième et huitième tours, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 51 Mio (RSS) au démarrage, contre 50 pour la version d'avant la revue mesurée au même moment (3 démarrages chacune) |
| 31/12/2026 | revue des bugs, neuvième tour | 27,1 Mo (amd64, `-s -w`), +12 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 51 Mio (RSS) au démarrage, comme la version d'avant mesurée au même moment (3 démarrages chacune) |
| 31/12/2026 | revue des bugs, dixième tour | 27,2 Mo (amd64, `-s -w`), +12 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 50 Mio (RSS) au démarrage, comme la v0.18.0 mesurée au même moment (3 démarrages chacune) |
| 01/01/2027 | vue kanban, reprise de Tududi (migration 0092) | 27,4 Mo (amd64, `-s -w`), +272 Kio, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 56 à 59 Mio (RSS) au démarrage, contre 57 pour la version d'avant mesurée au même moment ; reprise de 120 Mo de fichiers et 15 Mo de texte : pic de 80 |
| 01/01/2027 | tâches d'un projet (migration 0093) | 27,5 Mo (amd64, `-s -w`), +84 Kio, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 55 Mio (RSS) au démarrage |
| 01/01/2027 | passkeys ML-DSA et P-384 | 27,5 Mo (amd64, `-s -w`), +16 Ko, aucune dépendance ajoutée | non remesurée (pas de Docker ici) | 52 à 57 Mio (RSS) au démarrage, base neuve, contre 52 pour la version d'avant mesurée au même moment (3 démarrages chacune) |

## Design : pages plus calmes, barre en haut sur PC (31/12/2026)
Demande de l'utilisateur : améliorer le design. Couleurs, police et logo gardés. Presque tout est dans `app.css`.
- **PC (dès 900 px)** : la barre du bas monte dans l'en-tête (même HTML, CSS seul) ; elle ne cache plus la page. Le téléphone ne change pas.
- **Accueil** : les modules vides, sous « Encore vides », sont blancs avec l'icône en couleur ; les grandes tuiles ressortent. La bulle
  décorative est retirée (elle passait sur le texte). Noms des tuiles un peu plus foncés (4,5:1 au moins).
- **Une couleur par page** : onglet choisi, flèches de période et « aujourd'hui » prennent celle du module (`--mod`, `--mod-t`).
- **Moi** : deux groupes, « Pour la famille » et « Mes réglages » ; sur téléphone, les parties qui se suivent forment une seule carte
  (aussi dans les autres modules). « Ma barre du bas » s'appelle « Mes raccourcis ».
- **Détails** : boutons discrets pleins au lieu de pointillés, liens-boutons jamais coupés en deux, crayons gris, marges égales dans les
  cartes, titres de période coupés au milieu.
- **Bugs corrigés au passage** : adresse inconnue ou formulaire rechargé, une vraie page « Page introuvable » (avant : « 404 page not found »,
  sans bouton de retour) ; texte rouge lisible en clair et en sombre (`--rouge-texte`, 4,5:1 au moins ; avant 3,0 à 4,3) ;
  « ‹ Accueil » en double sur l'espace d'un enfant.
- Vérifié dans Chromium : 92 pages à 320, 390, 900, 1200, 1300 et 1366 px, clair et sombre ; nom de famille long, 8 membres, très grand texte.
- Aucune migration, aucune dépendance ajoutée. Captures de `docs/captures` pas refaites (elles montrent l'ancien affichage).

Notes :
- v0.6.0 : une seule photo décodée à la fois (pour la reprise Fuelio comme
  pour l'envoi d'une photo) ; le fichier Fuelio est écrit sur le disque,
  jamais gardé en mémoire.
- v0.5.0 : les +3 Mio au démarrage viennent probablement des gabarits (7 pages de
  plus, chacune analysée avec tous les partiels) et des nouveaux modules ;
  aucune donnée n'est gardée en mémoire en plus (la « Corbeille » des
  annulations est vide au repos).
- La première mesure de l'étape 10 donnait 38,9 Mio au démarrage : l'empreinte
  « leurre » Argon2id (19 Mio) était calculée au lancement. Corrigé : elle est
  écrite en dur, et la mémoire d'Argon2id est rendue au système 5 s après le
  dernier calcul.
- Le gros du binaire est SQLite en Go pur (modernc), le prix d'un binaire
  statique sans cgo et d'une compilation arm64 sans émulation.

## Non vérifié ici

- Passkeys ML-DSA et P-384 (01/01/2027) : essayées avec la clé simulée de Chromium, pas avec 1Password, Dashlane, un iPhone, Windows Hello ou
  une vraie clé de sécurité.
- Reprise de Tududi (01/01/2027) : sauvegardes d'essai écrites d'après le code de Tududi 1.9 et 2.2, pas un vrai fichier.
- Cartes de fidélité (29/12/2026) : codes relus par le lecteur de l'appli, à l'écran d'un téléphone simulé ; pas essayés en vraie caisse.
- Relevés de banque (29/12/2026) : exemples écrits de mémoire (BNP, LCL, N26…), pas de vrais fichiers. Corrections du navigateur : Chromium seulement,
  ni iPhone, ni Firefox, ni vrai lecteur d'écran.
- Réserves et pas à pas (26/12/2026) : code-barres d'un produit inconnu pas scanné avec un vrai téléphone, dictée au micro du
  clavier et écran qui reste allumé pas essayés sur un vrai téléphone.
- Courses sans réseau (v0.14.1) : essayé dans Chromium seulement, pas sur un vrai iPhone ni avec Firefox.
- Lien de la baby-sitter (7e lot) : le bouton « Envoyer » (menu de partage du téléphone) demande
  HTTPS et un vrai téléphone ; « Copier » marche partout. Pareil pour les liens d'une fête et du covoiturage (8e lot).
- Réponse d'un invité et rappel du covoiturage : notifications pas reçues sur un vrai téléphone. QR code du carton : pas scanné.
- Envoi réel d'une notification push vers Google/Apple/Mozilla : le
  chiffrement et la signature sont testés (code repris de mirador-stack, qui
  les vérifie contre une autre implémentation), l'envoi est testé avec un
  faux service. À essayer sur un vrai téléphone, en HTTPS.
- Agendas externes : lu avec un faux serveur ; à essayer avec le vrai lien
  .ics de l'école (formats variés selon les logiciels).
- Recettes d'un site : la lecture est essayée avec de vraies pages de cinq sites
  de cuisine enregistrées à la main (un sixième refuse les robots) ; le
  chargement par le serveur, avec un faux site. À essayer chez vous.
- Résumé du soir et sondages : notifications testées avec un faux service, pas sur
  un vrai téléphone.
- Rappels des médicaments et du sac, nouvelles des cadeaux et des voyages : pas
  essayés sur un vrai téléphone.
- Code-barres d'un produit : lecture d'image testée, pas scanné avec un vrai téléphone.
- Rappels « Anniversaire dans 3 semaines » : pas reçus sur un vrai téléphone.
- Wi-Fi des invités : le QR code est relu par un décodeur (OpenCV), pas scanné avec un vrai téléphone.
- Allergies : l'alerte cherche des mots ; elle n'est pas une garantie.
- Rappels des frais à rembourser : pas reçus sur un vrai téléphone.
- `/metrics` : format vérifié par un test, pas lu par un vrai Prometheus.
- Import CSV : formats inventés d'après les banques courantes ; à essayer
  avec un vrai relevé.
- Sauvegarde S3 : envoi testé avec un faux service et signature vérifiée
  sur l'exemple AWS ; à essayer avec un vrai compartiment.
- Minuteur : essayé dans Chromium ; le son et la vibration n'ont pas été entendus
  sur un vrai téléphone (l'iPhone ne vibre pas depuis un site).

Vérifié par la CI GitHub : contrôles, tests et image Docker amd64 + arm64
réussis à chaque étape (le build multi-arch passe sans émulation).

## Idées pour la suite

- Partager un fichier vers l'appli depuis le téléphone (écarté le 20/12).
- Sauvegarde distante en SFTP (écartée : 2 dépendances, voir SPEC).
