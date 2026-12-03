/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package clientmgmt

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/text/language"

	"github.com/mosip/esignet/internal/clientmgmt/db"
)

var allowedClaims = map[string]struct{}{
	"name": {}, "given_name": {}, "middle_name": {}, "preferred_username": {},
	"nickname": {}, "gender": {}, "birthdate": {}, "email": {},
	"phone_number": {}, "picture": {}, "address": {},
}

var allowedACRAll = map[string]struct{}{
	"mosip:idp:acr:static-code":    {},
	"mosip:idp:acr:generated-code": {},
	"mosip:idp:acr:linked-wallet":  {},
	"mosip:idp:acr:biometrics":     {},
	"mosip:idp:acr:id-token":       {},
	"mosip:idp:acr:password":       {},
	"mosip:idp:acr:knowledge":      {},
}

var allowedACROIDCPut = map[string]struct{}{
	"mosip:idp:acr:static-code":    {},
	"mosip:idp:acr:generated-code": {},
	"mosip:idp:acr:linked-wallet":  {},
	"mosip:idp:acr:biometrics":     {},
}

// ValidateCreate validates a create request for the given API profile.
// supportedEncAlgs restricts req.EncPublicKey's alg to the runtime crypto
// provider's supported encryption algorithms; pass nil/empty to skip that
// restriction.
func ValidateCreate(profile Profile, req CreateClientRequest, supportedEncAlgs []string) error {
	if profile == ProfileOIDC {
		if req.ClientNameLangMap != nil {
			return validationErr("invalid_input")
		}
		if len(req.AdditionalConfig) > 0 {
			return validationErr("invalid_input")
		}
	} else {
		if req.ClientNameLangMap == nil {
			return validationErr("invalid_input")
		}
		if profile == ProfileOAuth && len(req.AdditionalConfig) > 0 {
			return validationErr("invalid_input")
		}
	}

	if err := validateClientID(req.ClientID); err != nil {
		return err
	}
	if err := validateClientName(req.ClientName); err != nil {
		return err
	}
	if profile != ProfileOIDC {
		if err := validateClientNameLangMap(req.ClientNameLangMap, false); err != nil {
			return err
		}
	}
	if err := validateRpID(req.RpID); err != nil {
		return err
	}
	if err := validateLogoURI(req.LogoURI); err != nil {
		return err
	}
	if len(req.RedirectURIs) == 0 {
		return validationErr("invalid_redirect_uri")
	}
	if err := validateRedirectURIs(req.RedirectURIs, 1, 0); err != nil {
		return err
	}
	if len(req.Claims) == 0 {
		return validationErr("invalid_claim")
	}
	if err := validateClaims(req.Claims, 0, 0); err != nil {
		return err
	}
	if len(req.AcrValues) == 0 {
		return validationErr("invalid_acr")
	}
	if err := validateACRs(req.AcrValues, allowedACRAll, 0, 0); err != nil {
		return err
	}
	if err := validateJWK(req.PublicKey); err != nil {
		return err
	}
	if len(req.GrantTypes) == 0 {
		return validationErr("invalid_grant_type")
	}
	if err := validateGrantTypes(req.GrantTypes, 0, 0); err != nil {
		return err
	}
	if len(req.AuthMethods) == 0 {
		return validationErr("invalid_client_auth")
	}
	if err := validateAuthMethods(req.AuthMethods, 0, 0); err != nil {
		return err
	}
	if profile == ProfileClient && len(req.AdditionalConfig) > 0 {
		if err := validateAdditionalConfig(req.AdditionalConfig, len(req.EncPublicKey) > 0); err != nil {
			return err
		}
	}
	if len(req.EncPublicKey) > 0 {
		if err := validateEncJWK(req.EncPublicKey, supportedEncAlgs); err != nil {
			return err
		}
	}
	return nil
}

func validateUpdateProfileConstraints(profile Profile, req UpdateClientRequest) error {
	if profile == ProfileOIDC {
		if req.ClientNameLangMap != nil {
			return validationErr("invalid_input")
		}
		if len(req.AdditionalConfig) > 0 {
			return validationErr("invalid_input")
		}
	} else {
		if req.ClientNameLangMap == nil {
			return validationErr("invalid_input")
		}
		if profile == ProfileOAuth && len(req.AdditionalConfig) > 0 {
			return validationErr("invalid_input")
		}
	}
	return nil
}

