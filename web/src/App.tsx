import { useEffect, useState } from "react";
import { api, type Session, SIGNED_OUT, useApi } from "./api";
import { ServerList } from "./ServerList";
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
  const [, id, tab] = useRoute();

  useEffect(() => {
    window.addEventListener(SIGNED_OUT, session.reload);
    return () => window.removeEventListener(SIGNED_OUT, session.reload);
  }, [session.reload]);

  if (!session.data) return <main className="narrow">{session.error && <Problem>{session.error}</Problem>}</main>;
  if (!session.data.user) return <SignIn session={session.data} onDone={session.reload} />;

  const signOut = async () => {
    const res = await api<{ redirect?: string }>("POST", "/logout");
    if (res.redirect) location.href = res.redirect;
    else void session.reload();
  };

  return (
    <>
      <header>
        <a href="#/" className="brand">
          <img src="/icon.svg" alt="" width="28" height="28" /> Respawn
        </a>
        <span className="who">{session.data.user.username}</span>
        <button className="quiet" onClick={signOut}>
          Sign out
        </button>
      </header>
      <main>{id ? <ServerPage key={id} id={id} tab={tab || "console"} /> : <ServerList />}</main>
    </>
  );
}
