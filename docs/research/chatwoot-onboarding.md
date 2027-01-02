# Cómo guía Chatwoot a una empresa nueva (v4.21.0)

Investigación para la spec 0071. Se leyó el código del panel de Chatwoot v4.21.0 (`app/javascript/dashboard`, sin la carpeta `enterprise/`) solo para ver el comportamiento. Consulta del 2027-01-02.

## Qué hace Chatwoot

- **Pasos obligatorios al crear la cuenta:** la cuenta guarda `onboarding_step` (`account_details`, `enrichment`, `inbox_setup`). Mientras esté en uno de esos pasos, el router (`routes/index.js`) manda a los administradores a `onboarding/` u `onboarding/inbox-setup` desde cualquier página, y no los deja salir hasta terminar.
- **Tarjetas en la bandeja vacía:** cuando la cuenta no tiene ninguna bandeja, `EmptyState.vue` muestra a los administradores `OnboardingView.vue`: un saludo según la hora y cuatro tarjetas con imagen (bandeja nueva, agregar agentes, respuestas predefinidas, etiquetas). Los agentes ven «no hay bandejas».
- Las tarjetas desaparecen en cuanto existe una bandeja, aunque falte todo lo demás, y no muestran qué está hecho.

## Qué tomamos y qué evitamos

| Tema | Chatwoot | omni |
|---|---|---|
| Dónde | redirección obligatoria y tarjetas en la bandeja vacía | una página **Ajustes → Primeros pasos**, siempre disponible para los administradores, y un enlace en la bandeja mientras no haya canal |
| Avance | no lo muestra | cada paso marcado según lo que la empresa ya tiene, y «2 de 4 pasos listos» |
| Después de la primera bandeja | las tarjetas se van | la página sigue mostrando lo que falta |
| Bloqueo | no deja usar el panel hasta terminar | no bloquea nada: el administrador elige el orden |
| Pasos | bandeja, agentes, respuestas, etiquetas | canal, invitar al equipo, equipos, respuestas rápidas y la IA (opcional) |
