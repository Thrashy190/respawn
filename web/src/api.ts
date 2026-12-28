import { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";

export type User = { id: string; username: string; sso: boolean };
export type Session = { user: User | null; setup: boolean; sso?: string };
export type Server = {
  id: string;
  name: string;
  software: string;
  version: string;
  memoryMb: number;
  maxPlayers: number;
  port: number;
  address: string;
  /** What players type, or "" when Respawn does not know. */
  join: string;
  limitMb: number;
  options: Record<string, string>;
  /** How long it stays on with nobody playing; 0 is for ever. */
  idleMinutes: number;
  /** Its players can turn it on by trying to join. */
  wake: boolean;
  state: string;
  problem: string;
  online: { count: number; names: string[] } | null;
};
/** A program that runs a game. `mods` is what it calls its add-ons, or "" when it takes none. */
export type Software = { id: string; name: string; about: string; mods: string };
export type Edition = {
  id: string;
  name: string;
  about: string;
  software: Software[];
  options: { id: string; name: string; hint: string; maxLength: number }[] | null;
  account: string;
  operators: boolean;
  byName: boolean;
};
export type Game = { id: string; name: string; terms: { name: string; url: string }; editions: Edition[] };
export type Player = { uuid: string; name: string; op: boolean };
export type Mod = { projectId: string; slug: string; title: string; onClient: boolean };
export type FoundMod = Mod & { description: string; icon: string; downloads: number };
export type Backup = { id: string; version: string; sizeBytes: number; automatic: boolean; createdAt: string };

export type Usage = { cpu: number; memory: number };
export type Dashboard = {
  host: { memoryTotal: number; memoryUsed: number; diskTotal: number; diskUsed: number };
  usage: Record<string, Usage>;
  backups: (Backup & { serverId: string; serverName: string })[];
};

/** Fired when a request finds the session gone, so the app shows the sign-in screen. */
export const SIGNED_OUT = "respawn-signed-out";

/** Calls Respawn's API. It throws an Error whose message can be shown as it is. */
export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch("/api" + path, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new Error("Respawn does not answer");
  }
  const data = await res.json().catch(() => ({}));
  if (res.ok) return data as T;
  if (res.status === 401 && path !== "/login") window.dispatchEvent(new Event(SIGNED_OUT));
  throw new Error(data.error ?? `Something went wrong (${res.status})`);
}

/** The games this Respawn has. Everything about them comes from the server: the web app knows none by name. */
export const Games = createContext<Game[]>([]);

/** What a server runs. A game that this Respawn no longer has gives undefined. */
export function findKind(games: Game[], software: string) {
  for (const game of games)
    for (const edition of game.editions)
      for (const s of edition.software) if (s.id === software) return { game, edition, software: s };
}
export const useKind = (software: string) => findKind(useContext(Games), software);

/** Loads a path, again every `every` milliseconds when given, and whenever reload() is called. */
export function useApi<T>(path: string, every = 0) {
  const [data, setData] = useState<T>();
  const [error, setError] = useState("");
  const latest = useRef(0);

  const reload = useCallback(async () => {
    // Only the last request counts: a slow old answer must not cover a newer one
    const mine = ++latest.current;
    try {
      const next = await api<T>("GET", path);
      if (mine === latest.current) {
        setData(next);
        setError("");
      }
    } catch (e) {
      if (mine === latest.current) setError((e as Error).message);
    }
  }, [path]);

  useEffect(() => {
    void reload();
    const timer = every ? setInterval(() => document.hidden || void reload(), every) : undefined;
    return () => {
      latest.current++;
      clearInterval(timer);
    };
  }, [reload, every]);

  return { data, error, reload };
}

/** Runs what a button does: busy while it lasts, and the error when it fails. */
export function useAction() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  /** Says whether it worked. */
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setError("");
    try {
      await fn();
      return true;
    } catch (e) {
      setError((e as Error).message);
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { busy, error, run };
}
