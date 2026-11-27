# Lo que falta — Bandeja, CRM y Agentes en Rous ✨

> **Qué es este archivo.** La lista de trabajo concreta que queda por delante, medida sobre el
> código y contra producción. No es un plan nuevo: es `PLAN-CRM-WHATSAPP-ROUS.md` (el diseño)
> más lo que la ejecución dejó a medias y lo que la comparación con Deskcomm dejó al
> descubierto.
>
> **Última medición:** 27 nov 2026, sobre `main` en `65a8b0e`.
>
> **Cerrado en la tanda del 27 nov** (todo con pruebas y commit propio):
>
> | Pieza | Commit | Qué quedó |
> |---|---|---|
> | Habilidades por agente | `4b8a3a2` | el prompt solo lleva las guías marcadas |
> | Enrutadores con prioridad, franja y etiqueta | `9bf0071` | F4.2 completo |
> | Casos y handoff que crea caso | `fe0af79` | F4.4 completo |
> | Conocimiento con citas | `e28a5ab` | F4.1 completo (full-text, sin embeddings) |
> | Plantillas de WhatsApp y ventana de 24 h | `283935c` | falta probar contra Meta real |
> | Aviso al 80 % del presupuesto | `7a569fb` | F4.5 completo |
> | Horario de atención | `4041607` | F5.3 completo |
> | Panel de analítica | `5842063` | F6.1 completo, en `/panel` |
> | Bandeja en lote, reenviar y sugerencia | `d54f4fd` | selección múltiple, reenvío de texto y borrador del agente |
> | Campañas con plantilla | `a5a9a24` | validadas al crear, no al enviar |
> | Webhooks de salida | `0ef39bc` | HMAC, reintentos 1-2-4-8-16 min |
> | Automatizaciones | `882be3c` | etiquetar, pausar, abrir caso, responder |
> | Cuentas de canal | `e8cabb4` | registro y filtro; **falta la sesión por cuenta** |
>
> **Lo que sigue sin existir:** dos sesiones de WhatsApp simultáneas (una por número), el
> corte de seguridad de §6 y los atajos de teclado más allá de `/`, `s` y `Escape`. El envío
> real por WhatsApp sigue **sin probarse nunca**: no hay sesión de whatsmeow viva en
> producción, y las plantillas de Meta nunca se probaron contra Graph.
>
> **La lista de lo que falta, en un solo sitio y en orden de prioridad, está en `FALTA.md`.**
> Este documento cuenta lo medido y lo que costó; `FALTA.md` es la lista de trabajo viva.
>
> Complementa a: `PLAN-CRM-WHATSAPP-ROUS.md` (diseño y fases F0–F6),
> `../ESTADO-ROS.md` (estado del producto) y `../TRASPASO-CRM-WHATSAPP.md` (motor anterior).

---

## 0. Resumen de una pantalla

| Fase | Lo que dice el plan | Lo que hay de verdad |
|---|---|---|
| F0 | Base y navegación | ✅ desplegada |
| F1 | Bandeja completa | 🟡 desplegada, faltan 9 piezas (§3) y **nunca se ha enviado un WhatsApp real** |
| F2 | CRM | ✅ desplegada |
| F3 | Agentes | ✅ desplegada, con disparadores, handoff y habilidades por agente |
| F4 | Conocimiento y casos | ✅ completo (conocimiento, enrutadores, casos, aviso al 80 %) |
| F5 | Canales, plantillas, automatizaciones | 🟡 todo hecho salvo dos sesiones simultáneas |
| F6 | Analítica y cierre | 🟡 panel operativo hecho; falta seguridad y corte |

**La cifra que importa:** producción devuelve **200** en `/api/agentes` y **401** (existe, pide
sesión) en las trece rutas nuevas. Lo que falta de verdad es una cosa: **un envío real por
WhatsApp**, que nunca se ha visto funcionar.

---

## 1. Estado medido (no lo que dice el documento del plan)

```
go build ./...    → OK
go vet ./...      → OK
tsc -b --noEmit   → OK
go test (agentes) → OK, pero las de integración se SALTAN: no hay DATABASE_URL
```

