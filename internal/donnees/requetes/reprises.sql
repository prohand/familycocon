-- Reprise d'une autre appli (voir migration 0092).

-- 0 ligne : deja repris.
-- name: NoterReprise :execrows
INSERT INTO reprises (membre_id, source, cle) VALUES (?, ?, ?)
ON CONFLICT DO NOTHING;

-- Membre parti.
-- name: OublierReprises :exec
DELETE FROM reprises WHERE membre_id = ?;
