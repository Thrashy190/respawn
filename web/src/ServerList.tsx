import { type FormEvent, useState } from "react";
import { api, type Server, useAction, useApi } from "./api";
import { gigabytes, software } from "./format";
import { Dialog, Field, Problem, State } from "./ui";

export function ServerList() {
  const { data, error } = useApi<Server[]>("/servers", 4000);
  const [creating, setCreating] = useState(false);
  return (
    <>
      <div className="title">
        <h1>Servers</h1>
        <button className="primary" onClick={() => setCreating(true)}>
          New server
        </button>
      </div>
      <Problem>{error}</Problem>
      {data?.length === 0 && <p className="empty">There are no servers yet. Make one, start it, and add who can play.</p>}
      <ul className="servers">
        {data?.map((s) => (
          <li key={s.id}>
            <a href={`#/servers/${s.id}`}>
              <strong>{s.name}</strong>
              <span className="muted">
                {software[s.software]} {s.version} · {gigabytes(s.memoryMb)}
              </span>
              <span className="muted">{s.online && `${s.online.count} of ${s.maxPlayers} playing`}</span>
              <State state={s.state} />
            </a>
          </li>
        ))}
      </ul>
      {creating && <NewServer onClose={() => setCreating(false)} />}
    </>
  );
}

const about: Record<string, string> = {
  paper: "Fast, and takes plugins. Players join with their normal game.",
  fabric: "Takes mods. Many need to be in each player's game too.",
  vanilla: "The game exactly as Mojang makes it.",
};

function NewServer({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState("");
  const [kind, setKind] = useState("paper");
  const [version, setVersion] = useState("");
  const [memory, setMemory] = useState(4);
  const [players, setPlayers] = useState(10);
  const [eula, setEula] = useState(false);
  const versions = useApi<string[]>(`/versions?software=${kind}`);
  const { busy, error, run } = useAction();

  const submit = (e: FormEvent) => {
    e.preventDefault();
    void run(async () => {
      const s = await api<Server>("POST", "/servers", {
        name,
        software: kind,
        version: version || versions.data?.[0],
        memoryMb: Math.round(memory * 1024),
        maxPlayers: players,
        eula,
      });
      location.hash = `#/servers/${s.id}`;
    });
  };

  return (
    <Dialog title="New server" onClose={onClose}>
      <form onSubmit={submit}>
        <Field label="Name">
          <input value={name} onChange={(e) => setName(e.target.value)} required maxLength={40} autoFocus />
        </Field>
        <Field label="Software" hint={about[kind]}>
          <select
            value={kind}
            onChange={(e) => {
              setKind(e.target.value);
              setVersion("");
            }}
          >
            {Object.entries(software).map(([id, label]) => (
              <option key={id} value={id}>
                {label}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Minecraft version" hint="Players need this same version.">
          <select value={version || versions.data?.[0] || ""} onChange={(e) => setVersion(e.target.value)}>
            {versions.data?.map((v) => (
              <option key={v}>{v}</option>
            ))}
          </select>
        </Field>
        <div className="row">
          <Field label="Memory (GB)">
            <input type="number" min={1} step={0.5} value={memory} onChange={(e) => setMemory(e.target.valueAsNumber)} required />
          </Field>
          <Field label="Most players at once">
            <input type="number" min={1} max={1000} value={players} onChange={(e) => setPlayers(e.target.valueAsNumber)} required />
          </Field>
        </div>
        <label className="check">
          <input type="checkbox" checked={eula} onChange={(e) => setEula(e.target.checked)} required />
          <span>
            I accept{" "}
            <a href="https://aka.ms/MinecraftEULA" target="_blank" rel="noreferrer">
              Minecraft's EULA
            </a>
          </span>
        </label>
        <Problem>{error || versions.error}</Problem>
        <div className="actions">
          <button type="button" onClick={onClose}>
            Cancel
          </button>
          <button className="primary" disabled={busy || !versions.data}>
            Create
          </button>
        </div>
      </form>
    </Dialog>
  );
}
