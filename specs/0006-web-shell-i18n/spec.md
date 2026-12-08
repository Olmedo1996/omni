# 0006 · Shell de la aplicación, componentes base, tema e idiomas

**Estado:** Implemented (aprobada por Diego, 2026-12-08) · **Módulo dueño:** web (cambio puntual en `tenancy`) · **Fecha:** 2026-12-08

## 1. Problema
Las pantallas de las specs 0003 y 0004 funcionan pero no son un producto: sin estilo, sin estructura de bandeja y con los textos en español dentro del código. La spec 0000 exige interfaz en español e inglés, y la bandeja (0015) necesita un esqueleto y componentes sobre los que construirse.

Chatwoot muestra qué evitar ([chatwoot-web-shell.md](../../docs/research/chatwoot-web-shell.md)): el login ignora el tema elegido, cambiar el tamaño de la ventana modifica una preferencia guardada en el servidor, el menú oculto sigue recibiendo el foco y varias fechas ignoran el idioma elegido.

## 2. Objetivos / No objetivos

### Objetivos
- Shell autenticado: menú lateral plegable, selector de empresa, menú de usuario y zona de contenido.
- Bandeja vacía como inicio, con el layout de columnas listo para la 0015.
- `web/packages/ui` con los tokens de [tokens.md](../../docs/design/tokens.md) y componentes de shadcn/ui sobre Radix (ADR-0038).
- Tema claro, oscuro o del sistema.
- Toda la interfaz en español e inglés, con selector antes y después de iniciar sesión.
- Rediseño y traducción de todas las pantallas existentes.
- Comprobaciones automáticas de traducciones, accesibilidad y peso de la carga inicial.

### No objetivos
- Bandeja real, lista y conversación con datos, panel de contacto → 0015.
- Paleta de comandos y atajos → 0015.
- Wireframes de bandeja, conversación, ajustes de inbox y widget (tarea 0.9) → antes de la 0015.
- Preferencia de tema en el servidor; menú redimensionable; logo.
- Crear una segunda empresa desde el selector.
- Bandeja en móvil → 0015. Widget → 0021.
- Indicador de conexión en tiempo real → 0013/0015.
- Más idiomas que `es` y `en`.

## 3. Actores, tenant y permisos
- **Visitante sin sesión:** pantallas de acceso, con selector de idioma y de tema.
- **Persona con sesión sin empresa:** `/welcome` y su perfil; el menú no muestra entradas de empresa, solo "Inicio" para volver a `/welcome`.
- **`admin`, `supervisor`, `agent`:** ven las mismas entradas del menú. Lo que cada rol puede editar no cambia respecto a la spec 0004: la autorización está en el backend.
- La empresa activa sigue saliendo de la sesión (spec 0004). Al cambiarla se vacía la caché antes de pintar datos de la nueva.

## 4. Flujos

### Principal
1. Una visitante abre `/login`. La pantalla sale en el idioma recordado en ese dispositivo; si no hay, en el primero de los idiomas del navegador que sea `es` o `en`; si ninguno, en `es`. El tema es el recordado o, si no hay, el del sistema.
2. Inicia sesión. La interfaz pasa al idioma guardado en su cuenta.
3. Llega a `/`: la bandeja con "Aún no hay conversaciones".
4. Desde el menú de usuario cambia el idioma: se aplica sin recargar y se guarda en su cuenta (`PATCH /api/v1/me {locale}`).
5. Cambia el tema: se aplica al momento y se recuerda en el dispositivo.
6. Cambia de empresa en el selector: vuelve a `/` sin datos de la anterior.

### Alternativos y de fallo
- Guardar el idioma falla (sin conexión, error del servidor): la interfaz vuelve al idioma anterior y avisa en un mensaje junto al selector.
- El dispositivo no permite guardar (`localStorage` bloqueado): tema, idioma y menú funcionan mientras dure la pestaña.
- Valor guardado desconocido: se ignora y se aplica el de por defecto.
- La preferencia del sistema cambia con la opción "sistema": la interfaz cambia sin recargar.
- Elegir idioma sin sesión no modifica ninguna cuenta.
- Registro y `/setup`: la petición lleva el idioma que se está viendo, y con él nace la cuenta (y, en `/setup`, la empresa).
- Cuenta creada desde `/invite`: nace con el idioma que se está viendo (`Accept-Language`). Si la petición no pide `es` ni `en`, con el idioma de la empresa, como hasta ahora. Aceptar con una cuenta que ya existe, también una sin confirmar que se reclama, no cambia su idioma.

