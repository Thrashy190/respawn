import { findKind, type Game } from "./api";

export const capital = (s: string) => s[0].toUpperCase() + s.slice(1);

/** How each state reads, and the colour that goes with it. */
export function describeState(state: string): { label: string; tone: "on" | "off" | "wait" | "bad" } {
  switch (state) {
    case "running":
      return { label: "On", tone: "on" };
    case "stopped":
      return { label: "Off", tone: "off" };
    case "crashing":
    case "unhealthy":
    case "unknown":
      return { label: capital(state), tone: "bad" };
    default: // starting, preparing, stopping, backing up…
      return { label: capital(state) + "…", tone: "wait" };
  }
}

/** Whether the server's own process is there: its log moves and it can be stopped. */
export const isUp = (state: string) => ["running", "starting", "unhealthy", "crashing"].includes(state);

/** Whether Respawn is doing something to it, and has to finish first. */
export const isBusy = (state: string) => !isUp(state) && state !== "stopped" && state !== "unknown";

export function size(bytes: number): string {
  const units = ["B", "KB", "MB", "GB"];
  let i = 0;
  while (bytes >= 1000 && i < units.length - 1) {
    bytes /= 1000;
    i++;
  }
  return `${i > 0 && bytes < 10 ? bytes.toFixed(1) : Math.round(bytes)} ${units[i]}`;
}

/** Splits servers by game, in the order the games come. The ones of no known game go last. */
export function byGame<S extends { software: string }>(games: Game[], servers: S[]): { id: string; name: string; servers: S[] }[] {
  const of = (s: S) => findKind(games, s.software)?.game.id;
  return [
    ...games.map((g) => ({ id: g.id, name: g.name, servers: servers.filter((s) => of(s) === g.id) })),
    { id: "", name: "Other", servers: servers.filter((s) => !of(s)) },
  ].filter((group) => group.servers.length > 0);
}

export const gigabytes = (mb: number) => `${+(mb / 1024).toFixed(1)} GB`;

/** How long ago something was, in words. */
export function ago(date: string, now = Date.now()): string {
  const minutes = Math.round((now - Date.parse(date)) / 60_000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min ago`;
  if (minutes < 48 * 60) return `${Math.round(minutes / 60)} h ago`;
  return `${Math.round(minutes / 1440)} days ago`;
}

/** What to paint a line of the log with. */
export function lineTone(line: string): "bad" | "wait" | "mine" | undefined {
  if (line.startsWith("> ")) return "mine";
  if (/\b(ERROR|FATAL)\b|Exception\b/.test(line)) return "bad";
  if (/\bWARN(ING)?\b/.test(line)) return "wait";
}
