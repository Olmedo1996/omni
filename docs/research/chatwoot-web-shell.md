# Chatwoot: shell web, cambio de cuenta, tema e idioma (para spec 0006)

Referencia: Chatwoot `v4.11.2-1416-gc9204f1e84` (solo lectura, sin `enterprise/`). Issues consultados el 2026-12-08. Se describe comportamiento; no se porta código. Prefijos: `D/` = `app/javascript/dashboard/`, `S/` = `D/components-next/sidebar/`.

## Hechos verificados (ruta:línea @ tag)

### Layout
- Columnas: navegación, lista y conversación, con panel de contacto a la derecha. Lista: 340 px (412 en `2xl`) o ancho completo en modo "expandido" (`D/components/ChatList.vue:932`). Contacto: 320 px (360 en `2xl`), superpuesto en móvil (`D/components/widgets/conversation/ConversationSidebar.vue:54`).
- Navegación: 200 px por defecto, redimensionable entre 56 y 320; por debajo de 160 salta a modo iconos (`S/provider.js:8-11`). Se arrastra el borde; doble clic pliega o despliega (`S/Sidebar.vue:205-222`). El ancho se guarda en el perfil (`S/provider.js:27-39`).
- Móvil (< 768 px): navegación como cajón de 200 px con botón flotante, siempre expandida, se cierra al tocar fuera (`S/Sidebar.vue:162-165`, `:991-1011`).
- En pantalla pequeña se fuerza la lista "expandida" y se **guarda esa preferencia en el servidor** (`D/routes/dashboard/Dashboard.vue:97-111`).
- Contenido de la navegación: cuenta arriba, búsqueda y redactar, grupos, menú de perfil abajo (`S/Sidebar.vue:1013-1153`). Cada entrada se filtra por permisos, feature flag y tipo de instalación de su ruta (`S/provider.js:141-147`).
- Atajos del shell: ayuda con `Ctrl/Cmd+/`, secciones con `Alt+C/V/R/S` (`S/useSidebarKeyboardShortcuts.js:18-33`).

### Cambio de cuenta
- Desplegable en la cabecera, solo si hay más de una cuenta; lista alfabética con el rol en cada una y marca en la actual (`S/SidebarAccountSwitcher.vue:33-41`, `:100-136`). Sin buscador.
- Cambiar **recarga la página** y lleva al inicio de la otra cuenta (`S/SidebarAccountSwitcher.vue:43-46`). La cuenta va en la URL, así que dos pestañas pueden estar en cuentas distintas.
- Cada entrada en una cuenta marca su fecha de uso (`D/App.vue:112-116`, `app/controllers/api/v1/profiles_controller.rb:43-46`). Tras el login se abre la más reciente (`app/views/api/v1/models/_user.json.jbuilder:5-9`, `app/javascript/v3/helpers/AuthHelper.js:68-85`).

### Tema
- Tres opciones: claro, oscuro, sistema (por defecto sistema). Se eligen desde la paleta de comandos; el menú de perfil la abre (`D/modules/command-bar/composables/useAppearanceCommands.js:7-31`, `S/SidebarProfileMenu.vue:86-88`).
- Se guarda **solo en `localStorage`**, no en el perfil (`D/helper/themeHelper.js:4-16`).
- Login y demás pantallas de acceso siguen solo al sistema operativo e ignoran la elección guardada (`app/javascript/v3/App.vue:15-36`).

### Idioma
- Datos: `accounts.locale` entero (`db/schema.rb:70`); preferencia personal en la clave `locale` de `users.ui_settings` (jsonb, `db/schema.rb:1855`).
- Dashboard: preferencia personal; si no hay, idioma de la cuenta (`D/App.vue:90-92`, `:121-122`). La API usa el mismo orden (`app/controllers/concerns/switch_locale.rb:22-30`).
- Selector en ajustes de perfil con opción "usar el de la cuenta"; se aplica sin recargar (`D/routes/dashboard/settings/profile/UserLanguageSelect.vue:21-65`).
- Antes del login: parámetro `?locale=`, luego dominio personalizado o variable de instalación `DEFAULT_LOCALE` (`switch_locale.rb:6-19`). No se mira el idioma del navegador y no se encontró selector en las pantallas de acceso.
- Idioma base y respaldo `en`; todos los idiomas se empaquetan en el bundle inicial (`app/javascript/entrypoints/dashboard.js:37-42`, `D/i18n/index.js:49`).

### Preferencias de interfaz
- Un único JSON por usuario (global, no por cuenta) para ancho, idioma, orden de paneles, modo de lista, atajo de envío, etc. (`D/composables/useUISettings.js`). La API acepta cualquier clave (`profiles_controller.rb:104`).

## Qué hace Chatwoot / qué falla / qué podría mejorar omni

La última columna son propuestas, no decisiones.

