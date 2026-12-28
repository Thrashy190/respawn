import { type FormEvent, useState } from "react";
import { api, type Session, useAction } from "./api";
import { Field, Problem } from "./ui";

/** Why SSO sent someone back without signing them in (internal/server/sso.go). */
const reasons: Record<string, string> = {
  denied: "That account cannot use Respawn. Ask its admin to add you to the right group.",
  expired: "That sign-in took too long or was started in another browser. Try again.",
  unavailable: "The sign-in provider does not answer. Respawn's log says why.",
  failed: "The sign-in did not work. Respawn's log says why.",
};

export function SignIn({ session, onDone }: { session: Session; onDone: () => void }) {
  const [code, setCode] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const { busy, error, run } = useAction();
  const reason = new URLSearchParams(location.search).get("signin");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    void run(async () => {
      await api("POST", session.setup ? "/setup" : "/login", { code, username, password });
      onDone();
    });
  };

  return (
    <main className="narrow">
      <img src="/icon.svg" alt="" width="56" height="56" />
      <div>
        <h1>{session.setup ? "Set up Respawn" : "Respawn"}</h1>
        <p className="muted">{session.setup ? "Make the first admin account." : "Your game servers, on your own machine."}</p>
      </div>
      {session.sso ? (
        <>
          <Problem>{reason && (reasons[reason] ?? reasons.failed)}</Problem>
          <a className="button primary" href="/auth/oidc/login">
            Sign in with {session.sso}
          </a>
        </>
      ) : (
        <form onSubmit={submit}>
          {session.setup && (
            <Field label="Setup code" hint="Respawn wrote it in its log when it started.">
              <input value={code} onChange={(e) => setCode(e.target.value)} placeholder="XXXX-XXXX-XXXX" required autoFocus autoComplete="off" />
            </Field>
          )}
          <Field label="Username">
            <input
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
              autoFocus={!session.setup}
              autoComplete="username"
              autoCapitalize="none"
            />
          </Field>
          <Field label="Password" hint={session.setup ? "12 characters or more." : undefined}>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              autoComplete={session.setup ? "new-password" : "current-password"}
            />
          </Field>
          <Problem>{error}</Problem>
          <button className="primary" disabled={busy}>
            {session.setup ? "Create the admin account" : "Sign in"}
          </button>
        </form>
      )}
    </main>
  );
}
