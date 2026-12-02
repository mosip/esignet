CREATE DATABASE mosip_esignet
  ENCODING = 'UTF8' 
  LC_COLLATE = 'en_US.UTF-8' 
  LC_CTYPE = 'en_US.UTF-8' 
  TABLESPACE = pg_default 
  OWNER = postgres
  TEMPLATE  = template0;

COMMENT ON DATABASE mosip_esignet IS 'e-Signet related data is stored in this database';

\c mosip_esignet postgres

DROP SCHEMA IF EXISTS esignet CASCADE;
CREATE SCHEMA esignet;
ALTER SCHEMA esignet OWNER TO postgres;
ALTER DATABASE mosip_esignet SET search_path TO esignet,pg_catalog,public;

CREATE TABLE esignet.client_detail(
	id varchar(100) NOT NULL,
	name varchar(600) NOT NULL,
	rp_id varchar(100) NOT NULL,
	logo_uri varchar(2048) NOT NULL,
	redirect_uris varchar(2048) NOT NULL,
	claims varchar(2048) NOT NULL,
	acr_values varchar(1024) NOT NULL,
	public_key varchar(1024) NOT NULL,
	public_key_hash varchar(128) NOT NULL,
	enc_public_key varchar(1024),
	enc_public_key_hash varchar(128),
	enc_public_key_cert varchar(4000),
	grant_types varchar(512) NOT NULL,
	auth_methods varchar(512) NOT NULL,
	status varchar(20) NOT NULL,
	additional_config varchar(2048),
	cr_dtimes timestamp NOT NULL,
	upd_dtimes timestamp,
	CONSTRAINT pk_clntdtl_id PRIMARY KEY (id),
	CONSTRAINT uk_clntdtl_public_key_hash UNIQUE (public_key_hash)
);

CREATE TABLE esignet.consent_detail (
    id VARCHAR(36) NOT NULL,
    client_id VARCHAR(256) NOT NULL,
    psu_token VARCHAR(256) NOT NULL,
    claims VARCHAR(2048) NOT NULL,
    authorization_scopes VARCHAR(1024) NOT NULL,
    cr_dtimes TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    expire_dtimes TIMESTAMP,
    signature VARCHAR(1024),
    hash VARCHAR(100),
    accepted_claims VARCHAR(1024),
    permitted_scopes VARCHAR(1024),
    PRIMARY KEY (id),
    CONSTRAINT unique_client_token UNIQUE (client_id, psu_token)
);

CREATE INDEX idx_consent_psu_client ON esignet.consent_detail(psu_token, client_id);

create table esignet.consent_history (
    id varchar(36) NOT NULL,
    client_id VARCHAR(256) NOT NULL,
    psu_token VARCHAR(256) NOT NULL,
    claims VARCHAR(2048) NOT NULL,
    authorization_scopes VARCHAR(1024) NOT NULL,
    cr_dtimes TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    expire_dtimes TIMESTAMP,
    signature VARCHAR(1024),
    hash VARCHAR(100),
    accepted_claims VARCHAR(1024),
    permitted_scopes VARCHAR(1024),
    PRIMARY KEY (id)
);
CREATE INDEX idx_consent_history_psu_client ON esignet.consent_history(psu_token, client_id);

CREATE TABLE esignet.key_alias(
    id varchar(36) NOT NULL,
    app_id varchar(36) NOT NULL,
    ref_id varchar(128),
    key_gen_dtimes timestamp,
    key_expire_dtimes timestamp,
    status_code varchar(36),
    lang_code varchar(3),
    cr_by varchar(256) NOT NULL,
    cr_dtimes timestamp NOT NULL,
    upd_by varchar(256),
    upd_dtimes timestamp,
    is_deleted boolean DEFAULT FALSE,
    del_dtimes timestamp,
    cert_thumbprint varchar(100),
    uni_ident varchar(50),
    CONSTRAINT pk_keymals_id PRIMARY KEY (id),
    CONSTRAINT uni_ident_const UNIQUE (uni_ident)
);
CREATE INDEX idx_key_alias_cert_thumbprint ON esignet.key_alias(cert_thumbprint);

