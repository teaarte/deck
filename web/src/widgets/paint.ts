// Paint is a color as the browser reads it: its 24-bit number and its alpha.
export interface Paint { color: number; alpha: number }

const pen = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!;

const of = (r: number, g: number, b: number, alpha: number): Paint => {
  const c = (v: number) => Math.round(Math.min(255, Math.max(0, v)));
  return { color: (c(r) << 16) | (c(g) << 8) | c(b), alpha: Math.min(1, Math.max(0, alpha)) };
};

// paint is a CSS color as the browser reads it; undefined when it is no color.
export function paint(css: string): Paint | undefined {
  pen.fillStyle = '#010203';
  pen.fillStyle = css;
  const s = String(pen.fillStyle);
  if (s === '#010203' && css.trim() !== '#010203') return undefined;
  if (s.startsWith('#')) return { color: parseInt(s.slice(1, 7), 16), alpha: 1 };
  const rgb = /^rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\)$/.exec(s);
  if (rgb) return of(+rgb[1], +rgb[2], +rgb[3], rgb[4] === undefined ? 1 : +rgb[4]);
  pen.clearRect(0, 0, 1, 1);
  pen.fillRect(0, 0, 1, 1);
  const [r, g, b, a] = pen.getImageData(0, 0, 1, 1).data;
  return of(r, g, b, a / 255);
}

// colors are the colors a fill shows: the one of a color, the stops of a gradient that are not clear.
export function colors(css: string): Paint[] {
  const m = /^[a-z-]*gradient\((.*)\)$/s.exec(css.trim());
  if (!m) return [paint(css)].filter((p): p is Paint => !!p);
  const parts: string[] = [];
  let depth = 0;
  let from = 0;
  for (let i = 0; i < m[1].length; i++) {
    const ch = m[1][i];
    if (ch === '(') depth++;
    else if (ch === ')') depth--;
    else if (ch === ',' && depth === 0) {
      parts.push(m[1].slice(from, i));
      from = i + 1;
    }
  }
  parts.push(m[1].slice(from));
  return parts.map((p) => paint(p.trim().replace(/(\s+-?[\d.]+(%|px|deg|turn|rad))+$/, ''))).filter((p): p is Paint => !!p && p.alpha > 0);
}