// ValidateUpdate validates a full update request for the given API profile.
// hasEncPublicKey reports whether the client already has (and, since PUT
// cannot change it, will keep) an encPublicKey — required when
// additionalConfig requests a JWE response type.
func ValidateUpdate(profile Profile, req UpdateClientRequest, hasEncPublicKey bool) error {
	if err := validateUpdateProfileConstraints(profile, req); err != nil {
		return err
	}

	if err := validateClientName(req.ClientName); err != nil {
		return err
	}
	if profile != ProfileOIDC {
		if err := validateClientNameLangMap(req.ClientNameLangMap, false); err != nil {
			return err
		}
	}
	if _, err := normalizeStatus(req.Status); err != nil {
		return err
	}
	if err := validateLogoURI(req.LogoURI); err != nil {
		return err
	}
	if len(req.RedirectURIs) == 0 {
		return validationErr("invalid_redirect_uri")
	}
	if err := validateRedirectURIs(req.RedirectURIs, 1, 0); err != nil {
		return err
	}
	if len(req.Claims) == 0 {
		return validationErr("invalid_claim")
	}
	if err := validateClaims(req.Claims, 1, 0); err != nil {
		return err
	}
	acrSet := allowedACRAll
	if profile == ProfileOIDC {
		acrSet = allowedACROIDCPut
	}
	if len(req.AcrValues) == 0 {
		return validationErr("invalid_acr")
	}
	if err := validateACRs(req.AcrValues, acrSet, 1, 0); err != nil {
		return err
	}
	if len(req.GrantTypes) == 0 {
		return validationErr("invalid_grant_type")
	}
	if err := validateGrantTypes(req.GrantTypes, 1, 0); err != nil {
		return err
	}
	if len(req.AuthMethods) == 0 {
		return validationErr("invalid_client_auth")
	}
	if err := validateAuthMethods(req.AuthMethods, 1, 0); err != nil {
		return err
	}
	if profile == ProfileClient && len(req.AdditionalConfig) > 0 {
		if err := validateAdditionalConfig(req.AdditionalConfig, hasEncPublicKey); err != nil {
			return err
		}
	}
	return nil
}

// ValidatePatch validates supplied fields and their dependencies on the
// existing (locked) client row. It returns a copy normalized for persistence:
// status upper-cased, claims de-duplicated and additionalConfig merged onto the
// stored configuration. Omitted fields are not revalidated, except that stored
// configuration is checked when the patch clears the key without touching it.
func ValidatePatch(req PatchClientRequest, fields PatchFields, existing db.ClientDetail, supportedEncAlgs []string) (PatchClientRequest, error) {
	hasEncPublicKey := existing.EncPublicKey.Valid
	if fields.ClientName {
		if err := validateClientName(req.ClientName); err != nil {
			return PatchClientRequest{}, err
		}
	}
	if fields.ClientNameLangMap {
		if err := validateClientNameLangMap(req.ClientNameLangMap, true); err != nil {
			return PatchClientRequest{}, err
		}
	}
	if fields.Status {
		status, err := normalizeStatus(req.Status)
		if err != nil {
			return PatchClientRequest{}, err
		}
		req.Status = status
	}
	if fields.LogoURI {
		if err := validateLogoURI(req.LogoURI); err != nil {
			return PatchClientRequest{}, err
		}
	}
	if fields.RedirectURIs {
		if err := validateRedirectURIs(req.RedirectURIs, 1, 5); err != nil {
			return PatchClientRequest{}, err
		}
	}
	if fields.Claims {
		if err := validateClaims(req.Claims, 1, 30); err != nil {
			return PatchClientRequest{}, err
		}
		req.Claims = uniqueStrings(req.Claims)
	}
	if fields.AcrValues {
		if err := validateACRs(req.AcrValues, allowedACRAll, 1, 30); err != nil {
			return PatchClientRequest{}, err
		}
	}
	if fields.GrantTypes {
		if err := validateGrantTypes(req.GrantTypes, 1, 3); err != nil {
			return PatchClientRequest{}, err
		}
	}
	if fields.AuthMethods {
		if err := validateAuthMethods(req.AuthMethods, 1, 3); err != nil {
			return PatchClientRequest{}, err
		}
	}
	if fields.EncPublicKey {
		if req.EncPublicKey.IsNull {
			hasEncPublicKey = false
		} else {
			if err := validateEncJWK(req.EncPublicKey.Value, supportedEncAlgs); err != nil {
				return PatchClientRequest{}, err
			}
			hasEncPublicKey = true
		}
	}
	if fields.AdditionalConfig {
		merged, err := mergeAdditionalConfig(existing.AdditionalConfig, req.AdditionalConfig)
		if err != nil {
			return PatchClientRequest{}, err
		}
		if len(merged) > 0 {
			if err := validatePatchedAdditionalConfig(merged, hasEncPublicKey); err != nil {
				return PatchClientRequest{}, err
			}
		}
		req.AdditionalConfig = merged
	} else if fields.EncPublicKey && req.EncPublicKey.IsNull && existing.AdditionalConfig.Valid && existing.AdditionalConfig.String != "" {
		if err := validatePatchedAdditionalConfig(json.RawMessage(existing.AdditionalConfig.String), false); err != nil {
			return PatchClientRequest{}, err
		}
	}
	return req, nil
}

