-- fase 2: la ficha del contacto.
--
-- `contacts.num` existe desde la 0001 y nunca se lleno: era un campo muerto.
-- Aqui deja de serlo y pasa a guardar el telefono en E.164 (con el + y sin
-- separadores). Por que E.164 y no "el numero como venga": porque el numero se
-- usa para buscar, para deduplicar y —en la fase 6— para decidir a quien NO se
-- le escribe. Tres formatos del mismo telefono son tres decisiones distintas
-- sobre la misma persona, y asi es como se le escribe a quien ya dijo que no.
--
-- Nada de esto borra ni reescribe datos existentes: las columnas nuevas nacen
-- con un valor por defecto y `num` sigue siendo nulo donde no se sabe.

alter table contacts add column if not exists bloqueado boolean not null default false;
alter table contacts add column if not exists recusa_marketing timestamptz;
alter table contacts add column if not exists notas text not null default '';
alter table contacts add column if not exists campos jsonb not null default '{}'::jsonb;
alter table contacts add column if not exists actualizado timestamptz not null default now();

-- el CHECK se agrega solo si no existe: la migracion tiene que poder correr dos veces
do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'contacts_num_e164') then
    alter table contacts add constraint contacts_num_e164
      check (num is null or num ~ '^\+\d{8,15}$');
  end if;
end
$$;

-- dos fichas con el mismo telefono son un duplicado, no dos clientes.
-- el indice es parcial porque "sin telefono" no es un telefono compartido:
-- todos los contactos sin numero chocarian entre si.
create unique index if not exists contacts_telefono on contacts (num) where num is not null;
