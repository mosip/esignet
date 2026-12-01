/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package engine

import (
	"context"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/common"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/config"
)

type resourceProvider struct {
	cfg *config.AppConfig
}

// NewResourceProvider returns a providers.ResourceServerProvider backed by the deployment's
// configured resource_servers registry (config.AppConfig.ResourceServers).
func NewResourceProvider(cfg *config.AppConfig) providers.ResourceServerProvider {
	return &resourceProvider{cfg: cfg}
}

func (p *resourceProvider) GetResourceServerByIdentifier(
	_ context.Context, identifier string,
) (*providers.ResourceServer, *common.ServiceError) {
	rs := p.cfg.ResourceServerByIdentifier(identifier)
	if rs == nil {
		return nil, clientError("resource_server_not_found", nil)
	}
	return toProviderResourceServer(rs), nil
}

func (p *resourceProvider) GetResourceServer(
	_ context.Context, id string,
) (*providers.ResourceServer, *common.ServiceError) {
	rs := p.cfg.ResourceServerByID(id)
	if rs == nil {
		return nil, clientError("resource_server_not_found", nil)
	}
	return toProviderResourceServer(rs), nil
}

// ValidatePermissions returns the subset of permissions not defined on the given resource
// server's configured scopes. An unknown resourceServerID invalidates every permission.
func (p *resourceProvider) ValidatePermissions(
	_ context.Context, resourceServerID string, permissions []string,
) ([]string, *common.ServiceError) {
	rs := p.cfg.ResourceServerByID(resourceServerID)
	if rs == nil {
		return permissions, nil
	}
	invalid := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		if _, ok := rs.Scopes[permission]; !ok {
			invalid = append(invalid, permission)
		}
	}
	return invalid, nil
}

// GetResourceServerByPermissions resolves the resource server a token binds to. A non-empty
// resourceIdentifier is resolved by identifier only. Otherwise the requested permissions are matched
// against each resource server's configured scopes. Only the requested permissions that some
// resource server defines take part; the rest are left for ValidatePermissions to report. There is
// no default resource server: the client must send `resource` or request permissions some
// resource server defines.
//
//   - No requested permission is defined anywhere: resource_server_not_found.
//   - Exactly one resource server defines all of the defined permissions: bind to it.
//   - More than one does (a shared scope), or none does (the permissions span resource servers):
//     ambiguous.
func (p *resourceProvider) GetResourceServerByPermissions(ctx context.Context,
	resourceIdentifier string, permissions []string,
) (*providers.ResourceServer, *common.ServiceError) {
	if resourceIdentifier != "" {
		return p.GetResourceServerByIdentifier(ctx, resourceIdentifier)
	}

	known := p.definedPermissions(permissions)
	if len(known) == 0 {
		return nil, clientError("resource_server_not_found", nil)
	}

	var matched *config.ResourceServerConfig
	for i := range p.cfg.ResourceServers {
		rs := &p.cfg.ResourceServers[i]
		if !hasAllScopes(rs, known) {
			continue
		}
		if matched != nil {
			return nil, ambiguousPermissions()
		}
		matched = rs
	}
	if matched == nil {
		return nil, ambiguousPermissions()
	}
	return toProviderResourceServer(matched), nil
}

// definedPermissions returns the distinct permissions that at least one configured resource server
// defines as a scope, in request order.
func (p *resourceProvider) definedPermissions(permissions []string) []string {
	known := make([]string, 0, len(permissions))
	seen := make(map[string]struct{}, len(permissions))
	for _, permission := range permissions {
		if _, dup := seen[permission]; dup {
			continue
		}
		seen[permission] = struct{}{}
		for i := range p.cfg.ResourceServers {
			if _, ok := p.cfg.ResourceServers[i].Scopes[permission]; ok {
				known = append(known, permission)
				break
			}
		}
	}
	return known
}

func hasAllScopes(rs *config.ResourceServerConfig, permissions []string) bool {
	for _, permission := range permissions {
		if _, ok := rs.Scopes[permission]; !ok {
			return false
		}
	}
	return true
}

func ambiguousPermissions() *common.ServiceError {
	ambiguous := common.ErrorAmbiguousPermissions
	return &ambiguous
}

func toProviderResourceServer(rs *config.ResourceServerConfig) *providers.ResourceServer {
	return &providers.ResourceServer{
		ID:         rs.ID,
		Name:       rs.ID,
		Identifier: rs.Identifier,
	}
}
