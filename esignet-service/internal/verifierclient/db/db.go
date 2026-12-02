/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

// Package db implements the read-only persistence layer for the
// verifier_client_config table using jmoiron/sqlx. Queries are written with "?"
// placeholders and rebound for the selected driver (see persistence.Rebind),
// so the same query text runs on PostgreSQL and MySQL.
package db

import (
	"context"

	"github.com/mosip/esignet/internal/persistence"
)

// TX is the subset of *sqlx.DB / *sqlx.Tx that Queries uses.
type TX interface {
	GetContext(ctx context.Context, dest interface{}, query string, args ...interface{}) error
}

// Querier is the persistence contract the verifierclient provider programs against.
type Querier interface {
	// GetActiveVerifierClientConfig returns the active verifier_client_config row with the given id,
	// or sql.ErrNoRows when it does not exist or is inactive.
	GetActiveVerifierClientConfig(ctx context.Context, id string) (VerifierClientConfig, error)
}

// verifierClientConfigColumns is the full verifier_client_config column list, in
// VerifierClientConfig field order. TestColumnsMatchVerifierClientConfig guards it against
// drifting from the VerifierClientConfig db tags.
const verifierClientConfigColumns = `id, wallet_name, wallet_uri, client_id_scheme, client_id, response_mode,
	credential_format, credential_type, individual_id_claim, trusted_issuers, claim_mappings,
	additional_config, is_active, cr_dtimes, upd_dtimes`

// Queries is the sqlx-backed Querier implementation.
type Queries struct {
	db                            TX
	getActiveVerifierClientConfig string
}

var _ Querier = (*Queries)(nil)

// New returns a Queries backed by conn. driverName selects the placeholder
// style via persistence.Rebind and must be the sql/sqlx driver name.
func New(conn TX, driverName string) *Queries {
	return &Queries{
		db: conn,
		// Inactive rows are filtered here, so a deactivated wallet is
		// indistinguishable from an unknown one to the engine.
		getActiveVerifierClientConfig: persistence.Rebind(driverName,
			`SELECT `+verifierClientConfigColumns+` FROM verifier_client_config WHERE id = ? AND is_active = TRUE LIMIT 1`),
	}
}

// GetActiveVerifierClientConfig implements Querier.
func (q *Queries) GetActiveVerifierClientConfig(ctx context.Context, id string) (VerifierClientConfig, error) {
	var row VerifierClientConfig
	if err := q.db.GetContext(ctx, &row, q.getActiveVerifierClientConfig, id); err != nil {
		return VerifierClientConfig{}, err
	}
	return row, nil
}
