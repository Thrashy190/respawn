import { Check, Copy as CopyIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { describeState } from "./format";

export function State({ state }: { state: string }) {
  const { label, tone } = describeState(state);
  return <span className={`state ${tone}`}>{label}</span>;
}

export function Problem({ children }: { children: ReactNode }) {
  return children ? (
    <p className="problem" role="alert">
      {children}
    </p>
  ) : null;
}

export function Field({ label, hint, children }: { label: string; hint?: ReactNode; children: ReactNode }) {
  return (
    <label className="field">
      <span>{label}</span>
      {children}
      {hint && <small>{hint}</small>}
    </label>
  );
}

/** One of a few things. The arrow keys move between them, like any group of radio buttons. */
export function Choices(props: { label: string; hint?: string; value: string; from: { id: string; name: string }[]; onChange: (id: string) => void }) {
  return (
    <div className="field">
      <span>{props.label}</span>
      <div className="choices" role="radiogroup" aria-label={props.label}>
        {props.from.map((o) => (
          <label key={o.id}>
            <input type="radio" name={props.label} checked={o.id === props.value} onChange={() => props.onChange(o.id)} />
            {o.name}
          </label>
        ))}
      </div>
      {props.hint && <small>{props.hint}</small>}
    </div>
  );
}

/** A dialog over the page. The browser's own <dialog> keeps the focus inside and closes with Escape. */
export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => ref.current?.showModal(), []);
  return (
    <dialog ref={ref} onClose={onClose} aria-label={title}>
      <h2>{title}</h2>
      {children}
    </dialog>
  );
}

/** Asks before something that cannot be undone. With `type`, that text has to be written first. */
export function Confirm(props: { title: string; action: string; type?: string; onYes: () => void; onClose: () => void; children: ReactNode }) {
  const [text, setText] = useState("");
  return (
    <Dialog title={props.title} onClose={props.onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          props.onYes();
          props.onClose();
        }}
      >
        <p>{props.children}</p>
        {props.type && (
          <Field label={`Write ${props.type} to confirm`}>
            <input value={text} onChange={(e) => setText(e.target.value)} autoFocus autoComplete="off" />
          </Field>
        )}
        <div className="actions">
          <button type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button className="danger" disabled={!!props.type && text !== props.type}>
            {props.action}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** A button that copies a text, and says so for a moment. */
export function Copy({ text }: { text: string }) {
  const [done, setDone] = useState(false);
  useEffect(() => {
    if (!done) return;
    const timer = setTimeout(() => setDone(false), 1500);
    return () => clearTimeout(timer);
  }, [done]);
  // Browsers only let a page copy over HTTPS or on the machine itself: elsewhere the text is just text
  if (!navigator.clipboard) return <code>{text}</code>;
  return (
    <button type="button" className="copy" title="Copy the address" onClick={() => navigator.clipboard.writeText(text).then(() => setDone(true))}>
      <code>{text}</code>
      {done ? <Check size={15} aria-label="Copied" /> : <CopyIcon size={15} aria-hidden />}
    </button>
  );
}

/** A thin bar for how much of something is used. The numbers are written next to it. */
export function Bar({ value, of }: { value: number; of: number }) {
  const share = of > 0 ? Math.min(100, (100 * value) / of) : 0;
  return (
    <span className="bar" aria-hidden>
      <span className={share > 90 ? "full" : undefined} style={{ width: `${share}%` }} />
    </span>
  );
}
