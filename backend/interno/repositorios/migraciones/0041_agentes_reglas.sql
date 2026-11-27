-- los disparadores y el traspaso de los agentes.
--
-- hasta aquí, `agente_versiones.disparadores` y `handoff` se guardaban pero
-- nadie los leía: un agente se elegía solo porque el dueño lo asignó a mano a
-- la conversación. A partir de esta migración las dos cosas son reglas que el
-- motor evalúa al entrar un mensaje.
--
-- prioridad: cuando dos agentes se activan con la misma palabra, gana el de
-- número más alto. Los agentes que ya existen quedan en 0, así que ninguno
-- cambia de comportamiento por omisión.

alter table agentes add column if not exists prioridad int not null default 0;

create index if not exists agentes_prioridad
    on agentes (owner_id, prioridad desc, id);

comment on column agentes.prioridad is
    'desempate cuando dos agentes se activan con el mismo disparador; numero mas alto gana';

-- el panel de prueba guarda su turno para poder comparar una version con
-- otra. Ese turno no cuenta para el tope diario, ni para el consumo del
-- agente, ni para Trust: las consultas lo filtran por origen.
--
-- el nombre del check lo puso Postgres al crearse en 0004, no el archivo.
alter table turnos drop constraint if exists turnos_origen_check;
alter table turnos add constraint turnos_origen_check
    check (origen in ('mensaje', 'manual', 'programado', 'prueba'));

-- buscar las pruebes de un agente es la consulta del panel de runs.
create index if not exists turnos_prueba
    on turnos (agente_id, creado desc) where origen = 'prueba';
