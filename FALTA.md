# Lo que falta — la lista completa

> **Qué es este archivo.** Todo lo que no está hecho, en un solo sitio, medido sobre el código
> que hay en `main` y contra producción — no sobre lo que dicen los planes. Los otros dos
> documentos siguen siendo válidos: `PLAN-CRM-WHATSAPP-ROUS.md` explica el diseño y por qué cada
> pieza es como es; `PENDIENTE-CRM-WHATSAPP.md` cuenta lo que costó y lo que se midió.
>
> **Última medición:** 27 nov 2026, sobre `main` en `65a8b0e`.
>
> **Estado del código:** 49 migraciones (`0041`–`0049` son de esta tanda), **792 pruebas Go en
> verde** con `-p 1`, `gofmt` y `go vet` limpios, `tsc -b` y `vite build` limpios.
>
> **Estado de producción:** backend desplegado y sano; las trece rutas nuevas responden 401
> (existen, piden sesión) y ninguna 404. Frontend con todas las pantallas nuevas en 200.

---

## 0. La lista, en el orden en que yo la haría

| # | Qué | Por qué primero | Esfuerzo |
|---|---|---|---|
| 1 | **Vincular un número de WhatsApp y mandar un mensaje real** | Todo lo demás está construido encima y nunca se ha visto funcionar | 1 hora |
| 2 | Probar una plantilla de Meta contra Graph | Es lo único que llega fuera de las 24 h y solo existe en el código | 1–2 horas |
| 3 | Probar un webhook contra un receptor real | La firma se probó; la entrega, no | 30 minutos |
| 4 | PDF y Word en conocimiento | Hoy el conocimiento es texto pegado o HTML; un manual real es un PDF | 1 día |
| 5 | Seguimientos (follow-ups) por conversación | Es la mitad de F4 que quedó sin hacer | 2 días |
| 6 | Dos números a la vez (sesión por cuenta) | El registro y el filtro están; falta el worker | 1 semana |
| 7 | Sincronizar plantillas con Meta | Hoy el estado se marca a mano y Meta es la verdad | 1 día |
| 8 | Revisión de seguridad de F6 | Todo lo de arriba amplía la superficie | 2–3 días |
| 9 | Rendimiento: carga en la bandeja y en el envío | Nunca se midió con miles de mensajes | 2 días |
| 10 | Cutover y E2E de interfaz | Lo último: primero que funcione, después que se vea | 3–5 días |

---

## 1. Lo primero: vincular el número (el paso que yo te sugerí)

**Por qué esto antes que nada.** Rous ✨ sabe recibir, guardar, enrutar, citar conocimiento,
abrir casos, armar campañas y avisar por webhook. Ninguna de esas cosas se ha visto funcionar
con un WhatsApp de verdad en producción: la última vez que se miró (26 nov 2026),
`whatsmeow_sessions` estaba vacío. Mientras siga así, todo lo demás es código que compila.

**Cómo se hace.**

1. Abre `https://ros-plum.vercel.app/channels`.
2. Elige WhatsApp por QR y escanea con el teléfono del negocio (Ajustes → Dispositivos
   vinculados → Vincular dispositivo).
3. Espera a que la sesión diga «conectada».
4. Desde otro teléfono, escríbele al número: «hola, ¿cuánto tarda el envío a Trujillo?».

**Qué tiene que pasar, en orden.**

- El chat aparece en `/inbox` con el mensaje y el contador de no leídos en 1.
- Se crea solo un turno; el agente del negocio contesta en segundos.
- En la burbuja de la respuesta aparece la palomita de entregado.
- En `/panel` sube el número de mensajes de hoy y el de turnos.
- En `/cuentas` aparece una cuenta «WhatsApp (QR)» con 1 conversación.

**Si algo falla, dónde mirar.** En este orden: `/channels` (¿la sesión sigue conectada?), los
registros del servicio en Railway (`railway logs --service ros-backend`), `/agentes` (¿hay un
agente activo con una versión publicada?) y `/panel` (¿el turno quedó en fallido, y con qué
error?).

**Segundo paso, en el mismo rato.** Cuando el texto funcione: manda una foto, un audio de voz y
un mensaje con acentos y emoji. Son los tres caminos por los que se rompe la ingesta y ninguno
se ha probado nunca.

