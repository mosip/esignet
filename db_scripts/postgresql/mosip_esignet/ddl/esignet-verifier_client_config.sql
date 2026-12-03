-- This Source Code Form is subject to the terms of the Mozilla Public
-- License, v. 2.0. If a copy of the MPL was not distributed with this
-- file, You can obtain one at https://mozilla.org/MPL/2.0/.
-- -------------------------------------------------------------------------------------------------
-- Database Name: mosip_esignet
-- Table Name : verifier_client_config
-- Purpose    : Verifier Client Config: one row per wallet eSignet accepts for OpenID4VP (linked-wallet)
--              login. Each row is how eSignet, acting as the OpenID4VP verifier, requests and verifies
--              a credential from that wallet. Read by the Thunder VCVerifierClientConfigProvider.
--
-- Create By   	: Harsh Kashiwal
-- Created Date	: Dec-2026
--
-- Modified Date        Modified By         Comments / Remarks
-- ------------------------------------------------------------------------------------------
-- ------------------------------------------------------------------------------------------

-- object: verifier_client_config.verifier_client_config | type: TABLE --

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

-- COMMENT ON TABLE verifier_client_config IS 'Verifier Client Config: OpenID4VP wallet configurations used by eSignet as the verifier.';
-- COMMENT ON COLUMN verifier_client_config.id IS 'Verifier ID: Unique id of the wallet configuration. Referenced by the OpenID4VP flow node presentation_definition_id and used as the DCQL credential query id.';
-- COMMENT ON COLUMN verifier_client_config.wallet_name IS 'Wallet Name: Display name of the wallet, JSON object keyed by language code, e.g. {"eng":"Inji Wallet"}. Used by the UI only.';
-- COMMENT ON COLUMN verifier_client_config.wallet_uri IS 'Wallet URI: Base of the wallet deep link, e.g. openid4vp://authorize. NULL means openid4vp://.';
-- COMMENT ON COLUMN verifier_client_config.client_id_scheme IS 'Client ID Scheme: How the verifier client_id is formed: pre-registered / x509_san_dns / x509_hash / redirect_uri. NULL means the engine default (x509_san_dns).';
-- COMMENT ON COLUMN verifier_client_config.client_id IS 'Client ID: Verifier client_id registered with the wallet. Required for, and only used with, the pre-registered scheme.';
-- COMMENT ON COLUMN verifier_client_config.response_mode IS 'Response Mode: How the wallet returns the presentation: direct_post / direct_post.jwt. NULL means direct_post.jwt (encrypted).';
-- COMMENT ON COLUMN verifier_client_config.credential_format IS 'Credential Format: Credential format requested from the wallet, e.g. dc+sd-jwt or ldp_vc. Required (no default) and not limited by a CHECK constraint.';
-- COMMENT ON COLUMN verifier_client_config.credential_type IS 'Credential Type: The SD-JWT VC vct value requested from the wallet (DCQL meta.vct_values).';
-- COMMENT ON COLUMN verifier_client_config.individual_id_claim IS 'Individual ID Claim: Dotted path of the mandatory claim holding the individual ID, e.g. uin or credentialSubject.UIN. Requested in the DCQL and used as the authenticated subject.';
-- COMMENT ON COLUMN verifier_client_config.trusted_issuers IS 'Trusted Issuers: JSON array of lowercase hex SHA-256 thumbprints of the issuer CA certificates. Each CA is a PEM file named <thumbprint>.pem in the configured trust anchor directory (MOSIP_ESIGNET_VC_TRUST_ANCHOR_DIR); the certificates are not stored in the database. At least one is required unless additional_config sets enforce_trusted_issuer to false.';
-- COMMENT ON COLUMN verifier_client_config.claim_mappings IS 'Claim Mappings: JSON object renaming verified credential claims (dotted path) to user claim names. NULL keeps claim paths as they are.';
-- COMMENT ON COLUMN verifier_client_config.additional_config IS 'Additional Config: JSON object of optional policy overrides: enforce_trusted_issuer (default true), enforce_key_binding (default: engine setting, true).';
-- COMMENT ON COLUMN verifier_client_config.is_active IS 'Is Active: Inactive rows are treated as unknown verifiers.';
-- COMMENT ON COLUMN verifier_client_config.cr_dtimes IS 'Created DateTimestamp : Date and Timestamp when the record is created/inserted';
-- COMMENT ON COLUMN verifier_client_config.upd_dtimes IS 'Updated DateTimestamp : Date and Timestamp when any of the fields in the record is updated with new values.';
