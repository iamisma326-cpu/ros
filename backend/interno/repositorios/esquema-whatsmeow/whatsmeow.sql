-- Esquema de las tablas que crea whatsmeow al conectar (sqlstore.New).
-- Se versiona para que CI y pruebas puedan levantar el esquema sin sesion
-- de WhatsApp. Generado con pg_dump desde una base con sesion vinculada.

--
-- PostgreSQL database dump
--


-- Dumped from database version 18.7 (a21afb5)
-- Dumped by pg_dump version 18.6

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: whatsmeow_app_state_mutation_macs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_app_state_mutation_macs (
    jid text NOT NULL,
    name text NOT NULL,
    version bigint NOT NULL,
    index_mac bytea NOT NULL,
    value_mac bytea NOT NULL,
    CONSTRAINT whatsmeow_app_state_mutation_macs_index_mac_check CHECK ((length(index_mac) = 32)),
    CONSTRAINT whatsmeow_app_state_mutation_macs_value_mac_check CHECK ((length(value_mac) = 32))
);
ALTER TABLE ONLY public.whatsmeow_app_state_mutation_macs ALTER COLUMN jid SET (pg_attver=27249128);
ALTER TABLE ONLY public.whatsmeow_app_state_mutation_macs ALTER COLUMN name SET (pg_attver=27249128);
ALTER TABLE ONLY public.whatsmeow_app_state_mutation_macs ALTER COLUMN version SET (pg_attver=27249128);
ALTER TABLE ONLY public.whatsmeow_app_state_mutation_macs ALTER COLUMN index_mac SET (pg_attver=27249128);
ALTER TABLE ONLY public.whatsmeow_app_state_mutation_macs ALTER COLUMN value_mac SET (pg_attver=27249128);


--
-- Name: whatsmeow_app_state_sync_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_app_state_sync_keys (
    jid text NOT NULL,
    key_id bytea NOT NULL,
    key_data bytea NOT NULL,
    "timestamp" bigint NOT NULL,
    fingerprint bytea NOT NULL
);
ALTER TABLE ONLY public.whatsmeow_app_state_sync_keys ALTER COLUMN jid SET (pg_attver=27201128);
ALTER TABLE ONLY public.whatsmeow_app_state_sync_keys ALTER COLUMN key_id SET (pg_attver=27201128);
ALTER TABLE ONLY public.whatsmeow_app_state_sync_keys ALTER COLUMN key_data SET (pg_attver=27201128);
ALTER TABLE ONLY public.whatsmeow_app_state_sync_keys ALTER COLUMN "timestamp" SET (pg_attver=27201128);
ALTER TABLE ONLY public.whatsmeow_app_state_sync_keys ALTER COLUMN fingerprint SET (pg_attver=27201128);


--
-- Name: whatsmeow_app_state_version; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_app_state_version (
    jid text NOT NULL,
    name text NOT NULL,
    version bigint NOT NULL,
    hash bytea NOT NULL,
    CONSTRAINT whatsmeow_app_state_version_hash_check CHECK ((length(hash) = 128))
);
ALTER TABLE ONLY public.whatsmeow_app_state_version ALTER COLUMN jid SET (pg_attver=27224144);
ALTER TABLE ONLY public.whatsmeow_app_state_version ALTER COLUMN name SET (pg_attver=27224144);
ALTER TABLE ONLY public.whatsmeow_app_state_version ALTER COLUMN version SET (pg_attver=27224144);
ALTER TABLE ONLY public.whatsmeow_app_state_version ALTER COLUMN hash SET (pg_attver=27224144);


