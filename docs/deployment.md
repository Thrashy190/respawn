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

### An address for each server

The game tells the server which address the player typed, so one port is enough for every Minecraft Java server. Respawn's router reads it and passes the connection on. You set it up once; servers made later work without touching it.

1. In `.env`, add `router` to `COMPOSE_PROFILES` and set `RESPAWN_DOMAIN=play.example.com`. Run `docker compose up -d`.
2. Point your tunnel at the router, `127.0.0.1:25500`, instead of at a server.
3. In your DNS, add a record `*.play.example.com`: a `CNAME` to the tunnel's name. With Cloudflare, leave it as "DNS only".
4. If the tunnel gives a port other than `25565`, set `RESPAWN_JOIN_PORT` to it. The panel then shows `survival.play.example.com:12345`.

The port can be hidden with an SRV record, `_minecraft._tcp.survival.play.example.com`, one for each server. A single one for all of them, `*.play.example.com`, works where the DNS provider allows it; set `RESPAWN_JOIN_SRV=true` then. In both cases **players need Minecraft 26.4 or later**: older games follow the record but tell the router where it led and not what was typed.

**playit.gg:** its Minecraft Java tunnels refuse a player who typed a name that is not playit.gg's, so step 3 is not enough there. Use the SRV record, with Minecraft 26.4 or later and the tunnel's own name as its target, or a plain TCP tunnel, which is part of their paid plan. `dig +short _minecraft._tcp.<the tunnel's name> SRV` says the tunnel's port.

Bedrock does not say which address was typed: each of those servers needs a tunnel of its own (UDP) to the port its page shows.

### Servers that turn off and on by themselves

A server with nobody in it saves its world and turns off after 15 minutes. With the router, a Minecraft Java server turns on when someone on its list tries to join: they read that it is waking up and try again half a minute later. Both can be changed in each server's settings. A server you stop by hand can be woken too, unless you turn that off.

Bedrock servers turn off when empty, but have to be started from the panel.

### playit.gg

1. Make an account at [playit.gg](https://playit.gg), add an agent of the Docker kind, and copy its secret key.
2. In `.env`, add `COMPOSE_PROFILES=playit` and `PLAYIT_SECRET_KEY=` with the key, and run `docker compose up -d`.
3. On playit.gg, give that agent a tunnel with local address `127.0.0.1` and the port the server's page shows: a Minecraft Java one, or a Minecraft Bedrock one. With the router, one Java tunnel to `25500` serves every Java server.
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