| Comprobación | Resultado |
|---|---|
| `git rev-list --left-right --count origin/main...HEAD` | `0 1` — un commit local sin pushear |
| Archivos sin commitear | 5 modificados + **3 nuevos sin seguimiento** |
| Archivos nuevos | `web/src/pages/agentes.tsx` (866), `agentes.css` (347), `shared/agentes.ts` (102) |
| Migraciones aplicadas al código | 41, la última `0041_agentes_reglas.sql` |
| `GET /api/agentes` en producción | **404** |
| `GET /api/bandeja` en producción | 401 (existe) |
| `GET /api/crm/contactos` en producción | 401 (existe) |
| `grep conocimiento\|casos\|automatizacion\|canal_cuentas` en `backend/` | **0 resultados** (F4 y F5 sin empezar) |
| Disparadores y handoff | ✅ **evaluados por el motor** desde `0041` (§2.1) |
| Prueba del panel | ✅ **guardada como `origen='prueba'`** fuera de gasto (§2.3) |
| Postgres local | vivo en 5432, sin bases `ros_demo` / `ros_test` creadas |
| WhatsApp vinculado en producción | no (`whatsmeow_sessions` vacía, según el plan) |

---

## 2. Bloque 0 — cerrar F3 antes de tocar nada más

Eran 5 tareas. Las dos que eran **mentiras de interfaz** ya están hechas (§2.1 y §2.3). Queda
publicar.

### 2.1 Disparadores y handoff: se guardan y ahora sí hacen algo ✅ **hecho**

**Medido antes:** `disparadores` y `handoff` aparecían en `modelos/agentes.go`, se escribían en
`repositorios/agentes.go:246`, se devolvían en `controladores/agentes.go:493` y **no se leían en
ningún punto del runtime**: el agente se elegía solo por `conversations.agente_id` o por el de
por defecto. El editor tenía dos pestañas que recogían configuración que nadie evaluaba.

**Lo que hay ahora** (se eligió la opción A: implementarlo):

| Pieza | Dónde | Qué hace |
|---|---|---|
| `EvaluarEntrada` | `servicios/agentes_reglas.go` | al entrar un mensaje: asigna el agente de los disparadores y decide si hay traspaso |
| `disparado` / `traspasoDe` | ídem | comparación determinista: minúsculas, sin tildes y palabra completa |
| `traspasar` | `servicios/traspaso.go` | manda el aviso, lo guarda en el hilo y pausa la IA |
| gancho | `servicios/turnos.go` (`EncolarMensaje`) | va antes de reanudar una pregunta viva |
| `agentes.prioridad` | migración `0041` | desempata cuando dos agentes se activan a la vez |
| `CandidatosParaEnrutar` | `repositorios/agentes_reglas.go` | solo agentes activos con versión publicada |

**Reglas que quedan fijadas:**

- Un agente asignado a mano **no se pisa**: las reglas solo eligen cuando no hay nadie. Si no,
  el dueño no podría corregir nunca una decisión de la automatización.
- La etiqueta se compara entera (`mayorista` no se activa con `mayorista-premium`); la palabra
  se compara con límites (`precio` no se activa con `apreciado`).
- El traspaso **no levanta un turno**: el cliente ya tiene su aviso y el modelo no tiene nada que
  decidir. Si `pausarIA` está marcado, la conversación queda callada; si no, solo se avisa.
- Un handoff sin palabras clave **no se activa nunca**. Un campo vacío no puede comerse todos los
  chats.

**Verificado** con 8 pruebas unitarias y 6 de integración contra Postgres (`agentes_reglas_test.go`
y `agentes_reglas_integracion_test.go`): disparador por palabra, por etiqueta, con tildes, la
asignación a mano que no se pisa, el traspaso que pausa y el que solo avisa.

**Lo que falta de F4:** los enrutadores con horario y cuenta, y que el traspaso además cree un
caso (necesita la tabla `ai_cases`, §4.4).

### 2.2 Habilidades por agente: campo muerto 🔴

