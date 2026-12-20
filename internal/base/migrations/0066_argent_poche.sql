-- Argent de poche : la tirelire de chaque enfant. Une ligne par mouvement
-- (montant en centimes : positif = recu, negatif = depense).
CREATE TABLE poche (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  enfant_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  jour       TEXT    NOT NULL,
  montant    INTEGER NOT NULL,
  libelle    TEXT    NOT NULL DEFAULT '',
  auto       INTEGER NOT NULL DEFAULT 0,  -- 1 : verse par la regle automatique
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX poche_enfant ON poche(famille_id, enfant_id, jour);

-- Argent de poche automatique : montant verse chaque semaine ou chaque mois
-- a partir du jour depuis ; dernier : jour du dernier versement fait.
CREATE TABLE poche_regles (
  enfant_id  INTEGER PRIMARY KEY REFERENCES membres(id) ON DELETE CASCADE,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  montant    INTEGER NOT NULL,
  frequence  TEXT    NOT NULL DEFAULT 'semaine',  -- semaine ou mois
  depuis     TEXT    NOT NULL,
  dernier    TEXT    NOT NULL DEFAULT ''
);
