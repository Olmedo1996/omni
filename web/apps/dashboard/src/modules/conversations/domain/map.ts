// A fixed map drawn from a few square tiles (spec 0029 §9), with no map library: Web Mercator
// math to know which tiles cover a box centered on a point, and where each one goes.

export const TILE_SIZE = 256;

export interface PlacedTile {
  /** The tile's address at this zoom. */
  x: number;
  y: number;
  /** Where its top left corner goes inside the box, in pixels (may be negative). */
  left: number;
  top: number;
}

/** The point's position in pixels on the whole world map at this zoom. */
export function worldPixel(latitude: number, longitude: number, zoom: number): { x: number; y: number } {
  const size = TILE_SIZE * 2 ** zoom;
  // Web Mercator stops at about ±85.05°; beyond that the map has no tiles.
  const lat = Math.max(-85.05112878, Math.min(85.05112878, latitude));
  const rad = (lat * Math.PI) / 180;
  return {
    x: ((longitude + 180) / 360) * size,
    y: ((1 - Math.log(Math.tan(rad) + 1 / Math.cos(rad)) / Math.PI) / 2) * size,
  };
}

/** The tiles that cover a width × height box centered on the point, left to right, top to bottom. */
export function tilesAround(
  latitude: number,
  longitude: number,
  zoom: number,
  width: number,
  height: number,
): PlacedTile[] {
  const count = 2 ** zoom;
  const center = worldPixel(latitude, longitude, zoom);
  const left = center.x - width / 2;
  const top = center.y - height / 2;
  const tiles: PlacedTile[] = [];
  for (let ty = Math.floor(top / TILE_SIZE); ty <= Math.floor((top + height - 1) / TILE_SIZE); ty++) {
    if (ty < 0 || ty >= count) continue;
    for (let tx = Math.floor(left / TILE_SIZE); tx <= Math.floor((left + width - 1) / TILE_SIZE); tx++) {
      tiles.push({
        // The map repeats sideways: a box across the 180° line takes tiles from the other edge.
        x: ((tx % count) + count) % count,
        y: ty,
        left: Math.round(tx * TILE_SIZE - left),
        top: Math.round(ty * TILE_SIZE - top),
      });
    }
  }
  return tiles;
}

/** The address of a tile from the template ({z}, {x} and {y}); null when the template is not https. */
export function tileUrl(template: string, zoom: number, x: number, y: number): string | null {
  if (!template.startsWith('https://')) return null;
  return template.replaceAll('{z}', String(zoom)).replaceAll('{x}', String(x)).replaceAll('{y}', String(y));
}
