-- los enrutadores: reglas que deciden qué agente atiende antes que el agente
-- por defecto y antes que sus propios disparadores.
--
-- Un enrutador agrupa reglas y tiene un agente de caída. Las reglas de todos
-- los enrutadores activos se evalúan juntas por prioridad: el dueño no tiene
-- que recordar en qué grupo dejó la regla que gana.
--
-- Los disparadores del agente (§0041) siguen existiendo y se evalúan después:
-- una regla explícita manda sobre un agente que «se activa solo».

create table if not exists enrutadores (
    id                 bigint generated always as identity primary key,
    owner_id           text not null default 'dueno',
    nombre             text not null,
    activo             boolean not null default true,
    -- a quién va lo que no encaja en ninguna regla. null = el agente por
    -- defecto de la cuenta.
    fallback_agente_id bigint references agentes(id) on delete set null,
    creado             timestamptz not null default now(),
    actualizado        timestamptz not null default now()
);

create unique index if not exists enrutadores_nombre
    on enrutadores (owner_id, lower(nombre));

create table if not exists enrutador_reglas (
    id            bigint generated always as identity primary key,
    enrutador_id  bigint not null references enrutadores(id) on delete cascade,
    -- numero mas alto gana. Es lo unico que decide el orden entre reglas de
    -- enrutadores distintos.
    prioridad     int not null default 0,
    -- a que agente manda. null + pausar = a una persona.
    agente_id     bigint references agentes(id) on delete set null,
    palabras_clave text[] not null default '{}',
    etiquetas      text[] not null default '{}',
    -- ventana horaria 'HH:MM'. vacias = a cualquier hora. una ventana que
    -- cruza la medianoche (22:00 a 06:00) se entiende como tal.
    desde         text not null default '',
    hasta         text not null default '',
    -- dias de la semana, 0 = domingo. vacio = todos.
    dias          int[] not null default '{}',
    zona          text not null default '',
    -- pausar la IA y dejar la conversacion en la bandeja para que la atienda
    -- una persona.
    pausar        boolean not null default false,
    creado        timestamptz not null default now()
);

create index if not exists enrutador_reglas_orden
    on enrutador_reglas (enrutador_id, prioridad desc, id);

comment on column enrutador_reglas.dias is
    '0 = domingo ... 6 = sabado. vacio = todos los dias';

do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'enrutador_reglas_destino') then
    alter table enrutador_reglas add constraint enrutador_reglas_destino
      check (pausar or agente_id is not null);
  end if;
end
$$;
