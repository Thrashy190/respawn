import { type FormEvent, useContext, useState } from "react";
import { api, Games, type Server, useAction, useApi } from "./api";
import { Choices, Dialog, Field, Problem } from "./ui";

export function NewServer({ onClose }: { onClose: () => void }) {
  const games = useContext(Games);
  const [gameId, setGame] = useState(games[0].id);
  const [editionId, setEdition] = useState("");
  const [softwareId, setSoftware] = useState("");
  // What is no longer among the choices falls back to the first one
  const pick = <T extends { id: string }>(from: T[], id: string) => from.find((x) => x.id === id) ?? from[0];
  const game = pick(games, gameId);
  const edition = pick(game.editions, editionId);
  const software = pick(edition.software, softwareId);

  const [name, setName] = useState("");
  const [version, setVersion] = useState("");
  const [memory, setMemory] = useState(4);
  const [players, setPlayers] = useState(10);
  const [options, setOptions] = useState<Record<string, string>>({});
  const [accepted, setAccepted] = useState(false);
  const versions = useApi<string[]>(`/versions?software=${software.id}`);
  const { busy, error, run } = useAction();
  const chosen = versions.data?.includes(version) ? version : (versions.data?.[0] ?? "");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    void run(async () => {
      const s = await api<Server>("POST", "/servers", {
        name,
        software: software.id,
        version: chosen,
        memoryMb: Math.round(memory * 1024),
        maxPlayers: players,
        options: Object.fromEntries((edition.options ?? []).map((o) => [o.id, options[o.id] ?? ""])),
        accepted,
      });
      onClose();
      location.hash = `#/servers/${s.id}`;
    });
  };

  return (
    <Dialog title="New server" onClose={onClose}>
      <form onSubmit={submit}>
        {games.length > 1 && <Choices label="Game" value={game.id} from={games} onChange={setGame} />}
        {game.editions.length > 1 && <Choices label={game.name} hint={edition.about} value={edition.id} from={game.editions} onChange={setEdition} />}
        <Field label="Name">
          <input value={name} onChange={(e) => setName(e.target.value)} required maxLength={40} autoFocus />
        </Field>
        {edition.software.length > 1 && (
          <Field label="Software" hint={software.about}>
            <select value={software.id} onChange={(e) => setSoftware(e.target.value)}>
              {edition.software.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </Field>
        )}
        <Field label="Version" hint={edition.software.length > 1 ? "Players need this same version." : software.about}>
          <select value={chosen} onChange={(e) => setVersion(e.target.value)}>
            {versions.data?.map((v) => (
              <option key={v}>{v}</option>
            ))}
          </select>
        </Field>
        {edition.options?.map((o) => (
          <Field key={o.id} label={`${o.name} (optional)`} hint={o.hint}>
            <input
              value={options[o.id] ?? ""}
              onChange={(e) => setOptions({ ...options, [o.id]: e.target.value })}
              maxLength={o.maxLength}
              autoComplete="off"
              spellCheck={false}
            />
          </Field>
        ))}
        <div className="row">
          <Field label="Memory (GB)">
            <input type="number" min={1} step={0.5} value={memory} onChange={(e) => setMemory(e.target.valueAsNumber)} required />
          </Field>
          <Field label="Most players at once">
            <input type="number" min={1} max={1000} value={players} onChange={(e) => setPlayers(e.target.valueAsNumber)} required />
          </Field>
        </div>
        <label className="check">
          <input type="checkbox" checked={accepted} onChange={(e) => setAccepted(e.target.checked)} required />
          <span>
            I accept{" "}
            <a href={game.terms.url} target="_blank" rel="noreferrer">
              {game.terms.name}
            </a>
          </span>
        </label>
        <Problem>{error || versions.error}</Problem>
        <div className="actions">
          <button type="button" onClick={onClose}>
            Cancel
          </button>
          <button className="primary" disabled={busy || !chosen}>
            Create
          </button>
        </div>
      </form>
    </Dialog>
  );
}
