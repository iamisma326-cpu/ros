-- metadata oauth descubierta de cada servidor mcp (fase 7, §16.1).
--
-- por que una tabla y no el catalogo: los endpoints oauth de un proveedor
-- cambian sin avisar, y el `.well-known` existe justo para no cablearlos. se
-- guarda lo descubierto y se refresca cuando el .well-known responde otra cosa.
create table if not exists app_oauth_meta (
    endpoint text primary key,
    -- authorization_endpoint y token_endpoint descubiertos
    autorizar text not null,
    token text not null,
    -- scopes_supported que anuncio el servidor
    scopes text[] not null default '{}',
    -- cuando se descubrio: si tiene meses, conviene volver a preguntar
    descubierto_en timestamptz not null default now(),
    actualizado_en timestamptz not null default now()
);
