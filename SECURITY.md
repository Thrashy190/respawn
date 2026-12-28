# Security

## Reporting a vulnerability

Please do not open a public issue. Use [Report a vulnerability](https://github.com/Thrashy190/respawn/security/advisories/new), which only the maintainer can see. Say what an attacker could do and how to reproduce it.

This is a project maintained in spare time, so an answer can take some days. There is no bug bounty.

## Who controls the panel controls Docker

Respawn talks to Docker through its socket. The API only offers what the panel does, never free Docker commands, but someone who took over the Respawn process could use the socket for anything: read the data of every other container of that Docker, or start one that reads the files of the user Docker runs as (with ordinary Docker, that is root).

- Prefer [rootless Docker](https://docs.docker.com/engine/security/rootless/), so that user is not root.
- If the machine also has things that matter, such as a password manager, give Respawn a Linux user of its own with its own rootless Docker.
- Keep the panel off the internet: only its admins need it. Players do not.

## What Respawn does about it

- Every account is an admin, so there are none for players. Passwords are kept as Argon2id hashes and sessions as SHA-256 hashes. With single sign-on, a group is required.
- Game servers run in containers without privileges, with a memory limit, on a network where they cannot reach each other. They can reach the internet, which they need.
- Only people on the whitelist can join, with their identity checked by Mojang (Java) or Microsoft (Bedrock). The remote console is never published.
- The router, which strangers do reach, runs without privileges, Docker or the database. It can only read which address goes to which server, and ask the panel to turn one on.
- Someone who knows a server's address and the name of one of its players can turn it on, though not get in: the name is checked against the list before the game checks the account. Turn that off in the server's settings if it matters.

## What it does not protect against

- **Mods and plugins.** They are other people's programs with full access to that server's world. Add the ones you trust.
- **Operators inside the game**, who can use every Minecraft command.
- **Traffic without HTTPS.** Put the panel behind a reverse proxy before others reach it ([docs/deployment.md](docs/deployment.md)).
- **Whoever reads the setup code in the log before the setup is done.**

## Supported versions

Only the [latest release](https://github.com/Thrashy190/respawn/releases/latest) gets fixes.
