-- Taches d'un projet : sa page les montre. Le projet supprime, elles restent,
-- sans projet.
ALTER TABLE taches ADD COLUMN projet_id INTEGER REFERENCES projets(id) ON DELETE SET NULL;
CREATE INDEX taches_projet ON taches(projet_id) WHERE projet_id IS NOT NULL;

-- Taches reprises de Tududi avant cette version : elles n'etaient reliees a
-- leur projet que par une categorie personnelle du meme nom (coupe a 30
-- caracteres, avec " ... " en un seul signe, le 8230). Un seul projet doit
-- porter ce nom : le prive de ce membre d'abord, sinon un projet partage.
UPDATE taches SET projet_id = COALESCE(
  (SELECT CASE WHEN count(*) = 1 THEN max(p.id) END
   FROM projets p JOIN categories_taches k ON k.id = taches.categorie_id
   WHERE p.famille_id = taches.famille_id AND p.perso_de = taches.cree_par
     AND (k.nom = p.nom OR (length(p.nom) > 30 AND k.nom = trim(substr(p.nom, 1, 29)) || char(8230)))),
  (SELECT CASE WHEN count(*) = 1 THEN max(p.id) END
   FROM projets p JOIN categories_taches k ON k.id = taches.categorie_id
   WHERE p.famille_id = taches.famille_id AND p.perso_de = 0
     AND (k.nom = p.nom OR (length(p.nom) > 30 AND k.nom = trim(substr(p.nom, 1, 29)) || char(8230)))))
WHERE cree_par IN (SELECT r.membre_id FROM reprises r WHERE r.source = 'tududi')
  AND categorie_id IN (SELECT k.id FROM categories_taches k WHERE k.perso_de = taches.cree_par);
