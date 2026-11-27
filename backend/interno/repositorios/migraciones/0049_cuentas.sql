-- las cuentas de canal.
--
-- Hoy Ros tiene una sesión de WhatsApp y una configuración de Meta. Esta tabla
-- es el registro de cuentas: qué números existen, con qué proveedor y cuántas
-- conversaciones tiene cada una. Es el paso previo a tener dos sesiones vivas a
-- la vez, que necesita un worker de whatsmeow por sesión y no lo hace esto.
--
-- Con la fila creada, lo que ya funciona es: cada conversación sabe por qué
-- cuenta entró, la bandeja se puede filtrar por cuenta y el envío puede elegir
-- la cuenta cuando haya más de una.

create table if not exists canal_cuentas (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    proveedor   text not null
        check (proveedor in ('whatsapp', 'meta', 'telegram', 'web')),
    nombre      text not null,
    telefono    text not null default '',
    -- el id del proveedor: phone_number_id en Meta, lo que toque en cada uno
    identificador text not null default '',
    estado      text not null default 'conectada'
        check (estado in ('conectada', 'desconectada')),
    creado      timestamptz not null default now()
);

-- una cuenta por proveedor e identificador: dos filas con el mismo número son
-- dos formas de no saber por dónde entró un mensaje
create unique index if not exists canal_cuentas_identificador
    on canal_cuentas (owner_id, proveedor, identificador);

alter table conversations add column if not exists cuenta_id bigint
    references canal_cuentas(id) on delete set null;

create index if not exists conversations_cuenta on conversations (cuenta_id);
