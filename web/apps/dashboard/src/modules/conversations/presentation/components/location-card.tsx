import { MapPinIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Location, mapLinks } from '../../domain/conversation';
import { tilesAround, tileUrl } from '../../domain/map';

const WIDTH = 280;
const HEIGHT = 160;
const ZOOM = 16;

/**
 * A place the contact sent (spec 0029 §9): a fixed map built from a few tiles, with no map
 * library, the name and address, and links to two map sites. With no tiles configured, or if a
 * tile does not load, the card keeps the text and the links.
 */
export function LocationCard({ location, tilesUrl }: { location: Location; tilesUrl: string }) {
  const { t } = useTranslation();
  const [broken, setBroken] = useState(false);
  const links = mapLinks(location);
  const coordinates = t('attachments.location.coordinates', {
    latitude: location.latitude.toFixed(5),
    longitude: location.longitude.toFixed(5),
  });
  const place = location.name ?? location.address ?? coordinates;
  const tiles = tilesUrl && !broken ? tilesAround(location.latitude, location.longitude, ZOOM, WIDTH, HEIGHT) : [];
  const sources = tiles.map((tile) => tileUrl(tilesUrl, ZOOM, tile.x, tile.y));
  const showMap = tiles.length > 0 && sources.every((s) => s !== null);
  return (
    <div className="flex w-[280px] max-w-full flex-col gap-2">
      {showMap ? (
        <a
          href={links.osm}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={t('attachments.location.map', { place })}
          className="relative block h-[160px] w-[280px] max-w-full overflow-hidden rounded-md border bg-muted"
        >
          {tiles.map((tile, i) => (
            <img
              key={`${tile.x}-${tile.y}`}
              src={sources[i] ?? ''}
              alt=""
              width={256}
              height={256}
              loading="lazy"
              decoding="async"
              draggable={false}
              onError={() => setBroken(true)}
              className="pointer-events-none absolute max-w-none select-none"
              style={{ left: tile.left, top: tile.top }}
            />
          ))}
          <MapPinIcon
            aria-hidden="true"
            className="absolute top-1/2 left-1/2 size-7 -translate-x-1/2 -translate-y-full fill-red-600 text-white drop-shadow"
          />
          <span className="absolute right-0 bottom-0 bg-white/80 px-1 text-[10px] text-neutral-700">
            {t('attachments.location.attribution')}
          </span>
        </a>
      ) : null}
      <div className="flex items-start gap-1 text-sm">
        <MapPinIcon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        <div className="min-w-0">
          <p className="font-medium break-words">{location.name ?? location.address ?? coordinates}</p>
          {location.name && location.address ? <p className="break-words opacity-80">{location.address}</p> : null}
        </div>
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs">
        <a className="underline underline-offset-2" href={links.osm} target="_blank" rel="noopener noreferrer">
          {t('attachments.location.openOsm')}
        </a>
        <a className="underline underline-offset-2" href={links.google} target="_blank" rel="noopener noreferrer">
          {t('attachments.location.openGoogle')}
        </a>
      </div>
    </div>
  );
}
