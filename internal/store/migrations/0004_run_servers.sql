ALTER TABLE servers
    -- Where players connect on this machine
    ADD COLUMN port        INTEGER NOT NULL UNIQUE CHECK (port BETWEEN 1 AND 65535),
    ADD COLUMN max_players INTEGER NOT NULL DEFAULT 10 CHECK (max_players BETWEEN 1 AND 1000),
    -- What players type, when it is not this machine's address (a tunnel's, for example). Only shown.
    ADD COLUMN address     TEXT NOT NULL DEFAULT '',
    -- The Docker volume with the world. Restoring a backup changes it for a new one.
    ADD COLUMN volume      TEXT NOT NULL DEFAULT '';
