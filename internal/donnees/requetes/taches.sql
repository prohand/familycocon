-- Taches menageres.

-- Une tache " une fois " faite avant aujourd'hui (depuis = minuit, heure de
-- la famille) n'est plus chargee : elle n'est plus montree nulle part.
-- Seulement celles que ce membre voit : une tache privee, par son createur ;
-- une tache reservee aux parents (elle ou sa categorie), par les parents,
-- son createur et qui doit la faire. parent : 1 pour un parent.
-- name: TachesActives :many
SELECT * FROM taches
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches.active = 1
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
  AND NOT (taches.repetition = '' AND EXISTS (
    SELECT 1 FROM taches_faites f
    WHERE f.tache_id = taches.id AND f.occurrence = 'unique' AND f.fait_le < sqlc.arg(depuis)))
ORDER BY taches.id;

-- name: CompterTachesActives :one
SELECT count(*) FROM taches
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches.active = 1
  AND NOT (taches.repetition = '' AND EXISTS (
    SELECT 1 FROM taches_faites f
    WHERE f.tache_id = taches.id AND f.occurrence = 'unique' AND f.fait_le < sqlc.arg(depuis)));

-- name: TacheParID :one
SELECT * FROM taches WHERE id = ? AND famille_id = ? AND active = 1;

