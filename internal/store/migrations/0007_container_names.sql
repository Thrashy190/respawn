-- The Docker container's name. It has the server's name in it, so it changes on the next start after a rename.
ALTER TABLE servers ADD COLUMN container TEXT NOT NULL DEFAULT '';
UPDATE servers SET container = 'respawn-' || id;
