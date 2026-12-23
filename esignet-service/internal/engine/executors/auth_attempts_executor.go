/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package executors

import (
	"strconv"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/engine/shared"
	applog "github.com/mosip/esignet/internal/log"
)

const (
	// ExecutorNameEsignetAuthAttempts enforces a per-flow-session cap on credential
	// verification attempts (OTP, password, PIN, KBI) and terminates the flow with
	// MaxAuthAttemptsReachedError once exhausted.
	ExecutorNameEsignetAuthAttempts = "eSignetAuthAttemptsExecutor"

	// propertyKeyCounterKey optionally overrides the RuntimeData key used to track
	// attempts for a node so multiple login-id tabs can share one counter while
	// distinct auth factors remain isolated.
	propertyKeyCounterKey = "counterKey"

	defaultAuthAttemptCountKey = "authAttemptCount"
	defaultMaxAuthAttempts     = 3
)

type authAttemptsExecutor struct {
	baseExecutor
}

var _ providers.Executor = (*authAttemptsExecutor)(nil)

// NewAuthAttemptsExecutor creates an executor that bounds repeated authentication
// verification attempts within a flow session.
func NewAuthAttemptsExecutor() providers.Executor {
	return &authAttemptsExecutor{}
}

func (e *authAttemptsExecutor) GetName() string {
	return ExecutorNameEsignetAuthAttempts
}

func (e *authAttemptsExecutor) GetType() providers.ExecutorType {
	return providers.ExecutorTypeUtility
}

func (e *authAttemptsExecutor) GetMeta() *providers.ExecutorMeta {
	return &providers.ExecutorMeta{
		SupportedProperties: []providers.ExecutorSupportedProperties{
			{Property: propertyKeyMaxAttempts},
			{Property: propertyKeyCounterKey},
		},
	}
}

// Execute checks and increments the flow-session attempt counter. When the counter
// has already reached maxAttempts, it returns ExecFailure with
// MaxAuthAttemptsReachedError so the engine ends the flow and the UI can present
// a Retry exit screen instead of looping forever.
func (e *authAttemptsExecutor) Execute(ctx *providers.NodeContext) (*providers.ExecutorResponse, error) {
	execResp := &providers.ExecutorResponse{}

	counterKey := authAttemptCounterKeyFromContext(ctx)
	maxAttempts := maxAuthAttemptsFromContext(ctx)
	attemptCount := authAttemptCountFromContext(ctx, counterKey)

	if attemptCount >= maxAttempts {
		applog.GetLogger().Warn(ctx.Context, "maximum authentication attempts reached",
			applog.String("counterKey", counterKey),
			applog.Int("maxAttempts", maxAttempts))
		execResp.Status = providers.ExecFailure
		execResp.Error = shared.MaxAuthAttemptsReachedError
		execResp.AdditionalData = map[string]string{
			additionalKeyAttemptsLeft:  "0",
			additionalKeyTotalAttempts: strconv.Itoa(maxAttempts),
		}
		return execResp, nil
	}

	if ctx.RuntimeData == nil {
		ctx.RuntimeData = map[string]string{}
	}
	nextCount := attemptCount + 1
	ctx.RuntimeData[counterKey] = strconv.Itoa(nextCount)
	execResp.AdditionalData = map[string]string{
		additionalKeyAttemptsLeft:  strconv.Itoa(attemptsLeft(maxAttempts, nextCount)),
		additionalKeyTotalAttempts: strconv.Itoa(maxAttempts),
	}
	execResp.Status = providers.ExecComplete
	return execResp, nil
}

func authAttemptCounterKeyFromContext(ctx *providers.NodeContext) string {
	if raw, ok := ctx.NodeProperties[propertyKeyCounterKey].(string); ok && raw != "" {
		return raw
	}
	return defaultAuthAttemptCountKey
}

func authAttemptCountFromContext(ctx *providers.NodeContext, key string) int {
	if ctx.RuntimeData == nil {
		return 0
	}
	count, err := strconv.Atoi(ctx.RuntimeData[key])
	if err != nil || count < 0 {
		return 0
	}
	return count
}

func maxAuthAttemptsFromContext(ctx *providers.NodeContext) int {
	switch v := ctx.NodeProperties[propertyKeyMaxAttempts].(type) {
	case string:
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if n := int(v); n > 0 {
			return n
		}
	}
	return defaultMaxAuthAttempts
}
