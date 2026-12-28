# Signing in

Every account is an admin and can do everything. Players need none: they are only names on a server's whitelist.

## Accounts kept by Respawn

This is the default. While there are no accounts, Respawn writes a setup code in its log at start, and the first visit asks for it. After that, accounts are managed from the command line:

```bash
docker compose exec respawn /respawn user list
docker compose exec respawn /respawn user add ana         # asks for a password, 12 characters or more
docker compose exec respawn /respawn user password ana    # also signs that account out everywhere
docker compose exec respawn /respawn user delete ana
```

## Single sign-on

Any OpenID Connect provider works. Create a confidential client there with this redirect address:

```text
https://respawn.example.com/auth/oidc/callback
```

And in `.env`:

| Variable | What it is |
|---|---|
| `RESPAWN_AUTH=oidc` | Turns it on. Password accounts stop working while it is |
| `RESPAWN_PUBLIC_URL` | The panel's address, such as `https://respawn.example.com` |
| `RESPAWN_OIDC_ISSUER` | The provider's issuer, exactly as it names itself, final slash included |
| `RESPAWN_OIDC_CLIENT_ID`, `RESPAWN_OIDC_CLIENT_SECRET` | From the client you created |
| `RESPAWN_OIDC_GROUP` | The group whose members can get in. Required, because everyone who gets in is an admin |
| `RESPAWN_OIDC_GROUPS_CLAIM` | The claim with a person's groups. Default `groups` |
| `RESPAWN_OIDC_SCOPES` | What to ask for besides `openid`. Default `profile email` |
| `RESPAWN_OIDC_LABEL` | The provider's name on the button. Default `SSO` |

If it goes wrong, the screen says little on purpose; the reason is in Respawn's log.

### Authentik

1. Create a group, such as `respawn-admins`, and put the admins in it.
2. Create an application with an OAuth2/OpenID provider: client type *Confidential*, the redirect address above, a signing key (without one, Respawn refuses its tokens), and *Include claims in id_token* on.
3. Bind the group to the application, so nobody else sees it in Authentik.
4. The issuer is `https://auth.example.com/application/o/<slug>/`. The default `profile` scope already carries the groups.
