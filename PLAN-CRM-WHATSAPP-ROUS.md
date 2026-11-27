# Plan de integración: Bandeja, CRM y Agentes en Rous ✨

> **Estado:** F0, F1 y F2 hechas y en producción. F3 hecha en local (agentes, versiones,
> disparadores y handoff); falta desplegarla. F4 y F5 sin empezar. La parte de
> F6 que depende de WhatsApp real está a la espera de vincular el número. Lo que falta,
> tarea por tarea y en orden de prioridad, está en `FALTA.md`; lo medido y lo que costó, en
> `PENDIENTE-CRM-WHATSAPP.md`.
> **Referencia:** `/home/isma/projects/DeskcommCRM-main` (MIT, Next.js + Supabase + WAHA).
> **Destino:** `/home/isma/projects/agent-ep/ros` (Go + React/Vite + Postgres + whatsmeow/Meta).

| Fase | Qué es | Dónde está |
|---|---|---|
| F0 | Base: navegación, suite de CRM encendida con bandera, rutas viejas redirigidas | Hecha y desplegada |
| F1 | Bandeja: lista, conversación, tomar/soltar, notas, fijadas, actividad | Hecha y desplegada (falta el envío real: falta vincular el número) |
| F2 | CRM: contactos, empresas, ficha 360, importador de CSV, embudo, agenda con filtros | Hecha y desplegada |
| F3 | Agentes: varios agentes con versiones, herramientas y presupuesto | Sin empezar |
| F4 | Conocimiento y casos: fuentes, fragmentos, enrutadores, seguimiento, casos | Sin empezar |
| F5 | Canales y campañas: varias cuentas, plantillas, webhooks, automatizaciones | Sin empezar |
| F6 | Cierre: analítica, seguridad, cutover | Parcial: la analítica se hizo en `/analitica`; falta la revisión y el cutover de la suite |

## 0. Resumen ejecutivo

La integración correcta **no es copiar Deskcomm dentro de Rous ni incrustarlo en un iframe**. Son stacks, bases de datos y supuestos distintos. Lo que se porta es la **experiencia, las reglas de negocio y el vocabulario CRM/WhatsApp**, reimplementados sobre lo que Rous ya tiene.

Rous ya posee una parte importante del motor: transporte de WhatsApp, mensajes, multimedia, contactos, embudo, negocios, tareas, secuencias, campañas, reportes, turnos del agente, memoria y trazas. Falta una **bandeja conversacional**, **varios agentes con conocimiento y casos**, **plantillas**, **multi-cuenta** y una **navegación comprensible**.

Propuesta: reemplazar la sección **Ventas** por una suite con Bandeja, CRM, Agentes IA, Canales, Campañas y Analítica. Mantener el modelo actual de **un solo dueño** (sin usuarios, roles ni RLS). Esto no impide varios agentes de IA, varios números ni casos; solo impide asignar conversaciones a personas distintas.

## 1. Análisis

### 1.1 Deskcomm

CRM multi-tenant con 752 migraciones, Supabase/RLS, WAHA y Next.js 16. Su valor está en el catálogo de navegación y en flujos probados:

- **Bandeja:** lista, filtros, acciones en lote, reclamar/transferir/posponer/cerrar/exportar, compositor con texto, emoji, audio, adjuntos, plantillas, menciones, sugerencia de IA, borradores y revisión; panel de contacto con negocio, tareas, notas, seguimiento y enriquecimiento.
- **CRM:** contactos, empresas, personas, embudo Kanban, tareas, actividades, importaciones, campañas, prospección, productos, propuestas y campos personalizados.
- **Agentes IA:** agentes versionados, modelo/credencial, prompt, herramientas/MCP, conocimiento, habilidades, disparadores, handoff, casos, seguimientos, enrutadores, ejecuciones/trazas, consumo, presupuesto, memoria y alertas.
- **Canales:** sesiones, QR, Meta, salud, responsables por número, horarios y plantillas.
- **Analítica:** embudo, canales, bandeja y agentes.

No conviene arrastrar facturación, LGPD, Google Ads, propuestas, VoIP, voz, consola de plataforma, auditoría avanzada ni app móvil.

### 1.2 Rous

