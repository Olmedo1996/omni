// Spec 0084: a voice note recorded in WebM, as Chrome and Edge record it, rewritten as Ogg
// without decoding it. The Opus packets stay as they are; only the box around them changes, so
// WhatsApp plays it as audio and Telegram as a voice note. Pure: it reads and writes bytes.

const ID = {
  ebml: 0x1a45dfa3,
  segment: 0x18538067,
  tracks: 0x1654ae6b,
  trackEntry: 0xae,
  trackNumber: 0xd7,
  codecId: 0x86,
  codecPrivate: 0x63a2,
  audio: 0xe1,
  channels: 0x9f,
  cluster: 0x1f43b675,
  simpleBlock: 0xa3,
  blockGroup: 0xa0,
  block: 0xa1,
} as const;

/** Elements whose children are read; every other element is skipped. */
const MASTERS = new Set<number>([ID.segment, ID.tracks, ID.trackEntry, ID.audio, ID.cluster, ID.blockGroup]);

/** The audio could not be read as WebM with Opus. */
export class NotOpusWebmError extends Error {
  constructor() {
    super('not a WebM with Opus');
    this.name = 'NotOpusWebmError';
  }
}

interface Vint {
  value: number;
  length: number;
  unknown: boolean;
}

function vint(b: Uint8Array, at: number, keepMarker: boolean): Vint | null {
  const first = b[at];
  if (first === undefined || first === 0) return null;
  let length = 1;
  while (length <= 8 && (first & (0x80 >> (length - 1))) === 0) length++;
  if (length > 8 || at + length > b.length) return null;
  let value = keepMarker ? first : first & (0xff >> length);
  let ones = (first & (0xff >> length)) === 0xff >> length;
  for (let i = 1; i < length; i++) {
    const v = b[at + i] ?? 0;
    value = value * 256 + v;
    ones = ones && v === 0xff;
  }
  return { value, length, unknown: !keepMarker && ones };
}

function uint(b: Uint8Array, start: number, end: number): number {
  let v = 0;
  for (let i = start; i < end; i++) v = v * 256 + (b[i] ?? 0);
  return v;
}

/** What the recording holds: the Opus header of its track and its packets, in order. */
export interface OpusStream {
  head: Uint8Array | null;
  channels: number;
  packets: Uint8Array[];
}

/** Reads the Opus packets of the first audio track of a WebM. */
export function readWebmOpus(b: Uint8Array): OpusStream {
  const out: OpusStream = { head: null, channels: 1, packets: [] };
  let opusTrack = 0;
  // The track entry being read: its number and whether it is Opus.
  let entry = { number: 0, opus: false };
  const walk = (start: number, end: number): void => {
    let at = start;
    while (at < end) {
      const id = vint(b, at, true);
      if (!id) return;
      const size = vint(b, at + id.length, false);
      if (!size) return;
      const body = at + id.length + size.length;
      const stop = size.unknown ? end : Math.min(end, body + size.value);
      if (MASTERS.has(id.value)) {
        if (id.value === ID.trackEntry) entry = { number: 0, opus: false };
        walk(body, stop);
        if (id.value === ID.trackEntry && entry.opus && !opusTrack) opusTrack = entry.number || 1;
        at = stop;
        continue;
      }
      if (id.value === ID.trackNumber) {
        entry.number = uint(b, body, stop);
      } else if (id.value === ID.codecId) {
        entry.opus = new TextDecoder().decode(b.subarray(body, stop)) === 'A_OPUS';
      } else if (id.value === ID.codecPrivate && !out.head && entry.opus) {
        out.head = b.slice(body, stop);
      } else if (id.value === ID.channels && entry.opus) {
        out.channels = b[body] ?? 1;
      } else if (id.value === ID.simpleBlock || id.value === ID.block) {
        const track = vint(b, body, false);
        // Track number, then a 16-bit time and a byte of flags; without lacing the rest is one packet.
        if (track && opusTrack !== 0 && track.value === opusTrack) {
          const flags = b[body + track.length + 2] ?? 0;
          const data = b.subarray(body + track.length + 3, stop);
          if ((flags & 0x06) === 0 && data.length > 0) out.packets.push(data.slice());
        }
      }
      at = stop;
    }
  };
  const header = vint(b, 0, true);
  if (!header || header.value !== ID.ebml) throw new NotOpusWebmError();
  walk(0, b.length);
  if (!opusTrack || out.packets.length === 0) throw new NotOpusWebmError();
  return out;
}