-- name: CreerTache :one
INSERT INTO taches (famille_id, titre, emoji, assigne_a, tour, repetition, categorie_id, rappel, date_rappel, privee, parents, pour_parents, description, important, rappel_avant, projet_id, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierTache :exec
UPDATE taches SET titre = ?, emoji = ?, assigne_a = ?, tour = ?, repetition = ?, categorie_id = ?, rappel = ?, date_rappel = ?,
  privee = ?, parents = ?, pour_parents = ?, description = ?, important = ?, rappel_avant = ?, projet_id = ?
WHERE id = ? AND famille_id = ?;

-- Reporter : la date et l'heure d'une tache " une fois ", ou une seule fois
-- d'une tache qui revient (reporte_*).
-- name: ReporterTache :exec
UPDATE taches SET date_rappel = ?, rappel = ?, reporte_cle = ?, reporte_au = ?, reporte_heure = ?
WHERE id = ? AND famille_id = ?;

-- Vue kanban : ou en est la tache, pour l'occurrence etat_cle.
-- name: ChangerEtatTache :exec
UPDATE taches SET etat = ?, etat_cle = ? WHERE id = ? AND famille_id = ?;

-- Derniere fois ou chaque tache " ... apres la derniere fois " a ete faite,
-- et combien de fois en tout (la famille ; tache_id : 0, toutes).
-- name: DernieresFaites :many
SELECT f.tache_id, f.occurrence, f.fait_le,
  (SELECT count(*) FROM taches_faites n WHERE n.tache_id = f.tache_id) AS nombre
FROM taches_faites f JOIN taches t ON t.id = f.tache_id
WHERE t.famille_id = sqlc.arg(famille_id) AND t.active = 1 AND t.repetition LIKE 'apres:%'
  AND (CAST(sqlc.arg(tache_id) AS INTEGER) = 0 OR t.id = CAST(sqlc.arg(tache_id) AS INTEGER))
  AND f.id = (SELECT max(x.id) FROM taches_faites x WHERE x.tache_id = f.tache_id);

-- Sous-taches des taches en cours de la famille (la page n'en montre que
-- celles des taches que le membre voit).
-- name: EtapesTaches :many
SELECT e.* FROM taches_etapes e JOIN taches t ON t.id = e.tache_id
WHERE t.famille_id = ? AND t.active = 1
ORDER BY e.tache_id, e.rang, e.id;

-- name: EtapesTache :many
SELECT * FROM taches_etapes WHERE tache_id = ? ORDER BY rang, id;

-- name: AjouterEtapeTache :exec
INSERT INTO taches_etapes (tache_id, rang, texte, cochee) VALUES (?, ?, ?, ?);

-- name: SupprimerEtapesTache :exec
DELETE FROM taches_etapes WHERE tache_id = ?;

-- 0 ligne : la sous-tache n'existe plus (liste modifiee entre-temps).
-- name: CocherEtapeTache :execrows
UPDATE taches_etapes SET cochee = ? WHERE id = ? AND tache_id = ?;

-- La liste (sqlc.slice) toujours en dernier : elle s'allonge a l'envoi, et un
-- argument ecrit apres elle ("?3") recevrait la 2e valeur de la liste.
-- name: TachesFaitesOccurrences :many
SELECT taches_faites.* FROM taches_faites JOIN taches ON taches.id = taches_faites.tache_id
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches.active = 1
  AND (taches_faites.occurrence <> 'unique' OR taches_faites.fait_le >= sqlc.arg(depuis))
  AND taches_faites.occurrence IN (sqlc.slice('occurrences'));

-- 0 ligne si elle est deja cochee (deux membres en meme temps).
-- name: MarquerFaite :execrows
INSERT INTO taches_faites (tache_id, occurrence, fait_par, fait_le) VALUES (?, ?, ?, ?)
ON CONFLICT (tache_id, occurrence) DO NOTHING;

-- name: FaiteParOccurrence :one
SELECT * FROM taches_faites WHERE tache_id = ? AND occurrence = ?;

-- name: AnnulerFaite :exec
DELETE FROM taches_faites WHERE tache_id = ? AND occurrence = ?;

-- CROSS JOIN (ici et dans ScoresTaches) : SQLite part des derniers jours (index
-- taches_faites_date) au lieu de relire tout l'historique de chaque tache.
-- name: HistoriqueTaches :many
SELECT taches.titre, taches.emoji, taches_faites.fait_le, taches_faites.fait_par
FROM taches_faites CROSS JOIN taches ON taches.id = taches_faites.tache_id
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches_faites.fait_le >= sqlc.arg(fait_le)
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
ORDER BY taches_faites.fait_le DESC LIMIT 100;

-- Scores de la semaine : comptes en SQL (pas de plafond de lignes), avec
-- les memes regles que l'historique : sans les taches privees des autres,
-- ni (pour un enfant) celles reservees aux parents.
-- name: ScoresTaches :many
SELECT taches_faites.fait_par, count(*) AS nombre
FROM taches_faites CROSS JOIN taches ON taches.id = taches_faites.tache_id
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches_faites.fait_le >= sqlc.arg(fait_le) AND taches_faites.fait_par IS NOT NULL
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
GROUP BY taches_faites.fait_par;

-- Membre retire : ses taches privees disparaissent (personne d'autre ne les
-- voit ; l'historique est garde).
-- name: RetirerTachesPriveesMembre :exec
UPDATE taches SET active = 0, titre = '', description = '' WHERE famille_id = ? AND cree_par = ? AND privee = 1;
-- name: SupprimerEtapesPriveesMembre :exec
DELETE FROM taches_etapes WHERE tache_id IN (SELECT t.id FROM taches t WHERE t.famille_id = ? AND t.cree_par = ? AND t.privee = 1);
-- name: SupprimerCommentairesPrivesMembre :exec
DELETE FROM taches_commentaires WHERE tache_id IN (SELECT t.id FROM taches t WHERE t.famille_id = ? AND t.cree_par = ? AND t.privee = 1);

-- Membre retire : ses taches reviennent a tout le monde.
-- name: LibererTachesMembre :exec
UPDATE taches SET assigne_a = NULL WHERE famille_id = ? AND assigne_a = ?;

-- Rappels : les taches qui en ont un (toutes les familles), avec le fuseau
-- de leur famille. Pas celles des familles qui ont retire le module Taches,
-- ni les taches " une fois " deja faites (plus rien a rappeler). Les plus
-- recentes d'abord : si le plafond est atteint, ce sont les plus vieilles
-- qui attendent.
-- name: TachesAvecRappel :many
SELECT t.id, t.famille_id, t.titre, t.emoji, t.assigne_a, t.tour, t.repetition, t.rappel, t.date_rappel, t.cree_le, f.fuseau,
  t.privee, t.cree_par, t.pour_parents, t.reporte_cle, t.reporte_au, t.reporte_heure, t.rappel_avant,
  CAST((t.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = t.categorie_id AND k.parents = 1)) AS INTEGER) AS cachee
FROM taches t JOIN familles f ON f.id = t.famille_id
WHERE t.active = 1 AND (t.rappel <> '' OR t.reporte_heure <> '' OR t.rappel_avant <> '')
  AND instr(',' || f.modules || ',', ',taches,') > 0
  AND NOT (t.repetition = '' AND EXISTS (
    SELECT 1 FROM taches_faites x WHERE x.tache_id = t.id AND x.occurrence = 'unique'))
ORDER BY t.id DESC LIMIT 5000;

-- 0 ligne : rappel deja envoye ce jour-la.
-- name: MarquerRappelTache :execrows
INSERT INTO taches_rappels (tache_id, jour, envoye_le) VALUES (?, ?, ?)
ON CONFLICT (tache_id, jour) DO NOTHING;

-- Tache reportee a ce soir : le rappel d'aujourd'hui peut repartir.
-- name: OublierRappelTache :exec
DELETE FROM taches_rappels WHERE tache_id = ? AND jour = ?;

-- name: OublierRappelsTaches :exec
DELETE FROM taches_rappels WHERE envoye_le < ?;

-- Categories des taches que ce membre voit (celles des parents : parents
-- seulement), avec le nombre de taches en cours qu'il y voit (sans les
-- taches " une fois " faites avant aujourd'hui, comme TachesActives).
-- name: CategoriesTaches :many
SELECT c.id, c.nom, c.emoji, c.parents, c.perso_de,
  (SELECT count(*) FROM taches WHERE taches.categorie_id = c.id AND taches.active = 1 AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
    AND NOT (taches.repetition = '' AND EXISTS (
      SELECT 1 FROM taches_faites f
      WHERE f.tache_id = taches.id AND f.occurrence = 'unique' AND f.fait_le < sqlc.arg(depuis)))) AS nombre
FROM categories_taches c WHERE c.famille_id = sqlc.arg(famille_id) AND (CAST(sqlc.arg(parent) AS INTEGER) = 1 OR c.parents = 0)
  AND c.perso_de IN (0, sqlc.arg(moi))
ORDER BY plier(c.nom);

-- Celles de la famille (perso_de : 0), ou celles d'un membre.
-- name: CompterCategoriesTaches :one
SELECT count(*) FROM categories_taches WHERE famille_id = ? AND perso_de = ?;

-- Categorie utilisable par ce membre (parent : 1 pour un parent).
-- name: CategorieTacheExiste :one
SELECT count(*) FROM categories_taches
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1)
  AND perso_de IN (0, sqlc.arg(moi));

