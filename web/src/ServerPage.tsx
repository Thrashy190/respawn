import { api, type Server, useAction, useApi } from "./api";
import { Backups } from "./Backups";
import { Console } from "./Console";
import { isBusy, isUp, software } from "./format";
import { Mods } from "./Mods";
import { Players } from "./Players";
import { Settings } from "./Settings";
import { Problem, State } from "./ui";

const tabs = { console: "Console", players: "Players", mods: "Mods", backups: "Backups", settings: "Settings" };

export function ServerPage({ id, tab }: { id: string; tab: string }) {
  const { data: s, error, reload } = useApi<Server>(`/servers/${id}`, 2500);
  const action = useAction();

  if (!s)
    return error ? (
      <>
        <Problem>{error}</Problem>
        <a href="#/">Back to the servers</a>
      </>
    ) : null;
  // Deleted, here or by someone else: the last answer is still on screen
  if (error === "not found")
    return (
      <p className="empty">
        {s.name} was deleted. <a href="#/">Back to the servers</a>
      </p>
    );

  const go = (what: string) =>
    action.run(async () => {
      await api("POST", `/servers/${id}/${what}`);
      await reload();
    });

  return (
    <>
      <div className="title">
        <div>
          <h1>{s.name}</h1>
          <p className="muted">
            {software[s.software]} {s.version} · {s.address ? <code>{s.address}</code> : `port ${s.port} of this machine`}
          </p>
        </div>
        <State state={s.state} />
        {isUp(s.state) ? (
          <button onClick={() => go("stop")} disabled={action.busy}>
            Stop
          </button>
        ) : (
          <button className="primary" onClick={() => go("start")} disabled={action.busy || isBusy(s.state)}>
            Start
          </button>
        )}
      </div>
      <Problem>{action.error || s.problem || error}</Problem>
      <nav aria-label={s.name}>
        {Object.entries(tabs)
          .filter(([key]) => key !== "mods" || s.software !== "vanilla")
          .map(([key, label]) => (
            <a key={key} href={`#/servers/${id}/${key}`} aria-current={tab === key ? "page" : undefined}>
              {key === "mods" && s.software === "paper" ? "Plugins" : label}
            </a>
          ))}
      </nav>
      {tab === "console" && <Console server={s} />}
      {tab === "players" && <Players server={s} />}
      {tab === "mods" && <Mods server={s} />}
      {tab === "backups" && <Backups server={s} onChange={reload} />}
      {tab === "settings" && <Settings server={s} onChange={reload} />}
    </>
  );
}
