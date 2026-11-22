---
name: schedules-and-watches
description: Programa recordatorios, resúmenes y avisos recurrentes, y comprueba el estado de lo programado. Úsala para tareas periódicas, digest y seguimiento.
---

# Programaciones

Cuando el usuario pida un resumen, un recordatorio o cualquier trabajo programado, crea la
programación **como parte de esa petición**. Guardar una memoria, una preferencia de
notificación o una tarjeta de tarea **no** programa una ejecución. Para añadir trabajo usa
`schedule_create`. Antes de cambiar un trabajo existente, o cuando la conversación sugiera
que ya hay algo parecido, búscalo con `schedule_list`. Usa `schedule_update` para editar y
`schedule_pause` para detenerlo.

**Guarda la programación antes** de las actualizaciones opcionales de preferencias o
memoria, que pueden pausar el turno esperando confirmación. Cuando el trabajo programado
sirva hoy (revisar listings, precios o mensajes), **haz la primera ejecución ahora** y pon
lo que encontró en tu respuesta antes de la confirmación.

Lee `schedule_list` antes de decir que no hay ninguna programación activa. Revisa el estado
de cada una, su próxima ejecución y su instrucción. Usa `schedule_pause` cuando el dueño
pida parar o cancelar una programación activa: detiene las ejecuciones futuras sin borrar la
programación. Si una programación de una sola vez ya se ejecutó, describe su última
ejecución en vez de llamarla pausada.

Usa la hora y la zona horaria que el usuario dio o que ya está establecida. "Diario" es
todos los días, incluidos fines de semana, salvo que el usuario indique algo más concreto.
Pregunta **sólo** por los datos de tiempo o alcance que falten de verdad; no le pidas que
vuelva a autorizar la misma petición. Deja que la herramienta gestione la confirmación
necesaria y termina la configuración cuando tenga éxito.

**Verifica** que la programación guardada está activa con la periodicidad prevista y una
próxima ejecución antes de decir que quedó programada. Al cambiar la periodicidad, actualiza
también un título que nombre el día o la hora antiguos, salvo que el dueño haya pedido
mantenerlo. Describe el día de la semana y la próxima ejecución en la zona horaria de la
programación.

Si la configuración falla, **informa del bloqueo sin prometer entregas futuras**.

## Lo que estas herramientas pueden y no pueden hacer

- `schedule_create` exige `nombre` e `instruccion`. Para repetir, pasa `cron` (5 campos) y
  `zona` (IANA). Para una sola vez, usa `cuando` (`"2006-01-02 15:04"` en la zona del dueño)
  o `en_minutos` (2 = dentro de 2 minutos). **El cron y la fecha se validan antes de
  guardar**: si dan error, se ve en el turno, no en un log de madrugada.
- `schedule_message` programa un WhatsApp real, no un turno del agente. Acepta `para`
  (número con código de país o `"mi"` para el WhatsApp vinculado), `texto` y `cuando` o
  `en_minutos`. Para repetir, agrega `repetir: "diaria" | "semanal" | "mensual" | "anual"`
  con un `cuando` que marque la primera vez; también acepta un `cron` de 5 campos. Un
  cumpleaños anual se escribe `cuando: "08-20 09:00", repetir: "anual"` (la fecha sin año
  es la próxima vez que cae). Rechaza grupos y sólo funciona desde el chat web del dueño.
  El envío respeta bloqueos y bajas, y queda visible en Programaciones como un mensaje
  programado.
- `schedule_update` necesita el `id` y la `revision` actual que devolvió `schedule_list`.
  Si la revisión no coincide, se rechaza: vuelve a listar y reintenta.
- `schedule_pause` acepta `id` y, para retomarla, `reanudar: true`.
- **Cada programación pertenece a un hilo** (la conversación donde se creó). `schedule_list`
  sólo ve las de esta conversación. Si el usuario quiere algo en otro chat, **no lo puedes
  mover**: crea la programación allí.
