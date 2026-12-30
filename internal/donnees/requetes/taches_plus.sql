-- Taches : modeles et commentaires.

-- Les modeles que ce membre voit : prive, son createur ; " parents ", les
-- parents et son createur. parent : 1 pour un parent.
-- name: ModelesTaches :many
SELECT * FROM taches_modeles
WHERE famille_id = sqlc.arg(famille_id)
  AND (cree_par = sqlc.arg(membre_id) OR (privee = 0 AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1)))
ORDER BY titre COLLATE NOCASE, id;

-- name: ModeleTacheParID :one
SELECT * FROM taches_modeles
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id)
  AND (cree_par = sqlc.arg(membre_id) OR (privee = 0 AND (parents = 0 OR CAST(sqlc.arg(parent) AS INTEGER) = 1)));

-- name: CompterModelesTaches :one
SELECT count(*) FROM taches_modeles WHERE famille_id = ?;

-- name: CreerModeleTache :exec
INSERT INTO taches_modeles (famille_id, titre, description, etapes, important, privee, parents, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ModifierModeleTache :exec
UPDATE taches_modeles SET titre = ?, etapes = ?, parents = ? WHERE id = ? AND famille_id = ?;

-- Une tache vient d'etre cachee : le modele du meme nom aussi (il en est
-- presque toujours la copie). Privee : seulement le modele de son createur.
-- name: CacherModelesTache :exec
UPDATE taches_modeles SET
  privee = CASE WHEN CAST(sqlc.arg(privee) AS INTEGER) = 1 THEN 1 ELSE privee END,
  parents = CASE WHEN CAST(sqlc.arg(privee) AS INTEGER) = 1 THEN parents ELSE 1 END
WHERE famille_id = sqlc.arg(famille_id) AND titre = sqlc.arg(titre) AND privee = 0
  AND (CAST(sqlc.arg(privee) AS INTEGER) = 0 OR cree_par = sqlc.arg(createur));

-- name: SupprimerModeleTache :exec
DELETE FROM taches_modeles WHERE id = ? AND famille_id = ?;

-- Membre parti : ses modeles prives, que personne d'autre ne voyait.
-- name: SupprimerModelesPrivesMembre :exec
DELETE FROM taches_modeles WHERE famille_id = ? AND cree_par = ? AND privee = 1;

-- Nombre de commentaires des taches en cours (la page ne montre que ceux
-- des taches que le membre voit).
-- name: NombreCommentairesTaches :many
SELECT k.tache_id, count(*) AS nombre FROM taches_commentaires k JOIN taches t ON t.id = k.tache_id
WHERE t.famille_id = ? AND t.active = 1
GROUP BY k.tache_id;

-- name: CommentairesTache :many
SELECT * FROM taches_commentaires WHERE tache_id = ? ORDER BY id;

-- name: CommentaireTache :one
SELECT * FROM taches_commentaires WHERE id = ? AND tache_id = ?;

-- name: AjouterCommentaireTache :exec
INSERT INTO taches_commentaires (tache_id, membre_id, texte, cree_le) VALUES (?, ?, ?, ?);

-- name: SupprimerCommentaireTache :exec
DELETE FROM taches_commentaires WHERE id = ? AND tache_id = ?;

-- Corbeille : tache remise, un membre parti entre-temps n'y est plus.
-- name: OublierAssigneParti :exec
UPDATE taches SET assigne_a = NULL
WHERE taches.id = sqlc.arg(id) AND taches.famille_id = sqlc.arg(famille_id)
  AND EXISTS (SELECT 1 FROM membres m WHERE m.id = taches.assigne_a AND m.actif = 0);

-- Tache effacee pour de bon : il ne reste que son titre, pour l'historique
-- " Qui a fait quoi ".
-- name: ViderTacheRetiree :exec
UPDATE taches SET description = '' WHERE id = ? AND famille_id = ? AND active = 0;

-- name: SupprimerEtapesRetiree :exec
DELETE FROM taches_etapes WHERE tache_id IN (SELECT t.id FROM taches t WHERE t.id = sqlc.arg(id) AND t.famille_id = sqlc.arg(famille_id) AND t.active = 0);

-- name: SupprimerCommentairesRetiree :exec
DELETE FROM taches_commentaires WHERE tache_id IN (SELECT t.id FROM taches t WHERE t.id = sqlc.arg(id) AND t.famille_id = sqlc.arg(famille_id) AND t.active = 0);
