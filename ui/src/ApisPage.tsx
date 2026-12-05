import { useEffect, useState } from "react";
import { api, errorText, type Api } from "./api";
import { ErrorText, StatusBadge, go } from "./common";

// ApisPage lists the APIs, with their status.
export function ApisPage() {
  const [apis, setApis] = useState<Api[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let current = true;
    api.listApis().then(
      (list) => {
        if (current) setApis(list);
      },
      (err: unknown) => {
        if (current) setError(errorText(err));
      },
    );
    return () => {
      current = false;
    };
  }, []);

  return (
    <>
      <header className="page-head">
        <div>
          <h1>APIs</h1>
        </div>
        <div className="actions">
          <button className="btn" onClick={() => go("#/apis/new")}>
            New API
          </button>
        </div>
      </header>
      <ErrorText message={error} />
      {apis === null && !error && <p className="hint">Loading…</p>}
      {apis !== null && apis.length === 0 && (
        <section className="panel">
          <div className="empty">
            <p>
              <strong>No APIs yet</strong>
            </p>
            <button className="btn" onClick={() => go("#/apis/new")}>
              New API
            </button>
          </div>
        </section>
      )}
      {apis !== null && apis.length > 0 && (
        <section className="panel">
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Slug</th>
                  <th>Fields</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {apis.map((a) => (
                  <tr key={a.slug}>
                    <td>
                      <a href={`#/apis/${encodeURIComponent(a.slug)}`}>{a.name}</a>
                    </td>
                    <td className="mono">{a.slug}</td>
                    <td>{a.fields.length}</td>
                    <td>
                      <StatusBadge schemaVersion={a.schemaVersion} />
                      {a.unreleasedChanges && (
                        <>
                          {" "}
                          <span className="badge tag">Unreleased changes</span>
                        </>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}
