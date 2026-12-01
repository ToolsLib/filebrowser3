const binaryUnits = [
  "B",
  "KiB",
  "MiB",
  "GiB",
  "TiB",
  "PiB",
  "EiB",
  "ZiB",
  "YiB",
];
const decimalUnits = ["B", "kB", "MB", "GB", "TB", "PB", "EB", "ZB", "YB"];

export function formatFileSize(
  bytes: number,
  options: { base?: 1000 | 1024; exponent?: number } = {}
) {
  if (bytes === 0) return "0 B";
  const base = options.base ?? 1024;
  const units = base === 1024 ? binaryUnits : decimalUnits;
  let exponent =
    options.exponent ??
    Math.min(
      units.length - 1,
      Math.max(0, Math.floor(Math.log(Math.abs(bytes)) / Math.log(base)))
    );
  let value = Number((bytes / base ** exponent).toFixed(2));
  if (
    options.exponent === undefined &&
    Math.abs(value) >= base &&
    exponent < units.length - 1
  ) {
    exponent++;
    value = Number((bytes / base ** exponent).toFixed(2));
  }
  return `${value} ${units[exponent]}`;
}
