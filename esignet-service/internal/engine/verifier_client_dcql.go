/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package engine

import (
	"crypto/x509"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"
)

// verifierCredentialFormatSDJWT is the only credential format Thunder's built-in verifier supports.
const verifierCredentialFormatSDJWT = "dc+sd-jwt"

// buildVerifierDCQL fills the eSignet DCQL template for one verifier client config:
//
//	{
//	  "credentials": [{
//	    "id": "<verifier_client_config.id>",
//	    "format": "dc+sd-jwt",
//	    "meta": { "vct_values": ["<credential_type>"] },
//	    "claims": [{ "path": ["<individual_id_claim>", ...] }],
//	    "trusted_authorities": [{ "type": "aki", "values": ["<SKI of each trusted issuer CA>"] }],
//	    "require_cryptographic_holder_binding": <key binding enforced>
//	  }]
//	}
//
// Thunder accepts exactly one credential query with one vct value and treats every listed claim as
// mandatory, so the individual-ID claim is the single requested claim. anchors is keyed by
// base64url SubjectKeyId; the keys are emitted sorted so the signed request object is
// deterministic. trusted_authorities is omitted when no CA is listed.
func buildVerifierDCQL(
	verifierID, credentialType string, individualIDPath []interface{},
	anchors map[string]*x509.Certificate, requireHolderBinding bool,
) providers.DCQLQuery {
	credential := providers.DCQLCredentialQuery{
		ID:                                verifierID,
		Format:                            verifierCredentialFormatSDJWT,
		Meta:                              &providers.DCQLMeta{VCTValues: []string{credentialType}},
		Claims:                            []providers.DCQLClaimsQuery{{Path: individualIDPath}},
		RequireCryptographicHolderBinding: requireHolderBinding,
	}
	if len(anchors) > 0 {
		credential.TrustedAuthorities = []providers.DCQLTrustedAuthority{
			{Type: "aki", Values: slices.Sorted(maps.Keys(anchors))},
		}
	}
	return providers.DCQLQuery{Credentials: []providers.DCQLCredentialQuery{credential}}
}

// claimPathToSegments converts a dotted claim path (e.g. "credentialSubject.UIN") into DCQL path
// segments, matching how Thunder splits SubjectClaim.
func claimPathToSegments(path string) ([]interface{}, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("empty claim path")
	}
	parts := strings.Split(path, ".")
	segments := make([]interface{}, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			return nil, fmt.Errorf("malformed claim path %q", path)
		}
		segments = append(segments, part)
	}
	return segments, nil
}
