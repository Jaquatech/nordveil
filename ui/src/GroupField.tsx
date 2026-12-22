import { useState } from "react";

const CREATE_VALUE = "__new__";

// GroupField selects an existing sidebar group or creates a new one inline.
export function GroupField({
  value,
  defaultLabel,
  groups,
  onChange,
}: {
  value: string;
  defaultLabel: string;
  groups: string[];
  onChange: (group: string) => void;
}) {
  const [creating, setCreating] = useState(false);

  const options = value && !groups.includes(value) ? [...groups, value].sort((a, b) => a.localeCompare(b)) : groups;

  if (creating) {
    return (
      <div className="field">
        <span>Menu group</span>
        <div className="row">
          <input
            aria-label="New menu group name"
            maxLength={100}
            placeholder="New group name"
            value={value}
            autoFocus
            onChange={(e) => onChange(e.target.value)}
          />
          <button
            type="button"
            className="btn quiet small"
            onClick={() => {
              setCreating(false);
              onChange("");
            }}
          >
            Use existing
          </button>
        </div>
      </div>
    );
  }

  return (
    <label className="field">
      <span>Menu group</span>
      <select
        value={value}
        onChange={(e) => {
          if (e.target.value === CREATE_VALUE) {
            setCreating(true);
            onChange("");
          } else {
            onChange(e.target.value);
          }
        }}
      >
        <option value="">{defaultLabel}</option>
        {options.map((g) => (
          <option key={g} value={g}>
            {g}
          </option>
        ))}
        <option value={CREATE_VALUE}>+ Create new group…</option>
      </select>
    </label>
  );
}
