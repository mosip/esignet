/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package db

import (
	"database/sql"
	"time"
)

// VerifierClientConfig is the verifier_client_config row model. It is hand-maintained
// alongside db.go; verifierClientConfigColumns must list exactly these db tags.
//
// JSON-valued columns (wallet_name, trusted_issuers, claim_mappings,
// additional_config) are kept as raw strings here and parsed by the
// verifierclient package, matching how clientmgmt treats client_detail.
type VerifierClientConfig struct {
	ID                string         `db:"id" json:"id"`
	WalletName        string         `db:"wallet_name" json:"wallet_name"`
	WalletURI         sql.NullString `db:"wallet_uri" json:"wallet_uri"`
	ClientIDScheme    sql.NullString `db:"client_id_scheme" json:"client_id_scheme"`
	ClientID          sql.NullString `db:"client_id" json:"client_id"`
	ResponseMode      sql.NullString `db:"response_mode" json:"response_mode"`
	CredentialFormat  string         `db:"credential_format" json:"credential_format"`
	CredentialType    string         `db:"credential_type" json:"credential_type"`
	IndividualIDClaim string         `db:"individual_id_claim" json:"individual_id_claim"`
	TrustedIssuers    string         `db:"trusted_issuers" json:"trusted_issuers"`
	ClaimMappings     sql.NullString `db:"claim_mappings" json:"claim_mappings"`
	AdditionalConfig  sql.NullString `db:"additional_config" json:"additional_config"`
	IsActive          bool           `db:"is_active" json:"is_active"`
	CrDtimes          time.Time      `db:"cr_dtimes" json:"cr_dtimes"`
	UpdDtimes         sql.NullTime   `db:"upd_dtimes" json:"upd_dtimes"`
}
