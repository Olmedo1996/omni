# Plan 0006 · Shell, componentes base, tema e idiomas

Spec: [spec.md](spec.md) (Approved). ADR aplicables: 0017 (contract-first), 0023 (fluidez y peso), 0035 (Biome), 0036 (módulos hexagonales), 0038 (Tailwind, shadcn/ui, i18next).

## 1. Enfoque

Tres piezas independientes y, encima, las pantallas:

1. **`@omni/ui`** (componentes y tokens): no sabe de idiomas, rutas ni datos. Todo texto le llega por props obligatorias, así TypeScript obliga a traducirlo.
2. **`shared/preferences` y `shared/i18n`** (idioma y tema del dispositivo): funciones puras más un adaptador de `localStorage`.
3. **`app/layout`** (shell y layout centrado): compone lo que exportan los módulos.

```text
web/packages/ui/
  package.json  components.json  tsconfig.json
  src/styles.css            # Tailwind + variables de tokens.md
  src/components/*.tsx      # shadcn (radix) + app-columns, page-header
  src/lib/utils.ts  src/hooks/use-mobile.ts
web/apps/dashboard/
  components.json
  public/theme-init.js      # aplica el tema antes del primer pintado
  scripts/check-bundle.mjs
  src/shared/preferences/   # storage.ts (try/catch + evento storage), theme.ts, locale.ts
  src/shared/i18n/          # index.ts (i18next), format.ts, message.ts, use-document-title.ts
  src/shared/i18n/locales/{es,en}/{common,identity,tenancy,conversations}.ts
  src/app/layout/           # app-shell.tsx, public-layout.tsx, not-found.tsx, route-error.tsx
  src/app/connect-locale.ts
  src/modules/conversations/{index.ts,presentation/{routes.ts,pages/inbox-page.tsx}}
```

## 2. `@omni/ui`
- Se crea con la CLI de shadcn en modo monorepo, `--base radix`, versión `shadcn@4.24.1`; solo el registro `@shadcn`. Cada workspace lleva su `components.json` con el mismo `style`, `baseColor` e iconos.
- `exports`: `./components/*`, `./lib/utils`, `./hooks/*`, `./styles.css`. El CSS declara `@source` de sus componentes para que Tailwind los vea desde la app.
- Componentes: la lista de `tokens.md` §6, añadidos en la tarea que primero los usa.
- **Sidebar, tres cambios sobre el código de shadcn:** (1) sin el atajo `Ctrl/Cmd+B`; (2) sin la cookie `sidebar_state` (viajaría al servidor): el estado plegado es una prop controlada que la app guarda en `localStorage`; (3) los textos ocultos ("Sidebar", "Toggle…") pasan a props.
- El código generado se ajusta a Biome; no se relajan reglas.
- `test/setup.ts` añade lo que Radix necesita en jsdom: `matchMedia`, `ResizeObserver`, captura de puntero, `scrollIntoView`.

## 3. Idiomas
- `es` es la fuente (`as const`); cada archivo `en` usa `satisfies Translation<typeof es>`, así una clave que falta no compila. Los dos idiomas se importan estáticamente: arranque síncrono y sin parpadeo.
- Tipos de i18next ampliados para que `t('clave.mal')` no compile.
- **Los view-models y esquemas Zod devuelven claves, no textos:** `Message = { key: MessageKey; values?: Record<string, number | string> }` en view-models; los esquemas Zod ponen la clave como mensaje y las longitudes van en `interpolation.defaultVariables`. El componente traduce, así los errores visibles cambian de idioma al momento.
- Plurales con `count` (esperas de `rate_limited`).
- `format.ts`: `formatDateTime(date, locale, timeZone)` y `formatNumber`, con zona inválida → `UTC`.
- `resolveLocale(stored, navigatorLanguages)` → `es|en`; la cuenta se aplica por encima (§4).
- Tests: jsdom anuncia `en-US`; `test/setup.ts` fija `navigator.languages = ['es-ES']` y reinicia idioma y `localStorage` en `afterEach`.
- `<html lang>` se actualiza en el evento `languageChanged`.
- `custom-fetch.ts` pone `Accept-Language` con `document.documentElement.lang` (cabecera que el navegador permite fijar).
- `useDocumentTitle(key)` en cada página: "Miembros · omni".