CREATE TABLE esignet.key_policy_def(
    app_id varchar(36) NOT NULL,
    key_validity_duration smallint,
    is_active boolean NOT NULL,
    pre_expire_days smallint,
    access_allowed varchar(1024),
    cr_by varchar(256) NOT NULL,
    cr_dtimes timestamp NOT NULL,
    upd_by varchar(256),
    upd_dtimes timestamp,
    is_deleted boolean DEFAULT FALSE,
    del_dtimes timestamp,
    CONSTRAINT pk_keypdef_id PRIMARY KEY (app_id)
);

CREATE TABLE esignet.key_store(
	id varchar(36) NOT NULL,
	master_key varchar(36) NOT NULL,
	private_key varchar(2500) NOT NULL,
	certificate_data varchar(4000) NOT NULL,
	cr_by varchar(256) NOT NULL,
	cr_dtimes timestamp NOT NULL,
	upd_by varchar(256),
	upd_dtimes timestamp,
	is_deleted boolean DEFAULT FALSE,
	del_dtimes timestamp,
	CONSTRAINT pk_keystr_id PRIMARY KEY (id)
);

CREATE TABLE esignet.public_key_registry(
    id_hash varchar(100) NOT NULL,
    auth_factor varchar(25) NOT NULL,
	psu_token varchar(256) NOT NULL,
	public_key varchar(2500) NOT NULL,
	expire_dtimes timestamp NOT NULL,
	wallet_binding_id varchar(256) NOT NULL,
	public_key_hash varchar(100) NOT NULL,
	certificate varchar(4000) NOT NULL,
	cr_dtimes timestamp NOT NULL,
	thumbprint varchar(128) NOT NULL,
	CONSTRAINT pk_public_key_registry PRIMARY KEY (id_hash, auth_factor)
);

CREATE TABLE esignet.ca_cert_store(
	cert_id varchar(36) NOT NULL,
	cert_subject varchar(500) NOT NULL,
	cert_issuer varchar(500) NOT NULL,
	issuer_id varchar(36) NOT NULL,
	cert_not_before timestamp,
	cert_not_after timestamp,
	crl_uri varchar(120),
	cert_data varchar(4000),
	cert_thumbprint varchar(100),
	cert_serial_no varchar(50),
	partner_domain varchar(36),
	cr_by varchar(256),
	cr_dtimes timestamp,
	upd_by varchar(256),
	upd_dtimes timestamp,
	is_deleted boolean DEFAULT FALSE,
	del_dtimes timestamp,
	ca_cert_type varchar(25),
	CONSTRAINT pk_cacs_id PRIMARY KEY (cert_id),
	CONSTRAINT cert_thumbprint_unique UNIQUE (cert_thumbprint,partner_domain)
);

