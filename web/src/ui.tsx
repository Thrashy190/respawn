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
