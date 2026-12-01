/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package engine

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/common"

	"github.com/mosip/esignet/internal/config"
)

func testResourceServers() []config.ResourceServerConfig {
	return []config.ResourceServerConfig{
		{
			ID:         "rs-main",
			Identifier: "https://main.example.com/resource",
			Scopes:     map[string]string{"read": "Read", "write": "Write"},
		},
		{
			ID:         "rs-other",
			Identifier: "https://other.example.com/resource",
			Scopes:     map[string]string{"admin": "Admin"},
		},
	}
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByIdentifier_Found() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByIdentifier(context.Background(), "https://other.example.com/resource")
	require.Nil(ts.T(), svcErr)
	require.NotNil(ts.T(), rs)
	assert.Equal(ts.T(), "rs-other", rs.ID)
	assert.Equal(ts.T(), "https://other.example.com/resource", rs.Identifier)
}

// An empty identifier resolves no resource server: there is no default to fall back to.
func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByIdentifier_EmptyNotFound() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByIdentifier(context.Background(), "")
	assert.Nil(ts.T(), rs)
	require.NotNil(ts.T(), svcErr)
	assert.Equal(ts.T(), common.ClientErrorType, svcErr.Type)
	assert.Equal(ts.T(), "resource_server_not_found", svcErr.Code)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByIdentifier_UnknownIdentifier() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByIdentifier(context.Background(), "https://unknown.example.com")
	assert.Nil(ts.T(), rs)
	require.NotNil(ts.T(), svcErr)
	assert.Equal(ts.T(), common.ClientErrorType, svcErr.Type)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByIdentifier_EmptyNoResourceServers() {
	p := NewResourceProvider(&config.AppConfig{})
	rs, svcErr := p.GetResourceServerByIdentifier(context.Background(), "")
	assert.Nil(ts.T(), rs)
	require.NotNil(ts.T(), svcErr)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServer_Found() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServer(context.Background(), "rs-other")
	require.Nil(ts.T(), svcErr)
	require.NotNil(ts.T(), rs)
	assert.Equal(ts.T(), "https://other.example.com/resource", rs.Identifier)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServer_NotFound() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServer(context.Background(), "does-not-exist")
	assert.Nil(ts.T(), rs)
	require.NotNil(ts.T(), svcErr)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_ValidatePermissions_AllValid() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	invalid, svcErr := p.ValidatePermissions(context.Background(), "rs-main", []string{"read", "write"})
	require.Nil(ts.T(), svcErr)
	assert.Empty(ts.T(), invalid)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_ValidatePermissions_PartiallyInvalid() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	invalid, svcErr := p.ValidatePermissions(context.Background(), "rs-main", []string{"read", "admin"})
	require.Nil(ts.T(), svcErr)
	assert.Equal(ts.T(), []string{"admin"}, invalid)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_ValidatePermissions_UnknownResourceServer() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	invalid, svcErr := p.ValidatePermissions(context.Background(), "does-not-exist", []string{"read", "write"})
	require.Nil(ts.T(), svcErr)
	assert.Equal(ts.T(), []string{"read", "write"}, invalid)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByPermissions_MatchesScope() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByPermissions(context.Background(), "", []string{"unknown", "admin"})
	require.Nil(ts.T(), svcErr)
	require.NotNil(ts.T(), rs)
	assert.Equal(ts.T(), "rs-other", rs.ID)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByPermissions_NoMatch() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByPermissions(context.Background(), "", []string{"unknown"})
	assert.Nil(ts.T(), rs)
	require.NotNil(ts.T(), svcErr)
	assert.Equal(ts.T(), common.ClientErrorType, svcErr.Type)
	assert.Equal(ts.T(), "resource_server_not_found", svcErr.Code)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByPermissions_EmptyPermissions() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByPermissions(context.Background(), "", nil)
	assert.Nil(ts.T(), rs)
	require.NotNil(ts.T(), svcErr)
	assert.Equal(ts.T(), "resource_server_not_found", svcErr.Code)
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByPermissions_Ambiguous() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByPermissions(context.Background(), "", []string{"read", "admin"})
	assert.Nil(ts.T(), rs)
	require.NotNil(ts.T(), svcErr)
	assert.Equal(ts.T(), common.ErrorAmbiguousPermissions.Code, svcErr.Code)
}

// sharedScopeResourceServers defines "read" on both resource servers.
func sharedScopeResourceServers() []config.ResourceServerConfig {
	return []config.ResourceServerConfig{
		{
			ID:         "rs-a",
			Identifier: "https://a.example.com/resource",
			Scopes:     map[string]string{"read": "Read", "write": "Write"},
		},
		{
			ID:         "rs-b",
			Identifier: "https://b.example.com/resource",
			Scopes:     map[string]string{"read": "Read", "admin": "Admin"},
		},
	}
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByPermissions_SharedScopeFullMatchWins() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: sharedScopeResourceServers()})
	cases := map[string]struct {
		permissions []string
		wantID      string
	}{
		"read write binds to rs-a": {permissions: []string{"read", "write"}, wantID: "rs-a"},
		"read admin binds to rs-b": {permissions: []string{"read", "admin"}, wantID: "rs-b"},
		"unknown read write binds to rs-a": {
			permissions: []string{"unknown", "read", "write"}, wantID: "rs-a",
		},
	}
	for name, c := range cases {
		ts.Run(name, func() {
			rs, svcErr := p.GetResourceServerByPermissions(context.Background(), "", c.permissions)
			ts.Require().Nil(svcErr)
			ts.Require().NotNil(rs)
			ts.Equal(c.wantID, rs.ID)
		})
	}
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByPermissions_SharedScopeAmbiguous() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: sharedScopeResourceServers()})
	cases := map[string][]string{
		// Both resource servers define every requested permission; the default does not break the tie.
		"fully covered by both": {"read"},
		// Each resource server defines some, neither defines all.
		"spread over both": {"read", "write", "admin"},
		// Same, with a permission no resource server defines.
		"spread over both with unknown": {"unknown", "read", "write", "admin"},
	}
	for name, permissions := range cases {
		ts.Run(name, func() {
			rs, svcErr := p.GetResourceServerByPermissions(context.Background(), "", permissions)
			ts.Nil(rs)
			ts.Require().NotNil(svcErr)
			ts.Equal(common.ErrorAmbiguousPermissions.Code, svcErr.Code)
		})
	}
}

func (ts *ResourceProviderTestSuite) TestResourceProvider_GetResourceServerByPermissions_IdentifierWins() {
	p := NewResourceProvider(&config.AppConfig{ResourceServers: testResourceServers()})
	rs, svcErr := p.GetResourceServerByPermissions(context.Background(),
		"https://main.example.com/resource", []string{"admin"})
	require.Nil(ts.T(), svcErr)
	require.NotNil(ts.T(), rs)
	assert.Equal(ts.T(), "rs-main", rs.ID)
}

type ResourceProviderTestSuite struct {
	suite.Suite
}

func TestResourceProviderTestSuite(t *testing.T) {
	suite.Run(t, new(ResourceProviderTestSuite))
}
