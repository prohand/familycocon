-- Papiers : documents detaches des que le papier est supprime (comme 0056).
-- Sans cela, le papier suivant reprenait l'id du papier supprime (pas
-- d'AUTOINCREMENT) et montrait son scan.
CREATE TRIGGER joints_papiers AFTER DELETE ON papiers BEGIN
  UPDATE pieces_jointes SET objet_id = 0 WHERE famille_id = OLD.famille_id AND module = 'papiers' AND objet_id = OLD.id;
END;
UPDATE pieces_jointes SET objet_id = 0
WHERE module = 'papiers' AND NOT EXISTS (SELECT 1 FROM papiers p WHERE p.id = pieces_jointes.objet_id AND p.famille_id = pieces_jointes.famille_id);
-- Papiers d'un membre deja parti : son prenom devient le titulaire ecrit.
UPDATE papiers SET titulaire = coalesce((SELECT m.nom FROM membres m WHERE m.id = papiers.membre_id), ''), membre_id = NULL
WHERE membre_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM membres m WHERE m.id = papiers.membre_id AND m.famille_id = papiers.famille_id AND m.actif = 1);
-- Sante d'un membre deja parti (desactive, pas supprime : ON DELETE CASCADE
-- ne jouait pas) : mesures effacees, documents detaches.
DELETE FROM sante_mesures WHERE NOT EXISTS (SELECT 1 FROM membres m WHERE m.id = sante_mesures.membre_id AND m.famille_id = sante_mesures.famille_id AND m.actif = 1);
UPDATE pieces_jointes SET objet_id = 0
WHERE module = 'sante' AND NOT EXISTS (SELECT 1 FROM membres m WHERE m.id = pieces_jointes.objet_id AND m.famille_id = pieces_jointes.famille_id AND m.actif = 1);
