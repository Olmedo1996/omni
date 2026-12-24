# Verificación en dos pasos: cómo probarla en local

> Estado en omni: spec 0036. Sin flag: nadie la tiene al desplegar y ninguna empresa la exige, así que nada cambia hasta que alguien la activa.

Qué trae:

- **En tu perfil**: activarla con tu contraseña, escanear el código QR con una app autenticadora (Google Authenticator, Microsoft Authenticator, 1Password, Authy…) y guardar **10 códigos de respaldo** que se ven una sola vez. Desactivarla pide la contraseña y un código; también puedes generar códigos nuevos.
- **Al entrar**: después de la contraseña, omni pide el código de 6 dígitos de la app o uno de respaldo. Las cookies de sesión llegan solo después del segundo paso. El paso dura 5 minutos y admite 5 intentos; un código ya usado no vuelve a servir.
- **Exigirla en la empresa** (**Ajustes → Inicio de sesión**, solo admins que ya la tienen): quien entra con contraseña y no la tiene queda limitado a su perfil hasta configurarla, sin que se le cierre la sesión; en el próximo inicio de sesión la configura antes de entrar. Quien entra por SSO usa la de su proveedor y no se le pide.
- **Miembros**: los admins ven quién la tiene y pueden **restablecerla** a quien perdió el teléfono, si esa persona no pertenece a otra empresa.
- **Correos de aviso** al activarla, desactivarla, restablecerla y al usar un código de respaldo. Activar, desactivar o restablecer cierra las otras sesiones.
- **Instalación propia**: `omni mfa reset --email …` para quien no tiene a nadie que se la restablezca.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Ten a mano una app autenticadora en el teléfono. Sin teléfono, puedes generar el código en la terminal con la clave que muestra omni debajo del QR:
   ```bash
   # requiere oathtool (apt install oathtool / brew install oath-toolkit)
   oathtool --totp -b 'LA_CLAVE_QUE_MUESTRA_OMNI'
   ```
3. Los correos de aviso se ven en Mailpit: http://localhost:8025.

## Paso 1 · Activarla en tu perfil

1. Menú de usuario → **Perfil** → tarjeta **Verificación en dos pasos** (dice «Desactivada») → **Activar**.
2. Escribe tu contraseña y **Continuar**. Con una contraseña mala dice que no es correcta.
3. Escanea el QR (o escribe la clave en la app), escribe el código de 6 dígitos y **Verificar**. Un código equivocado dice «El código no es correcto o ya se usó.».
4. Aparecen los 10 códigos de respaldo: **Copiar**, **Descargar** o **Imprimir**. **Continuar** se habilita al marcar «Los guardé en un lugar seguro». Apunta uno para el paso 2.
5. La tarjeta dice «Activada» y «Te quedan 10 códigos de respaldo.». En Mailpit llega «Activaste el inicio de sesión en dos pasos en omni».

## Paso 2 · Entrar con el segundo paso

1. **Cerrar sesión** y entra con email y contraseña: aparece **Verificación en dos pasos** en lugar de la bandeja.
2. Escribe el código de la app y **Verificar**: entras.
3. Vuelve a salir y entrar, y esta vez **Usar un código de respaldo** con el que apuntaste. Entras, y llega el correo «Se usó un código de respaldo en tu cuenta de omni».
4. Repite con el mismo código de respaldo: dice «El código no es correcto o ya se usó.».
5. Escribe 5 códigos equivocados seguidos: el sexto, aunque sea bueno, dice «El paso expiró. Vuelve a iniciar sesión.».

## Paso 3 · Exigirla en la empresa

1. Con `dev@omni.local` (que ya la tiene desde el paso 1) ve a **Ajustes → Inicio de sesión**. Debajo de los métodos está **Verificación en dos pasos** con el número de miembros que todavía no la tienen.
2. Marca **Exigir verificación en dos pasos** y **Guardar**.
3. Si un admin sin verificación entra a esa pantalla, la casilla aparece deshabilitada con «Activa primero tu propia verificación en dos pasos en tu perfil.».

## Paso 4 · Un miembro sin verificación

