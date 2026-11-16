-- 0016: la boveda del dueno: logins y tarjetas.
--
-- el secreto (contrasena, clave del autenticador, numero de tarjeta) se guarda
-- cifrado con la boveda de servicios/boveda.go (aes-256-gcm con BOVEDA_CLAVE).
-- en claro solo quedan los datos que la interfaz necesita para pintar la lista
-- sin abrir el secreto: usuario, origen, marca y ultimos cuatro digitos.
--
-- eso no es un detalle de rendimiento: el contrato de la interfaz muestra la
-- lista sin pedir contrasenas, y guardar el secreto en claro para "simplificar"
-- convertiria un robo de base en un robo de cuentas.
-- ojo: boveda_entradas ya existe desde 0008 y la usa app_connections para los
-- tokens de oauth. por eso estas tablas llevan otro nombre: un "create table if
-- not exists" con el mismo nombre no falla, se salta, y luego el indice revienta
-- (paso en produccion). Las columnas del dueno van en boveda_elementos.
create table if not exists boveda_elementos (
    id            bigint generated always as identity primary key,
    uuid          uuid not null default gen_random_uuid() unique,
    owner_id      text not null default 'dueno',
    tipo          text not null check (tipo in ('login', 'card')),
    etiqueta      text not null,
    origen        text not null default '',
    -- login
    usuario       text not null default '',
    -- el secreto va cifrado; nulo mientras no se haya puesto
    secreto       bytea,
    tiene_totp    boolean not null default false,
    totp_cifrado  bytea,
    -- tarjeta
    marca         text not null default '',
    ultimos4      text not null default '',
    titular       text not null default '',
    caduca_mes    int  not null default 0,
    caduca_anio   int  not null default 0,
    creado        timestamptz not null default now(),
    actualizado   timestamptz not null default now()
);

create index if not exists boveda_elementos_por_dueno on boveda_elementos (owner_id, tipo, etiqueta);

-- el registro de lo que el agente hizo con la boveda: es lo que el dueno mira
-- para decidir si confia. sin esto la boveda es una caja negra.
create table if not exists boveda_actividad (
    id        bigint generated always as identity primary key,
    uuid      uuid not null default gen_random_uuid() unique,
    owner_id  text not null default 'dueno',
    momento   timestamptz not null default now(),
    accion    text not null,
    origen    text not null default '',
    entrada_id bigint references boveda_elementos(id) on delete set null,
    tipo_entrada text not null default '',
    tarea     text not null default '',
    motivo    text not null default '',
    importe_minor bigint,
    moneda    text
);

create index if not exists boveda_actividad_por_dueno
    on boveda_actividad (owner_id, momento desc);

-- sesiones abiertas por el agente en sitios donde el dueno tiene login
create table if not exists boveda_sesiones (
    id       bigint generated always as identity primary key,
    uuid     uuid not null default gen_random_uuid() unique,
    owner_id text not null default 'dueno',
    origen   text not null default '',
    etiqueta text not null default '',
    abierta  timestamptz not null default now(),
    ultima   timestamptz not null default now()
);