**Tercer paso, ya con la bandeja caliente.** Abre una conversación y pulsa «Sugerir»: el agente
propone un borrador con el contexto real del chat. Es la función nueva que más se nota y la que
más depende de que el modelo y el chat estén bien conectados.

---

## 2. Lo que está hecho y **nunca se probó contra el mundo real**

Esto no es «falta implementarlo»: es «falta comprobarlo». Cada línea es una promesa del producto
que hoy solo existe en el código.

| Pieza | Qué está probado | Qué no |
|---|---|---|
| **Envío por WhatsApp** | El transporte compila y las pruebas usan un transporte falso | Un mensaje real, jamás |
| **Plantillas de Meta** | El render de `{{1}}`, `{{2}}`, la ventana de 24 h y los errores de validación | El POST a Graph y la aprobación real de una plantilla |
| **Campañas con plantilla** | Que se valida al crear y que se liga al catálogo | Que Graph acepte el envío masivo con ritmo |
| **Webhooks de salida** | La firma HMAC y el catálogo de eventos | Una entrega real a un receptor que responda, y los reintentos con un receptor caído |
| **Conocimiento** | Troceado, hash, búsqueda en español y que el prompt cita `[K1]` | Un manual de verdad (PDF, 40 páginas) y una pregunta que no está en él |
| **Horario de atención** | Las cuatro combinaciones de franja, incluida la que cruza medianoche | Que a las 21:00 de Lima el aviso salga una sola vez |
| **Automatizaciones** | La coincidencia por palabra completa y las validaciones | Que etiquetar, pausar o abrir un caso se vean en la bandeja |

---

## 3. Lo que no existe

### 3.1 Canales

- **Dos sesiones de WhatsApp por QR a la vez.** `canal_cuentas` registra los números,
  `conversations.cuenta_id` los liga y la bandeja filtra por cuenta, pero el runtime tiene **un**
  worker de whatsmeow y **una** configuración de Meta. Para dos números hacen falta: una sesión
  por cuenta en `whatsmeow_sessions`, un worker por sesión, y que el envío elija el transporte
  mirando `conversations.cuenta_id`. La pantalla `/cuentas` lo dice en voz alta en vez de
  aparentar que ya está.
- **Mapeo del `phone_number_id` de Meta.** El webhook de Meta trae `metadata.phone_number_id` y
  el evento no lo lleva al servicio: con dos números de Meta las conversaciones caen en la
  primera cuenta. Es un cambio pequeño (`canal.Evento` gana el campo y la ingesta lo usa) pero
  sin él el multi-cuenta de Meta es cosmético.
- **Sincronización de plantillas con Meta.** El estado (`borrador`, `aprobada`, `rechazada`) se
  marca a mano en `/plantillas`. Meta es la verdad y habría que leerla: `GET
  /{waba-id}/message_templates`. Hoy una plantilla aprobada en Meta se queda en «borrador» aquí
  hasta que alguien la cambia a mano, y `meta_id` nunca se rellena.
- **Salud de la sesión.** Hay estado conectado/desconectado, pero no un aviso cuando la sesión se
  cae sola ni una reconexión con reintento. Si WhatsApp cierra la sesión de madrugada, el dueño
  se entera por sus clientes.
- **Varios responsables por número.** El producto es de un solo dueño a propósito (no hay
  usuarios, roles ni RLS). Repartir conversaciones entre personas no existe y no está en el plan.

### 3.2 Conocimiento

- **PDF, Word y Excel.** Hoy una fuente es texto pegado o una URL que se convierte de HTML a
  texto. Un manual real es un PDF y no entra: hay que extraer el texto (y decidir qué hacer con
  las tablas y las imágenes). Es la diferencia entre «sirve para pegar las preguntas frecuentes»
  y «sirve para el manual de 90 páginas».
- **Búsqueda semántica.** Es full-text de Postgres en español, a propósito: sin embeddings, sin
  proveedor extra, sin clave que configurar. Lo que no encuentra por palabra no lo encuentra
  («cuánto demora» no encuentra «tiempo de entrega»). La tabla está lista para añadir el vector
  el día que haga falta; hoy no está.
- **Reindexar solo cuando el origen cambia.** La URL se descarga cuando alguien pulsa «Indexar».
  No hay reindexación programada ni detección de que el documento cambió.
- **Límites de tamaño y de número de fuentes.** No hay cuota: 200 fuentes de un millón de
  caracteres llenarían la base sin que nadie lo note.

### 3.3 Agentes y casos

