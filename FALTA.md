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
>
> **Después de esa medición**, la web se reorganizó: la barra lateral pasó de diecinueve
> destinos a seis apartados (Chat, Bandeja, Clientes, El agente, Panel y Agenda) con pestañas
> dentro, las pantallas nuevas se redibujaron con una maqueta compartida, hay un buscador
> (⌘K) para llegar a cualquier pantalla y el propio agente ya conoce el mapa. Está en §5-bis,
> §5-ter y §5-quater, y en `web/src/lib/navigation.ts`.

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
- En **Canales › Cuentas** aparece una cuenta «WhatsApp (QR)» con 1 conversación.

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
  mirando `conversations.cuenta_id`. La pantalla **Canales › Cuentas** lo dice en voz alta en vez de
  aparentar que ya está.
- **Mapeo del `phone_number_id` de Meta.** El webhook de Meta trae `metadata.phone_number_id` y
  el evento no lo lleva al servicio: con dos números de Meta las conversaciones caen en la
  primera cuenta. Es un cambio pequeño (`canal.Evento` gana el campo y la ingesta lo usa) pero
  sin él el multi-cuenta de Meta es cosmético.
- **Sincronización de plantillas con Meta.** El estado (`borrador`, `aprobada`, `rechazada`) se
  marca a mano en **Canales › Plantillas**. Meta es la verdad y habría que leerla: `GET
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

1. **Agentes** → abre «Rous» → pestaña **Conocimiento** → sube `Manual de envíos` con el texto
   «Los envíos a Trujillo tardan 48 horas» → **Indexar** → márcala en el agente → guarda la
   versión y **publícala**.
2. Desde el otro teléfono: «¿cuánto tarda el envío a Trujillo?». Tiene que contestar con el dato
   y la traza del turno tiene que mostrar el evento `conocimiento` con el fragmento.
3. Desde el otro teléfono: «quiero hablar con una persona». Se abre un caso en **Agentes ›
   Casos**, el chat queda en pausa con motivo y el cliente recibe el aviso.
4. **Agentes › Reglas** → crea «pidió precio» con la palabra `precio` y la acción `etiquetar`
   `pidio-precio` → escribe «precio» desde el otro teléfono → la etiqueta aparece en la bandeja.
5. **Agentes › Enrutadores** → activa el horario de atención con el mensaje «estamos cerrados» y
   una franja que ahora esté cerrada → escribe desde el otro teléfono → el aviso sale **una vez**.
6. **Webhooks** → crea uno apuntando a `https://webhook.site/<tu-id>` con todos los eventos →
   escribe desde el otro teléfono → en la página de webhook.site aparece el JSON con
   `X-Ros-Firma`.
7. **Canales › Plantillas** → crea una plantilla `pedido_en_camino` con dos huecos (los botones
   «+ 1» y «+ 2» los ponen solos), estado «aprobada» (esto es un atajo: en Meta tiene que estar
   aprobada de verdad) → en la bandeja, con la ventana cerrada, **Plantilla WA** → sale y queda en
   el hilo.
8. **CRM › Campañas** → nueva campaña con esa plantilla, variables `{{nombre}}, A-123` → previa →
   inicia con ritmo bajo → mira cómo salen y cómo el `webhook.site` recibe `campania.terminada`.
9. **Bandeja** → selecciona tres chats → **Pausar IA** → los tres se pausan; **Etiquetar** `prueba`
   → se suma a las etiquetas que ya tenían.
10. **Panel › Resumen** → los números del día cuadran con lo que acabas de hacer.

**Lo que hay que anotar de cada paso:** si falló, el error exacto y en qué pantalla. Con eso se
abren las tareas de §1 y §2 con nombre y apellidos.

---

## 5-bis. La navegación: de diecinueve iconos a ocho apartados (hecho)

> **Qué cambió.** La barra lateral tenía diecinueve destinos y las pantallas nuevas llegaron
> como una fila de iconos más: Panel, Chat, Bandeja, Plantillas WA, Agenda, CRM, Campañas,
> Analítica, Agentes IA, Enrutadores, Automatizaciones, Casos… Once de ellos se veían sin
> ver más y la barra ya no era un mapa: era una lista de la que había que acordarse. Con todo el
> trabajo de la tanda anterior (plantillas, reglas, enrutadores, casos, conocimiento, cuentas),
> la barra había crecido hasta esconder la mitad de lo que había detrás.

**Ahora la barra tiene ocho entradas y cada una lleva sus pestañas:**

| Entrada | Pestañas | Dirección |
|---|---|---|
| **Chat** | — | `/` |
| **Bandeja** | — (pantalla completa) | `/inbox` |
| **Clientes** | Contactos · Empresas · Embudo · Seguimiento · Plantillas · Campañas | `/crm/...`, `/channels/plantillas` |
| **Canales** | — (conectar WhatsApp o Telegram y ver tus números) | `/channels` |
| **Apps** | — (las herramientas que el agente puede usar) | `/apps` |
| **El agente** | El agente · Lo que sabe · Reglas · A quién responde · Pendientes | `/agentes/...` |
| **Panel** | Resumen · Ventas · Gasto | `/panel`, `/panel/ventas`, `/usage` |
| **Agenda** | — | `/tasks` |

Ocho entradas (Canales y Apps volvieron a la barra porque no se veían
escondidos en Ajustes). Lo que se puede hacer no ha cambiado: ha cambiado
dónde se busca.

**Por qué «Clientes» y no «CRM».** El dueño no habla de CRM: habla de sus clientes. Y todo
lo de WhatsApp —las conversaciones, los contactos, las empresas, el embudo, a quién volver a
escribirle, las plantillas y las campañas— trata de la misma gente, así que vive junto.

**La bandeja va aparte y con pantalla completa.** Son los mensajes de tus clientes: la
pantalla que se abre cien veces al día. Si fuera una pestaña más del bloque de clientes, el
trabajo de leer mensajes competiría en el mismo sitio con el de vender. Por eso `Bandeja` es
un apartado con su propia pantalla, y no una pestaña.

**Las palabras del dueño, con la técnica entre paréntesis.** «Lo que sabe» (conocimiento),
«A quién responde» (enrutadores), «Pendientes» (casos), «Gasto» (consumo), «Avisos a otros
sistemas» (webhooks). El nombre técnico se puede buscar; la palabra de siempre se entiende.

**Lo técnico se escondió en Ajustes.** WhatsApp y Telegram, las cuentas conectadas, las apps,
las guías y los avisos a otros sistemas están en **Ajustes › Cuentas y conexiones**, con la
miga de pan para volver. Son pantallas que se tocan una vez; no tenían que competir con las
de todos los días. Cada una lleva arriba su miga («Ajustes › Cuentas y conexiones») para
que se sepa de dónde se vino.

**El buscador (⌘K o Ctrl+K).** Es lo que de verdad quita la necesidad de memorizar el mapa:
escribes «plantilla», «gasto» o «campaña» y aparece la pantalla con su apartado. Hay un
índice de pantallas con sinónimos en español (`web/src/lib/buscador.ts`) y el diálogo se
mueve con las flechas, se abre con Enter y se cierra con Escape. El botón de la lupa está
en la barra y también en el menú de móvil.

**Las direcciones viejas siguen vivas.** `/plantillas`, `/automatizaciones`, `/enrutadores`,
`/cuentas`, `/conocimiento`, `/casos`, `/analitica`, `/campanas`, `/ventas` y compañía
redirigen a su sitio nuevo (`rutasViejas`, en `web/src/lib/navigation.ts`): quien tenga una de
esas direcciones escrita —en un chat, en un documento, en un enlace— llega igual a la pantalla.
Las tablas nuevas de la bandeja (`/bandeja/plantillas`) no cambian de sitio.

**De paso se arregló el 404 que se pintaba encima.** La lista de «esto es una pantalla» era una
copia de la barra y se había quedado corta: `/plantillas` pintaba la pantalla de plantillas Y
ADEMÁS el «esta página no existe» encima. Ahora la lista sale de los propios destinos
(`esRutaDeNavegacion`), así que añadir una pantalla nueva es añadirla a la lista.