| Pieza | Estado real |
|---|---|
| WhatsApp | whatsmeow (QR) y Meta; texto, recepción, multimedia, reacciones y recibos |
| Mensajes | texto, caption, cita, tipo, estado, error, media y búsqueda |
| Contactos | E.164, notas, bloqueo, opt-out y campos JSON |
| CRM | embudos, etapas, negocios, actividades, Kanban, ficha, reportes y CSV |
| Tareas | negocio, vencimiento, recurrencia y recordatorio |
| Seguimientos | secuencias, pasos, inscripciones, pausa, reanudación, posposición y cancelación |
| Campañas | envíos, audiencia, exclusiones, ritmo 1–20/min, pausa por fallos y estados |
| Agente | un agente global, turnos con trazas, memoria, herramientas, habilidades, programaciones y gasto |
| Tiempo real | SSE en `/api/events` |
| Pruebas | 277 pruebas Go; web con TypeScript y build |

La sección **Ventas** tiene datos reales, pero es un tablero aislado: los contactos solo se alcanzan desde una tarjeta, no hay lista de conversaciones, no se responde desde una bandeja y los agentes no se administran.

### 1.3 Brecha

| Capacidad | Deskcomm | Rous | Trabajo |
|---|---|---|---|
| Bandeja conversacional | Completa | Endpoint del día, sin pantalla | Alto |
| Responder desde UI | Sí | Solo texto por API | Alto |
| Contactos/empresas | Listado + ficha | Solo ficha desde negocio | Medio |
| Embudo | Kanban + lista | Kanban | Medio |
| Tareas | Integradas | Agenda global | Bajo |
| Secuencias/campañas | Constructor | Motor sólido, UI básica | Medio |
| Agentes múltiples | Sí | Uno global | Alto |
| Conocimiento/RAG | Sí | No | Alto |
| Enrutadores | Sí | No | Medio |
| Casos/handoff | Sí | Actividad sin caso | Medio |
| Plantillas | Sí | No | Medio |
| Multi-cuenta WhatsApp | Sí | Una configuración | Alto |
| Analítica bandeja/agente | Sí | Parcial | Medio |

## 2. Principios

1. **Portar comportamiento, no código.** Se reconstruye con componentes/CSS de Rous; se copian reglas y flujos, no archivos Next/Tailwind/Supabase.
2. **No incrustar Deskcomm.** Un iframe o segundo backend duplicaría auth, base y WhatsApp.
3. **Reutilizar antes de crear.** `secuencias`, `envios`, `turnos`, `eventos_turno` y `tareas` ya existen; se extienden, no se duplican.
4. **Una sola verdad para WhatsApp.** whatsmeow/Meta. Sin WAHA.
5. **Migraciones aditivas.** Nada se borra en la primera entrega; rutas viejas redirigen; datos conservados.
6. **Determinismo antes que modelo.** Cambios de CRM, exclusiones y envíos los decide el runtime.
7. **Licencia.** Deskcomm es MIT (© 2026 Rafael Melgaço); si se reutiliza código, aviso en `NOTICE`.

## 3. Alcance

**Entra:** bandeja completa; contactos, empresas, etiquetas, notas e importación; embudo y tareas integrados; varios agentes versionados; conocimiento con citas; habilidades, enrutadores, seguimientos y casos; plantillas, horarios, webhooks y automatizaciones básicas; campañas con plantillas y métricas; analítica; redirecciones de la navegación anterior.

**No entra:** multiusuario, roles, RLS, multi-tenant, facturación, LGPD, Google Ads, propuestas, productos, VoIP, voz, app móvil, WAHA, enriquecimiento pagado.

## 4. Navegación

| Grupo | Destino | Ruta |
|---|---|---|
| Atender | Chat con Rous | `/` |
| Atender | Bandeja | `/inbox` |
| Atender | Agenda | `/tasks` |
| Vender | CRM | `/crm` |
| Vender | Campañas | `/campaigns` |
| Vender | Analítica | `/analytics` |
| Automatizar | Agentes IA | `/agents` |
| Automatizar | Canales | `/channels` |
| Extras | Apps | `/apps` |

“Ventas” desaparece como etiqueta. Redirecciones: `/ventas` → `/crm/pipeline`; `/ventas/reportes` → `/analytics/sales`; `/ventas/secuencias` → `/agents/followups`; `/ventas/campanias` → `/campaigns`; `/negocios/:id` → `/crm/deals/:id`; `/contactos/:jid` → `/crm/contacts/:jid`; `/skills` → `/agents/skills`; `/usage` → `/agents/usage`.

## 5. Mapa de pantallas

