import { onScopeDispose, shallowRef, watch } from "vue";
import type { ShallowRef } from "vue";

export function useMediaQuery(query: string): ShallowRef<boolean> {
  const media = window.matchMedia(query);
  const matches = shallowRef(media.matches);
  const update = () => (matches.value = media.matches);
  media.addEventListener("change", update);
  onScopeDispose(() => media.removeEventListener("change", update));
  return matches;
}

// Only primitive JSON preferences are needed by the EPUB reader. A blocked or
// full storage area must not prevent the reader from opening.
export function useStoredValue<T extends string | number>(
  key: string,
  fallback: T,
  valid: (value: unknown) => value is T
): ShallowRef<T> {
  let storage: Storage | undefined;
  try {
    storage = window.localStorage;
  } catch {
    // Keep an in-memory preference when storage is unavailable.
  }
  function parse(raw: string | null): T {
    try {
      const value: unknown = raw === null ? fallback : JSON.parse(raw);
      return valid(value) ? value : fallback;
    } catch {
      return fallback;
    }
  }
  function read() {
    try {
      return parse(storage?.getItem(key) ?? null);
    } catch {
      return fallback;
    }
  }
  const value = shallowRef<T>(read()) as ShallowRef<T>;
  let fromStorage = false;
  const stop = watch(
    value,
    (next) => {
      if (fromStorage) return;
      try {
        storage?.setItem(key, JSON.stringify(next));
      } catch {
        // Quota and privacy errors leave the current preference usable.
      }
    },
    { flush: "sync" }
  );
  const update = (event: StorageEvent) => {
    if (
      event.storageArea !== storage ||
      (event.key !== key && event.key !== null)
    )
      return;
    fromStorage = true;
    try {
      value.value = parse(event.newValue);
    } finally {
      fromStorage = false;
    }
  };
  window.addEventListener("storage", update);
  onScopeDispose(() => {
    stop();
    window.removeEventListener("storage", update);
  });
  return value;
}
