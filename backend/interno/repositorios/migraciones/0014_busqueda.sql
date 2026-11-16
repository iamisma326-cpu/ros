-- 0014: busca en la conversacion. history_search y /api/messages/search
-- necesitan encontrar mensajes por texto; un ilike sobre miles de globos
-- escanea todo y un to_tsvector en español ordena por relevancia.
--
-- columna generada: se mantiene sola. `to_tsvector('spanish', texto)` con el
-- nombre del diccionario explícito es inmutable y postgres la acepta.
alter table mensajes_hilo add column if not exists busqueda tsvector
	generated always as (to_tsvector('spanish', texto)) stored;

create index if not exists mensajes_hilo_busqueda
	on mensajes_hilo using gin (busqueda);
