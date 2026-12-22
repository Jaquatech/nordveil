import { useEffect, useState } from "react";
import { api, errorText, type Api } from "./api";

// Small pieces shared by the screens.

// useApi loads one API from the list. loadError is set when there is no such API or the call fails.
export function useApi(slug: string) {
  const [item, setItem] = useState<Api | null>(null);
  const [loadError, setLoadError] = useState("");

  useEffect(() => {
    let current = true;
    api.listApis().then(
      (list) => {
        if (!current) return;
        const found = list.find((a) => a.slug === slug);
        if (found) setItem(found);
        else setLoadError("No API with this slug.");
      },
      (err: unknown) => {
        if (current) setLoadError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, [slug]);

  return { item, setItem, loadError };
}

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

// NAV_EVENT tells the user-side sidebar to refresh its saved dashboards, reports and check lists.
export const NAV_EVENT = "nordveil:nav";

export function notifyNav(): void {
  window.dispatchEvent(new Event(NAV_EVENT));
}