- **Seguimientos (follow-ups).** F4.4 está hecho (casos, handoff, pausa). Lo que falta es el
  «si no contesta en 48 horas, mándale esto otro» atado a la conversación: existen `secuencias`
  de la etapa anterior, pero no un seguimiento por chat que se cancele cuando el cliente
  responde.
- **Reactivar la IA al resolver un caso** funciona, pero es siempre a mano: no hay forma de decir
  «resuelve y devuelve al agente de ventas».
- **Comparar versiones de un agente con datos reales.** El panel de prueba guarda los turnos y
  permite ver dos versiones, pero no hay una vista de «versión A contra versión B con los mismos
  10 mensajes».
- **Herramientas por agente con permisos finos.** Se eligen herramientas y habilidades del
  catálogo; no hay límites por herramienta (por ejemplo, «puede leer precios pero no cambiar
  etapas»).

### 3.4 Bandeja

- **Programados visibles en el chat.** Los mensajes programados se ven en `/tasks`, no en la
  conversación donde van a caer. Falta la franja «programado para el jueves 10:00» dentro del
  hilo.
- **Reenvío de archivos.** Solo se reenvían textos; se dice con un error explícito en vez de
  mandar algo vacío.
- **Borradores.** Si cierras el compositor con texto escrito, se pierde.
- **Menciones y transferencia a otra persona.** No hay personas a las que transferir.
- **Atajos completos.** Hay tres: `/` busca, `s` selecciona el chat abierto, `Escape` limpia la
  selección. Faltan los de navegación (siguiente/anterior, archivar, responder) que la bandeja
  de Deskcomm tenía.
- **Buscar dentro de un chat.** La búsqueda de la lista mira el último mensaje, no el contenido.
  `GET /api/messages/search` existe y lo usa el chat clásico, pero la bandeja nueva no lo ofrece.
- **Acciones en lote desde el teclado** y selección por rango (shift+clic).

### 3.5 Automatizaciones y webhooks

- **Un solo disparador: el texto de un mensaje entrante.** No hay «cuando entra un contacto
  nuevo», «cuando un caso se resuelve», «cuando una campaña termina», ni «cada lunes a las 9».
- **Condiciones compuestas.** Una automatización es «una lista de palabras → una acción». No hay
  Y/O, ni condiciones por etiqueta, ni por hora.
- **Webhooks: reintentos sin límite de tiempo.** Se rinden a los 6 intentos (unos 31 minutos) y
  quedan en `fallido`. No hay botón de «reintentar a mano» en la pantalla.
- **Webhooks: sin registro de entregas con el cuerpo.** La tabla guarda el cuerpo exacto, pero la
  pantalla no lo muestra al abrir una entrega.

### 3.6 Analítica

- **El panel cuenta bandeja, agentes y casos.** No hay embudo de ventas ni campañas en el mismo
  sitio, ni comparación entre periodos, ni exportación a CSV.
- **Cada métrica se puede recalcular con SQL**, que era el criterio del plan, pero no hay una
  vista que lo demuestre ni pruebas que comparen el número del panel con la consulta.

### 3.7 Seguridad y cierre (F6, sin empezar)

- **Revisión de seguridad formal**: autorización (una sola cookie `ros_token` y un `TOKEN_CRM`,
  sin rotación ni caducidad), XSS en mensajes (React escapa, pero no hay prueba que lo fije),
  SSRF (está implementado en apps, webhooks y conocimiento, sin prueba de regresión única),
  inyección de prompt en conocimiento (el prompt lo delimita como datos y lo dice; no hay prueba
  que intente romperlo).
- **Límites de tasa.** No hay ninguno por ruta ni por IP: una sesión robada puede pedir
  `/api/bandeja` en bucle.
- **Cifrado en reposo de los secretos.** Los secretos de webhooks están en claro en la base. Si
  se filtra un respaldo, se filtran.
- **Pruebas de carga** de la lista y del envío con decenas de miles de mensajes.
- **Respaldo y restauración** documentados y probados de la base de Railway.
- **Cutover**: la navegación clásica sigue disponible por la bandera `CRM_SUITE`. Falta decidir
  cuándo se apaga, y qué pasa con las rutas viejas.
- **E2E de interfaz.** No hay ni un Playwright: las pantallas nuevas se probaron a mano
  (200 en cada ruta y cadenas en el bundle) y con `tsc`, no con un recorrido real.