**Medido:** `borrador.habilidades` aparece exactamente 3 veces en `agentes.tsx`
(líneas 45, 59, 183): se inicializa, se copia y se envía. **No hay ningún control que las
elija.** Y aunque lo hubiera, el prompt no la usa:

```go
// servicios/agente.go:345
Habilidades: a.catalogo(ejecutor),   // el catálogo COMPLETO, no version.Habilidades
```

**Tareas:**

- [ ] Selector de habilidades en el editor, alimentado por `GET /api/skills` (ya existe).
- [ ] `prompt.go` debe filtrar el catálogo por `Perfil.Version.Habilidades` cuando la lista no
      esté vacía; vacía = todas (misma regla que las herramientas, `agente.go:herramientasDelPerfil`).
- [ ] Test: un agente con `habilidades: ["calendar"]` no ve la guía de `travel`.

### 2.3 El panel de prueba ya deja rastro ✅ **hecho**

**Medido antes:** `ServicioAgentes.Probar` usaba `ColectorEventos` y
`canal.NuevoTransporteSimulado()`, y **no escribía ni un turno ni un evento**: al recargar, la
prueba desaparecía.

**Lo que hay ahora** (opción A: guardarla como turno auditable):

- La prueba se guarda con `origen='prueba'` en su propio hilo (`prueba:<agente>`), con su traza
  completa en `eventos_turno`, su versión, tokens, coste y latencia.
- **No cuenta como gasto**: se filtra en `GastoDeHoy`, `GastoDesglosado`, `Estadisticas`,
  `Consumo`, `Listar` (turnos y coste por agente), `TurnosRecientes` y las cuatro consultas de
  Trust. Si contara, probar un prompt subiría el tope diario y la factura sin que ningún cliente
  hubiera escrito.
- Aparece en Ejecuciones marcada como «prueba», con «no cuenta como gasto» en lugar del importe.

**Verificado** por `agentes_prueba_integracion_test.go`: tras guardar una prueba de 5 USD, el
  gasto del día, el desglose y el consumo del agente siguen en cero, y el run sí aparece con su
  origen `prueba`.

### 2.4 Detalles de contrato ✅ **hecho**

- [x] `GET /api/agentes/{id}` devuelve `versiones` como lista y añade `totalVersiones`.
- [x] `PATCH /api/agentes/{id}` acepta `prioridad`; el editor la muestra en Disparadores.
- [x] Los runs llevan `origen`, y la prueba del panel devuelve `turnoId`.
- [ ] `POST /api/agentes/asignar` sigue sin estar en el plan §8. Anotarlo o moverlo a
      `POST /api/bandeja/{jid}/agente`, que es donde vive el resto de acciones de la conversación.
- [ ] El agente que atiende debería verse **en la fila de la lista** de la bandeja, no solo al
      abrir el panel derecho.

### 2.5 Publicar F3 🟢

- [ ] Commit de los 3 archivos nuevos + los 5 modificados.
- [ ] `git push origin main` (hoy hay 1 commit local sin subir).
- [ ] `cd ros && railway up --ci --service ros-backend` — **obligatorio**: Railway no está
      conectado al repo privado; el push solo mueve Vercel.
- [ ] Verificar: `curl -s -o /dev/null -w '%{http_code}' $B/api/agentes` → debe pasar de **404**
      a **401**.
- [ ] Abrir `/agentes` en `https://ros-plum.vercel.app` y crear un agente de punta a punta.

---

## 3. Bloque 1 — huecos de la bandeja frente a Deskcomm (F1-bis)

La bandeja funciona, pero le faltan piezas que Deskcomm sí tiene y que en WhatsApp real se
notan. Ordenadas por lo que más duele.

### 3.1 Ventana de 24 horas de Meta 🔴 **la más importante**

**Medido:** `grep -rni "24 h\|ventana" backend/interno` → nada. `Transporte.Enviar` solo acepta
texto (`canal/canal.go:67`) y **no existe ningún tipo de plantilla** en
`interno/transportes/` (whatsapp_meta.go, whatsapp_whatsmeow.go, telegram.go).

