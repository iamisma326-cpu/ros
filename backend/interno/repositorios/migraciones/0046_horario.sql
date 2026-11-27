-- el horario de atención.
--
-- Uno por dueño: el negocio abre y cierra a la misma hora todos los días
-- laborables, y un horario por canal o por etiqueta sería una función que
-- nadie configuraría. Fuera de la franja, el agente contesta una vez con el
-- mensaje de fuera de horario y la conversación queda esperando a una persona.

create table if not exists horario_atencion (
    owner_id    text primary key default 'dueno',
    activo      boolean not null default false,
    zona        text not null default 'America/Lima',
    -- 0 = domingo … 6 = sábado, como time.Weekday
    dias        int[] not null default '{1,2,3,4,5}',
    desde       time not null default '09:00',
    hasta       time not null default '18:00',
    mensaje     text not null default '',
    actualizado timestamptz not null default now()
);