## 5. Reglas de negocio e invariantes
1. Con sesión manda `users.locale`; sin sesión, la preferencia del dispositivo. El último idioma mostrado queda recordado en el dispositivo, para que al cerrar sesión el login no cambie de idioma.
2. Ningún texto visible o de lector de pantalla está fijo en el código: incluye validaciones, errores, estados, títulos de pestaña y textos ocultos de los componentes. Los datos de las personas (nombres de empresa o usuario) no se traducen.
3. Fechas, horas y números usan `Intl` con el idioma activo y la zona horaria de la persona.
4. El servidor solo envía códigos; el texto de cada error lo pone el frontend.
5. `<html lang>` coincide siempre con el idioma que se ve.
6. El tema y el estado del menú viven solo en el dispositivo. El tamaño de la ventana nunca modifica una preferencia guardada.
7. El tema se aplica antes del primer pintado, también en las pantallas de acceso.
8. En el dispositivo solo se guardan idioma, tema y menú plegado: ningún dato personal ni de empresa.
9. Los componentes base salen de `@omni/ui`; la aplicación no importa Radix directamente.

## 6. Concurrencia e idempotencia
- Dos cambios de idioma seguidos: gana el último elegido; las respuestas antiguas no lo revierten.
- Dos pestañas: el tema, el menú y el idioma sin sesión se sincronizan por el evento `storage`. El idioma de la cuenta se actualiza en la otra pestaña en su siguiente lectura de `/me`.
- Formulario de perfil abierto mientras se cambia el idioma desde el menú: el formulario refleja el nuevo valor y guardar no lo revierte.
- `PATCH /me` con el mismo idioma es idempotente. No hay `version`: es una preferencia personal y gana la última escritura.
- El cambio de empresa mantiene las reglas de la spec 0004 (409 `active_tenant_changed` en la pestaña desfasada).

## 7. Contratos
- **API:** sin endpoints, campos ni códigos nuevos. Se usan `GET`/`PATCH /api/v1/me` (ya admite cambiar solo `locale`) y la cabecera `Accept-Language`, que el backend ya lee en registro y `/setup`.
- **Cambio de comportamiento (modifica la spec 0004):** `POST /api/v1/invitations/accept`, al crear la cuenta, usa `Accept-Language` antes que el idioma de la empresa. La zona horaria sigue siendo la de la empresa. Las cabeceras solo eligen entre `es` y `en`.
- **Eventos y tiempo real:** ninguno.

## 8. Datos
Sin tablas, columnas ni migraciones. En el navegador: idioma, tema (`light`, `dark`, `system`) y menú plegado.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (tabla/campo @ v4.11.2-1416) | omni | Por qué cambia |
|---|---|---|---|
| Idioma personal | `users.ui_settings.locale`; si falta, `accounts.locale` | `users.locale`, siempre presente | Sin herencia que explicar; ya existe |
| Idioma antes del login | Parámetro, dominio o variable de instalación | Dispositivo → navegador → `es`, con selector | La persona entiende la pantalla desde el principio |
| Tema | `localStorage`; ignorado en el login | `localStorage`, aplicado en todas las pantallas antes de pintar | Sin destello ni incoherencia |
| Preferencias de interfaz | Un JSON completo en `users.ui_settings` | Solo en el dispositivo | Dos pestañas o equipos no se pisan |
| Menú estrecho | Cajón que sigue recibiendo foco cerrado | Diálogo accesible: cerrado no recibe foco | Accesibilidad |
| Cambio de cuenta | Recarga; cuenta en la URL | Sin recarga; empresa en la sesión (spec 0004) | Ya decidido |

## 9. UX
Según `UX_PRINCIPLES.md` y `tokens.md`. Boceto: [shell-mockup.html](../../docs/design/shell-mockup.html) (orientativo; mandan esta spec y los tokens).