```text
/inbox                    lista + conversación
/inbox/:jid               conversación con URL compartible
/crm                      hub
/crm/contacts             listado, etiquetas, importar
/crm/contacts/:jid        ficha 360
/crm/companies            empresas
/crm/pipeline             tablero y lista
/crm/deals/:id            negocio
/crm/tasks                tareas del CRM
/crm/import               CSV con vista previa y errores
/agents                   hub y lista
/agents/:id               editor y versiones
/agents/knowledge         fuentes y fragmentos
/agents/skills            habilidades
/agents/routers           reglas
/agents/followups         flujos y cola
/agents/cases             casos
/agents/usage             consumo y presupuesto
/agents/alerts            alertas
/channels                 números y estado
/channels/templates       plantillas y variables
/channels/schedules       horarios
/channels/webhooks        webhooks
/campaigns                lista y constructor
/campaigns/:id            audiencia, envío, métricas
/analytics                hub
/analytics/sales          embudo, pérdidas, serie, CSV
/analytics/inbox          volumen y respuesta
/analytics/agents         ejecuciones, handoff, costo
```

## 6. Arquitectura técnica

### 6.1 Backend

Se mantiene `controlador → servicio → repositorio → modelo`. Nuevos dominios:

```text
controladores/bandeja_conv.go, agentes.go, conocimiento.go,
              enrutadores.go, casos.go, plantillas.go, automatizaciones.go
servicios/    bandeja_conv.go, agentes.go, conocimiento.go,
              enrutamiento.go, casos.go, plantillas.go, automatizaciones.go
repositorios/ conversaciones.go, agentes.go, conocimiento.go,
              casos.go, plantillas.go
migraciones/  0036_bandeja_conv.sql
              0037_contactos_crm.sql
              0038_agentes.sql
              0039_conocimiento.sql
              0040_casos_plantillas.sql
              0041_multicuenta_automatizacion.sql
```

El motor actual de turnos y herramientas se envuelve, no se reescribe. Se le agrega resolución de agente/versión, presupuesto por agente, conocimiento y handoff.

### 6.2 Frontend

React + Vite, sin Next ni Tailwind de Deskcomm. Carpetas por dominio:

```text
web/src/features/inbox/     lista, hilo, compositor, panel, filtros
web/src/features/crm/       contactos, empresas, embudo, importación
web/src/features/agents/    lista, editor, conocimiento, routers, casos
web/src/features/channels/  números, plantillas, horarios, webhooks
web/src/features/campaigns/ lista, constructor, métricas
web/src/features/analytics/ ventas, bandeja, agentes
```

Se reutilizan `PageTitle`, `Button`, `Dialog`, `Notice`, `Loading`, `Tooltip`, `MessageBubble`, `Composer`, `usePageData`, `api` y las variables CSS. El resultado debe verse como Rous, no como una copia visual de Deskcomm.

### 6.3 WhatsApp

- whatsmeow para números vinculados por QR; Meta para WABA.
- `canal_cuentas`: proveedor, modo, teléfono, sesión, estado y credenciales por número.
- `messages`, `conversations` e `hilos` incorporan `cuenta_id`; los índices únicos incluyen la cuenta.
- Webhook Meta resuelve por `phone_number_id`; whatsmeow por sesión.
- Envío: texto, multimedia, audio, sticker, ubicación, contacto, cita y plantilla. Cola con reintentos, idempotencia y ritmo.
- Recibos: enviado, entregado, leído y fallido.
- Opt-out: BAJA/STOP y `recusa_marketing` bloquean campañas y seguimientos.

### 6.4 Runtime de agentes

1. Normalizar evento, resolver cuenta, contacto y conversación.
2. Si `hilos.pausado`, no responde la IA.
3. Resolver agente por enrutador (número, palabra clave, horario, etiqueta, prioridad); fallback al agente por defecto.
4. Cargar la versión publicada: prompt, modelo, herramientas, presupuesto y políticas.
5. Contexto: historial recortado, memoria, contacto/negocio y fragmentos de conocimiento.
6. Turno con límite de pasos, tokens, costo y tiempo; todo va a `eventos_turno`.
7. Handoff por palabra clave, herramienta, baja confianza, error o tema sensible.
8. Handoff: pausar IA, crear caso, etiquetar, enviar espera y alertar por SSE.
9. Guardar respuesta, tokens, costo, latencia y enviar por la cuenta correcta.

Las versiones son inmutables. Publicar mueve un puntero; volver atrás es mover el puntero. Un turno en curso termina con su versión.

### 6.5 Conocimiento

