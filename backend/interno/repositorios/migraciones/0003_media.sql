-- media: los adjuntos que antes se tiraban a la basura.
--
-- hasta ahora una foto sin pie desaparecia: no habia ni el archivo ni la
-- referencia. esta tabla guarda la metadata siempre, y los bytes solo cuando
-- alguien los pide (o cuando el mensaje es pequeno). asi una foto que nadie
-- abre no ocupa espacio.
--
-- el tipo se llama "kind" y no "tipo" para seguir la convencion de la tabla
-- messages, donde la columna ya se llama asi. las tablas van en ingles y las
-- columnas en español (§14.13), pero los nombres de columna que ya existen
-- manda el que ya existe.

create table if not exists wa_media (
    id          bigint generated always as identity primary key,
    -- el mensaje al que pertenece. no hay foreign key a messages porque un
    -- media puede llegar antes (historial) o sin texto que guardar
    msg_id      text not null,
    chat_jid    text not null,
    -- imagen | video | audio | documento | sticker
    kind        text not null,
    mime        text not null default '',
    -- nombre original del archivo, solo para documentos
    nombre      text not null default '',
    -- tamano en bytes del archivo, para no descargar cosas enormes a ciegas
    tamano      bigint not null default 0,
    -- los bytes. null = todavia no descargado (se baja a demanda)
    contenido   bytea,
    descargado  timestamptz,
    creado      timestamptz not null default now(),
    -- el mensaje puede repetirse (historysync + en vivo): se queda uno
    unique (msg_id, chat_jid)
);

-- para pedir un media por su mensaje, que es lo que hace la ruta /api/media
create index if not exists wa_media_msg on wa_media (msg_id, chat_jid);

-- los adjuntos de un chat, para pintar el hilo
create index if not exists wa_media_chat on wa_media (chat_jid, creado desc);

-- los pendientes de descargar: el job que precarga usa esto
create index if not exists wa_media_pendientes on wa_media (creado)
    where contenido is null;

-- los dos indices que el plan dejaba pendientes (§4.2 del ESTADO, §14.13).
-- van aqui y no en una migracion aparte porque son aditivos y baratos.
create index if not exists messages_recibidos on messages (ts desc) where from_me = false;
create index if not exists contacts_num on contacts (num) where num is not null;