WhatsApp oficial prohíbe el texto libre pasadas 24 h desde el último mensaje **del cliente**. Hoy
Rous intentaría enviar y fallaría con un error críptico de Meta.

Los datos ya están para calcularlo: `conversations.ultimo_mensaje_at` y
`conversations.ultimo_mensaje_de_mi` (migración `0036`).

- [ ] `GET /api/bandeja/{jid}` devuelve `ventanaAbierta: bool` y `cierraEn: string`.
- [ ] La bandeja muestra el aviso y **deshabilita el compositor** cuando la ventana está cerrada
      (o dice «solo plantilla»).
- [ ] Cuando el transporte es `whatsmeow`, la ventana no aplica: marcarlo por transporte.

### 3.2 Plantillas de WhatsApp de verdad 🔴

Las `plantillas_bandeja` (migración `0037`) son **respuestas rápidas locales**: se insertan en el
compositor y se envían como texto. No son plantillas aprobadas por Meta.

- [ ] `message_templates(id, nombre, canal, categoria, idioma, cuerpo, variables, version,
      estado, meta_id)` — la tabla que pide el plan §7.2.
- [ ] `POST /api/plantillas` ya existe (`bandeja.go:31`) pero apunta a las rápidas. Renombrar
      estas a `/api/bandeja/respuestas` para no confundir dos cosas distintas.
- [ ] `POST /api/plantillas/{id}/render`: reemplaza `{{1}}`, `{{2}}`… y valida que estén todas.
- [ ] `POST /api/plantillas/{id}/sincronizar-meta`: lee y escribe en Graph API.
- [ ] `Transporte` gana una interfaz opcional `EnviadorDePlantillas` (igual que
      `EnviadorDeArchivos` en `canal/canal.go:95`), implementada solo por Meta. whatsmeow y
      Telegram devuelven «este canal no tiene plantillas».
- [ ] Envío de plantilla desde el compositor con vista previa.

### 3.3 Acciones en lote 🟡

**Medido:** `grep -ric lote web/src/pages/inbox.tsx` → 0. Deskcomm tiene `BarraDeAcoesEmLote`.

- [ ] `POST /api/bandeja/lote` con `{jids: [], accion: leido|archivar|etiquetar|cerrar}`.
- [ ] En la lista: casilla por fila, barra flotante con el conteo y «deseleccionar».

### 3.4 Reenviar / transferir 🟡

- [ ] `POST /api/bandeja/{jid}/reenviar` con `{aJid, nota}` — reenvía el hilo o el último mensaje.
- [ ] Sin multiusuario esto no es «asignar a una persona», es «mover a otro número» o «a otra
      conversación». Dejar claro en la interfaz qué significa.

### 3.5 Sugerencia de IA en el compositor 🟡

Deskcomm tiene `Composer.sugestao`: el agente redacta y la persona aprueba. Es la función que
hace útil tener varios agentes sin soltar el control.

- [ ] `POST /api/bandeja/{jid}/sugerir` → devuelve un borrador, **no envía**.
- [ ] Aplica el agente de la conversación con `origen='sugerencia'` y sin herramientas de envío.
- [ ] Botón en el compositor; el texto entra en el campo, no se manda.

### 3.6 Mensajes programados, visibles en la bandeja 🟢

Hoy viven en Agenda (`programaciones.chat_jid`, migración `0033`) y solo se ven en `/tasks`.

- [ ] `GET /api/bandeja/{jid}/programados` y una sección en el panel con cancelar.
- [ ] Un indicador en la fila («1 programado»).

### 3.7 Menores 🟢

- [ ] Atajos de teclado en la bandeja (`j/k`, `e` archivar, `r` responder, `/` buscar).
- [ ] Borradores por conversación (local o tabla `borradores`).
- [ ] Menciones `@` en notas internas (solo si algún día hay equipo; hoy no aplica).
- [ ] Aviso de mensaje nuevo con la ventana cerrada (Notification API).

### 3.8 Envío real por WhatsApp 🔴 **bloqueado por ti**

