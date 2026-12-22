-- Tri des modules, fetes et invites, activites, covoiturage, inventaire,
-- petits souvenirs.

-- Dernier jour ou quelqu'un a ouvert chaque module (page " Faire le tri ").
CREATE TABLE modules_usage (
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  module     TEXT    NOT NULL,
  jour       TEXT    NOT NULL,
  PRIMARY KEY (famille_id, module)
) WITHOUT ROWID;
-- Dernier tri, ou dernier " Plus tard ".
ALTER TABLE familles ADD COLUMN tri_le TEXT NOT NULL DEFAULT '';

-- Une fete (gouter d'anniversaire) et ses invites. jeton : le lien pour
-- repondre sans compte (vide : aucun). Garde en clair : il doit pouvoir etre
-- montre de nouveau, et s'arrete tout seul le lendemain de la fete.
CREATE TABLE fetes (
  id            INTEGER PRIMARY KEY,
  famille_id    INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  titre         TEXT    NOT NULL,
  jour          TEXT    NOT NULL,
  debut         TEXT    NOT NULL DEFAULT '', -- 14:30
  fin           TEXT    NOT NULL DEFAULT '',
  lieu          TEXT    NOT NULL DEFAULT '',
  message       TEXT    NOT NULL DEFAULT '',
  reponse_avant TEXT    NOT NULL DEFAULT '',
  jeton         TEXT    NOT NULL DEFAULT '',
  cree_le       INTEGER NOT NULL
);
CREATE INDEX fetes_famille ON fetes(famille_id, jour);
CREATE UNIQUE INDEX fetes_jeton ON fetes(jeton) WHERE jeton <> '';
CREATE TABLE fetes_invites (
  id         INTEGER PRIMARY KEY,
  fete_id    INTEGER NOT NULL REFERENCES fetes(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  reponse    INTEGER NOT NULL DEFAULT 0, -- 0 : on attend, 1 : vient, 2 : ne vient pas
  allergies  TEXT    NOT NULL DEFAULT '',
  tel        TEXT    NOT NULL DEFAULT '',
  mot        TEXT    NOT NULL DEFAULT '',
  repondu_le INTEGER NOT NULL DEFAULT 0, -- reponse arrivee par le lien ; 0 : notee par un parent
  cree_le    INTEGER NOT NULL
);
CREATE INDEX fetes_invites_fete ON fetes_invites(fete_id);

-- Activites (judo, musique) : le club, l'equipement. Dates et documents :
-- tables communes (echeances, carnet, pieces_jointes).
CREATE TABLE activites (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  nom        TEXT    NOT NULL,
  club       TEXT    NOT NULL DEFAULT '',
  contact_id INTEGER REFERENCES contacts(id) ON DELETE SET NULL,
  lieu       TEXT    NOT NULL DEFAULT '',
  seances    TEXT    NOT NULL DEFAULT '', -- mercredi 14 h
  prix       INTEGER NOT NULL DEFAULT 0,  -- centimes, pour la saison
  equipement TEXT    NOT NULL DEFAULT '', -- un objet par ligne
  notes      TEXT    NOT NULL DEFAULT '',
  arretee    INTEGER NOT NULL DEFAULT 0,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX activites_famille ON activites(famille_id);
CREATE INDEX activites_membre ON activites(membre_id);
CREATE INDEX activites_contact ON activites(contact_id);

-- Covoiturage avec d'autres familles, chacun son tour. jours : " 1,4 "
-- (1 lundi ... 7 dimanche). aller, retour : l'heure, vide : pas ce trajet.
-- rotation : semaine ou jour. alterne : 1, le retour est a la suivante.
CREATE TABLE covoiturages (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  jours      TEXT    NOT NULL,
  aller      TEXT    NOT NULL DEFAULT '',
  retour     TEXT    NOT NULL DEFAULT '',
  rotation   TEXT    NOT NULL,
  alterne    INTEGER NOT NULL DEFAULT 0,
  vacances   INTEGER NOT NULL DEFAULT 0, -- 1 : aussi pendant les vacances
  depuis     TEXT    NOT NULL,           -- premier jour
  rappel     INTEGER NOT NULL DEFAULT 1, -- prevenir la veille de notre tour
  rappele    TEXT    NOT NULL DEFAULT '',
  note       TEXT    NOT NULL DEFAULT '',
  jeton      TEXT    NOT NULL DEFAULT '', -- lien de lecture pour les autres familles
  jeton_fin  TEXT    NOT NULL DEFAULT '',
  cree_le    INTEGER NOT NULL
);
CREATE INDEX covoiturages_famille ON covoiturages(famille_id);
CREATE UNIQUE INDEX covoiturages_jeton ON covoiturages(jeton) WHERE jeton <> '';
CREATE TABLE covoiturages_familles (
  id             INTEGER PRIMARY KEY,
  covoiturage_id INTEGER NOT NULL REFERENCES covoiturages(id) ON DELETE CASCADE,
  nom            TEXT    NOT NULL,
  tel            TEXT    NOT NULL DEFAULT '',
  nous           INTEGER NOT NULL DEFAULT 0,
  rang           INTEGER NOT NULL
);
CREATE INDEX covoiturages_familles_covoiturage ON covoiturages_familles(covoiturage_id);
-- Un seul trajet change. qui vide : pas de trajet ce jour-la.
CREATE TABLE covoiturages_fois (
  covoiturage_id INTEGER NOT NULL REFERENCES covoiturages(id) ON DELETE CASCADE,
  jour           TEXT    NOT NULL,
  sens           TEXT    NOT NULL, -- aller, retour
  qui            INTEGER REFERENCES covoiturages_familles(id) ON DELETE CASCADE,
  PRIMARY KEY (covoiturage_id, jour, sens)
) WITHOUT ROWID;
CREATE INDEX covoiturages_fois_qui ON covoiturages_fois(qui);

-- Inventaire pour l'assurance.
CREATE TABLE inventaire (
  id          INTEGER PRIMARY KEY,
  famille_id  INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom         TEXT    NOT NULL,
  piece       TEXT    NOT NULL, -- salon, chambre
  marque      TEXT    NOT NULL DEFAULT '',
  serie       TEXT    NOT NULL DEFAULT '',
  valeur      INTEGER NOT NULL DEFAULT 0, -- centimes
  achat       TEXT    NOT NULL DEFAULT '',
  note        TEXT    NOT NULL DEFAULT '',
  photo       TEXT    NOT NULL DEFAULT '', -- fichier du dossier pieces
  garantie_id INTEGER REFERENCES garanties(id) ON DELETE SET NULL,
  cree_le     INTEGER NOT NULL
);
CREATE INDEX inventaire_famille ON inventaire(famille_id, piece);
CREATE INDEX inventaire_garantie ON inventaire(garantie_id);

-- Petits souvenirs : mots droles, premieres fois.
CREATE TABLE souvenirs (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER REFERENCES membres(id) ON DELETE SET NULL, -- de qui
  genre      TEXT    NOT NULL, -- mot, premiere, moment
  texte      TEXT    NOT NULL,
  jour       TEXT    NOT NULL,
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX souvenirs_famille ON souvenirs(famille_id, jour);
CREATE INDEX souvenirs_membre ON souvenirs(membre_id);
CREATE INDEX souvenirs_cree_par ON souvenirs(cree_par);

-- Les familles existantes ont les nouveaux modules (un parent peut les enlever).
UPDATE familles SET modules = modules || ',activites' WHERE modules <> '' AND instr(',' || modules || ',', ',activites,') = 0;
UPDATE familles SET modules = modules || ',covoiturage' WHERE modules <> '' AND instr(',' || modules || ',', ',covoiturage,') = 0;
UPDATE familles SET modules = modules || ',fetes' WHERE modules <> '' AND instr(',' || modules || ',', ',fetes,') = 0;
UPDATE familles SET modules = modules || ',souvenirs' WHERE modules <> '' AND instr(',' || modules || ',', ',souvenirs,') = 0;
UPDATE familles SET modules = modules || ',inventaire' WHERE modules <> '' AND instr(',' || modules || ',', ',inventaire,') = 0;
-- Une reponse d'invite previent les parents qui recoivent deja l'agenda.
UPDATE membres SET push_modules = push_modules || ',fetes'
WHERE role = 'parent' AND instr(',' || push_modules || ',', ',agenda,') > 0 AND instr(',' || push_modules || ',', ',fetes,') = 0;
