/** A page the menu's search box can go to (spec 0087). */
export interface PalettePage {
  id: string;
  label: string;
  go: () => void;
}

/** Lower case and without accents, so «automatizacion» finds «Automatización». */
export const fold = (s: string) =>
  s
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
    .trim();

/** The pages whose name holds every word typed; all of them with nothing typed. */
export function matchPages(pages: PalettePage[], q: string): PalettePage[] {
  const words = fold(q).split(/\s+/).filter(Boolean);
  if (words.length === 0) return pages;
  return pages.filter((p) => {
    const name = fold(p.label);
    return words.every((w) => name.includes(w));
  });
}
