# Recordar el dispositivo y passkeys: cómo lo hace Chatwoot (v4.21.0) y otras referencias

Fecha: 2026-12-24. Solo comportamiento; no se copió código. `enterprise/` no se leyó.

## Chatwoot
- El inicio de sesión con contraseña pasa por un paso previo: si la persona tiene dos pasos, pide el código; si no, revisa el dispositivo; si la empresa exige dos pasos y la persona no los tiene, la manda a activarlos (`app/controllers/concerns/device_verification_guard.rb` @v4.21.0). La verificación de dispositivo nuevo es un punto de extensión vacío en la edición libre: la versión de pago la completa. El comentario explica el orden: una contraseña robada no debe alcanzar para llegar a la activación desde un dispositivo desconocido.
- No hay «recordar este dispositivo» para el segundo paso en la edición libre: el código se pide en cada inicio de sesión. Devise `rememberable` está activo, pero solo alarga la sesión (`app/models/user.rb`, `config/initializers/devise.rb` @v4.21.0, `expire_all_remember_me_on_sign_out = true`).
- Hay lista de sesiones activas en el perfil, con la actual marcada y la opción de cerrar las demás; la actual no se puede cerrar desde ahí (`app/controllers/api/v1/profile/sessions_controller.rb` @v4.21.0).
- No hay passkeys ni llaves de seguridad (WebAuthn): no aparece en modelos, controladores, migraciones ni en el panel.
- Consecuencia para el agente: con dos pasos activos, quien entra todos los días desde la misma computadora escribe el código cada vez; y la única forma de no usar contraseña es el SSO de la empresa.

## libredesk (fork pdf3rn, AGPL; solo comportamiento)
- No tiene dos pasos propios, ni recordar dispositivo, ni passkeys: delega en OIDC.

## Otras referencias (documentación pública)
- GitHub, Google y Microsoft ofrecen passkeys como forma de entrar sin contraseña, y las cuentan como dos pasos porque el dispositivo pide huella, cara o PIN (verificación del usuario).
- Las passkeys «descubribles» permiten entrar sin escribir el email: el navegador ofrece las cuentas guardadas para el sitio.
- «Recordar este dispositivo» suele durar 30 días, se muestra en la seguridad de la cuenta y se olvida al cambiar la contraseña o al desactivar los dos pasos.

## Qué tomamos
- Recordar el dispositivo para el segundo paso, por 30 días, visible y revocable, y olvidado ante cualquier cambio de seguridad.
- Passkeys para entrar sin contraseña y como segundo paso equivalente, con verificación del usuario obligatoria.
- El orden de Chatwoot: nada que salte el segundo paso sirve para llegar a la activación forzada desde un dispositivo nuevo.