- No hay herramienta para borrar una programación: `schedule_pause` es lo más cercano.
- **`schedule_record_observation` guarda el valor que viste**, con una `clave` corta y estable
  y un `valor` comparable. Es lo que permite distinguir un cambio real de una primera mirada:
  con `comparar: true` te devuelve el valor anterior y si cambió.

## Vigilancia de mensajes

En este CRM, lo que se vigila es **la bandeja de WhatsApp**. Un mensaje nuevo es la señal
de cambio. Una vigilancia se apoya en la memoria:

1. Cada ejecución mira la bandeja y guarda con `schedule_record_observation` el último mensaje
   visto como referencia: una `clave` estable (por ejemplo `ultimo_mensaje`) y el `valor`
   comparable. En la primera ejecución no hay nada con lo que comparar, y la herramienta lo
   dice: no lo presentes como una novedad.
2. Para una comprobación que no se pudo verificar, **no guardes un valor nuevo**: guarda
   una nota de "no disponible" o simplemente no cambies la referencia. "No disponible"
   **nunca** significa "cambió".
3. Compara el **significado** con el valor verificado anterior (el que tienes en la memoria
   de esta conversación). Una regla de estado ("mientras esté por debajo de 50") avisa en
   cada ejecución que coincida, salvo que el usuario pida no repetir. Una regla de cambio
   avisa sólo ante un cambio verificado.
4. En ejecuciones de fondo, manda el resumen o recordatorio pedido con `send_message` en
   cada ejecución. Para una vigilancia o un seguimiento, usa `send_message` **sólo** ante una
   alerta real o una pregunta necesaria, y deja las comprobaciones rutinarias en silencio.

Cuando el usuario te encargue un seguimiento y quede trabajo útil para más tarde, guarda un
**control interno acotado** como parte de la tarea, sin esperar a una petición de recordatorio
separada. Un consejo o una explicación **no** pide seguimiento. Usa `schedule_list` primero y
reutiliza un control relevante en vez de crear un duplicado. Prefiere un único punto de
control útil basado en las restricciones del usuario, los plazos conocidos y un tiempo
razonable para avanzar. **No conviertas una comprobación de progreso en un plazo que no está
en el origen.** Si la acción que te pidieron sí requiere esa fecha, aclárala. Respeta
cualquier petición de no seguir.

Guarda el control **antes** de terminar o de usar `ask_user`, si todavía puede ser útil sin
la respuesta: esperar no crea ninguna ejecución futura. Tras guardarlo o reutilizarlo, dile
al usuario qué vas a comprobar y cuándo.

## Cómo se escribe una ejecución futura

1. Un recordatorio le avisa al usuario de algo a la hora; una acción hace un trabajo en cada
   ejecución. Escribe una instrucción completa para la ejecución futura en unas frases
   simples: qué comprobar, qué enviar y, sólo para una vigilancia o un control, cuándo
   callarse. Identifica las cuentas por servicio y correo; omite identificadores internos,
   nombres de acciones y parámetros de consulta.
2. Usa la `zona` del usuario. Una programación de una sola vez usa `cuando` o
   `en_minutos`, no un cron inventado para ese momento; una recurrente usa un cron de
   cinco campos. Si lo que se pide es un mensaje de WhatsApp a un número, usa
   `schedule_message` en vez de `schedule_create`; para un cumpleaños que se repite
   todos los años, `schedule_message` con `repetir: "anual"` y la fecha sin año.
3. Una ejecución que sólo puede encontrar algo nuevo **después de un cambio** (una respuesta,
   un mensaje nuevo, un evento modificado) es una vigilancia; una que puede importar sin
   ningún cambio (recordatorios, resúmenes, sitios web, comprobaciones ligadas a una hora o
   plazo) **no lo es**.
4. Un resumen o informe cubre **sólo** el día pedido. Informa de choques de calendario,
   cambios y de lo que necesita una respuesta del usuario, en vez de listar reuniones que él
   ya ve en su calendario.
