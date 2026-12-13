// What jsdom lacks and the app or Radix need.

const DARK_QUERY = '(prefers-color-scheme: dark)';
let systemDark = false;
let narrow = false;
const listeners = new Set<() => void>();

/** Plays a window narrower than the `md` breakpoint (768 px). */
export function setNarrowScreen(value: boolean): void {
  narrow = value;
  for (const listener of listeners) listener();
}

/** Plays the operating system changing its colour preference. */
export function setSystemDark(dark: boolean): void {
  systemDark = dark;
  for (const listener of listeners) listener();
}

window.matchMedia = (query: string) =>
  ({
    media: query,
    get matches() {
      return query === DARK_QUERY ? systemDark : query.startsWith('(max-width') && narrow;
    },
    addEventListener: (_type: string, listener: () => void) => listeners.add(listener),
    removeEventListener: (_type: string, listener: () => void) => listeners.delete(listener),
  }) as unknown as MediaQueryList;

window.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.hasPointerCapture = () => false;
Element.prototype.releasePointerCapture = () => {};
Element.prototype.scrollIntoView = () => {};

// jsdom has no layout. The virtualized lists (ADR-0042) read the size of their scroll area
// (clientHeight) to know how many rows to render and the height of each row (offsetHeight), so
// every element is a desktop window and every row is 40 px tall.
Object.defineProperties(HTMLElement.prototype, {
  clientHeight: { configurable: true, get: () => 800 },
  clientWidth: { configurable: true, get: () => 400 },
  offsetHeight: { configurable: true, get: () => 40 },
  offsetWidth: { configurable: true, get: () => 400 },
});