-- name: CategorieTacheParents :one
SELECT parents FROM categories_taches WHERE id = ?;

-- Reserver une categorie aux parents (ou la rendre a tous) : un parent seulement.
-- name: ChangerParentsCategorieTache :exec
UPDATE categories_taches SET parents = ? WHERE id = ? AND famille_id = ? AND perso_de = 0;

-- name: CreerCategorieTache :one
INSERT INTO categories_taches (famille_id, nom, emoji, parents, perso_de, cree_le) VALUES (?, ?, ?, ?, ?, ?) RETURNING *;

-- Membre parti : ses categories personnelles, que personne d'autre ne voyait.
-- name: SupprimerCategoriesTachesMembre :exec
DELETE FROM categories_taches WHERE famille_id = ? AND perso_de = ?;

-- name: ModifierCategorieTache :exec
UPDATE categories_taches SET nom = sqlc.arg(nom), emoji = sqlc.arg(emoji)
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1)
  AND perso_de IN (0, sqlc.arg(moi));

-- Les taches de la categorie restent, sans categorie (ON DELETE SET NULL).
-- name: SupprimerCategorieTache :exec
DELETE FROM categories_taches
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1)
  AND perso_de IN (0, sqlc.arg(moi));

-- Tour de role : " Passer au suivant " (voir migration 0048).

-- Decalages du tour des taches en cours de la famille.
-- name: ToursPassesFamille :many
SELECT p.tache_id, p.numero, p.crans FROM taches_tours_passes p JOIN taches t ON t.id = p.tache_id
WHERE t.famille_id = ? AND t.active = 1 AND t.tour <> ''
ORDER BY p.tache_id, p.numero;

-- Decalages du tour d'une tache (rappels).
-- name: ToursPassesTache :many
SELECT numero, crans FROM taches_tours_passes WHERE tache_id = ? ORDER BY numero;

-- Passer le tour. deja : le nombre de decalages vus par celui qui passe ;
-- 0 ligne si un autre l'a passe entre-temps (double envoi, deux membres).
-- name: PasserTour :execrows
INSERT INTO taches_tours_passes (tache_id, numero, crans, de_membre, a_membre, passe_par, passe_le)
SELECT t.id, sqlc.arg(numero), sqlc.arg(crans), sqlc.arg(de_membre), sqlc.arg(a_membre), sqlc.arg(passe_par), sqlc.arg(passe_le)
FROM taches t WHERE t.id = sqlc.arg(tache_id) AND t.famille_id = sqlc.arg(famille_id)
  AND (SELECT count(*) FROM taches_tours_passes x WHERE x.tache_id = t.id) = CAST(sqlc.arg(deja) AS INTEGER);

