import { useEffect, useState } from "react";
import { api, type Backup, type Server, useAction, useApi } from "./api";
import { isBusy, size } from "./format";
import { Confirm, Problem } from "./ui";

export function Backups({ server, onChange }: { server: Server; onChange: () => Promise<void> }) {
  const path = `/servers/${server.id}/backups`;
  const { data, error, reload } = useApi<Backup[]>(path);
  const [asking, setAsking] = useState<{ what: "restore" | "delete"; backup: Backup }>();
  const action = useAction();
  const busy = action.busy || isBusy(server.state);

  // Making one goes on in the background: look again when the server is free
  useEffect(() => void reload(), [server.state, reload]);

  const change = (method: string, at: string) =>
    action.run(async () => {
      await api(method, path + at);
      await Promise.all([reload(), onChange()]);
    });

  return (
    <section>
      <div className="title">
        <p className="muted">The world, the settings and the mods. People can keep playing while one is made.</p>
        <button className="primary" disabled={busy} onClick={() => change("POST", "")}>
          Back up now
        </button>
      </div>
      <Problem>{action.error || error}</Problem>
      {data?.length === 0 && <p className="empty">No backups yet.</p>}
      <ul className="list">
        {data?.map((b) => (
          <li key={b.id}>
            <strong>{new Date(b.createdAt).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" })}</strong>
            <span className="muted">
              {b.version} · {size(b.sizeBytes)} · {b.automatic ? "automatic" : "made by hand"}
            </span>
            <a className="button quiet end" href={`/api${path}/${b.id}/file`} download>
              Download
            </a>
            <button className="quiet" disabled={busy} onClick={() => setAsking({ what: "restore", backup: b })}>
              Restore
            </button>
            <button className="quiet" disabled={busy} onClick={() => setAsking({ what: "delete", backup: b })}>
              Delete
            </button>
          </li>
        ))}
      </ul>
      {asking?.what === "restore" && (
        <Confirm title="Go back to this backup?" action="Restore" onClose={() => setAsking(undefined)} onYes={() => change("POST", `/${asking.backup.id}/restore`)}>
          Whoever is playing gets disconnected. The world as it is now is backed up first, so you can come back to it.
        </Confirm>
      )}
      {asking?.what === "delete" && (
        <Confirm title="Delete this backup?" action="Delete" onClose={() => setAsking(undefined)} onYes={() => change("DELETE", `/${asking.backup.id}`)}>
          It cannot be brought back. The server is not touched.
        </Confirm>
      )}
    </section>
  );
}