## 5-ter. El diseño de las pantallas nuevas (hecho)

Las seis pantallas de esta tanda (plantillas, reglas, conocimiento, cuentas, casos, enrutadores)
venían con su propia copia de la misma maqueta: una tarjeta con el mismo borde, el mismo ancho
de 900px y el mismo fondo. **El fondo era `var(--card)`, un token que no existe en el tema**, así
que las cajas salían transparentes; y el texto de apoyo usaba una clase `.muted` que tampoco
estaba definida en ningún sitio, de modo que se pintaba como cuerpo de texto normal (negro,
16px) en mitad de una pantalla de 13px.

**Lo que hay ahora:**

- Un sistema visual compartido (`web/src/pages/paginas.css`): cabecera con título y bajada,
  tarjetas (`.panel`), lista de fichas (`.ficha`), insignias de estado (`.insignia`), estados
  vacíos (`.vacio`) y las opciones con su explicación (`.opciones`). Las seis pantallas usan las
  mismas piezas, para que el ojo no tenga que aprender una forma nueva cada vez.
- El token `--card` existe (`--surface`), y `.muted` está definida en `styles.css`: las tres
  pantallas que ya la usaban (agentes, agenda y ventas) también salen bien.
- Los huecos de una plantilla se ven como una etiqueta con su número (`1`, `2`) y no como
  `{{1}}` en mitad de una frase. El formulario trae botones «+ 1», «+ 2», «+ 3» que meten el
  hueco en el punto del cursor, y una previa a la izquierda con el texto tal y como lo verá el
  cliente.
- Los estados de la interfaz se escriben como los escribe una persona: «Abierto», «En curso»,
> «Resuelto», «Aprobada», «Borrador». Antes se veían los valores crudos de la base
> (`abierto`, `en_curso`, `aprobada`).
- Los textos se reescribieron: cada pantalla dice qué es, qué pasa si no hay nada y qué hacer
> después. La copia va en segunda persona y sin jerga de la base de datos.

**Tres huecos que también se taparon al mirar las pantallas:**

- **Agentes** abría en blanco con la mitad de la pantalla vacía («Elige un agente…»). Ahora
  se abre el primero que hay: la pantalla es lista + detalle, y el detalle vacío no le decía
  nada a nadie. El que no encuentra nada (no hay agentes) recibe un texto que explica qué es
  un agente, no una pista de un desplegable.
- **Casos** mostraba dos cajas vacías compitiendo por el espacio —«No hay casos con este
  filtro» a la izquierda y «Elige un caso» a la derecha—. Ahora hay una sola, centrada, que
  explica qué es un caso y cuándo aparece.
- **Enrutadores**: los días de la semana salían en columna, uno debajo de otro, y parecían
  un desplegable roto; y la zona horaria era un campo de texto donde una mayúscula de más
  descuadraba el horario. Ahora los días van en fila y la zona es una lista.

**Lo que NO se hizo (y sigue en la lista):** las pantallas nuevas no tienen todavía pruebas de
interfaz (no hay Playwright en este repositorio), y no se ha mirado la bandeja con mil
conversaciones. Eso está en §3.4 y §3.7.

---

## 5-quater. El mapa del agente y las rutas calladas (hecho)

**El agente se contradecía con la pantalla.** El prompt que le dice a Rous dónde está cada
cosa (`backend/interno/servicios/prompt/interfaz.md`) era de la era de los iconos: mandaba a
«Canales» a conectar WhatsApp, decía que «Ventas» era un apartado y no conocía la bandeja,
ni el bloque del agente, ni las plantillas, ni las cuentas. El dueño preguntaba «¿dónde
conecto WhatsApp?» y Rous contestaba una ruta que ya no existía: justo lo contrario de
entendible.

**El mapa se reescribió con la interfaz de hoy:** los seis apartados, las pestañas de cada
uno, dónde se conecta cada canal, dónde están las plantillas, qué es la agenda y que el
buscador (⌘K) encuentra cualquier pantalla. También se corrigieron los mensajes que salen
sueltos: la conexión de Telegram, la vinculación del bot y los avisos de error ya no
mandan a «Canales» (el texto de `agente.go` y de `telegram.go`).

**Tres rutas que se rompían en silencio:**

- `/channels/cuentas` pintaba su pantalla y **encima** el aviso de «esta página no existe»:
  la dirección no estaba en la lista de rutas conocidas.
- `/crm/secuencias` (Seguimiento) pintaba el **embudo**: el área lo llamaba «seguimiento» y la
  pantalla de dentro «secuencias», y nadie traducía de uno a otro.
- `/memory` (la capa que se abre encima del chat) se llevaba el mismo aviso, por no ser una
  pantalla.

**Comprobación:** un barrido por las 38 direcciones (las seis áreas, sus pestañas, las
direcciones viejas y las de detalle) en la web de producción: ninguna pinta «esta página no
existe», y cada una enseña su título.

---

## 5-quinquies. Fuera los números que solo entiende un técnico (hecho)

**Lo que sobraba.** La pantalla de un agente tenía tres campos que un dueño no
puede poner bien: **Temperatura** (0 a 2), **Pasos por turno** (1 a 40) y **Tope de
tokens por turno**. El primero hace que el agente conteste más o menos igual de
maquinal; el segundo lo corta a media respuesta si está bajo; y el tercero, además,
**no se aplicaba en ningún sitio**: se guardaba y nadie lo miraba.

**Ahora no están.** El backend los pone siempre con valores que funcionan
(`TemperaturaPorDefecto = 0.7`, `MaxPasosPorDefecto = 8`), escritos en un solo
sitio y con su porqué al lado. La interfaz ya no los manda: cada versión guardada
arranca con los valores por defecto, sin que el dueño tenga que tocarlos.

**De paso, las pestañas del editor hablan como se habla en la casa:** Instrucciones
(antes «Prompt»), Lo que puede usar (antes «Herramientas»), Guías (antes
«Habilidades»), Lo que puede citar (antes «Conocimiento»), Cuándo lo activan
(antes «Disparadores»), Pasar a una persona (antes «Handoff») y Gasto (antes
«Presupuesto»).

**Otros cambios de la misma pasada:**

- Las herramientas y las guías se leen por su descripción, con el nombre interno
  debajo y no encima.
- Los estados sueltos de la base (`done`, `failed`) se traducen: «Contestada»,
  «Sin respuesta».
- «Ejecuciones» es ahora «Últimas conversaciones», y el consumo del mes dice
  «N respuestas · X USD», sin tokens ni vueltas.
- Un error de la base de datos ya no sale tal cual en la pantalla de Gasto: el motivo
  técnico se queda en el registro y el dueño ve una frase.

---

## 5-sexies. Los textos, en palabras del dueño (hecho)

Un recorrido por todas las pantallas buscando lo que un dueño no entendería:
jerga, valores crudos de la base y frases que suenan a otra cosa.

**Plantillas (WhatsApp)**

| Antes | Ahora |
|---|---|
| Nombre en Meta — «Con este nombre se verá en el panel de Meta: pedido_en_camino…» | Nombre de la plantilla — «Es el nombre que verás en el aviso de WhatsApp. Solo admite minúsculas, números y guion bajo, sin espacios ni tildes: por eso parece un código» |
| Categoría | Para qué sirve |
| Estado — «Lo marcas tú a mano. Meta es quien aprueba de verdad.» | En qué punto está — «Solo se marca como «Aprobada» cuando WhatsApp ya la aprobó» |
| Cuerpo | Texto del mensaje |
| «Plantilla WA» (en la bandeja) | «Plantilla» |
| La categoría en la lista: `utility`, `marketing` (valor crudo) | Utilidad, Marketing |

**Guías (Ajustes › Cuentas y conexiones › Guías)**

- Cada guía con su nombre en castellano: «Documentos y archivos», «Finanzas del
  negocio», «La bandeja de WhatsApp», «Atención al cliente»… El identificador
  (`business-finance`) es el que usa el agente y no se toca; en pantalla sale el
  otro (`web/src/shared/guias.ts`).
