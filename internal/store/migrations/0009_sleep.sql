-- After how many minutes with nobody playing a server turns itself off; 0 is never.
ALTER TABLE servers ADD COLUMN idle_minutes INT NOT NULL DEFAULT 15 CHECK (idle_minutes BETWEEN 0 AND 1440);
-- Whether its players can turn it on by trying to join.
ALTER TABLE servers ADD COLUMN wake BOOLEAN NOT NULL DEFAULT true;
