-- Habitudes personnelles.

-- name: HabitudesMembre :many
SELECT * FROM habitudes WHERE famille_id = ? AND membre_id = ? ORDER BY id;

-- Celles des enfants, montrees aux parents.
-- name: HabitudesEnfants :many
SELECT h.* FROM habitudes h JOIN membres m ON m.id = h.membre_id
WHERE h.famille_id = ? AND m.role = 'enfant' ORDER BY m.id, h.id;

-- name: HabitudeParID :one
SELECT * FROM habitudes WHERE id = ? AND famille_id = ?;

-- name: CompterHabitudes :one
SELECT count(*) FROM habitudes WHERE famille_id = ? AND membre_id = ?;

-- name: CreerHabitude :one
INSERT INTO habitudes (famille_id, membre_id, nom, emoji, repetition, cible, rappel, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- Autre heure de rappel : il peut encore partir aujourd'hui.
-- name: ModifierHabitude :exec
UPDATE habitudes SET nom = sqlc.arg(nom), emoji = sqlc.arg(emoji), repetition = sqlc.arg(repetition), cible = sqlc.arg(cible),
  rappele_le = CASE WHEN rappel = sqlc.arg(rappel) THEN rappele_le ELSE '' END, rappel = sqlc.arg(rappel)
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- name: SupprimerHabitude :exec
DELETE FROM habitudes WHERE id = ? AND famille_id = ?;

-- Membre qui quitte la famille.
-- name: SupprimerHabitudesMembre :exec
DELETE FROM habitudes WHERE famille_id = ? AND membre_id = ?;

-- Jours faits depuis une date, pour toutes les habitudes d'une famille que
-- la page montre (celles du membre, et celles des enfants pour un parent).
-- name: JoursHabitudes :many
SELECT j.* FROM habitudes_jours j JOIN habitudes h ON h.id = j.habitude_id JOIN membres m ON m.id = h.membre_id
WHERE h.famille_id = sqlc.arg(famille_id) AND j.jour >= sqlc.arg(depuis)
  AND (h.membre_id = sqlc.arg(membre_id) OR (CAST(sqlc.arg(parent) AS INTEGER) = 1 AND m.role = 'enfant'));

-- Anciennes regles de ces memes habitudes, de la plus ancienne a la plus
-- recente : elles valent pour les jours avant jusqu_au.
-- name: ReglesAvantHabitudes :many
SELECT a.* FROM habitudes_avant a JOIN habitudes h ON h.id = a.habitude_id JOIN membres m ON m.id = h.membre_id
WHERE h.famille_id = sqlc.arg(famille_id) AND a.jusqu_au > sqlc.arg(depuis)
  AND (h.membre_id = sqlc.arg(membre_id) OR (CAST(sqlc.arg(parent) AS INTEGER) = 1 AND m.role = 'enfant'))
ORDER BY a.jusqu_au;

-- Changee deux fois le meme jour : la premiere regle notee reste.
-- name: NoterRegleAvant :exec
INSERT INTO habitudes_avant (habitude_id, jusqu_au, repetition, cible) VALUES (?, ?, ?, ?)
ON CONFLICT (habitude_id, jusqu_au) DO NOTHING;

-- Celles d'un membre, avec ce qui est deja fait ce jour-la (accueil).
-- name: HabitudesDuJour :many
SELECT h.*, CAST(coalesce(j.nombre, 0) AS INTEGER) AS fait FROM habitudes h
LEFT JOIN habitudes_jours j ON j.habitude_id = h.id AND j.jour = sqlc.arg(jour)
WHERE h.famille_id = sqlc.arg(famille_id) AND h.membre_id = sqlc.arg(membre_id) ORDER BY h.id;

-- name: JourHabitude :one
SELECT nombre FROM habitudes_jours WHERE habitude_id = ? AND jour = ?;

-- Une fois de plus, sans depasser la cible (deux touchers en meme temps :
-- les deux comptent).
-- name: AjouterJourHabitude :exec
INSERT INTO habitudes_jours (habitude_id, jour, nombre) VALUES (?, ?, 1)
ON CONFLICT (habitude_id, jour) DO UPDATE SET nombre = min(nombre + 1, (SELECT h.cible FROM habitudes h WHERE h.id = habitude_id));

-- name: NoterJourHabitude :exec
INSERT INTO habitudes_jours (habitude_id, jour, nombre) VALUES (?, ?, ?)
ON CONFLICT (habitude_id, jour) DO UPDATE SET nombre = excluded.nombre;

-- name: EffacerJourHabitude :exec
DELETE FROM habitudes_jours WHERE habitude_id = ? AND jour = ?;

-- Rappels : toutes les familles qui ont le module, avec leur fuseau.
-- name: HabitudesAvecRappel :many
SELECT h.*, f.fuseau FROM habitudes h JOIN familles f ON f.id = h.famille_id JOIN membres m ON m.id = h.membre_id
WHERE h.rappel <> '' AND instr(',' || f.modules || ',', ',habitudes,') > 0
  AND instr(',' || m.modules_caches || ',', ',habitudes,') = 0
ORDER BY h.id DESC LIMIT 5000;

-- 0 ligne : deja rappelee ce jour-la.
-- name: MarquerRappelHabitude :execrows
UPDATE habitudes SET rappele_le = sqlc.arg(jour) WHERE id = sqlc.arg(id) AND rappele_le <> sqlc.arg(jour);
