-- Journal des nouvelles de la famille (7 jours).

-- name: AjouterJournal :exec
INSERT INTO journal (famille_id, membre_id, module, texte, url, pour, le) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: OublierJournal :exec
DELETE FROM journal WHERE famille_id = ? AND le < ?;

-- name: LireJournal :many
SELECT * FROM journal WHERE famille_id = ? AND le >= ? ORDER BY le DESC, id DESC LIMIT 500;
