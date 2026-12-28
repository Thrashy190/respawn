import { type FormEvent, useState } from "react";
import { api, type Player, type Server, useAction, useApi, useKind } from "./api";
import { Problem } from "./ui";

export function Players({ server }: { server: Server }) {
  const path = `/servers/${server.id}/players`;
  const { data, error, reload } = useApi<Player[]>(path);
  const [name, setName] = useState("");
  const action = useAction();
  const edition = useKind(server.software)?.edition;

  const change = (method: string, at: string, body?: unknown) =>
    action.run(async () => {
      await api(method, path + at, body);
      await reload();
    });
  const add = async (e: FormEvent) => {
    e.preventDefault();
    if (await change("POST", "", { name })) setName("");
  };

  return (
    <section>
      <p className="muted">Only these people can join. Each needs a {edition?.account ?? "game account"}, not an account in Respawn.</p>
      <form className="inline" onSubmit={add}>
        <input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder={`Name of their ${edition?.account ?? "game account"}`}
          aria-label="Player name"
          maxLength={40}
          autoComplete="off"
          spellCheck={false}
        />
        <button className="primary" disabled={action.busy || !name.trim()}>
          Add
        </button>
      </form>
      <Problem>{action.error || error}</Problem>
      {data?.length === 0 && <p className="empty">Nobody can join yet.</p>}
      <ul className="list">
        {data?.map((p) => (
          <li key={p.uuid}>
            <strong>{p.name}</strong>
            {server.online?.names.includes(p.name) && <span className="state on">Playing</span>}
            {edition?.operators && (
              <label className="check end" title="Can use every command inside the game">
                <input type="checkbox" checked={p.op} disabled={action.busy} onChange={(e) => change("PATCH", `/${p.uuid}`, { op: e.target.checked })} />
                <span>Operator</span>
              </label>
            )}
            <button className={edition?.operators ? "quiet" : "quiet end"} disabled={action.busy} onClick={() => change("DELETE", `/${p.uuid}`)}>
              Remove
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