// mergeAdditionalConfig applies a PATCH additionalConfig onto the stored one.
// Only the supplied top-level properties change: a value replaces the stored
// one as a unit (nested objects and arrays are not merged), including a null
// value, which is stored as a JSON null. A null patch clears the whole
// configuration, returned as nil. The stored value is always decoded first so
// malformed data cannot be silently overwritten, including by a clear. Unknown
// properties are rejected even when null.
func mergeAdditionalConfig(stored sql.NullString, patch json.RawMessage) (json.RawMessage, error) {
	merged := map[string]json.RawMessage{}
	if stored.Valid {
		if err := json.Unmarshal([]byte(stored.String), &merged); err != nil {
			return nil, fmt.Errorf("unmarshal stored additional config: %w", err)
		}
		if merged == nil {
			merged = map[string]json.RawMessage{}
		}
	}

	trimmedPatch := bytes.TrimSpace(patch)
	if len(trimmedPatch) == 0 {
		return nil, validationErr("invalid_additional_config")
	}
	if bytes.Equal(trimmedPatch, []byte("null")) {
		return nil, nil
	}
	var changes map[string]json.RawMessage
	if err := json.Unmarshal(patch, &changes); err != nil {
		return nil, validationErr("invalid_additional_config")
	}
	for key := range changes {
		if _, ok := allowedAdditionalConfigKeys[key]; !ok {
			return nil, validationErr("invalid_additional_config")
		}
	}
	for key, value := range changes {
		merged[key] = value
	}
	out, err := json.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("marshal additional config: %w", err)
	}
	return out, nil
}

// validatePatchedAdditionalConfig validates configuration that may hold null
// properties set through PATCH. A null property counts as unset, matching how
// the runtime reads the configuration; unknown properties are still rejected.
func validatePatchedAdditionalConfig(raw json.RawMessage, hasEncPublicKey bool) error {
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return validationErr("invalid_additional_config")
	}
	for key, value := range cfg {
		if _, ok := allowedAdditionalConfigKeys[key]; !ok {
			return validationErr("invalid_additional_config")
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			delete(cfg, key)
		}
	}
	set, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal additional config: %w", err)
	}
	return validateAdditionalConfig(set, hasEncPublicKey)
}

func validateClientID(id string) error {
	if id == "" || len(id) > 50 {
		return validationErr("invalid_client_id")
	}
	return nil
}

func validateClientName(name string) error {
	if name == "" || len(name) > 256 {
		return validationErr("invalid_client_name")
	}
	return nil
}

func validateRpID(rpID string) error {
	if rpID == "" || len(rpID) > 50 {
		return validationErr("invalid_rp_id")
	}
	return nil
}

func validateLogoURI(uri string) error {
	if !isValidLogoURI(uri) {
		return validationErr("invalid_uri")
	}
	return nil
}

// isValidLogoURI reports whether uri is usable as a logo image URL. The value
// is served to the login UI as application.logoUrl, so only http/https with a
// host are allowed; javascript:, data: and all other schemes are rejected.
func isValidLogoURI(uri string) bool {
	if uri == "" || len(uri) > 1024 {
		return false
	}
	u, err := url.Parse(uri)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Host != ""
	default:
		return false
	}
}

