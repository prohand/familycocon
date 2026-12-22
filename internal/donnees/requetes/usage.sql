-- Tri des modules : ceux que personne n'ouvre.

-- name: UsageModules :many
SELECT * FROM modules_usage WHERE famille_id = ?;

-- name: NoterUsage :exec
INSERT INTO modules_usage (famille_id, module, jour) VALUES (?, ?, ?)
ON CONFLICT (famille_id, module) DO UPDATE SET jour = excluded.jour;

-- Un module allume dont on ne sait encore rien : on compte a partir d'aujourd'hui.
-- name: CommencerUsage :exec
INSERT INTO modules_usage (famille_id, module, jour) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- Module eteint : on recommencera a compter s'il est rallume.
-- name: OublierUsage :exec
DELETE FROM modules_usage WHERE famille_id = ? AND module = ?;

-- name: NoterTri :exec
UPDATE familles SET tri_le = ? WHERE id = ?;
