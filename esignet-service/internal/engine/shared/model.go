/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package shared

// Credential types an extended CredentialsAuthExecutor pins through
// providers.AuthnMetadata.CredentialType. An authn provider that receives a non-empty
// type verifies only that factor and rejects the request if it is absent or unsupported.
const (
	// CredentialTypeOTP is a one-time password, read from the "otp" credential.
	CredentialTypeOTP = "otp"
	// CredentialTypePassword is a password, read from the "password" credential.
	CredentialTypePassword = "password"
	// CredentialTypeBiometric is an SBI biometric capture, read from the "biometric" credential.
	CredentialTypeBiometric = "biometric"
	// CredentialTypeKBI is knowledge-based identification. It has no single credential key:
	// the provider reads its configured KBI fields from the credentials.
	CredentialTypeKBI = "kbi"
)

// SendOTPResult represents the result of an generate and notify OTP attempt.
type SendOTPResult struct {
	TransactionID string
	MaskedEmail   string `json:"maskedEmail,omitempty"`
	MaskedMobile  string `json:"maskedMobile,omitempty"`
}

// CertificateData holds Certificates from ID systems
type CertificateData struct {
	KeyID       string
	Certificate string
}
