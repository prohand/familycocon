# SPEC — FamilyCocon

Application web d'organisation familiale, auto-hébergée, pensée pour le téléphone.
**Priorité absolue : la légèreté** (RAM, CPU, taille de l'image).

## 1. Choix techniques

| Sujet | Choix | Pourquoi |
|---|---|---|
| Langage | Go (bibliothèque standard) | même façon de faire que mirador-stack ; compilation croisée amd64/arm64 triviale |
| Serveur HTTP | `net/http` (routage Go ≥ 1.22) | aucun framework |
| Base | SQLite, `modernc.org/sqlite` (pur Go) | pas de cgo → binaire statique ; une seule connexion, mode WAL |
| Requêtes | SQL écrit à la main + **sqlc** | chaque requête est vérifiée contre le schéma à la génération ; code Go typé, sans dépendance à l'exécution |
| Gabarits | `html/template` embarqués (`embed`) | échappement automatique (pas d'injection HTML) |
| Front | htmx 2.0.11 + `app.js` (~4 Ko gzip) + CSS à la main | ~33 Ko gzip au total (htmx 17, CSS 12, `app.js` 4) ; pas de framework JS |
| Police | Nunito (variable, latin), embarquée | 39 Ko, licence OFL ; aucun appel à Google Fonts |
| Temps réel | Server-Sent Events (bibliothèque standard ; `EventSource` du navigateur, sans l'extension htmx) | plus simple que WebSocket, passe par tous les proxys, reconnexion automatique |
| Mots de passe | Argon2id (`golang.org/x/crypto`) | repris de mirador-stack (paramètres OWASP, 2 calculs simultanés au plus) |
| Web Push | RFC 8291/8292 écrit en Go (repris de mirador-stack) | aucune dépendance |
| Journal | `log/slog` (JSON en production) | bibliothèque standard |
| Image | `scratch` : binaire + certificats + licences | ni shell ni outil ; utilisateur 65532 |

Dépendances directes : `modernc.org/sqlite`, `golang.org/x/crypto`, `rsc.io/qr` (QR code
de la double authentification et des cartes de fidélité, ~30 Ko, BSD),
`github.com/boombuler/barcode` (MIT, Go pur : dessin des codes PDF417 et Aztec
des cartes de fidélité, ~140 Ko de binaire, rien en mémoire au repos). Rien d'autre.

## 2. Configuration
Variables d'environnement (`.env.exemple`) : `FC_ADRESSE` et `FC_DONNEES` (déjà
réglées dans l'image), `FC_URL_PUBLIQUE` (adresse du site, sans chemin), `FC_PROXYS`,
`FC_INSCRIPTIONS`, `FC_NIVEAU_LOGS`, `FC_FORMAT_LOGS`, `FC_SAUVEGARDE_HEURE`,
`FC_SAUVEGARDE_GARDER`, `FC_DUREE_SESSION_JOURS`, `FC_SESSION_MAX_JOURS`, `FC_CONTACT_PUSH`, `GOMEMLIMIT`.
Le fuseau horaire et la monnaie se règlent **dans l'interface** (réglages de la famille).

## 3. Base
- Dates en secondes Unix (UTC) ; l'affichage suit le fuseau de la famille.
- Migrations numérotées, embarquées, une transaction chacune ; copie `VACUUM INTO`
  avant de migrer une base existante (retour arrière = reprendre la copie).
- Jetons (sessions, invitations, appareils) : seule leur empreinte SHA-256 est en base.

## 4. Comptes et rôles
- Un parent crée la famille, puis invite les autres adultes par lien (usage unique, 7 jours).
- Les enfants sont créés par un parent, avec un code PIN (4 à 6 chiffres).
- Connexion enfant : sur un **appareil de confiance** (où un parent s'est connecté,
  ou ouvert avec un lien donné par un parent), l'enfant touche son avatar puis tape son PIN.
- Rôle enfant : ne peut rien supprimer ; pas d'accès au budget ni aux réglages.
- Modules activables / désactivables par un parent (réglages de la famille) :
  un module désactivé n'a plus de tuile, de raccourci ni de page (404).
- Raccourcis de la barre du bas : 4 cases autour du « + », choisies par chaque membre.

## 4 bis. Double authentification et passkeys
Pour les comptes à mot de passe (parents, ados). Code repris de mirador-stack
(TOTP, codes de secours, vérification WebAuthn avec son petit décodeur CBOR).
- **Application (TOTP)** : QR code généré par le serveur (rien ne sort), code à
  6 chiffres, ±30 s, anti-rejeu (le dernier pas accepté est gardé). 10 codes de
  secours à usage unique, gardés en empreinte, montrés une seule fois.
- **Passkeys** (WebAuthn) : jusqu'à 10 par compte.
  - seule, sans mot de passe : l'appareil doit vérifier la personne (code,
    empreinte, visage) ;
  - ou en second facteur après le mot de passe (un simple toucher suffit).
  - Domaine et origine tirés de `FC_URL_PUBLIQUE` ; impossible sur une adresse IP.
  - Algorithmes : ML-DSA, P-384, RSA, puis P-256 et Ed25519 en secours (voir « Passkeys plus solides »).
- Connexion en attente du second facteur : 5 minutes, en mémoire (cookie `fc_attente`).
- Désactiver la 2FA ou refaire des codes de secours : mot de passe redemandé.
- Téléphone perdu : un parent réinitialise la 2FA et les passkeys d'un membre
  (ses sessions sont fermées).
- Le secret TOTP est en clair dans la base (comme les empreintes de mots de
  passe, la base est à protéger) : le chiffrer avec une clé gardée à côté ne
  protégerait de rien, et une clé gardée ailleurs casserait les restaurations.

## 5. Sécurité (modèle de menaces)
| Menace | Parade |
|---|---|
| Vol de mot de passe en base | Argon2id ; jetons stockés en empreinte |
| Devinette de mot de passe / PIN | limite de tentatives par compte et par IP, en mémoire ; durée constante (empreinte leurre) |
| Mot de passe volé | double authentification (application ou passkey), codes à usage unique, anti-rejeu |
| Hameçonnage | passkeys : liées au domaine et à l'origine, vérifiées par le serveur |
| CSRF | `http.CrossOriginProtection` (Sec-Fetch-Site / Origin) **et** jeton par session envoyé par htmx (en-tête) et dans les formulaires |
| Vol de session | cookie `HttpOnly`, `Secure` (https), `SameSite=Lax`, préfixe `__Host-` |
| Injection HTML / script | `html/template` ; CSP stricte sans script ni style « inline » |
| IP falsifiée | `X-Forwarded-For` lu seulement si la requête vient de `FC_PROXYS` |
| Gros envois | corps limité à 1 Mio ; délais de lecture |
| Conteneur compromis | `scratch`, non root, lecture seule, `cap_drop: ALL` |

## 6. Déploiement
- Image `ghcr.io/prohand/familycocon` (amd64 + arm64), publiée par la CI sur un tag `vX.Y.Z`.
- Reverse proxy (Nginx ou Traefik) : transmettre l'en-tête `Host`, ne pas mettre
  en tampon `/direct` (SSE). Exemples dans `deploy/`.
- `/health` : JSON, 200 si la base répond, 503 sinon (version et schéma donnés
  au réseau local seulement). `familycocon -sante` pour Docker.
- Sauvegarde : `familycocon -sauvegarde FICHIER` ou `-sauvegarde -` (sortie
  standard), à chaud et vérifiée ; sauvegarde automatique quotidienne
  (`FC_SAUVEGARDE_HEURE`, rotation `FC_SAUVEGARDE_GARDER`) ; script hôte
  `scripts/sauvegarde.sh`.
- Restauration : `familycocon -restaurer FICHIER`, serveur arrêté (vérifie
  l'intégrité et la version, garde l'ancienne base) ; `scripts/restauration.sh`.

## 7. Notifications push
- Clé VAPID créée au premier démarrage, gardée en base (table `serveur`) :
  elle suit les sauvegardes, les abonnements restent valides après une restauration.
- Envoi en arrière-plan (file de 64, pas d'attente côté requête) ; pas de push
  à un membre qui a une page ouverte (il voit déjà la notification à l'écran).
- Chaque membre choisit les modules qui le notifient (courses : non par défaut).
- Services de push acceptés : Google, Apple, Mozilla, Microsoft (liste fermée).

## 8. Modules ajoutés après la v0.2.0
- Ordre validé : Notes, Anniversaires, Adresses, Cartes de fidélité, Véhicules,
  Animaux, Prestataires, Projets. Inventaires : abandonné.
- Droits communs : tout le monde consulte, ajoute, corrige et coche ; seuls les
  parents suppriment. Notes privées : visibles par leur auteur seul.
- Anniversaires et Adresses partagent une table `contacts` ; la date de naissance
  des membres sert aussi aux anniversaires.
- Cartes de fidélité : code-barres dessiné en SVG par le serveur (EAN-13,
  Code 128), QR code en PNG (`rsc.io/qr`, déjà présent). Aucune image envoyée.
- Suivi commun (paquet `suivi`, tables `echeances` et `carnet`) pour Véhicules,
  Animaux, Prestataires et les dépenses des Projets :
  - une échéance peut revenir tous les N mois ; « C'est fait » écrit une ligne au
    carnet et reporte l'échéance de N mois à partir de la date où c'est fait ;
  - un kilométrage saisi au carnet met à jour le compteur (il ne recule jamais).
- Projets : étapes (date, responsable), objectif, budget ; les dépenses vont au
  carnet commun (sans échéances : les étapes en tiennent lieu).
- Rappels (`appli/rappels.go`) : chaque module fournit ses dates ; l'accueil
  affiche « À venir » (30 jours) ; une notification part à 9 h (fuseau de la
  famille) pour aujourd'hui et J+7. Réglable dans Moi › Notifications (« Rappels »).
- Liens tel:, sms:, mailto: construits côté serveur à partir de valeurs nettoyées
  (chiffres seulement pour le téléphone, http/https seulement pour un site).

## 9. Budget récurrent, abonnements, tâches dans l'agenda
- Table `recurrences` (migration 0015) : l'occurrence n°k tombe à début + k
  périodes (le 31 devient le dernier jour du mois) ; `faites` compte les
  occurrences écrites. Pas de tâche de fond : les occurrences dues sont écrites
  à l'ouverture du budget, de l'accueil ou des abonnements (une seule fois,
  même si deux pages s'ouvrent en même temps).
- Modifier une récurrence ne touche que les prochaines fois. Supprimer une
  récurrence garde les opérations passées.
- Les anciennes opérations « fixes » sont devenues des récurrences mensuelles.
- Fréquences « Chaque mois, de janvier à octobre » (`mois10`, migration
  0044) et « de septembre à juin » (`scolaire` : cantine, garderie ;
  migration 0047, qui retire le CHECK de `frequence` : la liste est vérifiée
  par le programme). Règle commune (`Frequence.Seulement`) : 10 fois par
  an, mois par mois en sautant les autres ; un départ dans un mois sauté
  part du premier mois permis qui suit. La migration 0044
  refait la table (un CHECK ne se modifie pas) : une migration qui commence
  par `-- sans cles etrangeres` tourne avec `foreign_keys=OFF`, puis
  `foreign_key_check` : un lien cassé par la migration annule tout (ceux
  déjà cassés avant ne la bloquent pas).
- Nouveau montant prévu à l'avance (« 📅 Prévoir un nouveau montant », dans
  la fiche d'une opération qui revient et d'un abonnement) : colonnes
  `nouveau_montant` et `nouveau_le` (migration 0044). Les fois à partir de
  cette date prennent ce montant ; à la première, il devient le montant de
  la récurrence. La date doit être après aujourd'hui. Les prévisions du
  budget en tiennent compte.
- Virement qui revient d'un budget perso : côté commun, la page « Opérations
  qui reviennent » le montre en revenu (« Virement de Marie », compté dans
  les revenus du mois), sans lien : il se modifie depuis le budget perso.
- (Remplacé le 26/11 par « Disponible », voir « Budget : suivi par mois ».) Reste à vivre (page du budget et tuile de l'accueil) : le mois entier,
  ce qui est prévu compris (opérations qui reviennent pas encore passées,
  virements des budgets perso côté commun) ; « dont … à venir » et
  « Aujourd'hui : … » (ce qui est déjà passé) en dessous.
- Fiche d'un virement qui revient : pas de catégorie à choisir.
- Opération qui revient à date variable (« ⏳ Date variable : à confirmer
  chaque fois », `a_confirmer`, migration 0045) : jamais écrite toute seule.
  Sa date prévue arrivée, elle est dans « ⏳ À confirmer » en haut du budget
  (et sur la tuile de l'accueil) : « C'est passé » (vraie date, vrai montant)
  ou « Pas cette fois ». Une seule fois en attente par récurrence ; le
  numéro de la fois est envoyé (rien n'est fait deux fois). En attendant,
  elle compte dans le reste à vivre du mois de sa date prévue.
- Date variable : la date peut rester vide à la création (ce mois-ci, dès
  le 1er) ; elle est montrée avec son mois (« attendu en décembre », « à
  confirmer · en décembre »), pas un jour précis.
- Abonnements : une récurrence + emoji, fin d'engagement, page de gestion,
  notes (jamais de mot de passe). Réservé aux parents ; leurs rappels et
  notifications ne vont jamais aux enfants.
  **Filtres** (bloc « 🔎 Filtrer », replié, ouvert quand un filtre est
  choisi) : catégorie, pour qui, budget commun ou perso, fréquence. Dans
  l'adresse (`?cat=&pour=&compte=&freq=`, lien gardable) ; une rangée n'est
  montrée que s'il y a au moins deux choix ; chaque pastille compte les
  abonnements en cours avec les autres filtres ; les totaux (par mois, par
  an) suivent le filtre (« Chaque mois (filtre) »).
- Agenda : les modules peuvent y montrer des éléments discrets (`AjouterCalendrier`).
  Les tâches « chaque jour » et « certains jours » y sont, à partir de leur
  création. Filtre « Toutes / Les miennes / Masquées » gardé dans un cookie.

## 10. Contacts, carnet central
- Une seule table `contacts` (migration 0017) : Contacts (tout le carnet),
  Adresses (ceux qui ont une adresse), Anniversaires (ceux qui ont une date)
  et Prestataires (ceux marqués « pro ») en sont des vues. Une seule fiche,
  modifiable partout.
- Les anciens prestataires sont devenus des contacts « pro » ; leurs
  échéances et interventions ont suivi (table `prestataires` supprimée).
- Animaux (`veterinaire_id`), Véhicules (`garage_id`, `assureur_id`) et Agenda
  (`evenements_contacts`) citent un contact ; s'il est supprimé, le lien
  disparaît, la fiche reste.
- Groupes : étiquettes libres dans une colonne (séparées par des virgules,
  10 au plus).
- vCard écrit à la main : export 3.0 (lignes pliées à 75 octets), import
  2.1 / 3.0 / 4.0 (quoted-printable, Latin-1, anniversaire sans année,
  « 1604 » d'Apple). Photos ignorées. Doublon = même nom et même téléphone.
  Import et export réservés aux parents ; 8 Mo au plus pour l'envoi.

## 11. Revue de sécurité et de bugs (23/11/2026)
Quatre relectures (authentification, isolation des familles, entrées, bugs),
chaque point vérifié puis corrigé avec un test :
- connexion : adresse de retour toujours locale ; défis de passkey anonymes
  limités par adresse et rangés à part ; mot de passe redemandé (et limité)
  pour ajouter une passkey ou activer le TOTP ; invitation à usage unique même
  en double envoi ; pas de code PIN pour un compte à mot de passe ; appareils
  de confiance révocables (bouton, et au retrait d'un parent) ;
- notifications et temps réel : désabonnement à la déconnexion, abonnement qui
  suit la personne connectée sur un appareil partagé, supprimé au retrait ou à
  la réinitialisation ; flux temps réel coupé dès que la session n'existe plus ;
  10 appareils par membre ; client d'envoi sans redirection ni adresse interne ;
- entrées : import vCard linéaire et borné ; agenda borné (dates, durée,
  occurrences) ; récurrences bornées (date de départ, nombre) ;
- bugs : étoiles d'une mission réattribuée, abonnement résilié réactivé,
  renouvellement du jour, report de fin de mois, journée au changement d'heure,
  rappels à 9 h dans le fuseau de chaque famille, menus « déjà aux courses ».
Aucun accès aux données d'une autre famille n'a été trouvé.

Non corrigé à l'époque : changer de mot de passe ne retire pas les
passkeys ; un inconnu peut bloquer un compte 15 min et plus en ratant le mot
de passe (les deux corrigés : voir « Audit de sécurité (26/12/2026) ») ; sessions glissantes sans durée maximale (corrigé : FC_SESSION_MAX_JOURS, 1 an par défaut).

## 12. Revue de sécurité, bugs, design et performance (23/11/2026, v0.4.3)
Quatre relectures (authentification, modules, socle/front, déploiement). Aucun
accès aux données d'une autre famille, aucun contournement de rôle trouvé.
Corrigé, avec un test par point quand c'est testable :
- **Sécurité** : pages privées en `Cache-Control: no-store`, historique htmx
  non gardé, cache du navigateur vidé à la déconnexion ; changement de mot de
  passe et suppression d'une passkey limités comme les autres actions sensibles
  (mot de passe redemandé, 5 essais) ; inscriptions limitées par adresse
  (5 par quart d'heure) ; l'identifiant tapé n'est plus écrit au journal ;
  listes de formulaire bornées avant toute requête ; plafonds de lignes par
  famille (listes, produits, tâches, événements, notes, contacts, cartes,
  projets, échéances, carnet) ; `/health` ne donne la version qu'au réseau
  local ; copies de la base non lisibles par les autres comptes de l'hôte ;
  actions GitHub épinglées par empreinte, publication depuis `main` seulement,
  `govulncheck` avant de publier.
- **Bugs** : totaux du carnet (projets, véhicules, animaux) calculés en SQL et
  non sur les 100 dernières lignes ; menus → courses dans une transaction, sans
  doublon ; rappels du matin envoyés même avec une page ouverte, rattrapés
  après un arrêt (jour noté dans la table `serveur`, jusqu'à 20 h) et jamais
  perdus par une file pleine ; retour sur la page affichée après une session
  expirée ; déconnexion qui n'attend plus le service worker ; kilométrage
  illisible refusé ; courbe du mois précédent à la bonne échelle ; membre
  retiré : tâches rendues à tous, notes privées, passkeys et codes effacés
  (migration 0018 pour les retraits passés) ; doubles envois sans effet
  (boutons désactivés pendant l'envoi, et contrôle côté serveur) ; dates
  bornées partout (1900 à aujourd'hui + 50 ans, 2200 pour l'agenda et les menus).
- **Exploitation** : migration en échec : 3 copies « avant-migration » au plus ;
  sauvegarde automatique écrite sous un nom provisoire puis renommée ;
  restauration en flux, avec `fsync`, refusée si un serveur tourne sur le même
  dossier (verrou `familycocon.verrou`), script qui relance le service si le
  fichier est refusé ; tâches de fond protégées des paniques ; exemple Nginx
  pour l'import de 8 Mio ; `FC_URL_PUBLIQUE` avec chemin et `FC_DONNEES` avec
  `?`, `#` ou apostrophe refusés au démarrage.
- **Performance** : membres lus une fois par requête ; tuile et bloc de
  l'accueil partagent leur calcul ; alertes du foyer, récurrences et rappels
  sans requête par ligne ; tâches et missions « une fois » terminées non
  relues ; agenda borné à la période ; liste des notes abrégée ; index
  manquants (migration 0019) ; import vCard en flux (allocations divisées par
  deux) ; envois push par 4 en parallèle ; cache du service worker renommé à
  chaque version (l'ancien est supprimé), police versionnée.
- **Design** : aides communes (`appli.MembresParID`, `TitreJour`,
  `PeutModifier`, `contacts.LienTel`/`LienMail`/`SiteSur`, `budget.LireJour`,
  `Replanifier`) à la place des copies ; requêtes par id filtrées aussi par
  famille ; requêtes mortes et dossier `mockup/` supprimés.

## 13. Suite de la revue (v0.4.4)
Les points laissés « à décider » par la revue sont traités :
- **Pages à jour toutes seules** : abonnements, contacts, adresses,
  anniversaires, cartes de fidélité, véhicules, animaux et prestataires
  (listes et fiches) se rechargent quand un autre membre change quelque chose.
  Pas de route en plus : le bloc redemande sa propre page (`Vue.Adresse`) et
  n'en garde que lui-même (`hx-select`). Sur une fiche qui contient des
  formulaires (`data-maj-prudent`), rien n'est rechargé pendant qu'on y écrit
  ou qu'un formulaire est déplié : la saisie n'est jamais perdue.
- **Publication** : l'étiquette `:latest` n'est posée qu'après la Release
  GitHub (dernier job, sans reconstruire l'image).
- **Modules** : toujours déclarés dans `Catalogue` et branchés dans
  `cmd/familycocon/modules.go` (l'ordre des tuiles reste lisible à un seul
  endroit), mais un oubli ne passe plus : une clé absente du `Catalogue` est
  refusée au démarrage, et un test vérifie que chaque module du `Catalogue` a
  sa page.
- **Image de construction** épinglée par empreinte (`golang:1.27.x-bookworm@sha256:…`, 1.27.5 depuis le 11/12/2026).
- **Accueil** : abonnements et anniversaires lus une seule fois par requête.

## 14. Revue des fonctions et de l'interface (v0.5.0)
Relecture des modules du quotidien, de l'argent et du suivi, du socle et de
l'interface. Tout ce qui a été trouvé est fait, en quatre lots, avec des tests.
- **Rappels** : une seule notification par matin (elles se remplaçaient à
  l'écran), qui ouvre la page de l'échéance quand il n'y en a qu'une.
  L'agenda fournit ses événements « Me le rappeler » (migration 0020).
- **Notifications ciblées** (`PublierPour`) : participants d'un événement,
  personne(s) d'une tâche, enfant d'une mission, parents pour « à valider ».
  Les autres pages se mettent quand même à jour. Moi › Notifications ne
  montre que les modules qui notifient (`Notifie` dans le `Catalogue`).
- **Recherche sans accents** : fonction SQL `plier()` (enregistrée dans
  `internal/base/fonctions.go`, code `internal/texte`), pour les notes, le
  budget et la recherche globale (`/chercher`, une fonction par module :
  `AjouterRecherche`).
- **Temps réel** : après une coupure (veille du téléphone), tous les blocs se
  rechargent (`maj-tout`) ; l'accueil écoute `maj` (n'importe quel module).
  Pas de réseau : un message ; un lien ouvre la page hors ligne.
- **Hors ligne** : le service worker garde la dernière liste de courses
  ouverte (cache `familycocon-pages`, vidé par app.js à la déconnexion).
- **Annuler** : une suppression rapide (courses) se rattrape 15 s ; ce qu'il
  faut pour remettre est gardé en mémoire (`Corbeille`, 200 au plus), jamais
  en base.
- **Partager** (`share_target` du manifeste, GET `/partager`) : chaque module
  propose son action (`AjouterPartage`).
- **Thème** : cookie `fc_pref_theme` (clair, sombre, vide = téléphone),
  attribut `data-theme` ; chaque règle sombre du CSS existe deux fois (dans
  la requête média et forcée).
- **Export** `/famille/export.json` (parents) : toutes les tables de la
  famille, section par section, sans secret ni note privée d'un autre.
- **Serveur** : résultat de la sauvegarde automatique noté dans la table
  `serveur` ; montré dans `/health` (réseau local) et, sur un serveur d'une
  seule famille, aux parents (carte « Serveur »).
- **Agenda** : fois annulées (`evenements_exceptions`, migration 0023) ;
  lien secret iCalendar par membre (`agenda_ical`, empreinte seulement,
  migration 0024), flux public `/ical/{jeton}.ics` en lecture seule (3 mois
  avant, 1 an après, fois une par une), coupé au retrait du membre ou à la
  réinitialisation de sa sécurité.
- **Tâches** : « toutes les 2 semaines » (périodes comptées depuis le lundi
  1er janvier 2024) et « chaque mois » ; tour de rôle (colonne `tour`,
  migration 0025) : la fois n revient au membre n modulo leur nombre
  (`Regle.Numero`), sans tâche de fond.
- **Courses** : un produit déjà sur la liste n'est pas ajouté deux fois
  (quantités additionnées) ; « Souvent achetés » ; un parent oublie une
  suggestion.
- **Budget** : catégories du sens choisi seulement ; impôts, assurances,
  crédit, épargne, maison et travaux, vacances, garde d'enfants, beauté,
  sport, frais bancaires, dons ; revenus : remboursements, ventes, loyers
  perçus, retraite (liste dans `internal/budget/budget.go`) ; plafonds par catégorie (`budget_plafonds`, migration
  0021) ; payé par ; recherche ; vue de l'année.
- **Espace enfants** : mission pour plusieurs enfants ; tout valider ; étoiles
  données ou retirées avec un motif (`etoiles_bonus`, migration 0022), jamais
  sous zéro.
- **Suivi** : échéance modifiable et reportable par tous ; ligne du carnet
  corrigeable ; « ajouter aussi au budget » (`carnet.operation_id`, migration
  0026 : la dépense suit les corrections et part avec la ligne) ; litres d'un
  plein, coût pour 100 km et consommation.
- **Garanties** (nouveau module, migration 0027, ajouté aux familles
  existantes) : table `garanties` ; la fin de garantie est une échéance du
  suivi, tenue à jour à chaque enregistrement. Pas de fichier envoyé : on note
  où est la facture.
- **Contacts** : « Cité par », doublon signalé (même nom sans accents ou
  même numéro), fusion par un parent (champs vides complétés, liens repris).
- **Menus** : ingrédients d'une recette remplis par htmx, cases « déjà à la
  maison », reprise de la semaine, page Recettes.
- **Notes** : listes à cocher (« [ ] ») cochables par tous ceux qui voient la
  note ; une modification sur une version dépassée est refusée (409).
- **Index** des nouveaux liens (migration 0028).
- **Accessibilité** : erreurs en `role="alert"` et affichées 8 s, contour du
  champ d'ajout, boutons de 44 px, `prefers-reduced-motion`, noms des
  boutons de validation et des cases du calendrier.

Choix validés ensuite :
- **Montants cachés aux enfants** (le budget leur est fermé) : coûts du
  carnet, totaux, coût au km, budget et dépensé des projets, prix des
  garanties. Un enfant ne saisit pas de montant ; s'il corrige une ligne ou
  un projet, le montant noté par un parent est gardé.
- **Liste de courses des menus** : choisie quand la famille en a plusieurs,
  retenue par l'appareil (cookie `fc_pref_menus_liste`) ; sinon la première.
- **Icônes** : la carte de fidélité est un dessin SVG écrit dans la page
  (carte à tampons ; emoji de secours 🪪 dans les textes), via la fonction de
  gabarit `emoji`. Icône d'application : nid crème sur fond corail
  (`icone.svg`, PNG 180, 192, 512 dont « maskable »), badge de notification
  monochrome (`badge-96.png`).

### Correctif v0.5.1 : pages vides après un clic
Les liens d'un bloc qui se recharge lui-même (`hx-select="#maj"`) héritaient
de ce réglage : un clic (navigation hx-boost) ne gardait de la page suivante
que son bloc `#maj`, ou rien. Visible dès le premier clic sur une tuile de
l'accueil (v0.5.0), et sur certaines listes depuis la v0.4.4. Ces blocs ont
maintenant `hx-disinherit="hx-select hx-swap hx-target"` ; un test
(`web/web_test.go`) refuse un `hx-select` sans lui. (Jusqu'au 22/12/2026 :
`"*"`, qui coupait aussi `hx-boost`, donc les demandes de confirmation.)

## 15. Scan des cartes de fidélité, avatars (v0.6.0)
- **Type de code détecté** (`FormatAuto`) : EAN-13, UPC-A ou EAN-8 si les
  chiffres ont une clé juste, sinon Code 128, sinon QR code. Le choix manuel
  reste possible (replié). EAN-8 et UPC-A sont dessinés (UPC-A = EAN-13
  précédé d'un 0, lu pareil en caisse).
- **Scanner la carte** : sur Android, le navigateur lit le code en direct
  (`BarcodeDetector`) ; la caméra n'est permise que sur le formulaire des
  cartes (`Permissions-Policy: camera=(self)`, `camera=()` partout ailleurs).
  Sinon (iPhone), une photo réduite à 1 280 px (JPEG, sous la limite de
  1 Mio) est lue par le serveur (`fidelite.Lire`, sans bibliothèque :
  lignes horizontales et verticales, deux seuils, motifs EAN et Code 128,
  clé de contrôle, marges blanches, vote). Les QR codes ne sont lus que par
  le navigateur. La photo n'est jamais gardée ; image de plus de 16 Mpx
  refusée.
- **Avatars** : un emoji choisi dans une liste fermée (`appli.Avatars`)
  remplace l'initiale dans le rond de couleur du membre (colonne
  `membres.avatar`, migration 0029). Choisi dans Moi, ou par un parent dans
  Ma famille. Pas de photo (base légère).
- **Photos des tickets et factures** sur les lignes du carnet (parents
  seulement : elles montrent des prix). Gardées sur le disque, à côté de la
  base : `<données>/pieces/<famille>/<nom aléatoire>.jpg` ; la base n'a que
  le nom (table `pieces`, migration 0030). Réduites à 1 600 px et réécrites
  en JPEG qualité 80 (`internal/photo`, bibliothèque standard) : ~200 Kio
  par photo, informations cachées du téléphone (lieu GPS) retirées. Une
  photo décodée à la fois ; 24 Mpx au plus ; 10 par ligne, 5 000 par
  famille. Effacées avec leur ligne ou leur objet. Copiées par la
  sauvegarde automatique (`sauvegardes/pieces`, nouveaux fichiers
  seulement) et par `scripts/sauvegarde.sh`.
- **Reprise depuis Fuelio** (`internal/fuelio`, fiche du véhicule,
  parents) : sauvegarde complète `.fuelio` (ZIP), ZIP de synchro ou CSV.
  Les pleins (date, km, litres, prix, ville et notes) et les dépenses
  (titre ou catégorie ; modèles et recettes ignorés) vont au carnet, pas au
  budget. Miles et gallons convertis. Une ligne déjà présente n'est pas
  reprise deux fois. Le fichier (1 Gio au plus ; ~300 Mo pour quelques
  années de tickets) est écrit sur le disque le temps de la lecture, jamais
  gardé en mémoire, puis effacé ; une reprise à la fois, 30 min au plus.
  Format de la sauvegarde complète (vu sur une vraie, 11/2026) : un ZIP
  avec `vehicle-N-local.csv` (un par véhicule ; celui qui porte le nom du
  véhicule est repris) et `pictures.data`, lui-même un ZIP des photos
  (`<GUID>.png`). Un ZIP interne rangé sans compression est lu en place,
  sinon décompressé dans un fichier provisoire. Photos décodées par
  morceaux depuis le ZIP (`photo.PreparerFlux`), une à la fois.
  Rattachement : la partie `## Pictures` du CSV (`Filename`, `Type`,
  `target_id`) donne la ligne (guid ou UniqueId). Pleins et dépenses ont
  les mêmes UniqueId (1, 2…) : le type tranche. Ses valeurs n'étant pas
  publiées, elles sont déduites des photos sans ambiguïté (un seul type par
  sorte de ligne, à 4 contre 1 au moins) ; les autres (trajets…) et les
  cas douteux sont laissés de côté et comptés dans le bilan. Sans
  `## Pictures` : nom du fichier (identifiant, sinon date).

## 16. Notes : listes et photos (v0.7.0)
- **Listes** : bouton « ☑️ Liste » (note qui commence par une case). Dans le
  texte, Entrée au bout d'une case (ou d'une puce « - ») en commence une
  autre ; Entrée sur une case vide termine la liste (app.js). Une case vide
  n'est pas gardée. Sur la note : « Ajouter un élément » (tous ceux qui
  voient la note, comme pour cocher) et « Retirer les éléments cochés »
  (ceux qui peuvent la modifier). Le texte reste la seule source (lignes
  « [ ] » / « [x] ») : rien ne change dans la base. Écriture refusée si la
  note a changé entre-temps (pas d'écrasement). Les cartes de la liste
  dessinent les cases (☐ / ☑).
- **Photos dans une note** : ajoutées et retirées par ceux qui peuvent
  modifier la note, vues par ceux qui la voient (note privée : son auteur
  seul). Même traitement que les tickets du carnet (`photo.Preparer`,
  1 600 px, JPEG sans lieu GPS) et même dossier (`pieces/<famille>/`, copié
  par les sauvegardes) ; table `photos_notes` (migration 0031). 20 par
  note, 5 000 par famille. Effacées avec la note, et avec les notes
  privées d'un membre retiré. Rangement commun : `photo.Ranger`,
  `photo.Chemin`, `photo.Effacer`.

## 17. Véhicules : pleins à part, chiffres et graphiques (v0.7.0)
- **Deux onglets** sur la fiche d'un véhicule (`?onglet=pleins`) :
  « 🔧 Entretien » (échéances, carnet sans les pleins) et « ⛽ Pleins ».
  Un plein = une ligne du carnet avec des litres (rien ne change dans la
  base). Ajouter, corriger ou supprimer un plein ramène sur son onglet.
- **Onglet Pleins** : chiffres (consommation, prix moyen du litre,
  carburant acheté, dépensé en carburant, coût tout compris au km), 4
  graphiques, formulaire « Ajouter un plein » (complet ou partiel, litres
  obligatoires), liste des pleins par pages de 100 (« Voir les pleins plus
  anciens » ajoute la page suivante par htmx, `GET /suivi/{module}/{objet}/pleins?depuis=N`),
  ticket dans « Corriger ».
  Période : 12 mois (mois en cours compris) ou « Tout » (`&periode=tout`).
- **Graphiques** : SVG écrit par le serveur (`internal/graphique`, ~200
  lignes, bibliothèque standard), couleurs par classes CSS (thème clair et
  sombre, CSP inchangée) ; bulle au survol par `<title>`.
  - consommation à chaque plein complet (litres depuis le plein complet
    d'avant, partiels compris ; valeurs hors 1-60 L/100 écartées : plein
    oublié) ; moyenne en pointillé ;
  - prix du litre ; moyenne en pointillé ;
  - dépenses par mois, carburant et entretien empilés ;
  - kilomètres par mois (d'un relevé au suivant, voir « Revue des bugs,
    deuxième tour (29/12/2026) »).
  Au-delà de 36 mois (« Tout »), les barres passent par année.
- **Véhicules réservés aux parents** (`Parents: true` au Catalogue, comme
  Budget et Abonnements) : ni tuile, ni recherche, ni échéances dans « À
  venir », ni rappels, ni mention sur la fiche d'un contact pour un enfant.
  Contrôle central : `Contexte.Voit(module)` (activé et permis à ce
  membre), appliqué par `App.Route` à toutes les pages d'un module réservé
  et par les routes communes du suivi (`/suivi/...`).

## 18. Scan du ticket de carburant (v0.7.0)
- **Bouton « 📷 Scanner le ticket »** dans « Ajouter un plein » (parents) :
  photo (appareil du téléphone), lecture du texte **dans le téléphone**
  par Tesseract.js 7 (Apache-2.0, WebAssembly, modèle français
  « best_int »). Rien ne part chez un tiers ; le serveur ne fait pas
  l'OCR.
- **Fichiers** : `web/ocr/v7/` (~1,8 Mo compressés : moteur SIMD seul,
  modèle 0,7 Mo), gardés en .gz dans le binaire et servis par
  `GET /ocr/v7/…` (Content-Encoding gzip, cache « immutable ») ; lus à la
  demande, jamais chargés en mémoire au démarrage. Téléchargés au premier
  scan seulement. Navigateur sans SIMD WebAssembly (téléphones d'avant
  2021 environ) : « Lecture impossible », on remplit à la main.
- **CSP** : `'wasm-unsafe-eval'` ajouté seulement aux réponses de
  `/ocr/v7/` (le lecteur tourne dans un worker, qui suit la politique de
  sa propre réponse). Le reste du site garde la politique stricte.
- **Lecture** : photo en largeur → essai d'un quart de tour d'abord (puis
  l'autre sens, puis droite) ; image à 1 600 px ; si la date ou un nombre
  manque, seconde lecture à 2 400 px, et les deux textes sont analysés
  ensemble. Pas de retouche de contraste (elle abîme les tickets
  thermiques à points). Essai sur un vrai ticket : ~5 s, tout est lu.
- **Zone du ticket** (v0.9.28) : un fond coloré et texturé (tissu vert)
  rendait toute la photo illisible. Avant la lecture, le téléphone garde
  seulement les colonnes puis les lignes faites surtout de pixels gris
  (papier blanc, encre noire), avec un léger retrait des bords. Fond gris
  ou blanc : toute la photo est lue, comme avant.
- **Seconde lecture** aussi quand le carburant manque, en mode « une
  colonne de texte de tailles variées » (mode 4 de Tesseract) : la ligne en
  gros caractères (« SP98 EXC ») sautée par la première est alors lue.
- **Station** : mots d'au moins 2 lettres (un logo mal lu donnait « Tot R »).
- **Analyse** en Go (`suivi.LireTicket`, testée sur le texte réellement
  lu) : POST `/suivi/ticket` (JSON). Les trois nombres qui vont ensemble
  (litres × prix au litre = prix payé, au centime près) ; les mots de la
  ligne et de la ligne d'avant départagent (« Quantité », « Prix unit. »,
  « Montant ») ; lignes de TVA et en francs écartées ; deux sur trois : le
  troisième se calcule. Date : la première valide, ni future ni de plus
  d'un an. Carburant (SP95, SP98 même lu « SPsB », E10, E85, gazole…) :
  champ « Carburant » ; station (première ligne faite de mots) : note.
- Les champs remplis sont **surlignés** ; le kilométrage reste à taper.
  La **photo** (réduite à 1 200 px par le téléphone) part avec le plein
  (champ caché, base64, 900 Kio au plus) et lui est jointe ; si elle
  n'a pas pu l'être, le plein est gardé et on le dit.
- **Type de carburant** d'un plein (colonne `carnet.carburant`, migration
  0032) : SP95-E10, SP95, SP98, Gazole, E85, GPL, ou non précisé. Proposé
  d'après le dernier plein ; affiché dans la liste ; rempli par le scan ;
  ignoré pour une ligne d'entretien ou une valeur hors liste. La reprise
  Fuelio ne le remplit pas (codes de carburant de Fuelio non publiés).

## 19. Budget perso, compte commun ; abonnements et projets privés (v0.7.0)
- **Deux budgets** (choix de l'utilisateur) : le compte commun (tous les
  parents, comme avant) et un budget perso par parent, **privé** (lui
  seul le voit, comme une note privée). Seulement dépenses et revenus (pas
  de solde bancaire). Colonne `perso_de` (0 : commun ; sinon le membre) sur
  `operations`, `recurrences`, `budget_plafonds` (clé refaite) et
  `projets` (migration 0033). Les données d'avant restent au commun.
- **Choix du budget** : onglets « 👨‍👩‍👧 Compte commun | 🔒 Mon budget » ;
  `?compte=commun|perso` dans les adresses et les formulaires, retenu par
  un cookie (`fc_compte`). Chaque budget a ses opérations, ses opérations
  qui reviennent, ses plafonds, son année, sa recherche. Une opération ou
  une récurrence d'un autre budget perso : 404. La recherche globale et
  le résumé de l'accueil comptent le commun et le perso du membre.
- **Virements** perso → commun (`POST /budget/virement`) : deux opérations
  liées (`virement_id`) : une dépense « Virement vers le commun » (perso),
  un revenu « Virement de Marie » (commun), catégories `virement` et
  `virement-recu` jamais proposées dans les formulaires. Une fois ou qui
  revient (récurrence `virement = 1` : chaque occurrence écrit les deux
  moitiés). Modifier une moitié : l'autre suit (montant, date) ; supprimer
  : les deux partent. Côté commun, les virements à venir sont prévus.
- **Carnet** (véhicules, animaux, prestataires, projets) : « Ajouter aussi
  au budget » devient un choix : Non (par défaut) / Compte commun / Mon
  budget perso.
- **Abonnement privé** (case « Privé ») : sa récurrence est dans le budget
  perso ; vu par son propriétaire seul (liste, fiche, rappels). Passé en
  privé ou rendu au commun : ses prélèvements déjà écrits suivent.
- **Projet privé** (case « Privé », à la création ; peut être partagé
  ensuite, pas l'inverse : les projets n'ont pas d'auteur noté) : vu par
  son créateur seul (liste, fiche, étapes, carnet, photos, recherche,
  rappels) ; son carnet propose d'abord le budget perso. Contrôle commun
  au carnet : `suivi.Objet.Voit`.
- **Rappels privés** : `Echeance.Pour` (membre). « À venir », l'agenda et
  la notification du matin ne les montrent qu'à lui ; il reçoit alors sa
  propre notification (avec les rappels communs), les autres la commune.
- **Départ d'un membre** : son budget perso (opérations, récurrences,
  plafonds), ses abonnements privés et ses projets privés (carnet et
  photos compris) sont effacés ; les virements reçus au commun restent.
  Crochet `App.AjouterDepart` pour les modules.
- **Export** : le budget perso, les abonnements et les projets privés des
  autres membres n'y sont pas.

## 20. Fiche véhicule repensée, photos dans le texte des notes (v0.8.0)
- **Haut de la fiche d'un véhicule** : résumé (compteur, modifiable d'un
  toucher ; prochaine échéance ; dépensé dans l'année ; coût tout compris
  au km) et deux boutons, « ⛽ Ajouter un plein » et « 🔧 Entretien », qui
  ouvrent une fenêtre (`<dialog>`) par-dessus la fiche, quel que soit
  l'onglet.
- **Fenêtre « Nouveau plein »** : scan du ticket en premier ; grands champs
  litres et prix ; prix au litre calculé ; compteur comparé au dernier
  relevé (alerte si plus petit, ou plus de 3 000 km d'écart) ; carburant
  et plein complet/partiel en boutons ; stations proposées en un toucher
  (les 4 plus fréquentes des 30 derniers pleins, notes de 40 caractères
  au plus) ; date du jour ; budget au choix.
- **Raccourci** `GET /vehicules/plein` (page « Ajouter », appui long sur
  l'icône de l'appli : `shortcuts` du manifeste) : fiche du véhicule du
  dernier plein (ou le premier), fenêtre ouverte (`?ajout=plein`, retiré
  de l'adresse ensuite) ; les autres véhicules en lien dans la fenêtre.
- **Trois onglets** : Entretien, Pleins (liste compacte : une ligne par
  plein avec sa consommation ; touchée, elle s'ouvre : ticket, corriger,
  supprimer), Chiffres (`?onglet=chiffres`).
- **Périodes des chiffres** (`&periode=`) : `3m`, `6m`, 12 mois (vide),
  une année (`2025` : du 1er janvier au 31 décembre, ou à aujourd'hui),
  `tout`, `dates` (`&du=&au=`, remises dans l'ordre, pas après
  aujourd'hui). Comparaison avec la période d'avant (carburant, dépensé),
  seulement si le carnet la couvre en entier.
- **Fuelio** : `Full = 2` (partiel dont Fuelio estime le niveau) repris
  comme partiel ; un plein déjà repris sous l'autre libellé est corrigé,
  pas doublé. Le message de fin dit ce qui n'a pas été repris (aucune
  dépense dans la sauvegarde, dates illisibles, modèles, recettes) ; dates
  aussi en JJ/MM/AAAA et JJ.MM.AAAA.
- **Litres au centilitre** à l'affichage (8,51) : « Corriger » n'arrondit
  plus.
- **Photos dans le texte d'une note** : une ligne `[photo N]` (N : photo de
  cette note) montre la photo à cet endroit. Un éditeur (app.js,
  `contenteditable`) montre la photo pendant la saisie et écrit le texte
  dans le textarea caché (sans JavaScript : le textarea tel quel).
  « 📷 Photo ici » envoie la photo (`POST /notes/{id}/photos?place=1` →
  `{"id":N}`) et la pose au curseur ; « ☑️ Case » ; Entrée continue une
  liste ; une image collée devient une photo. Sur une note neuve, la note
  est d'abord enregistrée. Une photo retirée du texte retourne en bas de
  la note (rien n'est effacé sans son ✕) ; « ⤴️ Dans le texte » la replace.
  À l'enregistrement, les repères d'une photo d'une autre note sont
  retirés. Une note avec des cases se lit en entier (texte, photos,
  cases à cocher). Carte de la liste : 📷 à la place du repère.

## 21. Éditeur de texte riche, graphiques interactifs (v0.9.0)
- **Format** (`internal/riche`) : le texte reste du texte, une ligne par
  ligne, avec des signes proches de Markdown : `# / ## / ###` titres,
  `> ` citation, `- ` puce, `1. ` numéro, `[ ] / [x]` case, `---`
  séparation, `[photo N]` photo (notes seulement), `**gras**`,
  `_italique_`, `++souligné++`, `~~barré~~`, `` `code` ``,
  `[texte](https://…)` et adresses http(s) cliquables ; `\` garde un
  signe tel quel. Rendu par le serveur, tout le texte échappé ; liens
  http(s) et mailto seulement (`target=_blank`, `noopener`). Hors des
  notes : cases figées, repères de photo laissés en texte.
- **Éditeur** (app.js, `contenteditable`, sans bibliothèque) : le contenu
  mis en forme vient du serveur (`<template data-editeur-contenu>`) ; à
  chaque frappe, le texte simple est réécrit dans le textarea caché (sans
  JavaScript : le textarea tel quel). Barre d'outils fixe (sous l'en-tête) :
  annuler, refaire, gras, italique, souligné, barré, code, case, puces,
  numéros, titres, citation, lien, photo (notes), séparation. Cases
  dessinées en CSS (rien de figé dans le texte : tout se sélectionne et
  s'efface), cochées d'un toucher à gauche. Lien touché : « Ouvrir le
  lien ».
- **Coller** : une image (capture, « Copier l'image ») est réduite, envoyée
  et posée au curseur (notes) ; un texte copié d'une page garde gras,
  italique, titres, listes, citations et liens (le reste est retiré :
  balises, styles, scripts) ; glisser une image marche aussi.
- **Partout où il y a un texte long** : notes ; description d'un projet ;
  note d'un événement ; notes d'une carte de fidélité, d'un contact (et
  idées de cadeaux), d'un animal, d'une garantie, d'un véhicule, d'un
  abonnement. Pas pour les ingrédients ni l'adresse (lus ligne à ligne).
  vCard : notes sans les signes.
- **Graphiques interactifs** : chaque point et chaque barre porte sa date
  et sa valeur (`data-info`) ; un toucher (ou la souris, ou le doigt qui
  glisse) montre un repère, le point choisi et une bulle. La courbe se
  trace et les barres montent à l'affichage (sauf « réduire les
  animations »). Période des chiffres changée sans recharger la page
  (htmx, l'adresse suit).

## 22. Listes (v0.9.3)
- (v0.9.6 : onglet « ☑️ Listes » et bouton « ＋ Liste » retirés, remplacés
  par les catégories, § 24. Les cases restent dans toutes les notes.)
- Avancement « 2/5 faits » et barre (classes `p0` à `p100` : pas de style
  écrit dans la page).
- Cochés en bas (réglage de la note, migration 0034 `cochees_en_bas`, oui
  par défaut) : à l'affichage seulement, dans chaque suite de cases ; le
  texte ne bouge pas (décocher remet l'élément à sa place).
- « ✏️ Ranger » (ceux qui peuvent modifier la note) : chaque élément devient
  un champ (✓, ↑, ↓, ✕) ; chaque action envoie la ligne telle qu'elle était
  (`avant`) : si la note a changé entre-temps, rien n'est touché. Un
  élément modifié est enregistré en texte simple (signes gardés tels quels).
  Adresses `POST /notes/elements/{id}/{ligne}[/monter|/descendre|/supprimer]`,
  `GET /notes/liste/{id}?ranger=1` (pas `/notes/{id}/…` : conflit avec
  `/notes/photos/{id}`).
- Rappel d'une note (`rappel_le`, `rappel_envoye`) : date et heure (fuseau
  de la famille, 2 ans au plus) ; une tâche de chaque minute
  (`App.AjouterMinute`) envoie la notification une seule fois, même aux
  membres qui ont l'appli ouverte (`App.Rappeler`) ; note privée : son
  auteur seul. Montré sur la carte (⏰ 28/11 18:00).

## 23. Anciens véhicules, import Fuelio de tous les véhicules (v0.9.3)
- **Ancien véhicule** (migration 0035, `vehicules.vendu_le`, date ; vide :
  toujours là) : case « Je ne l'ai plus » et date dans le formulaire.
  Historique complet gardé (pleins, entretien, chiffres). Liste : partie
  « 🏁 Anciens véhicules » en bas, grisée, sans alerte. Fiche : bandeau.
  Plus de rappels ni d'échéances dans « À venir », le calendrier et la
  notification du matin (`NomsVehicules` ne renvoie que les véhicules
  encore là : les échéances des autres sont écartées) ; pas proposé dans
  « Ajouter un plein » (raccourci, autres véhicules) ; pas compté sur
  l'accueil.
- **Import de tous les véhicules** (`POST /vehicules/fuelio`, parents,
  depuis la liste) : chaque véhicule de la sauvegarde va dans celui du
  même nom (accents et majuscules à part), créé s'il manque avec
  l'immatriculation, la marque, le modèle et l'année de Fuelio. Un véhicule
  créé dont le dernier plein a plus d'un an est rangé dans les anciens,
  depuis la date de ce plein. Même reprise que sur une fiche (sans
  doublon, photos, compteur) ; bilan par véhicule.

## 24. Catégories de notes (v0.9.6)
- Table `categories_notes` (migration 0036 : nom, emoji) ; `notes.categorie_id`
  (une seule catégorie par note, vide permis ; catégorie supprimée : ses
  notes restent, sans catégorie). Aucune au départ ; 50 au plus par famille.
- Tout le monde (enfants compris) crée, renomme et supprime les catégories :
  page `/notes/categories` (« ⚙️ Catégories »).
- Emoji choisi dans une grille de 48 (`emojisCategories`, ouverte par le
  bouton du champ, app.js) ; « Autre » pour en écrire un, « Aucun ». Sur
  une catégorie existante, enregistré dès le choix.
- Même grille (gabarits communs `champ-emoji` et `grille-emojis`) pour les
  projets, les abonnements et les récompenses des enfants : 24 emojis
  proposés chacun, « Autre » permis. Lecture commune `appli.LireEmoji`
  (8 caractères au plus, ni lettre, ni chiffre, ni signe ASCII).
- Filtres de la liste : Toutes, chaque catégorie (avec son nombre de notes),
  Sans catégorie, 🔒 Privées. Filtre « Partagées » retiré.
  Adresse : `/notes?cat=ID` ou `/notes?cat=sans`.
- Formulaire de note : choix de la catégorie (préchoisie depuis le filtre) ;
  une catégorie d'une autre famille compte comme « aucune ».
- Carte : étiquette de la catégorie. Export JSON : `notes_categories`.

## 25. Notes « parents seulement » (v0.9.8)
- Migration 0037 : `notes.parents` et `categories_notes.parents` (0/1).
- Une note est cachée aux enfants si elle est « parents seulement » ou si
  sa catégorie l'est ; son auteur la voit toujours (même un enfant). Une
  note privée reste vue par son seul auteur.
- Seul un parent coche « 👥 Parents seulement » (note ou catégorie ; sur la
  page Catégories : pastille « 👥 Parents seulement / 👪 Toute la famille »).
  Un enfant ne voit pas ces catégories, ne peut ni s'en servir, ni les
  renommer, ni les supprimer ; sa note rangée là par un parent y reste.
- Partout : liste, recherche, compte de l'accueil, adresse d'une note ou
  d'une photo (`Module.visible`), annonce « X a écrit la note » et rappel
  (parents et auteur seulement), nombre de notes par catégorie.

## 26. Tâches : rappel et catégories (v0.9.9)
- Migration 0038 : `categories_taches` (comme celles des notes, à part ;
  gérées par tous, grille d'emojis), `taches.categorie_id`, `taches.rappel`
  (« HH:MM », heure de la famille), `taches.date_rappel` (tâche « une
  fois »), `taches_rappels` (un rappel par tâche et par jour au plus).
- Liste : second filtre « catégories » (`?cat=ID` ou `sans`), gardé avec
  celui des membres ; étiquette et « ⏰ 18:00 » sur chaque tâche.
- Rappel (tâche de chaque minute, `envoyerRappels`) : chaque jour où la
  tâche revient, si elle n'est pas faite ; semaine, quinzaine, mois : le
  premier jour de la période ; « une fois » : le jour choisi, sinon chaque
  jour jusqu'à ce qu'elle soit faite. Envoyé à celui qui doit la faire
  (membre choisi, ou celui dont c'est le tour ; tout le monde sinon).
  Rattrapé si le serveur revient moins de 15 min après l'heure ; rien pour
  une tâche créée après l'heure. Traces gardées 60 jours.
- Export JSON : `taches_categories`.
- Agenda : tâches « une fois » à la date du rappel ; semaine, quinzaine,
  mois avec rappel : le jour où il part ; « · ⏰ 18:00 » après le titre.
  Rappels des notes à leur jour (« ⏰ 18:00 🔒 Cadeaux » ; 👥 parents
  seulement), seulement ceux que le membre voit ; une note privée compte
  pour « Les miennes ».
- Notes : filtre « Voir : Toutes · 👪 Partagées · 🔒 Privées » (`voir`),
  gardé avec la catégorie (`cat`).

## 27. Tâches privées et « parents seulement » ; filtre « Vues des enfants » (v0.9.10)
- Migration 0039 : `taches.privee`, `taches.parents`,
  `categories_taches.parents`.
- Tâche privée : vue par son créateur seul ; elle lui revient (membre
  choisi forcé, pas de tour) ; seul lui change ce réglage.
- « Parents seulement » (la tâche, ou sa catégorie ; choisi par un parent) :
  cachée aux enfants, sauf à celui qui l'a créée et à ceux qui doivent la
  faire (membre choisi, tour). Un enfant ne voit pas ces catégories et
  ne peut ni s'en servir, ni les changer ; sa tâche rangée là par un parent
  y reste.
- Partout : liste, accueil, agenda, recherche, historique « Qui a fait
  quoi », adresse d'une tâche (`Module.visible`), annonces (privée : rien ;
  cachée : parents et concernés), rappels (privée : son créateur ; « tout
  le monde » cachée : les parents). Export : sans les tâches privées des
  autres. Membre retiré : ses tâches privées sont retirées.
- Filtre « Voir : Toutes · 👪 Partagées · 🔒 Privées · 🧒 Vues des enfants »
  (le dernier pour les parents) dans les tâches (`voir`) et les notes ;
  « Vues des enfants » : ce qu'au moins un enfant voit.

## 28. Pièces jointes (documents) (v0.9.10)
- Migration 0040 : table `pieces_jointes` (module, objet, nom d'origine,
  type, taille, fichier). Fichiers sur le disque, à côté des photos :
  `<données>/pieces/<famille>/<nom aléatoire>.<ext>`.
- Où : notes (page de la note ; 📎 N sur la carte), tâches (formulaire ;
  liens sous la tâche dans la liste), projets (fiche), lignes d'entretien
  du carnet (parents seulement, comme les photos de tickets).
- Types (choisis par le serveur d'après l'extension, début du fichier
  vérifié) : PDF, JPEG, PNG, GIF, WebP, HEIC, Word, Excel, PowerPoint,
  LibreOffice, RTF, texte, CSV, ZIP. Refusés : pages web, programmes.
  10 Mo par fichier, 20 par objet, 2 Go par famille.
- Droits (`App.AjouterJoints`, par module) : voir = voir l'objet ; ajouter
  et retirer = pouvoir le modifier (projets : ceux qui le voient ; carnet :
  parents).
- Code commun `internal/appli/joints.go` : `POST /joints/{module}/{objet}`
  (lu en flux, plusieurs fichiers, envoyé dès le choix), `GET
  /joints/{id}/{nom}` (PDF et images ouverts, le reste téléchargé ;
  `nosniff`, pas de cache), `POST /joints/{id}/supprimer`. Ménage chaque
  heure des pièces dont l'objet n'existe plus. Export : métadonnées, sans
  celles des notes, tâches et projets privés des autres.

## 29. Tâche « Pour qui ? : Parents » (v0.9.11)
- Migration 0041 : `taches.pour_parents`. Choix « 👥 Parents » dans « Pour
  qui ? » : l'un ou l'autre des parents la fait.
- Montrée « Parents » (avatar 👥) ; dans le filtre d'un parent, pas dans
  celui d'un enfant ; annonce et rappel aux parents ; compte dans le
  badge « à moi » de chaque parent. Une tâche privée ne peut pas l'être.
- Description facultative d'une tâche (migration 0042, `taches.description`,
  2 000 caractères, éditeur riche) : dans la liste, sa première ligne
  (« 📝 … », coupée) ; touchée, le texte entier (« ▴ Réduire ») ; trouvée par
  la recherche.
- Rappels des tâches et des notes : l'année est écrite quand ce n'est pas
  l'année en cours (`appli.DateCourte` : « 14/01/2027 »).
- Filtre « Voir » (tâches et notes) : le nombre de chaque choix, avec les
  autres filtres (personne, catégorie, recherche).

## 30. Cartes de fidélité aux couleurs de l'enseigne (v0.9.12)
- Une liste d'environ 70 enseignes (`internal/fidelite/enseignes.go` :
  supermarchés, bricolage, sport, beauté, mode, carburant, restauration…)
  avec deux couleurs chacune. Pas de logo (marques protégées), rien ne
  part sur Internet.
- Le nom de la carte est comparé en mots entiers, sans accent ni casse
  (« Carte Carrefour Market », « Super U », « E.Leclerc » ; pas
  « Boulangerie » pour « Boulanger »).
- Migration 0043 : `cartes.couleur_enseigne` (1 par défaut : aussi pour
  les cartes déjà là) ; décoché dans le formulaire, la couleur choisie.
- Couleurs en classes (`/fidelite/enseignes.css`, faite par le serveur ;
  pas de style dans la page) ; carte et en-tête de caisse : couleur de
  l'enseigne et bande en biais de la seconde ; texte blanc ou noir selon
  la clarté.
- Tâche « une fois » datée (date du rappel) plus tard : pas « du jour »
  (accueil, compte de la tuile) ; dans « Les autres jours » de la plus
  proche à la plus lointaine, déjà cochable ; « du jour » à sa date (et
  après, tant qu'elle n'est pas faite).

## 31. Cartes de fidélité : QR code, PDF417 et Aztec (v0.9.14)
- Scan : la caméra filme et le code est lu en direct, par le lecteur du
  navigateur (BarcodeDetector, Android) ou sinon (iPhone) par zxing-wasm
  3.1.9 (MIT ; zxing-cpp, Apache-2.0) dans un worker
  (`web/ocr/zxing319/lecteur.js`, ~420 Ko compressés, servis comme le
  lecteur de tickets, téléchargés au premier scan). Photo (caméra refusée) :
  zxing-wasm, puis le serveur (EAN, Code 128). Rien ne sort du téléphone.
- Lus : QR code, PDF417, Aztec, Data Matrix, EAN-13/8, UPC-A/E, Code 128,
  39, 93, ITF, Codabar (les formats d'Apple Wallet : QR, PDF417, Aztec,
  Code 128).
- Dessinés en caisse : formats « PDF417 » (rangées étirées, ~3 fois plus
  large que haut) et « Aztec » (boombuler/barcode), en plus des autres.
- Essai : les deux cartes Wallet de l'utilisateur (QR code, PDF417 Starbucks)
  lues depuis une capture d'écran, et chaque code dessiné relu à l'identique.


## Revue de tous les modules (26/11/2026)

- Carnet : la dépense envoyée au budget perso d'un parent ne suit la ligne
  (correction, suppression) que pour ce parent ; coût vidé : elle quitte
  le budget.
- Sécurité : inviter un parent et réinitialiser la sécurité d'un autre
  membre redemandent le mot de passe ; sa propre sécurité se règle sur la
  page Sécurité ; les invitations d'un membre retiré sont supprimées.
- Caméra permise à l'appli (`Permissions-Policy: camera=(self)`) sur toutes
  les pages : avec hx-boost, la politique reste celle de la première page.
- Sauvegardes : les photos effacées de l'appli quittent
  `sauvegardes/pieces` pour `sauvegardes/pieces-effacees/AAAA-MM-JJ`,
  effacé après `FC_SAUVEGARDE_GARDER` jours.
- Liens de téléchargement (vCard, export) : `download hx-boost="false"`.

## Affichage (26/11/2026, maquettes 1 à 6)

- Budget : sur grand écran (≥ 900 px), reste à vivre et courbe côte à côte
  (`.budget-grille`), courbe de 260 px de haut au plus. Mois sans
  opération : ni courbe ni filtre, un seul message.
- Accueil : « Mon accueil »
  (`/moi/accueil`, colonne `membres.accueil`, migration 0046 :
  « agenda,courses,-animaux », « - » masqué) : ordre des tuiles et tuiles
  masquées, pour chaque membre. Un module nouveau se met à la fin.
- Ajouter : rangé en 4 groupes (Au quotidien, Argent, Famille, Maison et
  véhicules), 3 cases par ligne sur téléphone, 6 sur grand écran.
- Agenda : un jour sans rien tient sur une ligne (« rien de prévu ») ; sur
  grand écran (≥ 1000 px), la semaine en 7 colonnes.
- Moi : chaque partie est repliée avec un résumé (thème choisi, barre du
  bas, notifications activées).

## Cartes : autres formats de code (26/11/2026)

- En plus d'EAN-13, UPC-A, EAN-8, Code 128, QR, PDF417 et Aztec : Code 39,
  Code 93, Codabar, ITF (2 parmi 5 entrelacé) et Data Matrix. Ils sont lus
  au scan (BarcodeDetector ou zxing-wasm, qui les lisait déjà) et redessinés
  dans le même format (boombuler/barcode, déjà là : rien de plus dans le
  binaire). Aller-retour dessin → lecture vérifié pour chacun.
- Code 93 : avec ses deux caractères de contrôle (obligatoires). Codabar : le
  numéro est gardé sans ses lettres de début et de fin (A à D), remises au
  dessin. UPC-E reste lu en « détecté tout seul » (pas de dessin UPC-E).

## Retirés à l'usage (26/11/2026)

- Les pastilles « Pas encore utilisés » (un module qui ne sert pas se masque
  dans « Mon accueil ») et la barre de gauche sur grand écran (retour de la
  pilule flottante en bas).
- Thème : « Automatique » (le réglage de l'appareil, téléphone ou
  ordinateur) au lieu de « Comme le téléphone ».

## Budget : suivi par mois (26/11/2026)

Le budget n'est plus une gestion par enveloppes mais un suivi : ce qui
rentre et ce qui sera prélevé chaque mois, d'après les opérations qui
reviennent.

- Page du mois : « Disponible ce mois-ci » = revenus − prélèvements −
  dépenses du quotidien. Prélèvement : une dépense d'une opération qui
  revient (déjà faite ✓, ou à venir, ou ⏳ à confirmer) ; dépense du
  quotidien : toute autre dépense (regroupées par catégorie). Jauge SVG à
  trois couleurs (déjà prélevé, à prélever, quotidien). Mois futur :
  « Prévu pour ce mois » ; mois passé : « Il est resté ». Toutes les
  opérations du mois restent en bas, repliées, avec le filtre par
  catégorie. Ce chiffre remplace le « reste à vivre » (tuile de l'accueil :
  « Disponible … »).
- « Les prochains mois » (`/budget/prochains`) : le mois en cours et les
  11 suivants, revenus, prélèvements, reste, et ce qui change (« +
  Assurance habitation » : présent au plus 6 mois sur 12 ; « pas de
  cantine » : habituel, absent ce mois-là). Un mois touché ouvre sa page.
  Grand écran : barres (SVG) et tableau, avec le total sur 12 mois.
- Onglets du budget (partiel `vues-budget`) : Le mois, Les prochains mois,
  L'année (le passé), Chercher.
- Plafonds retirés (page, alertes, jauges). La table `budget_plafonds` reste
  (aucune donnée effacée) mais ne sert plus.

## Notifications : toucher ouvre l'objet (26/11/2026)

- `App.PublierLien(c, module, texte, url, pour)` : la notification ouvre
  `url` (la note, le jour de l'événement, le projet) ; sinon la page du
  module. Notes, agenda et projets l'utilisent ; les rappels le faisaient
  déjà.
- iPhone : l'appli fermée s'ouvre souvent sur sa page de départ. Le service
  worker garde la cible (cache `familycocon-pages`, adresse
  `/__cible-notification`, jamais demandée au serveur) ; app.js la lit au
  chargement (une seule fois, moins d'une minute) et y va.

## Véhicules : dépenses au budget (26/11/2026)
- Réglage par véhicule (migration 0048 : `vehicules.budget` = '', 'commun'
  ou 'perso', et `budget_perso_de`) : « 💶 Dépenses au budget (pleins,
  entretiens) » dans le formulaire du véhicule, et « 💶 Pleins et dépenses
  au budget » au-dessus de la reprise Fuelio (fiche et liste). Parents
  seulement, module Budget activé.
- **Rétroactif** (`suivi.RangerBudget`) : quand le réglage change, toutes
  les lignes du carnet avec un coût (déjà notées ou reprises de Fuelio)
  vont dans ce budget ; celles déjà au budget changent de budget ;
  « Non » retire du budget les dépenses du véhicule (le carnet garde les
  lignes et leur coût). Jamais en double (lien `carnet.operation_id`).
- La reprise Fuelio envoie le choix (`?budget=`, app.js) : il devient le
  réglage du véhicule ; « Selon le réglage de chaque véhicule » (liste) ou
  un choix inchangé ajoute seulement les lignes qui manquent.
- Le budget perso d'un autre parent n'est jamais touché : il voit
  « 🔒 Budget perso de Marie », et le garder ne change rien.
- Les formulaires d'ajout (plein, entretien, échéance faite) sont
  pré-réglés sur le budget du véhicule (`Objet.Budget`, `Bloc.BudgetDefaut`).
- La fiche montre « 💶 Dépenses au budget : Compte commun » (parents).

## Budget, l'année : graphique en SVG (26/11/2026)
- « Mois par mois » : les barres `<progress>` ne s'affichaient pas sur
  iPhone ; remplacées par un graphique dessiné par le serveur
  (`graphique.BarresCote` : revenus et dépenses côte à côte, chaque mois,
  bulle au toucher). Sous le graphique, seuls les mois avec des opérations
  (lien vers le mois).
- Les mois à venir comptent le **prévu** (opérations qui reviennent pas
  encore passées, `Prevues`) : une année future n'est plus vide. Barres
  du prévu plus claires (`Barre.Prevus`, classes g-p0, g-p1) ; « Reste
  prévu sur l'année » et « Encore à venir : +… de revenus et −… de dépenses » (ou « Rien n'est encore passé » quand tout est prévu) ; mois marqués
  « prévu » ou « en partie prévu » ; catégories prévu compris.

## Budget : revue du 26/11/2026 (8 corrections)
- Opération qui revient **terminée** : enregistrer sa fiche sans date garde
  sa fin et sa fréquence (vider « Jusqu'au » ou changer la fréquence la
  relançait et écrivait d'un coup les fois manquées) ; pour la relancer,
  une date. Abonnement résilié : la fréquence ne change plus non plus.
- « Arrêter » / « Résilier » une opération déjà terminée : sa fin ne
  bouge pas (`ArreterRecurrence` ne repousse jamais une fin passée).
- Véhicule : le carnet n'est rangé dans le budget que quand le réglage
  **change** ; la reprise Fuelio n'ajoute que les lignes qu'elle vient
  d'écrire (`RangerBudget(..., seules)`). Une dépense retirée à la main du
  budget n'y revient plus.
- Coût ajouté après coup à une ligne du carnet : va au budget si le
  véhicule est réglé pour.
- Un enfant qui corrige la date ou le libellé d'une ligne fait suivre la
  dépense du compte commun (jamais celle d'un budget perso, jamais le coût).
- « Mon budget perso » ne prend que les dépenses ajoutées par ce parent :
  celles d'un autre restent au compte commun.
- L'année : « prévu » seulement si tout le mois est prévu (sinon « en
  partie prévu »).
- Fréquences « certains mois » : date calculée directement (plus mois par
  mois) ; le prévu saute aux fois de la période ; années affichables de
  1970 à dans 30 ans (`anPermis`, aussi pour `?mois=`).

## Budget : catégorie d'après le libellé, recherche, prochains mois (26/11/2026)
- **Catégorie d'après le libellé** (nouvelle opération) : la liste des
  libellés déjà tapés (`LibellesRecents`, 100 derniers) porte la catégorie
  de la dernière fois (`data-cat`) ; app.js la coche quand le libellé tapé
  est le même (majuscules et accents à part) et l'écrit sous le champ
  (« 🚗 Transport : comme la dernière fois »), tant qu'on n'a pas touché
  soi-même une catégorie.
- **Chercher** : par libellé et/ou par catégorie (liste qui s'envoie seule) ;
  période : 12 derniers mois, cette année, l'année d'avant, tout. Totaux sur
  tout ce qui est trouvé (`TotauxRecherche`), 300 lignes montrées au plus.
- **Les prochains mois** : colonnes de largeur fixe (barres alignées) ;
  l'aide « Ajoutez le salaire… » seulement s'il n'y a encore aucune
  opération qui revient.

## Accueil, documents, heures calmes, anniversaires (26/11/2026)
- **Mon accueil** (migration 0049 : `membres.accueil_jour_haut`,
  `accueil_compact`) : « 📅 Le programme du jour en haut » (blocs Aujourd'hui,
  tâches, À venir avant les tuiles) et « ▫️ Tuiles compactes » (3 par ligne
  sur téléphone, sans résumé ; le badge reste). « Remettre l'ordre de
  départ » ne touche pas à ces réglages.
- **Documents des fiches** (véhicule, animal, garantie) : pièces jointes
  communes (`AjouterJoints`), bloc « 📎 Documents » sur la fiche. Vus par
  tous ceux qui voient le module, ajoutés et retirés par les parents ;
  effacés au ménage quand la fiche n'existe plus (`JointsOrphelins`).
- **Heures calmes** (`membres.calme_debut`, `calme_fin`, « HH:MM ») : Moi ›
  Notifications. Pendant la plage (elle peut passer minuit, heure de la
  famille), pas de notification d'activité (ce que font les autres ; elle
  reste visible dans l'appli). Les rappels à heure choisie (`Rappeler`) et
  celui du matin partent quand même. `EnHeuresCalmes`, POST `/moi/calme`.
- **Anniversaires** : pour un anniversaire dans les 7 jours d'un contact
  qui a un numéro, boutons 📞 (premier numéro) et 💬 (portable seulement,
  SMS déjà écrit « Joyeux anniversaire Paul ! 🎂 », `sms:…?&body=…` compris
  par l'iPhone et Android).

## Courses et menus : départ aux courses, rayons finis, recettes (26/11/2026)

- **« 🚶 Je pars faire les courses »** (page d'une liste,
  `POST /courses/liste/{id}/depart`, tout membre) : une notification à toute
  la famille sauf soi, « Paul part faire les courses : ajoutez vite ce qui
  manque 🛒 » (avec le nom de la liste quand la famille en a plusieurs),
  qui ouvre la liste. Choix : c'est un appel voulu, pas du bruit
  (`App.Appeler`) : il part même chez ceux qui n'ont pas choisi « Courses »
  dans Moi › Notifications (non par défaut, et on ne distingue pas « jamais
  réglé » de « coupé exprès »), et même à ceux qui ont une page ouverte
  (un onglet oublié sur l'ordinateur ne fait pas taire le téléphone).
  Couper les notifications de l'appareil reste possible. Garde-fou : un
  appel par liste toutes les 30 minutes, gardé en mémoire (oublié au
  redémarrage) ; sinon « Déjà annoncé il y a 12 minutes par Marie : un seul
  message toutes les 30 minutes. »
- **Rayon fini** (tous ses produits pris) : envoyé replié et en bas de la
  liste, « ✓ Boulangerie 2/2 » (`data-fini`). Décocher un produit le rend
  normal (ouvert, à sa place). Rechargements htmx (un autre membre coche) :
  un rayon fini rouvert à la main reste ouvert tant qu'il est fini (mémoire
  de la page) ; le replier ne s'écrit pas dans les rayons repliés de
  l'appareil. Ouvert aussi pendant la modification d'un de ses produits.
- **Déplacer un produit** : choix « Liste » dans sa modification quand la
  famille a plusieurs listes (mêmes droits : tout le monde). Déjà sur
  l'autre liste : une seule ligne, quantités réunies (comme un ajout).
  Liste pleine (2000) : refus.
- **Menus, semaine en cours** : les jours passés sont repliés sur téléphone
  (« Lundi, mardi : passés ▸ », CSS seulement : `.jours-passes:not([open])
  + .semaine .passe`) ; une semaine passée reste entière ; grand écran :
  les 7 colonnes, sans repli (plat sous le moment, rien ne déborde).
  Boutons « Reprendre la semaine dernière » et « Recettes » sur deux lignes
  au besoin (320 px).
- **Recettes** : « ＋ Recette » (`/menus/recettes/nouvelle`) crée une
  recette sans prévoir de repas (compte 0 : « jamais prévu » ; nom déjà
  connu : refusé). Modification sur sa propre page
  (`/menus/recettes/modifier?cle=…`, un seul éditeur riche). Champ
  facultatif « Préparation » (éditeur riche, 5000 caractères, migration
  `recettes.preparation`), affiché sur la recette et sur la page du repas
  du même nom. « 📅 Prévoir ce plat » : jour et repas, proposés au premier
  repas libre des deux semaines à venir ; un repas déjà prévu n'est jamais
  écrasé (message clair).

## Agenda : rappel avant l'heure, modifier une seule fois (26/11/2026)

- **Rappel juste avant** (`evenements.rappel_avant`, migration 0051) :
  « Pas de rappel juste avant », « 15 min avant », « 1 h avant », « La
  veille à 18 h » (heure de la famille), en plus de « Me le rappeler » (9 h
  le jour même et 7 jours avant, inchangé). Journée entière : la veille à
  18 h seulement (le formulaire refuse 15 min / 1 h sans heure).
- Envoi par la tâche de chaque minute (`AjouterMinute`), avec `Rappeler`
  (notifications « Rappels », toute la famille : les mêmes que le rappel du
  matin), lien vers la fiche de la fois (`/agenda/{id}?jour=…`). « 15 min »
  et « 1 h » sont de vraies durées (même la nuit du changement d'heure) ;
  « la veille à 18 h » est 18 h d'horloge.
- Une seule fois par fois de l'événement : table `evenements_rappels`
  (événement, début de la fois), notée avant l'envoi, oubliée après 60
  jours. Rien n'est renvoyé après un redémarrage ; un rappel manqué part au
  retour du serveur s'il a moins de 30 min de retard et que l'événement n'a
  pas commencé. Rien pour un événement créé après l'heure du rappel, ni pour
  une fois annulée ; une fois modifiée a son rappel à sa nouvelle heure.
- Lien du téléphone : l'alarme suit le rappel juste avant (-PT15M, -PT1H,
  la veille à 18 h) ; sinon « Me le rappeler » comme avant.
- **Modifier cette fois seulement** (fiche ouverte depuis une date d'un
  événement qui revient) : date, heures de début et de fin, lieu, titre.
  Stocké dans `evenements_exceptions` (migration 0052) : `modifiee = 1`,
  `jour` = date d'origine, `nouveau_debut`, `nouveau_fin`,
  `nouvelle_journee`, `nouveau_titre` ('' : celui de l'événement),
  `nouveau_lieu` (NULL : celui de l'événement). Annuler une fois modifiée
  l'annule ; « Comme les autres fois » (ou les mêmes valeurs) efface la
  ligne. Une modification dont la date d'origine n'est plus une fois de
  l'événement (répétition changée) ne compte plus. Le formulaire de
  l'événement modifie toujours toutes les fois.
- La fois modifiée quitte sa date d'origine et apparaît à sa nouvelle date
  (même hors des dates de l'événement) : agenda (« ✏️ modifié cette
  fois »), « Aujourd'hui » de l'accueil, « À venir » et rappel du matin,
  rappel juste avant, lien du téléphone. Code commun : `lesFois`
  (`internal/agenda/fois.go`). Les participants sont prévenus
  (`PublierLien`, vers le nouveau jour).
- iCal : chaque fois est déjà un VEVENT à part (pas de RRULE), donc pas de
  RECURRENCE-ID (il désignerait une série absente du flux) ; la fois
  modifiée garde l'UID de sa date d'origine (`{id}-AAAAMMJJ`) : le
  téléphone met à jour la même entrée.

## Tâches, enfants, projets : filtres repliés, ajout rapide, tour de rôle, missions sans vérification, étapes modifiables (26/11/2026)

- Tâches, liste : les trois rangées de filtres (pour qui, catégorie,
  « Voir ») sont dans un bloc « 🔎 Filtrer » replié, avec le résumé des
  filtres actifs (« · Léa · 🧹 Ménage »). Il s'ouvre quand un filtre vient
  d'être choisi (il est dans l'adresse). Le membre gardé par l'appareil
  (cookie `taches_pour`, inchangé) est seulement rappelé dans le résumé :
  le bloc reste fermé en revenant. « ✕ Retirer les filtres ».
- Ajout rapide « Ajouter une tâche… » en haut de la liste (comme les
  courses ; `POST /taches/rapide`, htmx, champ vidé) : une tâche « une
  fois », pour le membre filtré (« Ajouter une tâche pour Léa… ») sinon
  tout le monde, dans la catégorie filtrée (si ce membre peut s'en
  servir). Annonce comme une création. Le formulaire complet reste à
  « ＋ Tâche ».
- Tour de rôle : « ⏭️ Passer à Tom » sur la tâche du jour pas faite, pour
  celui dont c'est le tour et les parents (`POST /taches/{id}/passer`).
  Migration 0053 (`taches_tours_passes` : numéro d'occurrence, de, à, par,
  quand). Le membre d'une occurrence n est tour[(n + d) mod nombre], d =
  tours passés de numéro ≤ n : la tâche du jour passe au suivant, la suite
  continue à partir de lui, les jours d'avant gardent leur membre (agenda).
  Liste, accueil, agenda et rappels en tiennent compte. Double envoi :
  refusé (membre vu par la page, et nombre de tours passés vérifié à
  l'écriture). Annonce à celui qui la reçoit (et à celui dont c'était le
  tour si un parent l'a passé) ; ligne « ⏭️ … tour de Léa passé à Tom »
  dans « Qui a fait quoi » (pas dans les scores).
- Missions : interrupteur « Pas besoin de vérifier » (parent, migration
  0054, `missions.sans_verification`). Cochée par l'enfant, la mission est
  écrite « validée » tout de suite (décidée à l'heure de la coche, sans
  parent) : étoiles gagnées, semaine et récompenses comme une mission
  validée ; les parents sont prévenus (« +2 ⭐ »). Il n'existe pas
  d'action pour annuler une mission validée : un parent retire des étoiles
  avec le bonus négatif, comme avant.
- Projets : une étape touchée s'ouvre (`<details>`) pour modifier son
  texte, sa date et qui s'en occupe (`POST /projets/etapes/{id}/modifier`,
  requête `ModifierEtape`) ; tous ceux qui voient le projet (projet privé :
  son propriétaire seul).

## Accueil : blocs du jour repliables (26/11/2026)
- « À venir », « Aujourd'hui » et « Tâches du jour » se replient en
  touchant leur titre (▾ / ▸) ; replié, le nombre d'éléments s'affiche à
  côté du titre. Le choix est gardé pour le membre, d'un appareil à l'autre
  (migration 0055 : `membres.accueil_replies`, POST `/moi/accueil/replie`
  envoyé par app.js ; `data-etat` évite un envoi au chargement).
- Budget › L'année : « Encore à venir, d'après les opérations qui
  reviennent : +… de revenus et −… de dépenses. Le reste est déjà passé »
  (ou « Rien n'est encore passé… » quand toute l'année est prévue).

## Revue de sécurité (28/11/2026)
Cinq relectures (authentification, deux lots de modules, fichiers et
imports, interface et déploiement), chaque point vérifié dans le code.
Aucun accès aux données d'une autre famille, aucun contournement de la
connexion ou de la double authentification, aucun passage enfant → parent.
Corrigé, avec un test par point :
- **Images piégées** : un petit PNG 16 bits (8 octets par pixel) ou un JPEG
  « progressif » prenait plus de 128 Mo une fois décodé (conteneur tué par
  un seul envoi, même d'un enfant). `photo.Controler` lit l'en-tête (IHDR,
  SOF) et refuse une image qui prendrait plus de 64 Mio (`MemoireMax`)
  avant tout décodage ; le scan des cartes passe aussi par le verrou « une
  image à la fois » (`photo.Decoder`).
- **Pièces jointes d'un objet supprimé** : SQLite redonne l'id de la
  dernière ligne supprimée ; la pièce d'une note privée supprimée passait à
  la note créée juste après (par un enfant, par exemple). Migration 0056 :
  des déclencheurs mettent `objet_id = 0` dès que la note, la tâche, le
  projet, la ligne du carnet, le véhicule, l'animal ou la garantie est
  supprimé ; le ménage efface ensuite la ligne et le fichier ; l'export
  les ignore.
- **Jeton CSRF dans un envoi de fichiers** : sans l'en-tête `X-Jeton`, Go
  gardait jusqu'à 32 Mio de fichiers en mémoire avant de vérifier le jeton.
  Le champ `_jeton` d'un envoi multipart n'est lu que si l'envoi annonce
  8 Mio au plus (import vCard sans JavaScript).
- **Mémoire courte** (connexions en attente du second facteur, défis de
  passkey, secret TOTP) : 3 entrées au plus par membre et par usage, 10 par
  adresse pour les défis sans connexion ; pleine, elle oublie l'entrée qui
  expire le plus tôt au lieu de tout refuser (un compte qui se connectait en
  boucle bloquait la double authentification de tout le serveur).
- **Fuelio** : les fiches du répertoire du ZIP sont comptées avant
  `zip.NewReader` (20 000 au plus : Go les garde toutes en mémoire, quel que
  soit le nombre annoncé) ; 100 CSV décompressés au plus ; 2 000 photos.
- **Calculs Argon2id** : 30 par quart d'heure (`seuilCalculs`), réussis ou
  non, par adresse et par compte (connexion, PIN), par lien d'invitation,
  par membre (mot de passe redemandé, PIN d'un enfant). Le lien
  d'invitation ne sert donc plus à essayer tous les identifiants
  (« déjà pris »).
- **Journal** : les jetons de `/invitation/…`, `/ical/…` et `/annuler/…` ne
  sont plus écrits (`cheminJournal`).
- **Texte riche** : une recherche de fermeture qui a échoué n'est pas
  refaite (64 Kio de « [ » coûtaient 3,4 s de processeur, 0,1 s pour tous
  les signes maintenant).
- **Divers** : fichiers `.tmp` (Fuelio, pièces) effacés au démarrage ;
  place des pièces (par objet, 2 Go par famille) recomptée sous verrou
  avant l'enregistrement ; nom de fichier à « extension » sans fin coupé
  sans plantage ; adresse de retour des pièces jointes avec les règles de
  `suiteSure` (« /\t/autre.site » refusé) ; service worker qui n'ouvre que
  des pages de l'appli.
- **Règles rendues plus strictes** (choix de l'utilisateur) :
  - scores des tâches de la semaine : mêmes règles que l'historique (sans
    les tâches privées des autres, ni celles réservées aux parents pour un
    enfant) ;
  - la moitié commune du virement d'un parent ne peut être modifiée ou
    supprimée que par lui (l'autre moitié est dans son budget privé) ; la
    fiche le dit, sans formulaire ;
  - un abonnement commun ne devient jamais privé (il disparaissait, avec
    ses prélèvements, de la vue de l'autre parent) ; un abonnement privé
    peut revenir au commun (comme les projets).
- **Déploiement** : `deploy/nginx.conf` laisse passer les pièces jointes
  (51 Mo) et la reprise Fuelio (1 Go) ; l'ancienne limite de 1 Mo les
  bloquait.

Non corrigé (choix à faire) : supprimer une récurrence de virement « avec
les opérations passées » efface aussi les revenus déjà reçus au commun ;
la sauvegarde automatique recopie `pieces/` (place doublée sur le disque).

## Espace enfants : mission « pas faite », validation directe (01/12/2026)
- Sur l'espace d'un enfant, un parent touche « 😕 Pas faite » sous une
  mission du jour ni cochée ni validée (à faire ou à refaire) : des étoiles
  sont retirées (par défaut celles de la mission, de 1 à 20 au choix ;
  `POST /enfants/missions/{id}/pasfaite`).
- Le retrait est une ligne de `etoiles_bonus` (négative, motif « Pas faite :
  titre »), reliée à la mission et à sa période (migration 0057 :
  `mission_id`, `occurrence`, index unique) : une seule fois par période,
  double envoi sans effet. Il apparaît dans l'historique.
- Jamais sous zéro : s'il manque des étoiles, on retire ce qu'il reste
  (« il n'en restait que 2 ») ; à 0 étoile, refusé. Solde lu et retrait
  écrit dans une transaction.
- La carte affiche « 😕 Pas faite : −N ⭐ » ; l'enfant ne peut plus la cocher
  pour cette période. « ↩ Annuler » (parent) rend les étoiles
  (`POST /enfants/missions/{id}/pasfaite/annuler`).
- Une mission cochée (à valider) ne peut pas être marquée pas faite : le
  parent la met d'abord « À refaire ». L'enfant et les parents sont
  prévenus.
- Validation directe : sous une mission à faire ou à refaire, un parent
  touche « ✓ Faite : +N ⭐ » (il l'a vue faite) : la mission est validée
  sans que l'enfant la coche, étoiles gagnées tout de suite
  (`POST /enfants/missions/{id}/valider`, requête `ValiderDirectement`).
  Valide aussi une mission « à valider ». Rien si elle est déjà validée
  (double envoi) ou marquée pas faite. L'enfant et les parents sont
  prévenus (« Bravo Léa ! +3 ⭐ »).

## Pièces jointes dès la création (01/12/2026)
- Constat (iPhone, Firefox) : « pas de bouton » pour joindre un fichier.
  Le bloc « 📎 Pièces jointes » n'existait qu'après l'enregistrement
  (note rouverte, tâche en modification, fiche du projet).
- Désormais, les formulaires « Nouvelle note », « Nouvelle tâche » et
  « Nouveau projet » ont un champ « 📎 Pièces jointes » (facultatif,
  plusieurs fichiers). Le formulaire part en multipart avec ses fichiers.
- Ordre côté serveur (`internal/appli/joints_creation.go`) :
  1. `LireCreation` lit les champs en flux (1 Mio en tout) et s'arrête au
     premier fichier ; les champs vont dans `r.PostForm` ;
  2. le module vérifie et crée l'objet comme avant ;
  3. `JointsCreation.Garder` lit les fichiers et les attache (même code
     que « Joindre un fichier » : `ajouterJoint`, écrit sur le disque au fil
     de la lecture, jamais en mémoire). Les champs placés après les fichiers
     (bouton cliqué, ajouté à la fin par htmx) sont lus aussi.
- Un fichier refusé (type, taille, place) n'annule pas l'objet : il est
  créé, et le message le dit (« Note enregistrée ✓ · ⚠️ Fichier refusé… »).
- Taille d'envoi : celle des pièces jointes (5 × 10 Mo) pour ces trois
  chemins, en multipart seulement (`AccepterJointsCreation`). Même règle
  du jeton : un gros envoi sans l'en-tête `X-Jeton` est refusé sans être lu.
- `app.js` refuse dès le choix plus de 5 fichiers ou un fichier de plus de
  10 Mo (évite un long envoi refusé à la fin sur un téléphone).
- Les formulaires de modification ne changent pas (le bloc « 📎 Pièces
  jointes » reste en dessous).

## Visionneuse des pièces jointes ; courriels .eml (01/12/2026)
- Constat (iPhone, appli sur l'écran d'accueil via Firefox) : un PDF
  ouvert depuis l'appli n'avait pas de croix pour le fermer (nouvel
  onglet, sans la barre de l'appli).
- `GET /joints/{id}/voir?retour=…` : la pièce dans une page de l'appli,
  avec « ✕ Fermer » (retour à la note, la tâche… ; adresse de ce site
  seulement, sinon l'accueil) et « ⬇️ » (télécharger : `?telecharger=1`,
  toujours en pièce jointe). Mêmes droits que le téléchargement.
  - PDF : dessiné page par page dans le téléphone par **PDF.js 6.5.438**
    (build « legacy », Mozilla, Apache-2.0 ; décodeurs d'images OpenJPEG
    BSD-2, JBIG2 de PDFium BSD-3, qcms MIT). Un PDF dans un cadre ne montre
    que sa 1re page sur iPhone (bogue connu de Safari) : PDF.js est la seule
    façon fiable. Fichiers dans `web/ocr/pdfjs65/` (~700 Ko compressés),
    servis comme le lecteur de tickets (`/ocr/…`, gzip, « immutable »,
    WebAssembly permis dans le worker seulement), téléchargés à la
    première ouverture d'un PDF. Le serveur ne charge rien en mémoire.
    Seules les pages proches de l'écran sont dessinées (×1,5 pour zoomer,
    2 500 px de large au plus), les autres effacées.
  - Image (JPEG, PNG, GIF, WebP) : affichée dans la page.
  - Courriel (.eml) : en-têtes (De, À, Copie, Date, Objet), texte, noms des
    fichiers joints au message. Lu par le serveur (`internal/courriel`,
    bibliothèque standard ; 4 Mo lus au plus, 100 000 caractères montrés ;
    UTF-8, latin-1, latin-9, windows-1252). Un courriel HTML seulement est
    réduit à son texte ; aucun HTML du message n'est jamais affiché.
  - Autres (Word, Excel, ZIP…) : téléchargés directement (lien `download`).
- `.eml` accepté (10 Mo, comme les autres) : texte qui commence par un
  en-tête (« Nom: … » ou la ligne « From … » d'une boîte mbox) ; une page
  web renommée est refusée. Téléchargé en `message/rfc822`, `nosniff`.
- Coût : binaire +0,7 Mo (22,4 Mo, `-s -w`) ; RAM au démarrage inchangée
  (45 Mio après 50 pages).

## Courriels .eml : images et fichiers joints (01/12/2026)
- Constat : les images d'un .eml n'apparaissaient pas (seulement le texte
  et le nom des fichiers).
- La visionneuse montre maintenant, sous le texte, les images du message :
  celles placées dans le texte (`cid:`) et celles jointes (JPEG, PNG, GIF,
  WebP). Les images de moins de 16 × 16 pixels (espaceurs, mouchards) sont
  ignorées ; une image prise sur Internet n'est pas chargée d'office (voir
  « Courriels .eml : images d'Internet »).
- Les autres fichiers du message (PDF, Word…) sont listés et se
  téléchargent un par un.
- `GET /joints/{id}/courriel/{num}` : la pièce n° num, lue en flux dans le
  message et décodée (`courriel.Extraire`). Image dont le début correspond
  au type annoncé : affichée ; tout le reste : `application/octet-stream`
  en pièce jointe, `nosniff` (une page web jointe ne s'exécute pas).
  Mêmes droits que la pièce jointe.

## Courriels .eml : images d'Internet (17/12/2026)
- Constat : un billet reçu par courriel (HTML seul) montrait son texte,
  mais ni le logo ni le QR code : ces images sont sur Internet (pas dans
  le fichier), et la visionneuse n'en charge jamais.
- Choix de l'utilisateur : un bouton « 🖼️ Afficher les images d'Internet
  (n) », et les images apparaissent **à leur place** dans le texte. Avant,
  un cadre avec leur nom (« 🖼️ QR code »). « 🚫 Masquer » revient sans.
- `internal/courriel` : chaque `<img>` d'une adresse `https://` (une
  adresse `http://` est demandée en HTTPS) est repérée à sa place
  (`Message.Morceaux`, 40 au plus). Ignorées : `cid:`, `data:`, autres
  adresses, images cachées (`display:none`), de moins de 16 pixels
  (mouchards, petites icônes). La version HTML est préférée au texte brut
  quand elle a de telles images. Toujours aucun HTML du message affiché :
  seulement du texte échappé et des `<img>` faites par l'appli.
- Le bouton est un lien sans hx-boost (`?images=1`) : page chargée en
  entier, avec sa propre politique de sécurité (`img-src` + `https:`,
  scripts et styles inchangés). Avec htmx, la politique de la page d'avant
  resterait et bloquerait les images : une requête htmx n'a donc jamais
  les images. `hx-history="false"` : cette page n'est pas gardée dans
  l'historique de htmx. `referrerpolicy="no-referrer"`.
- Le téléphone charge lui-même les images (le serveur ne sort pas sur
  Internet) : l'expéditeur peut savoir que le message est ouvert (dit sous
  le bouton). Si le lien du QR code expire chez l'expéditeur, l'image ne
  s'affiche plus.

## Modules choisis pour chaque enfant (05/12/2026)
- Page Famille › un enfant › « 🧩 Ce que Léa voit » : un interrupteur par
  module de la famille (ceux réservés aux parents n'y sont pas : un enfant
  ne les voit jamais). Un parent voit toujours tout.
- Colonne `membres.modules_caches` (migration 0058) : les modules **cachés**
  (vide : tout est ouvert). Un module ajouté plus tard est donc ouvert par
  défaut. Le choix d'un module désactivé pour la famille est gardé.
- Un module caché disparaît pour l'enfant comme un module désactivé : tuile,
  barre du bas, page (404 « pas ouvert pour toi »), recherche, accueil,
  « À venir », agenda, notifications (push, à l'écran, rappel du matin),
  flux iCal de l'agenda. Les données ne changent pas.
- Au changement, les pages ouvertes de l'enfant se rechargent et son temps
  réel se rebranche avec ses nouveaux modules.
- Le lien qui rend un appareil de confiance (§ 4) n'est pas fait : un parent
  se connecte une fois sur l'appareil.

## Revue de sécurité (11/12/2026)
Relecture du code ajouté depuis la revue du 28/11 (pièces jointes à la
création, visionneuse, courriels .eml, missions « pas faites », modules
cachés à un enfant) et `govulncheck`. Aucun accès aux données d'une autre
famille, ni à une note privée ou « parents seulement » ; HTML des courriels
jamais affiché ; PDF.js sans script ni `eval`. Corrigé, avec un test :
- **Go 1.27.5** (au lieu de 1.27.4) : 6 failles de la bibliothèque standard
  (HTTP/2, `net/http`, `mime/multipart`, `encoding/json`) touchaient le
  serveur. `go.mod`, `Makefile`, CI et `Dockerfile` (empreinte de l'image).
- **Courriel piégé** : `mail.ReadMessage` garde tous les en-têtes en
  mémoire ; un .eml de 10 Mo fait d'en-têtes prenait plus de 130 Mo à
  l'ouverture (conteneur tué, pour toutes les familles). En-têtes : 256 Kio
  au plus (`ErrEntetes`) ; 500 parties parcourues au plus ; deux courriels
  lus à la fois au plus pour tout le serveur.
- **Formulaires de création avec fichiers** (note, tâche, projet) : les
  noms des champs comptent dans la limite de 1 Mio (des champs vides au nom
  de 9 Mo restaient en mémoire) ; 200 champs au plus.
- **Visionneuse PDF** : 500 pages montrées au plus (un PDF de 100 000
  pages minuscules figeait le téléphone) ; le reste se télécharge.
- **Rappel « juste avant » de l'agenda** : n'est plus envoyé à un enfant à
  qui l'agenda est caché (`RappelerDepuis`).

## Design : contrastes et zones à toucher (11/12/2026)
D'après des captures iPhone (clair et sombre) :
- **Contrastes** : nouvelles variables `--corail-texte` (liens et textes
  corail, 5:1), `--bouton` / `--sur-bouton` (boutons : blanc sur corail foncé
  en clair, texte foncé sur corail clair en sombre, 4,6:1 et 7:1),
  `--bordure-forte` (bord des cases rondes, 3:1 ; elles étaient presque
  invisibles). Couleurs de membre 3, 4 et 6 un peu plus foncées (initiales
  blanches lisibles). Bords visibles en sombre (« ＋ » de l'agenda, boutons
  secondaires).
- **Focus au clavier** : contour corail partout (`:focus-visible`).
- **Zones à toucher de 44 px** sans changer le dessin : coches des tâches,
  « ＋ » de l'agenda, liens « Tout voir › ».
- **Pages** : programme du jour au-dessus des tuiles pour un nouveau membre
  (réglable dans « Organiser l'accueil ») ; petites pilules qui passent à
  la ligne (« Masquées » de l'agenda était coupée) ; barre de l'éditeur sur
  deux lignes au lieu de boutons hors de l'écran ; nom court dans la barre
  du bas (« Étoiles », « Cartes ») ; « Toutes catégories » / « 👀 Toutes »
  dans les notes ; « 👪 » pour « Tout le monde » ; crayon aligné ;
  étiquettes toutes en gras.
- **CSS** : règles en double fusionnées (`.legende`, `.case-a-cocher`,
  `.rangee > .champ`, `.barre-mois`, `.graphique`, `.carte-fidelite`).
Non fait : thème sombre écrit une seule fois avec `light-dark()` (iPhone
avec Safari 17.5 au moins : trop récent) ; échelle unique des tailles de
police (gros changement, à faire seul).

## Courses habituels, dupliquer une note, recherche (11/12/2026)
- Courses, « ⭐ Les habituels » : en haut de la liste, une rangée qui défile
  de 10 produits au plus, les plus souvent achetés (`produits_connus.compte`
  ≥ 2) qui ne sont pas à prendre sur la liste (un produit coché revient).
  Un toucher l'ajoute par le même chemin que le champ (`POST …/produits`,
  temps réel comme d'habitude). Repliable ; l'état est gardé par l'appareil
  (même mémoire que les rayons). Remplace « Souvent achetés » en bas.
- Courses : texte d'aide du champ raccourci (« Ajouter un produit… ») ;
  l'exemple passe dans la bulle (`title`).
- Notes, « 📄 Dupliquer » (`POST /notes/{id}/dupliquer`) : copie
  « Titre (copie) » (80 caractères au plus ; sans titre, la première ligne),
  cases décochées, même catégorie, couleur et « cochés en bas », non
  épinglée, sans rappel. La copie est à celui qui duplique ; seul celui qui
  voit la note peut la dupliquer (404 sinon). Privée → copie privée (au même
  auteur, seul à la voir) ; « parents seulement » gardé. Photos (repères
  retirés du texte) et pièces jointes non copiées, dit sous le bouton.
  Plafond de notes de la famille vérifié dans la transaction. Pas de
  notification (une copie n'apporte rien de nouveau), seulement le temps réel.
- Recherche globale : Abonnements (nom et notes ; parents seulement, privés
  de l'autre parent exclus, comme le module) et Espace enfants (missions et
  récompenses en cours ; un enfant ne trouve que ses missions, liens vers son
  espace ; un parent, toutes, liens vers leur fiche). Listes courtes :
  filtrées en Go (`texte.Contient`), pas de nouvelle requête.
- Recherche : une seule lettre → « Tapez au moins 2 lettres » (aucun module
  interrogé), au lieu de « Rien trouvé ».

## Budget : catégories devinées, export CSV (11/12/2026)
- **Catégorie devinée** pour un libellé **nouveau** (jamais vu dans ce
  budget) : petite table de mots par catégorie (`internal/budget/deviner.go`,
  `DevinerCategorie`) : essence, carburant, station, Total, péage → Transport ;
  cantine, école, fournitures → École ; pharmacie, médecin, docteur,
  dentiste → Santé ; loyer, EDF, eau, box, assurance, restaurant, cinéma…
  Majuscules, accents et pluriel en -s / -x à part ; le premier mot qui
  fait deviner l'emporte, à la même place le plus long (« Uber Eats » →
  Restaurants). Le formulaire porte les mots de ses catégories (`data-mots`)
  et app.js fait la même recherche pendant la frappe (« 🚗 Transport :
  d'après le libellé »). Un libellé déjà vu garde la catégorie de la
  dernière fois (prioritaire) ; rien de deviné : « Courses » (ou la
  catégorie de départ) revient ; jamais après un choix à la main.
- **Export CSV** : bouton « ⬇️ CSV » dans « Toutes les opérations du mois »
  (le mois affiché, filtre par catégorie compris : `/budget/csv`) et sur
  Chercher (texte, catégorie, période : `/budget/chercher/csv`, sans la
  limite des 300 lignes). Parents seulement ; le budget perso n'est que le
  sien (comme les pages). Colonnes : Date (JJ/MM/AAAA), Libellé, Catégorie,
  Montant (négatif pour une dépense, virgule décimale), Qui, Compte (Commun
  ou Perso). Format pour Excel et LibreOffice en français : « ; », UTF-8
  avec BOM, fins de ligne CRLF. Texte commençant par = + - @ précédé d'une
  apostrophe (pas de formule). 10 000 lignes au plus (les plus récentes,
  une dernière ligne le dit). `attachment`, `nosniff`, `no-store`.
- **Nouvelle opération** : le libellé juste sous le montant, puis les
  catégories, puis date et « Qui ? ». « Jusqu'au » et « Date variable »
  cachés (CSS `:has`) tant que « Une seule fois » est choisi.
- **Vues du budget** (Le mois, Les prochains mois, L'année, Chercher) :
  passent à la ligne sur petit écran (390 px) au lieu de sortir de l'écran.

## Courses sans réseau, glisser-déposer (11/12/2026)
- **Cocher sans réseau** (app.js, bloc « Courses sans réseau ») : hors ligne,
  un produit touché se coche tout de suite (compteurs à jour) et l'action
  attend dans une file (`localStorage`, `fc-courses-file` jusqu'au 25/12/2026, une action par
  produit, la dernière compte, rangée avec le membre). Bande « Hors ligne :
  3 changements à envoyer ». Au retour du réseau (`online`) ou au prochain
  chargement : envoi dans l'ordre (`X-Jeton`), puis la liste est rechargée.
  `POST /courses/produit/{id}/cocher` reçoit l'état voulu (`pris` = 1 ou 0),
  pas « inverser » : renvoyer une action déjà faite ne change rien. Produit
  retiré entre-temps : action oubliée ; session terminée (401) : la file
  attend la reconnexion ; jeton refusé (403, page gardée d'une ancienne
  session) : la page est rechargée une fois. Depuis le 25/12/2026, en ligne
  aussi tout passe par la file (voir « Revue des bugs (25/12/2026) »).
- **Copie hors ligne à jour** (sw.js) : la liste ouverte par un lien htmx
  (`HX-Boosted`) est aussi gardée ; app.js la relit quand l'appli passe en
  arrière-plan (`X-Hors-Ligne: garder`).
- **Glisser-déposer** (app.js, Pointer Events, souris et doigt, sans
  bibliothèque) : poignée ⠿ de 44 px (`touch-action: none` sur elle seule :
  ailleurs la page défile). Un élément ne bouge que parmi ses voisins qui se
  suivent. Hors ligne ou refus : chacun reprend sa place, avec un message.
  Les flèches ↑ ↓ restent (clavier, lecteurs d'écran).
  - Notes (mode « Ranger ») : `POST /notes/elements/{id}/ordre` (`ordre` =
    numéros de ligne, `avant` = chaque ligne telle qu'affichée) ; lignes qui
    se suivent, toutes des cases, sinon refus (409 si la note a changé).
  - Étapes d'un projet (à faire seulement) : `POST /projets/{id}/etapes/ordre`
    (`ordre` = id, 200 au plus, de ce projet seulement ; tous ceux qui voient
    le projet). Colonne `projet_etapes.rang` (migration 0061) : tri « à faire
    d'abord, rang, date » ; 0 pour toutes au départ (ordre d'avant) ; une
    étape ajoutée après un rangement va à la fin.
  - Mon accueil : la route existante `POST /moi/accueil` (tout le
    formulaire, `action=glisser` : enregistré sans message).

## Agenda : « Qui emmène ? » (11/12/2026)
- Chaque événement peut avoir un conducteur : un **parent** de la famille,
  facultatif (liste « 🚗 Qui emmène ? » du formulaire ; un enfant ou un
  inconnu est refusé). Colonne `evenements.conducteur_id` (migration 0059).
- Montré sur chaque ligne d'événement (semaine, jour du mois, « Aujourd'hui »
  de l'accueil, tableau de cuisine) : « 🚗 Paul emmène ».
- Rappel juste avant (si l'événement en a un) : le conducteur reçoit sa
  version, « 🚗 C'est toi qui emmènes · Dans 15 min : Judo à 17 h 00 » ; les
  autres la version commune, suivie de « · 🚗 Paul ». Mêmes règles que les
  autres rappels (notifications « Rappels » du membre).
- Un membre qui quitte la famille n'emmène plus personne (`AjouterDepart` :
  le champ est vidé).

## Résumé de la semaine (11/12/2026)
- Le dimanche à 18 h (fuseau de la famille), une notification pour la
  semaine qui vient (lundi à dimanche) : « 📅 Ta semaine : 4 événements dont
  1 où tu emmènes, 3 repas à prévoir », puis une ligne par échéance
  (« 🎂 Mercredi : Anniversaire de Paul », 4 au plus, puis « … et 2 autres »).
  Toucher ouvre l'agenda à cette semaine.
- Construit comme le rappel du matin : les échéances (`Echeances`) plus la
  phrase de chaque module qui en fournit une (`AjouterSemaine` : agenda,
  menus). Une notification par membre, calculée avec ses droits : modules
  réservés aux parents, échéances privées, modules cachés à un enfant.
- Rien d'urgent : elle se tait pendant les heures calmes du membre (elle
  n'est pas renvoyée ensuite), mais part même si l'appli est ouverte.
- Jour envoyé noté dans la table `serveur` (`semaine:<famille>`) : un
  serveur arrêté à 18 h rattrape jusqu'à 21 h, jamais deux fois.
- Moi › Notifications : « 📅 Résumé de la semaine » (clé `semaine` de
  `membres.push_modules`). Par défaut : oui pour les parents (nouveaux
  parents ; migration 0059 pour ceux qui avaient gardé les rappels), non
  pour les enfants.

## Fiche urgence / baby-sitter (11/12/2026)
- Page `/urgence` (paquet `internal/urgence`), du **socle** : pas un module
  qu'on désactive ou qu'on cache à un enfant (on en a besoin le jour où rien
  d'autre ne compte). Lien dans Moi ; aussi sur la page « hors ligne ».
- Contenu : numéros nationaux écrits dans la page (15, 18, 17, 112, 114), le
  centre antipoison de la région (à noter : il n'y a pas de numéro national),
  adresse du domicile, « pour nous joindre », médecin, école (avec 📞),
  santé de chaque enfant (allergies, traitement), consignes libres.
- Droits : tous les membres lisent ; seuls les parents modifient
  (`/urgence/modifier`, `POST /urgence`). Santé : un champ par enfant actif
  de la famille (les autres identifiants envoyés sont ignorés), effacée
  quand l'enfant quitte la famille (`AjouterDepart`).
- Plafonds : adresse 200, « pour nous joindre » 300, médecin et école 80,
  téléphones 30 (chiffres, espaces, + . - ( ) seulement), santé 500 par
  enfant, consignes 2000 caractères. Tables `urgence` et `urgence_sante`
  (migration 0060), comprises dans l'export JSON.
- Imprimable : bouton « 🖨️ Imprimer » (`data-imprimer`, app.js) et règles
  `@media print` (sans barres ni boutons, noir sur blanc).
- Hors ligne : le service worker garde la dernière fiche ouverte (cache
  `familycocon-pages`, vidé à la déconnexion, comme la liste de courses).
  Le lien de Moi et l'enregistrement chargent la page en entier (pas
  htmx) : c'est ce chargement que le service worker garde.

## Tableau de cuisine (11/12/2026)
- Page `/tableau` : plein écran pour une tablette posée (gros caractères,
  ni en-tête ni barre du bas, bouton « ⛶ Plein écran », l'écran reste
  allumé par Wake Lock si le navigateur le permet). Liens dans Moi et
  « Mon accueil ».
- Contenu : l'heure (avancée par app.js, fuseau de la famille) et la date,
  puis les blocs des modules (`AjouterTableau`) : événements du jour (avec
  « 🚗 qui emmène »), repas de midi et du soir, tâches du jour pas faites
  (12 au plus), produits à prendre de chaque liste de courses (4 listes,
  40 produits). Lecture seule.
- Sécurité : **pas de nouveau type de session**. La tablette est connectée
  avec un compte normal (un enfant, par exemple : un compte de parent
  laissé ouvert dans la cuisine ouvre tout le reste de l'appli) ; le
  tableau ne montre que ce que ce membre
  voit (modules réservés aux parents ou cachés à un enfant, tâches privées
  ou « parents seulement »), avec les mêmes requêtes que l'accueil. La
  session expire comme les autres (`FC_SESSION_MAX_JOURS`).
- Mise à jour : comme l'accueil (temps réel : événement `maj`, `maj-tout`
  à la reconnexion), et toutes les 5 minutes (le jour qui change, le
  repas qui suit).

## Revue des bugs (17/12/2026)
Relecture de tout le code en 8 zones, puis correction de tous les bugs
trouvés (un test par correction quand c'est possible). Aucun accès aux
données d'une autre famille trouvé. Choix faits :

**Socle**
- Un formulaire simple (urlencoded) ne dépasse jamais 1 Mio, même sur les
  chemins d'envoi de fichiers ; sans `X-Jeton`, il n'est lu que si sa taille
  annoncée tient dans 1 Mio (avant : 51 Mio lus en mémoire, conteneur tué).
- Envois lents (pièces jointes, créations avec fichiers, import vCard) :
  délai d'écriture = délai de lecture + 1 min (la réponse ne se perd plus).
- Pièce jointe : l'objet est revérifié juste avant l'enregistrement (supprimé
  pendant l'envoi : 404, fichier effacé).
- Courriels .eml : 2 lectures à la fois ; l'attente s'arrête avec la requête,
  et la place est rendue avant l'envoi de la pièce au navigateur.
- Nouveau PIN d'un enfant : ses sessions sont fermées. Passkeys : origine en
  minuscules. Défi passkey pris et effacé sous un seul verrou.
- Abonnements push : `cree_le` = date du dernier (ré)abonnement ; on garde
  les 10 plus récents selon cette date.
- Après une restauration, le démarrage remet les fichiers manquants depuis
  `sauvegardes/` ; le ménage horaire efface les fichiers de `pieces/` que la
  base ne cite plus depuis plus de 24 h. Les tables qui citent un fichier
  sont dans la requête `FichiersConnus` (**à compléter si une nouvelle table
  range un fichier dans `pieces/`**).
- Copies « avant-migration » triées sur la date de leur nom.
- Éditeur riche : rendu linéaire des liens refusés.

**Modules**
- Notes : cocher une case envoie la ligne attendue (`avant`) ; si elle a
  changé, 409 au lieu de cocher la mauvaise. Épingler envoie l'état voulu.
- Contacts : vCard avec BOM, paramètres entre guillemets (vCard 4), `N`
  réduit au nom.
- Projets : réorganiser renumérote toutes les étapes (rangs uniques).
- Fiche urgence : champ `version` (409 si la fiche a changé) ; un enfant
  absent du formulaire garde sa santé.
- Agenda : « cette fois seulement » garde l'écart de jours ; une fin plus tôt
  que le début est le lendemain. « Certains jours » : notification, retour et
  recherche donnent la première vraie fois.
- Tâches : pas de rappel si le module est retiré, ni pour une tâche « une
  fois » faite ; compteurs et recherche sans les tâches faites ; l'auteur
  d'une tâche privée peut la supprimer.
- Budget : colonne `recurrences.derniere` (migration 0062) ; la prochaine
  date doit toujours la suivre. `debut` peut porter un jour absent de son mois
  (« 2027-02-31 » = le 31, ou le dernier jour) pour garder « le 31 ».
  Catégories `virement` refusées dans les formulaires. Rappel de
  renouvellement avec le bon montant.
- Menus : `repas.envoyes` (migration 0063) ; le renvoi aux courses n'ajoute
  que les lignes nouvelles. Liste pleine : erreur affichée, rien perdu.
  Renommer une recette vers un nom pris : refusé.
- Enfants : « Tout valider » ne valide que les coches affichées ; Valider /
  À refaire visent aussi la mission ; bonus en une transaction ; au départ
  d'un enfant, coches et demandes retirées.
- Fuelio : 2 ZIP internes au plus, 1,5 Gio écrits sur le disque au plus ;
  valeur négative, illisible ou au-dessus du plafond : ignorée. Doublons
  comparés aux lignes d'avant la reprise. Photos d'un véhicule sans
  « ## Pictures » : seulement celles qu'aucun autre ne cite.
- Scan du ticket : 8 Kio, 200 nombres par rôle ; nombre collé à son unité lu.

**Navigateur**
- Courses hors ligne : file renvoyée aussi après chaque échange htmx réussi,
  au retour à l'écran et toutes les 20 s ; les cases suivent la file.
- `data-maj-prudent="sélecteur"` : bloque le rechargement seulement si ce
  sélecteur est dans le bloc (liste de courses : `.edition-produit`).
- Rayons repliés : seul un clic sur le titre change la mémoire.
- Service worker : sans réseau, un fichier `?v=` absent reçoit la version
  actuelle ; copie hors ligne gardée seulement pour un 200 HTML.
- PDF.js et caméra libérés quand on quitte la page. Notifications : durée
  correcte. Courriel `?images=1` : retour arrière = rechargement complet.

**Non fait** : la consommation calculée par `statsKm` (onglet Entretien)
n'est affichée nulle part (gabarit sans onglets jamais utilisé) ; calcul
aligné sur l'onglet Chiffres, mais à afficher ou retirer plus tard.

## « Qui la voit ? » : un seul choix (tâches, notes) (17/12/2026)
- Les deux interrupteurs « 🔒 Privée » et « 👥 Parents seulement » faisaient
  doublon (les deux cochés : « Privée » l'emportait). Remplacés par un seul
  choix en pilules : 👪 Toute la famille · 👥 Parents seulement · 🔒 Moi
  seul (champ `visibilite` : `famille`, `parents`, `privee` ; lu par
  `appli.LireVisibilite`). Mêmes colonnes en base (`privee`, `parents`).
- Mêmes droits qu'avant : « Parents seulement » proposé aux parents ;
  « Moi seul » à la création, puis à son créateur (notes : règle
  `peutPriver`). Un enfant voit « Parents seulement » quand un parent l'a
  choisi, sans pouvoir le changer.
- Tâches : « Pour qui ? » (qui la fait) est caché pour « Moi seul » (CSS
  `:has`, la tâche revient à son créateur) ; son choix « 👥 Parents »
  devient « Les parents (l'un ou l'autre) », pour ne plus le confondre
  avec « Parents seulement » (qui la voit).
- Gabarit commun `choix-visibilite` (partiels/communs.html).

## Améliorations visuelles (20/12/2026)
- **Accueil plus court** : un module encore vide (« Aucune note »,
  « Carnet vide » : champ `Resume.Vide`) n'a plus qu'une petite tuile, en
  bas, sur 2 à 4 colonnes ; il reprend sa grande tuile dès qu'il sert ou
  qu'il a un badge. Revient en partie sur « Retirés à l'usage (26/11) » :
  pas de titre « Pas encore utilisés », la tuile reste à sa place logique
  et cliquable ; demandé par l'utilisateur le 20/12.
- **Moins de pilules** : vues du budget (Mois, À venir, Année, 🔎) et choix
  du compte en `nav.segments` (une rangée, un seul choix visible) ;
  pilules des listes de courses cachées quand il n'y a qu'une liste.
- « ‹ Accueil » seulement quand la page n'est pas déjà dans la barre du bas
  (`Vue.DansBarre`).
- **Échelle de 9 tailles de texte** (`--t-mini` .75rem … `--t-gros-titre`
  1.6rem) : toutes les tailles écrites à la main remplacées.
- **Icônes dessinées** pour les modules (`appli/icones_modules.go`, SVG
  64×64 écrits dans le binaire) : même rendu sur iPhone, Android et
  ordinateur, couleurs du trait en variables (clair et sombre). Les emojis
  restent dans les textes.
- Impression : liste de courses (rayons ouverts avant l'impression, rayons
  finis et boutons cachés), fiche urgence. `prefers-reduced-motion` :
  règle en double retirée.
- Fiche urgence : relue une fois par jour en arrière-plan (app.js, en-tête
  `X-Hors-Ligne: garder`), pour être à jour sans réseau même si personne
  ne l'a ouverte. Clé effacée à la déconnexion.
- Coût (toutes les nouveautés du 20/12) : app.css 115 → 122 Ko
  (+6,8 Ko), app.js 115 → 117 Ko (+1,7 Ko), icônes ~10 Ko de source Go.

## Notes : modèles de listes (20/12/2026)
- « 📋 En faire un modèle » sur une note (colonne `notes.modele`,
  migration 0064). Les modèles s'affichent en haut des notes (sans filtre
  ni recherche) : un toucher crée une copie avec le même titre, cases
  décochées (même code que « Dupliquer »).
- Droits : comme modifier la note ; un modèle privé reste privé.

## Papiers et Santé (parents) (20/12/2026)
- **Papiers** (`/papiers`, migration 0065, table `papiers`) : carte
  d'identité, passeport, permis, carte Vitale, titre de séjour, mutuelle,
  assurance, autre. Pour chacun : à qui (membre ou nom libre), numéro, fin
  de validité, où est rangé l'original, notes. Rappel « Demander le
  renouvellement » N mois avant la fin (délai par défaut selon le papier :
  6 mois pour un passeport…), ramené à aujourd'hui si la date est passée,
  puis « Fin de validité ». Passe par `suivi` (échéances, sans carnet).
- **Santé** (`/sante`, table `sante_mesures`) : taille et poids datés par
  membre, âge à la mesure ; renvoie à la fiche urgence pour allergies et
  traitements (pas de doublon).
- Modules **réservés aux parents** (`Parents: true`) : un numéro de
  passeport ou un poids ne regardent pas les enfants ; rappels envoyés aux
  parents seulement ; recherche limitée aux parents. Activés pour les
  familles existantes. Compris dans l'export JSON. Mesures effacées quand
  le membre quitte la famille (ON DELETE CASCADE).
- Menace : un enfant qui devine l'adresse → 403 (route `appli.Parent`).

## Espace enfants : argent de poche (20/12/2026)
- Tirelire par enfant (migration 0066, tables `poche` et `poche_regles`) :
  solde, derniers mouvements, versement automatique (chaque semaine ou
  chaque mois, depuis une date). Le versement est rattrapé au passage
  (12 au plus d'un coup) dans une transaction : pas de double versement.
- Droits : un parent verse, retire, règle le versement et supprime une
  ligne ; un enfant ne voit que sa tirelire et ne peut que noter une
  dépense (pas de crédit). Montants bornés (`budget.LireMontant`).

## « Ce qui s'est passé » (20/12/2026)
- Page `/activite` (liens sous l'accueil) : les nouvelles des 7 derniers
  jours, groupées par jour, avec l'auteur et le module. Ce sont les textes
  des notifications, gardés au moment où ils partent (`PublierLien`,
  `Appeler`) dans la table `journal` (migration 0067) : aucun module n'a
  été modifié.
- Mêmes règles que la notification : une nouvelle adressée à quelques
  membres (`pour`, ex. les parents pour une mission à valider) n'est
  montrée qu'à eux ; celle d'un module que le membre ne voit pas (budget
  pour un enfant, module caché) ne l'est pas.
- Purge des lignes de plus de 7 jours à chaque écriture (index
  `famille_id, le`) ; 500 lignes lues au plus. Pas dans l'export (journal
  passager).
- Une seule connexion SQLite : l'écriture se fait hors transaction (vérifié
  pour tous les appels : la notification part après le `Commit`).

## Agendas externes (.ics) (20/12/2026)
- Un parent colle le lien .ics de l'école, du club ou des vacances
  scolaires (`/agenda/abonnements`, 10 au plus par famille, migration
  0068). Le serveur le relit toutes les 6 heures (tâche de chaque minute,
  5 relectures au plus par passage, dans une goroutine : les rappels ne
  sont pas retardés), 1 heure après une erreur. Bouton 🔄 pour relire.
- Les événements vont dans `evenements` avec `abonnement_id` : l'agenda,
  la recherche, le flux du téléphone et le résumé les montrent sans code
  de plus. **Lecture seule** (`modifiable` faux, suppression refusée) ;
  retirer l'agenda les retire (ON DELETE CASCADE). Relecture = tout
  effacer puis tout remettre, en une transaction, après le téléchargement.
- Lecteur iCalendar maison (`lire_ics.go`, ~440 lignes, pas de
  dépendance) : lignes repliées, échappements, DATE / UTC / TZID (fuseau
  inconnu → celui de la famille), DTEND ou DURATION, STATUS:CANCELLED,
  EXDATE, RECURRENCE-ID (fois déplacée), RRULE simples traduites
  (jour, certains jours, semaine, 2 semaines, mois, mois-rang, 2/3/6 mois,
  an ; UNTIL ou COUNT). Règle trop compliquée → première fois seulement.
  Gardé : 3 mois en arrière, 18 mois en avant, 1500 événements, titre 200,
  lieu 200, description 2000 caractères.
- **Modèle de menaces** (le serveur va chercher une adresse donnée par un
  utilisateur) :
  - lecture du réseau interne (box, NAS, `169.254.169.254`, autres
    conteneurs) : refusée **à la connexion** (`net.Dialer.Control`) sur
    l'adresse réellement jointe : boucle, privées, lien local, CGNAT,
    multicast, réservées, NAT64 / 6to4 ; redirections comprises (3 au
    plus, http/https seulement) ; pas de proxy (il contournerait ce
    contrôle). Un nom DNS qui pointe vers 192.168.x.x est donc refusé ;
  - fichier énorme ou lent : 2 Mo et 20 s au plus ; ligne de 64 Ko au
    plus ; nombre d'événements borné ;
  - jeton secret dans le lien (agendas privés) : seul le nom du site est
    montré et écrit au journal ; le lien n'est pas dans l'export JSON ;
  - contenu piégé : textes échappés par les gabarits, caractères de
    contrôle retirés.
- Limite : un serveur qui ne sort que par un proxy HTTP ne pourra pas lire
  d'agenda externe (choix de sécurité ci-dessus).

## Budget : import d'un relevé CSV (20/12/2026)
- `/budget/import` (parents ; compte commun ou budget perso) : le fichier
  CSV de la banque est lu puis **montré** : chaque opération avec une case
  et sa catégorie (celle du même libellé la dernière fois, sinon devinée
  par `DevinerCategorie`). Une opération déjà notée (même jour, sens et
  montant ; chaque opération existante ne compte qu'une fois) est
  décochée. Rien n'est enregistré avant « Enregistrer ».
- Formats lus : séparateur `;`, `,` ou tabulation (le plus fréquent) ;
  UTF-8 ou Windows-1252 (table de 27 caractères, pas de dépendance) ;
  lignes avant le tableau (compte, solde) ; titres de colonnes reconnus
  (date d'opération plutôt que date de valeur, libellé, montant, débit,
  crédit), sinon colonnes devinées d'après le contenu ; montants
  « -1 234,56 », « 1.234,56 », « 1,234.56 », « 12,50- », « (3,00) » ;
  dates 02/01/2006, ISO, 02-01-2006, 02.01.2006, 02/01/06.
- Le fichier n'est gardé nulle part : l'aperçu porte les opérations dans
  ses champs ; tout est revérifié à l'enregistrement (date, montant > 0,
  sens, catégorie du bon sens, 400 lignes au plus). Corps limité à 1 Mio
  par le serveur (un an de relevé fait moins de 200 Ko).

## Épargne d'un projet (21/12/2026)
- Champ « À mettre de côté » du projet ; carte « Épargne » : barre, reste à
  mettre, somme par mois pour tenir la date visée. Migration 0072
  (`projets.epargne`, `projet_versements`).
- C'est un suivi : aucun argent ne bouge. Au choix, un parent écrit aussi le
  versement au budget (dépense « Épargne ») ou la reprise (« Autre revenu »),
  compte commun ou perso ; versement supprimé : l'écriture part avec lui.
  Projet supprimé : le budget reste.
- Montants vus par les parents et par le propriétaire d'un projet privé (un
  enfant peut économiser dans le sien). Les autres voient la barre et le « % ».

## Corbeille de 30 jours (21/12/2026)
- Une note, un événement, un contact ou un véhicule supprimé va dans **Moi →
  Corbeille**, avec tout ce qui lui appartient (photos, documents, participants,
  dates modifiées, carnet, échéances). « Remettre » ou effacer pour de bon ; après
  30 jours, le ménage de chaque heure efface.
- **Choix** : les lignes sont copiées en JSON dans la table `corbeille`
  (migration 0074), puis vraiment supprimées. Écarté : une colonne « supprimé »
  sur chaque table, que chaque requête devrait penser à filtrer (un oubli
  montrerait une note supprimée).
- **Remise** : l'ancien numéro est repris s'il est libre. Un lien vers autre
  chose (catégorie, opération du budget, garage…) n'est refait que si c'est
  toujours la même ligne : la date de création est comparée, car SQLite redonne
  les numéros libérés.
- **Droits** : une note privée n'est vue que par son auteur ; le reste, par les
  parents. Une note cachée par sa catégorie « Parents seulement » reste cachée,
  même si la catégorie a disparu entre-temps.
- **Fichiers** : gardés avec l'élément (`corbeille_fichiers`), comptés dans les
  2 Go de la famille. Membre qui part : sa corbeille privée est effacée.
- 300 éléments par membre au plus (les plus anciens partent).
- Module : `AjouterCorbeille` décrit ses tables ; `Jeter` remplace la suppression.
- Tâches : ajoutées le 22/12 (SPEC « Absences, école, sondages… »).
- Pas concernés : projets, animaux, garanties, papiers, photo retirée
  seule, contact réuni avec un autre (fusion).

## Recettes complètes (21/12/2026)
- Chaque recette a sa **fiche** (`/menus/recettes/voir`) : photo, temps total,
  ingrédients, étapes, « Prévoir ce plat ». La liste ne montre que des lignes.
- **Nombre de personnes** (`recettes.personnes`, `repas.personnes`, migration
  0073) : − / + sur la fiche, les quantités sont recalculées par le serveur et
  arrondies (jamais 1,37 œuf). Une ligne sans quantité ne change pas. Le repas
  prévu garde son nombre, et les courses reçoivent les quantités adaptées.
- **Reprendre la recette d'un site** (adresse collée, ou « Partager » du
  téléphone) : le serveur lit les données « schema.org/Recipe » que les sites de
  cuisine mettent dans leurs pages (`encoding/json`, sans dépendance). Pas de
  lecture du texte de la page : un site sans ces données est refusé avec un
  message. Lien du site gardé sur la fiche.
- **Protection** : paquet `internal/dehors`, commun avec les agendas externes
  (adresses du réseau interne refusées, y compris après redirection ou par le
  DNS). Une lecture à la fois, page de 4 Mo et photo de 8 Mo au plus, 15 s.
- **Photo** : redessinée en JPEG (données cachées retirées). WebP non lu (pas
  dans la bibliothèque standard) : la recette est reprise sans photo.

## Prix aux courses (21/12/2026)
- Prix facultatif (crayon d'un produit), pour un seul ; quantité avec une unité
  (« 500 g ») : prix de la ligne. Retenu avec le produit (`produits_connus.prix`),
  repris à l'ajout suivant ; champ vidé : oublié. Migration 0071.
- Total estimé en haut de la liste (nombre de produits sans prix indiqué) ;
  rien n'est montré tant qu'aucun prix n'est saisi.
- « Mettre au budget » (parents, dès qu'un produit est pris) : montant rempli
  avec le total des produits pris, à corriger d'après le ticket ; dépense
  « Courses » du compte commun à la date du jour, produits pris retirés au
  choix. « Annuler » défait les deux. Double envoi bloqué 10 s.

## Essai de restauration (21/12/2026)
- Une fois par semaine, après la sauvegarde de la nuit : elle est restaurée
  dans `sauvegardes/essai` (même code que `-restaurer`), ouverte, mise à jour,
  puis effacée. Après un échec, nouvel essai la nuit suivante.
- Avec S3 : la copie est aussi retéléchargée et déchiffrée. Une clé S3 sans
  droit de lecture (403) n'est pas une panne : seule la copie locale compte.
- Résultat dans Ma famille → Serveur. Échec (essai ou sauvegarde) : notification
  aux parents le matin (jamais la nuit), serveur d'une seule famille seulement.
- Place : le temps de l'essai, une à deux fois la taille de la base. Les
  photos ne sont pas relues.

## Sauvegarde hors de la maison (S3) (20/12/2026)
- Facultatif (`FC_S3_*`, voir `.env.exemple`). Après la sauvegarde de nuit,
  la base est compressée (gzip rapide), **chiffrée** puis déposée dans un
  compartiment compatible S3 (Scaleway, OVH, Backblaze B2, MinIO…), nommée
  `familycocon-AAAA-MM-JJ-HHMM.db.gz.fcsav`. Résultat montré aux parents
  (carte Serveur de la page Famille) et au journal.
- Chiffrement repris de mirador-stack (`internal/server/sauvegarde/chiffre.go`) :
  AES-256-GCM par segments de 64 Kio, clé dérivée (HKDF-SHA256) de
  `FC_SAUVEGARDE_CLE` (32 octets, `openssl rand -base64 32`) et d'un sel
  par fichier ; un fichier coupé, modifié ou une mauvaise clé sont
  détectés. Clé **obligatoire** dès que S3 est réglé : les données de la
  famille ne partent jamais en clair.
- Relire une copie : `familycocon -dechiffrer FICHIER` (seule la clé est
  nécessaire, machine neuve comprise) donne un `.db` pour `-restaurer`.
- **Pas de dépendance** : la signature AWS SigV4 est écrite avec la
  bibliothèque standard (~60 lignes, testée sur l'exemple publié par AWS).
  Le SDK AWS (utilisé par mirador-stack) ajouterait plusieurs Mo au binaire
  pour une seule requête PUT.
- **SFTP écarté** : il faudrait `golang.org/x/crypto/ssh` et `pkg/sftp`
  (~2 Mo de binaire). Pour un NAS : MinIO (S3), ou rclone sur l'hôte qui
  copie le dossier `sauvegardes/` (photos comprises).
- Les photos jointes ne partent pas chaque nuit (trop lourdes) : elles
  restent copiées dans `sauvegardes/pieces` (rclone possible).
- **Modèle de menaces** :
  - fuite chez l'hébergeur S3 : fichiers chiffrés, clé jamais envoyée ;
  - serveur FamilyCocon compromis qui veut détruire les copies : rien
    n'est jamais effacé à distance → donner à la clé S3 le **seul droit
    d'écrire** et régler la durée de conservation sur le compartiment ;
  - secret S3 : seulement dans l'environnement, jamais au journal ni dans
    l'interface ; la requête n'envoie qu'une signature HMAC ;
  - perte de `FC_SAUVEGARDE_CLE` = copies illisibles : la garder ailleurs
    (gestionnaire de mots de passe), dit dans `.env.exemple`.

## Revue des bugs (20/12/2026)
Relecture du code et parcours de toutes les pages dans Chromium (iPhone
simulé), puis correction des bugs trouvés (un test par correction quand
c'est possible). Choix faits :

**Données et départs**
- Papier supprimé : ses pièces jointes sont détachées (déclencheur, migration
  0069) puis effacées par le ménage, comme les autres modules.
- Membre qui quitte la famille : ses mesures de santé et les documents de sa
  fiche santé sont effacés ; ses papiers restent, avec son nom écrit comme
  titulaire (migration 0069 pour les départs déjà faits).
- Journal « Ce qui s'est passé » : vidé de plus de 7 jours par le ménage de
  chaque heure (avant : seulement quand la famille écrivait une nouvelle).

**Modules**
- Carnet (pleins) : un plein sans kilométrage (ou un plein partiel au
  kilométrage trop bas) compte ses litres dans la consommation suivante.
- Santé : 996 mm s'écrit « 1,00 m » ; NaN, Inf et nombres énormes refusés ;
  une taille de 1 à 199 mm est refusée (elle se note en centimètres).
- Papiers : modifier un papier sans changer sa fin ne recrée pas ses
  échéances.
- Projets : l'auteur d'un projet privé peut le supprimer, lui et ses étapes.
- Tâches : rappel avec une date sans heure refusé (message clair) ; l'ajout
  rapide depuis « Mes privées » crée une tâche privée.
- Notes : pas de rappel envoyé si le module Notes est coupé. Cocher une case
  donne la nouvelle version de la note (`data-version`) : le formulaire
  « Modifier… » est relu (sauf saisie en cours), plus de faux « quelqu'un
  vient de modifier ».
- Argent de poche : les versements en retard sont rattrapés (12 au plus),
  à la bonne date (31 janvier → 28 février → 31 mars) ; changer la règle ne
  repaie pas ; la date du prochain versement est proposée, pas avant
  aujourd'hui. « Une mission pour un enfant » caché aux enfants dans
  « Ajouter ». Nouvelle mission : l'enfant est coché s'il est seul.
- Échéances d'un papier : pas de carnet (coût, km, note) sur ces fiches.
- Import CSV : séparateur choisi d'après la ligne de titres (une virgule dans
  les libellés ne trompe plus) ; colonnes débit/crédit et solde devinées
  sans titres ; réimporter le même relevé n'ajoute rien, même deux
  opérations identiques le même jour (comptées, et « déjà importées » dit).
- Agenda : annuler une fois valide la date avec la vraie liste des fois ;
  une fois annulée ne se modifie pas ; la limite de 200 exceptions ne
  bloque pas la modification d'une fois déjà changée. Boutons du bas de
  l'agenda qui se chevauchaient.
- Menus : choisir un autre plat après l'envoi des courses permet de renvoyer
  ses ingrédients.
- Courses : renommer un produit en un autre de la liste les réunit ;
  déplacer ou « remettre » vers une liste qui l'a déjà réunit les quantités ;
  « liste pleine » seulement si un produit est vraiment ajouté.

**Agendas externes (.ics)**
- COUNT compté sur les vraies fois (jours cochés, 1er lundi du mois).
- BYMONTH (certains mois) et BYMONTHDAY (autre jour) : règle non suivie
  (première fois seulement), sauf s'ils redisent la date de la première fois.
- « Le dernier vendredi » (-1FR) : suivi seulement si la première fois est
  un 5e vendredi (l'agenda dit alors « le dernier ») ; un rang qui n'est pas
  celui de la première fois n'est pas suivi.
- Un seul jour (BYDAY=TU) autre que celui de la première fois : « certains
  jours » (avant : le jour de la première fois).
- UNTIL est un instant : la fois du dernier jour, si elle commence après,
  n'en fait pas partie.
- Série non suivie : sa première fois, déplacée (RECURRENCE-ID) ou annulée
  (EXDATE), n'est plus montrée en plus.
- Journée entière avec DURATION : comptée en jours de calendrier (changement
  d'heure).
- Relecture en fond protégée contre une panique ; « 10 agendas au plus »
  affiché même quand le formulaire est caché.
- **Limite** : une série écrite en heure UTC (« …T080000Z ») garde l'heure
  locale de sa première fois toute l'année (en été, une heure d'écart
  possible). Les logiciels courants écrivent un fuseau (TZID) : pas touché.

**Interface (app.js, CSS)**
- Lien suivi vers une autre page : la page s'ouvre en haut (la position est
  gardée après un formulaire envoyé).
- Ajout rapide (`data-vider`) : la saisie reste si le serveur refuse.
- Rechargement automatique (`data-maj-prudent`) : un bloc que le serveur
  envoie déjà ouvert ne le bloque plus (sauf saisie dedans) ; l'espace
  enfant est protégé aussi.
- Éditeur des notes : plusieurs photos gardent leur ordre ; Entrée au milieu
  d'une case cochée ne coche pas la nouvelle ; Maj+Entrée fait une nouvelle
  ligne (un saut dans la ligne était perdu à l'enregistrement).
- Courses : une case cochée quand le serveur répond 502 est gardée et
  renvoyée ; après l'impression, les rayons repliés le redeviennent.
- Lecteur de codes-barres : plus d'attente sans fin si son module ne se
  charge pas (la photo part au serveur).
- Safari avant 16 : `requestSubmit` remplacé.
- Mode sombre : texte et coches lisibles sur les couleurs de module ;
  bande « hors ligne » sous l'en-tête ; en-tête qui ne déborde plus (nom
  coupé avec « … », 4 visages au plus sur petit écran) ; « … » au bout des
  segments trop longs.
- Accueil : toutes les tuiles masquées → les blocs du jour et « Organiser
  l'accueil » restent. « Ce qui s'est passé » : pas de lien vide.
- S3 réglé avec `FC_SAUVEGARDE_HEURE=non` : rien ne part ; dit au démarrage
  (journal) et sur la page Famille.

**Non changé (choix)**
- Tâches à tour de rôle : changer la répétition redistribue les tours (le
  tour suit le numéro de la fois dans la nouvelle règle).
- Éditeur riche : la limite de 10 000 caractères est vérifiée par le serveur
  (message clair), pas pendant la frappe.

## Revue des bugs et de la sécurité (21/12/2026)
Relecture de tout le code et parcours de toutes les pages dans Chromium
(320, 390 et 1280 px ; clair et sombre ; parent et enfant). Aucune migration,
aucune dépendance ajoutée. Choix faits :

**Sécurité**
- Agendas externes (.ics) : le calcul d'une série lointaine est direct (avant :
  une boucle par fois) ; dépliage des lignes, dates annulées (500 par série,
  10 000 en tout) bornés. Un fichier piégé ne bloque plus le serveur.
- Flux .ics de la famille : 6 000 fois au plus, les plus proches
  d'aujourd'hui ; écrit au fil de l'eau.
- Courriels .eml : en-têtes et balises énormes ignorés (mémoire).
- Sauvegarde S3 : une redirection est refusée (la sauvegarde et sa signature
  ne partent pas vers un autre serveur).
- Catégorie réservée aux parents supprimée : ses notes et ses tâches restent
  réservées aux parents (avant : visibles des enfants).
- Liste des parents illisible (erreur de base) : personne n'est prévenu
  (avant : une annonce pouvait partir à toute la famille).
- Note : la catégorie proposée par l'adresse (`?categorie=`) est vérifiée ;
  la note et sa catégorie sont écrites dans la même transaction.
- Fichiers effacés seulement quand la transaction a réussi
  (`ApresTransaction`).
- Texte lu d'un ticket (OCR) absent : réponse jamais gardée en cache.

**Agenda et tâches**
- Changement de fuseau : les journées entières restent le même jour ; un
  événement à une heure précise garde son instant (choix).
- Événement qui ne se répète plus : ses exceptions sont effacées. Rappel
  changé : il est renvoyé au nouveau moment.
- Séries .ics du 29 au 31 du mois et du 29 février : les mois sans ce jour
  sont sautés ; BYDAY suit le fuseau d'origine.
- Tâche déjà cochée : le vrai prénom est affiché. Filtre sur un membre
  parti : toutes les tâches. Emoji deviné sur des mots entiers.

**Budget, abonnements, projets**
- Relevé : tabulations, colonne « Débit/Crédit » unique, « Valeur » (date ou
  montant) ; les lignes au-delà de 400 sont annoncées.
- Opération arrêtée alors qu'une fois attend « C'est passé » : bien finie.
- Prochain prélèvement après la date de fin : refusé, avec la date.
- Projet terminé : ses étapes ne sont plus « en retard ».

**Véhicules, garanties, santé, contacts**
- Kilométrage du carnet corrigé ou supprimé : le compteur suit.
- Consommation : part toujours d'un plein complet.
- Photos : tournées dans le bon sens (EXIF, `internal/photo/orientation.go`).
- Carnet de contacts fermé : le garage, l'assureur ou le vétérinaire déjà
  notés sont gardés. Garantie corrigée : son échéance faite ne revient pas.
- Fusion de deux contacts : aucun numéro ni aucune note perdus.
  « +33 (0)6 » s'appelle correctement.

**Menus, courses, notes, enfants**
- Menu renvoyé vers les courses : seule la différence de quantité est
  ajoutée ; les repas passés sont ignorés.
- Notes : adresses avec « _ » ou « * » intactes, pas de lien dans un lien.
- Mission « une fois » marquée pas faite : archivée le lendemain. Argent de
  poche : le jour de départ (le 31) est gardé, pas de double versement.
- Code-barres Code 128 : les espaces sont gardés.

**Interface**
- Agenda et onglets lisibles à 320 px ; prénoms sous le titre sur téléphone ;
  impression toujours en clair ; bouton de choix d'un fichier dessiné ;
  majuscules au milieu d'une phrase corrigées ; singuliers (« 1 an »).
- Formulaire envoyé par hx-boost : la page entière revient (`EstFragment`).

**Double envoi et suppression**
- Virement, opération qui revient, abonnement : le même envoi par la même
  personne dans les 10 secondes n'est écrit qu'une fois (`CreerUneFois`),
  comme les opérations simples.
- Véhicule, animal… supprimé : ses dépenses déjà au budget y restent
  (l'argent a été dépensé, les totaux passés ne bougent pas) ; la question
  posée avant de supprimer le dit.

**Non changé**
- Relevé CSV avec des guillemets mal fermés : lu au mieux.

## Affichage : 6 améliorations (21/12/2026)
- **Accueil** : « Aujourd'hui », puis « Tâches du jour », puis « À venir » (avant :
  en premier). « À venir » montre 3 lignes et tout ce qui tombe aujourd'hui ou
  demain ; le reste (20 au plus) derrière « Voir les N autres ».
- **Courses** : un seul champ en haut ; « Nouvelle liste » en bas de page.
- **Tâches** : « Filtrer » est un bouton, avec le nombre de filtres actifs.
- **Menus** : la semaine d'abord, l'envoi aux courses après.
- **Agenda, tablette** : prénoms sous le titre quand la place manque (jusqu'à
  999 px).
- **Taille du texte** (Moi → Affichage) : normale, grande (112,5 %) ou très
  grande (128 %), par appareil (cookie `fc_pref_texte`, attribut `data-texte`).

## Agenda : vacances scolaires et jours fériés (21/12/2026)
- Un parent choisit la zone (A, B, C, Corse) et les jours fériés (France,
  Alsace-Moselle, aucun) dans Agenda → « Vacances, école, club… ».
- **Vacances** : le calendrier officiel (.ics) du ministère, publié en données
  ouvertes (`fr.ftp.opendatasoft.com`), lu comme un agenda externe (mêmes
  protections, relu toutes les 6 h). Choix : pas de dates écrites dans le code,
  qui seraient à refaire chaque année. Le serveur doit donc pouvoir sortir en
  https vers cette adresse, mais seulement si une zone est choisie.
- Genre « vacances » (`agenda_abonnements.genre`, migration 0070) : montré en
  étiquette du jour (semaine, mois, date de l'accueil et du tableau de cuisine),
  jamais comme un événement ni dans le flux .ics de la famille.
- **Jours fériés** : calculés (Pâques : Meeus), sans internet
  (`familles.feries`, « france » au départ).

## Tâches : ajout rapide, retard, report, répétitions, sous-tâches (22/12/2026)
- **Quelle fois est en cours ?** Tout passe par `passageDuJour`
  (`internal/taches/echeance.go`) : liste, accueil, coche, rappels, agenda.
- **Date** : une tâche « une fois » peut avoir un jour sans heure
  (`date_rappel`). Jour passé et pas faite : bloc « En retard », en premier.
- **Importante** (`important`) : en tête de la liste, après les retards. Un seul
  niveau. Écartés : matrice, colonnes à glisser (trop lourd pour une famille).
- **Répétitions en plus** (tâches seulement, pas les missions) :
  `lemois:15:DATE`, `tous:10j:DATE`, `apres:3m:DATE` (« après la dernière
  fois » : l'échéance suit le jour où elle a été faite). Le 31 devient le
  dernier jour des mois plus courts, sans glisser ensuite.
- **Reporter** : « Ce soir » (rappel à 19 h, proposé jusqu'à 18 h 30),
  « Demain », « Ce week-end » ou « Lundi ». Tâche « une fois » : sa date change.
  Tâche qui revient : seule cette fois est décalée (`reporte_cle`,
  `reporte_au`, `reporte_heure`). Réservé à qui peut modifier la tâche.
- **Ajout rapide** (paquet `internal/phrase`) : jour, heure, répétition, « !! ». Prénom :
  « @Léa » partout ; sans @, seulement à la fin après un jour ou une heure
  (« Cadeau Léa » reste un titre). Dans le doute, le texte reste dans le titre.
  Ce qui a été compris est redit après l'ajout.
- **Sous-tâches** (`taches_etapes`, 30 au plus) : la coche garde la fois
  concernée, donc tout est à refaire à la fois suivante. Cocher tout ne coche pas
  la tâche.
- **Minuteur** (`/taches/minuteur`) : tout dans `app.js`, rien sur le serveur.
  Il continue si on change de page dans l'appli ; il ne peut pas sonner téléphone
  verrouillé ou appli fermée (limite du navigateur, écrite sur la page).
- Écartés : bouton « Fait » dans la notification et widgets du téléphone (pas
  possibles partout, surtout sur iPhone).
- Migration 0075.

## Habitudes (22/12/2026)
- Module `habitudes` (paquet `internal/habitudes`, migration 0076), activé pour
  tous au départ ; peut être masqué comme les autres.
- Chaque jour ou certains jours, 1 à 20 fois par jour, rappel facultatif (suit le
  réglage « Rappels » des notifications ; rien si c'est déjà fait).
- **Jours de suite** : un jour non prévu ne casse pas la série ; aujourd'hui pas
  encore fait non plus. Un oubli se corrige sur les 5 semaines montrées.
- **Qui voit** : chacun les siennes ; les parents aussi celles des enfants. Jamais
  dans « Ce qui s'est passé ». Effacées quand le membre part.
- Export JSON : ses habitudes et leurs jours, sous-tâches comprises.
- 20 habitudes au plus par personne. Aucune dépendance ajoutée.

## Tâches, agenda, habitudes : 8 ajouts (22/12/2026, 2e lot)
- **Reporter à une date au choix** : à partir de demain. Une tâche qui revient ne
  dépasse pas la veille de sa fois suivante (`limiteReport`), sinon deux fois
  se mélangent.
- **Rappel en avance** (`taches.rappel_avant`) : 15 min ou 1 h avant l'heure, ou la
  veille à 18 h (comme l'agenda). En plus du rappel du jour, une seule fois
  par jour et heure prévus. La veille ne sert à rien pour « chaque jour » : refusé.
- **Modèles** (`taches_modeles`) : une table à part, pour qu'un modèle ne soit jamais
  à faire ni rappelé. Titre, description, importante, sous-tâches ; 50 au plus
  par famille. Cinq idées toutes prêtes, écrites dans le code.
- **Dupliquer** et **modèle** ouvrent le formulaire déjà rempli : rien n'est
  écrit avant « Ajouter ». Pièces jointes et commentaires non copiés.
- **Visibilité gardée** : le modèle d'une tâche privée ou des parents l'est aussi.
  Un enfant ne copie pas une tâche cachée aux autres enfants (il ne peut pas
  choisir « Parents seulement », la copie serait vue de tous).
- **Commentaires** (`taches_commentaires`) : lus et écrits par ceux qui voient la
  tâche ; 100 par tâche, 500 caractères. Chacun retire les siens, un parent
  tous. Prévenus : qui doit la faire, qui l'a créée, qui a commenté (tâche pour
  tous : la famille).
- **Ajout rapide de l'agenda** : même lecture que les tâches (`internal/phrase`,
  option `Agenda`), plus « 14h-16h », « du 12 au 19 juillet » et un jour avec une
  répétition. Mêmes contrôles que le formulaire. Sans jour : refusé, la
  saisie reste. Une répétition que l'agenda n'a pas reste dans le titre.
- **Habitudes** : cochées depuis l'accueil (les siennes, prévues aujourd'hui, 5 au
  plus) et trouvées par la recherche.
- Export JSON : modèles et commentaires (sans ceux du privé des autres).
- Écartés : sons d'ambiance du minuteur (poids), statistiques poussées.
- Migration 0077. Aucune dépendance ajoutée.

## Absences, école, sondages, résumé du soir (22/12/2026, 3e lot)
- **Tâches dans la corbeille** : la tâche reste dans sa table (`active = 0`), car
  « Qui a fait quoi » en a besoin ; la corbeille n'en garde que le numéro
  (`corbeille.objet_id`). Sous-tâches, commentaires et pièces jointes attendent
  avec elle, et partent quand on l'efface (ou après 30 jours). Une tâche confiée
  à quelqu'un qui a quitté la famille revient « pour tous ». Une tâche privée n'est
  vue que par son auteur.
- **Résumé du soir** (`internal/appli/soir.go`) : coupé au départ, à activer dans
  Moi › Notifications. Entre 19 h et 21 h, une seule fois, selon les droits de
  chacun, 9 lignes au plus ; rien si demain est vide ; muet pendant les heures
  calmes. Un module y ajoute ses lignes avec `AjouterDemain`.
- **Absences** (`absences`, Agenda › Absences) : « 🧳 sans Paul » à côté de la date.
  Un parent note celles de tous, un enfant la sienne.
  - Tour de rôle : la personne absente **le jour où la tâche est à faire** est
    sautée. Son tour n'est pas décalé : à son retour, l'ordre est le même.
    « Passer à » saute aussi les absents (`taches_tours_passes.crans`).
  - Une tâche confiée à une seule personne ne change pas de mains.
  - Effacées un an après leur fin.
- **Emploi du temps** (module `ecole`) : pour chaque enfant, 80 cours au plus. Une
  famille dit « cette semaine est une B », le reste se compte de lundi en lundi.
  Masqué les jours de vacances et fériés si une zone est choisie dans
  l'agenda. Accueil et tableau de cuisine : la journée, puis celle de demain
  quand les cours sont finis. Chacun voit, l'enfant modifie le sien, un parent tous.
- **Sondages** (module `sondages`) : 2 à 10 réponses, une ou plusieurs par personne ;
  toucher vote, retoucher retire. Les votes sont visibles de tous. Terminé par
  son auteur ou un parent, ou tout seul après 30 jours ; 100 au plus par famille.
- **Conducteur d'une seule fois** (`evenements_conducteurs`) : une table à part des
  fois modifiées, pour suivre l'événement si son heure change. Compris par le
  rappel juste avant, le résumé du soir et la corbeille.
- **Recherche** : sous-tâches (☑️) et commentaires (💬) des tâches que l'on peut voir.
- Export JSON : absences, conducteurs, cours, semaines, sondages.
- Écartés : messagerie de famille (les téléphones en ont déjà une), position des
  membres (vie privée, pas possible en site web fermé), assistant IA (données
  envoyées dehors).
- Migration 0078. Les familles existantes reçoivent les deux modules ; ceux qui
  recevaient les nouvelles de l'agenda reçoivent aussi les sondages. Aucune
  dépendance ajoutée.

## Maison, santé, cadeaux, voyages, /metrics (22/12/2026, 4e lot)
- **Réserves** (module `reserves`) : nombre, endroit, date limite. « Fini » retire le
  produit et l'ajoute aux courses, sauf s'il en reste assez (voir « troisième tour »,
  29/12/2026) ; annulable : remis en réserve, il reste aussi aux courses. Dates limites dans « À venir ». Menus : un ingrédient en réserve est
  montré mais pas coché à l'envoi aux courses.
- **Compteurs** (module `compteurs`) : valeurs en millièmes. Un relevé ne peut pas
  reculer, sauf « compteur remplacé ». Alerte dès 1,5 fois l'habitude : la même période
  l'an dernier si elle est connue (sinon chaque hiver donnerait une alerte), sinon la
  moyenne des 3 périodes d'avant (2 au moins). Rappel aux parents un mois après.
- **Prêts** (module `prets`) : prêté ou emprunté, rappel le jour du retour ; un objet
  rendu est oublié après 2 ans.
- **Devoirs** (module `ecole`) : sans date, c'est pour le prochain cours de la matière
  (hors vacances). L'enfant voit les siens, un parent tous, pas les frères et
  sœurs. Résumé du soir, accueil, agenda. Effacés après 90 jours.
- **Sac de demain** : affaires notées sur le cours ; accueil, résumé du soir, et rappel à
  18 h tant que le sac n'est pas prêt (rien pendant les vacances ou une absence).
- **Médicaments** (module `medicaments`, **parents seulement**, comme Santé) : prises du
  jour, « si besoin », rappel à l'heure aux parents (rattrapé 15 min, une seule
  fois, pas si la prise est cochée). Le stock compte des prises ; « Racheter » 5
  jours avant la fin. Aucun conseil de dose.
- **Cadeaux** (module `cadeaux`) : la personne concernée ne voit ni qui a réservé, ni
  les idées surprises, jusqu'à « Offert ». Le tri est fait dans la requête SQL
  (`CadeauxVisibles`), utilisée aussi par la recherche et l'export. Les nouvelles
  vont à tous sauf elle. Quand elle retire une envie, les autres sont prévenus,
  réservée ou non : elle n'apprend rien.
  Limite : l'administrateur du serveur peut tout lire dans la base.
- **Voyages** (module `voyages`) : dates, voyageurs, réservations, valise, pièces jointes.
  Un parent gère, tout le monde fait la valise ; prix et budget vus des parents
  seulement. Une absence par voyageur (`absences.voyage_id`), refaite quand les dates
  changent. Une réservation peut écrire sa dépense au budget (catégorie Vacances) :
  supprimer la réservation supprime la dépense ; supprimer le voyage la garde.
- **`/metrics`** : format Prometheus écrit à la main (pas de dépendance), seulement si
  `FC_METRICS_JETON` est réglé (24 caractères au moins), sinon 404. Que des nombres,
  aucun nom.
- **Mémoire** : chaque page gardait une copie de tous les morceaux de gabarits. Elle ne garde plus
  que ceux dont elle se sert : 42 Mio au démarrage au lieu de 63. Un morceau
  inconnu empêche maintenant le démarrage (vu par les tests).
- Écartés : connexion unique (OIDC), météo, album photo, lien direct avec la banque.
- Migration 0079. Les familles existantes reçoivent les six modules (un parent peut les
  couper) ; ceux qui recevaient les nouvelles de l'agenda reçoivent aussi celles des
  cadeaux et des voyages. Aucune dépendance ajoutée.

## Liens entre modules, garde alternée, profils (22/12/2026, 5e lot)
- **Ranger les courses** (`/reserves/ranger`) : les produits pris passent dans les réserves,
  avec l'endroit proposé d'après le rayon, puis d'après la dernière fois
  (`reserves_memoire`, 1000 par famille). Le produit reste sur la liste, marqué
  `range_le` : il peut encore passer au budget. Le décocher enlève la marque.
- **Code-barres d'une réserve** : même scan que les cartes de fidélité. Le nom est
  demandé la première fois, puis retenu. Rien n'est cherché sur Internet (depuis le 26/12/2026 :
  Open Food Facts en option, voir « Cuisiner ce qu'on a, moins jeter »).
- **Garde alternée** (page Absences) : un enfant, un jour de changement, une semaine sur
  deux, semaines échangeables. Les semaines sont calculées, jamais écrites :
  elles sont rendues comme des absences, donc l'agenda, les tâches à tour de rôle, les
  menus (« sans Léa ») et le sac suivent. Le jour du changement compte à la maison.
- **Cadeaux ↔ anniversaires** : rappel 3 semaines puis 1 semaine avant, à tous sauf à la
  personne fêtée.
- **Valise reprise** d'un autre voyage, tout décoché.
- **Coût des compteurs** : prix d'une unité (facultatif, en dix-millièmes), coût estimé
  sans l'abonnement.
- **Liste de médicaments à imprimer** (parents), pour le médecin.
- **Profils de modules** (Ma famille) : cinq choix tout prêts. Un module coupé garde
  ses données.
- Écartés : reconnaissance des produits par Internet (revu le 26/12/2026 : en option, coupée par défaut),
  et l'assistant IA, analysé le 22/12.
  Peu cher (moins de 1 $ par mois avec un petit modèle), mais les données de la famille
  sortiraient de la maison (pas de choix « Europe » chez le fournisseur regardé) ; en local, il
  demande plusieurs Go de RAM contre 50 Mio pour toute l'appli. L'ajout rapide
  et le lecteur de tickets couvrent déjà l'essentiel. S'il revenait un jour : coupé
  par défaut, clé de la famille, réservé aux parents, jamais Santé, Médicaments,
  Papiers ni ce qui est privé, et toujours une validation avant d'écrire.
- Migration 0080. Aucune dépendance ajoutée.

## Revue des bugs (22/12/2026)
Relecture de tout le code ; un test pour presque chaque correction.

Corrigé, le plus gênant d'abord :
- **Confirmations perdues** : dans les blocs qui se rechargent, « Supprimer », « Offert »… agissaient
  sans demander (voir le correctif v0.5.1).
- **Vie privée** : quand un membre part, le texte de ses tâches privées est effacé.
- **Médicaments** : modifier un traitement ne remet plus l'ancien stock ; décocher une prise
  d'une boîte vide n'ajoute plus rien ; une prise de la veille se coche jusqu'à 4 h.
- **Doubles envois** (deux téléphones, réseau lent) : une seule ligne pour le budget, l'argent
  de poche, le carnet, « C'est fait » et « Reporter ».
- **Ajout rapide** : « mardi 29 décembre », « samedi soir », « tous les soirs » sont compris ;
  dans le doute, aucune date n'est inventée.
- **Tâches** : rappels en avance avec le bon jour, tâche faite en avance, « Ce soir » dans l'agenda.
- **Agenda** : conducteur d'une fois déplacée ou annulée ; un agenda externe n'est réécrit que
  s'il a changé (`empreinte`).
- **Menus** : un repas adapté garde ses quantités et la recette n'est pas recomptée.
- **Voyages** : modifier un voyage fini garde ses absences. **Compteurs** : supprimer le
  relevé « neuf » ne donne plus une consommation négative. **Sondages** : la fin est dite une
  seule fois, sans attendre un enfant à qui le module est caché. **Cadeaux** : chacun
  peut retirer une envie de sa liste. **Étoiles** : une mission validée montre celles gagnées.
- **Sauvegarde** : si la copie des photos échoue, elle n'est plus dite réussie et les
  parents sont prévenus. Les fichiers provisoires de plus d'une heure sont effacés.
- **Pages ouvertes** : une note ou un formulaire en cours n'est plus perdu quand un
  autre membre change un réglage ; une liste à cocher suit les autres téléphones.
- **Notifications** : une par rappel, texte coupé proprement ; les réglages d'un module
  désactivé sont gardés.

Optimisé : tâches à rappeler lues par un petit index (lecture faite chaque minute) ; tuile et bloc
de l'accueil partagent la même lecture (`MemoRequete`) ; habitudes, dernières prises et papiers
en une requête au lieu d'une par ligne.

Laissé tel quel : quelques petites lectures en double (budget, école), sans effet
visible à l'échelle d'une famille.

## 6e lot (22/12/2026) : frais, nounou, allergies, tailles, Wi-Fi, entretien
- **Frais** (module `frais`, parents) : un frais de santé est payé, puis la Sécu et la mutuelle
  remboursent, chacune en une ou plusieurs fois. Rappel au bout d'un mois sans rien.
  « On n'attend plus rien » le ferme. Chaque ligne peut s'écrire au budget commun.
- **Frais partagés** (même module, `/partages`) : avec l'autre parent, un pourcentage chacun, qui a payé
  quoi, un seul solde (« Papa de Léa vous doit 40 € »). La part est notée sur chaque ligne : la
  changer ne touche pas aux anciennes. Relevé par année, à imprimer (PDF) ou en CSV.
- **Nounou** (module `nounou`, parents) : « Arrivée », « Départ », total du mois, relevé. **Aucun calcul de
  paie** : trop de règles, et une erreur coûterait cher.
- **Allergies dans les menus** (`internal/allergies`) : un champ par membre dans la fiche urgence,
  plus ce qui est écrit dans « Santé ». Alerte dans la semaine, le repas, la recette et les
  listes. L'appli **cherche des mots** (« beurre de cacahuètes » → arachide) : elle peut rater un
  produit ou se tromper, et le dit partout (« lisez toujours les étiquettes »).
  Un membre absent est surveillé aussi : mieux vaut une alerte de trop.
- **« Pas mangé depuis longtemps »** (Menus) : six plats de la famille au plus, pas prévus depuis trois
  semaines ni à venir, les ❤️ d'abord puis les plus anciens. Aucune idée ne vient d'Internet.
- **Tailles et pointures** (`/tailles`, socle) : lues par tous, chacun écrit les siennes, un parent toutes.
  Montrées dans Cadeaux, lien depuis Courses. Pour un enfant, « ça a pu changer » après six mois.
- **Wi-Fi des invités** (`/wifi`, socle) : QR code fait par `rsc.io/qr` (déjà là pour la double
  authentification). Les parents l'écrivent, toute la famille le voit. La clé est en clair dans la
  base (il faut pouvoir l'afficher), jamais dans les logs ni dans l'export. Conseil
  affiché : y mettre le réseau « invités » de la box.
- **Entretien de la maison** (`/taches/maison`) : 15 lignes à cocher, qui deviennent des tâches « N mois après la
  dernière fois ». Première fois étalée, un samedi chacune. Délais d'usage, modifiables ; la notice de
  l'appareil passe avant. Chaudière et ramonage restent dans Prestataires.
- **Corrigé au passage** (Menus) : les ingrédients tapés juste après le nom du plat étaient effacés
  par la réponse du serveur ; le texte et le curseur sont gardés.
- Écartés : plantes à arroser, films et livres à voir, temps d'écran, paie de la nounou.
- Migration 0081. Aucune dépendance ajoutée.

## 7e lot (22/12/2026) : baby-sitter, poubelles, colis, rangement, papiers d'école, croissance
- **Lien pour la baby-sitter** (`/urgence/soiree`, socle, parents) : une page lue **sans compte**, avec la fiche
  urgence, les consignes du soir et, au choix, le programme des enfants, leurs médicaments et le Wi-Fi.
  - Sécurité : jeton de 256 bits, montré une seule fois, seule son empreinte est en base. Durée de 12 heures à
    7 jours, bouton « Couper », et arrêt si le parent qui l'a fait n'est plus parent ou quitte la famille. Page en lecture seule,
    `no-store`, `noindex`, `no-referrer` ; jeton absent du journal et de l'export ; rien gardé sans réseau.
  - Le programme ne montre que ce qui concerne un enfant ou toute la famille : jamais les rendez-vous d'un parent
    seul, ni les agendas externes. Chaque module donne ses lignes (`AjouterProgramme`).
  - Médicaments : une prise cochée est « déjà donné » ; une prise pas cochée depuis plus de deux heures dit de demander
    aux parents (pas de double dose). « Ouvert à 19:12 » peut venir de l'aperçu d'une messagerie.
- **Poubelles** (module `poubelles`) : un bac, son jour, son rythme (chaque semaine, paires, impaires, une sur deux
  depuis une date, le 1er… ou dernier du mois) et ce qui change un jour férié. Une année à 53 semaines (2026) casse
  « paires / impaires » : « une sur deux depuis une date » continue sans trou. Rappel la veille à l'heure choisie, à
  une personne ou aux parents, sauf si le bac est coché « sorti » ; une personne absente est remplacée par les parents.
  Rien n'est lu sur le site de la commune.
- **Colis** (module `colis`) : quoi, d'où, où le retirer, avant quand, code de retrait, lien de suivi (seulement gardé). Une
  « surprise » n'est vue que par qui l'a notée, partout (liste, recherche, rappels, export).
- **Où c'est rangé** (module `rangements`) : un objet, un endroit ; ajout de plusieurs objets d'un coup, tout un endroit
  déplacé d'un geste (cartons). Un parent peut cacher une ligne aux enfants.
- **Papiers à rendre** (École) : rappel une semaine avant et le jour même aux parents, et la veille à 18 h aux parents et à l'enfant.
- **Croissance** (Santé) : la taille et le poids étaient déjà notés ; deux courbes en plus, **sans courbe médicale de
  référence**. Rappel aux parents six mois après la dernière note des tailles de vêtements, et message sur la fiche au-delà
  de 4 cm de plus (seuil choisi sans source).
- Écartés : suivi automatique des colis, courbes médicales, mots de passe de la famille, arbre généalogique.
- sqlc ne remplace pas non plus `sqlc.arg()` dans un `ORDER BY` : la requête échoue à l'exécution.
- Migration 0082. Aucune dépendance ajoutée.

## 8e lot (22/12/2026) : tri des modules, fêtes, activités, covoiturage, inventaire, souvenirs
- **Faire le tri** (`/famille/tri`, socle, parents) : l'appli a beaucoup de modules. On note le dernier jour où quelqu'un
  a ouvert chacun (`modules_usage`, une écriture par jour et par module au plus ; ni qui, ni combien de fois). Les modules vides et pas
  ouverts depuis 30 jours sont cochés ; ceux qui contiennent quelque chose sont montrés après 90 jours, jamais cochés,
  car leurs rappels s'arrêteraient. Rien n'est masqué tout seul, rien n'est effacé. L'accueil en parle à partir de
  trois modules, et plus pendant 90 jours après un tri ou un « Plus tard ».
- **Fêtes** (module `fetes`) : un goûter, ses invités, qui vient. Un lien (et un carton avec QR code) permet de répondre
  **sans compte**, avec une allergie, un numéro et un mot.
  - Sécurité : jeton de 256 bits, arrêt le lendemain de la fête, bouton « Couper ». La page ne montre jamais la liste des
    invités. `no-store`, `noindex`, `Referrer-Policy: same-origin` (avec `no-referrer`, un téléphone sans `Sec-Fetch-Site`
    verrait sa réponse refusée) ; jeton absent du journal et de l'export. Contrairement au lien de la
    baby-sitter, le jeton est en clair dans la base : il faut pouvoir le remontrer et réimprimer le carton.
  - Une réponse complète un invité du même nom qui n'a pas répondu ; sinon elle s'ajoute, jamais elle n'écrase
    (« en double ? »). 20 envois par quart d'heure et par adresse, 80 invités par fête.
  - Allergies, numéros et mots : lus par les parents seulement, effacés un mois après la fête (et l'invité le lit sur la page).
- **Activités** (module `activites`, dans `internal/foyer`) : club, séances, équipement, prix (parents). Réinscription, certificat
  médical, cotisation et assurance sont des échéances comme les autres ; les papiers se joignent à la fiche. Aucune règle
  sur le certificat médical n'est affirmée : elle change selon l'âge et le sport. Une activité arrêtée n'a plus de rappel.
- **Covoiturage** (module `covoiturage`) : deux à six familles, une semaine ou un jour chacune, retour par la suivante en option.
  Vacances et jours fériés ne comptent pas dans le tour. Un seul trajet se change sans décaler la suite ; « Le tour est
  décalé ? » le fait repartir. Rappel aux parents la veille à 19 h quand c'est à nous. Lien de lecture pour les autres
  familles (un an, à couper) : ni numéro, ni note. À ne pas confondre avec « qui emmène » de l'agenda, qui reste dans la famille.
- **Inventaire** (module `inventaire`, parents seulement) : par pièce, une photo réduite à 900 pixels, prix, numéro de série, facture jointe,
  page à imprimer. Reprend les achats de Garanties, une seule fois chacun.
- **Souvenirs** (module `souvenirs`) : mots drôles, premières fois, bons moments, avec l'âge de l'enfant. L'accueil les ressort le même
  jour, les années d'après. Du texte seulement : les photos restent hors de l'appli.
- Écartés : aide aux impôts, suivi d'un bébé, commande vocale.
- Migration 0083. Aucune dépendance ajoutée.

## Mises à jour des dépendances (22/12/2026, v0.13.1)
- `modernc.org/sqlite` 1.63 → 1.64 : même SQLite, lecture des lignes plus rapide avec Go 1.27. Ni migration, ni changement de code.
- `github.com/boombuler/barcode` 1.1.1 → 1.2.0 : corrige des codes PDF417 illisibles quand le texte de la carte contient de la ponctuation.
  Vérifié en relisant les images des sept formats dessinés par cette bibliothèque avec un autre décodeur (zxing).
- `golang.org/x/crypto` 0.59 → 0.62 : surtout du SSH, que l'appli n'utilise pas (elle ne prend qu'Argon2id et ce dont il a besoin).

## Notes : classement de la liste (23/12/2026)
- Avant : tout était mélangé sous « Les autres », et l'ordre se lisait de haut en bas puis colonne par colonne
  (les dates semblaient dans le désordre).
- Les épinglées restent en haut. Dessous, **un groupe par catégorie** (ordre alphabétique, comme les filtres), puis
  « Sans catégorie ». Toucher le titre montre cette catégorie seule. L'étiquette, qui répéterait le titre, est retirée
  des cartes dans ces groupes.
- « 🗂️ Affichage » (replié, comme « Filtrer » des tâches) : « Classer par » catégorie ou date (7 derniers jours,
  30 derniers jours, plus anciennes), et le filtre « Voir » qui prenait deux lignes en haut de la page. Le classement est gardé
  par l'appareil (cookie `fc_pref_notes_tri`).
- Famille sans catégorie : par date. Une catégorie choisie ou une recherche : pas de groupes, de la plus récente à la plus ancienne.
- Cartes en lignes (grille CSS) : de gauche à droite, même hauteur sur une ligne, 7 lignes de texte au plus (9 avant).
- Code : `internal/notes/classement.go`. Ni migration, ni requête ajoutée, ni dépendance.

## Listes mieux classées : garanties, recettes, tâches, souvenirs, abonnements (23/12/2026)
- **Garanties** : celle qui finit le plus tôt d'abord, puis celles sans date. Les finies sont repliées en bas
  (« 🏁 Garanties finies »), la plus récente d'abord. Exception : une garantie finie dont une autre échéance (entretien, détartrage)
  est proche ou en retard reste en haut.
- **Recettes** : recherche dans les noms et les ingrédients (`?q=`, sans accents ni majuscules, gardée avec « Préférées »).
  Les préférées d'abord (une seule fois chacune), puis un titre par lettre à partir de 12 recettes. Le tri est fait en Go : SQLite
  rangeait « Épinards » après Z.
- **Tâches, « Les autres jours »** : « Certains jours » (sans date), 7 prochains jours, 30 prochains jours, et « Plus tard »,
  replié. S'il n'y a qu'un groupe, rien n'est replié. Un groupe ouvert le reste quand la liste se recharge (`data-garder-ouvert`).
- **Souvenirs** : l'année en titre, dans la liste et sur la page à imprimer (rien si tous sont de la même année).
- **Abonnements** : par catégorie, la plus chère d'abord, avec son total par mois ; une simple liste s'il n'y a qu'une
  catégorie, ou un seul abonnement dans chacune (depuis le 26/12/2026 : les communs puis les privés).
- Laissés tels quels, déjà bien rangés : courses, réserves, inventaire, contacts, prêts, frais, projets, budget, fidélité.
- Ni migration, ni requête ajoutée, ni dépendance.

## Tests plus rapides (23/12/2026)
- Chaque test rejouait les 83 migrations : la CI dépassait sa limite de 15 minutes. Elles sont jouées une fois par paquet de
  tests, puis chaque test part d'une copie de cette base (`internal/essai/bases`). Les migrations gardent leurs propres tests (`internal/base`).

## Revue des bugs (25/12/2026, v0.14.1)
Relecture de tout le code : 58 bugs trouvés et corrigés, avec un test pour presque chacun.

Le plus gênant d'abord :
- **Documents recyclés** : un voyage, une activité ou un objet supprimé laissait ses documents ; SQLite redonnant
  le numéro, ils réapparaissaient sur le suivant. Trois déclencheurs les effacent maintenant.
- **Allergies** : listes sur plusieurs lignes, « sauf », « mais toujours à… », cœliaque, APLV, une centaine d'aliments
  en plus, phrases sans le mot « allergie » (« ne supporte pas », « réaction à », « régime sans »). Dans le doute, l'alerte
  est donnée (une de trop vaut mieux qu'une oubliée). Un ingrédient raccourci à la reprise d'une recette est relu en entier
  dans la note de la préparation : l'alerte est partout (fiche, liste, idées, semaine).
- **Compte bloqué** (adresse de l'appli changée, clé perdue) : `familycocon -reinitialiser-mfa IDENTIFIANT` retire la
  double authentification d'un compte. Il faut l'accès au serveur ; rien n'est possible par le site.
- **Covoiturage** : les vacances passées sont gardées 25 mois (le tour se recompte depuis le premier jour). Ajouter ou
  enlever une famille fait repartir le tour d'aujourd'hui, sans changer les trajets passés.
- **Fuseau horaire changé** : les fois déplacées, « certains jours », les fins de série et la corbeille suivent.
- **Ancien membre** : ses événements restent dans l'agenda (« Ancien membre »), et l'agenda se modifie sans l'effacer.

- **Courses au magasin** : un produit touché est noté dans le téléphone **avant** l'envoi et n'en sort qu'une fois reçu.
  Réseau qui ne répond pas, page fermée, liste rechargée : rien ne se perd. Une entrée `fc-courses:…` de `localStorage` par
  case touchée : deux onglets ne s'effacent rien. Une action après l'autre, un seul onglet à la fois (`navigator.locks` en
  https, sinon un verrou dans `localStorage`) ; un envoi muet est refait après 10 s. La bande ne s'affiche que hors ligne ou après 3 s d'attente. Une case de plus de
  12 h n'est plus envoyée (elle recocherait un produit remis) : un message le dit.
- **Appareil partagé** : les copies hors ligne (courses, fiche urgence) sont effacées quand un autre membre se connecte, et
  sur la page de connexion. Les cases en attente gardent le nom de leur auteur.
- **Bouton « Retour »** : session finie ou page supprimée, on voit la connexion ou l'erreur, plus une page blanche. « Suivant »
  depuis la page « Pas de réseau » montre la bonne page (`js/hors-ligne.js`).
- **Voyages** : double envoi reconnu par la page (champ `vue`), pas par l'heure : deux billets identiques font deux lignes.

Par module :
- **Agenda, tâches** : tâche confiée à un enfant à qui le module est caché, les parents reçoivent le rappel ; date et répétition dans la même phrase, événement qui passait minuit, heure de rappel changée,
  garde alternée renommée.
- **Habitudes** : changer la règle ne réécrit plus les jours passés (`habitudes_avant`).
- **Véhicules** : une reprise Fuelio refaite ne remet pas un plein corrigé ou supprimé (`fuelio_lignes`) ; case « J'ai
  oublié de noter le plein d'avant », pour ne pas fausser la consommation.
- **Budget, frais, compteurs** : arrondis, doubles envois et échéances.
- **Courses, menus** : « 1,5 kg + 500 g » s'additionne ; un repas renvoyé n'ajoute que la différence ; « Semaine aux
  courses » laisse ce qui est en réserve, et le dit ; « 7 Up » reste « 7 Up ». Une quantité a 40 caractères au plus.
- **Reprise d'une recette** : personnes, durées et étapes mieux lues ; ce qui est coupé est recopié en bas et annoncé.
- **Garanties, médicaments, papiers** : l'entretien d'un achat hors garantie reste en haut ; « Racheter » reste affiché
  tant que la boîte est basse ; passeport rappelé 6 mois avant.
- **École** : un enfant absent n'est plus montré ; celui qui est chez l'autre parent garde ses propres cours.
- **Notes** : photos au bon endroit après la corbeille ; la recherche trouve « jean_dupont ».
- **Fêtes** : la réponse d'un invité pendant la saisie d'un parent n'est plus écrasée ; pas de double réponse.
- **Nounou** : départ touché par erreur, nuits du changement d'heure. **Contacts** : numéros et e-mails en trop gardés
  dans les notes.
- **Poubelles** : même règle pour l'enfant désigné ; un ramassage décalé ne tombe plus sur un autre jour férié.
- **Souvenirs** : « Ancien membre » ; le 29 février ressort le 28 les années sans 29.
- **Export complet** : cinq tables manquaient ; un test échoue maintenant si une nouvelle table est oubliée.

À savoir :
- Fuelio : une ligne corrigée ou supprimée **avant** cette version reviendra une fois, à la prochaine reprise.
- Covoiturage commencé il y a plus de 3 mois : le tour peut changer une fois (« Le tour est décalé ? » le remet).
- Migration 0084. Aucune dépendance ajoutée.
- Tests : un essai commencé dans les 30 dernières secondes avant minuit (Paris) attend le jour suivant (`internal/essai`).

## Budget plus simple (26/12/2026)
Demandé par l'utilisateur ; le compte commun et le budget perso restent tous les deux, à un geste l'un de l'autre.
- **Ajouter** : montant, libellé, budget (👥 commun ou 🔒 perso, celui ouvert en dernier est déjà choisi), 6 catégories.
  Ce sont les plus utilisées de ce budget depuis 6 mois (saisies à la main), complétées par les plus courantes ; les autres
  derrière « Voir toutes les catégories ». Une catégorie devinée d'après le libellé apparaît même si elle était cachée.
  Date, « Qui ? », répétition… : dans « Plus d'options », replié.
- **Le mois** : disponible et jauge, puis trois lignes à toucher pour le détail (Revenus, Prélèvements, Dépenses du
  quotidien), « Payé par », et les 5 dernières opérations. La liste complète et ses filtres : repliés, montrés dès 6 opérations.
- **Moins d'onglets** : Mois, Année (avec les 12 prochains mois), 🔎. Le reste dans « ⋯ » : opérations régulières,
  12 prochains mois, import d'un relevé, export CSV. Le virement vers le commun s'ouvre dans une fenêtre.
- **Mots** : « opérations régulières » partout, au lieu de « récurrences » ou « opérations qui reviennent ».
- Une requête ajoutée (`CategoriesUtilisees`). Ni migration, ni dépendance, ni changement des calculs.

## Grand écran (26/12/2026)
- À partir de 1200 px, les pages prennent la largeur de l'écran (2600 px au plus), au lieu de s'arrêter à 1080 px.
- Rien n'est simplement étiré : plus de tuiles par ligne, cartes côte à côte (2 colonnes, 3 dès 2000 px), listes
  sur 2 colonnes, rayons des courses et contacts sur 3 dès 1600 px. Une carte seule garde toute la largeur.
- **Colonnes serrées** : chaque carte se place sous la précédente, dans la colonne la moins haute (fin des grands trous).
  Une carte ouverte ou rechargée garde sa colonne. C'est un petit morceau de `app.js` ; sans lui, les trous reviennent, rien de plus.
- **Accueil** : les blocs du jour sur 2 colonnes, 3 dès 1600 px, à part des tuiles.
- **Formulaires** : champs côte à côte, autant que la largeur le permet ; un champ fait 640 px au plus, un texte long 1100 px.
  Barres d'ajout et de recherche : 900 px au plus.
- **Courbes** : le texte et les traits gardent leur taille quand la courbe s'élargit.
- **Barre du bas** : plus fine (56 px). Pas de barre à gauche : l'utilisateur n'en veut pas.
- **Fiche d'un véhicule** : le résumé tient sur une ligne ; pleins sur 2 colonnes. **Emploi du temps** : les jours prennent toute la largeur.
- Le reste est en CSS (bloc « Grand écran » de `app.css`, avec `:has()`). Un navigateur trop ancien pour `:has()` garde une colonne.
- Téléphone et tablette : inchangés, sauf un espace au-dessus de l'emploi du temps et le bouton « Document »
  du carnet d'entretien, aligné. Impression : inchangée.

## Cuisiner ce qu'on a, moins jeter (26/12/2026)
Demandé par l'utilisateur, d'après les fonctions de l'appli Kino Kitchen (ni nom, ni image, ni texte repris).
Beaucoup existait déjà : code-barres, liste partagée, courses sans réseau, « Je pars faire les courses », « Ranger les courses », prix.
- **À finir** : en haut des Réserves, les produits dont la date est passée ou dans les 3 jours, tous endroits réunis.
- **Ouvert** : « Je viens de l'ouvrir », à finir dans 1 à 7 jours. La date ne peut qu'avancer ; un seul est ouvert, les
  autres gardent la leur. **Congeler** : retire la date limite, note le jour. Aucun conseil de conservation : l'étiquette le dit.
- **🗑️ Jeté** (un à la fois, annulable) et **« Ce qu'on jette »** (`/reserves/bilan`) : 12 mois, nombre et valeur, d'après le
  dernier prix noté aux courses. « Fini » compte comme mangé. « Retirer » et « − » ne comptent pas. Gardé 2 ans (`reserves_sorties`).
- **Racheter quand il n'en reste que…** : ajouté aux courses une fois, quand ce nombre est atteint, toutes dates réunies.
  Retenu pour la prochaine fois.
- **Recettes « 🧊 Avec ce qu'on a »** : les recettes **de la famille** qui utilisent les réserves, celles qui sauvent un produit à finir
  d'abord, puis celles qui demandent le moins d'achats. Un produit à la date dépassée n'est jamais proposé. L'appli compare des noms
  (« crème » va avec « crème fraîche », pas « lait » avec « lait de coco »), pas des quantités.
- **Cuisiner pas à pas** : les ingrédients à sortir, puis une étape à la fois, en grand, écran allumé. Fait par le serveur, sans script.
- **Courses, plusieurs produits d'un coup** : « du pain, 1,5 kg de pommes et 6 œufs », tapé ou dicté au micro du clavier du
  téléphone. Pas de micro dans l'appli : le clavier le fait déjà. Un nom déjà connu avec une virgule n'est pas coupé.
- **Open Food Facts** (`FC_OPENFOODFACTS=oui`, **coupé par défaut**) : le nom d'un code-barres que la famille ne connaît pas. Le serveur
  envoie le numéro du code-barres, rien d'autre ; 12 demandes par minute au plus, 5 s d'attente. Le nom est proposé, à
  relire : des fiches sont fausses. Source écrite sur la page (licence ODbL).
- **Pas repris** : ticket de magasin vers les réserves (pas sans vrais tickets pour vérifier la lecture), liste manuscrite
  (le lecteur actuel lit mal l'écriture à la main), recettes d'un site anglais, prix des voisins (il faudrait un serveur
  commun), mascotte.
- **Heure des rappels** au choix de la famille, de 6 h à 18 h (9 h au départ), Ma famille → Réglages. Toujours une fois par jour ;
  changée après l'envoi du jour, elle compte à partir du lendemain. Le résumé du soir (19 h) et celui de la semaine ne changent pas.
- Migrations 0085 et 0086. Aucune dépendance ajoutée.

## Abonnements plus clairs, page ouverte pendant une mise à jour (26/12/2026)
- **30 prochains jours** : ce qui va être prélevé, dans l'ordre, avec le total (5 lignes, le reste se déplie). Le prélèvement
  du jour est déjà dans le budget : pas compté. Un nouveau montant prévu compte à partir de sa date. Les filtres s'appliquent.
- **Communs / Perso** : deux groupes avec leur total par mois, quand tout est dans la même catégorie. L'autre parent ne voit
  toujours ni les privés, ni leur montant.
- **Image devinée** : un abonnement resté sur 📺 en reçoit une d'après son nom (« Forfait mobile » → 📱). Une image choisie n'est
  jamais changée. Rien n'est écrit en base tant que l'abonnement n'est pas enregistré.
- **Prix qui change** : le montant d'aujourd'hui est comparé au plus ancien prélèvement des 13 derniers mois déjà écrit dans le
  budget (« 📈 +3,00 € depuis le 04/01/2026 »), avec le total sur l'année en haut. La fiche montre les prix successifs. Rien si
  le montant varie à chaque fois (« à confirmer »), ni entre deux fréquences différentes.
- **Prévenir aussi** : un rappel de plus, 3, 15, 30 ou 60 jours avant un renouvellement (trimestre, semestre, année) ou une fin
  d'engagement, en plus de ceux de 7 jours avant et du jour même. Au départ : automatique, 15 jours avant à partir de 50.
  `Echeance.Avant` : un autre module peut s'en servir (60 jours au plus).
- Date du prochain prélèvement plus courte, avec l'année si ce n'est pas celle en cours. Montants alignés à droite.
- **Appli mise à jour, page restée ouverte** : htmx ne change que le contenu, l'ancien style restait (accueil déformé, vu par
  l'utilisateur en passant de la v0.15.0 à la v0.16.0). `app.js` compare les versions des fichiers citées par la réponse et
  charge la page en entier : au lien suivant, ou tout seul, sauf pendant une saisie. Utile à partir de la version d'après.
- Migration 0087. Aucune dépendance ajoutée.

## Audit de sécurité (26/12/2026)
Pages sans connexion, droits, fichiers et adresses reçus, déploiement. Aucun accès sans connexion, aucun accès aux données d'une
autre famille. Corrigé, avec un test par point de l'appli (`audit_test.go` dans chaque module) :
- **Envois sans être connecté** : 16 Kio au plus (connexion, inscription, invitation, réponse à une fête), au lieu de 1 Mio gardé en
  mémoire. 100 envois lents : 85 Mio au lieu de 166 ; 200 complets : 89 au lieu de 267 (conteneur : 128 Mo).
- **Images piégées** : un JPEG qui annonce deux tailles est refusé ; un PNG gris avec transparence est compté en couleur (4 fois plus gros).
- **Blocage d'un compte par un inconnu** : les essais faits depuis un appareil de confiance de la famille ont leur propre compteur (un seul
  pour tous ses appareils, 20 essais). L'appareil d'une autre famille n'y a pas droit. La limite par adresse ne change pas.
- **Recette d'un site** : un bloc JSON de plus de 512 Ko est sauté. **Courriel .eml** : 1 Mo de texte lu au plus (le reste est annoncé
  « coupé »), un seul message lu à la fois. **CSV Fuelio** : ligne de 256 Ko au plus. **Agenda externe** : fuseaux cherchés une fois,
  200 000 lignes au plus. **Relevé bancaire** : 100 colonnes au plus.
- **Tâches** : un enfant ne peut plus passer en « Moi seul » une tâche partagée (il pouvait ensuite la supprimer). Même règle que les notes.
- **Réserves et valise** : les enfants gardent le droit de retirer (toute la famille s'en sert), avec un bouton « Annuler ».
- **Mot de passe changé** : deux cases pour retirer aussi les passkeys et couper le lien de l'agenda. Décochées au départ.
- **`noindex`** sur toutes les pages. Pas de `robots.txt` : il empêcherait les moteurs de lire cette consigne.
- **`FC_PROXYS` oublié** : un avertissement au journal, une fois, quand un proxy du réseau interne n'est pas déclaré.
- **Nginx (exemple)** : liens secrets masqués au journal, 20 envois par minute sur les formulaires publics, 51 Mo aussi pour créer une
  note, une tâche ou un projet avec ses fichiers (refusé avant au-delà de 1 Mo). **fail2ban** : double authentification et passkeys ajoutées.
- Aucune migration, aucune dépendance ajoutée.
- Pas vérifié : l'intérieur de PDF.js et de Tesseract, la restauration d'une base piégée.

## Rappels qui n'arrivaient pas à l'heure (27/12/2026)
- **Téléphone en veille** : les rappels à une heure choisie et celui du matin partent en urgence haute (`Urgency: high`). Avant, seuls les
  modules des enfants l'avaient : Android pouvait garder un rappel jusqu'au réveil du téléphone. L'activité et les résumés (semaine, soir)
  restent en urgence normale (batterie).
- **Tâche créée pendant la minute de son rappel** (18:00:40 pour 18:00) : le rappel part, il était perdu.
- **Journal** : « rappel reçu par personne » quand aucun appareil n'est abonné chez les membres visés, ou que la notification est décochée.
  Sans le texte du rappel.
- **Avis sous l'heure du rappel d'une tâche** quand celui qui remplit la fiche n'a aucun appareil abonné, ou a décoché « Tâches »
  (`RappelsCoupes`), avec un lien qui ouvre **Moi › Notifications**. Il ne regarde que son compte, pas celui de l'autre membre choisi, et ne
  sait pas quel appareil est abonné.
- Inchangé : chaque semaine, quinzaine ou mois, le rappel part le premier jour (lundi, le 1er). « Certains jours » pour un autre jour.

## Revue des bugs (27/12/2026)
Un test par bug (`revue_1227_test.go` dans chaque module). Ce qui change dans les règles :
- **Baby-sitter** : après minuit, les médicaments de la veille restent affichés jusqu'à 4 h (cochés ou non).
- **Covoiturage** : « tour décalé » avant le premier jour garde ce premier jour. Un trajet passé n'est plus annoncé sur la tuile.
- **Code de secours** : son propre champ, replié. Celui de l'application n'ouvre que le pavé numérique.
- **Ajout rapide, jamais à moitié** : « du 24/12 au 31/12 », « lundi et mercredi », « de 14h à 16h » ne sont pas compris ; le titre reste
  entier au lieu de perdre un morceau. « 14 h » et « 14 h 30 » (avec des espaces) sont compris.
- **« Tous les N jours »** avec un départ avant 2024 : compté juste (décalé d'un jour avant). Une tâche déjà cochée peut revenir une fois.
- **Rappel créé pendant sa minute** : il part, aussi dans l'agenda et les habitudes. **Poubelles** : modifier le nom ne renvoie pas le rappel
  du soir ; changer l'heure ou la personne, si.
- **Courses sans réseau** : la case envoyée dit aussi quand le produit a été écrit (`ne`). SQLite redonne le numéro du dernier produit
  supprimé : un autre produit pouvait être coché.
- **Courses, saisie** : « 500g de farine », « un kilo de pommes », « du pain » seul ; 200 produits au lieu de 40 ; « 7 Up » déjà connu reste un nom.
- **Réserves** : le seuil de rachat vaut pour tous les lots du même produit. Un lot congelé ne reçoit plus un lot frais.
- **Menus** : enregistrer un repas sans toucher ses ingrédients ne ramène pas l'ancienne version de la recette.
- **Kilomètres** entre deux dates : le relevé d'avant sert de départ, celui d'après ne compte pas.
- **Appareil des enfants** : la confiance est prolongée à chaque connexion (elle finissait 400 jours après la première).
- **Alerte de sauvegarde** : une fois par famille. **`-sauvegarde`** : refusé si le dossier n'a pas de base (il en créait une vide).
- **`FC_URL_PUBLIQUE`** : « :443 » et « :80 » retirés (passkeys refusées). **`FC_CONTACT_PUSH`** : « mailto: » ajouté s'il manque.
- **Notes** : le texte entre « < » et « > » n'est plus perdu au collage, ni les listes imbriquées collées en un mot ; un lien peut contenir des
  parenthèses. **Photos** : fond blanc sous une image transparente (noir avant).
- **Dates** : « 1er décembre » partout.
- Aucune migration, aucune dépendance ajoutée.

## Pages plus claires, appareil perdu (27/12/2026)
Demande de l'utilisateur : appliquer les sept idées d'affichage proposées, et couper les notifications des anciens téléphones.
- **Accueil** : la journée d'abord (« Aujourd'hui »), puis le vote en cours sur une ligne qui s'ouvre sur place, puis le conseil de sécurité
  et le tri des modules, une ligne chacun. En colonnes (grand écran), ces conseils passent avant les blocs.
- **Agenda** : jours passés de la semaine en cours repliés sur téléphone (comme Menus) ; « ✅ Toutes ▾ » choisit les tâches montrées ;
  « Aujourd'hui » seulement quand on est ailleurs.
- **Tâches** : Filtrer, Modèles et Aide sur une rangée ; les gestes d'une tâche sur une ligne.
- **Contacts** : une seule carte, les lettres dedans, un rond de couleur par contact (toujours la même), un vrai bouton d'appel.
- **Réserves** : « − n ＋ » à côté du nom ; « Fini », « Jeté » et « Modifier » dans « ⋯ ». Au dernier, « Fini » remplace le « − ».
- **Couleur du module** en haut de sa page : classe `page-<module>` sur l'en-tête et sur `<main>`, mêmes variables que les tuiles
  (`--mod`, `--mod-t`). Un nouveau module n'a qu'une ligne à ajouter dans `app.css`. Lisible partout (4,5:1 au moins, clair et sombre).
- **Bouton d'ajout** en haut à droite du titre partout. Exceptions : Budget (deux boutons, dépense et revenu) et École (selon l'enfant montré).
- `details.menu-choix` : petit menu sous un bouton, fermé par `app.js` quand on touche ailleurs ou avec Échap.
- **Appareil perdu** : un nouveau code PIN coupe toutes les notifications de l'enfant ; un mot de passe changé, celles du membre sauf sur
  l'appareil qui fait le changement. Un appareil où l'on se reconnecte se réabonne tout seul.
- **Médicaments** : jusqu'à 4 h, « Hier, pas coché » montre aux parents les prises du soir oubliées. Un rappel de 23 h 45 à minuit part
  encore si le serveur redémarre juste après minuit (15 minutes au plus).
- **Pleins au même kilométrage** : le même jour, un seul arrêt ; un autre jour, compteur pas relevé, les litres vont au plein suivant.
- **Deux suppressions au même moment** : « Déjà supprimé », plus d'erreur. **Budget** : deux dépenses identiques de deux personnes restent deux.
- **Réponse d'un invité** (fêtes) : dans « Ce qui s'est passé », pour les parents. **Ajout rapide** : « Dossier avant demain » donne « Dossier ».
- Aucune migration, aucune dépendance ajoutée.
- **Laissé tel quel** : un relevé de compteur par jour, donc l'ancien et le nouveau compteur notés le même jour s'écrasent (il faudrait une migration).

## Revue des bugs, bibliothèques, vitesse (29/12/2026)
Demandes de l'utilisateur : corriger tous les bugs, mettre à jour les bibliothèques, optimiser, et une carte Intermarché que la caisse n'a pas lue.

**Cartes de fidélité, code-barres lisible en caisse**
- **Code 128 plus court** : un numéro avec un nombre impair de chiffres était écrit presque tout en lettres (un tiers plus large). Le mélange
  chiffres par deux / lettres le plus court est maintenant calculé. À l'écran, chaque barre est plus épaisse.
- **Barres nettes** (`shape-rendering: crispEdges`), marges réduites sur téléphone, et conseil « tournez le téléphone » pour un code très long.
- **Codes GS1** : le signe FNC1 du début est gardé. Avant, la carte scannée était redessinée sans lui, ou avec des parenthèses :
  la caisse lisait un autre code. Une carte enregistrée ainsi est **à scanner de nouveau**.
- **Scan en direct** : le même numéro doit être lu deux fois de suite (une lecture fausse était acceptée).

**Bibliothèques**
- PDF.js 5.7 → 6.5, zxing-wasm 3.1.6 → 3.1.9, go-strftime 1.1 → 1.3, sqlc 1.31 → 1.32, govulncheck 1.9 → 1.11, image Go de Docker.
- **PDF.js 6.5 demande iOS 18 (Safari 18) ou Chrome 125** (avant : 16.4 et 118). Plus ancien : la page propose de télécharger le PDF.
- Pas montés : htmx 4 (pas encore la version conseillée par ses auteurs) ; `modernc.org/libc` reste à la version demandée par SQLite.

**Bugs** (24 ; un test pour presque chacun, `revue_1229_test.go`). Ce qui change dans les règles :
- **Fichier joint** : un lien de téléchargement ne passe plus par htmx. Le fichier était mis dans la page, et un courriel piégé pouvait agir au
  nom de celui qui l'ouvrait. Le serveur refuse aussi de donner un fichier à htmx (`pasDansLaPage`).
- **Formulaire refusé ou envoyé** : l'adresse de la page ne change plus (« Recharger » donnait « Method Not Allowed »).
- **Courriels** : le texte écrit après une photo ou un PDF est montré ; les cases d'un tableau ne sont plus collées (« Départ10:00 »).
- **Ajout rapide** : « lundi, mercredi 17h », « 12 - 19 juillet », « 8h, 20h », « tous les jours sauf dimanche » : le titre reste entier.
  « 14h – 16h » (tiret long) est compris dans l'agenda. « 29 février » : la prochaine année qui en a un. « 31/11 chaque année » : pas compris.
- **Menus** : un plat changé et enregistré vite n'écrase plus la recette du nouveau plat. « 200 g à 250 g » : les deux nombres sont adaptés.
- **Tâches** : changer l'heure d'une tâche reportée à « Ce soir » compte vraiment.
- **Habitudes** : « ou plus » tous les jours pour une très longue série. **Médicaments** : rappel d'une prise ajoutée pendant sa minute.
- **Étoiles** : « Pas faite » touché deux fois ne donne plus d'erreur. **Courses** : un produit renommé perd l'emoji de l'ancien.
- **Contacts** : un nom de plus de 80 lettres n'est plus importé deux fois ; à la fusion, un texte dans une case de téléphone n'est plus perdu.
- **Notes** : parenthèses et crochets autour d'une adresse. **Accueil** : un sondage à plusieurs réponses reste ouvert le temps de voter.
- **Réserves** : le menu « ⋯ » de la dernière ligne s'ouvre vers le haut. **Frais partagés** : le règlement en cours de saisie n'est plus effacé.
- **« Annuler »** se retouche après une coupure de réseau ; la **fiche urgence** gardée hors ligne est redemandée si la première fois a échoué.

**Vitesse**
- **Requêtes gardées prêtes** (`base.Preparees`, 128 au plus, la plus ancienne retirée) : SQLite passait un tiers du temps à relire le texte
  des requêtes. Coût : 1 à 2 Mio de mémoire. Les transactions n'y passent pas.
- **Tâches** : l'historique de la semaine part des derniers jours (`CROSS JOIN`) au lieu de relire toutes les coches.
- Avant → après, avec deux ans de données inventées : accueil 11,7 → 6,5 ms, tâches 16,3 → 8,8, agenda 11,1 → 6,9, recherche 10,8 → 5,5,
  tableau 5,0 → 2,9, notes 14,8 → 12,0 ; les petites pages, un tiers de moins.
- Aucune migration, aucune dépendance ajoutée.

## Revue des bugs, deuxième tour (29/12/2026)
Demande de l'utilisateur : « Corrige encore les bugs ». Un test par bug (`revue_1229_test.go` de chaque module), sauf l'affichage, essayé dans Chromium.

**Bugs du premier tour, corrigés**
- **Ajout rapide** : « Préparer le sac du lundi dimanche soir » perdait le jour. « samedi - 10h » et « Salle 3 - 14h demain » sont compris.
- **Notes** : un lien dont le texte contient « [1] » ou « [Vidéo] » était cassé.
- **Courriels** : un message de Mail (Mac) avec un PDF n'est plus montré en double.
- **Accueil** : un sondage ouvert puis refermé sans voter laissait la page sans mise à jour.

**Règles qui changent**
- **Relevé de banque sans titres connus** : on regarde les 20 premières lignes qui ont une date. Une colonne avec des « + » et des « - » est le
  montant, jamais un débit ou un crédit ; une colonne de zéros est ignorée (avant : un salaire pouvait devenir une dépense). « Bénéficiaire » et
  « Tiers » servent de libellé s'il n'y en a pas d'autre ; « Libellé opération » passe avant « Libellé court ».
- **Abonnements** : changer la date du prélèvement garde l'historique des prix (seule la fréquence le remet à zéro : colonne `prix_depuis`,
  **migration 0088**). Un nouveau prix déjà arrivé est montré partout, même si le prochain prélèvement est loin.
- **Compteur d'un véhicule** :
  - celui de la fiche fait foi ; il peut baisser par « Modifier » (tableau de bord changé) ;
  - la fiche enregistrée sans toucher au kilométrage ne remplace pas un plein noté entre-temps ;
  - une ligne fausse supprimée du carnet : retour au plus haut entre le dernier kilométrage écrit à la main et ce qui a été noté au carnet depuis
    (colonnes `km_saisi`, `km_saisi_le`, **migration 0089**).
- **Kilomètres parcourus, coût pour 100 km** : additionnés de relevé en relevé (`parcourus`). Deux relevés de suite plus bas : compteur changé, on
  repart de là ; un seul : faute de frappe, ignoré.
- **GPL et essence** dans la même voiture : pas de L / 100 km (deux réservoirs, le chiffre était faux).
- **Compteurs de la maison** : un compteur remplacé ne redonne pas l'alerte de l'ancien.
- **École** : un vieux devoir (ou papier) coché en retard reste montré avec les faits, une (ou deux) semaines après l'avoir coché.
- **Allergies** : un aliment hors de la liste est écrit comme on l'a tapé (« maïs », « pêche »).
- **Menus** : « 500 g à 1 kg » et « 2 kg 500 » sont adaptés au nombre de personnes.
- **Voyages** : cocher la valise n'efface plus ce qu'on écrit dans « ＋ Affaires ».
- **Téléphone** : un long lien collé (lieu, adresse) passe à la ligne au lieu de faire déborder la page.

**Vus dans un vrai navigateur**
- **Réseau lent** : les boutons d'un formulaire restent désactivés jusqu'à la page suivante (deux touchers créaient tout en double). Ils
  reviennent si elle n'arrive pas.
- **Fenêtres** (« Nouveau plein », virement) : les messages s'affichent dedans ; ils étaient cachés derrière.
- **Note ou tâche pas enregistrée** : joindre un fichier, une photo, un rappel ou en faire un modèle demande d'abord confirmation
  (`form[data-garde-saisie]`). Avant : le texte était perdu sans rien dire.
- **Éditeur** : « ☑ » sur une liste à puces donne une case par puce ; plusieurs photos se posent à la suite ; des cases coupées ou copiées
  restent des cases ; écrire après avoir touché un lien est bien enregistré.
- **Ajout rapide** : ce qu'on tape pendant l'envoi reste dans le champ (`fcReste`). Pareil pour « ＋ Ajouter un élément » d'une note
  (`data-garder-saisie`).
- **Clavier** : après une case cochée, le curseur reste sur elle, ou va à la suivante (cases avec un `id` stable).
- **« Reporter »** et « Semaines A et B » ne se referment plus quand quelqu'un d'autre change quelque chose.
- **Retour** : une longue liste revient où on l'avait laissée (`sessionStorage`, seulement l'adresse et la position).

**« Ce qui s'est passé »** : une tâche ou une note cachée après coup l'est aussi dans cette page (`ReserverActivite`), commentaires compris.
- Une catégorie entière qui devient « Parents seulement » cache aussi les nouvelles déjà écrites de ses tâches et de ses notes.
- **Laissé tel quel** : l'ancien titre d'une tâche renommée plusieurs fois.

**Restes corrigés (29/12/2026)**
- **Ajout rapide d'une tâche** : une heure avec un jour pas compris (« Judo lundi et mercredi 17h », « Dentiste le 31 avril 14h », « Demain 18h »)
  laisse le texte entier, sans rappel. Avant : une tâche sans jour, qui sonnait tous les jours. L'agenda garde l'heure : son formulaire demande le jour.
- **Compteur de la maison remplacé** : le dernier chiffre de l'ancien et le premier du neuf peuvent être notés le même jour (**migration 0090** :
  la table est refaite, une ligne par jour et par compteur ancien ou neuf).
- **Page à jour après un formulaire ouvert** : un changement arrivé pendant que « Reporter », « Semaines A et B »… est ouvert est rattrapé dès
  qu'on le referme (`data-en-retard`). Avant : seulement au changement suivant.
- **Éditeur, ↶ ↷** : nos propres étapes (60 au plus, gardées dans la page), curseur compris. Celles du navigateur ignorent ce que le script
  change : « ↶ » juste après « ☑ » effaçait une lettre.
- **Éditeur, photos** : une photo coupée puis collée revient dans le texte. Seulement une photo de cette note, et une seule fois.

**Essayé pour de vrai**
- Restauration complète : base créée par l'ancienne version, sauvegarde de la nuit, données abîmées et photos effacées, `scripts/restauration.sh`
  (`docker` remplacé par le binaire), connexion, photo identique.
- Rappels des tâches la nuit des deux changements d'heure (`TestRappelChangementDHeure`).
- Passkey (clé virtuelle de Chromium) et scan d'une carte affichée par l'appli (fausse caméra).

## Revue des bugs, troisième tour (29/12/2026)

Quatre relectures, un robot qui remplit les formulaires, et tous les tests relancés à d'autres dates (29 février, 31 janvier, changements
d'heure, 31 décembre…). Chaque bug a un test, ou un essai dans Chromium pour l'éditeur. Pas de migration.

**Règles qui changent**
- **Réserves, « Fini »** : s'il reste d'autres lots et que « Racheter quand il n'en reste que… » est réglé, c'est ce nombre qui décide (avant : 5
  laits en réserve, et du lait aux courses). Le dernier lot est toujours ajouté. « 🛒 Fini, à racheter » (dans « ⋯ ») ajoute toujours.
- **Voyages** : une absence retirée à la main ne revient plus quand on modifie autre chose. Un retour avancé, noté le lendemain, garde les absences.
- **Tour de rôle** : un membre part, ou le formulaire change le tour : celui dont c'est le tour le garde. Une ligne de décalage est ajoutée
  (`DecalerTour`, `passe_le = 0` : pas montrée comme un tour passé à la main). Changer la répétition redistribue toujours les tours.
- **Rappels** (notifications) : un envoi raté est réessayé 1, 5 et 15 minutes plus tard, seulement pour les appareils qui ne l'ont pas eu. Avant :
  perdu (coupure de courant, l'appli redémarre avant la box). Pareil pour les résumés du soir et de la semaine, sauf si les heures calmes ont
  commencé entre-temps. Les essais sont en mémoire : un redémarrage les oublie. L'activité n'est pas réessayée : elle reste visible dans l'appli.

**Sauvegarde et restauration**
- Un fichier illisible n'empêche plus de sauvegarder les photos suivantes ; les parents sont toujours prévenus.
- `-restaurer` lit aussi le journal `-wal` posé à côté de la source (ancienne base « avant-restauration », copie brute du dossier). Avant : les
  dernières écritures étaient perdues sans rien dire.
- Sauvegarde automatique coupée : une photo que la base ne cite plus va d'abord dans `pieces-effacees`. Une vieille base restaurée par erreur
  n'efface donc plus les photos récentes pour toujours.
- Les photos effacées sont gardées aussi longtemps que la plus vieille copie automatique de la base (serveur éteint deux semaines).

**Tâches, agenda, enfants**
- Tâche « une fois » déjà faite, remise à une nouvelle date : elle revient, avec son rappel.
- Répétition d'une tâche changée après l'avoir faite : elle reste faite si la coche tombe dans la période en cours (`garderCoche`).
- « Ce soir » puis « Demain » (une fois) : l'heure d'origine revient (`reporte_cle = 'soir'`, l'heure d'avant dans `reporte_heure`).
- « Modifier cette fois » pour le lieu seul : la fois suit la nouvelle heure de la série.
- Répétition d'une mission changée : ce qui est déjà validé dans la période compte, pas d'étoiles deux fois.
- Fuseau changé par deux parents au même moment : les journées entières ne sont plus décalées deux fois.

**Maison et argent**
- Recette renommée : les repas prévus prennent le nouveau nom (ils perdaient la préparation et l'alerte d'allergie). Leurs ingrédients restent.
- Frais : un remboursement retiré rend la relance à sa date.
- Véhicules : le 29 février, l'année d'avant s'arrête au 28 février.

**Fichiers**
- Télécharger une pièce, une photo ou l'export : dix minutes au lieu d'une (`EnvoiLong`). Un PDF de 10 Mo était coupé sur une ligne lente.
- `/joints` appelé sans fichier : refus clair (400) au lieu d'une erreur 500.

**Notes et éditeur**
- Note à cases : après une case cochée, la page suit de nouveau les changements des autres. Une case cochée sans réseau (ou refusée) se décoche.
- « Modifier… » d'une liste : un changement fait avec un bouton (☑, photo, ↶) n'est plus effacé quand quelqu'un d'autre coche.
- « Enregistrer » pendant l'envoi d'une photo : prévenu une fois, un second appui enregistre sans elle. « ⏳ Envoi… » n'est plus écrit dans la note.
- Coller plusieurs lignes par-dessus un titre, une liste ou une citation : chaque ligne garde sa forme. Tableau Excel : le texte, pas son image.
- Italique sur un morceau de mot : tout le mot (« c_ami_on » ne serait pas compris). Une adresse avec des « _ » reste hors de l'italique.
- Puce, numéro ou titre vide : pas enregistré. Un titre ou une liste dans une citation en sort. Un titre peut devenir une puce.
- ↶ ne reste plus coincé après T1 puis T2 sur une liste.
- Lien suivi (« ＋ Créer » une catégorie, menu) avec un texte pas enregistré : on demande d'abord.

**Tests** : six ne marchaient plus à certaines dates (en 2027, l'été, les jours de changement d'heure, le 31 décembre, le 29 février). Corrigés.

## Revue des bugs, quatrième tour (30/12/2026)

Quatre relectures par zone (code récent, petits modules, rappels et santé, argent et courses). Chaque bug a un test
(`revue_1230_test.go`). Pas de migration, pas de dépendance en plus.

**Règles qui changent**
- **Rappels** : chaque rappel a une fin de validité (`Validite`). Après, il n'est plus envoyé ni gardé par le service de notifications. Avant
  chaque nouvel essai, le texte est refait : un médicament déjà donné, une tâche cochée ou une note supprimée ne sont plus redemandés.
- **Dépenses reliées** (carnet, frais) : seul ce qui change dans la fiche est recopié dans Budget. Avant : ajouter une note au carnet remettait
  l'ancien montant, corrigé entre-temps dans Budget.
- **Compteur d'un véhicule** : baissé à la main (compteur remplacé), une ligne datée d'avant ne ramène plus l'ancien kilométrage.
  `km_saisi_le` = création de la fiche, ou dernière baisse.
- **Réserves** : un produit dont la date est dépassée ne compte plus comme « à la maison » pour « Semaine aux courses ». Le nombre baissé dans
  le formulaire ajoute aux courses, comme « − ». « Fini » ajoute dès que le stock est au nombre choisi ou dessous.
- **Courses** : « 2 à 3 oignons » → 3 oignons (le plus grand), « 2 kg 500 de veau » → 2,5 kg de veau.
- **Rangements** : un enfant qui déplace un carton déplace aussi ce qui lui est caché ; le message ne dit pas combien.
- **Covoiturage** : « Le prochain, c'est… » choisi quand les trajets du jour sont passés : le tour repart de demain. Un trajet échangé après
  19 h, qui passe à nous : rappel tout de suite.
- **Résumé du soir** : colis et papiers de l'école n'y sont plus écrits deux fois (parents).

**Corrigé aussi**
- « Ce qui s'est passé » : cacher une tâche ne change plus les nouvelles d'une autre tâche du même nom (un enfant pouvait en voir une réservée
  aux parents).
- Médicaments : heure de prise corrigée après avoir donné : la prise suit la nouvelle heure.
- Mission validée hier, puis passée à « chaque semaine » ou « chaque mois » : pas d'étoiles deux fois.
- Repas pour 8, quantité écrite à la main : gardée telle quelle.
- Opérations régulières : un nouveau montant dont la date est arrivée compte dans la ligne et la moyenne.
- « Annuler » une dépense des courses déjà retirée : n'efface plus une autre dépense qui a repris son numéro.
- Contacts importés : fiche sans nom (société, e-mail ou numéro à la place), fax en note, note coupée signalée.
- Nounou : départ la nuit du passage à l'heure d'été. Poubelles : ramassage une fois par mois, plus jamais « Vide ». Sondage à plusieurs
  réponses : l'avis ne dit plus de gagnant trop tôt. Inventaire : on demande avant de quitter une fiche pas enregistrée.

**Laissé tel quel**
- Corbeille : véhicule remis avant son garage : le lien entre les deux est à refaire à la main (rare).
- Les nouveaux essais d'un rappel sont en mémoire : un redémarrage les oublie.

## Revue des bugs, cinquième tour (30/12/2026)

Relecture en travers des modules, par type de défaut : ce que chacun a le droit de voir, les dates, les envois en double, le navigateur.
Chaque bug a un test (`revue_1230b_test.go`). Pas de migration, pas de dépendance en plus.

**Règles qui changent**
- **Voyage caché à un enfant** (module Voyages fermé pour lui, ou coupé) : son absence se voit toujours à l'agenda, mais plus le nom du voyage.
- **Contacts cités** (animaux, garanties, activités) : même droit que dans le carnet. Avec Prestataires seul, seuls les contacts « pro » sont
  proposés et montrés. Un contact que ce membre ne voit pas n'est pas effacé quand il enregistre la fiche.
- **Modèles de tâches** : cacher une tâche (ou sa catégorie) cache aussi le modèle du même nom. Case « Parents seulement » dans « Modifier ».
- **Où c'est rangé** : la tuile d'un enfant ne compte que ce qu'il voit.
- **Événement commencé la veille** (réveillon, 20 h à 3 h) : « Jusqu'à 03:00 » le lendemain, « Journée » s'il dure tout ce jour-là. Avant :
  « 20:00 », comme s'il avait lieu le soir même. Plus de 24 h : l'heure de fin n'est plus écrite le premier jour.

**Corrigé aussi**
- Année écrite quand ce n'est pas la nôtre : opérations régulières, étapes de projet en retard, calendriers, clés d'accès.
- Valise : « Annuler » une affaire retirée quand le voyage vient d'être supprimé : plus d'erreur.
- Nounou : départ noté après minuit le 1er du mois : on revient au mois de l'arrivée.
- Page de la baby-sitter : un événement commencé un autre jour n'a plus son heure de début.
- Fiche en direct (`data-maj-prudent`) : on vérifie aussi à l'arrivée de la réponse que personne n'y écrit (réseau lent : saisie effacée).
- Bouton Retour vers les commentaires d'une tâche : la page entière, plus un morceau sans menu (`EstFragment`).
- Fiche ouverte puis supprimée par un autre : elle reste, avec « … n'existe plus ». Avant : bloc vidé sans rien dire (`PageErreur`).
- Blocs dépliés (à venir, terminés, filtres, menu « ⋯ » des réserves) : ils restent ouverts quand un autre change quelque chose
  (`data-garder-ouvert`). Tout nouveau bloc replié d'une page mise à jour en direct doit l'avoir.
- Covoiturage : enregistrer un trajet sans rien changer ne le note plus « changé pour cette fois ».

## Revue des bugs, sixième tour (30/12/2026)

Trois angles : les tâches de fond, ce qui entre dans l'appli (saisies, imports), la vie des données (corbeille, départs).
Chaque bug a un test (`revue_1230c` à `revue_1230f_test.go`). Pas de migration, pas de dépendance en plus.

**Règles qui changent**
- **Serveur éteint la nuit** : la sauvegarde manquée se fait deux minutes après le démarrage. Les ménages de chaque jour s'inscrivent avec
  `AjouterJour` (plus d'heure à tester soi-même) : à 3 h, ou au démarrage si le serveur était éteint.
- **Carte Serveur** : ❌ si la dernière sauvegarde a deux jours ou plus. Avant : ✅ même dix jours après.
- **Copie hors de la maison** (S3) ratée : les parents sont prévenus à la troisième fois de suite, puis chaque semaine. L'essai de la semaine
  n'est pas noté réussi sans cette copie.
- **Ajout rapide** : « ven 14h », « sam. », « 12 janv. », « d'ici vendredi », « dès le 13 février » sont compris. Un jour écrit mais pas
  compris (« 12.01 », « la semaine prochaine », « le 12 à la mairie », « sam » sans point) : le jour est demandé, jamais aujourd'hui à la
  place. « Sam » avec une majuscule reste un prénom.
- **Montants** (`LireMontant`) : « 12€50 » fait 12,50 €. « 12 50 » est refusé : les espaces ne vont qu'entre les milliers.
- **Relevé de banque** : une colonne « D / C » ou « Débit / Crédit » donne le sens quand tous les montants sont sans signe.
- **Recherche** (`texte.Plier`) : l'apostrophe courbe des téléphones vaut celle du clavier. Les requêtes d'un module rendent 9 réponses, la page
  en montre 8 et dit s'il en reste.
- **Téléphones** : pour chercher et comparer, `contacts.NumeroCompare` (« +33 6 » = « 0033 6 » = « 06 »). Pour appeler, toujours `LienTel`.
- **Objet supprimé** : ses nouvelles dans « Ce qui s'est passé » n'ouvrent plus que le module (`DetacherActivite`). SQLite redonne son numéro
  au suivant, qui s'ouvrait à sa place. À appeler dans toute nouvelle suppression d'un objet dont une nouvelle donne l'adresse.
- **Tri par nom** : toujours `ORDER BY plier(nom)`, plus de `COLLATE NOCASE` (« Éclair » allait après « Zoé »).

**Corrigé aussi**
- Agenda : série déplacée à un autre jour de la semaine : ses fois annulées ou modifiées suivent. Frais : fiche mise à jour en direct.
- Rappel de tâche de 23:55, serveur revenu juste après minuit : il part.
- Tour de rôle : s'il ne reste qu'une personne, la fiche la propose seule (elle refusait d'être enregistrée). Une tâche à la corbeille garde
  son tour quand un membre part.
- Contacts importés : « Hélène » écrite par un Mac n'est plus en double ; une deuxième adresse va dans les notes.
- Description d'une tâche ou d'un projet : un retour à la ligne compte pour un signe, comme dans le champ.
- Recette pour moins de monde : les petites quantités ne montent plus (« 1/4 de chou », « 0,1 g de safran »).
- Courses : « 3 x lait », « 3x lait », « lait x 3 ». Recherche : la recette avant les repas qui portent son nom.
- Carnet de plus de 100 lignes : la page le dit. Voyage supprimé : la question dit que le budget reste. Lien vers Abonnements : seulement
  si le module est ouvert.

**Ajouté**
- **Mot de passe oublié** : `familycocon -nouveau-mot-de-passe IDENTIFIANT` en donne un au hasard. Il faut l'accès au serveur ; rien
  n'est possible par le site (pas d'e-mail dans l'appli). La page de connexion donne la commande.

**Laissé tel quel**
- Habitudes : un rappel d'avant minuit n'est pas rattrapé après (il compterait pour le mauvais jour).
- Véhicule réglé sur le budget perso d'un parent parti : le réglage est à changer à la main.
- Courses : « 1,5 » sans unité ne multiplie pas le prix.

## Revue des bugs, septième tour (31/12/2026)
Chaque bug a un test qui échouait avant. Pas de migration, pas de dépendance en plus.

**Règles qui changent**
- **Page restée ouverte** : ce qu'un autre a changé entre-temps n'est plus écrasé en silence. Repas : « … vient d'être prévu à ce repas »
  (champ caché `nom_avant`). Ingrédients envoyés aux courses : la page demande à être rechargée s'ils ont changé (`vus`). Réserves : le
  nombre n'est écrit que s'il a été modifié (`nombre_avant`, comme le kilométrage d'un véhicule).
- **Tâche « une fois » déjà faite, rendue régulière** : elle reste faite et sa coche reste comptée. Avec « après la dernière fois », la coche
  prend le numéro de sa fois.
- **Mission répétée passée à « une seule fois »** : seul compte ce qui a été fait aujourd'hui. Avant, elle disparaissait aussitôt.
- **« Tous les mardis » passé au mercredi** (`jours:2` puis `jours:3`) : les fois annulées ou modifiées suivent, comme « chaque semaine ».
- **Papier d'école pour demain**, noté après 18 h : le rappel du soir repart, avec tous les papiers de demain.
- **Covoiturage « un jour chacun »** : trajet du jour fait, puis le jour change : le prochain trajet est à l'autre famille.
- **Voyage envoyé deux fois** en une minute (même nom, mêmes dates, même personne) : un seul voyage.
- **Recherche** : une note se trouve même si un mot de la phrase est en gras, souligné, barré ou en italique. Budget, Cadeaux et Contacts
  disent aussi quand il reste des réponses (9 rendues, 8 montrées).
- **Export JSON** : `membres` contient aussi les anciens membres (`Actif` : 0). Leurs notes et dépenses citaient un numéro sans nom.

- **`champ_vu`** (suite) : un formulaire de modification envoie aussi, caché, ce que la page montrait. `appli.PasTouche(r, "champ")` : pas
  changé, on garde la valeur actuelle ; changé exprès, elle est prise. À faire pour tout champ qu'un bouton rapide change aussi. Fait pour :
  report et sous-tâches d'une tâche, échéances, réserves (endroit, date limite), courses (quantité, liste), covoiturage (tour recalé),
  recettes, rangements. Une opération qui revient, arrêtée entre-temps, ne repart pas : la page demande à être rechargée.
- **Recettes d'un site** : une page abîmée ou en Windows-1252 garde ses accents et ses « œ » (une alerte d'allergie en dépend). Les
  étapes écrites « &lt;p&gt; » ou avec une liste vide sont lues.
- **Agenda vers le téléphone** : la note part en texte simple, avec l'adresse des liens. Agenda venu d'ailleurs : ses balises (`<br>`,
  `<b>`) sont mises en forme.
- **Photos** : 25 millions de pixels au plus (le « 24 Mpx » des iPhone en fait 24,5). `MemoireMax` ne change pas.

**Corrigé aussi**
- Texte collé : une adresse avec « &section= » reste entière ; « #### » et « ***fort*** » sont compris.
- « Qui emmène cette fois ? » : la nouvelle donne le titre de cette fois.
- La même absence envoyée deux fois : une seule. Chercher « photo » ne trouve plus toutes les notes qui en ont une.
- Entretien de la maison : une tâche « Parents seulement » n'est plus annoncée à un enfant.
- Fête supprimée : la réponse d'un invité, dans « Ce qui s'est passé », n'ouvre plus la fête suivante (`DetacherActivite`).
- Contacts : adresse d'une carte vCard 4 dont l'étiquette contient « : » ou « ; ».

**Laissé tel quel**
- Tâche régulière faite aujourd'hui, puis passée à « une fois » : elle est de nouveau à faire.
- Le même prêt, colis ou contact envoyé deux fois par un réseau coupé : deux lignes, à supprimer à la main.
- Affaires de sac ajoutées après 18 h pour demain : le rappel du soir ne repart pas (remplir l'emploi du temps un soir le renverrait).
- `FC_S3_PREFIXE` sans « / » à la fin est collé au nom du fichier : un préfixe « maison- » peut être voulu.

## Revue des bugs, huitième tour (31/12/2026)
Relecture des corrections du septième tour, droits (enfant, autre famille), valeurs absurdes, passage du temps, contrastes. Un test par
bug. Pas de migration, pas de dépendance en plus.

**Règles qui changent**
- **Page de la veille** : la coche d'une tâche ou d'une mission envoie la fois montrée (`fois`). Après minuit, une page restée ouverte est
  refusée (« La page n'est plus à jour »), comme pour les médicaments.
- **Tâche « une fois » faite un autre jour, rendue régulière** : la coche prend la date de ce jour (historique et comptes gardés).
- **Mission à valider passée à « une seule fois »** : c'est cette fois-là qui compte, pas d'étoiles en double.
- **Sous-tâches** : 30 au plus, même quand deux personnes en ajoutent en même temps.
- **Repas** : les ingrédients pas touchés gardent ce qu'un autre a ajouté. **Notes, contacts** : `epinglee_vu`, `favori_vu`.
- **Courses** : modifier vérifie `ne` (date de création), comme cocher : le numéro d'un produit supprimé peut resservir.
- **Covoiturage « un jour chacun »** : la famille qui a conduit aujourd'hui est retirée : le tour repart de demain.
- **Recherche** : `sans_signes(x)` (SQL) = `plier` sans les signes de l'éditeur ; 9 µs environ par texte.
- **Texte qui sort de l'appli** (calendrier, carte de contact) : `riche.SimpleLiens`, l'adresse des liens reste (`https`, `mailto`).
- **Contrastes** : 4,5:1 pour les textes (initiales, noms des membres, titres du budget, 9 modules en clair). `web/contraste_test.go`
  vérifie les couleurs des modules.

**Corrigé aussi**
- Recette d'un site : un accent coupé n'abîme plus les autres ; « < 100 °C puis > 40 °C » n'est pas une balise.
- Texte collé : gras ou souligné sur plusieurs lignes, balises vides.

## Médicaments : stock compté le… (migration 0091, 31/12/2026)
- **Avant** : la date de fin repartait d'aujourd'hui. Sans cocher les prises, elle reculait d'un jour par jour, et « Racheter » pouvait
  partir chaque matin, ou jamais.
- **Maintenant** : `medicaments.stock_le` garde le jour où le stock a été compté (écrit à la main, ou changé par une prise cochée). La fin
  est calculée depuis ce jour (`finPrevue`), comme si les prises prévues avaient été données : « Racheter » part une fois.
- La boîte devrait être finie : la page demande de recompter. Même nombre après un rachat : « Recompté aujourd'hui » sur la fiche.
- Modifier la note ou l'heure ne recompte rien. À la mise à jour, le stock connu est daté du jour.

## Revue des bugs, neuvième tour (31/12/2026)
Calculs comparés à un calcul fait à part, et comportement dans le navigateur (réseau lent, retour, appareil partagé). Pas de migration,
pas de dépendance en plus.

**Règles qui changent**
- **Page de la veille** : les sous-tâches et le minuteur envoient aussi `fois`, les habitudes envoient `jour`. Après minuit : « La page
  n'est plus à jour ».
- **Requêtes avec une liste** (`sqlc.slice`) : la liste toujours en dernier. Un argument écrit après elle recevait la deuxième valeur de la
  liste : une tâche « une fois » cochée restait montrée à faire. `internal/donnees/liste_test.go` le vérifie pour toutes les requêtes.
- **La dernière page demandée gagne** : sur un réseau lent, la demande d'avant est arrêtée (`app.js`). Les envois ne sont pas touchés.
- **Texte pas enregistré** : le bouton Retour et le mode « Ranger » d'une liste demandent aussi avant de le perdre.
- **Minuteur** : le titre de la tâche n'est dit qu'à celui qui l'a lancé, « C'est fait » seulement sur la page de sa tâche.
- **Éditeur** : ☑ et T1 à T3 se mettent sur chaque ligne sélectionnée ; « Code », sur une seule ligne à la fois.
- **Budget, prochains mois** : un prélèvement déjà écrit puis repoussé compte dans son nouveau mois.
- **Compteur neuf** : son départ noté après coup, le relevé suivant déjà coché « remplacé » en devient la suite.
- **Relevé de banque** : 4 décimales et plus sont des décimales (« -12.5000 » = 12,50 €) ; trois chiffres restent des milliers, sauf après
  un zéro seul (« 0,005 »).

**Corrigé aussi**
- Accueil : Covoiturage, Poubelles et Souvenirs restent repliés.
- Glisser une étape pendant qu'un autre change la liste : elle garde sa place.
- Éditeur : le curseur reste à sa place après • ou 1.

**Laissé tel quel**
- Compteur remplacé deux fois sans relevé entre les deux, noté dans le désordre : le second est pris pour la suite du premier.

## Revue des bugs, dixième tour (31/12/2026)
Vie des comptes et modules peu relus, rappels et sauvegardes, navigateur (hors ligne, impression). Pas de migration, pas de dépendance en
plus.

**Règles qui changent**
- **Membre parti** : une fiche à son nom (opération, opération qui revient, abonnement, frais, activité, étape de projet) le garde quand on
  l'enregistre : « Ancien membre ». Gabarit : `{{autreChoisi .Membres role .MembreID}}` à la fin de la liste ; serveur :
  `a.MembreChoisi(r, c, ancien)`. Même chose pour un parent devenu enfant dans les listes « parents ».
- **Rappel d'une note** : la page dit si les notifications « Notes » sont coupées (elles le sont au départ), comme pour les tâches. (Depuis, il suit
  « Rappels » : voir plus bas.)
- **Voyage, mêmes dates** : ajouter un voyageur ne recrée pas l'absence d'un autre, retirée à la main.
- **Recherche** : les fiches se trouvent aussi avec Adresses, Anniversaires ou Prestataires seuls (Contacts coupé).
- **Sauvegardes du serveur** : celle qui vient d'être faite n'est jamais effacée (horloge un moment en avance).
- **Mission « une seule fois » pas faite**, rendue régulière puis remise : elle est de nouveau à faire.
- `FC_SESSION_MAX_JOURS` pas réglée suit `FC_DUREE_SESSION_JOURS` (jusqu'à 400). Un chemin avec `%`, `#` ou `?` est accepté.
- **Envoi lent** (photo, pièce jointe, formulaire) : si on a demandé une autre page ou commencé à écrire ailleurs, la réponse ne change plus
  de page ; un message le dit. « La dernière page demandée gagne » vaut donc aussi contre la réponse d'un formulaire.
- **Temps réel** : après une réponse d'erreur du proxy (502 pendant un redémarrage), nouvel essai toutes les 30 secondes.
- **Refus (4xx)** : `base.html` les fait afficher, donc `htmx:responseError` ne vient pas. Regarder le statut dans `htmx:afterRequest`.
- **Recherche et filtres** (formulaires GET) : le dernier choix gagne (`hx-sync="this:replace"`), le bouton n'est plus grisé.

**Corrigé aussi**
- Case d'une note refusée : décochée, et la note relue. Fichier refusé : on peut choisir de nouveau le même.
- « Votre texte n'est pas encore enregistré » n'est plus demandé après un enregistrement réussi.
- Photos, tickets et reprise Fuelio au clavier (`class="sr"`, jamais `hidden`, sur un champ fichier). Minuteur dans deux onglets.
- Budget de l'année à 320 px ; impression : première feuille vide quand un rayon est trop long.

**Laissé tel quel**
- Texte agrandi à 200 % par le navigateur, à 390 px : 12 pages débordent (le réglage « Texte très grand » de l'appli, non). Corrigé ensuite : voir plus bas.

## Rappel d'une note : interrupteur « Rappels » (31/12/2026)
- Il suivait « Notes », décoché au départ : le rappel programmé n'arrivait pas. Il suit maintenant « Rappels » (coché au départ), comme
  l'agenda, les médicaments et l'école. Un enfant à qui Notes est caché ne reçoit rien.
- « Notes » ne règle plus que l'activité (« X a écrit la note »). Qui avait décoché « Rappels » mais gardé « Notes » ne reçoit plus ces
  rappels : la page de la note le dit, avec un lien pour régler.

## Texte agrandi par le navigateur, rappels qui repartent (31/12/2026)
- **Texte à 150 ou 200 %** sur un téléphone : bloc `@media (max-width: 19em)` à la fin de `app.css` (em : la taille choisie dans le
  navigateur ; un petit écran sans réglage n'est pas concerné). Il reste le dernier : une règle ajoutée après pourrait l'annuler.
- **Rappel renvoyé après une panne** (1, 5, puis 15 minutes) : relu juste avant. Agenda : « Dans 15 min » devient « Dans 9 min » ; rien
  si l'événement est supprimé, déplacé, sans rappel, ou si ce n'est plus ce membre qui emmène. Médicaments : rien s'il est supprimé,
  terminé, ou si l'heure a changé.
- Poubelles, école, covoiturage : pas relus (au pire « À sortir ce soir » alors que c'est fait, dans les 20 minutes).

## Sauvegarde et restauration essayées avec Docker (01/01/2027)
Première fois avec le vrai Docker : image publiée v0.18.2, `docker-compose.yml` et `deploy/nginx.conf` fournis (redirection, HTTP/2,
liens secrets masqués, rafale de connexions bloquée, IP réelle lue).
- **Restauration sur un serveur neuf** : `restauration.sh` remet aussi les photos et pièces jointes de l'hôte (`pieces/`, à côté du
  fichier). Elles étaient perdues pour l'appli, sans un mot. Envoyées par `tar | docker cp -` au nom de 65532 : une simple copie
  arrive au nom de root, illisible. Puis `up -d --no-recreate` : `start` échouait si le conteneur n'existait pas encore.
- **Sauvegarde** : photos pas copiées (disque plein…) : le script le dit et finit en erreur. Avant : silence.
- README : les scripts n'étaient pas dans les étapes d'installation ; « serveur neuf » et copie S3 ajoutés.
- Photo réduite de plus de 1 Mo : refaite en qualité moindre au lieu d'être refusée.
- Tests : `cmd/familycocon/scripts_test.go` (faux `docker`).
- Essayés aussi, sans défaut : mise à jour v0.9.9 → v0.18.2 (schéma 38 → 91), copie S3 puis relecture et restauration, Traefik et Nginx
  (temps réel en moins de 15 ms, compression comprise), 47 Mo de pièces jointes d'un coup (30 Mio de RAM sur 128), commandes de
  secours (`-nouveau-mot-de-passe`, `-reinitialiser-mfa`, `-sauvegarde -`).

## Tâches : vue kanban et catégories personnelles (01/01/2027, migration 0092)
- **À activer au besoin** : bouton « Vue kanban » / « Vue liste ». Le choix est gardé par l'appareil, comme le filtre « pour qui » ; la
  liste reste la vue de départ.
- **4 colonnes** : À faire, En cours, En attente, Fait. Mêmes tâches, mêmes filtres, mêmes droits que la liste. « Fait » est la coche
  habituelle (historique, tour de rôle, notifications).
- `taches.etat` + `etat_cle` : l'étape vaut pour une fois précise. Une tâche qui revient repart dans « À faire » à la fois suivante.
- **Déplacer** : boutons « ‹ » « › » (clavier, sans JavaScript), ou glisser par la poignée ⠿ (souris et doigt). Sur un téléphone, les
  colonnes défilent de côté.
- **Catégorie « 🔒 Moi seul »** (`categories_taches.perso_de`) : son nom n'est vu que par son auteur ; 50 par membre, en plus des 50 de la
  famille ; supprimée si le membre part.

## Tâches d'un projet (01/01/2027, migration 0093)
Demandé : « Dans les projets on n'a pas la liste des tâches. »
- **`taches.projet_id`** : un vrai lien. La page du projet montre ses tâches (à faire, puis « Faites », 50 au plus), avec ajout rapide ; on les
  coche et on les modifie de là, puis on y revient. La liste des projets dit combien il en reste.
- **Choisir le projet** : champ « Projet » du formulaire d'une tâche (projets en cours que le membre voit).
- **Mêmes droits que dans Tâches** : chacun n'y voit que les tâches qu'il voit déjà. Ajoutée depuis un projet privé, une tâche est privée. Le
  projet privé d'un autre n'est ni montré ni proposé, et une modification n'en sort pas la tâche.
- **Étapes et tâches** : les étapes restent (petites, propres au projet) ; une tâche a en plus rappels, répétition, sous-tâches, kanban.
- **Projet supprimé** : ses tâches restent, sans projet.
- **Reprise de Tududi** : tâches reliées à leur projet. Pour une reprise déjà faite, la migration les relie par le nom de la catégorie
  personnelle ; rien n'est relié si le projet ou la catégorie a été renommé, ou si deux projets ont ce nom.

## Reprise de Tududi (01/01/2027)
Moi → Reprendre Tududi (`internal/tududi`, parents, chacun pour lui). Fichier : Tududi › Sauvegarde & Restauration (`.json.gz`).
- **Tout est privé** : tâches, projets, notes, catégories, habitudes. Rien n'est annoncé aux autres.
- **Correspondances** : tableau en tête de `plan.go`. Sans équivalent (étiquettes, temps estimé, personnes, « commencer le ») : écrit à la fin
  du texte. Tâches finies : une liste dans des notes. Titre ou texte trop long : entier dans une note.
- **Répétitions** : traduites quand la même règle existe ; sinon la plus proche, signalée dans « À vérifier » (2e mardi du mois, une semaine sur
  deux avec plusieurs jours, date de fin).
- **Pas repris** : vues, liens entre tâches, modèles de projet, habitudes archivées ou « à arrêter », anciennes fois des tâches répétées,
  fichiers d'un type refusé ou de plus de 10 Mo. Le bilan (une note privée) les compte ou les nomme.
- **Une seule fois** : table `reprises` (identifiants Tududi). Le même fichier renvoyé n'ajoute rien, même ce qui a été supprimé ici depuis.
- **Tout ou rien** : une transaction ; plafonds de l'appli vérifiés avant (500 tâches, 200 projets, 5000 notes). Les fichiers viennent après.
- **Mémoire** : Tududi écrit les fichiers en base64 dans le JSON. `filtre.go` les envoie sur le disque pendant la lecture ; 16 Mo de texte au
  plus, 8 Mo par élément, 1 Go décompressé. Mesuré : 120 Mo de fichiers et 15 Mo de texte, pic de 80 Mo (conteneur : 128).
- **Secrets** : la sauvegarde contient les jetons Telegram et, pour un administrateur, les empreintes de mots de passe des autres comptes. Seul le
  fuseau horaire est gardé du compte ; la lecture s'arrête avant les autres comptes ; le fichier est effacé à la fin (et au démarrage après une coupure).
- Écarté : lire Tududi par son API (adresse et jeton à donner, requêtes sortantes, et un simple fichier suffit).
- Nginx : `location = /moi/tududi` à ajouter (512 Mo), sinon le fichier est refusé au-delà de 1 Mo.

## Passkeys plus solides (01/01/2027)
Alerte NSA / NIST du 30/12/2026 : P-256 et Ed25519 à remplacer avant fin 2027.
- **Algorithmes ajoutés** : ML-DSA-44, 65 et 87 (RFC 9964), P-384. Tout vient de la bibliothèque standard de Go (`crypto/mldsa`) : aucune
  dépendance, +16 Ko. Signature acceptée jusqu'à 8 Ko (4,6 pour ML-DSA-87 ; avant : 1 Ko).
- **Ordre proposé à l'appareil** : ML-DSA, P-384, RSA, P-256, Ed25519. RSA passe avant P-256 : il n'est pas dans la liste à remplacer.
- **Anciennes passkeys** : toujours acceptées, vérifiées avec l'algorithme noté dans la base. Aucune migration. Rien ne sera coupé tout seul fin 2027.
- **Page Sécurité** : type de chaque passkey ; « à remplacer avant fin 2027 » et bouton « Remplacer » pour P-256 et Ed25519.
- **Remplacer** : l'appareil efface l'ancienne passkey dès qu'il crée la nouvelle (même compte, même site). Le mot de passe est donc vérifié
  *avant* la création, et seuls les algorithmes plus solides sont proposés : sinon rien n'est créé et l'ancienne reste. En base, l'ancienne
  part dans la même transaction que l'ajout de la nouvelle, qui garde son nom.
- **Reste un cas** : réseau coupé juste après la création. L'ancienne est perdue sur l'appareil ; un message dit de se connecter avec le mot
  de passe et de recommencer.
- **Pas changé** : notifications (la norme Web Push impose P-256).
