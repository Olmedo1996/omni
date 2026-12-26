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

## Qué conversaciones ve un rol

Cada rol a medida elige qué conversaciones de sus bandejas ven sus miembros:

- **Todas las de sus bandejas**, como un agente (por defecto).
- **Las sin asignar y las suyas**: una conversación asignada a otra persona no aparece en la
  lista, ni en los contadores, ni en la búsqueda, y abrirla por su dirección responde «no
  encontrada».
- **Solo aquellas en las que participa**: las asignadas a la persona y aquellas donde escribió un
  mensaje o una nota, aunque después pasen a otra persona.

Quien tiene un alcance limitado ve una nota sobre la lista de la bandeja. «Mis métricas» no
cambia.

### Probarlo

1. En **Ajustes → Roles**, edita el rol y en **Qué conversaciones ve** elige «Las sin asignar y
   las suyas».
2. Con el administrador, toma una conversación de una bandeja de la persona (o asígnasela a otra).
3. En la ventana de la persona, recarga la bandeja: esa conversación ya no está, los contadores
   bajan y la búsqueda no la encuentra. Arriba de la lista aparece «Ves las sin asignar y las
   tuyas».
4. Cambia el rol a «Solo aquellas en las que participa»: la persona ve solo las suyas y aquellas
   donde dejó un mensaje o una nota.
