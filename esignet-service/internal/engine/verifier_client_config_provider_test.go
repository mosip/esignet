/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package engine

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/config"
)

// fakeVerifierKeyProvider implements only GetPublicKeys; any other RuntimeCryptoProvider method panics
// through the nil embedded interface, which flags an unexpected call.
type fakeVerifierKeyProvider struct {
	providers.RuntimeCryptoProvider
	keys      []providers.PublicKeyInfo
	err       error
	calls     int
	gotFilter providers.PublicKeyFilter
}

func (f *fakeVerifierKeyProvider) GetPublicKeys(_ context.Context, filter providers.PublicKeyFilter) ([]providers.PublicKeyInfo, error) {
	f.calls++
	f.gotFilter = filter
	return f.keys, f.err
}

func TestSetDefaultOpenID4VPVerifierID(t *testing.T) {
	const signingKeyID = "OIDC_SERVICE"

	// Expected values are fixed vectors: base64url(SHA-256(input)) without padding, computed
	// independently with openssl, so the test does not just restate the implementation.
	const (
		leafDERHashID   = "x509_hash:Hpp7iivNPhy6k9sHtBIXQYRl7pPp1ZowMWBHBi68YC8" // "leaf-cert-der"
		chainLeafHashID = "x509_hash:PzXbTYQTmneVVSonWOxb2OjbR6EOnR6Py_87afoWv4s" // "chain-leaf-der"
	)

	tests := []struct {
		name      string
		preset    string // value of the env var before the call; "" means unset
		provider  *fakeVerifierKeyProvider
		wantEnv   string
		wantErr   bool
		wantCalls int
	}{
		{
			name:      "explicit env value wins and the key is not looked up",
			preset:    "x509_hash:explicit",
			provider:  &fakeVerifierKeyProvider{keys: []providers.PublicKeyInfo{{CertificateDER: []byte("leaf-cert-der")}}},
			wantEnv:   "x509_hash:explicit",
			wantCalls: 0,
		},
		{
			name:      "derived from the leaf certificate DER",
			provider:  &fakeVerifierKeyProvider{keys: []providers.PublicKeyInfo{{CertificateDER: []byte("leaf-cert-der")}}},
			wantEnv:   leafDERHashID,
			wantCalls: 1,
		},
		{
			name: "first entry of the chain is hashed, as the engine does with x5c[0]",
			provider: &fakeVerifierKeyProvider{keys: []providers.PublicKeyInfo{{
				CertificateDER:      []byte("leaf-cert-der"),
				CertificateChainDER: [][]byte{[]byte("chain-leaf-der"), []byte("intermediate-der")},
			}}},
			wantEnv:   chainLeafHashID,
			wantCalls: 1,
		},
		{
			name: "only the first key is used",
			provider: &fakeVerifierKeyProvider{keys: []providers.PublicKeyInfo{
				{CertificateDER: []byte("leaf-cert-der")},
				{CertificateDER: []byte("chain-leaf-der")},
			}},
			wantEnv:   leafDERHashID,
			wantCalls: 1,
		},
		{
			name:      "key lookup error",
			provider:  &fakeVerifierKeyProvider{err: errors.New("keystore down")},
			wantErr:   true,
			wantCalls: 1,
		},
		{
			name:      "no keys",
			provider:  &fakeVerifierKeyProvider{},
			wantErr:   true,
			wantCalls: 1,
		},
		{
			name:      "key is not certificate-backed",
			provider:  &fakeVerifierKeyProvider{keys: []providers.PublicKeyInfo{{KeyID: "k1"}}},
			wantErr:   true,
			wantCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv restores the original value when the test ends.
			t.Setenv(openID4VPVerifierIDEnv, tt.preset)
			if tt.preset == "" {
				require.NoError(t, os.Unsetenv(openID4VPVerifierIDEnv))
			}

			err := setDefaultOpenID4VPVerifierID(context.Background(), tt.provider, signingKeyID)

			require.Equal(t, tt.wantCalls, tt.provider.calls)
			if tt.wantCalls > 0 {
				require.Equal(t, signingKeyID, tt.provider.gotFilter.KeyID)
			}
			if tt.wantErr {
				require.Error(t, err)
				_, set := os.LookupEnv(openID4VPVerifierIDEnv)
				require.False(t, set, "env var must stay unset on error")
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantEnv, os.Getenv(openID4VPVerifierIDEnv))
		})
	}
}

// An env var that is set but empty is treated as unset, so it still gets derived.
func TestSetDefaultOpenID4VPVerifierID_EmptyEnvIsDerived(t *testing.T) {
	t.Setenv(openID4VPVerifierIDEnv, "")
	p := &fakeVerifierKeyProvider{keys: []providers.PublicKeyInfo{{CertificateDER: []byte("leaf-cert-der")}}}

	require.NoError(t, setDefaultOpenID4VPVerifierID(context.Background(), p, "OIDC_SERVICE"))
	require.Equal(t, "x509_hash:Hpp7iivNPhy6k9sHtBIXQYRl7pPp1ZowMWBHBi68YC8", os.Getenv(openID4VPVerifierIDEnv))
}

// The constructor derives the verifier ID from the configured OpenID4VP signing key.
func TestNewVerifierClientConfigProvider_DerivesVerifierID(t *testing.T) {
	t.Setenv(openID4VPVerifierIDEnv, "")
	p := &fakeVerifierKeyProvider{keys: []providers.PublicKeyInfo{{CertificateDER: []byte("leaf-cert-der")}}}

	require.NotNil(t, NewVerifierClientConfigProvider(&config.AppConfig{}, p))
	require.Equal(t, config.OIDCServiceAppID, p.gotFilter.KeyID)
	require.Equal(t, "x509_hash:Hpp7iivNPhy6k9sHtBIXQYRl7pPp1ZowMWBHBi68YC8", os.Getenv(openID4VPVerifierIDEnv))
}

// A derivation failure is logged, not fatal: the provider is still returned.
func TestNewVerifierClientConfigProvider_DerivationFailureStillReturnsProvider(t *testing.T) {
	t.Setenv(openID4VPVerifierIDEnv, "")
	p := &fakeVerifierKeyProvider{err: errors.New("keystore down")}

	require.NotNil(t, NewVerifierClientConfigProvider(&config.AppConfig{}, p))
	require.Equal(t, 1, p.calls)
	require.Empty(t, os.Getenv(openID4VPVerifierIDEnv))
}