### Shell
- **Menú lateral:** selector de empresa arriba (nombre y rol; sin desplegable si solo hay una), "Bandeja", "Ajustes" (Empresa, Miembros, Perfil) y el menú de usuario abajo. Se pliega a solo iconos, con el nombre de cada uno al pasar el ratón o enfocarlo. La entrada actual se marca (`aria-current`).
- **Menú de usuario:** nombre y email, idioma, tema, perfil y cerrar sesión.
- **Menos de 768 px:** el menú es un cajón que se abre con un botón; atrapa el foco, se cierra con `Esc` o al navegar y cerrado no recibe foco.
- **Bandeja (`/`):** columna de lista con el estado vacío y columna de conversación sin contenido. El componente admite el panel de contacto, que aún no se muestra. Sustituye a la pantalla de prueba "Inicio".
- No se muestran secciones que aún no existen.

### Pantallas
| Pantalla | Presentación |
|---|---|
| `/login`, `/signup`, `/verify-email`, `/forgot-password`, `/reset-password`, `/invite`, `/setup`, `/welcome` | Centrada, sin menú, con "omni" en texto y selectores de idioma y tema (`/welcome`, además, enlace al perfil y cerrar sesión) |
| `/` | Shell + bandeja |
| `/settings/profile`, `/settings/general`, `/settings/members` | Shell + contenido de ajustes |
| Ruta desconocida y fallo al cargar una pantalla | Mensaje traducido con enlace al inicio o botón de reintentar |

Estados: skeleton solo en la primera carga; botones con estado de envío; vacíos y errores como hoy, traducidos. Salir de la empresa, quitar a un miembro, revocar una invitación y cerrar sesiones conservan el comportamiento actual; las confirmaciones que ya existen pasan a un diálogo accesible.

### Teclado y accesibilidad
Todo se puede hacer con teclado, con foco visible y enlace "saltar al contenido". Contraste AA en los dos temas. Se respeta `prefers-reduced-motion`. No se añaden atajos: se quita el `Ctrl/Cmd+B` que trae el Sidebar de shadcn.

## 10. Observabilidad y auditoría
Sin métricas, logs ni auditoría nuevos: no hay operaciones nuevas en el backend.

## 11. Tests
- **Go:** aceptar una invitación creando cuenta con `Accept-Language` `en`, `es`, ausente y no soportado.
- **Unitarios (Vitest):** elección de idioma (cuenta, dispositivo, navegador, por defecto); resolución del tema; formateo de fechas; vistas de errores que devuelven claves; casos de uso con puertos falsos.
- **Componentes y flujos (Vitest + MSW):** cambio de idioma con y sin sesión, y reversión si falla; selector con una y varias empresas; cajón móvil; menú plegado recordado; pantallas existentes con sus tests adaptados, comprobados en `es` y al menos un recorrido en `en`.
- **Comprobaciones en `make check`:** mismas claves en `es` y `en` y ninguna vacía; ningún texto visible fuera de i18n; la aplicación no importa Radix; la carga inicial no supera 250 KB gzip (ADR-0023).
- **E2E (Playwright):** journeys de 0003 y 0004 adaptados; login en inglés → cambio a español → recarga; tema oscuro que se mantiene; navegación en 375 px.
- **Accesibilidad (axe en Playwright):** login, bandeja, perfil y miembros, en claro y oscuro, sin infracciones graves o críticas.
- **Aislamiento de tenant (`tests/isolation`):** no hay operaciones, jobs ni tablas nuevas que declarar. La suite debe seguir en verde y un test de flujo comprueba que tras cambiar de empresa no queda ningún dato de la anterior.

