-- Menus : les ingredients du repas tels qu'ils etaient a son dernier envoi
-- aux courses. Repas modifie puis renvoye : seules les lignes nouvelles
-- partent (sinon les quantites deja sur la liste doublaient).
ALTER TABLE repas ADD COLUMN envoyes TEXT NOT NULL DEFAULT '';
-- Repas deja envoyes avant cette migration : tous leurs ingredients l'ont ete.
UPDATE repas SET envoyes = ingredients WHERE dans_courses = 1;
