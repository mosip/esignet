-- This Source Code Form is subject to the terms of the Mozilla Public
-- License, v. 2.0. If a copy of the MPL was not distributed with this
-- file, You can obtain one at https://mozilla.org/MPL/2.0/.
-- -------------------------------------------------------------------------------------------------
-- Database Name: mosip_esignet
-- Table Name : verifier_client_config
-- Purpose    : Verifier Client Config: OpenID4VP request and verification settings used by eSignet
--              for linked-wallet login. Read by the Thunder VCVerifierClientConfigProvider.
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
	wallet_uri varchar(2048),
	client_id_scheme varchar(32) NOT NULL,
	client_id varchar(2048),
	response_mode varchar(32) NOT NULL,
	credential_format varchar(32) NOT NULL,
	credential_type varchar(512) NOT NULL,
	individual_id_claim varchar(256) NOT NULL,
	trusted_issuers varchar(2048) NOT NULL,
	claim_mappings varchar(2048),
	additional_config varchar(2048),
	is_active boolean NOT NULL DEFAULT TRUE,
	cr_dtimes timestamp NOT NULL,
	upd_dtimes timestamp,
	CONSTRAINT pk_vrfclntcfg_id PRIMARY KEY (id)
);

-- COMMENT ON TABLE verifier_client_config IS 'Verifier Client Config: OpenID4VP request and verification settings used by eSignet as the verifier.';
-- COMMENT ON COLUMN verifier_client_config.id IS 'Verifier ID: Identifier referenced by the OpenID4VP flow node presentation_definition_id and used as the DCQL credential query id.';
-- COMMENT ON COLUMN verifier_client_config.wallet_uri IS 'Wallet URI: Base URI used to construct the wallet deep link.';
-- COMMENT ON COLUMN verifier_client_config.client_id_scheme IS 'Client ID Scheme: Scheme used to form the OpenID4VP verifier client identifier.';
-- COMMENT ON COLUMN verifier_client_config.client_id IS 'Client ID: Verifier client identifier supplied for schemes that require a configured value.';
-- COMMENT ON COLUMN verifier_client_config.response_mode IS 'Response Mode: Mechanism used by the wallet to return the presentation.';
-- COMMENT ON COLUMN verifier_client_config.credential_format IS 'Credential Format: Credential format requested from the wallet.';
-- COMMENT ON COLUMN verifier_client_config.credential_type IS 'Credential Type: Format-specific credential type metadata used in the DCQL query.';
-- COMMENT ON COLUMN verifier_client_config.individual_id_claim IS 'Individual ID Claim: Claim requested in DCQL and used as the authenticated subject.';
-- COMMENT ON COLUMN verifier_client_config.trusted_issuers IS 'Trusted Issuers: JSON array of lowercase hex SHA-256 thumbprints of issuer CA certificate files in the configured trusted issuers directory.';
-- COMMENT ON COLUMN verifier_client_config.claim_mappings IS 'Claim Mappings: JSON object mapping verified credential claims to user claim names.';
-- COMMENT ON COLUMN verifier_client_config.additional_config IS 'Additional Config: JSON object containing optional verifier policy overrides.';
-- COMMENT ON COLUMN verifier_client_config.is_active IS 'Is Active: Inactive rows are treated as unknown verifiers.';
-- COMMENT ON COLUMN verifier_client_config.cr_dtimes IS 'Created DateTimestamp : Date and Timestamp when the record is created/inserted';
-- COMMENT ON COLUMN verifier_client_config.upd_dtimes IS 'Updated DateTimestamp : Date and Timestamp when any of the fields in the record is updated with new values.';