-- Tours passes recents, pour l'historique " Qui a fait quoi " (seulement
-- ceux des taches que ce membre voit, comme HistoriqueTaches).
-- name: HistoriqueToursPasses :many
SELECT taches.titre, taches.emoji, p.passe_le, p.de_membre, p.a_membre, p.passe_par
FROM taches_tours_passes p JOIN taches ON taches.id = p.tache_id
WHERE taches.famille_id = sqlc.arg(famille_id) AND p.passe_le >= sqlc.arg(depuis)
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
ORDER BY p.passe_le DESC LIMIT 50;

-- Avant de supprimer une categorie " Parents seulement " : ses taches restent
-- cachees aux enfants (sans elle, ils les verraient d'un coup).
-- name: CacherTachesCategorie :exec
UPDATE taches SET parents = 1
WHERE taches.categorie_id = sqlc.arg(id) AND taches.famille_id = sqlc.arg(famille_id) AND taches.privee = 0
  AND EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = sqlc.arg(id) AND k.famille_id = sqlc.arg(famille_id) AND k.parents = 1);

-- Entretien de la maison : les titres des taches en cours.
-- name: TitresTachesVisibles :many
SELECT titre FROM taches WHERE taches.famille_id = sqlc.arg(famille_id) AND taches.active = 1
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))));

-- Categorie devenue " Parents seulement " : ses taches pas privees.
-- name: TachesDeCategorie :many
SELECT * FROM taches WHERE categorie_id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND privee = 0;

-- Un membre quitte la famille : les taches dont il fait le tour (celles de la
-- corbeille aussi : remises, elles doivent revenir a la meme personne).
-- name: TachesDuTour :many
SELECT * FROM taches WHERE famille_id = sqlc.arg(famille_id)
  AND instr(',' || tour || ',', ',' || CAST(sqlc.arg(membre_id) AS INTEGER) || ',') > 0;

-- Le tour change de membres : decalage pour garder celui dont c'est le tour.
-- passe_le = 0 : pas un tour passe a la main, pas dans l'historique.
-- name: DecalerTour :exec
INSERT INTO taches_tours_passes (tache_id, numero, crans, passe_le) VALUES (?, ?, ?, 0);

-- La repetition change : la derniere coche compte pour la periode en cours de
-- la nouvelle regle (faite ce matin, puis " chaque semaine " : deja faite).
-- name: DerniereCoche :one
SELECT id, occurrence, fait_le FROM taches_faites WHERE tache_id = ? ORDER BY fait_le DESC, id DESC LIMIT 1;

-- name: ChangerPeriodeCoche :exec
UPDATE OR IGNORE taches_faites SET occurrence = ? WHERE id = ?;

-- Taches ouvertes de chaque projet, vues par ce membre (memes regles que
-- TachesActives).
-- name: NombreTachesProjets :many
SELECT CAST(taches.projet_id AS INTEGER) AS projet, count(*) AS nombre FROM taches
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches.active = 1 AND taches.projet_id IS NOT NULL
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
  AND NOT (taches.repetition = '' AND EXISTS (
    SELECT 1 FROM taches_faites f WHERE f.tache_id = taches.id AND f.occurrence = 'unique'))
GROUP BY taches.projet_id;

-- Taches " une fois " d'un projet faites avant aujourd'hui (TachesActives ne
-- les donne plus), les plus recentes d'abord.
-- name: TachesFaitesProjet :many
SELECT taches.titre, taches.emoji, taches.privee, x.fait_le, x.fait_par
FROM taches JOIN taches_faites x ON x.tache_id = taches.id AND x.occurrence = 'unique'
WHERE taches.famille_id = sqlc.arg(famille_id) AND taches.active = 1 AND taches.repetition = ''
  AND taches.projet_id = sqlc.arg(projet_id) AND x.fait_le < sqlc.arg(depuis)
  AND (taches.cree_par = sqlc.arg(membre_id) OR (taches.privee = 0 AND (taches.assigne_a = sqlc.arg(membre_id) OR instr(',' || taches.tour || ',', ',' || sqlc.arg(membre_id) || ',') > 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1 OR NOT (taches.parents = 1 OR EXISTS (SELECT 1 FROM categories_taches k WHERE k.id = taches.categorie_id AND k.parents = 1)))))
ORDER BY x.fait_le DESC LIMIT 50;
