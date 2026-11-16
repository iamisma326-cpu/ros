-- fase 1: esquema propio del CRM. las whatsmeow_* las crea el sqlstore solo.
-- nombres de tabla y columna en ingles; el resto del proyecto en español.

create table if not exists preferences (
    clave       text primary key,
    valor       jsonb not null,
    actualizado timestamptz not null default now()
);

create table if not exists contacts (
    jid         text primary key,
    num         text,
    nombre      text,
    alias       text,
    avatar_url  text,
    creado      timestamptz not null default now()
);

create table if not exists conversations (
    id          bigserial primary key,
    chat_jid    text not null unique,
    titulo      text,
    archivada   boolean not null default false,
    fijada      boolean not null default false,
    creado      timestamptz not null default now()
);

create table if not exists messages (
    id            bigserial primary key,
    msg_id        text not null,
    chat_jid      text not null,
    sender_jid    text not null,
    from_me       boolean not null default false,
    ts            timestamptz not null,
    kind          text not null default 'texto',
    texto         text,
    caption       text,
    quoted_msg_id text,
    reenviado     boolean not null default false,
    efimero       boolean not null default false,
    ingest_source text not null default 'live',
    raw           jsonb,
    unique (msg_id, chat_jid)
);

-- el inbox siempre ordena por fecha descendente dentro de un chat
create index if not exists messages_chat_ts on messages (chat_jid, ts desc);

create table if not exists channel_sessions (
    id          bigserial primary key,
    nombre      text not null unique,
    contenido   bytea not null,
    actualizado timestamptz not null default now()
);