// isValidRedirectURI validates a redirect URI.
//
// It accepts standard HTTP(S) URIs as well as app native redirect URIs that
// use a custom scheme (e.g. "io.mosip.residentapp://oauth"), matching the
// relying party onboarding guidance at
// https://docs.esignet.io/esignet-authentication/develop/integration/relying-party/relying-party-onboarding#id-4.-define-callback-urls-redirect-uris
//
// Wildcards ("*" and "**") are permitted, but only as a standalone path
// segment: "*" matches exactly one path segment and "**" matches the
// remainder of the path. Wildcards are never permitted in the scheme or
// host, and can't be mixed with other characters within a segment, e.g.
// "http*", "https://*", "https://domain*" and "residentapp://*" are all
// rejected while "http://localhost:5000/*", "http://localhost:5000/**" and
// "my.phone.app://oauth/*" are accepted.
func isValidRedirectURI(uri string) bool {
	if uri == "" || len(uri) > 1024 {
		return false
	}
	// Reject control characters, whitespace and backslashes outright.
	if strings.ContainsAny(uri, " \t\r\n\\") {
		return false
	}
	u, err := url.Parse(uri)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	// Wildcards are only allowed within path segments, never in the scheme
	// or host/authority.
	if strings.Contains(u.Scheme, "*") || strings.Contains(u.Host, "*") {
		return false
	}
	for segment := range strings.SplitSeq(u.Path, "/") {
		if segment == "" || segment == "*" || segment == "**" {
			continue
		}
		if strings.Contains(segment, "*") {
			return false
		}
	}
	return true
}

func validateRedirectURIs(uris []string, minItems, maxItems int) error {
	if minItems > 0 && len(uris) < minItems {
		return validationErr("invalid_redirect_uri")
	}
	if maxItems > 0 && len(uris) > maxItems {
		return validationErr("invalid_redirect_uri")
	}
	if !hasUniqueStrings(uris) {
		return validationErr("invalid_redirect_uri")
	}
	for _, u := range uris {
		if !isValidRedirectURI(u) {
			return validationErr("invalid_redirect_uri")
		}
	}
	return nil
}

func hasUniqueStrings(items []string) bool {
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			return false
		}
		seen[item] = struct{}{}
	}
	return true
}

func containsAll(items []string, allowed map[string]struct{}) bool {
	for _, item := range items {
		if _, ok := allowed[item]; !ok {
			return false
		}
	}
	return true
}

func validateClaims(claims []string, minItems, maxItems int) error {
	if minItems > 0 && len(claims) < minItems {
		return validationErr("invalid_claim")
	}
	if maxItems > 0 && len(claims) > maxItems {
		return validationErr("invalid_claim")
	}
	if !containsAll(claims, allowedClaims) {
		return validationErr("invalid_claim")
	}
	return nil
}

func validateACRs(acrs []string, allowed map[string]struct{}, minItems, maxItems int) error {
	if minItems > 0 && len(acrs) < minItems {
		return validationErr("invalid_acr")
	}
	if maxItems > 0 && len(acrs) > maxItems {
		return validationErr("invalid_acr")
	}
	if !hasUniqueStrings(acrs) {
		return validationErr("invalid_acr")
	}
	if !containsAll(acrs, allowed) {
		return validationErr("invalid_acr")
	}
	return nil
}

func validateGrantTypes(grants []string, minItems, maxItems int) error {
	if minItems > 0 && len(grants) < minItems {
		return validationErr("invalid_grant_type")
	}
	if maxItems > 0 && len(grants) > maxItems {
		return validationErr("invalid_grant_type")
	}
	if !hasUniqueStrings(grants) {
		return validationErr("invalid_grant_type")
	}
	for _, g := range grants {
		if g != "authorization_code" {
			return validationErr("invalid_grant_type")
		}
	}
	return nil
}

func validateAuthMethods(methods []string, minItems, maxItems int) error {
	if minItems > 0 && len(methods) < minItems {
		return validationErr("invalid_client_auth")
	}
	if maxItems > 0 && len(methods) > maxItems {
		return validationErr("invalid_client_auth")
	}
	if !hasUniqueStrings(methods) {
		return validationErr("invalid_client_auth")
	}
	for _, m := range methods {
		if m != "private_key_jwt" {
			return validationErr("invalid_client_auth")
		}
	}
	return nil
}

func validateClientNameLangMap(langMap map[string]string, patchValueBounds bool) error {
	if langMap == nil {
		return validationErr("invalid_input")
	}
	for code, value := range langMap {
		if !isValidLanguageCode(code) {
			return validationErr("invalid_language_code")
		}
		if strings.TrimSpace(value) == "" {
			return validationErr("invalid_client_name_value")
		}
		if patchValueBounds && (len(value) < 1 || len(value) > 50) {
			return validationErr("invalid_client_name_value")
		}
	}
	return nil
}

func isValidLanguageCode(code string) bool {
	if len(code) != 3 || !isAlpha(code) {
		return false
	}
	_, err := language.Parse(code)
	return err == nil
}

