import { useRef, useState, type FormEvent } from "react";
import { api, errorText, type FieldType } from "./api";
import { ErrorText, Toggle, go } from "./common";
import { exampleRecord, sanitizeSlug, slugify } from "./format";

const TYPES: FieldType[] = ["string", "number", "integer", "boolean", "datetime"];

interface Row {
  id: number;
  name: string;
  type: FieldType;
  required: boolean;
  reportable: boolean;
}

// ApiBuilder creates an API. The slug follows the name until the user edits it.
export function ApiBuilder() {
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const nextId = useRef(2);
  const [rows, setRows] = useState<Row[]>([{ id: 1, name: "", type: "string", required: false, reportable: true }]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  function changeName(value: string) {
    setName(value);
    if (!slugEdited) setSlug(slugify(value));
  }

  function updateRow(id: number, patch: Partial<Row>) {
    setRows((current) => current.map((r) => (r.id === id ? { ...r, ...patch } : r)));
  }

  function addRow() {
    const id = nextId.current++;
    setRows((current) => [...current, { id, name: "", type: "string", required: false, reportable: true }]);
  }

  function removeRow(id: number) {
    setRows((current) => current.filter((r) => r.id !== id));
  }

  async function create(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const created = await api.createApi({
        slug,
        name: name.trim(),
        fields: rows.map((r) => ({
          name: r.name.trim(),
          type: r.type,
          required: r.required,
          reportable: r.reportable,
        })),
      });
      go(`#/apis/${encodeURIComponent(created.slug)}`);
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
          <h1>New API</h1>
          <p className="sub">Name the API and declare its fields. Records are checked only for the required fields.</p>
        </div>
      </header>
      <div className="split">
        <form className="panel" onSubmit={create}>
          <div className="row">
            <label className="field">
              <span>Name</span>
              <input required value={name} onChange={(e) => changeName(e.target.value)} />
            </label>
            <label className="field">
              <span>Slug</span>
              <input
                required
                className="mono"
                value={slug}
                onChange={(e) => {
                  setSlugEdited(true);
                  setSlug(sanitizeSlug(e.target.value));
                }}
              />
            </label>
          </div>
          <p className="hint">Slug: 2 to 63 characters, a-z, 0-9 and -, starting with a letter.</p>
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
                        aria-label={`Type ${i + 1}`}
                        value={r.type}
                        onChange={(e) => updateRow(r.id, { type: e.target.value as FieldType })}
                      >
                        {TYPES.map((t) => (
                          <option key={t} value={t}>
                            {t}
                          </option>
                        ))}
                      </select>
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
              Create API
            </button>
            <button type="button" className="linkbtn" onClick={() => go("#/apis")}>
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