- Fuentes PDF, DOCX, TXT, Markdown, URL y FAQ.
- Extracción, limpieza, fragmentos de 500–800 tokens con solape y hash para no reindexar.
- Embeddings configurables; `pgvector` si está en Neon, full-text como respaldo.
- Top-k con metadatos y umbral.
- El conocimiento se trata como **datos**, no instrucciones; se delimita y se ignoran órdenes incrustadas.
- La traza guarda los fragmentos usados y la bandeja puede mostrar “por qué respondió esto”.

### 6.6 Enrutadores, seguimientos y casos

- **Enrutador:** reglas por prioridad; condiciones cuenta, keyword/regex, horario y etiqueta; acción agente o bandeja humana.
- **Seguimientos:** se reutiliza `secuencias`; se agregan disparadores por silencio, respuesta, etapa y webhook.
- **Casos:** nueva tabla con conversación, agente, motivo, estado, resumen y resolución. Resolver un caso puede reactivar la IA.

## 7. Modelo de datos

### 7.1 Tablas existentes que se extienden

| Tabla | Cambio |
|---|---|
| `messages` | `cuenta_id`, índice por cuenta y conversación |
| `conversations` | `cuenta_id`, `leido_hasta`, `ultimo_mensaje_ts`, `estado` (`abierta`, `pendiente`, `cerrada`), `silenciada_hasta`, `prioridad`; unique `(cuenta_id, chat_jid)` |
| `hilos` | se mantiene `pausado` como fuente de verdad de la IA; se crea si falta |
| `turnos` | `agente_id`, `version_id`, `latencia_ms`, `handoff`; sigue siendo la tabla de ejecuciones |
| `memoria` | `agente_id` para separar memoria por agente |
| `contacts` | sin cambiar la clave `jid`; se agregan empresas y etiquetas por relación |
| `negocios` | sin cambios de clave; se agrega `empresa_id` opcional |
| `secuencias` | `disparador`, `disparador_config`; los pasos aceptan condición |
| `envios` | `plantilla_id`, `plantilla_variables` |

**Decisión importante:** no se reemplaza `contacts.jid` por UUID en esta integración. Rous ya tiene `chat_jid` en mensajes, negocios e hilos; cambiarlo tocaría decenas de consultas y elevaría el riesgo. La importación crea contactos con jid sintético (`crm:<uuid>`) y, al vincularse a WhatsApp, se fusiona en una transacción.

### 7.2 Tablas nuevas

```sql
canal_cuentas(id, proveedor, nombre, modo, telefono, sesion, estado, config, creado)
conversation_notes(id, chat_jid, texto, creado)
tags(id, nombre, color, ambito)
contact_tags(contact_jid, tag_id)
conversation_tags(chat_jid, tag_id)
companies(id, nombre, dominio, industria, notas, campos, creado)
contact_companies(contact_jid, company_id, cargo, principal)
message_templates(id, nombre, canal, categoria, idioma, cuerpo, variables, version, estado, meta_id)
ai_agents(id, nombre, descripcion, tipo, por_defecto, activo, prioridad, version_publicada_id, archivado)
ai_agent_versions(id, agente_id, version, prompt, proveedor, modelo, conexion_id, temperatura, max_pasos, tope_tokens, tope_costo, herramientas, habilidades, disparadores, handoff, publicado)
ai_agent_version_knowledge(version_id, fuente_id)
ai_routers(id, nombre, activo, fallback_agente_id)
ai_router_members(id, router_id, cuenta_id, keyword, horario, tag_id, agente_id, prioridad)
ai_knowledge_sources(id, nombre, tipo, url, estado, config, creado)
ai_knowledge_documents(id, fuente_id, titulo, contenido, hash, version, estado)
ai_knowledge_chunks(id, documento_id, ordinal, texto, embedding, tsv)
ai_cases(id, chat_jid, agente_id, turno_id, motivo, estado, resumen, creado, resuelto)
ai_case_messages(id, caso_id, autor, texto, creado)
automation_rules(id, nombre, activo, evento, condiciones, acciones, creado)
automation_runs(id, regla_id, evento_id, estado, resultado, creado)
```

`message_templates` no duplica campañas: `envios` sigue siendo el motor de envío y solo referencia la plantilla. `automation_rules` no reemplaza secuencias: las usa como una acción posible.

### 7.3 Migraciones

