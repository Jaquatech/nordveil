// Small pieces shared by the screens.

export function ErrorText({ message }: { message: string }) {
  return message ? (
    <p className="error" role="alert">
      {message}
    </p>
  ) : null;
}

export function StatusBadge({ schemaVersion }: { schemaVersion: number }) {
  return schemaVersion === 0 ? (
    <span className="badge draft">Draft</span>
  ) : (
    <span className="badge live">Released v{schemaVersion}</span>
  );
}

export function Toggle({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label className="toggle">
      <input type="checkbox" aria-label={label} checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span />
    </label>
  );
}

// go moves to another screen by changing the hash route.
export function go(hash: string): void {
  window.location.hash = hash;
}
