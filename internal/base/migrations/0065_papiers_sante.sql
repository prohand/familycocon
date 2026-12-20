-- Module Papiers : carte d'identite, passeport, permis... de chaque membre
-- (ou d'un proche : titulaire ecrit a la main). La fin de validite et la
-- demande de renouvellement deviennent des echeances (module "papiers").
CREATE TABLE papiers (
  id          INTEGER PRIMARY KEY,
  famille_id  INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  titulaire   TEXT    NOT NULL DEFAULT '',  -- si ce n'est pas un membre
  genre       TEXT    NOT NULL DEFAULT 'cni',
  numero      TEXT    NOT NULL DEFAULT '',
  fin         TEXT    NOT NULL DEFAULT '',  -- 2031-04-12 ou '' (sans fin)
  avance_mois INTEGER NOT NULL DEFAULT 3,   -- rappel du renouvellement, mois avant la fin
  rangement   TEXT    NOT NULL DEFAULT '',  -- ou est range l'original
  notes       TEXT    NOT NULL DEFAULT '',
  cree_le     INTEGER NOT NULL
);
CREATE INDEX papiers_famille ON papiers(famille_id);

-- Module Sante : une fiche par membre (objet = le membre). Rendez-vous et
-- vaccins dans echeances et carnet (module "sante") ; taille et poids ici.
CREATE TABLE sante_mesures (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  jour       TEXT    NOT NULL,
  taille_mm  INTEGER NOT NULL DEFAULT 0,  -- 0 : pas mesuree ce jour-la
  poids_g    INTEGER NOT NULL DEFAULT 0,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX sante_mesures_membre ON sante_mesures(famille_id, membre_id, jour);

-- Les familles existantes ont les nouveaux modules (un parent peut les enlever).
UPDATE familles SET modules = modules || ',papiers' WHERE modules <> '' AND instr(modules, 'papiers') = 0;
UPDATE familles SET modules = modules || ',sante' WHERE modules <> '' AND instr(modules, 'sante') = 0;
