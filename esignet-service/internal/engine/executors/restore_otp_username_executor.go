/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package executors

import (
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	applog "github.com/mosip/esignet/internal/log"
)

// ExecutorNameEsignetRestoreOtpUsername puts the individual ID the last OTP was sent to back into
// UserInputs before OTP verification.
const ExecutorNameEsignetRestoreOtpUsername = "eSignetRestoreOtpUsernameExecutor"

// restoreOtpUsernameExecutor runs between the OTP screen and CredentialsAuthExecutor. After a failed
// verification the engine deletes every input of the auth node, "username" included, and the OTP
// screen only asks for the OTP. Without this step the next submit reaches CredentialsAuthExecutor
// without an individual ID, which re-prompts silently and never verifies the OTP.
type restoreOtpUsernameExecutor struct {
	baseExecutor
}

var _ providers.Executor = (*restoreOtpUsernameExecutor)(nil)

// NewRestoreOtpUsernameExecutor creates an executor that copies the ID saved by the OTP executor
// into UserInputs["username"].
func NewRestoreOtpUsernameExecutor() providers.Executor {
	return &restoreOtpUsernameExecutor{}
}

func (e *restoreOtpUsernameExecutor) GetName() string {
	return ExecutorNameEsignetRestoreOtpUsername
}

func (e *restoreOtpUsernameExecutor) GetType() providers.ExecutorType {
	return providers.ExecutorTypeUtility
}

// Execute sets UserInputs["username"] to the ID the last OTP was sent to. It overwrites any value
// already there, so the OTP is always verified against the ID it was sent to. When no ID was
// saved it changes nothing and lets the auth node handle the missing input.
func (e *restoreOtpUsernameExecutor) Execute(ctx *providers.NodeContext) (*providers.ExecutorResponse, error) {
	username := ctx.RuntimeData[otpUsernameKey]
	if username == "" {
		applog.GetLogger().Warn(ctx.Context, "no saved individual ID to restore before OTP verification")
		return &providers.ExecutorResponse{Status: providers.ExecComplete}, nil
	}
	if ctx.UserInputs == nil {
		ctx.UserInputs = map[string]string{}
	}
	// The individual ID must not be logged.
	ctx.UserInputs[usernameAttr] = username
	return &providers.ExecutorResponse{Status: providers.ExecComplete}, nil
}
