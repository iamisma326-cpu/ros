-- los webhooks de salida.
--
-- Ros ya recibe de Meta; esto es lo contrario: avisar a un sistema del dueño
-- cuando pasa algo. Se entrega con reintentos y firma, porque un webhook que se
-- pierde en silencio es peor que no tenerlo: el dueño cree que su CRM se enteró.

create table if not exists webhooks (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    nombre      text not null,
    url         text not null,
    -- con qué se firma el cuerpo; el receptor lo usa para saber que somos
    -- nosotros y no cualquiera que descubrió la URL
    secreto     text not null default '',
    -- vacío = todos los eventos
    eventos     text[] not null default '{}',
    activo      boolean not null default true,
    creado      timestamptz not null default now(),
    actualizado timestamptz not null default now()
);

create index if not exists webhooks_owner on webhooks (owner_id, activo);

-- una fila por intento de entrega. Se guarda el cuerpo exacto que se mandó:
-- cuando el receptor dice «me llegó mal», hay que poder mirarlo.
create table if not exists webhook_entregas (
    id             bigint generated always as identity primary key,
    webhook_id     bigint not null references webhooks(id) on delete cascade,
    evento         text not null,
    cuerpo         jsonb not null,
    estado         text not null default 'pendiente'
        check (estado in ('pendiente', 'entregado', 'fallido')),
    intentos       int not null default 0,
    ultimo_error   text not null default '',
    proximo_intento timestamptz not null default now(),
    creado         timestamptz not null default now(),
    entregado_en   timestamptz
);

create index if not exists webhook_entregas_pendientes
    on webhook_entregas (proximo_intento) where estado = 'pendiente';
create index if not exists webhook_entregas_webhook
    on webhook_entregas (webhook_id, creado desc);
