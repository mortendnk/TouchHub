// Renders the TouchHub mark (same geometry as public/icon.svg) to PNG with
// plain Node (zlib), so no image tooling is needed. Run: npm run icons
import { writeFileSync } from "node:fs";
import { deflateSync } from "node:zlib";

const ACCENT = [0xb9, 0x54, 0x2c];
const WHITE = [0xff, 0xff, 0xff];

// Coverage of a pixel by a shape, 4x4 supersampled.
function render(size, { maskable = false } = {}) {
  const px = new Uint8Array(size * size * 4);
  // Maskable icons need the motif inside the central 80% safe zone and a
  // full-bleed background.
  const scale = maskable ? 0.72 : 1;
  const radius = maskable ? 0 : 16;
  const S = 4;

  const inRoundRect = (x, y) => {
    if (radius === 0) return true;
    const r = radius;
    const cx = Math.min(Math.max(x, r), 64 - r);
    const cy = Math.min(Math.max(y, r), 64 - r);
    return (x - cx) ** 2 + (y - cy) ** 2 <= r * r;
  };

  for (let py = 0; py < size; py++) {
    for (let pxl = 0; pxl < size; pxl++) {
      let bg = 0;
      let ring = 0;
      let dot = 0;
      let hole = 0;
      for (let sy = 0; sy < S; sy++) {
        for (let sx = 0; sx < S; sx++) {
          const x = ((pxl + (sx + 0.5) / S) / size) * 64;
          const y = ((py + (sy + 0.5) / S) / size) * 64;
          if (!inRoundRect(x, y)) continue;
          bg++;
          const d = Math.hypot((x - 32) / scale, (y - 32) / scale);
          if (d >= 15 && d <= 19) ring++;
          if (d <= 9) dot++;
          if (d <= 3.2) hole++;
        }
      }
      const n = S * S;
      const a = bg / n;
      // Composite: accent background, white ring at 55%, white dot, accent hole.
      let c = ACCENT.map((v) => v);
      const mix = (col, f) => (c = c.map((v, i) => v * (1 - f) + col[i] * f));
      if (bg > 0) {
        mix(WHITE, (ring / bg) * 0.55);
        mix(WHITE, dot / bg);
        mix(ACCENT, hole / bg);
      }
      const o = (py * size + pxl) * 4;
      px[o] = Math.round(c[0]);
      px[o + 1] = Math.round(c[1]);
      px[o + 2] = Math.round(c[2]);
      px[o + 3] = Math.round(a * 255);
    }
  }
  return png(size, size, px);
}

function crc32(buf) {
  let c;
  const table = [];
  for (let n = 0; n < 256; n++) {
    c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  let crc = 0xffffffff;
  for (const b of buf) crc = table[(crc ^ b) & 0xff] ^ (crc >>> 8);
  return (crc ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const td = Buffer.concat([Buffer.from(type, "ascii"), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(td));
  return Buffer.concat([len, td, crc]);
}

function png(w, h, rgba) {
  const raw = Buffer.alloc((w * 4 + 1) * h);
  for (let y = 0; y < h; y++) {
    raw[y * (w * 4 + 1)] = 0;
    Buffer.from(rgba.buffer, y * w * 4, w * 4).copy(raw, y * (w * 4 + 1) + 1);
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(w, 0);
  ihdr.writeUInt32BE(h, 4);
  ihdr[8] = 8;
  ihdr[9] = 6;
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", ihdr),
    chunk("IDAT", deflateSync(raw, { level: 9 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

const out = new URL("../public/", import.meta.url);
writeFileSync(new URL("icon-192.png", out), render(192));
writeFileSync(new URL("icon-512.png", out), render(512));
writeFileSync(new URL("icon-180.png", out), render(180, { maskable: true }));
writeFileSync(new URL("icon-maskable-512.png", out), render(512, { maskable: true }));
console.log("icons written");
