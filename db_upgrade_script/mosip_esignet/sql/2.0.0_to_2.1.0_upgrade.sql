-- This Source Code Form is subject to the terms of the Mozilla Public
-- License, v. 2.0. If a copy of the MPL was not distributed with this
-- file, You can obtain one at https://mozilla.org/MPL/2.0/.

\c mosip_esignet

-- Linked-wallet (OpenID4VP) login: wallet configurations used by eSignet as the verifier.
-- Same definition as db_scripts/postgresql/mosip_esignet/ddl/esignet-verifier_client_config.sql.
-- No rows are added: each deployment inserts its own wallet rows (see docs/configuration.md §13).
CREATE TABLE IF NOT EXISTS esignet.verifier_client_config(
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
	cr_dtimes timestamp NOT NULL,
	upd_dtimes timestamp,
	CONSTRAINT pk_vrfclntcfg_id PRIMARY KEY (id),
	CONSTRAINT chk_vrfclntcfg_client_id_scheme CHECK (client_id_scheme IS NULL
		OR client_id_scheme IN ('pre-registered', 'x509_san_dns', 'x509_hash', 'redirect_uri')),
	CONSTRAINT chk_vrfclntcfg_pre_registered_client_id CHECK (client_id_scheme IS NULL
		OR client_id_scheme <> 'pre-registered' OR client_id IS NOT NULL),
	CONSTRAINT chk_vrfclntcfg_response_mode CHECK (response_mode IS NULL
		OR response_mode IN ('direct_post', 'direct_post.jwt'))
);