- Fuera el «2.2 k» (los caracteres de la guía), que no le dice nada a nadie.
- Las descripciones sin comillas de código y con las referencias a otras guías
  en castellano: «Usa «Finanzas personales» para registros del hogar».
- «sin gastar contexto» → «sin cargárselo todo de golpe».

**Embudo y ventas**

- La moneda con su nombre: «· en soles», no «· PEN» (`nombreDeMoneda`).
- «Vacia» → «Vacía»; el tipo crudo de cada etapa ya no sale al lado.
- El alta de negocio: «De que va» → «De qué va», «Instalacion de camaras» →
  «Instalación de cámaras», «Valor (PEN)» → «Valor (en soles)», «El jid del
  chat» → «El teléfono de quien escribe».
- Fuera los botones a Seguimiento, Campañas y Reportes: esos sitios ya son
  pestañas de la barra de arriba, y desde el embudo parecían otra cosa.

**Otros**

- Zonas horarias por su ciudad («Lima», no «America/Lima») y el país en
  castellano («Perú», no «Peru»).
- «turnos» → «respuestas», «casos» → «pendientes», «Ejecuciones» → «Últimas
  conversaciones».
- El filtro de la bandeja «IA» → «Del agente».
- La ficha del contacto ya no enseña el identificador interno
  (`51987654321@s.whatsapp.net`), sino el número.
- La firma de los webhooks explicada sin «HMAC-SHA256».
- Tildes que faltaban: «Teléfono», «Pidió», «campaña», «Cómo le dices tú».

---

---

## 5-septies. Los seis apartados de «Clientes», probados (hecho)

Se abrió el apartado en producción y se probó cada pestaña como la usaría el
dueño: crear, buscar, filtrar, asignar, mover, anotar, inscribir, pausar,
posponer, saltar, cancelar y borrar.

**Cuatro fallos reales, arreglados**

1. **Desde la ficha de un negocio no se podía cambiar de etapa**: el
   desplegable «Mover a…» salía vacío porque el backend mandaba la ficha sin
   las etapas del embudo. Ahora ofrece Contactado, Propuesta, Ganado y Perdido.
2. **La lista de contactos enseñaba el identificador interno**
   (`51987654321@s.whatsapp.net`) en vez del número.
3. **Valores crudos de la base**: «abierto», «hecha», «origen manual» y el
   identificador del cliente en la lista del embudo. Ahora: «En curso»,
   «Hecha», «a mano» y el número.
4. **Letras sueltas en los días** de la secuencia («L, M, X, J, V»): ahora
   «Lun, Mar, Mié, Jue, Vie, Sáb, Dom». Y la zona horaria, en su ciudad
   («Lima», no «America/Lima»).

**De paso**

- Los mensajes que no son texto («[audio]», «[video]», «[sticker]») salen
  como «Nota de voz», «Vídeo» y «Figurita», en la lista de contactos, en la
  bandeja y en los pendientes.
- Sin «jid» en las campañas: «un teléfono por línea».
- El aviso que apuntaba a «Ventas → Seguimiento» (una sección que ya no
  existe) dice «Clientes → Seguimiento».

**Limpieza**: todo lo que se creó para probar (empresa, dos negocios,
secuencia, inscripción, plantilla, campaña y un contacto de mentira) se borró
después.

---

---

## 5-octies. «El agente» y sus cinco pestañas, probados (hecho)

Se abrieron las cinco pestañas en producción y se probó cada acción: crear
agente, escribir instrucciones, guardar versión, publicar, probar, archivar;
añadir una fuente de conocimiento, prepararla y buscarla; crear, corregir,
encender, apagar y borrar una regla; el horario de atención y los enrutadores
con sus reglas.

**Tres fallos reales, arreglados**

1. **«Archivar» un agente daba error 500.** La tabla de agentes solo admitía
   los estados «activo» y «pausado», pero archivar guarda «archivado»: la
   base lo rechazaba. Nueva migración (`0050_agente_archivado.sql`) que
   admite el estado archivado. El agente archivado sigue en la lista, con su
   insignia, y se puede volver a activar.
2. **Una regla creada no se podía corregir**: solo crear, encender/apagar y
   borrar. Ahora hay «Corregir», que carga la regla en el formulario, y el
   backend acepta nombre, palabras, acción y valor.
3. **El horario de atención no se podía activar**: el backend lo pide, pero la
   pantalla no lo decía y el botón rebotaba con un error. Ahora la pantalla
   avisa («hace falta el mensaje de fuera de horario») y el botón de guardar
   queda apagado hasta que haya mensaje.

**En palabras del dueño**

- El modelo: 473 modelos con nombre de código en una lista abierta. Ahora se
  dice con cuál contesta («ahora contesta con el que tengas elegido en
  Ajustes») y la lista queda guardada detrás de «Usar otro modelo».
- «Indexar» → «preparar», «fragmento» → «parte», «[K1]» → «Cita 1».
- Los días en una sola letra (L, M, X, J, V) → Lun, Mar, Mié, Jue, Vie, Sáb,
  Dom (en reglas y en enrutadores).
- Los números del agente con nombre: «0 chats · 0 respuestas · 0.00 USD», y el
  estado con mayúscula (Pausado, Archivado).
- «Prioridad» del enrutador → «Orden», con la explicación de qué hace.
- El dinero del mes con dos decimales (0 USD, no 0.0000 USD).
- «Pendientes»: el estado vacío y los avisos hablan de pendientes, no de
  casos.
- «Abrir un caso para una persona» → «Pasar a una persona».

**Limpieza**: el agente de prueba, la fuente, la regla, el enrutador y su
regla se borraron; el horario de atención quedó como estaba (desactivado).

---

---

## 5-novies. «Guardar cambios» y ya: fuera el apartado de versiones (hecho)

**El encargo:** «no entiendo lo de El agente, ¿qué necesidad hay de ese
apartado de versiones? ¿Es necesario? ¿Por qué no simplemente poner Guardar
cambios y ya?».

**Qué era ese apartado**

Guardar creaba una copia del agente (un «borrador») y los chats seguían
hablando con la copia anterior hasta que se apretara «Publicar». La lista de
versiones existía para poder volver a una anterior. Para el dueño eran tres
conceptos («borrador», «sin publicar», «en vivo») y un paso que se podía
olvidar: el clásico «cambié esto y no pasa nada».

**Lo que hay ahora**

- **«Guardar cambios» guarda y deja en uso lo guardado.** Los chats lo usan
  enseguida. No hay botón de «Publicar» que se pueda olvidar.
- **Fuera el apartado de versiones** y toda su lista: números de versión,
  «Sin publicar», «Copiar al borrador», «Publicar», «Volver a esta».
- **«Deshacer el último cambio»**, como el deshacer de un editor de texto:
  vuelve al cambio anterior. Esa era la única cosa útil que hacía la lista.
- **«Probar» prueba lo que tienes escrito**, aunque todavía no lo hayas
  guardado: el backend acepta el texto escrito y, si el agente no tiene nada
  en uso todavía, prueba igual.
- El editor se abre con **lo que está en uso**, no con un borrador suelto.
- Los borradores sueltos se borran al guardar: no quedan medias verdades.
- En la lista, «En uso por los chats» en vez de «Versión 1 en vivo».
- Sin jerga en lo demás: «1 herramientas» → «1 herramienta», «Guardada en
  Ejecuciones para compararla con otra versión» → «Se guarda aparte para que
  puedas compararla», y las últimas conversaciones ya no enseñan el número
  de versión.

**Un fallo que salió al probarlo**

El detalle del agente nunca traía la versión que estaba en uso, así que el
botón de deshacer (y antes el de «volver a la que está en vivo») nunca
aparecían: el editor no sabía qué estaban usando los chats. Arreglado en el
backend (`PorID` carga ahora la versión publicada).

**Pruebas (en producción)**: guardar deja en uso lo guardado; deshacer vuelve
al cambio anterior y se puede repetir; deshacer sin nada atrás avisa «no hay
ningún cambio anterior que deshacer»; probar sin guardar no cambia lo
guardado; el apartado de versiones no aparece y no quedan restos de la jerga.

