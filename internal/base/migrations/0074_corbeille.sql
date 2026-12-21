-- Corbeille : ce qu'on supprime (note, evenement, contact, vehicule) reste
-- 30 jours. « contenu » : les lignes supprimees, en JSON (voir
-- internal/appli/corbeille.go). prive_de : seul ce membre la voit (sa note
-- privee) ; 0 : les parents.
CREATE TABLE corbeille (
  id           INTEGER PRIMARY KEY,
  famille_id   INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  genre        TEXT    NOT NULL,
  titre        TEXT    NOT NULL,
  prive_de     INTEGER NOT NULL DEFAULT 0,
  supprime_par INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  supprime_le  INTEGER NOT NULL,
  contenu      TEXT    NOT NULL
);
CREATE INDEX corbeille_famille ON corbeille(famille_id, supprime_le);
CREATE INDEX corbeille_supprime_par ON corbeille(supprime_par);

-- Photos et documents de ces elements : gardes sur le disque avec eux.
CREATE TABLE corbeille_fichiers (
  corbeille_id INTEGER NOT NULL REFERENCES corbeille(id) ON DELETE CASCADE,
  famille_id   INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  fichier      TEXT    NOT NULL,
  taille       INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX corbeille_fichiers_corbeille ON corbeille_fichiers(corbeille_id);
CREATE INDEX corbeille_fichiers_famille ON corbeille_fichiers(famille_id);