## 12. Criterios de aceptación
- [x] Dado un navegador en inglés sin preferencia guardada, cuando abre `/login`, entonces lo ve en inglés y `<html lang="en">`.
- [x] Dado un navegador en francés, entonces `/login` sale en español.
- [x] Dado `/login` con el email escrito, cuando cambia el idioma, entonces los textos cambian sin recargar y el email sigue ahí.
- [x] Dada una cuenta en español en un dispositivo en inglés, cuando inicia sesión, entonces ve español; al cerrar sesión, el login sigue en español.
- [x] Dado el cambio de idioma desde el menú de usuario, entonces se aplica sin recargar y sigue así en otro navegador tras iniciar sesión.
- [x] Dado que guardar el idioma falla, entonces la interfaz vuelve al anterior y avisa.
- [x] Dado el registro hecho con la interfaz en inglés, entonces la cuenta queda en inglés y el correo llega en inglés.
- [x] Dada una invitación de una empresa en español abierta con la interfaz en inglés, cuando crea la cuenta, entonces la cuenta queda en inglés; sin `Accept-Language` válido, en español.
- [x] Dado el tema oscuro elegido, cuando recarga cualquier pantalla (con o sin sesión), entonces se pinta oscuro desde el principio.
- [x] Dada la opción "sistema", cuando cambia la preferencia del sistema, entonces la interfaz cambia sin recargar.
- [x] Dado el menú plegado, cuando recarga, entonces sigue plegado; estrechar la ventana no cambia la preferencia.
- [x] Dada una ventana de 375 px, entonces las pantallas de §9 se usan sin desplazamiento horizontal y el menú cerrado no recibe foco.
- [x] Dada una persona con una sola empresa, entonces ve su nombre y rol sin desplegable; con dos, puede cambiar y no queda ningún dato de la anterior.
- [x] Solo con teclado se puede iniciar sesión, cambiar de empresa, idioma y tema, invitar a alguien y cerrar sesión.
- [x] Cada pantalla de §9 está disponible en `es` y en `en`, sin claves a la vista.
- [x] Dada una clave presente en un solo idioma o una carga inicial de más de 250 KB gzip, entonces `make check` falla.
- [x] axe no encuentra infracciones graves o críticas en las pantallas de §11, en los dos temas.

## 13. Rollout
Sin feature flag ni migración: sustituye a las pantallas actuales. Las preferencias del dispositivo empiezan vacías. `make dev` y el build del dashboard incluyen `packages/ui` (la imagen Docker actual es solo del backend).

## 14. Clarificaciones
Interrogatorio (Diego, 2026-12-08):
- P: ¿Wireframes y tokens? → R: `tokens.md` y boceto del shell en esta spec; los wireframes de bandeja, conversación, inbox y widget, antes de la 0015.
- P: ¿Estilo? → R: Sobrio y compacto, grises neutros, un acento índigo, fuente del sistema, "omni" en texto.
- P: ¿Herramientas? → R: Tailwind + shadcn/ui e i18next, con ADR. Los componentes base son de shadcn; se añade su MCP al proyecto.
- P: ¿Menú lateral? → R: Se pliega a iconos, sin redimensionar; recordado por dispositivo.
- P: ¿Qué se ve hoy? → R: Bandeja vacía y Ajustes; sin la pantalla de prueba ni secciones futuras.
- P: ¿Selector de empresa? → R: Arriba del menú, con rol; sin desplegable si hay una sola; sin crear empresas.
- P: ¿Tema? → R: Claro, oscuro o sistema (por defecto); en el dispositivo; también en el login.
- P: ¿Idioma antes de entrar? → R: Dispositivo → navegador → español, con selector.
- P: ¿Idioma con sesión? → R: Manda la cuenta; se guarda al cambiarlo; el registro nace con el idioma visto.
- P: ¿Pantallas actuales? → R: Se rediseñan y traducen todas.
- P: ¿Móvil? → R: Básico: cajón y pantallas actuales usables.
- P: ¿Atajos? → R: Solo uso por teclado; paleta y atajos en la 0015.
- P: ¿Comprobaciones? → R: Fallan por traducción ausente, accesibilidad o más de 250 KB.

Revisión (Diego, 2026-12-08):
- P: ¿Idioma de una cuenta creada por invitación? → R: El que la persona está viendo; si no es `es` ni `en`, el de la empresa.
- P: ¿Atajo `Ctrl/Cmd+B` del Sidebar? → R: Se quita; los atajos se deciden en la 0015.

## 15. Preguntas abiertas
Ninguna.