---

---

## 5-decies. Fuera lo redundante de WhatsApp (hecho)

**El encargo:** «verifica que cosas más son redundantes para quitarlo, con
tema del whatsapp». Y el aviso después: «no quites lo demás».

**Lo que estaba duplicado y se quitó**

1. **Dos pantallas para los números de WhatsApp.** «WhatsApp y Telegram»
   (conectar el número) y «Cuentas conectadas» (ver los números) eran dos
   pantallas del mismo asunto, con datos de dos fuentes distintas. Ahora hay
   una sola, **«Canales»**: los canales y los números enlazados, en el mismo
   sitio. El alta a mano (la que pedía el `phone_number_id`) queda escondida
   detrás de «Añadir una cuenta a mano», porque la cuenta se registra sola
   cuando llega el primer mensaje.
2. **El QR viejo de WhatsApp.** El backend tenía dos formas de enlazar el
   número: `/api/vinculacion/*` (la vieja, que ya nadie pedía) y
   `/api/channel-settings/whatsapp/pairing` (la que usa la pantalla). Fuera la
   vieja.
3. **«Cuentas conectadas»** como entrada propia de Ajustes: era lo mismo, con
   otro nombre.

**Lo que volvió (porque no era cosa de WhatsApp)**

- **Canales y Apps están en la barra lateral**, no escondidos en Ajustes. La
  barra tiene **ocho entradas**: Chat, Bandeja, Clientes, Canales, Apps, El
  agente, Panel y Agenda. Es lo que el dueño pidió: que se vean notables.
- **La navegación «clásica» y el interruptor `CRM_SUITE`** volvieron a su
  sitio. Solo se activan si se apaga la suite, pero quitarlos era quitar
  cosas que no tocaban con el WhatsApp.
- **Las pantallas viejas** (`/ventas`, `/analitica`, `/campanas`,
  `/secuencias`) vuelven a estar montadas en sus direcciones, con la
  redirección hacia donde viven ahora.
- **Ajustes, en español**: Pet → Mascota, Notifications → Notificaciones,
  Models → Modelos, Voice & audio → Voz y audio, Memory → Memoria,
  Privacy & data → Privacidad y datos, Session → Sesión. (Esto no es quitar
  nada: es ponerle el nombre en el idioma del dueño.)

**Lo que el asistente dice**: el mapa de la interfaz y los mensajes de
Telegram mandan a **«Canales»**, que es como lo llama el dueño.

**Pruebas (en producción)**: las pantallas cargan sin errores; la barra tiene
ocho entradas; `/channels` y `/channels/cuentas` muestran lo mismo; en el
buscador (⌘K) «canal» y «whatsapp» devuelven el apartado Canales; Canales y
Apps ya no llevan las migas de «Ajustes» (Guías y Avisos sí, porque siguen
dentro de Ajustes).

**Queda por decidir (no se tocó)**: quedan **42 rutas del backend que la web
ya no pide** (las del historial viejo, `/api/agente/*`, `/api/estado`,
`/api/eventos`, `/api/dev/entrar`, `/api/salud`, algunas de apps y de
tareas). No se quitaron porque alguna puede estar usándose desde un script o
un cron fuera de la web, y eso no se ve desde aquí. Si el dueño dice que no,
se borran en otra pasada.

---
## 5-undevies. Todo lo de WhatsApp, para una pyme (hecho)

**El encargo:** «debido a que Rous está concentrado a pymes pequeñas y
medianas, como que tenga para poner varios números/cuentas es lo de menos,
corrige ello y quitarlo correctamente (me refiero a todo lo de whatsapp)».

**Lo que sobraba**

1. **La pantalla «Los números que tienes»**: una lista de cuentas de canal,
   un contador («0 cuentas») y un formulario de alta a mano con proveedor,
   nombre, teléfono y `phone_number_id`. Para un dueño con un solo número,
   eso es una pantalla de catálogo de una tienda de una persona.
2. **Las rutas que solo existían para esa pantalla**: `POST /api/cuentas` (alta
   manual), `DELETE /api/cuentas/{id}` (borrar cuenta) y
   `GET /api/cuentas/proveedores`. Se van con la pantalla: la cuenta del canal
   se registra sola en cuanto entra el primer mensaje.
3. **La pregunta del número al vincular WhatsApp**: «Número de bot aparte» o
   «usar mi propio número», más el campo «Tu número personal de WhatsApp…
   Solo este número puede dar órdenes».

**Lo que se hizo**

- **Una sola pregunta** al vincular: «¿Por dónde te escriben tus clientes?» →
  **Al número de mi negocio** (Rous ✨ les responde por ese número) o **A mi
  WhatsApp personal** (hablas con Rous ✨ en «Mensaje a ti mismo»).
- **Fuera el campo del número personal.** El backend lo guardaba (campo
  `numero_permitido`) y **no lo usaba para nada**: la promesa de «solo este
  número puede dar órdenes» no era verdad. Ahora el aviso de riesgo dice la
  verdad: «Rous ✨ escribe solo a este número».
- **El número enlazado se ve en la tarjeta de WhatsApp** («Tu número:
  5199…»), no en una lista aparte.
- **El selector de transporte, en una línea**: si lo único que hay es el QR,
  se dice «Rous ✨ entra por tu teléfono: un código QR y ya está» y la API de
  Meta queda a un clic («Prefiero la API oficial de Meta»), en vez de un botón
  de radio apagado con un motivo técnico.
- Ajustes y el buscador (⌘K) dicen «Conectar tu WhatsApp (con un código QR) o
  Telegram» y el mapa del asistente avisa de que **no le hable al dueño de
  cuentas, de varios números ni de paneles de cuentas**.

**Pruebas (en producción)**: la pantalla Canales no dice «cuenta» ni «número»
en ninguna parte; el diálogo de vinculación sale sin campos de número; las
pantallas cargan sin errores; `GET /api/cuentas` sigue funcionando (lo usa el
filtro de la bandeja) y las rutas dadas de baja ya no existen.

**Queda pendiente (no es de esta pasada)**

- **El dueño no se reconoce como tal en el modo «número de mi negocio».** El
  campo del número permitido nunca se comprobó, así que si el dueño escribe
  desde su móvil al número de su negocio, Rous ✨ lo trata como a un cliente
  más. Si algún día se quiere, hay que implementar ese filtro en la ingesta
  (y no solo guardarlo en la base).

## 5-duodecies. «Enrutador» no le dice nada a nadie (hecho)

**El encargo:** «en este apartado a qué se refiere con enrutador?».

**La respuesta**: un enrutador era un grupo de reglas que decide qué agente
contesta cada conversación (si el cliente dice estas palabras o lleva esta
etiqueta, lo contesta este agente; si dos reglas se cumplen, gana la de
número más alto). Funcionaba, pero la palabra no significaba nada fuera del
código, y el texto mezclaba las dos cosas: la pestaña se llamaba «A quién
responde» y dentro se hablaba de «enrutadores».

**Lo que se hizo**

- Un enrutador pasó a llamarse **reparto**: «Nombre del reparto», «No hay
  repartos», «Este reparto todavía no tiene reglas».
- Se explican de entrada, en una frase: «Un reparto es un grupo de reglas: si
  el cliente dice alguna de estas palabras, o lleva esta etiqueta, lo contesta
  este agente. Si dos reglas se cumplen a la vez, gana la de número más alto».
- «Si no encaja nada» → «Si no cumple ninguna regla». «Sin agente de caída» →
  «Que conteste el de por defecto».
- El horario decía «manda sobre los enrutadores»; ahora: «manda sobre todo lo
  de abajo: si está cerrado, no se aplica ninguna regla».
- El motivo de pausa que aparece en la bandeja («La IA no responde aquí: …»)
  decía «enrutador: a una persona»; ahora: «una regla pidió que atienda una
  persona».
- Los mensajes de error del backend: «ese reparto no existe», «el reparto
  necesita un nombre», «los repartos no están configurados».
