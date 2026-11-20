-- fase 5: el seguimiento automatico.
--
-- una secuencia es una lista de mensajes con su espera, y una inscripcion es un
-- negocio caminando esa lista. lo que se guarda aqui es el PLAN y el ESTADO del
-- plan; el texto de cada paso lo escribe el dueno, no lo escribe el modelo.
--
-- por que una tabla y no un cron por cliente: el cron despertaria a una hora
-- fija y el paso 2 tiene que salir 48 horas despues del 1, que salio cuando
-- salio. el motor es un ticker que compara `proximo_envio` contra el reloj, y
-- eso necesita una columna, no una programacion.

create table if not exists secuencias (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    nombre      text not null,

    -- el embudo al que pertenece. null = vale para cualquier negocio. sirve de
    -- filtro: inscribir un negocio de otro embudo es casi siempre un error de
    -- dedo, y aceptarlo en silencio le manda 3 mensajes de "que paso con tu
    -- compra" a alguien que vino a otra cosa.
    embudo_id   bigint references embudos (id) on delete set null,

    -- apagada de fabrica. una secuencia nueva no manda nada hasta que alguien
    -- la enciende a proposito, y encenderla es una decision, no un descuido.
    activa      boolean not null default false,

    -- la ventana del dueno, en SU huso. guardar la hora en UTC y esperar que
    -- cada lectura la convierta es como aparecen los mensajes a las 4 de la
    -- manana: se guarda "09:00 en America/Lima", no "14:00 UTC".
    huso        text not null default 'UTC',
    dias        text[] not null default '{lun,mar,mie,jue,vie}',
    hora_inicio time not null default '09:00',
    hora_fin    time not null default '18:00',

    creado      timestamptz not null default now(),
    actualizado timestamptz not null default now()
);

-- un dia mal escrito ('lunes' en vez de 'lun') no da error en ningun sitio:
-- simplemente no coincide con ningun dia de la semana y la secuencia no manda
-- nunca. el check lo convierte en un error al crear.
do $$
begin
    if not exists (
        select 1 from pg_constraint where conname = 'secuencias_dias_check'
    ) then
        alter table secuencias add constraint secuencias_dias_check
            check (dias <@ array['lun', 'mar', 'mie', 'jue', 'vie', 'sab', 'dom']::text[]
                   and cardinality(dias) > 0);
    end if;
end $$;

create table if not exists secuencia_pasos (
    id           bigint generated always as identity primary key,
    secuencia_id bigint not null references secuencias (id) on delete cascade,
    orden        int not null,

    -- horas de espera ANTES de este paso, contadas desde el paso anterior (o
    -- desde la inscripcion, si es el primero). no desde el inicio: si fuera
    -- desde el inicio, reordenar los pasos cambiaria todos los tiempos.
    espera_horas int not null default 24,

    texto        text not null,

    -- ramificacion minima: {"etapas": [ids]}. vacia = en cualquier etapa
    -- abierta. si el negocio se movio a otra etapa, el paso NO sale y la
    -- inscripcion se cierra: mandarle "sigues interesado?" a quien ya esta en
    -- "propuesta enviada" es la forma de parecer un robot.
    condicion    jsonb not null default '{}'::jsonb,

    unique (secuencia_id, orden)
);

create table if not exists secuencia_inscripciones (
    id            bigint generated always as identity primary key,
    secuencia_id  bigint not null references secuencias (id) on delete cascade,
    negocio_id    bigint not null references negocios (id) on delete cascade,
    contacto_jid  text not null references contacts (jid) on delete cascade,

    -- cuantos pasos llevan hechos. el paso se identifica por `orden`, no por
    -- indice: los pasos se pueden reordenar y el 2 no siempre es el segundo.
    paso_actual   int not null default 0,

    estado        text not null default 'activa'
                  check (estado in ('activa', 'pausada', 'terminada', 'cancelada')),

    -- cuando toca el proximo paso, ya calculado dentro de la ventana del dueno.
    -- null = reclamada por el motor ahora mismo (ver TomarInscripcion) o
    -- pausada con el reloj en pausa.
    proximo_envio timestamptz,

    -- por que termino. vocabulario cerrado en go y no en la base: igual que los
    -- tipos de actividad, un valor viejo no debe reventar un update.
    -- respondio | sin_etapa | cerrado | optout | agotada | fallido | manual
    motivo_fin    text,

    -- los envios fallidos se reintentan un par de veces y despues se rinden.
    -- reintentar para siempre cada 5 minutos contra un whatsapp desconectado es
    -- un bucle que nadie mira y que se descubre por el gasto.
    intentos      int not null default 0,
    ultimo_error  text,

    creado        timestamptz not null default now(),
    actualizado   timestamptz not null default now()
);

-- un negocio no esta dos veces en la misma secuencia. parcial sobre las vivas:
-- terminada y cancelada se pueden repetir (un negocio puede volver a entrar al
-- seguimiento seis meses despues) y ademas asi el indice no crece con la
-- historia, que es la parte que crece.
create unique index if not exists inscripcion_unica
    on secuencia_inscripciones (secuencia_id, negocio_id)
    where estado in ('activa', 'pausada');

-- lo que mira el motor cada pocos minutos: las que ya tocan.
--
-- parcial porque las terminadas son la mayoria con el tiempo, y esta consulta
-- corre para siempre. con el indice "que toca ahora" cuesta lo que mide la
-- respuesta, no lo que mide la tabla.
create index if not exists inscripciones_vencidas
    on secuencia_inscripciones (proximo_envio) where estado = 'activa';

-- la ficha del negocio pregunta "este negocio tiene seguimiento?" y el freno al
-- responder pregunta "este contacto esta en alguno?".
create index if not exists inscripciones_por_negocio
    on secuencia_inscripciones (negocio_id) where estado in ('activa', 'pausada');

create index if not exists inscripciones_por_contacto
    on secuencia_inscripciones (contacto_jid) where estado in ('activa', 'pausada');
