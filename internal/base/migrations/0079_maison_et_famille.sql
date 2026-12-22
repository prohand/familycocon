-- Devoirs et sac (emploi du temps), reserves, compteurs, prets, medicaments,
-- listes de cadeaux et voyages.

-- Affaires a prendre pour un cours (" maillot, bonnet ").
ALTER TABLE ecole_cours ADD COLUMN affaires TEXT NOT NULL DEFAULT '';

-- Sac pret pour ce jour-la.
CREATE TABLE ecole_sacs (
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  jour       TEXT    NOT NULL,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  PRIMARY KEY (membre_id, jour)
) WITHOUT ROWID;
CREATE INDEX ecole_sacs_famille ON ecole_sacs(famille_id);

-- Devoirs : pour un jour, avec la matiere (nom d'un cours, ou autre).
CREATE TABLE ecole_devoirs (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  matiere    TEXT    NOT NULL DEFAULT '',
  texte      TEXT    NOT NULL,
  jour       TEXT    NOT NULL, -- a rendre ce jour-la (2026-12-24)
  fait_le    INTEGER NOT NULL DEFAULT 0,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX ecole_devoirs_famille ON ecole_devoirs(famille_id, jour);
CREATE INDEX ecole_devoirs_membre ON ecole_devoirs(membre_id);

-- Reserves : ce qu'il reste a la maison.
CREATE TABLE reserves (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  lieu       TEXT    NOT NULL, -- congelateur, frigo, placard, cave
  nombre     INTEGER NOT NULL DEFAULT 1,
  detail     TEXT    NOT NULL DEFAULT '', -- " 500 g ", " pour 4 "
  limite     TEXT    NOT NULL DEFAULT '', -- date limite (vide : aucune)
  cree_le    INTEGER NOT NULL
);
CREATE INDEX reserves_famille ON reserves(famille_id, limite);

-- Compteurs (eau, electricite, gaz) et leurs releves.
CREATE TABLE compteurs (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  genre      TEXT    NOT NULL, -- eau, electricite, gaz, autre
  unite      TEXT    NOT NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX compteurs_famille ON compteurs(famille_id);
CREATE TABLE compteurs_releves (
  id          INTEGER PRIMARY KEY,
  compteur_id INTEGER NOT NULL REFERENCES compteurs(id) ON DELETE CASCADE,
  jour        TEXT    NOT NULL,
  valeur      INTEGER NOT NULL, -- milliemes d'unite
  neuf        INTEGER NOT NULL DEFAULT 0, -- 1 : premier releve d'un compteur remplace
  UNIQUE (compteur_id, jour)
);

-- Objets pretes ou empruntes.
CREATE TABLE prets (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  objet      TEXT    NOT NULL,
  emprunte   INTEGER NOT NULL DEFAULT 0, -- 0 : prete a qui, 1 : emprunte a qui
  qui        TEXT    NOT NULL,
  depuis     TEXT    NOT NULL,
  retour     TEXT    NOT NULL DEFAULT '', -- retour prevu (vide : aucun)
  rendu_le   TEXT    NOT NULL DEFAULT '',
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX prets_famille ON prets(famille_id, rendu_le);
CREATE INDEX prets_cree_par ON prets(cree_par);

-- Medicaments (parents) : heures " 08:00,20:00 " (vide : si besoin).
CREATE TABLE medicaments (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  membre_id  INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  dose       TEXT    NOT NULL DEFAULT '', -- " 1 comprime "
  heures     TEXT    NOT NULL DEFAULT '',
  tous_les   INTEGER NOT NULL DEFAULT 1, -- tous les N jours, depuis du
  du         TEXT    NOT NULL,
  au         TEXT    NOT NULL DEFAULT '', -- dernier jour (vide : sans fin)
  stock      INTEGER NOT NULL DEFAULT -1, -- prises restantes (-1 : pas suivi)
  note       TEXT    NOT NULL DEFAULT '',
  rappele    TEXT    NOT NULL DEFAULT '', -- dernier rappel envoye (" 2026-12-22 08:00 ")
  cree_le    INTEGER NOT NULL
);
CREATE INDEX medicaments_famille ON medicaments(famille_id);
CREATE INDEX medicaments_membre ON medicaments(membre_id);
CREATE TABLE medicaments_prises (
  medicament_id INTEGER NOT NULL REFERENCES medicaments(id) ON DELETE CASCADE,
  jour          TEXT    NOT NULL,
  heure         TEXT    NOT NULL,
  pris_le       INTEGER NOT NULL,
  par           INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  PRIMARY KEY (medicament_id, jour, heure)
) WITHOUT ROWID;
CREATE INDEX medicaments_prises_par ON medicaments_prises(par);

-- Listes de cadeaux. propose_par <> pour_id : idee d'un autre, que la
-- personne concernee ne voit pas ; reserve_par : jamais montre a pour_id.
CREATE TABLE cadeaux (
  id          INTEGER PRIMARY KEY,
  famille_id  INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  pour_id     INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  propose_par INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  titre       TEXT    NOT NULL,
  lien        TEXT    NOT NULL DEFAULT '',
  detail      TEXT    NOT NULL DEFAULT '',
  prix        INTEGER NOT NULL DEFAULT 0, -- centimes (0 : inconnu)
  secret      INTEGER NOT NULL DEFAULT 0, -- 1 : idee d'un autre, cachee a pour_id
  reserve_par INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  offert_le   TEXT    NOT NULL DEFAULT '',
  cree_le     INTEGER NOT NULL
);
CREATE INDEX cadeaux_famille ON cadeaux(famille_id, pour_id);
CREATE INDEX cadeaux_pour ON cadeaux(pour_id);
CREATE INDEX cadeaux_propose_par ON cadeaux(propose_par);
CREATE INDEX cadeaux_reserve_par ON cadeaux(reserve_par);

-- Voyages : dates, voyageurs, reservations, valise.
CREATE TABLE voyages (
  id         INTEGER PRIMARY KEY,
  famille_id INTEGER NOT NULL REFERENCES familles(id) ON DELETE CASCADE,
  nom        TEXT    NOT NULL,
  emoji      TEXT    NOT NULL,
  du         TEXT    NOT NULL,
  au         TEXT    NOT NULL,
  adresse    TEXT    NOT NULL DEFAULT '',
  notes      TEXT    NOT NULL DEFAULT '',
  budget     INTEGER NOT NULL DEFAULT 0, -- centimes (0 : aucun)
  cree_par   INTEGER REFERENCES membres(id) ON DELETE SET NULL,
  cree_le    INTEGER NOT NULL
);
CREATE INDEX voyages_famille ON voyages(famille_id, au);
CREATE INDEX voyages_cree_par ON voyages(cree_par);
CREATE TABLE voyages_membres (
  voyage_id INTEGER NOT NULL REFERENCES voyages(id) ON DELETE CASCADE,
  membre_id INTEGER NOT NULL REFERENCES membres(id) ON DELETE CASCADE,
  PRIMARY KEY (voyage_id, membre_id)
) WITHOUT ROWID;
CREATE INDEX voyages_membres_membre ON voyages_membres(membre_id);
CREATE TABLE voyages_resas (
  id        INTEGER PRIMARY KEY,
  voyage_id INTEGER NOT NULL REFERENCES voyages(id) ON DELETE CASCADE,
  genre     TEXT    NOT NULL, -- transport, hebergement, activite, autre
  titre     TEXT    NOT NULL,
  jour      TEXT    NOT NULL DEFAULT '',
  heure     TEXT    NOT NULL DEFAULT '',
  reference TEXT    NOT NULL DEFAULT '',
  prix      INTEGER NOT NULL DEFAULT 0, -- centimes
  operation_id INTEGER REFERENCES operations(id) ON DELETE SET NULL -- ecrite au budget
);
CREATE INDEX voyages_resas_voyage ON voyages_resas(voyage_id);
CREATE INDEX voyages_resas_operation ON voyages_resas(operation_id);
-- Valise : membre_id NULL, pour tout le monde.
CREATE TABLE voyages_valise (
  id        INTEGER PRIMARY KEY,
  voyage_id INTEGER NOT NULL REFERENCES voyages(id) ON DELETE CASCADE,
  membre_id INTEGER REFERENCES membres(id) ON DELETE CASCADE,
  texte     TEXT    NOT NULL,
  pret      INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX voyages_valise_voyage ON voyages_valise(voyage_id);
CREATE INDEX voyages_valise_membre ON voyages_valise(membre_id);

-- Absence notee par un voyage : elle le suit (dates, voyageurs, suppression).
ALTER TABLE absences ADD COLUMN voyage_id INTEGER REFERENCES voyages(id) ON DELETE CASCADE;
CREATE INDEX absences_voyage ON absences(voyage_id);

-- Les familles existantes ont les nouveaux modules (un parent peut les enlever).
UPDATE familles SET modules = modules || ',reserves' WHERE modules <> '' AND instr(',' || modules || ',', ',reserves,') = 0;
UPDATE familles SET modules = modules || ',compteurs' WHERE modules <> '' AND instr(',' || modules || ',', ',compteurs,') = 0;
UPDATE familles SET modules = modules || ',prets' WHERE modules <> '' AND instr(',' || modules || ',', ',prets,') = 0;
UPDATE familles SET modules = modules || ',medicaments' WHERE modules <> '' AND instr(',' || modules || ',', ',medicaments,') = 0;
UPDATE familles SET modules = modules || ',cadeaux' WHERE modules <> '' AND instr(',' || modules || ',', ',cadeaux,') = 0;
UPDATE familles SET modules = modules || ',voyages' WHERE modules <> '' AND instr(',' || modules || ',', ',voyages,') = 0;
-- Cadeaux et voyages previennent ceux qui recoivent deja les nouvelles de l'agenda.
UPDATE membres SET push_modules = push_modules || ',cadeaux'
WHERE instr(',' || push_modules || ',', ',agenda,') > 0 AND instr(',' || push_modules || ',', ',cadeaux,') = 0;
UPDATE membres SET push_modules = push_modules || ',voyages'
WHERE instr(',' || push_modules || ',', ',agenda,') > 0 AND instr(',' || push_modules || ',', ',voyages,') = 0;