- El buscador (⌘K) también encuentra la pantalla con «reparto».

---

## 5-trececes. Fuera el sistema de cuentas de canal: un solo número (hecho)

**El encargo:** «lo de tener solo un número y cuenta lo hiciste?».

**La respuesta corta:** en la pantalla, sí. Pero quedaba una parte por dentro
que no se veía: la tabla de cuentas de canal, la columna de la cuenta en cada
conversación y el filtro «Filtrar por cuenta» de la bandeja.

**Lo que se comprobó antes de tocar nada**

En la base de datos de producción: **0 cuentas y 0 conversaciones con cuenta
asignada de 221**. La tabla estaba vacía y ningún chat tenía cuenta: el dueño
tiene un número, y el sistema de cuentas nunca llegó a usarse. Lo que parecía
«varios números» era andamiaje, no trabajo de fondo.

**Lo que se quitó**

1. **La tabla `canal_cuentas` y la columna `conversations.cuenta_id`**
   (migración `0051_sin_cuentas.sql`). La columna va primero, porque hace
   referencia a la tabla.
2. **El servicio, el repositorio y el controlador de cuentas**: ya no existe
   `GET /api/cuentas` ni su alta manual ni su borrado. La ingesta ya no liga
   cada chat a una cuenta.
3. **El filtro por cuenta de la bandeja** y el parámetro `?cuenta=` de la URL.
   (La URL con el parámetro sigue respondiendo, pero ya no filtra nada.)

**Lo que se queda**

- **El número enlazado se ve en la tarjeta de WhatsApp**: «Tu número:
  5199…». Es el único sitio donde el dueño necesita ver su número.
- **El chat de Telegram y el de WhatsApp** siguen siendo dos canales, pero no
  son «cuentas»: son por dónde te escriben.

**Pruebas (en producción)**: `/api/cuentas` responde 404; la tabla y la columna
ya no existen en la base de datos; la bandeja carga sin el filtro y con sus
contadores; ninguna pantalla falla.

---

## 5-cuatorceces. El Panel sin la pestaña «Gasto» (hecho)

**El encargo:** «en Panel, quita lo de Gasto, pienso que es innecesario».

**Por qué era redundante**: el **Resumen** del Panel ya enseña lo que costó
(por agente y por modelo, y el total). La pestaña «Gasto» repetía esos
números en otra pantalla.

**Lo que se hizo**

- El Panel se queda con **Resumen** y **Ventas**.
- La pantalla **no se borra**: hacen falta dos cosas que no están en ninguna
  otra parte —el aviso de «has llegado a tu límite mensual de gasto» (que
  ofrece subirlo o quitarlo) y el **registro de lo que respondió Rous con de
  dónde salió cada dato**, donde está el «exportar» y donde se quita lo que la
  IA aprendió. Ahora es una pantalla suelta en `/usage`, con sus migas para
  volver al Panel y una frase que la explica: «Cuánto costó este mes y todo lo
  que respondió Rous ✨, con de dónde salió cada dato».
- **Fuera del buscador (⌘K)**: si se busca «gasto», aparece el **Resumen**,
  que es donde están los números.
- El **mapa del asistente** apunta al Resumen para lo del gasto.
- El enlace del chat que aparecía al llegar al límite mensual ahora dice
  «Gasto» (que es como se llama la pantalla), no «Uso».

**Pruebas (en producción)**: el Panel enseña solo Resumen y Ventas; `/usage`
sigue funcionando con sus migas; ⌘K con «gasto» devuelve el Resumen; ninguna
pantalla falla.

---


## 5-quindecies. Botón para eliminar un agente (hecho)

**El encargo:** «en el agente, pon un boton para eliminar un agente» y «quita
eso de *Gasto de hoy: 0.00 de 2.00 USD · queda margen*, ese texto es
innecesario».

**El texto que sobraba**: la línea del gasto del día estaba encima de la lista
de agentes, en un tamaño diminuto, y repetía una información que ya está en la
pestaña **Gasto** del propio agente y en el **Resumen** del Panel. Fuera.

**El botón que faltaba**: antes solo se podía **archivar** un agente (que lo
retiraba pero lo dejaba en la base) y el agente archivado ya no se podía ni
editar ni recuperar: era un callejón sin salida.

**Lo que se hizo**

- **Eliminar** aparece junto a «Archivar» en el editor del agente, con una
  pregunta antes («¿Eliminar «Rous»?») que dice qué se borra (sus
  instrucciones, sus reglas y lo que aprendió), qué se queda (los chats) y que
  **no se puede deshacer**. Ruta nueva: `POST /api/agentes/{id}/eliminar`.
- Lo que se borra de verdad: el agente, sus versiones, sus reglas y la memoria
  que escribió. Los chats y las respuestas que atendió se quedan, ya sin
  agente (lo hace la base de datos sola).
- **La cuenta nunca se queda sin quien conteste**: si se borra el agente que
  estaba «Por defecto», otro de los que quedan pasa a serlo y, si no queda
  ninguno, se crea un **Rous nuevo** (vacío) para que los chats sigan
  contestando. La interfaz avisa de eso.
- **Archivar el agente de por defecto está rechazado** (sale un 409 con «este
  es el agente de por defecto: pásalo en pausa si no lo quieres usar»): antes
  archivalo lo dejaba, en silencio, sin agente por defecto y con la cuenta
  respondiendo con el Rous de siempre, sin las instrucciones del dueño. Para
  eso está «Pausar».
- **Un agente archivado se puede volver a activar** (elegir «Activo» en su
  estado): antes no se podía.
- **«Ponerlo por defecto»** para cambiar qué agente contesta los chats.
- El **mapa del asistente** cuenta esto, y se corrigió una nota old que mandaba
  Canales y Apps solo a Ajustes (ya están en la barra lateral).

**Limpieza en la cuenta del dueño**: el agente de prueba que había sobrado
(«agent») se borró con el botón nuevo; «Rous» volvió a estar activo y de
por defecto (estaba archivado por una prueba anterior).

**Pruebas**: en producción, eliminar un agente (201 → «ok») deja la cuenta con
un agente que conteste; el botón aparece siempre; el diálogo explica; la línea
del gasto de hoy ya no está; CI en verde (se arregló de paso una prueba que no
compilaba y tres que estaban rojas).

**Ajuste después** («mejor quita ello, ya que el usuario se podría
confundir»): la ficha de cada agente en la lista también enseñaba el gasto del
mes («0.00 USD» mientras no se ha usado nada). Fuera también: la ficha queda
con chats y respuestas, y el gasto se sigue viendo en la pestaña «Gasto» del
propio agente y en el Resumen del Panel, donde sí tiene contexto.
Commit `387cd0b`.

---


## 5-sedecies. El agente propone los huecos de una plantilla (hecho)

**El encargo:** «ok, haz ello» — la idea que salió de la conversación sobre
plantillas: que Rous ✨ **proponga la plantilla ya rellena** leyendo la
conversación, y que el dueño solo revise y mande.

**La regla de oro**: el agente nunca manda una plantilla por su cuenta. Lo que
propone queda editable en los campos de siempre, y el botón de enviar es del
dueño. Un mensaje de WhatsApp no se puede retractar, y un valor inventado
(«castración» en vez de «vacunación») le cuesta la reputación a tu número.

**Lo que se hizo**

- En la **Bandeja**, al elegir una plantilla en el diálogo de «Plantilla», Rous
  ✨ lee los últimos 30 mensajes del chat y propone el valor de cada hueco.
  Encima de los campos aparece una línea: «Relleno con lo que leyó del chat.
  Revísalo antes de enviar».
- **Lo que no aparece en la conversación queda vacío** (el modelo no inventa
  nada) y lo llena el dueño. Lo que el dueño ya escribió no se pisa.
- Botón **«Que Rous ✨ los rellene»** para repetir la lectura (por si cambió de
  plantilla o quiere otra pasada).
- Si el agente está apagado o el modelo no contesta, el diálogo lo dice en una
  línea y todo sigue funcionando a mano, como antes. Ruta nueva:
  `POST /api/bandeja/{jid}/plantilla/sugerencia`.