-- Keep in sync with db_scripts/postgresql/mosip_esignet/ddl/esignet-verifier_client_config.sql
CREATE TABLE esignet.verifier_client_config(
	id varchar(100) NOT NULL,
	wallet_name varchar(1024) NOT NULL,
	wallet_uri varchar(2048),
	client_id_scheme varchar(32),
	client_id varchar(2048),
	response_mode varchar(32),
	credential_format varchar(32) NOT NULL DEFAULT 'dc+sd-jwt',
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

-- DEV/CI ONLY verifier client config for the linked-wallet flow node (presentation_definition_id
-- esignet-linked-wallet). Trusted-issuer enforcement is OFF and no CA is listed, so a credential from
-- ANY issuer is accepted: the api-test wallet simulator signs with a fresh self-signed issuer on every
-- run. Never use these values in a real deployment; see
-- db_scripts/postgresql/mosip_esignet/dml/esignet-verifier_client_config.sql for the template.
INSERT INTO esignet.verifier_client_config (id, wallet_name, wallet_uri, client_id_scheme, client_id, response_mode,
	credential_format, credential_type, individual_id_claim, trusted_issuers, claim_mappings,
	additional_config, is_active, cr_dtimes) VALUES
('esignet-linked-wallet', '{"@none":"Inji Wallet","eng":"Inji Wallet"}', 'openid4vp://', 'pre-registered',
	'esignet-verifier', 'direct_post.jwt', 'dc+sd-jwt', 'https://mosip.io/vct/NationalIDCredential', 'uin',
	'[]', NULL, '{"enforce_trusted_issuer":false}', TRUE, now());

INSERT INTO esignet.KEY_POLICY_DEF(APP_ID,KEY_VALIDITY_DURATION,PRE_EXPIRE_DAYS,ACCESS_ALLOWED,IS_ACTIVE,CR_BY,CR_DTIMES) VALUES('ROOT', 2920, 1125, 'NA', true, 'mosipadmin', now());
INSERT INTO esignet.KEY_POLICY_DEF(APP_ID,KEY_VALIDITY_DURATION,PRE_EXPIRE_DAYS,ACCESS_ALLOWED,IS_ACTIVE,CR_BY,CR_DTIMES) VALUES('OIDC_SERVICE', 1095, 50, 'NA', true, 'mosipadmin', now());
INSERT INTO esignet.KEY_POLICY_DEF(APP_ID,KEY_VALIDITY_DURATION,PRE_EXPIRE_DAYS,ACCESS_ALLOWED,IS_ACTIVE,CR_BY,CR_DTIMES) VALUES('OIDC_PARTNER', 1095, 50, 'NA', true, 'mosipadmin', now());
INSERT INTO esignet.KEY_POLICY_DEF(APP_ID,KEY_VALIDITY_DURATION,PRE_EXPIRE_DAYS,ACCESS_ALLOWED,IS_ACTIVE,CR_BY,CR_DTIMES) VALUES('BASE', 1095, 50, 'NA', true, 'mosipadmin', now());

-- Synthetic, non-production test data. The public key used here are intentional for CI only.
INSERT INTO esignet.client_detail(id,"name",rp_id,logo_uri,redirect_uris,claims,acr_values,public_key,public_key_hash,enc_public_key,enc_public_key_hash,enc_public_key_cert,grant_types,auth_methods,status,additional_config,cr_dtimes,upd_dtimes) VALUES
	 ('esignet-mock-client','{"@none":"Postman Test Client","ara":"عميل اختبار بوستمان","eng":"Postman Test Client","fra":"Client de test Postman","hin":"पोस्टमैन टेस्ट क्लाइंट","kan":"ಪೋಸ್ಟ್‌ಮ್ಯಾನ್ ಪರೀಕ್ಷಾ ಕ್ಲೈಂಟ್","khm":"អតិថិជនធ្វើតេស្ត Postman","sin":"පෝස්ට්මෑන් පරීක්ෂණ සේවාදායකයා","spa":"Cliente de prueba de Postman","tam":"போஸ்ட்மேன் டெஸ்ட் கிளையண்ட்"}','decl-ou-1','http://localhost:5000/logo.png','["http://localhost:5000/userprofile"]','["name","email","picture","phone_number","address"]','["mosip:idp:acr:generated-code","mosip:idp:acr:password","mosip:idp:acr:biometrics","mosip:idp:acr:knowledge"]','{"kty":"RSA","e":"AQAB","use":"sig","kid":"L07cZL_eQrVIsehw7zR4dRXDgnCYEbFQMdAkXFxI6Fs","alg":"RS256","n":"z1qtETKy7Fvxvpkh4mSEXPAL6vuKgPpWVE2PfBElwu0NF9Kh6ANX52DRICdj3y_7D0HUqNv8p92op6w8K_rnDPX8E3U8r6Wpiuzg7sSc7M1bKjZCB7mRFCWpuQhxokNW5rxbkppMiDmlNUsTyEqg3GzFZMfsHbY2fQQaSDLoiz43JVtRysocCf3bMeaiWJJci6N3ThhdaGhG1BPxXMcbCNdyIB0BCdj3ywgUnnJBOnXPQqnNrFgxZG8CtXtDDTsU8xtHRKBnidIkRqDzWMFulM1cgjsaei0M5uUpX6UR3FGWmtBxyog5S-dnArwTYz1eI1_J_vEAPfSHbEJY4q6r2Q"}','06b9975366257525d2a2a288db40b4355cb816e429bcc679b274bbcd369ee786','{"kty":"RSA","e":"AQAB","use":"enc","kid":"HckDHCQmbixvwCb5rgeBNCsPmiC-nIvR0palFw1HVBQ","alg":"RSA-OAEP","n":"3rjTbHdLfnruUoZyOk15Ll7o7Rk1XhpKy1oGDCSoU8s8t19aTKQe3iP1uQRee7v-D9EbqqgyQQ1BuM4CVsHX29iN3ip4Q146DhTkNfW00lgZ2WDHMdWUGzalOnMvDe5FXbbqdfzS6qNsopr8f-6D37p_m7teuH01f5ulyOMZXjGBNuzg7rh5JVYd2tweFdybFp0T7tGAIXAu4gNoOAGcGOz_bl5NIxeHl1pT4sklr_U246wBor1pYvSso9EG7RCKYs3V_AkzSeyy50D98YTsy4pK6ydB_Sk_ov_szzRwnZT9NL19nxbW7uKtqzKJtvTNeFWzoIAYS94BhId_hlS4Rw"}','656338bf70461632e8d5cb4baa77681f0c116aa4d66538950b2a659a53802aad','-----BEGIN PUBLIC KEY-----MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA3rjTbHdLfnruUoZyOk15Ll7o7Rk1XhpKy1oGDCSoU8s8t19aTKQe3iP1uQRee7v+D9EbqqgyQQ1BuM4CVsHX29iN3ip4Q146DhTkNfW00lgZ2WDHMdWUGzalOnMvDe5FXbbqdfzS6qNsopr8f+6D37p/m7teuH01f5ulyOMZXjGBNuzg7rh5JVYd2tweFdybFp0T7tGAIXAu4gNoOAGcGOz/bl5NIxeHl1pT4sklr/U246wBor1pYvSso9EG7RCKYs3V/AkzSeyy50D98YTsy4pK6ydB/Sk/ov/szzRwnZT9NL19nxbW7uKtqzKJtvTNeFWzoIAYS94BhId/hlS4RwIDAQAB-----END PUBLIC KEY-----','["authorization_code"]','["private_key_jwt"]','ACTIVE','{"require_pushed_authorization_requests":false,"dpop_bound_access_tokens": false,"require_pkce": true,"userinfo_response_type":"JWS"}','2026-10-05 06:56:31.437289',NULL);

-- OpenID Conformance Suite clients (api-test `conformance` surface). Registered here, like the
-- mock client above, rather than through client-mgmt at run time. The matching PRIVATE keys are
-- in conformance-suite-private/*.json. Synthetic, CI-only throwaway keys: never register these
-- (or reuse the files) in any real environment.
INSERT INTO esignet.client_detail(id,"name",rp_id,logo_uri,redirect_uris,claims,acr_values,public_key,public_key_hash,enc_public_key,enc_public_key_hash,enc_public_key_cert,grant_types,auth_methods,status,additional_config,cr_dtimes,upd_dtimes) VALUES
	 ('conformance-oidcc-client-1','{"@none":"conformance-oidcc-client-1","eng":"conformance-oidcc-client-1"}','conformance-rp','http://localhost:5000/logo.png','["https://healthservices-thunder1.esdev.mosip.net/userprofile","https://www.certification.openid.net/test/a/esignet-test/callback","https://www.certification.openid.net/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum"]','["name","email","phone_number","gender","birthdate"]','["mosip:idp:acr:generated-code","mosip:idp:acr:password","mosip:idp:acr:biometrics"]','{"alg":"PS256","e":"AQAB","kid":"conformance-oidcc-client-1","kty":"RSA","n":"ne4pLZc6N22qHS7z8nwsP894q2PoKm7mh9EzN-xVI_5oPTHPNvbGK_Uv2YtvasE4QzLUPow0yZKNMc5YWP42sAU3i_GW45hb8YNzUobu7flRX93up6-fVDvfakIIfUhYKRvnzDfPyc82UstKbn4IoI9uuZk0hYSIq2_a96m1iRg1wfYPJGbva3roXmeZZWe6NouhQbmhoCyKTwUfwcq5fS5roAmfobU69jFVjZ6WdcxEXR34XDK5V4u87Awx_nfpOsvIrZtdZz89VFzSBk4pf8lALQiTDsGftGM890qizY89E81P_6IIe3WWQho_oA5Z7_1feI2U6C65BgWwpLm9mQ","use":"sig"}','dd9cc77ef6aa8dadb9b8de541a0e544bc24cef43482813232a1e575e5fa79960',NULL,NULL,NULL,'["authorization_code"]','["private_key_jwt"]','ACTIVE',NULL,now(),NULL),
	 ('conformance-oidcc-client-2','{"@none":"conformance-oidcc-client-2","eng":"conformance-oidcc-client-2"}','conformance-rp','http://localhost:5000/logo.png','["https://healthservices-thunder1.esdev.mosip.net/userprofile","https://www.certification.openid.net/test/a/esignet-test/callback","https://www.certification.openid.net/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum"]','["name","email","phone_number","gender","birthdate"]','["mosip:idp:acr:generated-code","mosip:idp:acr:password","mosip:idp:acr:biometrics"]','{"alg":"PS256","e":"AQAB","kid":"conformance-oidcc-client-2","kty":"RSA","n":"3MmtLWe7qufpM3-H8faarDLQhyEovesCD8tGJomoKW1fhTZfndpnySPBUphIjIztYqEmXH_QdqOFzmiOcud8R_hlt9qmwYJDUWuNTyUiuWGX5V0gWAOGm3XSQexDTlm-xHgCRngyyVKp8YSxrRSYnLjerMM1McEk1UtCoN8CJ9WRvmlphnLiu5ufOpGDQQFASsuTuBWw2E6noSV4JfNso_xj4PfC8D1bBxCylxaAXrKXR1IvxsIV538rlnFx8UQwY5QJiP6HPNQbHJm0sUYXrb4v_LWzPKkZYg6YDENlhZn-z7lUtApyC8qE7VOt-y02fzSMBaAr3OqrhzeetnULMQ","use":"sig"}','507b8777a8018a2d653ced727b578507f683aebc29ed75dbae471d4e0aeac352',NULL,NULL,NULL,'["authorization_code"]','["private_key_jwt"]','ACTIVE',NULL,now(),NULL),
	 ('conformance-fapi2-client-1','{"@none":"conformance-fapi2-client-1","eng":"conformance-fapi2-client-1"}','conformance-rp','http://localhost:5000/logo.png','["https://healthservices-thunder1.esdev.mosip.net/userprofile","https://www.certification.openid.net/test/a/esignet-test/callback","https://www.certification.openid.net/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum"]','["name","email","phone_number","gender","birthdate"]','["mosip:idp:acr:generated-code","mosip:idp:acr:password","mosip:idp:acr:biometrics"]','{"alg":"PS256","e":"AQAB","kid":"conformance-fapi2-client-1","kty":"RSA","n":"wBxNgBcmtyWyYQt97897TBZ8_3zgMyyOD_imJWOZtoOiPQZP5a8spMOIjBiTzyOQOp2s64IoOHcPLEoZMIyfMWT3WjxVok3804sboyDH55uHMY97glPC-Ov2nZME0CvRCWtJhdYDpiyrYn1CiG3V0669vPB7dFm1CTu0GezK7mr20iKGbAfO-9TYkYeXBACKF-r7WE9OoUmg435gpgyrhV6nR8_WfgwGQoRRB9c5Ub7Be8cqcJuNd3sxLLEmjGMNahTOQl71os5QzVbGwXnf5E2VJbyeSKdOSfGTrDRAiYNREyZdSnoBR0RLjdn77sE0cKv5bwhd5wZIIE6XtplfgQ","use":"sig"}','6a2674cbd223675030bd37f0657adec44c2e56ac47f3df1c5cdb753994958999',NULL,NULL,NULL,'["authorization_code"]','["private_key_jwt"]','ACTIVE','{"require_pkce":true,"require_pushed_authorization_requests":true,"dpop_bound_access_tokens":true}',now(),NULL),
	 ('conformance-fapi2-client-2','{"@none":"conformance-fapi2-client-2","eng":"conformance-fapi2-client-2"}','conformance-rp','http://localhost:5000/logo.png','["https://healthservices-thunder1.esdev.mosip.net/userprofile","https://www.certification.openid.net/test/a/esignet-test/callback","https://www.certification.openid.net/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback","https://localhost.emobix.co.uk:8443/test/a/esignet-test/callback?dummy1=lorem&dummy2=ipsum"]','["name","email","phone_number","gender","birthdate"]','["mosip:idp:acr:generated-code","mosip:idp:acr:password","mosip:idp:acr:biometrics"]','{"alg":"PS256","e":"AQAB","kid":"conformance-fapi2-client-2","kty":"RSA","n":"vl_zqplycEtZUvySf8PbXRMY4ZY-_iMRYQteI30FicZfvkt8BRgUcldrCKsyjfVUlEVqex3HgQL3ZIb3OWtEnstqLHE4Ugvdqh8md8_iVS6GMNdADx8V-DPLPHbjxsO5_sIBxsahVSfC_dyYH2oxVweNwM6bj-uEok7V6l-jPdjIz1t_ZKApY9GwTrtlMxE8rMk9uIqFY8YXDU8Nm-n7HaVTqmpOYNmqvkiwLlNTAzcX0cBqCt4fwipclSyyMyHqcGRf6nXnCLLKPW2jF5tB3fmwS8iiNNtRTn3tpNcoL5ziP89ejzKZQ1GuyTIVSoHWYBBjvVYROpAwdJ8SRTENEQ","use":"sig"}','2931b6895e58f9636e20d38c3f15ffcb84166f751d8757c4b5412bb2962bf79d',NULL,NULL,NULL,'["authorization_code"]','["private_key_jwt"]','ACTIVE','{"require_pkce":true,"require_pushed_authorization_requests":true,"dpop_bound_access_tokens":true}',now(),NULL);

CREATE DATABASE mosip_mockidentitysystem
  ENCODING = 'UTF8' 
  LC_COLLATE = 'en_US.UTF-8' 
  LC_CTYPE = 'en_US.UTF-8' 
  TABLESPACE = pg_default 
  OWNER = postgres
  TEMPLATE  = template0;

COMMENT ON DATABASE mosip_mockidentitysystem IS 'Mock identity related data is stored in this database';

\c mosip_mockidentitysystem postgres

DROP SCHEMA IF EXISTS mockidentitysystem CASCADE;
CREATE SCHEMA mockidentitysystem;
ALTER SCHEMA mockidentitysystem OWNER TO postgres;
ALTER DATABASE mosip_mockidentitysystem SET search_path TO mockidentitysystem,pg_catalog,public;

CREATE TABLE mockidentitysystem.key_alias(
    id character varying(36) NOT NULL,
    app_id character varying(36) NOT NULL,
    ref_id character varying(128),
    key_gen_dtimes timestamp,
    key_expire_dtimes timestamp,
    status_code character varying(36),
    lang_code character varying(3),
    cr_by character varying(256) NOT NULL,
    cr_dtimes timestamp NOT NULL,
    upd_by character varying(256),
    upd_dtimes timestamp,
    is_deleted boolean DEFAULT FALSE,
    del_dtimes timestamp,
    cert_thumbprint character varying(100),
    uni_ident character varying(50),
    CONSTRAINT pk_keymals_id PRIMARY KEY (id),
    CONSTRAINT uni_ident_const UNIQUE (uni_ident)
);

CREATE TABLE mockidentitysystem.key_policy_def(
    app_id character varying(36) NOT NULL,
    key_validity_duration smallint,
    is_active boolean NOT NULL,
    pre_expire_days smallint,
    access_allowed character varying(1024),
    cr_by character varying(256) NOT NULL,
    cr_dtimes timestamp NOT NULL,
    upd_by character varying(256),
    upd_dtimes timestamp,
    is_deleted boolean DEFAULT FALSE,
    del_dtimes timestamp,
    CONSTRAINT pk_keypdef_id PRIMARY KEY (app_id)
);

CREATE TABLE mockidentitysystem.key_store(
  id character varying(36) NOT NULL,
  master_key character varying(36) NOT NULL,
  private_key character varying(2500) NOT NULL,
  certificate_data character varying NOT NULL,
  cr_by character varying(256) NOT NULL,
  cr_dtimes timestamp NOT NULL,
  upd_by character varying(256),
  upd_dtimes timestamp,
  is_deleted boolean DEFAULT FALSE,
  del_dtimes timestamp,
  CONSTRAINT pk_keystr_id PRIMARY KEY (id)
);

CREATE TABLE mockidentitysystem.kyc_auth(
    kyc_token VARCHAR(255),
    individual_id VARCHAR(255),
    partner_specific_user_token VARCHAR(255),
    response_time TIMESTAMP,
    transaction_id VARCHAR(255),
    validity INTEGER
);

CREATE TABLE mockidentitysystem.mock_identity(
  individual_id VARCHAR(36) NOT NULL,
  identity_json VARCHAR NOT NULL,
    CONSTRAINT pk_mock_id_code PRIMARY KEY (individual_id)
);

CREATE TABLE mockidentitysystem.verified_claim(
    id VARCHAR(100) NOT NULL,
	individual_id VARCHAR(36) NOT NULL,
	claim VARCHAR NOT NULL,
	trust_framework VARCHAR NOT NULL,
	detail VARCHAR,
	cr_by character varying(256) NOT NULL,
    cr_dtimes timestamp NOT NULL,
    upd_by character varying(256),
    upd_dtimes timestamp,
    is_active boolean DEFAULT TRUE,
    CONSTRAINT pk_verified_claim_id PRIMARY KEY (id)
);

CREATE TABLE mockidentitysystem.ca_cert_store(
	cert_id character varying(36) NOT NULL,
	cert_subject character varying(500) NOT NULL,
	cert_issuer character varying(500) NOT NULL,
	issuer_id character varying(36) NOT NULL,
	cert_not_before timestamp,
	cert_not_after timestamp,
	crl_uri character varying(120),
	cert_data character varying,
	cert_thumbprint character varying(100),
	cert_serial_no character varying(50),
	partner_domain character varying(36),
	cr_by character varying(256),
	cr_dtimes timestamp,
	upd_by character varying(256),
	upd_dtimes timestamp,
	is_deleted boolean DEFAULT FALSE,
	del_dtimes timestamp,
	ca_cert_type character varying(25),
	CONSTRAINT pk_cacs_id PRIMARY KEY (cert_id),
	CONSTRAINT cert_thumbprint_unique UNIQUE (cert_thumbprint,partner_domain)
);

CREATE TABLE mockidentitysystem.partner_data (
    partner_id character varying(100) NOT NULL,
    client_id character varying(100) NOT NULL,
    public_key text,
    status character varying(50),
    cr_dtimes timestamp NOT NULL,
    CONSTRAINT pk_partner_data_partner_id_client_id PRIMARY KEY (partner_id, client_id)
);

INSERT INTO mockidentitysystem.KEY_POLICY_DEF(APP_ID,KEY_VALIDITY_DURATION,PRE_EXPIRE_DAYS,ACCESS_ALLOWED,IS_ACTIVE,CR_BY,CR_DTIMES) VALUES('ROOT', 2920, 1125, 'NA', true, 'mosipadmin', now());
INSERT INTO mockidentitysystem.KEY_POLICY_DEF(APP_ID,KEY_VALIDITY_DURATION,PRE_EXPIRE_DAYS,ACCESS_ALLOWED,IS_ACTIVE,CR_BY,CR_DTIMES) VALUES('MOCK_AUTHENTICATION_SERVICE', 1095, 50, 'NA', true, 'mosipadmin', now());

-- Synthetic, non-production test data. The plaintext UIN and PIN are intentional for CI only.
INSERT INTO mockidentitysystem.mock_identity (individual_id,identity_json) VALUES
    ('1774231323','{"individualId":"1774231323","password":"A4BA98331ACD26F1E8598F4EDE21582D92872F34941ACF307864242D285BF626","pin":"545411","email":"siddhartha.km@gmail.com","phone":"+919427357934","fullName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"nickName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"preferredUsername":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"givenName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"middleName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"familyName":[{"language":"fra","value":"Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل"},{"language":"eng","value":"Mansour"}],"gender":[{"language":"eng","value":"Male"},{"language":"fra","value":"Mâle"},{"language":"ara","value":"ذكر"}],"dateOfBirth":"1987/11/25","streetAddress":[{"language":"eng","value":"Slung"}],"locality":[{"language":"eng","value":"yuanwee"}],"password":"A4BA98331ACD26F1E8598F4EDE21582D92872F34941ACF307864242D285BF626","preferredLang":"eng","locale":"en","region":[{"language":"eng","value":"yuanwee"}],"zoneInfo":"test zone","postalCode":"45009","country":[{"language":"fra","value":"CMâttye"},{"language":"ara","value":"دسييسيكدك"},{"language":"eng","value":"Cmattey"}],"encodedPhoto":"data:image/jpeg;base64,/9j/4AAQSkZJRgABAgAAAQABAAD/wAARCAMABAADAREAAhE"}'),
	('+919876543210@phone','{"individualId":"1774231323","password":"A4BA98331ACD26F1E8598F4EDE21582D92872F34941ACF307864242D285BF626","pin":"545411","email":"siddhartha.km@gmail.com","phone":"+919427357934","fullName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"nickName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"preferredUsername":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"givenName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"middleName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"familyName":[{"language":"fra","value":"Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل"},{"language":"eng","value":"Mansour"}],"gender":[{"language":"eng","value":"Male"},{"language":"fra","value":"Mâle"},{"language":"ara","value":"ذكر"}],"dateOfBirth":"1987/11/25","streetAddress":[{"language":"eng","value":"Slung"}],"locality":[{"language":"eng","value":"yuanwee"}],"password":"A4BA98331ACD26F1E8598F4EDE21582D92872F34941ACF307864242D285BF626","preferredLang":"eng","locale":"en","region":[{"language":"eng","value":"yuanwee"}],"zoneInfo":"test zone","postalCode":"45009","country":[{"language":"fra","value":"CMâttye"},{"language":"ara","value":"دسييسيكدك"},{"language":"eng","value":"Cmattey"}],"encodedPhoto":"data:image/jpeg;base64,/9j/4AAQSkZJRgABAgAAAQABAAD/wAARCAMABAADAREAAhE"}'),
	('siddhartha.km@gmail.com@email','{"individualId":"1774231323","password":"A4BA98331ACD26F1E8598F4EDE21582D92872F34941ACF307864242D285BF626","pin":"545411","email":"siddhartha.km@gmail.com","phone":"+919427357934","fullName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"nickName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"preferredUsername":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"givenName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"middleName":[{"language":"fra","value":"Siddharth K Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل دسييسيكدكنوڤو"},{"language":"eng","value":"Siddharth K Mansour"}],"familyName":[{"language":"fra","value":"Mansour"},{"language":"ara","value":"تتگلدكنسَزقهِقِفل"},{"language":"eng","value":"Mansour"}],"gender":[{"language":"eng","value":"Male"},{"language":"fra","value":"Mâle"},{"language":"ara","value":"ذكر"}],"dateOfBirth":"1987/11/25","streetAddress":[{"language":"eng","value":"Slung"}],"locality":[{"language":"eng","value":"yuanwee"}],"password":"A4BA98331ACD26F1E8598F4EDE21582D92872F34941ACF307864242D285BF626","preferredLang":"eng","locale":"en","region":[{"language":"eng","value":"yuanwee"}],"zoneInfo":"test zone","postalCode":"45009","country":[{"language":"fra","value":"CMâttye"},{"language":"ara","value":"دسييسيكدك"},{"language":"eng","value":"Cmattey"}],"encodedPhoto":"data:image/jpeg;base64,/9j/4AAQSkZJRgABAgAAAQABAAD/wAARCAMABAADAREAAhE"}');
