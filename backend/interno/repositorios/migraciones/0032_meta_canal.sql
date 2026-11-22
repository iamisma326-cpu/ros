-- 0032: la api oficial de whatsapp (meta) configurada desde la interfaz.
--
-- antes, meta solo se podia usar con las cuatro variables de entorno y
-- reiniciando el backend. ahora el dueno pega las credenciales en la pantalla
-- de canales, se validan contra graph antes de guardarlas y el transporte se
-- enciende al instante.
--
-- el token, el secreto de la app y el token de verificacion del webhook se
-- guardan cifrados con la boveda (aes-256-gcm, BOVEDA_CLAVE). en claro quedan
-- solo los identificadores que la interfaz necesita para pintar la conexion
-- y los que meta exige en cada peticion.
--
-- el estado de whatsmeow (habilitado/enlace_modo/numero_permitido) se deja
-- intacto: cambiar a meta y volver no borra la sesion del telefono.
alter table canales
	add column if not exists meta_phone_number_id text,
	add column if not exists meta_waba_id text,
	add column if not exists meta_token_cifrado bytea,
	add column if not exists meta_secreto_app_cifrado bytea,
	add column if not exists meta_verificar_token_cifrado bytea,
	add column if not exists meta_numero text,
	add column if not exists meta_nombre text;
