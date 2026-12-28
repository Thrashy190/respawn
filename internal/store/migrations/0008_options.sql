-- Which software there is depends on the games Respawn has, which the code knows.
ALTER TABLE servers DROP CONSTRAINT servers_software_check;
ALTER TABLE servers ADD CHECK (software <> '');
-- What a game lets one choose when the server is made, such as the world's seed.
ALTER TABLE servers ADD COLUMN options JSONB NOT NULL DEFAULT '{}';
