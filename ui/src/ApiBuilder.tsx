import { useRef, useState, type FormEvent } from "react";
import { api, errorText, type Api, type FieldType } from "./api";
import { ErrorText, Toggle, go, useApi } from "./common";
import { exampleRecord, sanitizeSlug, slugify } from "./format";

const TYPES: FieldType[] = ["string", "number", "integer", "boolean", "datetime", "decimal"];
const DECIMALS = [0, 1, 2, 3, 4, 5, 6];
const DEFAULT_DECIMALS = 2;

interface Row {
  id: number;
  name: string;
  type: FieldType;
  required: boolean;
  reportable: boolean;
  decimals?: number; // only while type is decimal
}

// ApiBuilder creates an API, or edits one when initial is given. Editing keeps the slug fixed.
// The slug follows the name until the user edits it.
export function ApiBuilder({ initial }: { initial?: Api }) {
  const editing = initial !== undefined;
  const [name, setName] = useState(initial?.name ?? "");
  const [slug, setSlug] = useState(initial?.slug ?? "");
  const [slugEdited, setSlugEdited] = useState(false);
  const nextId = useRef(initial ? initial.fields.length + 1 : 2);
  const [rows, setRows] = useState<Row[]>(() =>
    initial
      ? initial.fields.map((f, i) => ({
          id: i + 1,
          name: f.name,
          type: f.type,
          required: f.required,
          reportable: f.reportable,
          decimals: f.decimals,
        }))
      : [{ id: 1, name: "", type: "string", required: false, reportable: true }],
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  function changeName(value: string) {
    setName(value);
    if (!editing && !slugEdited) setSlug(slugify(value));
  }

  function updateRow(id: number, patch: Partial<Row>) {
    setRows((current) => current.map((r) => (r.id === id ? { ...r, ...patch } : r)));
  }

  // changeType keeps a decimals value only for decimal fields; other types drop it.
  function changeType(id: number, type: FieldType) {
    updateRow(id, { type, decimals: type === "decimal" ? DEFAULT_DECIMALS : undefined });
  }

  function addRow() {
    const id = nextId.current++;
    setRows((current) => [...current, { id, name: "", type: "string", required: false, reportable: true }]);
  }

  function removeRow(id: number) {
    setRows((current) => current.filter((r) => r.id !== id));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    const input = {
      name: name.trim(),
      fields: rows.map((r) => ({
        name: r.name.trim(),
        type: r.type,
        required: r.required,
        reportable: r.reportable,
        ...(r.type === "decimal" ? { decimals: r.decimals ?? DEFAULT_DECIMALS } : {}),
      })),
    };
    try {
      const saved = editing ? await api.updateApi(slug, input) : await api.createApi({ slug, ...input });
      go(`#/apis/${encodeURIComponent(saved.slug)}`);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  }

  const example = JSON.stringify(exampleRecord(rows), null, 2);

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{editing ? "Edit API" : "New API"}</h1>
          <p className="sub">
            {editing
              ? "Changes take effect after you release the API. Records already received are not changed."
              : "Name the API and declare its fields. Records are checked only for the required fields."}
          </p>
        </div>
      </header>
      <div className="split">
        <form className="panel" onSubmit={submit}>
          <div className="row">
            <label className="field">
              <span>Name</span>
              <input required value={name} onChange={(e) => changeName(e.target.value)} />
            </label>
            <label className="field">
              <span>Slug</span>
              <input
                required
                readOnly={editing}
                className="mono"
                value={slug}
                onChange={(e) => {
                  setSlugEdited(true);
                  setSlug(sanitizeSlug(e.target.value));
                }}
              />
            </label>
          </div>
          {!editing && <p className="hint">Slug: 2 to 63 characters, a-z, 0-9 and -, starting with a letter.</p>}
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Field name</th>
                  <th>Type</th>
                  <th>Required</th>
                  <th>Reportable</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {rows.map((r, i) => (
                  <tr key={r.id}>
                    <td>
                      <input
                        aria-label={`Field name ${i + 1}`}
                        value={r.name}
                        onChange={(e) => updateRow(r.id, { name: e.target.value })}
                      />
                    </td>
                    <td>
                      <select
                        className="type-select"
                        aria-label={`Type ${i + 1}`}
                        value={r.type}
                        onChange={(e) => changeType(r.id, e.target.value as FieldType)}
                      >
                        {TYPES.map((t) => (
                          <option key={t} value={t}>
                            {t}
                          </option>
                        ))}
                      </select>
                      {r.type === "decimal" && (
                        <>
                          {" "}
                          <select
                            className="decimals-select"
                            aria-label={`Decimals ${i + 1}`}
                            value={r.decimals ?? DEFAULT_DECIMALS}
                            onChange={(e) => updateRow(r.id, { decimals: Number(e.target.value) })}
                          >
                            {DECIMALS.map((d) => (
                              <option key={d} value={d}>
                                {d}
                              </option>
                            ))}
                          </select>
                        </>
                      )}
                    </td>
                    <td>
                      <Toggle
                        label={`Required ${i + 1}`}
                        checked={r.required}
                        onChange={(v) => updateRow(r.id, { required: v })}
                      />
                    </td>
                    <td>
                      <Toggle
                        label={`Reportable ${i + 1}`}
                        checked={r.reportable}
                        onChange={(v) => updateRow(r.id, { reportable: v })}
                      />
                    </td>
                    <td>
                      <button
                        type="button"
                        className="btn quiet small"
                        aria-label={`Remove field ${i + 1}`}
                        onClick={() => removeRow(r.id)}
                      >
                        Remove
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="actions">
            <button type="button" className="btn quiet small" onClick={addRow}>
              Add field
            </button>
          </div>
          <ErrorText message={error} />
          <div className="actions">
            <button className="btn" type="submit" disabled={busy}>
              {editing ? "Save changes" : "Create API"}
            </button>
            <button
              type="button"
              className="linkbtn"
              onClick={() => go(editing ? `#/apis/${encodeURIComponent(slug)}` : "#/apis")}
            >
              Cancel
            </button>
          </div>
        </form>
        <section className="panel">
          <div className="panel-head">
            <h2>Example record</h2>
          </div>
          <pre className="code">{example}</pre>
          <p className="hint">A sample record for the fields on the left. It updates as you edit.</p>
        </section>
      </div>
    </>
  );
}

// ApiEdit loads one API and opens the builder with its current name and fields.
export function ApiEdit({ slug }: { slug: string }) {
  const { item, loadError } = useApi(slug);
  if (item) return <ApiBuilder initial={item} />;
  if (loadError) {
    return (
      <>
        <ErrorText message={loadError} />
        <button className="linkbtn" onClick={() => go("#/apis")}>
          Back to APIs
        </button>
      </>
    );
  }
  return <p className="hint">Loading…</p>;
}