| Qué hace | Qué falla o incomoda | Qué podría mejorar omni |
|---|---|---|
| Guarda preferencias enviando el JSON completo | Dos pestañas o equipos se pisan (el cliente mezcla y reemplaza, `useUISettings.js:132-139`); los errores se ignoran (`D/store/modules/auth.js:172-187`) | Actualizar por campo, con esquema validado |
| Pantalla pequeña cambia el modo de lista en el perfil | Un ajuste del dispositivo afecta a los demás equipos | Responsive por CSS; en el perfil solo lo elegido a propósito |
| Tema en `localStorage` | No sigue al agente; el login lo ignora | Decidir perfil + caché local, aplicada también al login |
| Tema aplicado al montar la app (`D/App.vue:86-106`) | Riesgo de destello claro (inferencia, ver Suposiciones) | Aplicar el tema antes del primer pintado |
| Apariencia solo vía paleta de comandos | Poco descubrible | Control visible en el menú de usuario (la paleta es de la 0015) |
| Login en el idioma de la instalación | El visitante no puede elegir; [#7892](https://github.com/chatwoot/chatwoot/issues/7892) (cerrado, corregido en 2023) | Detectar el navegador y ofrecer selector antes del login |
| Fechas y números | Varios usan el idioma del navegador y no el elegido (`D/components/ui/DatePicker/DatePicker.vue:104`, `D/components/table/Pagination.vue:46`); formatos fijos [#12730](https://github.com/chatwoot/chatwoot/issues/12730) (abierto) | Un solo formateador `Intl` con el idioma activo |
| Códigos de idioma con guion bajo | Rompía un informe con `Intl`, [#12951](https://github.com/chatwoot/chatwoot/issues/12951) (cerrado) | Etiquetas BCP 47 en todo el sistema |
| El servidor redacta los eventos del timeline | Salen en el idioma de quien actuó, [#16192](https://github.com/chatwoot/chatwoot/issues/16192) (abierto) | Guardar tipo y parámetros; traducir en el cliente (afecta a specs posteriores) |
| Cambio de cuenta con recarga | Pierde el contexto; antes abría siempre la primera, [#5297](https://github.com/chatwoot/chatwoot/issues/5297) (cerrado) | Vaciar caché sin recargar (ya previsto en 0004) |
| Navegación fuera de pantalla en estrecho o zoom 200 % | Sus enlaces siguen recibiendo foco y hay botones sin nombre accesible, [#16383](https://github.com/chatwoot/chatwoot/issues/16383) (abierto) | Cajón con diálogo accesible (inerte al cerrar, foco atrapado, `aria-label`) |
| Navegación redimensionable | Piden expandir al pasar el ratón y fijar, [#15710](https://github.com/chatwoot/chatwoot/issues/15710) (petición abierta) | Empezar con plegado simple |
| Tema oscuro | Correo citado ilegible, [#16023](https://github.com/chatwoot/chatwoot/issues/16023) (abierto) | Tokens semánticos; tratar el HTML de terceros en la spec de email |

## Actores, permisos y conceptos (omni)
- Visitante sin sesión: login, idioma y tema del dispositivo. Persona autenticada: sus preferencias. Admin de empresa: idioma por defecto de la empresa. La navegación depende del rol de la membresía (spec 0004); el servidor sigue siendo quien autoriza.
- Conceptos: empresa activa, membresía y rol, idioma de usuario, idioma de empresa, preferencia de dispositivo frente a preferencia de perfil.
- Proveedores externos: ninguno en esta capacidad.

## Estado actual de omni (verificado en este repo)
- `users.locale` es `NOT NULL DEFAULT 'es'` (`es`|`en`, spec 0003 §8) y se fija al registrarse desde `Accept-Language`; hoy no puede expresar "heredar el de la empresa" (`tenants.default_locale`, spec 0004).
- La empresa activa vive en la sesión y es común a todas las pestañas; la pestaña desfasada recibe 409 `active_tenant_changed` (spec 0004). A diferencia de Chatwoot, no hay dos empresas a la vez.
- Todavía no hay Tailwind ni librería i18n en `web/apps/dashboard/package.json`; `index.html` declara `lang="es"` fijo.

## Suposiciones (no verificadas en ejecución)
- El destello de tema e idioma al cargar se deduce del código; no se arrancó Chatwoot.
- "Sin selector de idioma en el login" y "sin atajo para plegar" salen de búsquedas en el código, no de probar la interfaz.

## Preguntas abiertas
1. ¿El idioma personal manda siempre sobre el de la empresa, o debe poder heredarse (requiere migración)?
2. ¿Qué idioma usa el login: último elegido en el dispositivo, navegador, o `es`? ¿Elegirlo antes de entrar cambia el perfil al iniciar sesión?
3. ¿Tema en el perfil (API y migración) o solo en el dispositivo?
4. ¿La navegación solo se pliega o también se redimensiona? ¿Estado por dispositivo o por usuario?
5. ¿Qué alcance tiene el móvil: usable para atender o solo no romperse?

## Criterios de aceptación propuestos
- El login se muestra en `es` o `en` según la preferencia del dispositivo o el navegador y permite cambiarlo sin recargar ni perder lo escrito.
- Cambiar idioma actualiza textos, fechas, números y `<html lang>` sin recargar; ninguna clave queda sin traducir en `es` ni `en` (comprobado en CI).
- Tema claro, oscuro o sistema, sin destello al recargar y también en las pantallas de acceso.
- Por debajo del punto de corte la navegación es un cajón accesible por teclado; cerrado, no recibe foco.
- Cambiar el tamaño de la ventana no modifica preferencias guardadas en el servidor.
- Tras cambiar de empresa no queda visible ningún dato de la anterior.
