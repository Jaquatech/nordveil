import { useEffect, useState } from "react";
import { api, errorText, type HysCatalogue } from "./api";

// The catalogue never changes while the server runs, so it is loaded once and kept.
let loading: Promise<HysCatalogue> | null = null;

function loadCatalogue(): Promise<HysCatalogue> {
  if (loading === null) {
    loading = api.anonLabels().catch((err: unknown) => {
      loading = null; // try again next time
      throw err;
    });
  }
  return loading;
}

// useCatalogue returns the HysHys catalogue once it is loaded, or the reason it could not be.
export function useCatalogue(): { catalogue: HysCatalogue | null; error: string } {
  const [state, setState] = useState<{ catalogue: HysCatalogue | null; error: string }>({ catalogue: null, error: "" });
  useEffect(() => {
    let current = true;
    loadCatalogue().then(
      (catalogue) => {
        if (current) setState({ catalogue, error: "" });
      },
      (err: unknown) => {
        if (current) setState({ catalogue: null, error: errorText(err) });
      },
    );
    return () => {
      current = false;
    };
  }, []);
  return state;
}
