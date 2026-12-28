# Deployment

Start with the [quick start](https://github.com/Thrashy190/respawn#quick-start). Read [SECURITY.md](https://github.com/Thrashy190/respawn/blob/main/SECURITY.md) too: it says what giving Respawn access to Docker means.

## HTTPS

Put the panel behind a reverse proxy, and keep it on `127.0.0.1`. With Caddy:

```text
respawn.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

```bash
# .env
RESPAWN_PUBLIC_URL=https://respawn.example.com
RESPAWN_TRUSTED_PROXIES=172.16.0.0/12
```

`172.16.0.0/12` covers the addresses Docker usually gives its networks, which is where a proxy on the same machine seems to come from. The panel is for its admins only, so a private network or a VPN is a better place for it than the internet.

## Letting players in

By default a game server answers only on the machine itself, on the port its settings show. Pick one way out:

| Way | What players need | What to do |
|---|---|---|
| A TCP tunnel, such as [playit.gg](https://playit.gg) | Nothing | See [below](#playitgg). Your address stays hidden and the router untouched. All the traffic goes through someone else's service |
| A VPN, such as Tailscale | The VPN | `RESPAWN_GAME_BIND=` the machine's VPN address |
| The home network | To be at home | `RESPAWN_GAME_BIND=` the machine's address there |

An HTTP tunnel, such as Cloudflare Tunnel, does not work: Minecraft does not speak HTTP.

Then write the address in the server's settings, so it is at hand when someone asks. Whichever way it is, only people on the whitelist get in.

### playit.gg

1. Make an account at [playit.gg](https://playit.gg), add an agent of the Docker kind, and copy its secret key.
2. In `.env`, add `COMPOSE_PROFILES=playit` and `PLAYIT_SECRET_KEY=` with the key, and run `docker compose up -d`.
3. On playit.gg, give that agent a Minecraft Java tunnel with local address `127.0.0.1` and the port the server's page shows.
4. Write the address playit.gg gives you in the server's settings.

The agent uses the machine's own network, so **whoever gets into your playit.gg account could point a tunnel at anything that answers on this machine**. Use two-step sign-in there.

## Backups

They hold what is in the server's folder except what is downloaded again at start, and live in the `respawn_data` volume, **on the same disk as the worlds**. Download the ones you care about, or copy that volume elsewhere.

Respawn's own database has the list of servers, their settings and who can play:

```bash
docker compose exec -T db pg_dump -U respawn respawn > respawn.sql
```

## Removing it

Delete the servers from the panel first: `docker compose down` leaves their containers running and their worlds in Docker volumes. Then `docker compose down --volumes` removes the panel, its database and the backups.