--
-- Name: whatsmeow_chat_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_chat_settings (
    our_jid text NOT NULL,
    chat_jid text NOT NULL,
    muted_until bigint DEFAULT 0 NOT NULL,
    pinned boolean DEFAULT false NOT NULL,
    archived boolean DEFAULT false NOT NULL,
    wasa_root_secret_id text DEFAULT ''::text NOT NULL
);
ALTER TABLE ONLY public.whatsmeow_chat_settings ALTER COLUMN our_jid SET (pg_attver=27302880);
ALTER TABLE ONLY public.whatsmeow_chat_settings ALTER COLUMN chat_jid SET (pg_attver=27302880);
ALTER TABLE ONLY public.whatsmeow_chat_settings ALTER COLUMN muted_until SET (pg_attver=27302880);
ALTER TABLE ONLY public.whatsmeow_chat_settings ALTER COLUMN pinned SET (pg_attver=27302880);
ALTER TABLE ONLY public.whatsmeow_chat_settings ALTER COLUMN archived SET (pg_attver=27302880);
ALTER TABLE ONLY public.whatsmeow_chat_settings ALTER COLUMN wasa_root_secret_id SET (pg_attver=27302880);


--
-- Name: whatsmeow_contacts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_contacts (
    our_jid text NOT NULL,
    their_jid text NOT NULL,
    first_name text,
    full_name text,
    push_name text,
    business_name text,
    redacted_phone text
);
ALTER TABLE ONLY public.whatsmeow_contacts ALTER COLUMN our_jid SET (pg_attver=27281120);
ALTER TABLE ONLY public.whatsmeow_contacts ALTER COLUMN their_jid SET (pg_attver=27281120);
ALTER TABLE ONLY public.whatsmeow_contacts ALTER COLUMN first_name SET (pg_attver=27281120);
ALTER TABLE ONLY public.whatsmeow_contacts ALTER COLUMN full_name SET (pg_attver=27281120);
ALTER TABLE ONLY public.whatsmeow_contacts ALTER COLUMN push_name SET (pg_attver=27281120);
ALTER TABLE ONLY public.whatsmeow_contacts ALTER COLUMN business_name SET (pg_attver=27281120);
ALTER TABLE ONLY public.whatsmeow_contacts ALTER COLUMN redacted_phone SET (pg_attver=27281120);


--
-- Name: whatsmeow_device; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_device (
    jid text NOT NULL,
    lid text,
    facebook_uuid uuid,
    registration_id bigint NOT NULL,
    noise_key bytea NOT NULL,
    identity_key bytea NOT NULL,
    signed_pre_key bytea NOT NULL,
    signed_pre_key_id integer NOT NULL,
    signed_pre_key_sig bytea NOT NULL,
    adv_key bytea NOT NULL,
    adv_details bytea NOT NULL,
    adv_account_sig bytea NOT NULL,
    adv_account_sig_key bytea NOT NULL,
    adv_device_sig bytea NOT NULL,
    platform text DEFAULT ''::text NOT NULL,
    business_name text DEFAULT ''::text NOT NULL,
    push_name text DEFAULT ''::text NOT NULL,
    lid_migration_ts bigint DEFAULT 0 NOT NULL,
    companion_meta_nonce text DEFAULT ''::text NOT NULL,
    CONSTRAINT whatsmeow_device_adv_account_sig_check CHECK ((length(adv_account_sig) = 64)),
    CONSTRAINT whatsmeow_device_adv_account_sig_key_check CHECK ((length(adv_account_sig_key) = 32)),
    CONSTRAINT whatsmeow_device_adv_device_sig_check CHECK ((length(adv_device_sig) = 64)),
    CONSTRAINT whatsmeow_device_identity_key_check CHECK ((length(identity_key) = 32)),
    CONSTRAINT whatsmeow_device_noise_key_check CHECK ((length(noise_key) = 32)),
    CONSTRAINT whatsmeow_device_registration_id_check CHECK (((registration_id >= 0) AND (registration_id < '4294967296'::bigint))),
    CONSTRAINT whatsmeow_device_signed_pre_key_check CHECK ((length(signed_pre_key) = 32)),
    CONSTRAINT whatsmeow_device_signed_pre_key_id_check CHECK (((signed_pre_key_id >= 0) AND (signed_pre_key_id < 16777216))),
    CONSTRAINT whatsmeow_device_signed_pre_key_sig_check CHECK ((length(signed_pre_key_sig) = 64))
);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN jid SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN lid SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN facebook_uuid SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN registration_id SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN noise_key SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN identity_key SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN signed_pre_key SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN signed_pre_key_id SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN signed_pre_key_sig SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN adv_key SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN adv_details SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN adv_account_sig SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN adv_account_sig_key SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN adv_device_sig SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN platform SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN business_name SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN push_name SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN lid_migration_ts SET (pg_attver=27053720);
ALTER TABLE ONLY public.whatsmeow_device ALTER COLUMN companion_meta_nonce SET (pg_attver=27053720);


