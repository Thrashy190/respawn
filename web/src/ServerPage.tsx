import { Archive, Blocks, Play, Settings as SettingsIcon, Square, Terminal, Users } from "lucide-react";
import { api, type Dashboard, type Server, useAction, useApi } from "./api";
import { Backups } from "./Backups";
import { Console } from "./Console";
import { describeState, gigabytes, isBusy, isUp, software } from "./format";
import { Mods } from "./Mods";
import { Players } from "./Players";
import { Settings } from "./Settings";
import { Bar, Copy, Problem, State } from "./ui";

const tabs = {
  console: { label: "Console", Icon: Terminal },
  players: { label: "Players", Icon: Users },
  mods: { label: "Mods", Icon: Blocks },
  backups: { label: "Backups", Icon: Archive },
  settings: { label: "Settings", Icon: SettingsIcon },
};

export function ServerPage({ id, tab }: { id: string; tab: string }) {
  const { data: s, error, reload } = useApi<Server>(`/servers/${id}`, 2500);
  const usage = useApi<Dashboard>("/dashboard", 5000).data?.usage[id];
  const action = useAction();

  if (!s)
    return error ? (
      <>
        <Problem>{error}</Problem>
        <a href="#/">Back to the dashboard</a>
      </>
    ) : null;
  // Deleted, here or by someone else: the last answer is still on screen
  if (error === "not found")
    return (
      <p className="empty">
        {s.name} was deleted. <a href="#/">Back to the dashboard</a>
      </p>
    );

  const up = isUp(s.state);
  const toggle = () =>
    action.run(async () => {
      await api("POST", `/servers/${id}/${up ? "stop" : "start"}`);
      await reload();
    });
  // The container has 1 GB over the game's memory, for Java itself
  const memoryMb = s.memoryMb + 1024;

  return (
    <>
      <div className={`hero ${describeState(s.state).tone}`}>
        <div className="head">
          <div>
            <State state={s.state} />
            <h1>{s.name}</h1>
            <p className="muted">
              {software[s.software]} {s.version}
            </p>
          </div>
          <button className={up ? "big" : "primary big"} onClick={toggle} disabled={action.busy || isBusy(s.state)}>
            {up ? <Square size={18} aria-hidden /> : <Play size={18} aria-hidden />} {up ? "Stop" : "Start"}
          </button>
        </div>
        {s.address ? (
          <Copy text={s.address} />
        ) : (
          <p className="muted">
            Port {s.port} of this machine. <a href={`#/servers/${id}/settings`}>Add the address players use</a>
          </p>
        )}
        <Problem>{action.error || s.problem || error}</Problem>
        {up && (
          <dl>
            <div>
              <dt>Players</dt>
              <dd>
                <b>{s.online?.count ?? 0}</b> <span className="muted">of {s.maxPlayers}</span>
                <Bar value={s.online?.count ?? 0} of={s.maxPlayers} />
              </dd>
            </div>
            <div>
              <dt>Memory</dt>
              <dd>
                <b>{usage ? gigabytes(usage.memory / 2 ** 20) : "–"}</b> <span className="muted">of {gigabytes(memoryMb)}</span>
                <Bar value={(usage?.memory ?? 0) / 2 ** 20} of={memoryMb} />
              </dd>
            </div>
            <div>
              <dt>Processor</dt>
              <dd>
                <b>{usage ? `${Math.round(usage.cpu)}%` : "–"}</b>
                <Bar value={usage?.cpu ?? 0} of={100} />
              </dd>
            </div>
          </dl>
        )}
      </div>
      <nav className="tabs" aria-label={s.name}>
        {Object.entries(tabs)
          .filter(([key]) => key !== "mods" || s.software !== "vanilla")
          .map(([key, { label, Icon }]) => (
            <a key={key} href={`#/servers/${id}/${key}`} aria-current={tab === key ? "page" : undefined}>
              <Icon size={17} aria-hidden /> {key === "mods" && s.software === "paper" ? "Plugins" : label}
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
