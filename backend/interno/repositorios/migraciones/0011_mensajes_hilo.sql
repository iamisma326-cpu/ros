-- 0011: los mensajes del hilo, tal como los ve la interfaz.
--
-- `messages` son los mensajes crudos de whatsapp (jid, media, quote) y no
-- sirven para pintar un chat web. se separa a proposito: `messages` es la
-- ingesta de un canal; esta tabla es la conversacion del agente, venga de
-- donde venga.
--
-- va en su propia migracion porque la 0010 ya estaba aplicada cuando se
-- anadio la tabla.

create table if not exists mensajes_hilo (
    id       bigint generated always as identity primary key,
    hilo_id  bigint not null references hilos(id) on delete cascade,
    papel    text not null check (papel in ('user', 'assistant')),
    texto    text not null default '',
    -- el turno que produjo este mensaje; nulo en los del dueno
    turno_id bigint references turnos(id) on delete set null,
    creado   timestamptz not null default now()
);

create index if not exists mensajes_hilo_hilo on mensajes_hilo (hilo_id, creado, id);