## 4. Idioma de la cuenta
- **Piezas:** `components/locale-switcher.tsx` solo con props; `pages/locale-switcher-slot.tsx` lo conecta (como `TenantSwitcherSlot`) y `identity/index.ts` lo exporta. Igual el menú de usuario. Un único slot sirve en el menú de usuario y en el layout público, porque en `/invite` o `/welcome` puede haber sesión.
- **Saber si hay sesión:** el slot usa `useCurrentUser()` (en las pantallas públicas pide `/me`; 401 → sin sesión) y no decide hasta tener respuesta.
- `app/connect-locale.ts` (usado por `main.tsx` y `renderApp`) observa la consulta de la persona actual en el `QueryCache` y el `MutationCache`: con sesión y sin mutación de idioma pendiente, aplica `user.locale` y lo recuerda en el dispositivo.
- `useChangeLocale()` (identity): aplica el idioma al momento; sin sesión solo guarda en el dispositivo. Con sesión envía `PATCH /me {locale}`:
  - `mutationKey ['identity','locale']`, `scope: { id: 'identity-profile' }` (en orden, y en la misma cola que guardar el perfil) y `networkMode: 'always'` (sin conexión falla y se revierte; no queda en pausa).
  - `cancelQueries` de la persona actual en `onMutate` y antes de `setQueryData`, para que un `GET /me` antiguo no revierta.
  - Escribir en la caché solo si `old?.id === user.id` (una respuesta tardía no repuebla tras cerrar sesión).
  - "No hay otra pendiente" = `isMutating(...) === 1` dentro de `onSuccess`/`onError`.
  - Los callbacks van en `useMutation` (el menú se desmonta al cerrarse) y el error se lee con `useMutationState`. Si falla la última, se vuelve al idioma de la caché y se avisa.
- El evento `storage` solo cambia el idioma si no hay sesión.
- **Formulario de perfil:** cuando `user.locale` cambia, `resetField('locale', { defaultValue: user.locale })`; al guardar se envían solo los campos modificados y comparte el `scope` anterior.

## 5. Tema y preferencias
- Claves: `omni.theme`, `omni.locale`, `omni.sidebar`. Lectura y escritura en `try/catch`; valor desconocido → por defecto. Si no se puede escribir, se guarda en memoria.
- `public/theme-init.js`: script clásico en `<head>`, antes del CSS de la app, que pone la clase `dark` y `color-scheme`. Archivo propio (no inline) para no estorbar a una CSP futura. Un test lo ejecuta en jsdom con cada combinación.
- `theme.ts`: aplica el cambio, escucha `prefers-color-scheme` (opción "sistema") y `storage`.

## 6. Rutas y layouts
- Ruta sin path `public` (layout centrado) para las pantallas de acceso; los módulos reciben el padre.
- El guard `authenticated` solo dibuja `<Outlet/>`. Debajo cuelgan dos layouts sin path que define `app/`: **shell** (perfil y `tenantLayout`) y **centrado** (`/welcome`, con "cerrar sesión"). `AuthenticatedLayout` desaparece. Las fábricas de rutas de los módulos reciben esos padres.
- `AppShell` compone `TenantSwitcherSlot` (tenancy), el menú de usuario (identity) y la navegación; las entradas de empresa solo si hay empresa activa.
- Los ids de `getRouteApi` cambian al colgar de un layout: `/login`, `/reset-password`, `/verify-email` e `/invite` se actualizan en la misma tarea que crea el layout.
- `/` pasa a `conversations` (`createConversationsRoutes(tenantLayout)`). Se borran `me-page`, `me-card`, `me-state` y `e2e/me.spec.ts`; sus casos (sin sesión → login, fallo de `/me` → reintentar) pasan a tests del shell.
- Router: `defaultNotFoundComponent` y `defaultErrorComponent` traducidos.
- Tras cambiar de empresa se navega a `/` y se vacía la caché (hoy ya se vacía; se comprueba con test).
- Con `prefers-reduced-motion` no hay animaciones, incluidas las de shadcn (regla global en `styles.css`).

## 7. Backend (`tenancy`)
- `AcceptNewInput.Locale`: el handler pone el idioma de `Accept-Language` **solo si pide `es` o `en`** (función nueva en `tenancy/domain` que devuelve vacío si no hay coincidencia; `LocaleFromAcceptLanguage` la reutiliza). En `app`, vacío → `t.DefaultLocale`.
- `contracts/openapi/paths/tenancy.yaml`: la descripción de `acceptInvitationNew` lo documenta; `make gen`. Sin cambios de esquema, consultas, migraciones, transacciones ni jobs.
- Nota en la spec 0004 apuntando a la 0006.
- Aislamiento: ninguna operación nueva; el ataque existente de `acceptInvitationNew` no cambia.

