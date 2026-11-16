-- fase 6: el agente.
--
-- cinco tablas. el agente no es un script: recibe mensajes, piensa en turnos,
-- recuerda cosas y puede programar trabajo futuro. cada una de esas cosas
-- necesita donde vivir.
--
-- tablas en ingles, columnas en español (§14.13). los nombres de tabla siguen
-- el estilo de las que ya existen.

-- un hilo es una conversacion con el agente. hoy hay un hilo por chat de
-- whatsapp, pero la tabla no lo asume: el hilo manda, el chat es un atributo.
create table if not exists hilos (
    id            bigint generated always as identity primary key,
    owner_id      text not null default 'dueno',
    chat_jid      text not null,
    titulo        text not null default '',
    -- el hilo puede quedar en pausa para que el agente no responda
    pausado       boolean not null default false,
    creado        timestamptz not null default now(),
    actualizado   timestamptz not null default now()
);

create unique index if not exists hilos_chat on hilos (owner_id, chat_jid);

-- un turno es "el agente piensa y responde una vez".
--
-- el estado es lo que permite que dos mensajes seguidos no se pisen: el
-- segundo espera en 'queued' hasta que el primero termine.
create table if not exists turnos (
    id             bigint generated always as identity primary key,
    hilo_id        bigint not null references hilos(id) on delete cascade,
    -- que disparo el turno. 'mensaje' es un whatsapp entrante, 'manual' una
    -- peticion, 'programado' un cron (§15.11)
    origen         text not null default 'mensaje'
        check (origen in ('mensaje', 'manual', 'programado')),
    -- id de la fuente. el indice unico de abajo lo usa para no crear dos
    -- turnos por el mismo mensaje cuando whatsapp lo reenvia
    source_id      text not null default '',
    -- que dijo el usuario, ya resuelto y en texto
    instruccion    text not null default '',
    estado         text not null default 'queued'
        check (estado in ('queued', 'running', 'done', 'failed', 'cancelled')),
    -- la respuesta final que se entrego por whatsapp, si hubo
    respuesta      text not null default '',
    error          text not null default '',
    -- coste del turno. se mide, no se estima (§15.9)
    tokens_entrada bigint not null default 0,
    tokens_salida  bigint not null default 0,
    coste_usd      numeric(12, 6) not null default 0,
    intentos       int not null default 0,
    creado         timestamptz not null default now(),
    empezado       timestamptz,
    terminado      timestamptz
);

-- idempotencia: el mismo mensaje no genera dos turnos
create unique index if not exists turnos_fuente
    on turnos (hilo_id, source_id) where source_id <> '';

-- la cola. este indice parcial es lo que hace barato el "dame el siguiente"
create index if not exists turnos_pendientes
    on turnos (creado) where estado = 'queued';

-- el historial de un hilo, y el "como va este turno"
create index if not exists turnos_hilo on turnos (hilo_id, creado desc);

-- lo que pasa dentro de un turno: cada llamada a una herramienta, cada
-- respuesta parcial. sirve para depurar por que el agente hizo lo que hizo.
create table if not exists eventos_turno (
    id         bigint generated always as identity primary key,
    turno_id   bigint not null references turnos(id) on delete cascade,
    tipo       text not null
        check (tipo in ('mensaje', 'herramienta', 'respuesta', 'error', 'fin')),
    -- nombre de la herramienta, si el evento es una llamada
    herramienta text not null default '',
    contenido   text not null default '',
    -- argumentos y resultado en json, para poder reconstruir la decision
    datos       jsonb,
    creado      timestamptz not null default now()
);

create index if not exists eventos_turno_de on eventos_turno (turno_id, creado);

-- memoria del agente. cinco areas fijas (§15.5), no un cajon de sastre.
--
-- se archiva, no se borra: saber que olvido algo y cuando es parte de la
-- memoria.
create table if not exists memoria (
    id             bigint generated always as identity primary key,
    owner_id       text not null default 'dueno',
    area           text not null
        check (area in ('sobre-mi', 'preferencias', 'personas', 'rutinas', 'lecciones')),
    slug           text not null check (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    texto          text not null check (char_length(texto) <= 4000),
    -- stated = el dueno lo dijo; observed = el agente lo dedujo;
    -- tentative = hipotesis sin confirmar
    estado         text not null default 'stated'
        check (estado in ('stated', 'observed', 'tentative')),
    archivada_en   timestamptz,
    archivada_por  text,
    motivo_archivo text,
    creada         timestamptz not null default now(),
    actualizada    timestamptz not null default now()
);

-- una sola nota activa por area+slug. las archivadas no chocan
create unique index if not exists memoria_activa
    on memoria (owner_id, area, slug) where archivada_en is null;

create index if not exists memoria_area on memoria (owner_id, area, actualizada desc);

-- tareas: lo que el agente decidio hacer y todavia no termino.
create table if not exists tareas (
    id         bigint generated always as identity primary key,
    owner_id   text not null default 'dueno',
    titulo     text not null,
    detalle    text not null default '',
    estado     text not null default 'pendiente'
        check (estado in ('pendiente', 'en-curso', 'hecha', 'cancelada')),
    -- cuando hay que hacerla, si es que hay fecha
    vence      timestamptz,
    creada     timestamptz not null default now(),
    actualizada timestamptz not null default now()
);

create index if not exists tareas_abiertas on tareas (owner_id, vence)
    where estado in ('pendiente', 'en-curso');

-- columnas de configuracion del agente en la tabla que ya existe.
-- preferences es clave/valor, asi que esto solo documenta las claves nuevas:
--   llm.modelo, llm.max_tokens, agente.activo, agente.tope_diario_usd
alter table preferences add column if not exists actualizada timestamptz not null default now();