--
-- Name: whatsmeow_event_buffer; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_event_buffer (
    our_jid text NOT NULL,
    ciphertext_hash bytea NOT NULL,
    plaintext bytea,
    server_timestamp bigint NOT NULL,
    insert_timestamp bigint NOT NULL,
    CONSTRAINT whatsmeow_event_buffer_ciphertext_hash_check CHECK ((length(ciphertext_hash) = 32))
);
ALTER TABLE ONLY public.whatsmeow_event_buffer ALTER COLUMN our_jid SET (pg_attver=27415504);
ALTER TABLE ONLY public.whatsmeow_event_buffer ALTER COLUMN ciphertext_hash SET (pg_attver=27415504);
ALTER TABLE ONLY public.whatsmeow_event_buffer ALTER COLUMN plaintext SET (pg_attver=27415504);
ALTER TABLE ONLY public.whatsmeow_event_buffer ALTER COLUMN server_timestamp SET (pg_attver=27415504);
ALTER TABLE ONLY public.whatsmeow_event_buffer ALTER COLUMN insert_timestamp SET (pg_attver=27415504);


--
-- Name: whatsmeow_identity_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_identity_keys (
    our_jid text NOT NULL,
    their_id text NOT NULL,
    identity bytea NOT NULL,
    CONSTRAINT whatsmeow_identity_keys_identity_check CHECK ((length(identity) = 32))
);
ALTER TABLE ONLY public.whatsmeow_identity_keys ALTER COLUMN our_jid SET (pg_attver=27106312);
ALTER TABLE ONLY public.whatsmeow_identity_keys ALTER COLUMN their_id SET (pg_attver=27106312);
ALTER TABLE ONLY public.whatsmeow_identity_keys ALTER COLUMN identity SET (pg_attver=27106312);


--
-- Name: whatsmeow_lid_map; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_lid_map (
    lid text NOT NULL,
    pn text NOT NULL
);
ALTER TABLE ONLY public.whatsmeow_lid_map ALTER COLUMN lid SET (pg_attver=27394304);
ALTER TABLE ONLY public.whatsmeow_lid_map ALTER COLUMN pn SET (pg_attver=27394304);


--
-- Name: whatsmeow_message_secrets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_message_secrets (
    our_jid text NOT NULL,
    chat_jid text NOT NULL,
    sender_jid text NOT NULL,
    message_id text NOT NULL,
    key bytea NOT NULL
);
ALTER TABLE ONLY public.whatsmeow_message_secrets ALTER COLUMN our_jid SET (pg_attver=27329808);
ALTER TABLE ONLY public.whatsmeow_message_secrets ALTER COLUMN chat_jid SET (pg_attver=27329808);
ALTER TABLE ONLY public.whatsmeow_message_secrets ALTER COLUMN sender_jid SET (pg_attver=27329808);
ALTER TABLE ONLY public.whatsmeow_message_secrets ALTER COLUMN message_id SET (pg_attver=27329808);
ALTER TABLE ONLY public.whatsmeow_message_secrets ALTER COLUMN key SET (pg_attver=27329808);


