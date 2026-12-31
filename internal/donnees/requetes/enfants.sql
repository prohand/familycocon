-- Espace enfants.

-- name: MissionsActives :many
SELECT * FROM missions WHERE famille_id = ? AND active = 1 ORDER BY enfant_id, id;

-- name: MissionParID :one
SELECT * FROM missions WHERE id = ? AND famille_id = ? AND active = 1;

-- name: CreerMission :one
INSERT INTO missions (famille_id, enfant_id, titre, emoji, etoiles, categorie, repetition, sans_verification, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- La meme mission donnee a l'instant au meme enfant (double envoi).
-- name: MissionIdentiqueRecente :one
SELECT count(*) FROM missions
WHERE famille_id = ? AND enfant_id = ? AND titre = ? AND etoiles = ? AND categorie = ? AND repetition = ? AND sans_verification = ?
  AND active = 1 AND cree_par = ? AND cree_le >= ?;

-- name: ModifierMission :exec
UPDATE missions SET enfant_id = ?, titre = ?, emoji = ?, etoiles = ?, categorie = ?, repetition = ?, sans_verification = ?
WHERE id = ? AND famille_id = ?;

-- name: RetirerMission :exec
UPDATE missions SET active = 0 WHERE id = ? AND famille_id = ?;

-- name: MissionsFaitesOccurrences :many
SELECT missions_faites.* FROM missions_faites JOIN missions ON missions.id = missions_faites.mission_id
WHERE missions.famille_id = ? AND missions.active = 1 AND missions_faites.occurrence IN (sqlc.slice('occurrences'));

-- Une mission refusee peut etre recochee ; une mission validee ne bouge plus.
-- Une mission marquee " pas faite " pour la periode ne se coche plus.
-- La mission doit etre a la famille ; 0 ligne si elle est deja cochee.
-- Mission " pas besoin de verifier " (sans_verification) : validee tout de
-- suite (decide_le = coche_le, decide_par vide : personne n'a decide).
-- name: CocherMission :execrows
INSERT INTO missions_faites (mission_id, occurrence, etat, etoiles, coche_le, decide_le)
SELECT m.id, sqlc.arg(occurrence), CASE WHEN m.sans_verification = 1 THEN 'validee' ELSE 'attente' END,
  sqlc.arg(etoiles), sqlc.arg(coche_le), CASE WHEN m.sans_verification = 1 THEN sqlc.arg(coche_le) ELSE NULL END
FROM missions m WHERE m.id = sqlc.arg(mission_id) AND m.famille_id = sqlc.arg(famille_id)
  AND NOT EXISTS (SELECT 1 FROM etoiles_bonus b WHERE b.mission_id = m.id AND b.occurrence = sqlc.arg(occurrence))
ON CONFLICT (mission_id, occurrence) DO UPDATE SET
  etat = excluded.etat, etoiles = excluded.etoiles, coche_le = excluded.coche_le, decide_par = NULL, decide_le = excluded.decide_le
WHERE missions_faites.etat = 'refusee';

-- name: AnnulerCoche :exec
DELETE FROM missions_faites WHERE mission_id = ? AND occurrence = ? AND etat = 'attente'
  AND mission_id IN (SELECT m.id FROM missions m WHERE m.famille_id = ?);

-- name: FaiteMissionParID :one
SELECT missions_faites.*, missions.titre, missions.emoji, missions.enfant_id
FROM missions_faites JOIN missions ON missions.id = missions_faites.mission_id
WHERE missions_faites.id = ? AND missions.famille_id = ?;

-- name: DeciderMission :execrows
UPDATE missions_faites SET etat = ?, decide_par = ?, decide_le = ? WHERE missions_faites.id = ? AND missions_faites.etat = 'attente'
  AND mission_id IN (SELECT m.id FROM missions m WHERE m.famille_id = ?);

-- name: MissionsEnAttente :many
SELECT missions_faites.id, missions_faites.mission_id, missions_faites.etoiles, missions_faites.coche_le, missions.titre, missions.emoji, missions.enfant_id
FROM missions_faites JOIN missions ON missions.id = missions_faites.mission_id
WHERE missions.famille_id = ? AND missions_faites.etat = 'attente'
ORDER BY missions_faites.coche_le;

-- name: EtoilesGagnees :one
SELECT CAST(coalesce(sum(missions_faites.etoiles), 0) AS INTEGER)
FROM missions_faites JOIN missions ON missions.id = missions_faites.mission_id
WHERE missions.enfant_id = ? AND missions_faites.etat = 'validee';

-- name: EtoilesEchangees :one
SELECT
  CAST(coalesce(sum(CASE WHEN etat = 'confirme' THEN prix ELSE 0 END), 0) AS INTEGER) AS depensees,
  CAST(coalesce(sum(CASE WHEN etat = 'attente' THEN prix ELSE 0 END), 0) AS INTEGER) AS reservees
FROM echanges WHERE enfant_id = ?;

-- name: MissionsValideesDepuis :many
SELECT missions_faites.etoiles, missions_faites.decide_le, missions.titre, missions.emoji
FROM missions_faites JOIN missions ON missions.id = missions_faites.mission_id
WHERE missions.enfant_id = ? AND missions_faites.etat = 'validee' AND missions_faites.decide_le >= ?
ORDER BY missions_faites.decide_le DESC;

-- name: RecompensesActives :many
SELECT * FROM recompenses WHERE famille_id = ? AND active = 1 ORDER BY prix, id;

-- name: RecompenseParID :one
SELECT * FROM recompenses WHERE id = ? AND famille_id = ? AND active = 1;

-- name: CreerRecompense :one
INSERT INTO recompenses (famille_id, titre, emoji, prix, cree_le) VALUES (?, ?, ?, ?, ?) RETURNING *;

-- La meme recompense ajoutee a l'instant (double envoi).
-- name: RecompenseIdentiqueRecente :one
SELECT count(*) FROM recompenses WHERE famille_id = ? AND titre = ? AND emoji = ? AND prix = ? AND active = 1 AND cree_le >= ?;

-- name: ModifierRecompense :exec
UPDATE recompenses SET titre = ?, emoji = ?, prix = ? WHERE id = ? AND famille_id = ?;

-- name: RetirerRecompense :exec
UPDATE recompenses SET active = 0 WHERE id = ? AND famille_id = ?;

-- name: CreerEchange :one
INSERT INTO echanges (recompense_id, enfant_id, prix, etat, demande_le) VALUES (?, ?, ?, 'attente', ?) RETURNING *;

-- Une demande deja en attente pour cette recompense (double envoi).
-- name: EchangeEnAttente :one
SELECT count(*) FROM echanges WHERE recompense_id = ? AND enfant_id = ? AND etat = 'attente';

-- name: EchangeParID :one
SELECT echanges.*, recompenses.titre, recompenses.emoji
FROM echanges JOIN recompenses ON recompenses.id = echanges.recompense_id
WHERE echanges.id = ? AND recompenses.famille_id = ?;

-- name: DeciderEchange :execrows
UPDATE echanges SET etat = ?, decide_par = ?, decide_le = ? WHERE echanges.id = ? AND echanges.etat = 'attente'
  AND recompense_id IN (SELECT r.id FROM recompenses r WHERE r.famille_id = ?);

-- name: EchangesEnAttente :many
SELECT echanges.*, recompenses.titre, recompenses.emoji
FROM echanges JOIN recompenses ON recompenses.id = echanges.recompense_id
WHERE recompenses.famille_id = ? AND echanges.etat = 'attente' ORDER BY echanges.demande_le;

-- name: EchangesEnfant :many
SELECT echanges.*, recompenses.titre, recompenses.emoji
FROM echanges JOIN recompenses ON recompenses.id = echanges.recompense_id
WHERE echanges.enfant_id = ? ORDER BY echanges.demande_le DESC LIMIT 20;

-- Etoiles donnees ou retirees par un parent.

-- name: AjouterBonus :exec
INSERT INTO etoiles_bonus (famille_id, enfant_id, etoiles, motif, par, le) VALUES (?, ?, ?, ?, ?, ?);

-- name: EtoilesBonus :one
SELECT CAST(coalesce(sum(etoiles), 0) AS INTEGER) FROM etoiles_bonus WHERE enfant_id = ?;

-- name: BonusRecents :many
SELECT etoiles, motif, le FROM etoiles_bonus WHERE enfant_id = ? ORDER BY le DESC LIMIT 8;

-- Bonus d'un instant (double envoi) : meme enfant, meme motif, 10 dernieres secondes.
-- name: BonusIdentiqueRecent :one
SELECT count(*) FROM etoiles_bonus WHERE enfant_id = ? AND etoiles = ? AND motif = ? AND le >= ?;

-- Mission " pas faite " : un parent retire des etoiles pour la periode
-- (occurrence). 0 ligne si la mission est cochee (a valider) ou validee pour
-- cette periode, ou si elle est deja marquee pas faite (double envoi).
-- name: MarquerPasFaite :execrows
INSERT INTO etoiles_bonus (famille_id, enfant_id, etoiles, motif, par, le, mission_id, occurrence)
SELECT m.famille_id, m.enfant_id, sqlc.arg(etoiles), sqlc.arg(motif), sqlc.arg(par), sqlc.arg(le), m.id, sqlc.arg(occurrence)
FROM missions m WHERE m.id = sqlc.arg(mission_id) AND m.famille_id = sqlc.arg(famille_id) AND m.active = 1
  AND NOT EXISTS (SELECT 1 FROM missions_faites f WHERE f.mission_id = m.id AND f.occurrence = sqlc.arg(occurrence)
    AND f.etat IN ('attente', 'validee'))
ON CONFLICT DO NOTHING;

-- Le parent s'est trompe : les etoiles sont rendues.
-- name: AnnulerPasFaite :execrows
DELETE FROM etoiles_bonus WHERE mission_id = ? AND occurrence = ? AND famille_id = ?;

-- name: PasFaitesOccurrences :many
SELECT mission_id, occurrence, etoiles, le FROM etoiles_bonus
WHERE famille_id = ? AND mission_id IS NOT NULL AND occurrence IN (sqlc.slice('occurrences'));

-- Un parent valide directement une mission (sans que l'enfant l'ait cochee) :
-- etoiles gagnees tout de suite. Possible si la mission est a faire, a
-- refaire ou a valider ; 0 ligne si elle est deja validee (double envoi) ou
-- marquee " pas faite " pour la periode.
-- name: ValiderDirectement :execrows
INSERT INTO missions_faites (mission_id, occurrence, etat, etoiles, coche_le, decide_par, decide_le)
SELECT m.id, sqlc.arg(occurrence), 'validee', m.etoiles, sqlc.arg(le), sqlc.arg(par), sqlc.arg(le)
FROM missions m WHERE m.id = sqlc.arg(mission_id) AND m.famille_id = sqlc.arg(famille_id) AND m.active = 1
  AND NOT EXISTS (SELECT 1 FROM etoiles_bonus b WHERE b.mission_id = m.id AND b.occurrence = sqlc.arg(occurrence))
ON CONFLICT (mission_id, occurrence) DO UPDATE SET
  etat = 'validee', etoiles = excluded.etoiles, coche_le = excluded.coche_le, decide_par = excluded.decide_par, decide_le = excluded.decide_le
WHERE missions_faites.etat IN ('refusee', 'attente');

-- Un enfant quitte la famille : ses missions cochees ne sont plus a valider,
-- ses demandes de recompense sont refusees (etoiles rendues), ses missions
-- sont retirees.
-- name: RetirerCochesEnfant :exec
DELETE FROM missions_faites WHERE etat = 'attente'
  AND mission_id IN (SELECT m.id FROM missions m WHERE m.famille_id = ? AND m.enfant_id = ?);

-- name: RefuserEchangesEnfant :exec
UPDATE echanges SET etat = 'refuse', decide_le = ? WHERE enfant_id = ? AND etat = 'attente'
  AND recompense_id IN (SELECT r.id FROM recompenses r WHERE r.famille_id = ?);

-- name: RetirerMissionsEnfant :exec
UPDATE missions SET active = 0 WHERE famille_id = ? AND enfant_id = ?;

-- Argent de poche (tirelire de chaque enfant).

-- name: SoldePoche :one
SELECT CAST(coalesce(sum(montant), 0) AS INTEGER) FROM poche WHERE famille_id = ? AND enfant_id = ?;

-- name: SoldesPoche :many
SELECT enfant_id, CAST(coalesce(sum(montant), 0) AS INTEGER) AS solde, count(*) AS nombre FROM poche WHERE famille_id = ? GROUP BY enfant_id;

-- name: MouvementsPoche :many
SELECT * FROM poche WHERE famille_id = ? AND enfant_id = ? ORDER BY jour DESC, id DESC LIMIT ?;

-- name: AjouterPoche :one
INSERT INTO poche (famille_id, enfant_id, jour, montant, libelle, auto, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- Double envoi : la meme ligne, ecrite par la meme personne a l'instant.
-- name: PocheIdentiqueRecente :one
SELECT count(*) FROM poche WHERE famille_id = ? AND enfant_id = ? AND montant = ? AND libelle = ? AND cree_par = ? AND auto = 0 AND cree_le >= ?;

-- name: SupprimerPoche :exec
DELETE FROM poche WHERE id = ? AND famille_id = ?;

-- name: CompterPoche :one
SELECT count(*) FROM poche WHERE famille_id = ? AND enfant_id = ?;

-- name: ReglePoche :one
SELECT * FROM poche_regles WHERE enfant_id = ? AND famille_id = ?;

-- Regle modifiee : le dernier versement fait est garde (un versement deja
-- fait ce jour-la n'est pas refait).
-- name: EcrireReglePoche :exec
INSERT INTO poche_regles (enfant_id, famille_id, montant, frequence, depuis, dernier) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (enfant_id) DO UPDATE SET montant = excluded.montant, frequence = excluded.frequence, depuis = excluded.depuis;

-- Le jour du dernier versement automatique (regle arretee puis remise : il
-- n'est pas refait).
-- name: DernierVersementPoche :one
SELECT CAST(coalesce(max(jour), '') AS TEXT) FROM poche WHERE famille_id = ? AND enfant_id = ? AND auto = 1;

-- name: SupprimerReglePoche :exec
DELETE FROM poche_regles WHERE enfant_id = ? AND famille_id = ?;

-- name: NoterReglePoche :exec
UPDATE poche_regles SET dernier = ? WHERE enfant_id = ? AND famille_id = ?;

-- name: ExportPoche :many
SELECT * FROM poche WHERE famille_id = ?;

-- name: ExportReglesPoche :many
SELECT * FROM poche_regles WHERE famille_id = ?;

-- La repetition d'une mission change : ce qui est deja coche, valide ou
-- marque " pas fait " compte pour la periode en cours de la nouvelle regle.
-- La derniere fois compte, meme faite un autre jour que celui en cours.
-- name: DerniereMissionFaite :one
SELECT occurrence, coche_le, etat, decide_le FROM missions_faites WHERE mission_id = ? AND etat <> 'refusee' ORDER BY coche_le DESC, id DESC LIMIT 1;

-- name: ChangerPeriodeFaite :exec
UPDATE OR IGNORE missions_faites SET occurrence = sqlc.arg(nouvelle) WHERE mission_id = sqlc.arg(mission_id) AND occurrence = sqlc.arg(ancienne);

-- name: DernierePasFaite :one
SELECT occurrence, le FROM etoiles_bonus WHERE mission_id = ? AND occurrence IS NOT NULL ORDER BY le DESC, id DESC LIMIT 1;

-- name: ChangerPeriodePasFaite :exec
UPDATE OR IGNORE etoiles_bonus SET occurrence = sqlc.arg(nouvelle) WHERE mission_id = sqlc.arg(mission_id) AND occurrence = sqlc.arg(ancienne);