```text
0036_bandeja_conv.sql          estados, notas, etiquetas, cuenta_id
0037_contactos_crm.sql         empresas, relaciones, importación
0038_agentes.sql               agentes, versiones, routers, turnos
0039_conocimiento.sql          fuentes, documentos, chunks, pgvector/FTS
0040_casos_plantillas.sql      casos, plantillas
0041_automatizacion.sql        reglas, ejecuciones, multi-cuenta
```

Todas son aditivas. Los backfills se hacen en la misma migración o en un job idempotente al arrancar. No se elimina ninguna columna en esta entrega.

## 8. API

### Bandeja

```text
GET    /api/inbox/conversaciones?filtro=&q=&cursor=&limit=
GET    /api/inbox/conversaciones/{jid}
GET    /api/inbox/conversaciones/{jid}/mensajes?before=&limit=
POST   /api/inbox/conversaciones/{jid}/mensajes
POST   /api/inbox/conversaciones/{jid}/leido
PATCH  /api/inbox/conversaciones/{jid}
POST   /api/inbox/conversaciones/{jid}/ia
GET    /api/inbox/conversaciones/{jid}/notas
POST   /api/inbox/conversaciones/{jid}/notas
POST   /api/inbox/conversaciones/{jid}/etiquetas
POST   /api/inbox/lote
GET    /api/inbox/contadores
GET    /api/inbox/exportar
```

`ia` acepta `pausar`, `reactivar` y `tomar`. `lote` acepta leído, archivar, etiquetar y cerrar. `mensajes` acepta texto, media, audio y plantilla; responde con el mensaje persistido para actualización optimista.

### CRM

```text
GET/POST   /api/crm/contactos
GET/PATCH  /api/crm/contactos/{jid}
POST       /api/crm/contactos/{jid}/etiquetas
GET/POST   /api/crm/empresas
GET/PATCH  /api/crm/empresas/{id}
GET        /api/crm/embudo
GET        /api/crm/negocios/{id}
POST       /api/crm/importar/previa
POST       /api/crm/importar/confirmar
```

`/api/ventas/*` sigue vivo y se convierte en alias interno durante la transición.

### Agentes y conocimiento

```text
GET/POST   /api/agentes
GET/PATCH  /api/agentes/{id}
POST       /api/agentes/{id}/versiones
POST       /api/agentes/{id}/publicar
POST       /api/agentes/{id}/rollback
POST       /api/agentes/{id}/probar
GET        /api/agentes/{id}/runs
GET        /api/agentes/{id}/consumo
GET/POST   /api/agentes/{id}/conocimiento/fuentes
POST       /api/conocimiento/fuentes/{id}/indexar
DELETE     /api/conocimiento/fuentes/{id}
GET/POST   /api/agentes/{id}/habilidades
GET/POST   /api/enrutadores
GET/PATCH  /api/enrutadores/{id}
GET        /api/casos
PATCH      /api/casos/{id}
POST       /api/casos/{id}/responder
POST       /api/casos/{id}/resolver
```

### Canales, plantillas, campañas y analítica

```text
GET/POST   /api/canales/cuentas
POST       /api/canales/cuentas/{id}/reconectar
POST       /api/canales/cuentas/{id}/probar
GET/POST   /api/canales/horarios
GET/POST   /api/canales/webhooks
GET/POST   /api/plantillas
POST       /api/plantillas/{id}/render
POST       /api/plantillas/{id}/sincronizar-meta
GET/POST   /api/campanas
GET/PATCH  /api/campanas/{id}
GET        /api/analitica/inbox
GET        /api/analitica/agentes
GET        /api/analitica/campanas
GET        /api/analitica/ventas
```

## 9. Fases

| Fase | Entrega | Estimación |
|---|---|---|
| **F0** | Navegación, rutas, redirecciones, feature flag, migración 0036 y diseño base | 3–5 días |
| **F1** | Bandeja completa: lista, hilo, envío, media, notas, etiquetas, pausa IA, SSE y móvil | 2–3 semanas |
| **F2** | CRM: contactos, empresas, embudo, negocios, tareas e importación | 2 semanas |
| **F3** | Agentes: CRUD, versiones, publicación, prueba, runs, consumo y presupuesto | 3 semanas |
| **F4** | Conocimiento, habilidades, enrutadores, seguimientos y casos | 3 semanas |
| **F5** | Canales múltiples, plantillas, horarios, webhooks, automatizaciones y campañas | 2–3 semanas |
| **F6** | Analítica, rendimiento, seguridad, pruebas E2E y cutover | 1–2 semanas |

