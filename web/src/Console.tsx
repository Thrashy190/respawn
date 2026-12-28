import { type FormEvent, useEffect, useLayoutEffect, useRef, useState } from "react";
import { api, type Server, useAction } from "./api";
import { lineTone } from "./format";
import { Problem } from "./ui";

const KEEP = 1000;

/** What to say while there is no log. A new server is off, and "nothing yet" read as if it were stuck. */
const quiet = (state: string) =>
  state === "stopped"
    ? "This server is off. Press Start to turn it on."
    : "Getting ready. The first start downloads the game, so it can take a few minutes.";

export function Console({ server }: { server: Server }) {
  const [lines, setLines] = useState<string[]>([]);
  const [command, setCommand] = useState("");
  const { busy, error, run } = useAction();
  const box = useRef<HTMLPreElement>(null);
  const atEnd = useRef(true);
  const off = server.state === "stopped";
  const ready = server.state === "running";

  useEffect(() => {
    const source = new EventSource(`/api/servers/${server.id}/console`);
    // Each connection starts with the last lines again
    source.onopen = () => setLines([]);
    source.onmessage = (e) => setLines((old) => [...old, JSON.parse(e.data) as string].slice(-KEEP));
    // It connects again by itself; a server that is off has nothing new to say
    source.onerror = () => off && source.close();
    return () => source.close();
  }, [server.id, off]);

  // Follow the log, unless someone went up to read
  useLayoutEffect(() => {
    if (atEnd.current && box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [lines]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    void run(async () => {
      const { answer } = await api<{ answer: string }>("POST", `/servers/${server.id}/console`, { command });
      setLines((old) => [...old, `> ${command}`, ...(answer ? answer.split("\n") : [])].slice(-KEEP));
      setCommand("");
    });
  };

  return (
    <section>
      <pre
        ref={box}
        className="log"
        tabIndex={0}
        aria-label="Log"
        onScroll={(e) => {
          const el = e.currentTarget;
          atEnd.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
        }}
      >
        {lines.length
          ? lines.map((line, i) => (
              <span key={i} className={lineTone(line)}>
                {line + "\n"}
              </span>
            ))
          : quiet(server.state)}
      </pre>
      <form className="inline" onSubmit={submit}>
        <input
          value={command}
          onChange={(e) => setCommand(e.target.value)}
          placeholder={ready ? "A command, like: time set day" : "Commands work while the server is on"}
          disabled={!ready}
          aria-label="Command"
          autoComplete="off"
          spellCheck={false}
        />
        <button className="primary" disabled={busy || !ready || !command.trim()}>
          Send
        </button>
      </form>
      <Problem>{error}</Problem>
    </section>
  );
}
