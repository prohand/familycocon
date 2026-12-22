-- Frais de sante a rembourser, frais partages avec l'autre parent, heures de
-- la nounou, allergies, tailles, Wi-Fi des invites, recettes preferees.

-- Un frais de sante paye, et ce qui en revient. rappel : le jour ou l'on
-- s'inquiete si rien n'est arrive (un mois apres, repousse a chaque relance).
CREATE TABLE frais (
  id           INTEGER PRIMARY KEY,
  famille_id   INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id    INTEGER REFERENCES membres(id) ON DELETE SET NULL, -- pour qui
  titre        TEXT    NOT NULL,
  jour         TEXT    NOT NULL,
  montant      INTEGER NOT NULL, -- centimes
  secu         INTEGER NOT NULL DEFAULT 1, -- 1 : un retour est attendu
  mutuelle     INTEGER NOT NULL DEFAULT 1,
  clos         INTEGER NOT NULL DEFAULT 0, -- 1 : on n'attend plus rien
  rappel       TEXT    NOT NULL,
  operation_id INTEGER REFERENCES operations(id) ON DELETE SET NULL, -- ecrite au budget
  cree_par     INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le      INTEGER NOT NULL
);
CREATE INDEX frais_famille ON frais(famille_id, jour);
CREATE INDEX frais_membre ON frais(membre_id);
CREATE INDEX frais_operation ON frais(operation_id);
CREATE INDEX frais_cree_par ON frais(cree_par);
CREATE TABLE frais_retours (
  id           INTEGER PRIMARY KEY,
  frais_id     INTEGER NOT NULL REFERENCES frais(id) ON DELETE CASCADE,
  source       TEXT    NOT NULL, -- secu, mutuelle, autre
  jour         TEXT    NOT NULL,
  montant      INTEGER NOT NULL, -- centimes ; 0 : refuse, rien a recevoir
  operation_id INTEGER REFERENCES operations(id) ON DELETE SET NULL
);
CREATE INDEX frais_retours_frais ON frais_retours(frais_id);
CREATE INDEX frais_retours_operation ON frais_retours(operation_id);

-- Frais partages : une personne (l'autre parent), et la part qu'elle prend.
CREATE TABLE partages (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  part       INTEGER NOT NULL DEFAULT 50, -- pour cent
  cree_le    INTEGER NOT NULL
);
CREATE INDEX partages_famille ON partages(famille_id);
CREATE TABLE partages_lignes (
  id         INTEGER PRIMARY KEY,
  partage_id INTEGER NOT NULL REFERENCES partages(id) ON DELETE CASCADE,
  membre_id  INTEGER REFERENCES membres(id) ON DELETE SET NULL, -- pour quel enfant
  jour       TEXT    NOT NULL,
  libelle    TEXT    NOT NULL,
  montant    INTEGER NOT NULL, -- centimes
  par_nous   INTEGER NOT NULL DEFAULT 1, -- 1 : paye par la famille ; 0 : par l'autre
  reglement  INTEGER NOT NULL DEFAULT 0, -- 1 : argent donne pour se remettre a zero
  part       INTEGER NOT NULL DEFAULT 50, -- part de l'autre, au moment du frais
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX partages_lignes_partage ON partages_lignes(partage_id, jour);
CREATE INDEX partages_lignes_membre ON partages_lignes(membre_id);
CREATE INDEX partages_lignes_cree_par ON partages_lignes(cree_par);

-- Heures de la nounou. depart vide : encore la ; plus petit que l'arrivee :
-- partie apres minuit.
CREATE TABLE nounous (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX nounous_famille ON nounous(famille_id);
CREATE TABLE nounous_heures (
  id        INTEGER PRIMARY KEY,
  nounou_id INTEGER NOT NULL REFERENCES nounous(id) ON DELETE CASCADE,
  jour      TEXT    NOT NULL,
  arrivee   TEXT    NOT NULL,
  depart    TEXT    NOT NULL DEFAULT '',
  note      TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX nounous_heures_nounou ON nounous_heures(nounou_id, jour);

-- Allergies alimentaires (" arachide, lait "), lues par les menus.
CREATE TABLE allergies (
  membre_id  INTEGER PRIMARY KEY REFERENCES membres(id) ON DELETE CASCADE,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  texte      TEXT    NOT NULL
);
CREATE INDEX allergies_famille ON allergies(famille_id);

-- Tailles et pointures.
CREATE TABLE tailles (
  membre_id  INTEGER PRIMARY KEY REFERENCES membres(id) ON DELETE CASCADE,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  haut       TEXT    NOT NULL DEFAULT '',
  bas        TEXT    NOT NULL DEFAULT '',
  chaussures TEXT    NOT NULL DEFAULT '',
  note       TEXT    NOT NULL DEFAULT '',
  modifie_le INTEGER NOT NULL
);
CREATE INDEX tailles_famille ON tailles(famille_id);

-- Wi-Fi des invites, montre en QR code.
CREATE TABLE wifi (
  famille_id INTEGER PRIMARY KEY REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  cle        TEXT    NOT NULL DEFAULT '', -- vide : reseau ouvert
  cache      INTEGER NOT NULL DEFAULT 0
);

-- Recette preferee de la famille.
ALTER TABLE recettes ADD COLUMN favori INTEGER NOT NULL DEFAULT 0;

-- Les familles existantes ont les nouveaux modules (un parent peut les enlever).
UPDATE familles SET modules = modules || ',frais' WHERE modules <> '' AND instr(',' || modules || ',', ',frais,') = 0;
UPDATE familles SET modules = modules || ',nounou' WHERE modules <> '' AND instr(',' || modules || ',', ',nounou,') = 0;
