-- modelos elegidos desde la interfaz.
--
-- hasta ahora el modelo era `LLM_MODELO` + una clave en el entorno: quien
-- despliega decide, y el dueno no puede cambiarlo sin tocar railway. eso deja
-- fuera el caso normal, que es tener la clave de openrouter en la mano y
-- querer usarla.
--
-- la clave NUNCA esta aqui en claro: `boveda_id` apunta a un blob
-- aes-256-gcm, igual que los tokens de las apps. `clave_final` son los ultimos
-- cuatro caracteres, solo para que la pantalla pueda decir cual es.

create table if not exists modelo_conexiones (
  id uuid primary key default gen_random_uuid(),
  owner_id text not null,
  -- el slug del proveedor tal como lo conoce la interfaz: openrouter, openai...
  -- `compatible` para un endpoint propio que habla /chat/completions
  provider text not null,
  method text not null default 'api_key',
  etiqueta text not null default '',
  -- base_url se guarda siempre, resuelta al crear: si un dia cambia el mapa de
  -- proveedores, lo que ya funcionaba sigue apuntando a donde funcionaba
  base_url text not null default '',
  clave_final text not null default '',
  -- los modelos se cachean aqui: pedirlos al proveedor en cada carga de la
  -- pantalla es una llamada de red por cada visita, y la pantalla se abre mucho
  modelos jsonb not null default '[]'::jsonb,
  boveda_id uuid references boveda_entradas(id) on delete set null,
  ultimo_error text not null default '',
  creada_en timestamptz not null default now(),
  revocada_en timestamptz
);

create index if not exists modelo_conexiones_dueno
  on modelo_conexiones (owner_id) where revocada_en is null;

-- una sola conexion viva por proveedor y url: volver a pegar la clave
-- actualiza la que habia en vez de dejar dos tarjetas iguales
create unique index if not exists modelo_conexiones_proveedor
  on modelo_conexiones (owner_id, provider, base_url) where revocada_en is null;

-- que conexion usa el agente. una por dueno
create table if not exists modelo_seleccion (
  owner_id text primary key,
  conexion_id uuid not null references modelo_conexiones(id) on delete cascade,
  modelo_id text not null,
  esfuerzo text not null default 'off',
  actualizada_en timestamptz not null default now()
);
