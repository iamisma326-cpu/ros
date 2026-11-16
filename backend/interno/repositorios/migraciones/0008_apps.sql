-- fase 7: apps conectadas.
--
-- cuatro tablas y la boveda minima. no son las 17 de nod: las que faltan sirven
-- a los gestores de contraseñas y a las propuestas de conexion manual, y ninguna
-- sostiene un criterio de aceptacion del plan (§16.3).
--
-- los tokens NUNCA estan en claro aqui: `boveda_id` apunta a un blob
-- aes-256-gcm. si alguien hace un `select * from app_connections` no ve nada
-- utilizable.

-- la boveda: solo cifrado, no gestion. tarjetas y totp siguen en fase 5.7
create table if not exists boveda_entradas (
  id uuid primary key default gen_random_uuid(),
  owner_id text not null,
  etiqueta text not null,
  -- nonce(12) || ciphertext || tag(16), aes-256-gcm
  blob bytea not null,
  creada_en timestamptz not null default now(),
  actualizada_en timestamptz not null default now()
);

create index if not exists boveda_entradas_dueno on boveda_entradas(owner_id);

-- una cuenta conectada por proveedor
create table if not exists app_connections (
  id uuid primary key default gen_random_uuid(),
  owner_id text not null,
  slug text not null,
  account_id text,
  account_email text,
  provider_id text not null default 'mcp' check (provider_id in ('mcp','directo')),
  -- el blob cifrado con los tokens. on delete set null: perder la entrada de
  -- boveda no debe borrar el registro de que hubo una conexion
  boveda_id uuid references boveda_entradas(id) on delete set null,
  scopes text[],
  creada_en timestamptz not null default now(),
  revocada_en timestamptz,
  ultimo_error text
);

-- una cuenta por (dueno, proveedor, cuenta): conectar dos veces la misma cuenta
-- actualiza, no duplica. las conexiones sin account_id (aun sin canjear) no
-- entran en el indice
create unique index if not exists app_connections_cuenta
  on app_connections(owner_id, provider_id, account_id) where account_id is not null;

create index if not exists app_connections_slug on app_connections(owner_id, slug)
  where revocada_en is null;

-- el state del callback: anti-csrf y pkce.
--
-- es lo unico que protege `GET /api/apps/callback`, que es publico porque el
-- proveedor no manda cookies. 32 bytes aleatorios, un solo uso, 15 minutos.
create table if not exists app_oauth_estados (
  state text primary key,
  owner_id text not null,
  slug text not null,
  redirect_uri text not null,
  verificador text,
  creado_en timestamptz not null default now(),
  expira_en timestamptz not null default now() + interval '15 minutes',
  usado_en timestamptz
);

create index if not exists app_oauth_estados_limpieza on app_oauth_estados(expira_en)
  where usado_en is null;

-- esquemas descubiertos de cada servidor mcp; se refresca por ttl.
--
-- se indexa por redirect_uri porque el mismo servidor mcp puede exponer
-- herramientas distintas segun los scopes concedidos
create table if not exists app_tools (
  redirect_uri text not null,
  nombre text not null,
  descripcion text,
  esquema jsonb not null,
  anotaciones jsonb,
  actualizada_en timestamptz not null default now(),
  primary key (redirect_uri, nombre)
);

-- eventos entrantes de las apps (poll o webhook)
create table if not exists app_eventos (
  id text primary key,
  owner_id text not null,
  slug text not null,
  account_id text,
  resumen text not null,
  estado text not null default 'pendiente' check (estado in ('pendiente','tomado','hecho')),
  datos jsonb,
  creado_en timestamptz not null default now(),
  tomado_en timestamptz
);

create index if not exists app_eventos_pendientes on app_eventos(owner_id, creado_en)
  where estado = 'pendiente';
