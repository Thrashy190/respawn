import { LayoutDashboard, LogOut, Plus } from "lucide-react";
import { Fragment, useEffect, useState } from "react";
import { api, type Game, Games, type Server, type Session, SIGNED_OUT, type User, useApi } from "./api";
import { Dashboard } from "./Dashboard";
import { byGame, describeState } from "./format";
import { NewServer } from "./NewServer";
import { ServerPage } from "./ServerPage";
import { SignIn } from "./SignIn";
import { Problem } from "./ui";

/** The screen is in the address after #, so reloading and going back work: #/servers/<id>/<tab> */
function useRoute() {
  const read = () => location.hash.replace(/^#\/?/, "").split("/");
  const [route, setRoute] = useState(read);
  useEffect(() => {
    const change = () => setRoute(read());
    window.addEventListener("hashchange", change);
    return () => window.removeEventListener("hashchange", change);
  }, []);
  return route;
}

export function App() {
  const session = useApi<Session>("/session");

  useEffect(() => {
    window.addEventListener(SIGNED_OUT, session.reload);
    return () => window.removeEventListener(SIGNED_OUT, session.reload);
  }, [session.reload]);

  if (!session.data) return <main className="narrow">{session.error && <Problem>{session.error}</Problem>}</main>;
  if (!session.data.user) return <SignIn session={session.data} onDone={session.reload} />;
  return <Panel user={session.data.user} onSignOut={session.reload} />;
}

function Panel({ user, onSignOut }: { user: User; onSignOut: () => void }) {
  const servers = useApi<Server[]>("/servers", 4000);
  const games = useApi<Game[]>("/games");
  const [creating, setCreating] = useState(false);
  const [, id, tab] = useRoute();

  const signOut = async () => {
    const res = await api<{ redirect?: string }>("POST", "/logout");
    if (res.redirect) location.href = res.redirect;
    else onSignOut();
  };

  if (!games.data) return <main className="narrow">{games.error && <Problem>{games.error}</Problem>}</main>;
  return (
    <Games value={games.data}>
      <div className="shell">
        <aside>
          <a href="#/" className="brand">
            <img src="/icon.svg" alt="" width="32" height="32" /> Respawn
          </a>
          <nav aria-label="Main">
            <a href="#/" aria-current={id ? undefined : "page"}>
              <LayoutDashboard size={18} aria-hidden /> <span>Dashboard</span>
            </a>
            {byGame(games.data, servers.data ?? []).map((group) => (
              <Fragment key={group.id}>
                <h2>{group.name}</h2>
                {group.servers.map((s) => {
                  const { label, tone } = describeState(s.state);
                  return (
                    <a key={s.id} href={`#/servers/${s.id}`} aria-current={id === s.id ? "page" : undefined}>
                      <i className={`dot ${tone}`} role="img" aria-label={label} /> <span>{s.name}</span>
                    </a>
                  );
                })}
              </Fragment>
            ))}
          </nav>
          <button className="new" onClick={() => setCreating(true)}>
            <Plus size={18} aria-hidden /> New server
          </button>
          <div className="who">
            <i aria-hidden>{user.username[0]?.toUpperCase()}</i>
            <span>{user.username}</span>
            <button className="quiet" onClick={signOut} aria-label="Sign out" title="Sign out">
              <LogOut size={18} aria-hidden />
            </button>
          </div>
        </aside>
        <main>
          {id ? (
            <ServerPage key={id} id={id} tab={tab || "console"} />
          ) : (
            <Dashboard servers={servers.data} error={servers.error} reload={servers.reload} onNew={() => setCreating(true)} />
          )}
        </main>
        {creating && (
          <NewServer
            onClose={() => {
              setCreating(false);
              void servers.reload();
            }}
          />
        )}
      </div>
    </Games>
  );
}
