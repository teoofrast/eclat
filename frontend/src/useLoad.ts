import { useCallback, useEffect, useState, type DependencyList } from "react";
import { errorMessage, isNotFound } from "./api";

interface Loaded<T> {
  data: T | undefined;
  error: string | null;
  /** Сервер ответил 404 — странице стоит показать «не найдено». */
  notFound: boolean;
  setData(data: T): void;
  reload(): void;
}

/** Загружает данные при монтировании и при смене deps. */
export function useLoad<T>(load: () => Promise<T>, deps: DependencyList): Loaded<T> {
  const [data, setData] = useState<T>();
  const [error, setError] = useState<string | null>(null);
  const [notFound, setNotFound] = useState(false);
  const [version, setVersion] = useState(0);

  useEffect(() => {
    let stale = false;
    setError(null);
    setNotFound(false);
    load()
      .then((result) => {
        if (!stale) setData(result);
      })
      .catch((err) => {
        if (stale) return;
        setError(errorMessage(err));
        setNotFound(isNotFound(err));
      });
    return () => {
      stale = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, version]);

  const reload = useCallback(() => setVersion((v) => v + 1), []);
  return { data, error, notFound, setData, reload };
}
