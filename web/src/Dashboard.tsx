import { Archive, HardDrive, MemoryStick, Play, Plus, Server as ServerIcon, Square, Users } from "lucide-react";
import { Fragment, type ReactNode, useContext } from "react";
import { api, type Dashboard as Data, Games, type Server, type Usage, useAction, useApi, useKind } from "./api";
import { ago, byGame, gigabytes, isBusy, isUp, size } from "./format";
import { Bar, Copy, Problem, State } from "./ui";

export function Dashboard(props: { servers?: Server[]; error: string; reload: () => Promise<void>; onNew: () => void }) {
  const { data } = useApi<Data>("/dashboard", 5000);
  const games = useContext(Games);
  const { servers } = props;
  if (!servers) return <Problem>{props.error}</Problem>;

  if (servers.length === 0)
    return (
      <div className="welcome">
        <img src="/icon.svg" alt="" width="72" height="72" />
        <h1>Make your first server</h1>
        <p className="muted">Choose a version, press Start, and add the people who can play.</p>
        <button className="primary big" onClick={props.onNew}>
          <Plus size={20} aria-hidden /> New server
        </button>
      </div>
    );

  const on = servers.filter((s) => s.state === "running").length;
  const playing = servers.flatMap((s) => (s.online?.names ?? []).map((name) => ({ name, server: s })));
  const count = servers.reduce((n, s) => n + (s.online?.count ?? 0), 0);
  const host = data?.host;

  return (
    <>
      <h1>Dashboard</h1>
      <Problem>{props.error}</Problem>
      <dl className="tiles">
        <Tile icon={<ServerIcon size={18} />} label="Servers on" value={on} of={`of ${servers.length}`} />
        <Tile icon={<Users size={18} />} label="Playing now" value={count} />
        <Tile
          icon={<MemoryStick size={18} />}
          label="Memory of the machine"
          value={host?.memoryTotal ? gigabytes(host.memoryUsed / 2 ** 20) : "–"}
          of={host?.memoryTotal ? `of ${gigabytes(host.memoryTotal / 2 ** 20)}` : ""}
          bar={host && <Bar value={host.memoryUsed} of={host.memoryTotal} />}
        />
        <Tile
          icon={<HardDrive size={18} />}
          label="Disk"
          value={host?.diskTotal ? size(host.diskUsed) : "–"}
          of={host?.diskTotal ? `of ${size(host.diskTotal)}` : ""}
          bar={host && <Bar value={host.diskUsed} of={host.diskTotal} />}
        />
      </dl>

      {byGame(games, servers).map((group) => (
        <Fragment key={group.id}>
          <h2>{group.name}</h2>
          <ul className="cards">
            {group.servers.map((s) => (
              <Card key={s.id} server={s} usage={data?.usage[s.id]} reload={props.reload} />
            ))}
          </ul>
        </Fragment>
      ))}

      <div className="columns">
        <section>
          <h2>Playing now</h2>
          {playing.length === 0 && <p className="empty">Nobody at the moment.</p>}
          <ul className="list">
            {playing.map((p) => (
              <li key={p.server.id + p.name}>
                <i className="face" aria-hidden>
                  {p.name[0].toUpperCase()}
                </i>
                <strong>{p.name}</strong>
                <a className="muted end" href={`#/servers/${p.server.id}/players`}>
                  {p.server.name}
                </a>
              </li>
            ))}
          </ul>
        </section>
        <section>
          <h2>Latest backups</h2>
          {data?.backups.length === 0 && <p className="empty">None yet. A server that is on gets one every day.</p>}
          <ul className="list">
            {data?.backups.map((b) => (
              <li key={b.id}>
                <Archive size={18} className="muted" aria-hidden />
                <a href={`#/servers/${b.serverId}/backups`}>{b.serverName}</a>
                <span className="muted end">
                  {size(b.sizeBytes)} · {ago(b.createdAt)}
                </span>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </>
  );
}

function Tile(props: { icon: ReactNode; label: string; value: ReactNode; of?: string; bar?: ReactNode }) {
  return (
    <div>
      <dt>
        {props.icon} {props.label}
      </dt>
      <dd>
        <b>{props.value}</b> <span className="muted">{props.of}</span>
        {props.bar}
      </dd>
    </div>
  );
}

function Card({ server: s, usage, reload }: { server: Server; usage?: Usage; reload: () => Promise<void> }) {
  const { busy, error, run } = useAction();
  const kind = useKind(s.software);
  const up = isUp(s.state);
  const toggle = () =>
    run(async () => {
      await api("POST", `/servers/${s.id}/${up ? "stop" : "start"}`);
      await reload();
    });
  return (
    <li>
      <div className="head">
        <div>
          <a href={`#/servers/${s.id}`}>{s.name}</a>
          <p className="muted">
            {kind?.software.name ?? s.software} {s.version}
          </p>
        </div>
        <State state={s.state} />
      </div>
      {s.join ? <Copy text={s.join} /> : <p className="muted">Port {s.port}, with no public address yet</p>}
      <Problem>{error || s.problem}</Problem>
      <div className="foot">
        <span className="muted">
          {up ? `${s.online?.count ?? 0} of ${s.maxPlayers} players${usage ? ` · ${gigabytes(usage.memory / 2 ** 20)} · ${Math.round(usage.cpu)}% CPU` : ""}` : `Up to ${s.maxPlayers} players`}
        </span>
        <button onClick={toggle} disabled={busy || isBusy(s.state)} className={up ? undefined : "primary"} aria-label={`${up ? "Stop" : "Start"} ${s.name}`}>
          {up ? <Square size={15} aria-hidden /> : <Play size={15} aria-hidden />} {up ? "Stop" : "Start"}
        </button>
      </div>
    </li>
  );
}
