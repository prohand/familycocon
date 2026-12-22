-- Sondages en famille.

-- Ouverts d'abord, puis les plus recents.
-- name: SondagesFamille :many
SELECT * FROM sondages WHERE famille_id = ? ORDER BY clos_le > 0, id DESC;

-- name: SondageParID :one
SELECT * FROM sondages WHERE id = ? AND famille_id = ?;

-- name: ChoixSondages :many
SELECT c.* FROM sondages_choix c JOIN sondages s ON s.id = c.sondage_id WHERE s.famille_id = ? ORDER BY c.id;

-- Les votes des membres encore dans la famille.
-- name: VotesSondages :many
SELECT c.sondage_id, v.choix_id, v.membre_id FROM sondages_votes v
JOIN sondages_choix c ON c.id = v.choix_id JOIN sondages s ON s.id = c.sondage_id JOIN membres m ON m.id = v.membre_id
WHERE s.famille_id = ? AND m.actif = 1 ORDER BY v.membre_id;

-- name: CreerSondage :one
INSERT INTO sondages (famille_id, question, plusieurs, cree_par, cree_le) VALUES (?, ?, ?, ?, ?) RETURNING id;

-- name: CreerChoixSondage :exec
INSERT INTO sondages_choix (sondage_id, texte) VALUES (?, ?);

-- name: Voter :exec
INSERT INTO sondages_votes (choix_id, membre_id) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: RetirerVote :execrows
DELETE FROM sondages_votes WHERE choix_id = ? AND membre_id = ?;

-- name: RetirerVotesSondage :exec
DELETE FROM sondages_votes WHERE membre_id = sqlc.arg(membre_id)
  AND choix_id IN (SELECT c.id FROM sondages_choix c WHERE c.sondage_id = sqlc.arg(sondage_id));

-- name: CloreSondage :execrows
UPDATE sondages SET clos_le = ? WHERE id = ? AND famille_id = ? AND clos_le = 0;

-- 0 ligne : l'avis est deja parti.
-- name: MarquerAvisSondage :execrows
UPDATE sondages SET avis_le = ? WHERE id = ? AND famille_id = ? AND avis_le = 0;

-- name: SupprimerSondage :exec
DELETE FROM sondages WHERE id = ? AND famille_id = ?;

-- Au-dela des N plus recents : les plus anciens partent (les ouverts en dernier).
-- name: SupprimerVieuxSondages :exec
DELETE FROM sondages WHERE sondages.id IN (
  SELECT x.id FROM sondages x WHERE x.famille_id = sqlc.arg(famille_id)
  ORDER BY x.clos_le > 0, x.id DESC LIMIT -1 OFFSET sqlc.arg(garder));

-- Sondages oublies ouverts : termines tout seuls.
-- name: CloreVieuxSondages :exec
UPDATE sondages SET clos_le = sqlc.arg(maintenant) WHERE clos_le = 0 AND cree_le < sqlc.arg(limite);

-- Membre qui quitte la famille.
-- name: SupprimerVotesMembre :exec
DELETE FROM sondages_votes WHERE membre_id = ?;

-- name: ChercherSondages :many
SELECT s.id, s.question, s.clos_le FROM sondages s WHERE s.famille_id = sqlc.arg(famille_id)
  AND (instr(plier(s.question), plier(sqlc.arg(motif))) > 0
    OR EXISTS (SELECT 1 FROM sondages_choix c WHERE c.sondage_id = s.id AND instr(plier(c.texte), plier(sqlc.arg(motif))) > 0))
ORDER BY s.id DESC LIMIT 8;
