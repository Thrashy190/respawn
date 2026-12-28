# CLAUDE.md

Guidance for Claude Code when working in this repository.

The maintainer writes in Spanish: **reply to them in Spanish**. Everything in the repository is **English**. The app is **Respawn** in docs and on screen; `respawn` is the command, the module and the image.

See `README.md` for users, `docs/architecture.md` for how it works, and `make help` for the commands. Run `make check` before finishing.

## Rules that are easy to break

- **Commits are the release notes** (Conventional Commits). CI releases with semantic-release: never tag by hand.
- **The web app is embedded.** Editing `web/src` changes nothing until `make build` runs again. `web/dist/.gitkeep` must exist for `go:embed` in a fresh clone; `keepDist` in `web/vite.config.ts` puts it back.
- **The state of a server is never stored.** Ask Docker (`Manager.Get`).
- **Turn saving back on** after `save-off`, whatever happens, or the world stops being saved in silence.
- **Never send the game's `stop` command**: Docker's restart policy brings the server back. Stop the container.
- **Tests do not reach the internet or start game servers**; a change in what Docker is asked for is also tried with a real one.
- **Ports bind to `127.0.0.1` by default**: Docker publishes past the firewall.
