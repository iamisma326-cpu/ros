-- apps: composio, un catalogo remoto.
--
-- 0008 cerró `provider_id` en ('mcp','directo') porque en aquel momento toda
-- app venia de `apps_catalogo.go`. composio no es ninguna de las dos: no habla
-- mcp y no tiene una api con oauth propio, sino un proveedor que ejecuta por
-- su cuenta y guarda el oauth de 1500 apps.
--
-- sin este cambio el alta falla en el insert, no al hablar con composio: el
-- error sale como un 23514 de postgres y no dice nada del catalogo.

alter table app_connections drop constraint if exists app_connections_provider_id_check;

alter table app_connections
    add constraint app_connections_provider_id_check
    check (provider_id in ('mcp', 'directo', 'composio'));

comment on column app_connections.provider_id is
    'mcp = servidor mcp (del catalogo o propio), directo = api rest del catalogo, composio = catalogo remoto';