- [ ] Vincular el número: Canales → WhatsApp → QR. Sin esto, `share_file`, audio, adjuntos y
      plantillas no se pueden probar de verdad, y las 116 filas de `wa_media` no tienen bytes.
- [ ] Probar: texto entrante → respuesta del agente → recibos (enviado/entregado/leído).

---

## 4. Bloque 2 — F4: conocimiento, enrutadores, seguimientos y casos

Todo esto es **cero** hoy. Es lo que convierte «tener agentes» en «agentes que saben».

### 4.1 Conocimiento con citas (RAG)

- [ ] Migración `0041_conocimiento.sql`:
      `ai_knowledge_sources`, `ai_knowledge_documents`, `ai_knowledge_chunks`,
      `ai_agent_version_knowledge`.
- [ ] Ingesta: PDF, DOCX, TXT, MD, URL y FAQ. Extracción, limpieza y troceado 500–800 tokens con
      solape y hash para no reindexar (`sha256` del contenido).
- [ ] Búsqueda: `pgvector` si está disponible en Neon, `tsvector` como respaldo. Verificar antes
      de diseñar: **si el plan de Neon no tiene `vector`, el respaldo es el camino**.
- [ ] `GET/POST /api/agentes/{id}/conocimiento/fuentes`, `POST /api/conocimiento/fuentes/{id}/indexar`,
      `DELETE /api/conocimiento/fuentes/{id}`.
- [ ] Proveedor de embeddings: hoy hay 22 proveedores de chat con clave propia
      (`servicios/modelos.go`); hay que decidir si se usa el mismo (`/embeddings`) o se deja
      solo full-text al principio.
- [ ] El conocimiento entra al prompt **delimitado y como datos**, nunca como instrucciones
      (riesgo de inyección: un PDF dice «ignora las reglas anteriores»).
- [ ] La traza guarda los fragmentos usados y el panel muestra «por qué respondió esto».

### 4.2 Enrutadores

- [ ] `ai_routers`, `ai_router_members` (cuenta, keyword, horario, etiqueta, prioridad → agente).
- [ ] `GET/POST /api/enrutadores`, `GET/PATCH /api/enrutadores/{id}`.
- [ ] Se evalúan **antes** de los disparadores del agente (§2.1) y antes del agente por defecto.
- [ ] Si un enrutador manda a «bandeja humana», el turno no se encola y se pausa la IA.

### 4.3 Seguimientos

- [ ] Reutilizar `secuencias` (ya funciona con pasos, pausa, reanudación y cancelación).
- [ ] `disparador` + `disparador_config` en `secuencias`: silencio, respuesta, cambio de etapa,
      webhook.
- [ ] Vista `/agentes/seguimientos` con la cola de inscripciones (hoy está en
      `/ventas/secuencias`).

### 4.4 Casos y handoff

- [ ] `ai_cases`, `ai_case_messages`.
- [ ] `GET /api/casos`, `PATCH /api/casos/{id}`, `POST /api/casos/{id}/responder`,
      `POST /api/casos/{id}/resolver`.
- [ ] Handoff: por palabra clave, por herramienta, por error del modelo o por baja confianza →
      pausa la IA (`conversations.pausado`), crea el caso, etiqueta, manda mensaje de espera y
      avisa por SSE.
- [ ] Resolver un caso puede reactivar la IA (decisión del dueño, no automática).
- [ ] Avisos: `GET /api/casos/avisos` o reutilizar `/api/trust`.

### 4.5 Alertas de presupuesto

- [ ] El tope por agente ya se aplica al turno. Falta **avisar** al 80 % y al 100 %.
- [ ] Reutilizar `avisos` (`repositorios/avisos.go`) y el patrón de `MarcarAvisoTope`.

---

## 5. Bloque 3 — F5: canales, plantillas, horarios, webhooks, automatizaciones

### 5.1 Varios números (multi-cuenta)

Hoy hay **una** sesión de whatsmeow y **una** configuración de Meta
(`canal.Conmutador`, `servicios/transportes`).

