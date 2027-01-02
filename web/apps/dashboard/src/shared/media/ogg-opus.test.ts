import { describe, expect, it } from 'vitest';

import { oggCrc, opusSamples, readWebmOpus, toOggOpus } from './ogg-opus';

// A tiny WebM as MediaRecorder writes it: an EBML header, a segment and a cluster of unknown
// size, one Opus track and three 20 ms packets.
function el(id: number[], body: number[] | Uint8Array, unknownSize = false): number[] {
  const b = Array.from(body);
  const size = unknownSize ? [0x01, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff] : [0x80 | b.length];
  return [...id, ...size, ...b];
}
const ascii = (s: string) => Array.from(new TextEncoder().encode(s));
const opusHead = [...ascii('OpusHead'), 1, 1, 0x38, 0x01, 0x80, 0xbb, 0, 0, 0, 0, 0];
const packet = (n: number) => [0x08, n, n, n]; // TOC: SILK, 20 ms, one frame
const block = (n: number) => el([0xa3], [0x81, 0, n * 20, 0x80, ...packet(n)]);

function webm(): Uint8Array {
  const track = el(
    [0xae],
    [...el([0xd7], [1]), ...el([0x86], ascii('A_OPUS')), ...el([0x63, 0xa2], opusHead), ...el([0xe1], el([0x9f], [1]))],
  );
  const tracks = el([0x16, 0x54, 0xae, 0x6b], track);
  const cluster = el([0x1f, 0x43, 0xb6, 0x75], [...el([0xe7], [0]), ...block(1), ...block(2), ...block(3)], true);
  return new Uint8Array([
    ...el([0x1a, 0x45, 0xdf, 0xa3], el([0x42, 0x82], ascii('webm'))),
    ...el([0x18, 0x53, 0x80, 0x67], [...tracks, ...cluster], true),
  ]);
}

/** The pages of an Ogg file: their flags, granule, checksum and packets. */
function pages(b: Uint8Array) {
  const out: { flags: number; granule: number; crcOk: boolean; packets: number[][] }[] = [];
  let at = 0;
  while (at < b.length) {
    const v = new DataView(b.buffer, b.byteOffset + at);
    expect(new TextDecoder().decode(b.subarray(at, at + 4))).toBe('OggS');
    const n = b[at + 26] ?? 0;
    const lacing = Array.from(b.subarray(at + 27, at + 27 + n));
    const length = 27 + n + lacing.reduce((s, x) => s + x, 0);
    const copy = b.slice(at, at + length);
    copy.set([0, 0, 0, 0], 22);
    const packets: number[][] = [];
    let p = at + 27 + n;
    let cur: number[] = [];
    for (const l of lacing) {
      cur.push(...b.subarray(p, p + l));
      p += l;
      if (l < 255) {
        packets.push(cur);
        cur = [];
      }
    }
    out.push({
      flags: b[at + 5] ?? 0,
      granule: v.getUint32(6, true),
      crcOk: oggCrc(copy) === v.getUint32(22, true),
      packets,
    });
    at += length;
  }
  return out;
}

describe('voice notes in Ogg (spec 0084)', () => {
  it('reads the Opus packets of a WebM', () => {
    const s = readWebmOpus(webm());
    expect(s.packets.map((p) => Array.from(p))).toEqual([packet(1), packet(2), packet(3)]);
    expect(new TextDecoder().decode(s.head?.subarray(0, 8))).toBe('OpusHead');
  });

  it('writes the same packets in Ogg pages with the right time and checksums', () => {
    const out = toOggOpus(webm(), 'audio/webm;codecs=opus');
    expect(out).not.toBeNull();
    const ps = pages(out as Uint8Array);
    expect(ps.map((p) => p.crcOk)).toEqual([true, true, true]);
    expect(ps[0]?.flags).toBe(2);
    expect(new TextDecoder().decode(new Uint8Array(ps[1]?.packets[0] ?? []).subarray(0, 8))).toBe('OpusTags');
    expect(ps[2]?.flags).toBe(4);
    expect(ps[2]?.granule).toBe(3 * 960);
    expect(ps[2]?.packets).toEqual([packet(1), packet(2), packet(3)]);
  });

  it('keeps Ogg as it is and gives up on other formats', () => {
    const ogg = new Uint8Array([1, 2, 3]);
    expect(toOggOpus(ogg, 'audio/ogg;codecs=opus')).toBe(ogg);
    expect(toOggOpus(new Uint8Array([1, 2, 3]), 'audio/mp4')).toBeNull();
    expect(toOggOpus(new Uint8Array([0x1a, 0x45, 0xdf, 0xa3, 0x80]), 'audio/webm')).toBeNull();
  });

  it('counts the samples of a packet from its first byte', () => {
    expect(opusSamples(new Uint8Array([0x08]))).toBe(960); // SILK 20 ms
    expect(opusSamples(new Uint8Array([0xf8]))).toBe(960); // CELT 20 ms
    expect(opusSamples(new Uint8Array([0xfb, 0x03]))).toBe(2880); // CELT 20 ms, three frames
  });
});
