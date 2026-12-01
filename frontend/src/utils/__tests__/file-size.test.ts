import { describe, expect, it } from "vitest";
import { formatFileSize } from "../file-size";

describe("file size display compatibility", () => {
  it.each([
    [0, "0 B"],
    [1, "1 B"],
    [1023, "1023 B"],
    [1024, "1 KiB"],
    [1024 ** 2 - 1, "1 MiB"],
    [1024 ** 2, "1 MiB"],
    [3 * 1024 ** 3, "3 GiB"],
    [Number.MAX_SAFE_INTEGER, "8 PiB"],
    [-1024, "-1 KiB"],
  ])("formats %s as %s", (bytes, expected) =>
    expect(formatFileSize(bytes)).toBe(expected)
  );
  it("retains decimal megabytes in upload progress", () => {
    expect(formatFileSize(0, { base: 1000, exponent: 2 })).toBe("0 B");
    expect(formatFileSize(1024 ** 2, { base: 1000, exponent: 2 })).toBe(
      "1.05 MB"
    );
    expect(formatFileSize(3 * 1000 ** 3, { base: 1000, exponent: 2 })).toBe(
      "3000 MB"
    );
  });
});