**Total orientativo:** 13–18 semanas de una persona senior. La cifra es gruesa y se puede reducir paralelizando F2/F3, pero no conviene prometer menos sin medir.

### F0. Base

- Reemplazar la barra plana por grupos; conservar atajos y accesibilidad.
- Crear rutas y pantallas vacías con estados de carga/error.
- Redirigir las rutas antiguas; no borrar páginas ni APIs todavía.
- Migración 0036 y backfill de `conversations` desde `messages`.
- Feature flag `CRM_SUITE` para encender la nueva navegación.

### F1. Bandeja

- Lista paginada con búsqueda, filtros (sin leer, míos, IA, abiertos, cerrados, etiqueta) y contadores.
- Hilo con historial, burbujas, media, audio, estados, fecha y autor.
- Compositor con texto, adjunto, audio, emoji, plantilla, nota interna y programación.
- Cabecera: pausar/reactivar IA, tomar, cerrar, posponer, etiquetar y exportar.
- Panel de contacto: ficha, negocio, tareas, notas y últimos mensajes.
- SSE para mensajes y contadores; reconexión y no duplicados.
- Responsive real: una columna en móvil, dos en tablet, tres en escritorio.

#### Estado de F0 + F1 (26 nov 2026)

Verificado en `ros_demo` con escritorio, tableta y móvil:

- [x] Navegación agrupada, rutas `/inbox` y `/inbox/:jid`, badges y atajos.
- [x] Migración `0036` aplicada en `ros_demo`, `ros_test` y **producción** (Neon
      `ep-curly-morning-bczcrppn`): 221 conversaciones, 29 con sin leer, el trigger sobre
      `messages` en pie y el backfill cubriendo los 50 chats con historial.
- [x] Lista paginada con búsqueda, estados, etiquetas, sin leer, fijadas y contadores.
- [x] Hilo con historial, burbujas, imágenes, archivos, audio, estados y fechas.
- [x] Compositor con texto, adjuntos, nota de voz Ogg/Opus, emoji, nota interna y programación.
- [x] Cabecera con fijar, pausar IA, posponer, cerrar, etiquetar y exportar CSV.
- [x] Panel de contacto con ficha, negocio, notas y etiquetas.
- [x] SSE de mensajes y contadores, sin duplicados.
- [x] Una columna en móvil, dos desde 900 px y tres desde 1180 px.
- [x] Pruebas Go y `tsc`/`vite build` en verde.
- [x] Feature flag `CRM_SUITE` y navegación de rollback: con `CRM_SUITE=false` la bandeja
  redirige al chat y vuelve la navegación clásica; con la variable ausente o distinta de
  `false` la bandeja queda activa.
- [x] Filtros «míos/IA», plantillas y tareas dentro del panel de contacto: los tres
  filtros devuelven la lista correcta, las plantillas se crean, se listan y se insertan en
  el compositor con `{{nombre}}` resuelto, y las tareas del contacto se crean desde el
  panel.
- [x] Contadores sin leer en conversaciones, no en mensajes sueltos (`conversacionesSinLeer`).
- [x] El flujo de eventos manda un evento inicial: sin él los proxies lo retenían y la
  interfaz se quedaba en «Reconectando…».
- [x] La mascota flotante se aparta en la bandeja, donde tapaba el panel de contacto.
- [x] **Desplegado en producción** (26 nov 2026): backend con `railway up --ci` y web
      con el push a `main`. La suite quedó encendida tras verificar con el flag apagado:
      `crmSuite=false` devuelve la navegación clásica, `crmSuite=true` enciende la bandeja.
      En producción se ven las 221 conversaciones reales y el CRM con 54 contactos.
- [x] Lo que solo aparece con datos de verdad: los nombres que eran identificadores crudos
      (`5191…@s.whatsapp.net`) se muestran con su número; los adjuntos que no se pueden
      bajar salen como una tarjeta con la explicación y no como una imagen rota; y si
      WhatsApp no está conectado, la bandeja lo dice arriba y enlaza a Canales.
- [ ] Envío real de texto, imagen y audio: falta volver a vincular WhatsApp. En
      producción `whatsmeow_sessions` está vacía, así que tampoco bajan los adjuntos
      (116 filas en `wa_media`, ninguna con bytes). Es lo único que bloquea el envío.

### F2. CRM

