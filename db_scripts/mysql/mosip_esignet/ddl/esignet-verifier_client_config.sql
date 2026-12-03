-- This Source Code Form is subject to the terms of the Mozilla Public
-- License, v. 2.0. If a copy of the MPL was not distributed with this
-- file, You can obtain one at https://mozilla.org/MPL/2.0/.
-- -------------------------------------------------------------------------------------------------
-- Database Name: mosip_esignet
-- Table Name : verifier_client_config
-- Purpose    : Verifier Client Config: one row per wallet eSignet accepts for OpenID4VP (linked-wallet)
--              login.
--
-- MySQL port of db_scripts/postgresql/mosip_esignet/ddl/esignet-verifier_client_config.sql (column
-- documentation is kept in that file). MySQL-specific choices:
--   * datetime(6): microsecond precision and no 2038 upper bound (TIMESTAMP has both limits).
--   * boolean is an alias of tinyint(1); TRUE is 1.
--   * All string columns stay varchar, as in PostgreSQL: with utf8mb4 their declared widths total
--     48,912 bytes, within MySQL's 65,535-byte row limit, so none needs TEXT (unlike
--     client_detail.enc_public_key_cert). Widening a column past that limit requires TEXT.
--   * CHECK constraints are enforced from MySQL 8.0.16.
--   * The primary key is always reported as PRIMARY by MySQL; the constraint name is ignored.
-- -------------------------------------------------------------------------------------------------

CREATE TABLE verifier_client_config(
	id varchar(100) NOT NULL,
	wallet_name varchar(1024) NOT NULL,
	wallet_uri varchar(2048),
	client_id_scheme varchar(32),
	client_id varchar(2048),
	response_mode varchar(32),
	credential_format varchar(32) NOT NULL,
	credential_type varchar(512) NOT NULL,
	individual_id_claim varchar(256) NOT NULL,
	trusted_issuers varchar(2048) NOT NULL,
	claim_mappings varchar(2048),
	additional_config varchar(2048),
	is_active boolean NOT NULL DEFAULT TRUE,
	cr_dtimes datetime(6) NOT NULL,
	upd_dtimes datetime(6),
	CONSTRAINT pk_vrfclntcfg_id PRIMARY KEY (id),
	CONSTRAINT chk_vrfclntcfg_client_id_scheme CHECK (client_id_scheme IS NULL
		OR client_id_scheme IN ('pre-registered', 'x509_san_dns', 'x509_hash', 'redirect_uri')),
	CONSTRAINT chk_vrfclntcfg_pre_registered_client_id CHECK (client_id_scheme IS NULL
		OR client_id_scheme <> 'pre-registered' OR client_id IS NOT NULL),
	CONSTRAINT chk_vrfclntcfg_response_mode CHECK (response_mode IS NULL
		OR response_mode IN ('direct_post', 'direct_post.jwt'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
