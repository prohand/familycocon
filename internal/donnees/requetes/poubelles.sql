-- Poubelles : bacs, jours de collecte, bacs sortis.

-- name: PoubellesFamille :many
SELECT * FROM poubelles WHERE famille_id = ? ORDER BY jour, id;

-- name: PoubelleParID :one
SELECT * FROM poubelles WHERE id = ? AND famille_id = ?;

-- name: CompterPoubelles :one
SELECT count(*) FROM poubelles WHERE famille_id = ?;

-- name: CreerPoubelle :exec
INSERT INTO poubelles (famille_id, nom, emoji, jour, rythme, depuis, ferie, rappel, membre_id, cree_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- Autre heure ou autre personne : le rappel peut encore partir ce soir.
-- name: ModifierPoubelle :exec
UPDATE poubelles SET nom = sqlc.arg(nom), emoji = sqlc.arg(emoji), jour = sqlc.arg(jour), rythme = sqlc.arg(rythme), depuis = sqlc.arg(depuis),
  ferie = sqlc.arg(ferie), rappele = CASE WHEN rappel = sqlc.arg(rappel) AND membre_id IS sqlc.arg(membre_id) THEN rappele ELSE '' END,
  rappel = sqlc.arg(rappel), membre_id = sqlc.arg(membre_id)
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- name: SupprimerPoubelle :exec
DELETE FROM poubelles WHERE id = ? AND famille_id = ?;

-- Bacs avec un rappel, toutes les familles (lu chaque minute).
-- name: PoubellesARappeler :many
SELECT * FROM poubelles WHERE rappel > 0 ORDER BY famille_id, jour, id;

-- name: PoubelleRappelee :exec
UPDATE poubelles SET rappele = ? WHERE id = ?;

-- name: SortiesPoubelles :many
SELECT s.* FROM poubelles_sorties s JOIN poubelles p ON p.id = s.poubelle_id
WHERE p.famille_id = sqlc.arg(famille_id) AND s.jour >= sqlc.arg(depuis);

-- name: SortirPoubelle :exec
INSERT INTO poubelles_sorties (poubelle_id, jour, membre_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: RentrerPoubelle :exec
DELETE FROM poubelles_sorties WHERE poubelle_id = ? AND jour = ?;

-- name: OublierSorties :exec
DELETE FROM poubelles_sorties WHERE jour < ?;

-- name: LibererPoubelles :exec
UPDATE poubelles SET membre_id = NULL WHERE famille_id = ? AND membre_id = ?;