- Listado de contactos con búsqueda, etiquetas, empresa y opt-out.
- Ficha 360: conversación, negocios, tareas, notas y campos.
- Empresas y asociación de contactos.
- Embudo en tablero y lista; crear negocio desde contacto o conversación.
- Tareas reutilizando la Agenda; filtros por negocio y vencimiento.
- Importación CSV con vista previa, deduplicación por teléfono y reporte de errores.

#### Estado de F2 (26 nov 2026)

Hecho:

- [x] **Sección CRM** con tres pestañas: contactos, empresas y embudo. La barra lateral
      gana el grupo «Vender» con CRM, Campañas y Analítica; «Ventas» deja de ser la
      puerta de entrada.
- [x] **Listado de contactos** (`/api/crm/contactos`): búsqueda por nombre, alias,
      teléfono o empresa; filtros de sin leer, no escribir y con empresa; paginación;
      y en cada fila las etiquetas, los negocios abiertos, lo último que se dijo y el
      selector de empresa.
- [x] **Empresas** (`/api/crm/empresas`): alta con nombre, identificación y sector;
      búsqueda; archivo; lista de contactos de cada empresa. No se repiten dos empresas
      con el mismo nombre.
- [x] **Asociación** de una empresa con un contacto, en ambos sentidos: desde la
      lista de contactos y desde la ficha de la empresa.
- [x] Migración `0039_crm_empresas.sql` aplicada en `ros_demo`, `ros_test` y **producción**.
- [x] La bandeja enlaza con la ficha 360 del contacto («Ficha» en el panel de contacto).
- [x] Pruebas Go del repositorio y del servicio, `tsc` y `vite build` en verde.
- [x] **Ficha 360 completa**: datos, empresa (y se cambia desde ahí), tareas, negocios,
      conversación y actividad, con un botón para abrir el negocio desde la ficha y otro
      para abrir la conversación en la bandeja. El backend responde la empresa del
      contacto (`empresaId`).
- [x] **Importación de CSV** (`/api/crm/importar/vista` y `/api/crm/importar`): vista
      previa obligatoria antes de escribir, deduplicación por teléfono contra la base y
      dentro del mismo archivo, cabeceras reconocidas por contenido y en cualquier
      orden, coma o punto y coma, y reporte final línea por línea de lo importado y lo
      saltado. Probado contra datos reales de producción: detecta el contacto que ya
      existe sin escribir nada.
- [x] **Las rutas viejas de «Ventas» ya no son la puerta de entrada**: `/ventas` lleva a
      `/crm/embudo`, `/ventas/reportes` a `/analitica`, `/ventas/campanias` a
      `/campanas` y `/ventas/secuencias` a `/secuencias`. Las páginas y las APIs viejas
      siguen existiendo; con la suite apagada las direcciones viejas se quedan donde
      estaban, porque el cambio de rutas llega con la suite y no antes.

- [x] **Embudo en tablero y en lista**: el tablero sigue igual (arrastrar tarjetas de
      una etapa a otra) y al lado hay una vista de lista, con una fila por negocio
      —nombre, etapa, cliente, monto y estado— y filtro por etapa. El tablero
      ahora manda el número interno del negocio, que es lo que usan las tareas
      para apuntar a él.
- [x] **Crear negocio desde la conversación**: con el cliente abierto en la bandeja
      se abre un negocio sin salir del chat; solo se pone el título y, si se quiere,
      el monto. Si no se pone título, el negocio se llama como el cliente. El
      negocio entra en la primera etapa del embudo por defecto, que es donde
      empieza cualquier venta (`POST /api/bandeja/{jid}/negocio`).
- [x] **Agenda con filtros**: por vencimiento (todas, vencidas, hoy, mañana, esta
      semana, sin fecha) y por negocio, combinables. Cada tarea muestra su negocio
      al lado.

### F3. Agentes

- Lista con estado, número asignado, versión publicada y consumo.
- Editor por pestañas: prompt, modelo, herramientas, habilidades, disparadores, handoff y presupuesto.
- Versiones inmutables, publicar, rollback y comparar.
- Panel de prueba con conversación simulada, sin enviar WhatsApp.
- Runs con traza, tokens, costo, latencia, error y herramientas usadas.
- Consumo por agente y alerta de presupuesto.

### F4. Conocimiento y casos

- Carga de PDF, DOCX, TXT, MD, URL y FAQ; estado de indexación.
- Fragmentos visibles y búsqueda de prueba.
- Asignación de fuentes a una versión del agente.
- Enrutadores por número, keyword, horario y etiqueta.
- Seguimientos con disparadores nuevos sobre el motor existente.
- Casos: crear, responder, resolver, reactivar IA y alertas.

