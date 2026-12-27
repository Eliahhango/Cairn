import * as React from "react";

export function useAsyncData<T>(loader: () => Promise<T>, deps: React.DependencyList = []) {
  const [data, setData] = React.useState<T | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const loaderRef = React.useRef(loader);
  loaderRef.current = loader;

  const reload = React.useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    setError("");
    try {
      const result = await loaderRef.current();
      setData(result);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Request failed.");
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    void reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);

  React.useEffect(() => {
    const onRefresh = () => void reload(true);
    window.addEventListener("cairn:refresh", onRefresh);
    return () => window.removeEventListener("cairn:refresh", onRefresh);
  }, [reload]);

  return { data, loading, error, reload };
}

export function useCairnRefresh(handler: () => void) {
  const ref = React.useRef(handler);
  ref.current = handler;
  React.useEffect(() => {
    const listener = () => ref.current();
    window.addEventListener("cairn:refresh", listener);
    return () => window.removeEventListener("cairn:refresh", listener);
  }, []);
}
