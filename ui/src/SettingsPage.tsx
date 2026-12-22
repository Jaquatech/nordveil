import { useState, type ChangeEvent } from "react";
import { api, errorText, type ImportItem } from "./api";
import { ErrorText, notifyNav } from "./common";

const ACTION_LABEL: Record<ImportItem["action"], string> = { add: "Add", skip: "Skip", invalid: "Cannot import" };

// SettingsPage exports the configuration of this environment and imports one from another. The file holds
// definitions only: no users, passwords, tokens or data.
export function SettingsPage() {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [pack, setPack] = useState<unknown>(null);
  const [items, setItems] = useState<ImportItem[] | null>(null);
  const [applied, setApplied] = useState(false);

  async function run(work: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await work();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  function exportFile() {
    void run(async () => {
      const text = JSON.stringify(await api.exportConfig(), null, 2);
      const url = URL.createObjectURL(new Blob([text], { type: "application/json" }));
      const link = document.createElement("a");
      link.href = url;
      link.download = `nordveil-config-${new Date().toISOString().slice(0, 10)}.json`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
    });
  }

  function choose(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    setItems(null);
    setPack(null);
    setApplied(false);
    setError("");
    if (!file) return;
    void run(async () => {
      let parsed: unknown;
      try {
        parsed = JSON.parse(await file.text());
      } catch {
        throw new Error("The file is not valid JSON.");
      }
      const res = await api.importConfig(parsed, false);
      setPack(parsed);
      setItems(res.items);
    });
  }

  function apply() {
    void run(async () => {
      const res = await api.importConfig(pack, true);
      setItems(res.items);
      setApplied(true);
      notifyNav();
    });
  }

  const adds = items?.filter((i) => i.action === "add").length ?? 0;

  return (
    <>
      <h1>Settings</h1>
      <p className="sub">Move your configuration to another environment.</p>

      <h2>Export configuration</h2>
      <p>
        APIs with their fields, reports, dashboards, and anonymization and data quality templates, in one file. Users,
        passwords, client tokens, saved results and received data are not included.
      </p>
      <p className="hint">
        Report filters and data quality rules can contain values you typed or accepted. Check the file before sharing it.
      </p>
      <p>
        <button className="btn" onClick={exportFile} disabled={busy}>
          Export configuration
        </button>
      </p>

      <h2>Import configuration</h2>
      <p>
        Choose a file to see what would change. Only missing items are added; nothing existing is changed or removed.
        After the import, create new client tokens for each API and add users.
      </p>
      <input type="file" accept=".json,application/json" onChange={choose} disabled={busy} />
      <ErrorText message={error} />

      {items && (
        <>
          <p>
            {applied ? `Imported ${adds} item(s).` : `${adds} item(s) to add, ${items.length - adds} left out.`}
          </p>
          <table>
            <thead>
              <tr>
                <th>Type</th>
                <th>Name</th>
                <th>API</th>
                <th>{applied ? "Result" : "Action"}</th>
                <th>Note</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item, n) => (
                <tr key={n}>
                  <td>{item.type}</td>
                  <td>{item.name}</td>
                  <td>{item.api}</td>
                  <td>{applied && item.action === "add" ? "Added" : ACTION_LABEL[item.action]}</td>
                  <td>{item.note}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {!applied && (
            <p>
              <button className="btn" onClick={apply} disabled={busy || adds === 0}>
                Import {adds} item(s)
              </button>
            </p>
          )}
        </>
      )}
    </>
  );
}
