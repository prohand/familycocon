-- Notes : modele (1) = liste a reutiliser (valise, rentree, Noel). Une
-- nouvelle note se cree depuis elle en un toucher (cases decochees).
ALTER TABLE notes ADD COLUMN modele INTEGER NOT NULL DEFAULT 0;
