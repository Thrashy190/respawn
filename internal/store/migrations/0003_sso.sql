-- Accounts from an OpenID Connect provider are known by its issuer and subject: a username can change there.
ALTER TABLE users
    ADD COLUMN oidc_issuer  TEXT NOT NULL DEFAULT '',
    ADD COLUMN oidc_subject TEXT NOT NULL DEFAULT '',
    ALTER COLUMN password_hash SET DEFAULT '',
    ADD CONSTRAINT one_way_to_sign_in CHECK ((password_hash = '') <> (oidc_subject = ''));

ALTER TABLE users DROP CONSTRAINT users_username_key;
CREATE UNIQUE INDEX users_local_username ON users (username) WHERE oidc_subject = '';
CREATE UNIQUE INDEX users_oidc ON users (oidc_issuer, oidc_subject) WHERE oidc_subject <> '';

-- Needed to end the session at the provider too
ALTER TABLE sessions ADD COLUMN id_token TEXT NOT NULL DEFAULT '';
