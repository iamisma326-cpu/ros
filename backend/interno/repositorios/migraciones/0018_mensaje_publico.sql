-- el id publico de un mensaje es el que usa la interfaz.
--
-- el chat portado de nod identifica cada globo con el uuid que genera el
-- cliente al enviarlo. con el id numerico de la base, su globo optimista y el
-- guardado no se reconocian como el mismo y el mensaje del dueno salia dos
-- veces: una con su respuesta y otra suelto al final.
alter table mensajes_hilo add column if not exists public_id uuid;

update mensajes_hilo set public_id = gen_random_uuid() where public_id is null;

alter table mensajes_hilo alter column public_id set default gen_random_uuid();
alter table mensajes_hilo alter column public_id set not null;

create unique index if not exists mensajes_hilo_publico on mensajes_hilo (public_id);
