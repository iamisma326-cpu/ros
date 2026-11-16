-- preferencias del dueno: una sola fila. se guardan como jsonb porque el
-- contrato de la interfaz tiene campos opcionales que cambian de forma; una
-- columna por campo obligaria a migrar por cada preferencia nueva.
create table if not exists preferencias (
	id          integer primary key check (id = 1),
	datos       jsonb not null default '{}'::jsonb,
	actualizado timestamptz not null default now()
);

insert into preferencias (id) values (1) on conflict (id) do nothing;
