-- apps: servidores mcp propios.
--
-- 0008 supuso que toda app viene del catalogo en codigo: el endpoint se
-- resolvia por slug y la tabla no lo guardaba. eso hacia imposible conectar un
-- servidor mcp que no estuviera en `apps_catalogo.go`, que es justo la unica
-- via que no exige registrar una app oauth en cada proveedor.
--
-- con estas tres columnas una conexion puede vivir por si sola: endpoint
-- propio, como autenticarse, y el nombre que el dueno le puso.

alter table app_connections add column if not exists endpoint text;
alter table app_connections add column if not exists nombre text;

-- como se manda el token. `oauth` es el de siempre (bearer obtenido por oauth);
-- bearer y x-api-key son el token pegado a mano, y solo cambia la cabecera
alter table app_connections
    add column if not exists auth text not null default 'oauth';

do $$
begin
    if not exists (
        select 1 from pg_constraint where conname = 'app_connections_auth_check'
    ) then
        alter table app_connections
            add constraint app_connections_auth_check
            check (auth in ('oauth', 'bearer', 'x-api-key', 'ninguna'));
    end if;
end $$;

-- un endpoint no se conecta dos veces con el mismo dueno: reconectar actualiza
create unique index if not exists app_connections_endpoint
    on app_connections (owner_id, endpoint)
    where endpoint is not null and revocada_en is null;

-- las filas viejas son del catalogo: su endpoint se resuelve por slug, como
-- siempre. no se rellenan aqui para no duplicar el catalogo en la base.
comment on column app_connections.endpoint is
    'url del servidor mcp propio; null = app del catalogo en apps_catalogo.go';
