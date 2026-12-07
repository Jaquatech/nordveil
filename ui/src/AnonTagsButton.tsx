import { useEffect, useRef, useState } from "react";
import type { AnonResult } from "./api";
import { AnonTags } from "./AnonTags";
import { useCatalogue } from "./useCatalogue";

// AnonTagsButton opens "Tags and rules" of a result as a layer over the page.
export function AnonTagsButton({ result }: { result: AnonResult }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button className="btn quiet" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        Tags and rules
      </button>
      {open && <TagsDialog result={result} onClose={() => setOpen(false)} />}
    </>
  );
}

function TagsDialog({ result, onClose }: { result: AnonResult; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  const { catalogue } = useCatalogue();
  useEffect(() => {
    ref.current?.showModal();
  }, []);

  return (
    <dialog
      ref={ref}
      className="record-dialog wide"
      aria-label="Tags and rules"
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) e.currentTarget.close();
      }}
    >
      <div className="record-body">
        <div className="panel-head">
          <h2>Tags and rules</h2>
          <div className="actions">
            <a className="btn quiet small" href="#/anon/rules">
              HysHys rules
            </a>
            <button className="btn quiet small" onClick={() => ref.current?.close()}>
              Close
            </button>
          </div>
        </div>
        <AnonTags fields={result.fields} expect={result.definition.expect} catalogue={catalogue} />
      </div>
    </dialog>
  );
}
