-- fase 6: campanias.
--
-- una campania es UN texto que sale a MUCHOS, y por eso es la unica parte de
-- Ros que puede perder el numero. Todo lo que hay aqui esta elegido para que el
-- error se vea antes de mandar: la audiencia se congela en filas (no se
-- recalcula en cada envio), cada excluido lleva su motivo escrito, y el veto del
-- contacto se vuelve a mirar justo antes de cada mensaje, no cuando se preparo.
--
-- por que dos tablas y no una: el estado de la campania (borrador, en curso) y
-- el estado de cada persona (pendiente, enviado, excluido) cambian a ritmos
-- distintos. Mezclarlos obligaria a reescribir la cabecera por cada mensaje.

create table if not exists envios (
    id              bigint generated always as identity primary key,
    uuid            uuid not null default gen_random_uuid(),
    owner_id        text not null default 'dueno',
    nombre          text not null,

    -- borrador → listo (audiencia armada) → en_curso → terminado.
    --
    -- `preparando` y `fallido` del plan no estan: un estado que dura lo que dura
    -- una transaccion (o al que solo se llega cuando el mundo se rompe) no se
    -- puede probar ni el dueno sabe que hacer con el. El fallo sistemico PAUSA,
    -- que es un estado accionable: se arregla WhatsApp y se reanuda.
    estado          text not null default 'borrador'
                    check (estado in ('borrador', 'listo', 'programado', 'en_curso',
                                      'pausado', 'terminado', 'cancelado')),

    -- el texto que sale. `{{nombre}}` se reemplaza por el nombre del contacto;
    -- no hay mas marcadores y la lista es cerrada (lo valida el servicio): una
    -- plantilla con `{{empresa}}` que nadie rellena manda las llaves al cliente.
    plantilla       text not null default '',

    -- que contactos entran. jsonb porque es un objeto que se edita entero desde
    -- la pantalla; el ritmo y los fallos NO van aqui porque se tocan en cada
    -- latido y leer-modificar-escribir un jsonb en cada vuelta es como se
    -- pierden escrituras.
    filtros         jsonb not null default '{}'::jsonb,

    -- cuantos mensajes por minuto. 6 de fabrica: un numero de WhatsApp que
    -- arranca mandando 60 seguidos parece un bot y lo cierran. El tope de 20 es
    -- deliberadamente bajo: esto no es un ESP, es el numero del negocio.
    por_minuto      int not null default 6 check (por_minuto between 1 and 20),

    programado_para timestamptz,

    -- por que esta en pausa, para que la pantalla lo diga. null = no lo esta.
    motivo_pausa    text,

    -- fallos de envio consecutivos. Al quinto se pausa: cinco seguidos no son
    -- cinco clientes con un problema, es la linea caida.
    fallos_seguidos int not null default 0,

    creado          timestamptz not null default now(),
    actualizado     timestamptz not null default now()
);

create unique index if not exists envios_uuid on envios (uuid);

create table if not exists envio_destinatarios (
    id               bigint generated always as identity primary key,
    envio_id         bigint not null references envios (id) on delete cascade,
    contacto_jid     text not null references contacts (jid) on delete cascade,

    -- `excluido` es una respuesta, no un error: la previa dice por que y la
    -- campania sigue. `fallido` tambien: el mensaje se intento y no salio.
    estado           text not null default 'pendiente'
                     check (estado in ('pendiente', 'enviado', 'entregado', 'leido',
                                       'fallido', 'excluido')),

    -- lista cerrada y con check: un motivo mal escrito no da error, solo deja de
    -- contarse en el resumen, y la previa miente. `cancelado` se usa cuando el
    -- dueno corta la campania: esos quedaron sin enviar y hay que poder contarlos.
    motivo_exclusion text
                     check (motivo_exclusion is null or motivo_exclusion in
                            ('bloqueado', 'optout', 'sin_telefono', 'duplicado',
                             'grupo', 'cancelado')),

    msg_id           text,
    error            text,
    enviado_en       timestamptz,

    unique (envio_id, contacto_jid)
);

-- lo que mira el motor: los que faltan de una campania en curso, en orden de
-- alta. Sin este indice, cada vuelta recorre la campania entera.
create index if not exists destinatarios_pendientes
    on envio_destinatarios (envio_id, id) where estado = 'pendiente';

-- el recibo de entrega busca la fila por msg_id cuando llega
create index if not exists destinatarios_por_msg
    on envio_destinatarios (msg_id) where msg_id is not null;

-- y las campanias programadas se buscan por su hora
create index if not exists envios_programados
    on envios (programado_para) where estado = 'programado';