1. Invita a un agente desde **Miembros** y crea su cuenta desde el enlace del correo (en otro navegador o ventana privada).
2. Con la empresa exigiéndola, cualquier pantalla de la empresa lo lleva a **Perfil** con el aviso «Tu empresa exige la verificación en dos pasos. Configúrala para seguir trabajando.» y la configuración ya abierta.
3. Si en vez de eso cierra sesión y vuelve a entrar, después de la contraseña ve **Tu empresa exige la verificación en dos pasos** → **Empezar** → QR → código → códigos de respaldo → entra.
4. Ya con ella activa, en su perfil no puede desactivarla: «Tu empresa la exige, así que no puedes desactivarla.».

## Paso 5 · Restablecerla como admin

1. Con `dev@omni.local` en **Miembros**, la columna **2 pasos** dice «Activada» o «No» para cada persona.
2. En el agente del paso 4 → **Restablecer 2 pasos** → confirma. Dice «Verificación en dos pasos restablecida.», sus sesiones se cierran y le llega un correo. En su próximo inicio de sesión la configura otra vez.
3. Si esa persona también pertenece a otra empresa, el admin no puede: «Pertenece a otras empresas: debe restablecerla con un código de respaldo o quien administra omni.».

## Paso 6 · Comando del operador

Para quien perdió el teléfono y los códigos y no tiene a un admin que se la restablezca:

```bash
go run ./cmd/omni mfa reset --email agente@example.com
```

En una instalación con Docker Compose: `docker compose run --rm cli mfa reset --email agente@example.com`. Cierra sus sesiones y le avisa por correo.

## Paso 7 · Recordar este dispositivo (spec 0046)

1. Cierra sesión y vuelve a entrar. En el segundo paso marca **Recordar este dispositivo durante 30 días** antes de **Verificar**.
2. Cierra sesión otra vez y entra con tu contraseña: pasas directo a la bandeja, sin código.
3. En otro navegador (o una ventana privada) el código se sigue pidiendo.
4. **Perfil → Dispositivos recordados** muestra «Chrome · macOS» (o tu navegador), cuándo lo recordaste, el último uso y cuándo vence, con «Este dispositivo» marcado. **Olvidar** lo saca y el próximo inicio vuelve a pedir el código; **Olvidar todos** aparece cuando hay más de uno.
5. Se olvidan solos al cambiar o restablecer la contraseña, al desactivar o restablecer la verificación, y **Cerrar las demás sesiones** olvida todos menos este navegador.
6. Para probar el vencimiento sin esperar 30 días: `psql` y `UPDATE trusted_devices SET expires_at = now() - interval '1 minute';` (y lo borra la limpieza diaria).

## Paso 8 · Passkeys (spec 0046)

Chrome, Edge, Safari y Firefox crean passkeys en `http://localhost:5173` con la huella, la cara, el PIN del sistema o el teléfono. Para probar sin lector de huellas: en Chrome abre **DevTools → ⋮ → More tools → WebAuthn**, marca **Enable virtual authenticator environment** y agrega un autenticador con *Supports resident keys* y *Supports user verification*.

1. **Perfil → Passkeys → Agregar passkey**, escribe tu contraseña y acepta la ventana del navegador. Aparece «Passkey» con la fecha y, si se sincroniza (Google, iCloud, 1Password), la marca **Sincronizada**. Llega un correo de aviso a Mailpit (http://localhost:8025).
2. **Renombrar** le pone otro nombre (hasta 60 caracteres).
3. Cierra sesión. En la pantalla de inicio, **Iniciar sesión con una passkey** entra sin escribir email ni contraseña.
4. Cierra sesión y entra con email y contraseña: ahora se pide el segundo paso, con **Usar una passkey** (y el código de la app si también la tienes). La casilla de recordar el dispositivo también sirve aquí.
5. Si tu empresa exige dos pasos, una passkey alcanza: no se pide configurar la app. **Borrar** la última passkey cuando no tienes la app responde «Tu empresa exige dos pasos y esta es tu única forma de darlos…».
6. Un admin que restablece tus 2 pasos (paso 5) borra también las passkeys.

Las passkeys quedan atadas al dominio de `APP_PUBLIC_URL`: si cambias el dominio del panel, las existentes dejan de servir y cada persona agrega una nueva.

## Qué no trae (todavía)

- Códigos por SMS o correo.
- Configurar una passkey durante el inicio que exige la empresa (hoy se agrega desde el perfil; al entrar se configura la app).
