const capital = (s: string) => s[0].toUpperCase() + s.slice(1);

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

export const software: Record<string, string> = { paper: "Paper", fabric: "Fabric", vanilla: "Vanilla" };

export const gigabytes = (mb: number) => `${+(mb / 1024).toFixed(1)} GB`;