- **Accesibilidad.** No se auditó con teclado ni con lector de pantalla.
- **Verificación en móvil.** La bandeja se usa desde el teléfono y no se ha abierto en uno.

---

## 4. Lo que existe, con su límite escrito al lado

Para que nadie lo confunda con «está completo»:

| Pieza | Límite real |
|---|---|
| Ventana de 24 h | Calculada por el último mensaje **entrante** y mostrada en el compositor; no impide escribir, avisa |
| Plantillas | Solo se mandan; no se crean en Meta desde aquí ni se sincroniza su estado |
| Enrutadores | Prioridad, franja, días y etiqueta; sin condiciones compuestas |
| Casos | Un caso abierto por chat (índice único); sin adjuntos ni historial de estados |
| Conocimiento | Texto y HTML; sin PDF, sin vectores, sin reindexado automático |
| Automatizaciones | Un disparador, una acción |
| Webhooks | 5 eventos, 6 intentos, firma HMAC, sin reintento manual |
| Cuentas | Registro y filtro; una sesión por proveedor |
| Panel | 7/14/30 días; sin exportar, sin comparar periodos |

---

## 5. Cómo comprobar lo que ya está (checklist ejecutable)

Esto se hace en una sesión de 40 minutos y deja el producto probado de punta a punta.

**Con el número vinculado y un chat real abierto:**

1. `/agentes` → abre «Rous» → pestaña **Conocimiento** → sube `Manual de envíos` con el texto
   «Los envíos a Trujillo tardan 48 horas» → **Indexar** → márcala en el agente → guarda la
   versión y **publícala**.
2. Desde el otro teléfono: «¿cuánto tarda el envío a Trujillo?». Tiene que contestar con el dato
   y la traza del turno tiene que mostrar el evento `conocimiento` con el fragmento.
3. Desde el otro teléfono: «quiero hablar con una persona». Se abre un caso en `/casos`, el chat
   queda en pausa con motivo y el cliente recibe el aviso.
4. `/automatizaciones` → crea «pidió precio» con la palabra `precio` y la acción `etiquetar`
   `pidio-precio` → escribe «precio» desde el otro teléfono → la etiqueta aparece en la bandeja.
5. `/enrutadores` → activa el horario de atención con el mensaje «estamos cerrados» y una franja
   que ahora esté cerrada → escribe desde el otro teléfono → el aviso sale **una vez**.
6. `/webhooks` → crea uno apuntando a `https://webhook.site/<tu-id>` con todos los eventos →
   escribe desde el otro teléfono → en la página de webhook.site aparece el JSON con
   `X-Ros-Firma`.
7. `/plantillas` → crea una plantilla `pedido_en_camino` con `{{1}}` y `{{2}}`, estado
   «aprobada» (esto es un atajo: en Meta tiene que estar aprobada de verdad) → en la bandeja, con
   la ventana cerrada, **Plantilla WA** → sale y queda en el hilo.
8. `/campanas` → nueva campaña con esa plantilla, variables `{{nombre}}, A-123` → previa → inicia
   con ritmo bajo → mira cómo salen y cómo el `webhook.site` recibe `campania.terminada`.
9. `/inbox` → selecciona tres chats → **Pausar IA** → los tres se pausan; **Etiquetar** `prueba`
   → se suma a las etiquetas que ya tenían.
10. `/panel` → los números del día cuadran con lo que acabas de hacer.

**Lo que hay que anotar de cada paso:** si falló, el error exacto y en qué pantalla. Con eso se
abren las tareas de §1 y §2 con nombre y apellidos.

---

## 6. Lo que no se va a hacer

Del análisis de Deskcomm quedó fuera a propósito, y no se retoma sin una decisión nueva:

- Facturación, suscripciones y planes de pago (el uso se mide, no se cobra).
- LGPD/RGPD y borrado por petición del titular más allá de la recusa de marketing.
- Google Ads, Meta Ads y prospección.
- Propuestas comerciales en PDF, catálogo de productos con variantes y stock.
- VoIP, llamadas, transcripción de llamadas y voz saliente.
- Consola de plataforma multi-cliente, auditoría avanzada y app móvil nativa.
- Usuarios, roles, permisos por persona y RLS: el producto es de un dueño.

Si alguno de estos vuelve, entra por el mismo camino que los demás: una fase con su migración,
su API, su pantalla y sus pruebas. No se cuela dentro de otra.