func isAlpha(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

var allowedAdditionalConfigKeys = map[string]struct{}{
	"userinfo_response_type":                {},
	"id_token_response_type":                {},
	"consent_expire_in_mins":                {},
	"signup_banner_required":                {},
	"forgot_pwd_link_required":              {},
	"require_pushed_authorization_requests": {},
	"dpop_bound_access_tokens":              {},
	"require_pkce":                          {},
	"purpose":                               {},
	"allowed_authorization_scopes":          {},
}

func validateResponseTypeField(cfg map[string]json.RawMessage, key string, hasEncPublicKey bool) error {
	v, ok := cfg[key]
	if !ok {
		return nil
	}
	var rt string
	if err := json.Unmarshal(v, &rt); err != nil || (rt != "JWS" && rt != "JWE") {
		return validationErr("invalid_additional_config")
	}
	if rt == "JWE" && !hasEncPublicKey {
		return validationErr("invalid_additional_config")
	}
	return nil
}

func validateBoolConfigFields(cfg map[string]json.RawMessage) error {
	boolKeys := []string{"signup_banner_required", "forgot_pwd_link_required", "require_pushed_authorization_requests", "dpop_bound_access_tokens", "require_pkce"}
	for _, key := range boolKeys {
		if v, ok := cfg[key]; ok {
			var b bool
			if err := json.Unmarshal(v, &b); err != nil {
				return validationErr("invalid_additional_config")
			}
		}
	}
	return nil
}

// validateAdditionalConfig validates the additionalConfig JSON object.
// hasEncPublicKey must be true if the client has (or will have, once this
// request is applied) an encPublicKey; a JWE response type otherwise leaves
// the client permanently unable to complete userinfo/id_token decryption, so
// it is rejected here rather than accepted and left broken.
func validateAdditionalConfig(raw json.RawMessage, hasEncPublicKey bool) error {
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return validationErr("invalid_additional_config")
	}
	for key := range cfg {
		if _, ok := allowedAdditionalConfigKeys[key]; !ok {
			return validationErr("invalid_additional_config")
		}
	}
	if err := validateResponseTypeField(cfg, "userinfo_response_type", hasEncPublicKey); err != nil {
		return err
	}
	if err := validateResponseTypeField(cfg, "id_token_response_type", hasEncPublicKey); err != nil {
		return err
	}
	if v, ok := cfg["consent_expire_in_mins"]; ok {
		var mins float64
		if err := json.Unmarshal(v, &mins); err != nil || mins < 10 {
			return validationErr("invalid_additional_config")
		}
	}
	if err := validateBoolConfigFields(cfg); err != nil {
		return err
	}
	if v, ok := cfg["purpose"]; ok {
		if err := validatePurpose(v); err != nil {
			return err
		}
	}
	if v, ok := cfg["allowed_authorization_scopes"]; ok {
		if err := validateAllowedAuthorizationScopes(v); err != nil {
			return err
		}
	}
	return nil
}

// validateAllowedAuthorizationScopes validates the allowed_authorization_scopes
// additional_config value: an array of unique, non-blank scope names.
func validateAllowedAuthorizationScopes(raw json.RawMessage) error {
	var scopes []string
	if err := json.Unmarshal(raw, &scopes); err != nil {
		return validationErr("invalid_additional_config")
	}
	if !hasUniqueStrings(scopes) {
		return validationErr("invalid_additional_config")
	}
	for _, s := range scopes {
		if strings.TrimSpace(s) == "" {
			return validationErr("invalid_additional_config")
		}
	}
	return nil
}

func validatePurpose(raw json.RawMessage) error {
	var purpose map[string]json.RawMessage
	if err := json.Unmarshal(raw, &purpose); err != nil {
		return validationErr("invalid_additional_config")
	}
	typeVal, ok := purpose["type"]
	if !ok {
		return validationErr("invalid_additional_config")
	}
	var ptype string
	if err := json.Unmarshal(typeVal, &ptype); err != nil || ptype == "" {
		return validationErr("invalid_additional_config")
	}
	for _, key := range []string{"title", "subTitle"} {
		if v, ok := purpose[key]; ok {
			var langMap map[string]string
			if err := json.Unmarshal(v, &langMap); err != nil {
				return validationErr("invalid_additional_config")
			}
			if _, ok := langMap["@none"]; !ok {
				return validationErr("invalid_additional_config")
			}
		}
	}
	return nil
}

// normalizeStatus validates a client status value case-insensitively and
// returns its canonical uppercase form ("ACTIVE"/"INACTIVE"), matching the
// representation stored in the database and returned in API responses.
func normalizeStatus(status string) (string, error) {
	switch strings.ToUpper(status) {
	case "ACTIVE":
		return "ACTIVE", nil
	case "INACTIVE":
		return "INACTIVE", nil
	default:
		return "", validationErr("invalid_input")
	}
}
