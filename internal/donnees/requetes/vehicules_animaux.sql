-- Vehicules, animaux, prestataires.

-- name: VehiculesFamille :many
SELECT * FROM vehicules WHERE famille_id = ? ORDER BY nom COLLATE NOCASE;

-- name: VehiculeParID :one
SELECT * FROM vehicules WHERE id = ? AND famille_id = ?;

-- name: CreerVehicule :one
INSERT INTO vehicules (famille_id, nom, genre, immatriculation, modele, kilometrage, notes, garage_id, assureur_id, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierVehicule :exec
UPDATE vehicules SET nom = ?, genre = ?, immatriculation = ?, modele = ?, notes = ?, garage_id = ?, assureur_id = ?
WHERE id = ? AND famille_id = ?;

-- Compteur baisse a la main (remplace) : une ligne datee d'avant (vieille
-- facture) ne le ramene pas a l'ancien. km_saisi_le dit quand ; la date de
-- creation de la fiche ne compte pas. decalage : heure locale, en secondes.
-- name: NoterKilometrage :exec
UPDATE vehicules SET kilometrage = sqlc.arg(km) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id) AND kilometrage < sqlc.arg(km)
  AND (km_saisi_le <= cree_le + 60 OR CAST(sqlc.arg(jour) AS TEXT) >= date(km_saisi_le + CAST(sqlc.arg(decalage) AS INTEGER), 'unixepoch'));

-- Kilometrage ecrit a la main sur la fiche (il peut baisser : compteur change).
-- km_saisi_le : la premiere fois, ou la derniere fois qu'il a baisse.
-- name: SaisirKilometrage :exec
UPDATE vehicules SET kilometrage = sqlc.arg(km), km_saisi = sqlc.arg(km),
  km_saisi_le = CASE WHEN km_saisi_le = 0 OR sqlc.arg(km) < kilometrage THEN sqlc.arg(le) ELSE km_saisi_le END
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- Une ligne du carnet corrigee ou supprimee donnait le compteur : il revient
-- au plus haut entre le dernier ecrit a la main et ce qui a ete note au carnet
-- depuis (rien ne change si on ne sait pas).
-- name: CorrigerKilometrage :exec
UPDATE vehicules SET kilometrage = max(km_saisi, (SELECT CAST(coalesce(max(c.km), 0) AS INTEGER) FROM carnet c
  WHERE c.famille_id = sqlc.arg(famille_id) AND c.module = 'vehicules' AND c.objet_id = sqlc.arg(id) AND c.cree_le >= vehicules.km_saisi_le
    AND (vehicules.km_saisi_le <= vehicules.cree_le + 60 OR c.jour >= date(vehicules.km_saisi_le + CAST(sqlc.arg(decalage) AS INTEGER), 'unixepoch'))))
WHERE vehicules.id = sqlc.arg(id) AND vehicules.famille_id = sqlc.arg(famille_id) AND vehicules.kilometrage = sqlc.arg(ancien)
  AND (vehicules.km_saisi_le > 0 OR EXISTS (SELECT 1 FROM carnet d WHERE d.famille_id = sqlc.arg(famille_id) AND d.module = 'vehicules'
    AND d.objet_id = sqlc.arg(id) AND d.km > 0));

-- name: AnimauxFamille :many
SELECT * FROM animaux WHERE famille_id = ? ORDER BY nom COLLATE NOCASE;

-- name: AnimalParID :one
SELECT * FROM animaux WHERE id = ? AND famille_id = ?;

-- name: CreerAnimal :one
INSERT INTO animaux (famille_id, nom, espece, race, naissance, puce, veterinaire, veterinaire_id, notes, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierAnimal :exec
UPDATE animaux SET nom = ?, espece = ?, race = ?, naissance = ?, puce = ?, veterinaire = ?, veterinaire_id = ?, notes = ?
WHERE id = ? AND famille_id = ?;

-- name: SupprimerAnimal :exec
DELETE FROM animaux WHERE id = ? AND famille_id = ?;

-- Noms seuls (rappels : pas une requete par echeance).
-- Les vehicules encore a la famille (rappels : pas ceux qui sont partis).
-- name: NomsVehicules :many
SELECT id, nom FROM vehicules WHERE famille_id = ? AND vendu_le = '';

-- name: ChangerVenduVehicule :exec
UPDATE vehicules SET vendu_le = sqlc.arg(vendu_le) WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);

-- name: NomsAnimaux :many
SELECT id, nom FROM animaux WHERE famille_id = ?;

-- name: CompterVehicules :one
SELECT count(*) FROM vehicules WHERE famille_id = ?;

-- name: CompterAnimaux :one
SELECT count(*) FROM animaux WHERE famille_id = ?;

-- Garanties : appareils.

-- name: GarantiesFamille :many
SELECT * FROM garanties WHERE famille_id = ? ORDER BY nom COLLATE NOCASE;

-- name: GarantieParID :one
SELECT * FROM garanties WHERE id = ? AND famille_id = ?;

-- name: CreerGarantie :one
INSERT INTO garanties (famille_id, nom, marque, achat, prix, garantie_mois, magasin, magasin_id, facture, notes, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- name: ModifierGarantie :exec
UPDATE garanties SET nom = ?, marque = ?, achat = ?, prix = ?, garantie_mois = ?, magasin = ?, magasin_id = ?, facture = ?, notes = ?
WHERE id = ? AND famille_id = ?;

-- name: SupprimerGarantie :exec
DELETE FROM garanties WHERE id = ? AND famille_id = ?;

-- name: NomsGaranties :many
SELECT id, nom FROM garanties WHERE famille_id = ?;

-- name: CompterGaranties :one
SELECT count(*) FROM garanties WHERE famille_id = ?;

-- Ou vont les depenses du vehicule dans le budget ('', 'commun', 'perso').
-- name: ChangerBudgetVehicule :exec
UPDATE vehicules SET budget = sqlc.arg(budget), budget_perso_de = sqlc.arg(budget_perso_de)
WHERE id = sqlc.arg(id) AND famille_id = sqlc.arg(famille_id);
