-- Journal des nouvelles de la famille (7 jours).

-- name: AjouterJournal :exec
INSERT INTO journal (famille_id, membre_id, module, texte, url, pour, le) VALUES (?, ?, ?, ?, ?, ?, ?);

-- Tache ou note cachee apres coup : ses nouvelles deja ecrites (son adresse,
-- ou son titre) ne sont plus montrees qu'a " pour ". seul = 1 : meme celles qui
-- etaient deja reservees a quelques membres ; trouvees par le titre seul (une
-- autre tache peut porter le meme), seulement si " pour " les voyait deja.
-- name: ReserverJournal :exec
UPDATE journal SET pour = sqlc.arg(pour) WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module)
  AND (pour = '' OR CAST(sqlc.arg(seul) AS INTEGER) = 1)
  AND (url = sqlc.arg(adresse) OR instr(url, sqlc.arg(adresse) || '/') = 1
    OR (CAST(sqlc.arg(titre) AS TEXT) <> '' AND instr(texte, sqlc.arg(titre)) > 0 AND (pour = '' OR instr(pour, sqlc.arg(pour)) > 0)));

-- Objet supprime : ses nouvelles restent, sans adresse (SQLite redonne son
-- numero au suivant, qui s'ouvrirait a sa place).
-- name: DetacherJournal :exec
UPDATE journal SET url = '' WHERE famille_id = sqlc.arg(famille_id) AND module = sqlc.arg(module)
  AND (url = sqlc.arg(adresse) OR instr(url, sqlc.arg(adresse) || '/') = 1 OR instr(url, sqlc.arg(adresse) || '?') = 1);

-- name: OublierJournal :exec
DELETE FROM journal WHERE famille_id = ? AND le < ?;

-- name: LireJournal :many
SELECT * FROM journal WHERE famille_id = ? AND le >= ? ORDER BY le DESC, id DESC LIMIT 500;

-- Menage de chaque heure : les nouvelles trop vieilles de toutes les familles
-- (une famille qui n'ecrit plus rien garderait les siennes sinon).
-- name: PurgerJournal :execrows
DELETE FROM journal WHERE le < ?;
