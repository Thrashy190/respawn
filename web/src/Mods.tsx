import { type FormEvent, useState } from "react";
import { api, type FoundMod, type Mod, type Server, useAction, useApi, useKind } from "./api";
import { Problem } from "./ui";

export function Mods({ server }: { server: Server }) {
  const path = `/servers/${server.id}/mods`;
  const { data, error, reload } = useApi<Mod[]>(path);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<FoundMod[]>();
  const action = useAction();
  const what = useKind(server.software)?.software.mods || "mods";

  const search = (e: FormEvent) => {
    e.preventDefault();
    void action.run(async () => setFound(await api<FoundMod[]>("GET", `${path}/search?q=${encodeURIComponent(query)}`)));
  };
  const change = (method: string, at: string, body?: unknown) =>
    action.run(async () => {
      await api(method, path + at, body);
      await reload();
    });
  const has = (m: Mod) => !!data?.some((d) => d.projectId === m.projectId);

  return (
    <section>
      <p className="muted">They are downloaded, with what they need, the next time the server starts.</p>
      <Problem>{action.error || error}</Problem>
      {data?.length === 0 && <p className="empty">No {what} yet.</p>}
      <ul className="list">
        {data?.map((m) => (
          <li key={m.projectId}>
            <a href={`https://modrinth.com/project/${m.slug}`} target="_blank" rel="noreferrer">
              <strong>{m.title}</strong>
            </a>
            {m.onClient && <span className="muted">Players need it too</span>}
            <button className="quiet end" disabled={action.busy} onClick={() => change("DELETE", `/${m.projectId}`)}>
              Remove
            </button>
          </li>
        ))}
      </ul>
      <h2>Find {what} on Modrinth</h2>
      <form className="inline" onSubmit={search}>
        <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Name or what it does" aria-label={`Search ${what}`} />
        <button disabled={action.busy}>Search</button>
      </form>
      {found?.length === 0 && <p className="empty">Nothing for {server.version} with those words.</p>}
      <ul className="list">
        {found?.map((m) => (
          <li key={m.projectId}>
            {m.icon ? <img src={m.icon} alt="" width="40" height="40" loading="lazy" /> : <span className="noicon" />}
            <div className="grow">
              <strong>{m.title}</strong> <span className="muted">{Intl.NumberFormat("en", { notation: "compact" }).format(m.downloads)} downloads</span>
              <p className="muted">
                {m.description}
                {m.onClient && " Players need it in their game too."}
              </p>
            </div>
            <button disabled={action.busy || has(m)} onClick={() => change("POST", "", { projectId: m.projectId })}>
              {has(m) ? "Added" : "Add"}
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