- El **mapa del asistente** lo cuenta, para que no se contradiga con la
  pantalla.

**Pruebas (en producción)**: en el chat de pruebas, elegir
`recordatorio_cita` rellenó los tres huecos con lo que decía la conversación,
editables y con la nota de revisión; en un chat sin datos útiles, los tres
huecos quedaron vacíos (sin inventar); con una plantilla que no existe, error
claro y sin romper nada. CI en verde. No se mandó ningún mensaje de prueba a
nadie.

---

## 5-septiesdecies. Fuera la pestaña «Plantillas» de Clientes (hecho)

**El encargo:** «quita el apartado de plantillas». Venía del análisis honesto
que se pidió sobre las pestañas de Clientes: para el dueño de una pyme con un
solo número de WhatsApp, una pestaña propia de plantillas es un rincón que no
se visita. Las plantillas importan solo en un momento: cuando la ventana de 24
horas cerró y toca mandar una, y eso pasa **en la Bandeja**.

**Lo que se hizo**

- Clientes queda con **cinco pestañas**: Contactos, Empresas, Embudo,
  Seguimiento y Campañas. La pestaña salió de la barra y del buscador (⌘K),
  así que ya no hay camino de navegación hacia ella.
- La pantalla y su ruta (`/channels/plantillas`) **siguen existiendo**: quien
  tenga un enlace viejo llega igual, y las plantillas se siguen usando en la
  Bandeja (para elegir y enviar) y en las Campañas (para elegir el mensaje),
  que cargan del mismo catálogo por API. Nada de esto cambió en el backend.
- El mapa del asistente se actualizó para que Rous ✨ ya no mande al dueño a
  «Clientes → Plantillas»: ahora explica que las plantillas se usan desde la
  Bandeja al enviar, y que ahí mismo él propone los valores de los huecos.

**Pruebas**: `npx tsc --noEmit` y `npm run build` en verde; la pestaña dejó de
aparecer en la barra de Clientes y en ⌘K; abrir `/channels/plantillas` a mano
sigue mostrando la pantalla (enlace directo intacto); la Bandeja y las
Campañas siguen listando las plantillas de Meta. No se mandó ningún mensaje
de prueba a nadie.

---

## 5-octiesdecies. La API oficial de Meta se marca al elegirla (hecho)

**El encargo:** el reporte de un bug en «Conectar WhatsApp»: al pulsar
«Prefiero la API oficial de Meta» y luego el radio de la API, no se marcaba —
seguía marcado «Teléfono vinculado (QR)» y parecía que la opción no se podía
seleccionar.

**La causa:** sin credenciales de Meta guardadas, elegir la API no cambia el
transporte todavía (el cambio real ocurre al guardar las credenciales y
validarlas), pero la pantalla no reflejaba la elección: el radio seguía en el
QR.

**Lo que se hizo:** la elección ahora se ve al instante. Pulsar «Prefiero la
API oficial de Meta» (o el radio de la API) marca esa opción y abre el
formulario de credenciales debajo; el transporte activo en el servidor sigue
siendo el QR hasta que se guardan. Volver a marcar «Teléfono vinculado (QR)»
cierra el formulario y regresa a la vista del código QR. Al guardar las
credenciales, el formulario se cierra y el transporte queda cambiado.

**Pruebas (en producción)**: abrir el diálogo de Canales, pulsar «Prefiero la
API oficial de Meta» → radio de la API marcado y formulario visible;
pulsar el radio del QR → regresa a la vista del código QR. tsc y build en
verde, CI en verde. No se guardó ninguna credencial ni se conectó nada.

---

## 5-noviesdecies. Fuera la pestaña «Gasto» del agente (hecho)

**El encargo:** «del agente quita el apartado de gasto, lo veo innecesario».

**Lo que se hizo:** el editor del agente queda con siete pestañas:
Instrucciones, Modelo, Lo que puede usar, Guías, Lo que puede citar, Cuándo lo
activan y Pasar a una persona. El tope de seguridad por respuesta sigue
existiendo en el backend y se envía igual al guardar (lo que haya guardado no
cambia); el gasto del agente se sigue viendo en el Resumen del Panel. El mapa
del asistente actualizado.

**Pruebas (en producción)**: la barra del editor muestra siete pestañas y «Gasto»
no está; tsc y build en verde; CI en verde. No se cambió ninguna
configuración.

---

## 5-duodevicies. Fuera la pestaña «Lo que puede usar» del agente (hecho)

**El encargo:** tras pedir el análisis — «ok, hazlo: quita esa pestaña visible.
Que el agente, dependiendo de lo que necesite, utilice lo que quiera».

**Por qué:** era el permiso fino por herramienta interna, escrito para un
ingeniero de prompts («devuelve el nombre exacto y el esquema exacto»,
identificadores como `app_tool` y `ask_user`), con una lógica invertida (sin
marcar nada = casi todo permitido). El dueño no tiene ese concepto en la
cabeza y al marcar casillas «para activarlas» podía dejar al agente medio
manco sin entender qué rompió. La pantalla de Apps ya le muestra, en su
vocabulario, qué está conectado y qué hace.

**Lo que se hizo:** el editor queda con **seis pestañas**: Instrucciones,
Modelo, Guías, Lo que puede citar, Cuándo lo activan y Pasar a una persona.
Por debajo no se quitó nada: la lista de herramientas permitidas se guarda
siempre vacía («todas las que hay», que era como estaba Rous), así el agente
usa lo que la conversación necesite — mandar WhatsApp, agendar, crear
documentos, lo que sea. El catálogo interno y la API siguen intactos para
quien construye.

**Pruebas (en producción)**: la barra del editor con seis pestañas y sin «Lo
que puede usar»; la versión guardada de Rous sigue con `herramientas: []`. tsc
y build en verde; CI en verde.

---

## 5-tertiusdecies. Fuera la pestaña «Guías» del agente (hecho)

**El encargo:** tras el análisis — «quita la pestaña. Que el agente, dependiendo
la tarea, use el que vea necesario».

**Por qué:** mismo caso que «Lo que puede usar». Las guías son el saber hacer
interno del agente (cómo atender, cómo agendar, cómo limpiar datos); el dueño
no tiene ese concepto y no se pregunta qué guías debe usar. Y las casillas
restringían: marcar unas dejaba al agente sin ver las demás, rompiéndolo sin
darse cuenta. «Lo que puede citar» sí queda: ahí el dueño controla documentos
suyos (catálogo, precios, políticas).

**Lo que se hizo:** el editor queda con **cinco pestañas**: Instrucciones,
Modelo, Lo que puede citar, Cuándo lo activan y Pasar a una persona. Por
debajo no se quitó nada: la lista de guías se guarda siempre vacía («todas
disponibles», como estaba Rous) y el agente elige la que vea necesaria para
cada tarea. El catálogo de guías se sigue viendo en Ajustes › Guías.

**Pruebas (en producción)**: la barra del editor con cinco pestañas y sin
«Guías». tsc y build en verde; CI en verde.

---

## 5-quartusdecies. «Lo que sabe» ya lee PDFs por URL (hecho)

**El encargo:** «qué necesitamos para que se pueda subir un PDF?» → se acordó
el Camino A: que la fuente de tipo URL acepte PDFs (la subida de archivos
locales queda para más adelante).

**Lo que se hizo** (`f8dc53e`):

- En `descargar` (servicios/conocimiento.go), si lo bajado empieza con la
  firma `%PDF-` (sin fiarse del Content-Type, que muchos servidores mandan
  mal), se extrae el texto con `github.com/ledongthuc/pdf`.
- La extracción decodifica las codificaciones comunes: WinAnsi (acentos y
  eñes), ToUnicode/CID y diferencias de fuente. Un PDF escaneado no tiene
  capa de texto y el error lo dice tal cual.
