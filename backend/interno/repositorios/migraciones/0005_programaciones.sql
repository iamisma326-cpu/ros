-- programaciones: el agente despierta solo cada cierto tiempo.
--
-- son del plan §15.11: cron de 5 campos, zona horaria obligatoria, y "una vez"
-- o "repetida". el cron solo despierta; lo que se ejecuta es un turno.

create table if not exists programaciones (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    -- el hilo al que pertenece. una programacion sin chat no tiene a quien
    -- hablarle, y el agente nunca elige destinatario
    hilo_id     bigint not null references hilos (id) on delete cascade,
    nombre      text not null check (char_length(nombre) between 1 and 120),
    -- la instruccion que recibe el agente al despertar
    instruccion text not null check (char_length(instruccion) between 1 and 4000),

    -- cron de 5 campos: minuto hora dia-del-mes mes dia-de-la-semana
    cron        text not null,
    zona        text not null,
    tipo        text not null default 'repetida'
        check (tipo in ('una-vez', 'repetida')),

    estado      text not null default 'activa'
        check (estado in ('activa', 'pausada', 'terminada')),

    -- cuando toca la proxima. se calcula al crear y al ejecutar
    proxima     timestamptz not null,

    -- se incrementa en cada edicion; una escritura con revision vieja no debe
    -- pisar una nueva (§15.11, revision optimista)
    revision    bigint not null default 1,

    -- cuantas veces se salto por llegar tarde: si el proceso estuvo caido no
    -- se acumulan mil despertarse, se saltan
    saltos      int not null default 0,
    ultima_ejecucion timestamptz,

    creada      timestamptz not null default now(),
    actualizada timestamptz not null default now()
);

-- el planificador solo mira las activas que ya tocan
create index if not exists programaciones_tocan
    on programaciones (proxima) where estado = 'activa';

create index if not exists programaciones_hilo on programaciones (hilo_id, estado);

-- cada ejecucion queda registrada. sirve para ver que paso y para no repetir
-- una programacion del mismo minuto si dos procesos despiertan a la vez
create table if not exists ejecuciones_programacion (
    id              bigint generated always as identity primary key,
    programacion_id bigint not null references programaciones (id) on delete cascade,
    -- el turno que se creo, si se creo
    turno_id        bigint references turnos (id) on delete set null,
    -- programada, o saltada por llegar tarde / estar en pausa
    resultado       text not null default 'programada'
        check (resultado in ('programada', 'saltada', 'fallida')),
    motivo          text not null default '',
    toca            timestamptz not null,
    creada          timestamptz not null default now()
);

create index if not exists ejecuciones_programacion_rec
    on ejecuciones_programacion (programacion_id, creada desc);

-- una programacion no puede ejecutarse dos veces por el mismo instante
create unique index if not exists ejecuciones_programacion_unica
    on ejecuciones_programacion (programacion_id, toca);