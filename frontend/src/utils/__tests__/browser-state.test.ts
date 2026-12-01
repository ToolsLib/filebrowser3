import { afterEach, describe, expect, it, vi } from "vitest";
import { effectScope } from "vue";
import { useMediaQuery, useStoredValue } from "../browser-state";

afterEach(() => vi.unstubAllGlobals());

describe("browser preferences", () => {
  it("tracks viewport changes and releases its listener with the component scope", () => {
    const media = new EventTarget();
    Object.assign(media, { matches: false });
    const remove = vi.spyOn(media, "removeEventListener");
    vi.stubGlobal("window", { matchMedia: vi.fn(() => media) });
    const scope = effectScope();
    const value = scope.run(() => useMediaQuery("(max-width: 736px)"))!;
    expect(value.value).toBe(false);
    Object.assign(media, { matches: true });
    media.dispatchEvent(new Event("change"));
    expect(value.value).toBe(true);
    scope.stop();
    expect(remove).toHaveBeenCalledWith("change", expect.any(Function));
  });

  it("keeps existing JSON preferences, handles cross-tab updates/clear, and stops listening", () => {
    const data = new Map([["book-size", "150"]]);
    const storage = {
      getItem: (key: string) => data.get(key) ?? null,
      setItem: vi.fn((key: string, value: string) => data.set(key, value)),
    };
    const browser = Object.assign(new EventTarget(), { localStorage: storage });
    vi.stubGlobal("window", browser);
    const scope = effectScope();
    const size = scope.run(() =>
      useStoredValue(
        "book-size",
        120,
        (value): value is number => typeof value === "number"
      )
    )!;
    expect(size.value).toBe(150);
    size.value = 180;
    expect(data.get("book-size")).toBe("180");
    function update(key: string | null, newValue: string | null) {
      const event = new Event("storage");
      Object.assign(event, { key, newValue, storageArea: storage });
      browser.dispatchEvent(event);
    }
    storage.setItem.mockClear();
    update("book-size", "200");
    expect(size.value).toBe(200);
    expect(storage.setItem).not.toHaveBeenCalled();
    update("other", "250");
    expect(size.value).toBe(200);
    update("book-size", "invalid JSON");
    expect(size.value).toBe(120);
    update("book-size", '"wrong type"');
    expect(size.value).toBe(120);
    update("book-size", "160");
    update(null, null);
    expect(size.value).toBe(120);
    scope.stop();
    update("book-size", "300");
    expect(size.value).toBe(120);
  });

  it("works when private browsing blocks storage access or writes", () => {
    const browser = new EventTarget();
    Object.defineProperty(browser, "localStorage", {
      get() {
        throw new Error("blocked");
      },
    });
    vi.stubGlobal("window", browser);
    const scope = effectScope();
    const location = scope.run(() =>
      useStoredValue<string | number>(
        "book-progress",
        0,
        (value): value is string | number =>
          typeof value === "number" || typeof value === "string"
      )
    )!;
    location.value = "epubcfi(/6/2)";
    expect(location.value).toBe("epubcfi(/6/2)");
    scope.stop();
    vi.stubGlobal(
      "window",
      Object.assign(new EventTarget(), {
        localStorage: {
          getItem: () => null,
          setItem: () => {
            throw new Error("quota exceeded");
          },
        },
      })
    );
    const quotaScope = effectScope();
    const size = quotaScope.run(() =>
      useStoredValue(
        "book-size",
        120,
        (value): value is number => typeof value === "number"
      )
    )!;
    size.value = 140;
    expect(size.value).toBe(140);
    quotaScope.stop();
  });
});