- El formulario de «Desde una URL» ya no dice «Los PDF todavía no».
- Pruebas unitarias nuevas (`conocimiento_pdf_test.go`) con PDFs mínimos
  construidos en el propio test: texto plano, WinAnsi con acentos, y basura
  con firma de PDF que debe rechazar. CI en verde (go build, vet, test).

**Prueba en producción** (`ee2ef0b` después limpió los artefactos): se subió
un PDF de catálogo de prueba servido desde la propia web, la fuente quedó
«indexada» con su fragmento y «Probar una búsqueda» devolvió el texto
completo del PDF, con la eñe de «uña» correcta. Luego se borró la fuente de
prueba y el PDF de ejemplo de los repos (web y backend).

**Nota honesta**: los saltos de línea dependen de cómo está hecho el PDF
(bloques BT/ET separados sí ponen salto); PDFs con todo en un solo bloque de
texto sacan las líneas pegadas, lo que no impide la búsqueda ni la cita.

**Pendiente para más adelante**: subir PDFs desde la computadora (Camino B,
requiere endpoint de archivos) y OCR para escaneos.

---

## 5-quindecies. Subir un PDF desde la computadora (Camino B, hecho)

**El encargo:** el dueño esperaba escoger el PDF de su computadora, no pegar
una URL — «creí que se pueda subir un pdf de archivo». Se hizo el Camino B
(`abd4d22`, `b0ac787`).

**Lo que se hizo:**

- Pantalla: tercera opción **«Archivo PDF»** en «Lo que sabe», con selector de
  archivo (solo PDFs, hasta 10 MB).
- Backend: `POST /api/conocimiento/archivo` recibe el PDF por partes, verifica
  la firma `%PDF-`, saca el texto con la misma extracción del Camino A y crea
  la fuente **ya indexada** de una vez (el dueño no tiene que apretar
  «Preparar»). Sin capa de texto (escaneo) o PDF roto: error claro.
- El PDF se lee del input al enviar, sin estado de React de por medio: en esta
  pantalla el onChange del file input no se disparaba de forma fiable.
- Nombre repetido: el índice único por dueño y nombre ahora responde 409
  «ya tienes una fuente con ese nombre: elige otro» en vez de un error
  interno (`b0ac787`).
- Pruebas: ruta registrada (unit), PDF → indexado → búsqueda (integración
  contra Postgres), CI en verde.

**Prueba en producción**: subida desde el navegador de un PDF de prueba →
«subida y preparada: 1 parte», quedó «indexada» y «Probar una búsqueda» con
«Trujillo» devolvió el texto del PDF. Luego se borró la fuente de prueba y el
PDF de ejemplo de los repos.

**Nota de depuración**: hubo un rato perdido porque el redactor de chats
tiene un input de archivo oculto y el script de prueba le echaba el PDF a
ese; el código nunca estuvo roto. Igualmente se dejó la lectura al enviar,
que no depende del sistema de eventos.

**Sigue pendiente**: OCR para escaneos.

---

## 5-septimaesdecies. UI: formulario en dos filas y los días en fichas

**El encargo:** el dueño señaló que los días de la semana parecían un
desplegable roto cuando estaban en columna vertical (`a467a0a`).

**Lo que se hizo:** el formulario de regla del reparto quedó en **dos filas
de tres campos**: arriba Quién contesta, Si el mensaje dice y O si lleva la
etiqueta; abajo Solo entre (las dos horas juntas), los **días de la semana
como fichas horizontales** (Lun Mar Mié Jue Vie Sáb Dom, uno al lado del otro)
y el botón de Añadir regla a la derecha. En pantallas angostas todo se apila.
La vista de un solo agente no cambia (solo horario + nota).

**Pruebas**: los días quedaron en una sola fila (medido en el navegador: los
dos extremos a la misma altura). CI en verde.

---

## 5-sextiesdecies. «A quién responde» sin reparto si solo hay un agente (hecho)

**El encargo:** análisis honesto del dueño — «¿no crees que este apartado para
un usuario común es complejo?» → acordado el plan en dos partes. Se hizo la
parte 1 y 2 juntas (`156e730`).

**Lo que se hizo:**

- **Con un solo agente** (hoy): la pantalla muestra solo el **Horario de
  atención** y una nota clara: «Hoy solo tienes un agente: Rous contesta todo
  lo que entra. Cuando crees otro agente en «El agente», aquí aparecerá el
  reparto».
- **Con dos o más agentes** el reparto aparece pero plano:
  - Una lista de reglas de arriba hacia abajo — gana la primera que coincida;
    las de arriba son las más importantes.
  - Flechas ↑/↓ para subir o bajar una regla en la evaluación, en vez del
    número de «Orden» a mano.
  - «Si no cumple ninguna regla» queda **una sola vez**, arriba, no dentro de
    cada reparto.
  - El formulario de regla: quién contesta, palabras, etiqueta y horario
    opcional. Sin prioridad a mano.
  - Las reglas nuevas van al final y solo ganan si ninguna de arriba
    coincide; el motor no cambió (ya evaluaba todas las reglas juntas por
    prioridad; el agrupar en repartos era puro adorno de pantalla).
- El mapa del asistente actualizado.

**Pruebas**: en local con un segundo agente fingido se probó la vista de dos
agentes: crear regla, subirla con la flecha (prioridad pasó de 0 a 1) y
poner el agente de caída. En producción con un agente: solo horario, sin
«Nombre del reparto», sin «Orden». CI en verde.

---


## 5-octavodecies. Las Reglas absorben el reparto (hecho)

**El encargo:** «ok, hazlo» — la fusión que se había quedado en análisis:
las reglas («Reglas») ahora pueden decidir qué agente contesta, así se
desaparece el segundo lugar donde se decía lo mismo.

**Lo que se hizo** (`831df3f`…`5c3d6c4`):

- Migración `0052`: la tabla de automatizaciones ahora guarda también
  **etiquetas** (disparo por estado del contacto), **franja horaria con días
  y zona** (por defecto Lima) y la acción nueva **«agente»** en el check.
- El servicio: una regla se dispara si dice alguna palabra **o** lleva la
  etiqueta; sin palabras ni etiquetas vale para cualquier mensaje **dentro
  de su franja** — la forma de decir «de 9 a 6, que una persona lo tome
  todo». Crear/editar exigen nombre, algo que dispare y el valor según la
  acción (para «agente», el id del agente).
- En el motor de entrada: las reglas van **antes de los enrutadores**, y la
  primera que elige agente fija quién contesta (si el chat no tiene ya uno).
- «Reglas» en la web: el formulario ganó «O si lleva la etiqueta», «Solo
  entre» con los días en fichas, y en «Entonces» la opción **«Que conteste
  un agente»** — solo se ofrece con dos o más agentes; con uno, «Reglas» se
  ve igual que siempre. En la lista de reglas la ficha dice todo seguido:
  «Si el cliente dice «precio» o lleva «moroso» · de 09:00 a 18:00 · Lun,
  Mar → Que conteste un agente: Rous».
- «A quién responde» queda reducida al **horario de atención**: el reparto
  se jubiló. El motor de enrutadores sigue funcionando como reserva, sin
  reglas hoy; si alguna día hiciera falta algo que las reglas no cubren,
  ahí está.

**Pruebas**: CI en verde (tres corridas; dos fallos fueron de las pruebas
nuevas, no del código). En producción: la API rechaza una regla sin nada
que la dispare («dime cuándo se dispara») y una de agente sin agente
(«elige el agente que contesta»); una regla de prueba con palabra inventada
se creó, se vio en la ficha y se borró. Nota: en producción hay dos agentes
(Rous y «xd», que parece prueba de una sesión anterior), así que la opción
de agente sí aparece en «Reglas».

## 5-nonodecies. La bandeja aparta los grupos (hecho)

**El encargo:** el dueño preguntó si era normal ver grupos en la bandeja —
sí, era deliberado (los mensajes se guardan, pero el agente no despierta en
grupos) — y pidió apartarlos.

**Lo que se hizo** (`1b71215`, `f0f673e`):

- **Los grupos de WhatsApp, canales y estados quedan ocultos por defecto**
  en la bandeja: el listado muestra solo conversaciones de personas. Es un
  filtro del backend (migración no necesaria: condición en la consulta), así
  que la paginación no se rompe.