--
-- Name: whatsmeow_nct_salt; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_nct_salt (
    our_jid text NOT NULL,
    salt bytea NOT NULL
);
ALTER TABLE ONLY public.whatsmeow_nct_salt ALTER COLUMN our_jid SET (pg_attver=27374360);
ALTER TABLE ONLY public.whatsmeow_nct_salt ALTER COLUMN salt SET (pg_attver=27374360);


--
-- Name: whatsmeow_pre_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_pre_keys (
    jid text NOT NULL,
    key_id integer NOT NULL,
    key bytea NOT NULL,
    uploaded boolean NOT NULL,
    CONSTRAINT whatsmeow_pre_keys_key_check CHECK ((length(key) = 32)),
    CONSTRAINT whatsmeow_pre_keys_key_id_check CHECK (((key_id >= 0) AND (key_id < 16777216)))
);
ALTER TABLE ONLY public.whatsmeow_pre_keys ALTER COLUMN jid SET (pg_attver=27129264);
ALTER TABLE ONLY public.whatsmeow_pre_keys ALTER COLUMN key_id SET (pg_attver=27129264);
ALTER TABLE ONLY public.whatsmeow_pre_keys ALTER COLUMN key SET (pg_attver=27129264);
ALTER TABLE ONLY public.whatsmeow_pre_keys ALTER COLUMN uploaded SET (pg_attver=27129264);


--
-- Name: whatsmeow_privacy_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_privacy_tokens (
    our_jid text NOT NULL,
    their_jid text NOT NULL,
    token bytea NOT NULL,
    "timestamp" bigint NOT NULL,
    sender_timestamp bigint
);
ALTER TABLE ONLY public.whatsmeow_privacy_tokens ALTER COLUMN our_jid SET (pg_attver=27354168);
ALTER TABLE ONLY public.whatsmeow_privacy_tokens ALTER COLUMN their_jid SET (pg_attver=27354168);
ALTER TABLE ONLY public.whatsmeow_privacy_tokens ALTER COLUMN token SET (pg_attver=27354168);
ALTER TABLE ONLY public.whatsmeow_privacy_tokens ALTER COLUMN "timestamp" SET (pg_attver=27354168);
ALTER TABLE ONLY public.whatsmeow_privacy_tokens ALTER COLUMN sender_timestamp SET (pg_attver=27354168);


--
-- Name: whatsmeow_retry_buffer; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_retry_buffer (
    our_jid text NOT NULL,
    chat_jid text NOT NULL,
    message_id text NOT NULL,
    format text NOT NULL,
    plaintext bytea NOT NULL,
    "timestamp" bigint NOT NULL
);
ALTER TABLE ONLY public.whatsmeow_retry_buffer ALTER COLUMN our_jid SET (pg_attver=27439592);
ALTER TABLE ONLY public.whatsmeow_retry_buffer ALTER COLUMN chat_jid SET (pg_attver=27439592);
ALTER TABLE ONLY public.whatsmeow_retry_buffer ALTER COLUMN message_id SET (pg_attver=27439592);
ALTER TABLE ONLY public.whatsmeow_retry_buffer ALTER COLUMN format SET (pg_attver=27439592);
ALTER TABLE ONLY public.whatsmeow_retry_buffer ALTER COLUMN plaintext SET (pg_attver=27439592);
ALTER TABLE ONLY public.whatsmeow_retry_buffer ALTER COLUMN "timestamp" SET (pg_attver=27439592);


--
-- Name: whatsmeow_sender_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_sender_keys (
    our_jid text NOT NULL,
    chat_id text NOT NULL,
    sender_id text NOT NULL,
    sender_key bytea NOT NULL
);
ALTER TABLE ONLY public.whatsmeow_sender_keys ALTER COLUMN our_jid SET (pg_attver=27178872);
ALTER TABLE ONLY public.whatsmeow_sender_keys ALTER COLUMN chat_id SET (pg_attver=27178872);
ALTER TABLE ONLY public.whatsmeow_sender_keys ALTER COLUMN sender_id SET (pg_attver=27178872);
ALTER TABLE ONLY public.whatsmeow_sender_keys ALTER COLUMN sender_key SET (pg_attver=27178872);