### F5. Canales y campañas

- Varios números con QR/Meta, estado, reconexión y prueba.
- Plantillas con variables, vista previa, validación y sincronización Meta.
- Horarios por cuenta y por agente.
- Webhooks de entrada/salida con firma, reintentos y log.
- Automatizaciones básicas: keyword, etiqueta, etapa, silencio y webhook.
- Campañas con plantilla, audiencia por etiqueta/etapa/empresa, supresión y métricas.

### F6. Cierre

- Analítica de bandeja, agentes, campañas y ventas.
- Consultas reproducibles; cada métrica se puede recalcular con SQL.
- Pruebas de carga de la lista y del envío.
- Revisión de seguridad: autorización, XSS en mensajes, SSRF en webhooks, prompt injection en conocimiento.
- Cutover: nueva navegación por defecto, rutas viejas redirigidas, APIs viejas mantenidas.

## 10. Criterios de aceptación

| Fase | Criterio |
|---|---|
| F0 | La app compila; todas las rutas nuevas cargan; las viejas redirigen; no hay regresiones visuales |
| F1 | Se recibe, ve y responde un WhatsApp real con texto, imagen y audio; el contador y el estado se actualizan sin recargar; pausar IA detiene la respuesta automática |
| F2 | Se importan 1.000 contactos con errores visibles; un contacto se abre desde el CRM y muestra conversación, negocio y tareas; el Kanban sigue funcionando |
| F3 | Dos agentes con prompts distintos responden según su número; publicar una versión no altera la anterior; rollback funciona; el costo cuadra con los turnos |
| F4 | Un PDF indexado responde con fragmentos citables; una keyword crea un caso y pausa la IA; el caso se resuelve y reactiva |
| F5 | Dos números conviven; una plantilla se previsualiza y se envía; una campaña respeta opt-out y ritmo; un webhook firmado se registra |
| F6 | Las métricas de bandeja/agente/campaña cuadran con SQL; 277+ pruebas Go pasan; `tsc` y `vite build` pasan; recorrido E2E sin errores de consola |

## 11. Riesgos y mitigación

| Riesgo | Mitigación |
|---|---|
| Ban de WhatsApp por envíos masivos | Ritmo conservador, opt-out, horarios, calentamiento y pausa automática por fallos |
| Duplicados por reintentos/webhooks | Idempotencia por `msg_id` y `cuenta_id`; unique e inserts `on conflict` |
| RAG inventa o filtra datos | Umbral, citas, instrucciones del sistema, conocimiento delimitado y prueba por agente |
| Costo del modelo se dispara | Tope por turno, por agente y diario; corte y alerta |
| Migración multi-cuenta rompe índices | Migración aditiva, backfill, pruebas con datos reales y rollback |
| Pérdida de datos al fusionar contactos | Transacción, vista previa, log de cambios y prohibición de borrar el origen |
| Alcance se vuelve interminable | Fases cerradas; lo excluido no se implementa sin una decisión nueva |
| Copia de licencia | `NOTICE` con MIT de Deskcomm y aviso en archivos derivados |

## 12. Cutover y rollback

1. Desplegar migraciones aditivas con la suite apagada.
2. Backfill de conversaciones y contadores en job idempotente.
3. Encender `CRM_SUITE` para el dueño; validar con datos reales.
4. Publicar la nueva navegación; las rutas viejas redirigen.
5. Mantener `/api/ventas/*` y `/api/bandeja/*` durante al menos una release.
6. Rollback: apagar el flag y restaurar la navegación vieja. No se borran tablas ni datos.
7. Limpieza posterior: retirar páginas viejas, conservar APIs y redirecciones.

## 13. Primer paso recomendado

Empezar por **F0 + F1**. Es el cambio que más percepciones mejora: convierte WhatsApp en una bandeja usable y deja el CRM/agentes para después sin bloquear la operación. En dos semanas debería existir una bandeja real, no un mockup.

Antes de escribir código hay que confirmar tres decisiones:

1. **Un solo dueño** (recomendado) o multiusuario desde el inicio.
2. **whatsmeow + Meta** (recomendado) o evaluar WAHA.
3. **Bandeja primero** (recomendado) o agentes primero.

---

### Atribución

Este plan toma como referencia funcional DeskcommCRM, MIT License, Copyright (c) 2026 Rafael Melgaço. Si se reutiliza código, se conservará el aviso completo en `NOTICE` y en los archivos derivados.