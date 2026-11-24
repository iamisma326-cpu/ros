-- El cliente que Rous registró en el servidor MCP (dynamic client
-- registration). Notion y Linear no dan client_id fijo: se registra una vez y
-- queda guardado junto con el resto de los metadatos OAuth.
alter table app_oauth_meta
    add column if not exists cliente_id text not null default '',
    add column if not exists cliente_secreto text not null default '';