--
-- Name: whatsmeow_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_sessions (
    our_jid text NOT NULL,
    their_id text NOT NULL,
    session bytea
);
ALTER TABLE ONLY public.whatsmeow_sessions ALTER COLUMN our_jid SET (pg_attver=27154688);
ALTER TABLE ONLY public.whatsmeow_sessions ALTER COLUMN their_id SET (pg_attver=27154688);
ALTER TABLE ONLY public.whatsmeow_sessions ALTER COLUMN session SET (pg_attver=27154688);


--
-- Name: whatsmeow_version; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.whatsmeow_version (
    version integer,
    compat integer
);
ALTER TABLE ONLY public.whatsmeow_version ALTER COLUMN version SET (pg_attver=27048808);
ALTER TABLE ONLY public.whatsmeow_version ALTER COLUMN compat SET (pg_attver=27048808);


--
-- Name: whatsmeow_app_state_mutation_macs whatsmeow_app_state_mutation_macs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_app_state_mutation_macs
    ADD CONSTRAINT whatsmeow_app_state_mutation_macs_pkey PRIMARY KEY (jid, name, version, index_mac);


--
-- Name: whatsmeow_app_state_sync_keys whatsmeow_app_state_sync_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_app_state_sync_keys
    ADD CONSTRAINT whatsmeow_app_state_sync_keys_pkey PRIMARY KEY (jid, key_id);


--
-- Name: whatsmeow_app_state_version whatsmeow_app_state_version_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_app_state_version
    ADD CONSTRAINT whatsmeow_app_state_version_pkey PRIMARY KEY (jid, name);


--
-- Name: whatsmeow_chat_settings whatsmeow_chat_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_chat_settings
    ADD CONSTRAINT whatsmeow_chat_settings_pkey PRIMARY KEY (our_jid, chat_jid);


--
-- Name: whatsmeow_contacts whatsmeow_contacts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_contacts
    ADD CONSTRAINT whatsmeow_contacts_pkey PRIMARY KEY (our_jid, their_jid);


--
-- Name: whatsmeow_device whatsmeow_device_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_device
    ADD CONSTRAINT whatsmeow_device_pkey PRIMARY KEY (jid);


--
-- Name: whatsmeow_event_buffer whatsmeow_event_buffer_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_event_buffer
    ADD CONSTRAINT whatsmeow_event_buffer_pkey PRIMARY KEY (our_jid, ciphertext_hash);


--
-- Name: whatsmeow_identity_keys whatsmeow_identity_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_identity_keys
    ADD CONSTRAINT whatsmeow_identity_keys_pkey PRIMARY KEY (our_jid, their_id);


--
-- Name: whatsmeow_lid_map whatsmeow_lid_map_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_lid_map
    ADD CONSTRAINT whatsmeow_lid_map_pkey PRIMARY KEY (lid);


--
-- Name: whatsmeow_lid_map whatsmeow_lid_map_pn_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_lid_map
    ADD CONSTRAINT whatsmeow_lid_map_pn_key UNIQUE (pn);


--
-- Name: whatsmeow_message_secrets whatsmeow_message_secrets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_message_secrets
    ADD CONSTRAINT whatsmeow_message_secrets_pkey PRIMARY KEY (our_jid, chat_jid, sender_jid, message_id);


--
-- Name: whatsmeow_nct_salt whatsmeow_nct_salt_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_nct_salt
    ADD CONSTRAINT whatsmeow_nct_salt_pkey PRIMARY KEY (our_jid);


--
-- Name: whatsmeow_pre_keys whatsmeow_pre_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_pre_keys
    ADD CONSTRAINT whatsmeow_pre_keys_pkey PRIMARY KEY (jid, key_id);


