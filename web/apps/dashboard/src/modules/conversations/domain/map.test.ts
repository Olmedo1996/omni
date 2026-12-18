import { describe, expect, it } from 'vitest';

import { TILE_SIZE, tilesAround, tileUrl, worldPixel } from './map';

describe('worldPixel', () => {
  it('puts the point 0,0 in the middle of the world', () => {
    expect(worldPixel(0, 0, 0)).toEqual({ x: 128, y: 128 });
    expect(worldPixel(0, 0, 1)).toEqual({ x: 256, y: 256 });
  });

  it('keeps the poles inside the map', () => {
    expect(worldPixel(90, 0, 0).y).toBeCloseTo(0, 3);
    expect(worldPixel(-90, 0, 0).y).toBeCloseTo(TILE_SIZE, 3);
  });
});

describe('tilesAround', () => {
  it('covers the box with the point at its center', () => {
    // Obelisco de Buenos Aires.
    const tiles = tilesAround(-34.6037, -58.3816, 16, 280, 160);
    expect(tiles.length).toBeGreaterThanOrEqual(2);
    expect(tiles.length).toBeLessThanOrEqual(4);
    const center = worldPixel(-34.6037, -58.3816, 16);
    for (const t of tiles) {
      // Each tile's own pixel position, moved by the box's corner, gives back the point.
      expect(Math.abs(t.x * TILE_SIZE - t.left - (center.x - 140))).toBeLessThanOrEqual(1);
      expect(Math.abs(t.y * TILE_SIZE - t.top - (center.y - 80))).toBeLessThanOrEqual(1);
      expect(t.left).toBeGreaterThan(-TILE_SIZE);
      expect(t.left).toBeLessThan(280);
      expect(t.top).toBeGreaterThan(-TILE_SIZE);
      expect(t.top).toBeLessThan(160);
    }
  });

  it('wraps across the 180° line', () => {
    const tiles = tilesAround(0, 179.9999, 4, 280, 160);
    expect(tiles.some((t) => t.x === 0)).toBe(true);
    expect(tiles.some((t) => t.x === 15)).toBe(true);
  });
});

describe('tileUrl', () => {
  it('fills the template', () => {
    expect(tileUrl('https://tile.openstreetmap.org/{z}/{x}/{y}.png', 16, 22140, 39500)).toBe(
      'https://tile.openstreetmap.org/16/22140/39500.png',
    );
  });

  it('refuses a template that is not https', () => {
    expect(tileUrl('http://tiles.local/{z}/{x}/{y}.png', 1, 0, 0)).toBeNull();
    expect(tileUrl('javascript:alert(1)//{z}', 1, 0, 0)).toBeNull();
  });
});