/** How many samples at 48 kHz an Opus packet holds, from its first byte (RFC 6716 §3.1). */
export function opusSamples(packet: Uint8Array): number {
  const toc = packet[0] ?? 0;
  const config = toc >> 3;
  let ms: number;
  if (config < 12) ms = [10, 20, 40, 60][config % 4] ?? 20;
  else if (config < 16) ms = config % 2 === 0 ? 10 : 20;
  else ms = [2.5, 5, 10, 20][config % 4] ?? 20;
  const code = toc & 0x03;
  const frames = code === 0 ? 1 : code === 3 ? (packet[1] ?? 0) & 0x3f : 2;
  return Math.round(ms * 48) * frames;
}

const CRC_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let r = i << 24;
    for (let j = 0; j < 8; j++) r = r & 0x80000000 ? (r << 1) ^ 0x04c11db7 : r << 1;
    t[i] = r >>> 0;
  }
  return t;
})();

/** The checksum of an Ogg page (polynomial 0x04c11db7, not reflected). */
export function oggCrc(b: Uint8Array): number {
  let crc = 0;
  for (const v of b) crc = ((crc << 8) ^ (CRC_TABLE[((crc >>> 24) ^ v) & 0xff] ?? 0)) >>> 0;
  return crc >>> 0;
}

/** A page of one or more whole packets. flags: 2 first page, 4 last page. */
function page(packets: Uint8Array[], granule: number, serial: number, seq: number, flags: number): Uint8Array {
  const lacing: number[] = [];
  for (const p of packets) {
    let n = p.length;
    while (n >= 255) {
      lacing.push(255);
      n -= 255;
    }
    lacing.push(n);
  }
  const bodyLength = packets.reduce((s, p) => s + p.length, 0);
  const out = new Uint8Array(27 + lacing.length + bodyLength);
  const v = new DataView(out.buffer);
  out.set([0x4f, 0x67, 0x67, 0x53], 0); // OggS
  out[5] = flags;
  v.setUint32(6, granule % 0x100000000, true);
  v.setUint32(10, Math.floor(granule / 0x100000000), true);
  v.setUint32(14, serial, true);
  v.setUint32(18, seq, true);
  out[26] = lacing.length;
  out.set(lacing, 27);
  let at = 27 + lacing.length;
  for (const p of packets) {
    out.set(p, at);
    at += p.length;
  }
  v.setUint32(22, oggCrc(out), true);
  return out;
}

function opusHead(channels: number): Uint8Array {
  const h = new Uint8Array(19);
  const v = new DataView(h.buffer);
  h.set(new TextEncoder().encode('OpusHead'), 0);
  h[8] = 1;
  h[9] = channels;
  v.setUint16(10, 312, true); // pre-skip
  v.setUint32(12, 48_000, true);
  return h;
}

function opusTags(): Uint8Array {
  const vendor = new TextEncoder().encode('omni');
  const t = new Uint8Array(8 + 4 + vendor.length + 4);
  const v = new DataView(t.buffer);
  t.set(new TextEncoder().encode('OpusTags'), 0);
  v.setUint32(8, vendor.length, true);
  t.set(vendor, 12);
  return t;
}

/** About a second of audio per page: few pages, and a cut file loses little. */
const PACKETS_PER_PAGE = 50;

/** Writes the Opus packets as an Ogg file. */
export function writeOggOpus(s: OpusStream, serial = 0x6f6d6e69): Uint8Array {
  const head = s.head && new TextDecoder().decode(s.head.subarray(0, 8)) === 'OpusHead' ? s.head : opusHead(s.channels);
  const pages: Uint8Array[] = [page([head], 0, serial, 0, 2), page([opusTags()], 0, serial, 1, 0)];
  let granule = 0;
  for (let i = 0; i < s.packets.length; i += PACKETS_PER_PAGE) {
    const chunk = s.packets.slice(i, i + PACKETS_PER_PAGE);
    for (const p of chunk) granule += opusSamples(p);
    const last = i + PACKETS_PER_PAGE >= s.packets.length;
    pages.push(page(chunk, granule, serial, pages.length, last ? 4 : 0));
  }
  const out = new Uint8Array(pages.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of pages) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

/** The recording as Ogg with Opus: WebM is rewritten, Ogg is kept; null for any other format. */
export function toOggOpus(bytes: Uint8Array, type: string): Uint8Array | null {
  if (type.startsWith('audio/ogg')) return bytes;
  if (!type.startsWith('audio/webm') && !type.startsWith('video/webm')) return null;
  try {
    return writeOggOpus(readWebmOpus(bytes));
  } catch (e) {
    if (e instanceof NotOpusWebmError) return null;
    throw e;
  }
}
