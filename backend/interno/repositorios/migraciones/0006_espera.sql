-- ask_user: el turno queda esperando la respuesta del cliente.
--
-- antes `ask_user` cerraba el turno, y la respuesta del cliente llegaba como un
-- turno nuevo sin la pregunta ni las opciones a la vista. el modelo se quedaba
-- sin saber a que le estaban contestando.
--
-- la espera vive en la base y no en la memoria del proceso: un reinicio de
-- railway no la pierde, y no bloquea el hilo mientras el cliente piensa.

-- el estado nuevo. se recrea la restriccion porque no se puede alterar
alter table turnos drop constraint if exists turnos_estado_check;
alter table turnos add constraint turnos_estado_check
    check (estado in ('queued', 'running', 'done', 'failed', 'cancelled', 'esperando'));

-- la pregunta que se hizo y sus opciones, para que el turno que se reanuda
-- sepa que se pregunto. jsonb porque son datos del turno, no columnas nuevas
alter table turnos add column if not exists pregunta jsonb;

-- desde cuando espera. sirve para caducar preguntas viejas: si el cliente
-- contesta de madrugada a algo de anteayer, no tiene sentido reanudar el turno
alter table turnos add column if not exists esperando_desde timestamptz;

-- un hilo solo puede tener una pregunta viva. si ya hay otra, la nueva la
-- reemplaza; esto lo hace imposible por construccion
create unique index if not exists turnos_un_esperando_por_hilo
    on turnos (hilo_id) where estado = 'esperando';

-- buscar la pregunta viva de un hilo es la consulta del camino caliente
create index if not exists turnos_esperando
    on turnos (esperando_desde) where estado = 'esperando';
