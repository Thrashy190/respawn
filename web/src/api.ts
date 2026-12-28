import { useCallback, useEffect, useRef, useState } from "react";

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
  state: string;
  problem: string;
  online: { count: number; names: string[] } | null;
};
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
