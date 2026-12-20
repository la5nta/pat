// Map colors are CSS custom properties defined in web/src/scss/_map.scss, so a
// theme can override them. Read them on demand rather than caching values that
// would go stale if the theme changes while the app is open.

/** Current value of a map color custom property, e.g. "--map-water". */
export function mapColor(name) {
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  if (!value) {
    throw new Error(`Missing map color custom property: ${name}`);
  }
  return value;
}

/** Current value of a map color as an [r, g, b] tuple. */
export function mapColorRgb(name) {
  const value = mapColor(name);
  const hex = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(value);
  if (hex) {
    const digits = hex[1].length === 3 ? Array.from(hex[1], (c) => c + c).join('') : hex[1];
    return [0, 2, 4].map((i) => parseInt(digits.slice(i, i + 2), 16));
  }
  const rgb = /^rgba?\(\s*(\d+)\s*[,\s]\s*(\d+)\s*[,\s]\s*(\d+)/i.exec(value);
  if (rgb) {
    return rgb.slice(1, 4).map(Number);
  }
  throw new Error(`Map color ${name} is not an rgb() or hex color: ${value}`);
}
