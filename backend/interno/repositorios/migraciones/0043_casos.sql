-- los casos: lo que la IA dejó de atender.
--
-- Hasta aquí, cuando un chat se pausaba (por handoff o por una regla del
-- enrutador) el dueño solo veía una conversación detenida en la bandeja: no
-- había forma de saber cuántas había, por qué, ni de cerrarlas.
--
-- Un caso es esa unidad de trabajo: una conversación que necesita a una
-- persona. No reemplaza a la bandeja (los mensajes siguen en `messages`): la
-- bandeja es el chat, el caso es el trabajo pendiente sobre ese chat.

create table if not exists casos (
    id            bigint generated always as identity primary key,
    owner_id      text not null default 'dueno',
    chat_jid      text not null,
    agente_id     bigint references agentes(id) on delete set null,
    turno_id      bigint,
    -- por qué llegó a una persona
    motivo        text not null default '',
    estado        text not null default 'abierto'
        check (estado in ('abierto', 'en_curso', 'resuelto')),
    -- qué pasó, en una línea, para poder mirar la lista sin abrir cada caso
    resumen       text not null default '',
    resolucion    text not null default '',
    creado        timestamptz not null default now(),
    actualizado   timestamptz not null default now(),
    resuelto_en   timestamptz
);

-- lo que se dijo dentro del caso: la respuesta que mandó el dueño, la nota de
-- quién lo tomó, el cambio de estado.
create table if not exists caso_mensajes (
    id        bigint generated always as identity primary key,
    caso_id   bigint not null references casos(id) on delete cascade,
    autor     text not null default 'sistema'
        check (autor in ('agente', 'persona', 'sistema')),
    texto     text not null default '',
    creado    timestamptz not null default now()
);

-- la lista de trabajo: abiertos primero y los más nuevos arriba
create index if not exists casos_pendientes
    on casos (owner_id, estado, creado desc);

create index if not exists casos_chat on casos (chat_jid, creado desc);

create index if not exists caso_mensajes_caso on caso_mensajes (caso_id, creado);

-- un chat no puede tener dos casos sin resolver: dos personas contestando lo
-- mismo es peor que una esperando. Lleva el dueño porque el índice es el que
-- usa el `on conflict` al abrir el caso.
create unique index if not exists casos_abierto_por_chat
    on casos (owner_id, chat_jid) where estado <> 'resuelto';
