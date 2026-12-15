// A port whose adapter loads on its first call (ADR-0023). For the modules that are only used past
// the first screen: their adapter, its parsers and its errors stay out of the initial load. Every
// method of such a port returns a promise, so a caller cannot tell the difference.

type AsyncMethods<T> = { [K in keyof T]: (...args: never[]) => Promise<unknown> };

export function lazyPort<T extends AsyncMethods<T>>(load: () => Promise<T>): T {
  let loaded: Promise<T> | undefined;
  return new Proxy({} as T, {
    get(_, key) {
      // Not a thenable, not a symbol-keyed protocol: only the methods of the port.
      if (typeof key !== 'string' || key === 'then') return undefined;
      return (...args: unknown[]) => {
        loaded ??= load();
        return loaded.then((api) =>
          (api[key as keyof T] as unknown as (...a: unknown[]) => Promise<unknown>).apply(api, args),
        );
      };
    },
  });
}
