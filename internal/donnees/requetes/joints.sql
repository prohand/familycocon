-- Pieces jointes (documents) : voir internal/appli/joints.go.

-- name: JointsObjet :many
SELECT * FROM pieces_jointes WHERE famille_id = ? AND module = ? AND objet_id = ? ORDER BY id;

-- Toutes celles d'un module (liste des taches : une seule requete).
-- name: JointsModule :many
SELECT * FROM pieces_jointes WHERE famille_id = ? AND module = ? ORDER BY objet_id, id;

-- name: JointParID :one
SELECT * FROM pieces_jointes WHERE id = ? AND famille_id = ?;

-- name: CompterJointsObjet :one
SELECT count(*) FROM pieces_jointes WHERE famille_id = ? AND module = ? AND objet_id = ?;

-- Place prise par la famille (octets), corbeille comprise.
-- name: TailleJointsFamille :one
SELECT CAST(coalesce((SELECT sum(j.taille) FROM pieces_jointes j WHERE j.famille_id = sqlc.arg(famille_id)), 0)
  + coalesce((SELECT sum(f.taille) FROM corbeille_fichiers f WHERE f.famille_id = sqlc.arg(famille_id)), 0) AS INTEGER) AS taille;

-- name: AjouterJoint :one
INSERT INTO pieces_jointes (famille_id, module, objet_id, nom, type, taille, fichier, cree_par, cree_le)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING *;

-- Documents d'un objet qui disparait sans DELETE (fiche sante d'un membre
-- qui quitte la famille : il est desactive) : detaches, le menage les efface.
-- name: DetacherJointsObjet :exec
UPDATE pieces_jointes SET objet_id = 0 WHERE famille_id = ? AND module = ? AND objet_id = ?;

-- name: SupprimerJoint :exec
DELETE FROM pieces_jointes WHERE id = ? AND famille_id = ?;

-- Pieces dont l'objet n'existe plus (note ou projet supprime, tache retiree,
-- ligne du carnet supprimee avec son vehicule...). Une tache a la corbeille
-- garde les siennes : elle peut etre remise.
-- name: JointsOrphelins :many
SELECT j.* FROM pieces_jointes j
WHERE (j.module = 'notes' AND NOT EXISTS (SELECT 1 FROM notes n WHERE n.id = j.objet_id AND n.famille_id = j.famille_id))
   OR (j.module = 'taches' AND NOT EXISTS (SELECT 1 FROM taches t WHERE t.id = j.objet_id AND t.famille_id = j.famille_id AND t.active = 1)
       AND NOT EXISTS (SELECT 1 FROM corbeille k WHERE k.genre = 'taches' AND k.objet_id = j.objet_id AND k.famille_id = j.famille_id))
   OR (j.module = 'projets' AND NOT EXISTS (SELECT 1 FROM projets p WHERE p.id = j.objet_id AND p.famille_id = j.famille_id))
   OR (j.module = 'carnet' AND NOT EXISTS (SELECT 1 FROM carnet c WHERE c.id = j.objet_id AND c.famille_id = j.famille_id))
   OR (j.module = 'vehicules' AND NOT EXISTS (SELECT 1 FROM vehicules v WHERE v.id = j.objet_id AND v.famille_id = j.famille_id))
   OR (j.module = 'animaux' AND NOT EXISTS (SELECT 1 FROM animaux a WHERE a.id = j.objet_id AND a.famille_id = j.famille_id))
   OR (j.module = 'garanties' AND NOT EXISTS (SELECT 1 FROM garanties g WHERE g.id = j.objet_id AND g.famille_id = j.famille_id))
   OR (j.module = 'papiers' AND NOT EXISTS (SELECT 1 FROM papiers p WHERE p.id = j.objet_id AND p.famille_id = j.famille_id))
   OR (j.module = 'voyages' AND NOT EXISTS (SELECT 1 FROM voyages v WHERE v.id = j.objet_id AND v.famille_id = j.famille_id))
   OR (j.module = 'activites' AND NOT EXISTS (SELECT 1 FROM activites x WHERE x.id = j.objet_id AND x.famille_id = j.famille_id))
   OR (j.module = 'inventaire' AND NOT EXISTS (SELECT 1 FROM inventaire x WHERE x.id = j.objet_id AND x.famille_id = j.famille_id))
   OR (j.module = 'sante' AND NOT EXISTS (SELECT 1 FROM membres m WHERE m.id = j.objet_id AND m.famille_id = j.famille_id AND m.actif = 1))
LIMIT 500;

-- Export : sans les pieces des notes, taches et projets prives des autres membres
-- (ni celles du carnet de leurs projets prives), ni les pieces detachees
-- d'un objet supprime (objet_id = 0, en attente du menage).
-- name: ExportJoints :many
SELECT j.id, j.module, j.objet_id, j.nom, j.type, j.taille, j.cree_par, j.cree_le FROM pieces_jointes j
WHERE j.famille_id = sqlc.arg(famille_id) AND j.objet_id <> 0
  AND NOT (j.module = 'notes' AND EXISTS (SELECT 1 FROM notes n WHERE n.id = j.objet_id AND n.privee = 1 AND n.auteur_id IS NOT sqlc.arg(membre)))
  AND NOT (j.module = 'taches' AND EXISTS (SELECT 1 FROM taches t WHERE t.id = j.objet_id AND t.privee = 1 AND t.cree_par IS NOT sqlc.arg(membre)))
  AND NOT (j.module = 'projets' AND EXISTS (SELECT 1 FROM projets p WHERE p.id = j.objet_id AND p.perso_de <> 0 AND p.perso_de <> sqlc.arg(membre)))
  AND NOT (j.module = 'carnet' AND EXISTS (SELECT 1 FROM carnet c JOIN projets p ON p.id = c.objet_id AND c.module = 'projets'
    WHERE c.id = j.objet_id AND p.perso_de <> 0 AND p.perso_de <> sqlc.arg(membre)))
ORDER BY j.id;

-- Tous les fichiers du dossier pieces cites par la base (pieces du carnet,
-- photos des notes, pieces jointes) : remise des fichiers apres une
-- restauration et menage des fichiers qui ne sont plus cites.
-- Une nouvelle table qui garde un fichier dans pieces doit etre ajoutee ici.
-- name: FichiersConnus :many
SELECT famille_id, fichier FROM pieces
UNION ALL SELECT famille_id, fichier FROM photos_notes
UNION ALL SELECT famille_id, fichier FROM pieces_jointes
UNION ALL SELECT famille_id, photo FROM recettes WHERE photo <> ''
UNION ALL SELECT famille_id, photo FROM inventaire WHERE photo <> ''
UNION ALL SELECT famille_id, fichier FROM corbeille_fichiers;