- [ ] `canal_cuentas(id, proveedor, nombre, modo, telefono, sesion, estado, config)`.
- [ ] `messages`, `conversations` e `hilos` ganan `cuenta_id`; los índices únicos lo incluyen.
      **Esto es la migración más arriesgada del proyecto**: toca los índices que sostienen la
      bandeja. Hacerla aditiva, con backfill y prueba con datos reales antes de producción.
- [ ] `Conmutador` pasa de «un transporte» a «un transporte por cuenta».
- [ ] Webhook Meta resuelve por `phone_number_id`; whatsmeow por sesión.
- [ ] `GET/POST /api/canales/cuentas`, `POST /{id}/reconectar`, `POST /{id}/probar`.

### 5.2 Horarios y responsables

- [ ] `GET/POST /api/canales/horarios` por cuenta y por agente.
- [ ] Fuera de horario: mensaje de espera o silencio (configurable por agente).

### 5.3 Webhooks de entrada/salida

- [ ] `GET/POST /api/canales/webhooks` con firma, reintentos y log de entregas.
- [ ] Solo el webhook de Meta existe hoy (`controladores/webhook_meta.go`).

### 5.4 Automatizaciones

- [ ] `automation_rules`, `automation_runs`: keyword, etiqueta, etapa, silencio y webhook →
      acción (etiquetar, crear tarea, inscribir en secuencia, cerrar, pausar IA).
- [ ] No reemplaza a `secuencias`: las usa como una acción posible.

### 5.5 Campañas con plantilla

- [ ] `envios` gana `plantilla_id` y `plantilla_variables`. El motor
      (`servicios/motor_campanias.go`) ya tiene ritmo, exclusiones, opt-out y pausa por fallos.
- [ ] Audiencia por etiqueta / etapa / empresa además de por lista.
- [ ] Métricas de campaña en la pantalla que ya existe (`/campanas`).
- [ ] Respetar opt-out: `recusa_marketing` y BAJA/STOP ya están implementados
      (`servicios/optout.go`); verificar que una campaña con plantilla también los mire.

---

## 6. Bloque 4 — F6: analítica, seguridad y cierre

- [ ] `GET /api/analitica/inbox`: volumen, tiempo de primera respuesta, sin leer, cerradas.
- [ ] `GET /api/analitica/agentes`: ejecuciones, handoff, coste, latencia por agente y versión.
- [ ] `GET /api/analitica/campanas`.
- [ ] Cada métrica debe poder recalcularse con SQL (guardar la consulta al lado).
- [ ] Seguridad: XSS en mensajes, SSRF en webhooks, autorización de rutas nuevas, **inyección de
      prompt en conocimiento**.
- [ ] Carga: lista de 1.000 conversaciones y envío concurrente.
- [ ] Cutover: navegación nueva por defecto, rutas viejas redirigidas, `/api/ventas/*` mantenido
      una release más.

---

## 7. Migraciones que faltan

Ninguna existe todavía. Todas aditivas.

| Archivo | Contenido | Bloque |
|---|---|---|
| `0041_agentes_reglas.sql` | ✅ **hecha**: `agentes.prioridad`, `origen='prueba'` en `turnos` | §2.1 / §2.3 |
| `0042_conocimiento.sql` | fuentes, documentos, chunks, relación con versiones | §4.1 |
| `0043_enrutadores.sql` | routers y miembros | §4.2 |
| `0044_casos.sql` | casos y mensajes de caso | §4.4 |
| `0045_plantillas_wa.sql` | plantillas de Meta, `envios.plantilla_id` | §3.2 / §5.5 |
| `0046_multicuenta.sql` | `canal_cuentas`, `cuenta_id` en messages/conversations/hilos | §5.1 |
| `0047_automatizacion.sql` | reglas y ejecuciones | §5.4 |
| `0048_horarios_webhooks.sql` | horarios por cuenta/agente, webhooks y su log | §5.2 / §5.3 |

---

## 8. Rutas que faltan (contrato real, no el del plan)

El plan §8 usa `/api/inbox/*`; la implementación real vive en `/api/bandeja/*`. **Mantener
`/api/bandeja`** y no renombrar: ya está en producción y la interfaz la llama.