- Un **chip «Grupos»** en la fila de filtros los trae de vuelta cuando el
  dueño los quiere ver; la elección se recuerda en el navegador.
- Cada grupo visible lleva la **insignia «Grupo»** junto al nombre, igual
  que «Fijada» o «IA en pausa».

**Pruebas (en producción)**: la API responde `grupos=ocultar` (solo
personas), `grupos=solo` (solo grupos) y sin filtro (todo); la bandeja sin
el chip no muestra ningún `@g.us` y con el chip apareció con insignia.
CI en verde.

## 5-decies. Un botón por chat para tomar la conversación (hecho)

**El encargo:** el dueño quiere un botón en cada chat de la bandeja para
apagar al agente y contestar él mismo — por chat, sin afectar a los demás.

**Lo que se hizo** (`ad36ac9`, `50746b3`):

- La pausa ya era por chat en el motor; lo que faltaba era el botón a la
  vista. Ahora **cada fila de la bandeja tiene el botón del reloj** junto a
  la fecha: un toque y la IA se calla en ese chat («La IA queda en silencio;
  respondo yo»), otro toque y vuelve. El botón queda marcado mientras la
  conversación sea tuya, y la fila lleva su insignia «IA en pausa».
- De paso se arregló un desborde que ya arrastraba la lista: el texto más
  largo dimensionaba la pista del grid y las filas se salían del ancho de
  la bandeja (minmax(0,1fr) en la columna).

**Pruebas (en producción)**: 45 botones en la lista; pausar uno solo deja
una insignia; pausar dos deja dos; reanudar cada uno lo quita solo a él.
CI en verde.

## 5-undecies. El icono de la ficha lleva a la ficha de verdad (hecho)

**El encargo:** «al hacer click a ese icono no me envía a la ficha de
contacto, corrige ello» — el ícono abría el panel lateral dentro del chat,
no la ficha que el dueño esperaba (además el dibujo del ícono no parecía
una persona).

**Lo que se hizo** (`62cf9d4`): el tercer ícono de la cabecera del chat
ahora **navega a la ficha del contacto en Clientes**. El panel lateral
(etiquetas, tomar la conversación, negocios, tareas y notas sin salir del
chat) sigue disponible en el menú **⋯ › «Panel del contacto (aquí)»**.

**Pruebas (en producción)**: el click lleva a `/contactos/{jid}`; el panel
sigue abriendo desde el menú ⋯. CI en verde.

## 5-duodecies. Ficha desde un chat: atrás vuelve al chat (hecho)

**El encargo:** «estoy en un chat, le doy para ver su ficha y al retroceder
quiero volver a ese mismo chat, no al apartado de Clientes».

**Lo que se hizo** (`14740b8`): al entrar a la ficha desde la bandeja (por
el ícono de la cabecera o por el panel del contacto) la ficha **recuerda el
chat de origen** y su botón de atrás dice **«Volver al chat»** y devuelve a
la conversación abierta. Si se llega desde Clientes o por enlace directo,
el botón sigue diciendo «Volver a clientes». El recuerdo vive solo en
memoria del navegador y se limpia al salir de la ficha: no contamina otra
ficha ni sobrevive a la sesión.

**Pruebas (en producción)**: bandeja → ficha → «Volver al chat» aterriza en
la misma conversación; ficha abierta por URL sin origen muestra «Volver a
clientes». CI en verde.

## 5-tertiusdecies (2.ª). Prueba de punta a punta: «Lo que sabe» ↔ «Lo que puede citar» (hecho)

**El encargo:** «probarlo para ver si funciona, si los dos se relacionan».

**Qué se probó en producción**, con una fuente de prueba (catálogo con
«El rack de 6 botellas cuesta 250 soles»):

1. **Fuente cargada pero NO marcada** en «Lo que puede citar»: el agente
   contestó de memoria con precios de México. El documento dormía en la
   biblioteca, como se sospechaba.
2. **Fuente marcada** (versión nueva publicada): la misma pregunta devolvió
   **«250 soles [K1]»** — respondió del documento y lo citó.
3. **Fuente borrada**: sin error, la versión queda sin conocimiento y el
   agente vuelve a contestar de memoria.

**Lo que la prueba destapó y se arregló** (`d128005`, `638665b`): la
búsqueda del conocimiento exigía **todas** las palabras de la pregunta.
Una pregunta natural («¿cuánto cuesta el rack de 6 botellas?») no encontraba
nada porque el fragmento no dice «cuánto» — y el agente contestaba de
memoria con datos ajenos. Ahora la búsqueda junta las palabras de la
pregunta con «o», descarta las palabras vacías del español (de, el, que…)
y el ranking trae primero lo que más coincide. La misma pregunta ahora
encuentra el fragmento.

**Estado final**: fuente de prueba borrada; CI en verde.

## 5-quartusdecies (2.ª). «Guías» pasa a «Skills» (hecho)

**El encargo:** «renombra lo de las guías a skills ya que es el término
correcto».

**Lo que se hizo** (`7e7c2eb`): la pantalla (`/skills`), su buscador, sus
estados vacíos, el buscador global, el enlace en Ajustes › Cuentas y
conexiones y el mapa de la interfaz (`interfaz.md`) ahora dicen **Skills**.
Las rutas no cambian (`/skills` sigue). Se buscan igual por «guias» y por
«skills». Verificado en producción: la pantalla no menciona ninguna «guía».
CI en verde.

## 5-quindecies (2.ª). Vaciar la bandeja (hecho)

**El encargo:** después del análisis de «qué pasa si cambio de número», el
dueño pidió un botón para vaciar/borrar todo lo de la bandeja por si va a
conectar un número nuevo.

**Lo que se hizo** (`ccf79e7`):

- **Backend**: `POST /api/bandeja/vaciar` — borra en una transacción
  mensajes, conversaciones, notas, media cacheada, casos y las tareas nacidas
  de un chat; con la casilla aparte también los contactos y sus negocios.
  **Nunca borra** a los que pidieron no recibir mensajes ni a los
  bloqueados. Exige escribir **VACIAR** en el cuerpo: un click equivocado no
  vacía nada.
- **Ajustes › Cuentas y conexiones**: tarjeta «Empezar de cero» con el botón
  y un diálogo de doble confirmación (casilla de contactos, desmarcada por
  defecto, y la palabra VACIAR).
- **Aviso contextual**: al conectar un número distinto al que estaba
  guardado, el flujo de WhatsApp ofrece «Vaciar la bandeja y empezar de
  cero».
- Se conservan siempre: recusas y bloqueos, la agenda programada, reglas,
  agentes, conocimiento, memoria del agente y métricas de uso.

**Pruebas**: integración nueva (`TestVaciarDejaLaBandejaEnCero`, solo corre
contra base de pruebas: borra toda la base); en producción se probó el
candado (rechaza sin la palabra) y el diálogo en la web (se canceló sin
borrar). CI en verde.

## 5-sexiesdecies (2.ª). La bandeja ya no se llena de chats vacíos al conectar (hecho)

**El encargo:** «al conectar mi WhatsApp se ponen todos mis chats en la
bandeja, incluso si nunca escribieron. Que no se importe nada: que vayan
apareciendo según la actividad».

**Qué pasaba** (`historial.go`): al sincronizar el historial, **cada chat
del teléfono creaba su conversación** — gente guardada que nunca escribió,
conversaciones vacías. La bandeja quedaba llena de fichas sin nada.

**Lo que se hizo** (`963482b`):

- El historial ahora **se salta los chats sin mensajes**: solo entran los
  que tienen actividad. El resto aparecerá cuando alguien escriba de
  verdad (los mensajes en vivo ya funcionaban así).
- Migración `0053`: borra las conversaciones sin mensajes que quedaron de
  la importación anterior.

**Verificado en producción**: la bandeja pasó de 221 conversaciones a 50 —
las 171 vacías ya no están; todas las que quedan tienen mensajes. CI en
verde.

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