--
-- Name: whatsmeow_privacy_tokens whatsmeow_privacy_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_privacy_tokens
    ADD CONSTRAINT whatsmeow_privacy_tokens_pkey PRIMARY KEY (our_jid, their_jid);


--
-- Name: whatsmeow_retry_buffer whatsmeow_retry_buffer_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_retry_buffer
    ADD CONSTRAINT whatsmeow_retry_buffer_pkey PRIMARY KEY (our_jid, chat_jid, message_id);


--
-- Name: whatsmeow_sender_keys whatsmeow_sender_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_sender_keys
    ADD CONSTRAINT whatsmeow_sender_keys_pkey PRIMARY KEY (our_jid, chat_id, sender_id);


--
-- Name: whatsmeow_sessions whatsmeow_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_sessions
    ADD CONSTRAINT whatsmeow_sessions_pkey PRIMARY KEY (our_jid, their_id);


--
-- Name: idx_whatsmeow_privacy_tokens_our_jid_timestamp; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_whatsmeow_privacy_tokens_our_jid_timestamp ON public.whatsmeow_privacy_tokens USING btree (our_jid, "timestamp");


--
-- Name: whatsmeow_device_jid; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX whatsmeow_device_jid ON public.whatsmeow_device USING btree (jid);


--
-- Name: whatsmeow_lid_map_lid; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX whatsmeow_lid_map_lid ON public.whatsmeow_lid_map USING btree (lid);


--
-- Name: whatsmeow_retry_buffer_timestamp_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX whatsmeow_retry_buffer_timestamp_idx ON public.whatsmeow_retry_buffer USING btree (our_jid, "timestamp");


--
-- Name: whatsmeow_app_state_mutation_macs whatsmeow_app_state_mutation_macs_jid_name_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_app_state_mutation_macs
    ADD CONSTRAINT whatsmeow_app_state_mutation_macs_jid_name_fkey FOREIGN KEY (jid, name) REFERENCES public.whatsmeow_app_state_version(jid, name) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_app_state_sync_keys whatsmeow_app_state_sync_keys_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_app_state_sync_keys
    ADD CONSTRAINT whatsmeow_app_state_sync_keys_jid_fkey FOREIGN KEY (jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_app_state_version whatsmeow_app_state_version_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_app_state_version
    ADD CONSTRAINT whatsmeow_app_state_version_jid_fkey FOREIGN KEY (jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_chat_settings whatsmeow_chat_settings_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_chat_settings
    ADD CONSTRAINT whatsmeow_chat_settings_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_contacts whatsmeow_contacts_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_contacts
    ADD CONSTRAINT whatsmeow_contacts_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_event_buffer whatsmeow_event_buffer_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_event_buffer
    ADD CONSTRAINT whatsmeow_event_buffer_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_identity_keys whatsmeow_identity_keys_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_identity_keys
    ADD CONSTRAINT whatsmeow_identity_keys_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_message_secrets whatsmeow_message_secrets_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_message_secrets
    ADD CONSTRAINT whatsmeow_message_secrets_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_nct_salt whatsmeow_nct_salt_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_nct_salt
    ADD CONSTRAINT whatsmeow_nct_salt_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_pre_keys whatsmeow_pre_keys_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_pre_keys
    ADD CONSTRAINT whatsmeow_pre_keys_jid_fkey FOREIGN KEY (jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_retry_buffer whatsmeow_retry_buffer_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_retry_buffer
    ADD CONSTRAINT whatsmeow_retry_buffer_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_sender_keys whatsmeow_sender_keys_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_sender_keys
    ADD CONSTRAINT whatsmeow_sender_keys_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: whatsmeow_sessions whatsmeow_sessions_our_jid_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.whatsmeow_sessions
    ADD CONSTRAINT whatsmeow_sessions_our_jid_fkey FOREIGN KEY (our_jid) REFERENCES public.whatsmeow_device(jid) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--


