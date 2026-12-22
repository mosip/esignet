/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package executors

import (
	"github.com/mosip/esignet/internal/engine/shared"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"
)

// executorNameCredentialsAuth is the engine's extensible credentials executor.
const executorNameCredentialsAuth = "CredentialsAuthExecutor"

// Names of the CredentialsAuthExecutor instances the esignet flows reference, one per auth factor.
const (
	// ExecutorNameEsignetOTPAuth verifies an OTP.
	ExecutorNameEsignetOTPAuth = "eSignetOTPAuthExecutor"
	// ExecutorNameEsignetPasswordAuth verifies a password.
	ExecutorNameEsignetPasswordAuth = "eSignetPasswordAuthExecutor"
	// ExecutorNameEsignetBiometricAuth verifies an SBI biometric capture.
	ExecutorNameEsignetBiometricAuth = "eSignetBiometricAuthExecutor"
	// ExecutorNameEsignetKBIAuth verifies knowledge-based identification answers.
	ExecutorNameEsignetKBIAuth = "eSignetKBIAuthExecutor"
)

// ExtendedExecutors returns the CredentialsAuthExecutor instances registered with the engine.
// Each one pins a credential type, so its node authenticates only that factor whatever
// other credentials the flow inputs carry.
func ExtendedExecutors() []providers.ExtendedExecutor {
	return []providers.ExtendedExecutor{
		credentialsAuthInstance(ExecutorNameEsignetOTPAuth, shared.CredentialTypeOTP),
		credentialsAuthInstance(ExecutorNameEsignetPasswordAuth, shared.CredentialTypePassword),
		credentialsAuthInstance(ExecutorNameEsignetBiometricAuth, shared.CredentialTypeBiometric),
		credentialsAuthInstance(ExecutorNameEsignetKBIAuth, shared.CredentialTypeKBI),
	}
}

func credentialsAuthInstance(name, credentialType string) providers.ExtendedExecutor {
	return providers.ExtendedExecutor{
		Name:    name,
		Extends: executorNameCredentialsAuth,
		Config:  providers.ExecutorInstanceConfig{CredentialType: credentialType},
	}
}
