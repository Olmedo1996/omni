# Roles a medida (spec 0056)

Los tres roles fijos (administrador, supervisor y agente) no cambian. Un rol a medida parte de lo
que hace un agente y suma los permisos que elija el administrador, por ejemplo ver los informes de
toda la empresa sin ser supervisor. Se manejan en **Ajustes → Roles**, solo para administradores.

## Qué puede sumar un rol

- Reasignar conversaciones a otras personas y equipos.
- Aplicar y quitar SLA.
- Bloquear, borrar y fusionar contactos (cada uno por separado).
- Crear y editar respuestas y macros compartidas.
- Ver los informes de toda la empresa.
- Escribir en la base de conocimiento.

Ningún rol a medida puede tener permisos de administrador (ajustes de la empresa, miembros,
bandejas, IA, claves de API…), ni siquiera por la API. Una empresa tiene hasta 50 roles a medida y
los nombres no se repiten, sin distinguir mayúsculas.

## Probarlo en local

0. Levanta el entorno como siempre (`make dev`) y entra con el usuario de desarrollo, que es
   administrador de «Empresa demo».
1. En **Ajustes → Miembros**, invita a una persona como **Agente** y crea su cuenta desde el
   correo en Mailpit (<http://localhost:8025>). Entra con ella en otra ventana privada: no ve
   **Informes** en el menú.
2. Con el administrador, abre **Ajustes → Roles** y pulsa **Crear rol**. Ponle un nombre, marca
   **Ver los informes de toda la empresa** y guarda. El rol aparece con «0 miembros».
3. Vuelve a **Ajustes → Miembros** y en el rol de la persona elige el rol nuevo (aparece debajo de
   los fijos). La lista muestra su nombre.
4. En la ventana de la persona, recarga: ahora ve **Informes** y puede abrirlos.
5. En **Ajustes → Roles**, edita el rol y quita el permiso. Al recargar, la persona deja de ver
   Informes (y la API le responde 403).
6. Borra el rol: como tiene una persona, el diálogo pide a qué rol pasa (por defecto, Agente).
7. En **Ajustes → Registro de auditoría** quedan «Creó un rol», «Cambió un rol», «Borró un rol» y
   el cambio de rol del miembro.

## Lo que falta (PR2)

Elegir qué conversaciones ve un rol: todas las de sus bandejas, las sin asignar y las suyas, o solo
aquellas en las que participa. Hoy todos los roles a medida ven todas las de sus bandejas.