## 8. Comprobaciones automáticas
| Comprobación | Cómo | Dónde corre |
|---|---|---|
| Claves `es`/`en` | `satisfies` (compilación) + test: mismas claves, no vacías, mismos marcadores `{{x}}` | `make check` |
| Texto fuera de i18n | Test que analiza con `@babel/parser` los `.tsx` de la app y de `@omni/ui`: texto JSX con letras, y literales y plantillas dentro de expresiones JSX (ternarios incluidos) y en `aria-label`, `title`, `placeholder`, `alt`, `label`. Lista blanca: `omni`. Autocomprobación con casos falsos. Los textos en `.ts` (view-models, esquemas Zod) se tipan como `MessageKey`: un literal no compila | `make check` |
| Sin Radix en la app | Regla en `architecture.test.ts`; además `domain/`, `application/`, `ports/`, `adapters/` no importan i18next | `make check` |
| Peso inicial | `vite build` con manifest; `check-bundle.mjs` suma gzip del punto de entrada, sus imports estáticos y su CSS; > 250 KB falla | `make check` y job `frontend` del CI |
| Accesibilidad | `@axe-core/playwright`, claro y oscuro | job `e2e` |

El texto traducido en tiempo de ejecución lo cubren además los tests de flujo en `en`.

## 9. Dependencias nuevas
`@omni/ui`: `radix-ui` (1.8.1), `class-variance-authority`, `cn` (0.5.2; sustituye a `clsx` + `tailwind-merge`), `lucide-react` (1.84.0), `tw-animate-css`. App: `tailwindcss`, `@tailwindcss/vite` (4.3.5), `i18next` (27.2.11), `react-i18next` (18.0.3). Solo desarrollo: `@axe-core/playwright` (4.14.1), `@babel/parser`. Versiones exactas, como el resto del workspace.

## 10. Riesgos
| Riesgo | Mitigación |
|---|---|
| Un `/me` antiguo o un guardado de perfil revierte el idioma recién elegido | Las medidas de §4; tests con respuestas retrasadas, sin conexión y con logout en vuelo |
| Pasar de 250 KB | La comprobación entra en T2, antes de las pantallas |
| Tipos de i18next con TypeScript 7 | Verificar en T3 antes de traducir pantallas |
| La CLI de shadcn trae dependencias o código inesperados | Revisar el diff de `package.json` y del código en cada alta |
| E2E en paralelo comparten el usuario de desarrollo | Los tests que cambian idioma usan una cuenta nueva; Playwright fija `locale: 'es-ES'` |
| Datos de otra empresa visibles al cambiar | Se mantiene el vaciado de caché; test de flujo |

## 11. Por verificar al implementar
- **Verificado (T2):** todos los componentes `radix-nova` importan `cn` del paquete `cn`: es el oficial de shadcn (`shadcn-ui/cn`, mantenido por `shadcn`, con atestación de procedencia, MIT, sin dependencias ni scripts de instalación). Se usa en lugar de `clsx` + `tailwind-merge`.
- **Verificado (T2):** `shadcn add` no toca `web/pnpm-workspace.yaml` ni activa scripts. Quien sí lo reescribe es `pnpm install` cuando se fija una versión más nueva que su edad mínima de publicación (añade `minimumReleaseAgeExclude`): se fija una versión con unos días de antigüedad en vez de aceptar la excepción. La CLI añade las dependencias con `^`: se fijan a mano.
- `shadcn init` añadiría el paquete `shadcn` solo por sus variantes CSS: se copian en `packages/ui/src/styles.css`.
- **Verificado (T3):** los tipos de i18next 27.2.11 funcionan con TypeScript 7 (una clave mal escrita no compila). Una función que reenvía una clave a `t()` debe tiparla como `ParseKeysWithoutVariables` (`PlainMessageKey`); `ParseKeys` solo no compila.

## 12. Plan de tests
El de la spec §11. Cada tarea adapta los tests y los consumidores de lo que cambia, de modo que `make check` queda en verde al terminarla; T10 adapta los E2E y añade axe. `make check` falla con cambios sin commit en `web/packages/api-client`: hacer commit antes de ejecutarlo.
