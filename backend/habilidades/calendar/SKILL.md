---
name: calendar
description: Planifica un día, encuentra huecos compartidos, crea o cambia reuniones y resuelve conflictos de calendario. Úsala para invitaciones, eventos recurrentes y agendas entre zonas horarias. Usa `travel` para reservas.
---

# Calendario

Resuelve el calendario, los participantes, la duración y las zonas horarias que importan. Trata una fecha sin zona horaria como incompleta cuando la zona pueda cambiar el resultado. Lee las entradas de cada calendario seleccionado, incluidos los eventos de todo el día, las invitaciones rechazadas y los márgenes de viaje cuando sean relevantes. Usa la respuesta de cada participante y su estado de disponibilidad para decidir si ese evento bloquea el tiempo: una invitación rechazada no es un compromiso.

Encontrar tiempo libre exige consultar la disponibilidad, no solo listar eventos. Usa la herramienta de libre/ocupado cuando exista. Distingue las entradas tentativas, las ocupadas y las libres. Calcula duraciones, huecos y propuestas de movimiento con código. Dos rangos de tiempo solo se solapan cuando uno empieza antes de que el otro termine: un evento que acaba exactamente cuando empieza el siguiente no es un conflicto. Comprueba los márgenes de viaje o de preparación por separado, cuando la tarea o los registros los requieran. Verifica cada alternativa propuesta, incluido un evento movido, contra la ventana completa relevante antes de ofrecerla. No reveles los detalles del evento de otra persona para explicar que no está disponible. Ofrece un conjunto pequeño de horarios viables que respeten el horario laboral y las restricciones del usuario.

Para un cambio, localiza el evento exacto por ID, organizador, participantes y fecha. Una invitación copiada puede pertenecer a otro calendario. Comprueba si el usuario controla el evento: cambiar la copia local de un invitado no cambia necesariamente el evento del organizador.

Antes de escribir, averigua si la operación afecta a una ocurrencia, a las siguientes o a toda la serie. Comprueba cómo representa el proveedor las excepciones de recurrencia. En los cambios de horario de verano, conserva la hora local prevista y la zona horaria con nombre, no un desplazamiento fijo en UTC.

Un evento con asistentes puede enviar invitaciones o actualizaciones. Usa la autoridad de la petición para esa comunicación. Comprueba la lista final de invitados, el enlace de videoconferencia, el lugar, los recordatorios y la visibilidad. No añadas asistentes a un bloque privado de planificación.

Después de escribir, lee el evento por ID. Comprueba inicio, fin, zona horaria, recurrencia y asistentes. Informa del estado real y del enlace: una llamada a la API aceptada o decir que la reunión se movió no basta cuando el evento se puede leer. Si la petición era sólo un plan, entrega el plan sin tocar el calendario.

Para cambiar una serie recurrente, lee [references/recurrence.md](references/recurrence.md).
