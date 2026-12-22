-- Fetes et invites.

-- name: FetesFamille :many
SELECT * FROM fetes WHERE famille_id = ? ORDER BY jour DESC, debut DESC, id DESC;

-- name: FetesPeriode :many
SELECT * FROM fetes WHERE famille_id = sqlc.arg(famille_id) AND (
  (jour >= sqlc.arg(du) AND jour < sqlc.arg(au)) OR (reponse_avant >= sqlc.arg(du) AND reponse_avant < sqlc.arg(au))) ORDER BY jour, id;

-- name: FeteParID :one
SELECT * FROM fetes WHERE id = ? AND famille_id = ?;

-- name: FeteParJeton :one
SELECT * FROM fetes WHERE jeton = ? AND jeton <> '';

-- name: CompterFetes :one
SELECT count(*) FROM fetes WHERE famille_id = ?;

-- name: CreerFete :one
INSERT INTO fetes (famille_id, titre, jour, debut, fin, lieu, message, reponse_avant, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: ModifierFete :exec
UPDATE fetes SET titre = ?, jour = ?, debut = ?, fin = ?, lieu = ?, message = ?, reponse_avant = ? WHERE id = ? AND famille_id = ?;

-- name: LienFete :exec
UPDATE fetes SET jeton = ? WHERE id = ? AND famille_id = ?;

-- name: SupprimerFete :exec
DELETE FROM fetes WHERE id = ? AND famille_id = ?;

-- name: InvitesFete :many
SELECT * FROM fetes_invites WHERE fete_id = ? ORDER BY plier(nom), id;

-- name: InvitesFamille :many
SELECT i.fete_id, i.reponse, count(*) AS nombre FROM fetes_invites i JOIN fetes f ON f.id = i.fete_id
WHERE f.famille_id = ? GROUP BY i.fete_id, i.reponse;

-- name: InviteParID :one
SELECT i.* FROM fetes_invites i JOIN fetes f ON f.id = i.fete_id WHERE i.id = ? AND f.id = ? AND f.famille_id = ?;

-- name: CompterInvites :one
SELECT count(*) FROM fetes_invites WHERE fete_id = ?;

-- name: CreerInvite :exec
INSERT INTO fetes_invites (fete_id, nom, reponse, allergies, tel, mot, repondu_le, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ModifierInvite :exec
UPDATE fetes_invites SET nom = ?, reponse = ?, allergies = ?, tel = ?, mot = ?, repondu_le = ? WHERE id = ? AND fete_id = ?;

-- name: SupprimerInvite :exec
DELETE FROM fetes_invites WHERE id = ? AND fete_id = ?;

-- Un mois apres la fete : allergies, telephones et mots des invites effaces.
-- name: OublierInvites :exec
UPDATE fetes_invites SET allergies = '', tel = '', mot = ''
WHERE (allergies <> '' OR tel <> '' OR mot <> '') AND fete_id IN (SELECT id FROM fetes WHERE jour < ?);

-- name: ExportFetes :many
SELECT id, titre, jour, debut, fin, lieu, message, reponse_avant, cree_le FROM fetes WHERE famille_id = ? ORDER BY id;

-- name: ExportInvites :many
SELECT i.* FROM fetes_invites i JOIN fetes f ON f.id = i.fete_id WHERE f.famille_id = ? ORDER BY i.id;