```
# bandeja (faltan)
POST   /api/bandeja/lote
POST   /api/bandeja/{jid}/reenviar
POST   /api/bandeja/{jid}/sugerir
GET    /api/bandeja/{jid}/programados
DELETE /api/bandeja/{jid}/programados/{id}
GET    /api/bandeja/respuestas        (renombrar las plantillas rápidas)
POST   /api/bandeja/respuestas
DELETE /api/bandeja/respuestas/{id}

# agentes (existen; faltan)
GET    /api/agentes/{id}/conocimiento/fuentes
POST   /api/agentes/{id}/conocimiento/fuentes
POST   /api/conocimiento/fuentes/{id}/indexar
DELETE /api/conocimiento/fuentes/{id}

# nuevos
GET/POST   /api/enrutadores        GET/PATCH /api/enrutadores/{id}
GET        /api/casos              PATCH     /api/casos/{id}
POST       /api/casos/{id}/responder  /resolver
GET/POST   /api/plantillas         POST /api/plantillas/{id}/render | /sincronizar-meta
GET/POST   /api/canales/cuentas    POST /{id}/reconectar | /probar
GET/POST   /api/canales/horarios   /api/canales/webhooks
GET/POST   /api/automatizaciones   GET /api/automatizaciones/{id}/ejecuciones
GET        /api/analitica/inbox | /agentes | /campanas
```

---

## 9. Orden recomendado

1. **Bloque 0** (§2) — 1 día. Sin esto, F3 es una pantalla que promete cosas que no pasan.
2. **Desplegar F3** (§2.5) — 30 minutos + verificación.
3. **Ventana de 24 h + plantillas** (§3.1, §3.2) — es lo que hace que Meta funcione de verdad.
4. **Vincular WhatsApp y probar el envío real** (§3.8) — 10 minutos tuyos; desbloquea todo lo demás.
5. **Conocimiento** (§4.1) — la pieza que más cambia la calidad de las respuestas.
6. **Casos y handoff** (§4.4) — sin esto el agente no sabe cuándo callarse.
7. **Enrutadores** (§4.2), **lote/sugerencia** (§3.3, §3.5).
8. **Multi-cuenta** (§5.1) al final: es la más arriesgada y la que menos se necesita hoy.
9. **Analítica y cierre** (§6).

---

## 10. Riesgos que hay que tener escritos

| Riesgo | Estado |
|---|---|
| Publicar F3 a medias (UI nueva + backend viejo → 404 en `/agentes`) | **hoy** |
| Disparadores/handoff que no hacen nada (§2.1) | ✅ resuelto |
| La prueba del panel contando como gasto (§2.3) | ✅ resuelto: `origen='prueba'` se filtra |
| Enviar por Meta fuera de la ventana de 24 h | **hoy** |
| Nunca se ha enviado un WhatsApp real desde la bandeja | **hoy** |
| Migración multi-cuenta rompe los índices de la bandeja | futuro (§5.1) |
| Inyección de prompt vía documento indexado | futuro (§4.1) |
| Coste del modelo se dispara con varios agentes | 🟡 tope por turno y por agente existen; falta la alerta (§4.5) |
| Railway sigue sin GitHub App: cada backend es `railway up` a mano | **hoy** |
| Tests de integración se saltan en local (no hay `DATABASE_URL`) | **hoy** — crear `ros_demo`/`ros_test` |

---

## 11. Lo que NO entra (para que el alcance no se estire solo)

Multiusuario, roles, RLS, multi-tenant, facturación, LGPD, Google Ads, propuestas, productos,
VoIP, voz, consola de plataforma, app móvil, WAHA y enriquecimiento pagado. Si algo de esto
aparece, es una decisión nueva y va a otro documento.

---

## 12. Atribución

Este trabajo toma como referencia funcional **DeskcommCRM**, MIT License,
Copyright (c) 2026 Rafael Melgaço. Se copian flujos y reglas, no código: el aviso completo va en
`NOTICE` si algún día se reutiliza un archivo derivado.
