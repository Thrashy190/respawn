import { type FormEvent, useState } from "react";
import { api, type Server, useAction, useApi, useKind } from "./api";
import { isBusy } from "./format";
import { Confirm, Field, Problem } from "./ui";

export function Settings({ server, onChange }: { server: Server; onChange: () => Promise<void> }) {
  const [form, setForm] = useState({
    name: server.name,
    version: server.version,
    memory: server.memoryMb / 1024,
    maxPlayers: server.maxPlayers,
    address: server.address,
    idleMinutes: server.idleMinutes,
    wake: server.wake,
  });
  const [saved, setSaved] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const versions = useApi<string[]>(`/versions?software=${server.software}`);
  const action = useAction();
  const kind = useKind(server.software);
  const set = (change: Partial<typeof form>) => {
    setForm({ ...form, ...change });
    setSaved(false);
  };

  // Newest first, and only from the one it has: an older one would break the world
  const all = versions.data ?? [];
  const newer = all.includes(server.version) ? all.slice(0, all.indexOf(server.version) + 1) : [server.version];

  const submit = (e: FormEvent) => {
    e.preventDefault();
    void action.run(async () => {
      const { memory, ...rest } = form;
      await api("PATCH", `/servers/${server.id}`, { ...rest, memoryMb: Math.round(memory * 1024) });
      setSaved(true);
      await onChange();
    });
  };

  return (
    <section>
      <form onSubmit={submit} className="settings">
        <Field label="Name">
          <input value={form.name} onChange={(e) => set({ name: e.target.value })} required maxLength={40} />
        </Field>
        <Field
          label="Address for players"
          hint={`${server.join && !server.address ? `Leave it empty to use ${server.join}, which Respawn takes care of.` : "What you give them to type in the game. It is only shown here and does not open anything."} The server answers on port ${server.port}.`}
        >
          <input value={form.address} onChange={(e) => set({ address: e.target.value })} placeholder={server.address ? "" : server.join || "play.example.com"} spellCheck={false} />
        </Field>
        <Field label="Version" hint="Make a backup before moving to a newer one: there is no way back without it.">
          <select value={form.version} onChange={(e) => set({ version: e.target.value })}>
            {newer.map((v) => (
              <option key={v}>{v}</option>
            ))}
          </select>
        </Field>
        <div className="row">
          <Field label="Memory (GB)">
            <input type="number" min={1} step={0.5} value={form.memory} onChange={(e) => set({ memory: e.target.valueAsNumber })} required />
          </Field>
          <Field label="Most players at once">
            <input type="number" min={1} max={1000} value={form.maxPlayers} onChange={(e) => set({ maxPlayers: e.target.valueAsNumber })} required />
          </Field>
        </div>
        <Field label="Turn off when empty (minutes)" hint="It saves the world and turns off after this long with nobody playing. 0 leaves it on. Unlike the rest, it counts at once.">
          <input type="number" min={0} max={1440} value={form.idleMinutes} onChange={(e) => set({ idleMinutes: e.target.valueAsNumber })} required />
        </Field>
        {kind?.edition.byName && server.join && (
          <label className="check">
            <input type="checkbox" checked={form.wake} onChange={(e) => set({ wake: e.target.checked })} />
            Players on its list can turn it on by trying to join
          </label>
        )}
        {kind?.edition.options?.map(
          (o) =>
            server.options[o.id] && (
              <Field key={o.id} label={o.name} hint="Chosen when the server was made.">
                <input value={server.options[o.id]} readOnly />
              </Field>
            ),
        )}
        <Problem>{action.error || versions.error}</Problem>
        <div className="actions">
          {saved && <span className="muted">Saved. It counts from the next start.</span>}
          <button className="primary" disabled={action.busy}>
            Save
          </button>
        </div>
      </form>
      <h2>Delete the server</h2>
      <p className="muted">Its world and every backup of it go too. Download a backup first if you may want it.</p>
      <button className="danger" disabled={isBusy(server.state)} onClick={() => setDeleting(true)}>
        Delete {server.name}
      </button>
      {deleting && (
        <Confirm
          title={`Delete ${server.name}?`}
          action="Delete for ever"
          type={server.name}
          onClose={() => setDeleting(false)}
          onYes={() =>
            action.run(async () => {
              await api("DELETE", `/servers/${server.id}`);
              location.hash = "#/";
            })
          }
        >
          The world, the settings and the backups are deleted. This cannot be undone.
        </Confirm>
      )}
    </section>
  );
}
