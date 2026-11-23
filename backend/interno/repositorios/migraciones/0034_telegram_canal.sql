-- 0034: telegram como canal de verdad.
--
-- el transporte es polling (getUpdates): no hace falta exponer un webhook ni
-- registrar una url publica. el token del bot se guarda cifrado con la boveda,
-- igual que los secretos de meta. en claro quedan solo el @usuario y el nombre
-- del bot, que la interfaz pinta, y el id de la cuenta autorizada.
--
-- la vinculacion tiene dos pasos: el bot generico un codigo de un solo uso y,
-- cuando el dueno abre el enlace y pulsa Start, se guarda un candidato. Solo
-- cuando confirma en la interfaz ese candidato pasa a ser la cuenta permitida.
-- asi un desconocido que encuentre el bot no puede darle ordenes.
alter table canales
	add column if not exists telegram_token_cifrado bytea,
	add column if not exists telegram_bot_username text,
	add column if not exists telegram_bot_name text,
	add column if not exists telegram_allowed_user_id text,
	add column if not exists telegram_allowed_name text,
	add column if not exists telegram_allowed_username text,
	add column if not exists telegram_candidate_id text,
	add column if not exists telegram_candidate_name text,
	add column if not exists telegram_candidate_username text,
	add column if not exists telegram_pairing_code text,
	add column if not exists telegram_pairing_expires timestamptz;
