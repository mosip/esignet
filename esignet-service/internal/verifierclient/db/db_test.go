/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package db

import (
	"context"
	"database/sql"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/suite"
)

type DBTestSuite struct {
	suite.Suite
}

func TestDBTestSuite(t *testing.T) {
	suite.Run(t, new(DBTestSuite))
}

func (ts *DBTestSuite) TestNewRebindsPlaceholdersPerDriver() {
	pg := New(nil, "postgres")
	ts.Assert().Contains(pg.getActiveVerifierClientConfig, "id = $1")
	ts.Assert().NotContains(pg.getActiveVerifierClientConfig, "?")

	my := New(nil, "mysql")
	ts.Assert().Contains(my.getActiveVerifierClientConfig, "id = ?")
	ts.Assert().NotContains(my.getActiveVerifierClientConfig, "$1")
}

func (ts *DBTestSuite) TestQueryFiltersInactiveRows() {
	q := New(nil, "postgres")
	ts.Assert().Contains(q.getActiveVerifierClientConfig, "FROM verifier_client_config")
	ts.Assert().Contains(q.getActiveVerifierClientConfig, "is_active = TRUE")
}

// TestColumnsMatchVerifierClientConfig guards the hand-maintained column list against
// drifting from the VerifierClientConfig db tags: a missing column would silently never
// be read, an extra one would make sqlx fail with "missing destination name".
func (ts *DBTestSuite) TestColumnsMatchVerifierClientConfig() {
	want := map[string]bool{}
	t := reflect.TypeOf(VerifierClientConfig{})
	for i := range t.NumField() {
		if tag := t.Field(i).Tag.Get("db"); tag != "" && tag != "-" {
			want[tag] = true
		}
	}
	got := map[string]bool{}
	for _, c := range strings.Split(verifierClientConfigColumns, ",") {
		if col := strings.TrimSpace(c); col != "" {
			got[col] = true
		}
	}
	ts.Assert().Equal(want, got, "verifierClientConfigColumns must list exactly the VerifierClientConfig db tags")
}

func (ts *DBTestSuite) newMock(driver string) (*Queries, sqlmock.Sqlmock) {
	conn, mock, err := sqlmock.New()
	ts.Require().NoError(err)
	ts.T().Cleanup(func() { _ = conn.Close() })
	return New(sqlx.NewDb(conn, driver), driver), mock
}

func columnNames() []string {
	var cols []string
	for _, c := range strings.Split(verifierClientConfigColumns, ",") {
		cols = append(cols, strings.TrimSpace(c))
	}
	return cols
}

func (ts *DBTestSuite) TestGetActiveVerifierClientConfigMapsAllColumns() {
	q, mock := ts.newMock("postgres")
	cr := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	rows := sqlmock.NewRows(columnNames()).AddRow(
		"esignet-linked-wallet", `{"eng":"Inji Wallet"}`, "openid4vp://authorize", "x509_san_dns", nil,
		"direct_post.jwt", "dc+sd-jwt", "https://mosip.io/vct/NationalIDCredential", "UIN",
		`["b93b"]`, `{"UIN":"individual_id"}`, `{"enforce_trusted_issuer":true}`, true, cr, nil,
	)
	mock.ExpectQuery(regexp.QuoteMeta(q.getActiveVerifierClientConfig)).WithArgs("esignet-linked-wallet").WillReturnRows(rows)

	got, err := q.GetActiveVerifierClientConfig(context.Background(), "esignet-linked-wallet")
	ts.Require().NoError(err)
	ts.Assert().Equal(VerifierClientConfig{
		ID:                "esignet-linked-wallet",
		WalletName:        `{"eng":"Inji Wallet"}`,
		WalletURI:         sql.NullString{String: "openid4vp://authorize", Valid: true},
		ClientIDScheme:    sql.NullString{String: "x509_san_dns", Valid: true},
		ResponseMode:      sql.NullString{String: "direct_post.jwt", Valid: true},
		CredentialFormat:  "dc+sd-jwt",
		CredentialType:    "https://mosip.io/vct/NationalIDCredential",
		IndividualIDClaim: "UIN",
		TrustedIssuers:    `["b93b"]`,
		ClaimMappings:     sql.NullString{String: `{"UIN":"individual_id"}`, Valid: true},
		AdditionalConfig:  sql.NullString{String: `{"enforce_trusted_issuer":true}`, Valid: true},
		IsActive:          true,
		CrDtimes:          cr,
	}, got)
	ts.Assert().NoError(mock.ExpectationsWereMet())
}

// TestGetActiveVerifierClientConfigMySQLBoolean checks that MySQL's tinyint(1) boolean
// (returned as an integer) scans into the Go bool field.
func (ts *DBTestSuite) TestGetActiveVerifierClientConfigMySQLBoolean() {
	q, mock := ts.newMock("mysql")
	rows := sqlmock.NewRows(columnNames()).AddRow(
		"w", `{}`, nil, nil, nil, nil, "dc+sd-jwt", "vct", "UIN", `[]`, nil, nil, int64(1), time.Now(), nil,
	)
	mock.ExpectQuery(regexp.QuoteMeta(q.getActiveVerifierClientConfig)).WithArgs("w").WillReturnRows(rows)

	got, err := q.GetActiveVerifierClientConfig(context.Background(), "w")
	ts.Require().NoError(err)
	ts.Assert().True(got.IsActive)
}

func (ts *DBTestSuite) TestGetActiveVerifierClientConfigNotFound() {
	q, mock := ts.newMock("postgres")
	mock.ExpectQuery(regexp.QuoteMeta(q.getActiveVerifierClientConfig)).WithArgs("missing").
		WillReturnRows(sqlmock.NewRows(columnNames()))

	_, err := q.GetActiveVerifierClientConfig(context.Background(), "missing")
	ts.Assert().ErrorIs(err, sql.ErrNoRows)
}
