/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package executors

import (
	"context"
	"testing"

	"github.com/stretchr/testify/suite"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/engine/shared"
)

func (ts *AuthAttemptsExecutorTestSuite) TestMetadata() {
	exec := NewAuthAttemptsExecutor()
	ts.Equal(ExecutorNameEsignetAuthAttempts, exec.GetName())
	ts.Equal(providers.ExecutorTypeUtility, exec.GetType())

	meta := exec.GetMeta()
	ts.Require().NotNil(meta)
	ts.Len(meta.SupportedProperties, 2)
	ts.Equal(propertyKeyMaxAttempts, meta.SupportedProperties[0].Property)
	ts.Equal(propertyKeyCounterKey, meta.SupportedProperties[1].Property)
}

func (ts *AuthAttemptsExecutorTestSuite) TestExecuteAllowsUpToMaxThenFails() {
	exec := NewAuthAttemptsExecutor()
	ctx := &providers.NodeContext{
		Context:        context.Background(),
		RuntimeData:    map[string]string{},
		NodeProperties: map[string]interface{}{propertyKeyMaxAttempts: 2},
	}

	resp1, err := exec.Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp1.Status)
	ts.Equal("1", ctx.RuntimeData[defaultAuthAttemptCountKey])
	ts.Equal("1", resp1.AdditionalData[additionalKeyAttemptsLeft])
	ts.Equal("2", resp1.AdditionalData[additionalKeyTotalAttempts])

	resp2, err := exec.Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp2.Status)
	ts.Equal("2", ctx.RuntimeData[defaultAuthAttemptCountKey])
	ts.Equal("0", resp2.AdditionalData[additionalKeyAttemptsLeft])

	resp3, err := exec.Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecFailure, resp3.Status)
	ts.Equal(shared.MaxAuthAttemptsReachedError, resp3.Error)
	ts.Equal("0", resp3.AdditionalData[additionalKeyAttemptsLeft])
	ts.Equal("2", resp3.AdditionalData[additionalKeyTotalAttempts])
}

func (ts *AuthAttemptsExecutorTestSuite) TestExecuteIsolatesCustomCounterKeys() {
	exec := NewAuthAttemptsExecutor()
	runtimeData := map[string]string{"otpAuthAttemptCount": "3"}
	ctx := &providers.NodeContext{
		Context:     context.Background(),
		RuntimeData: runtimeData,
		NodeProperties: map[string]interface{}{
			propertyKeyCounterKey: "passwordAuthAttemptCount",
		},
	}

	resp, err := exec.Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp.Status)
	ts.Equal("1", runtimeData["passwordAuthAttemptCount"])
	ts.Equal("3", runtimeData["otpAuthAttemptCount"])
}

func (ts *AuthAttemptsExecutorTestSuite) TestExecuteHandlesNilRuntimeData() {
	exec := NewAuthAttemptsExecutor()
	ctx := &providers.NodeContext{
		Context: context.Background(),
	}

	resp, err := exec.Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp.Status)
	ts.Equal("1", ctx.RuntimeData[defaultAuthAttemptCountKey])
	ts.Equal("2", resp.AdditionalData[additionalKeyAttemptsLeft])
	ts.Equal("3", resp.AdditionalData[additionalKeyTotalAttempts])
}

func (ts *AuthAttemptsExecutorTestSuite) TestMaxAuthAttemptsFromContext() {
	cases := []struct {
		name  string
		props map[string]interface{}
		want  int
	}{
		{"absent uses default", nil, defaultMaxAuthAttempts},
		{"string value", map[string]interface{}{propertyKeyMaxAttempts: "4"}, 4},
		{"int value", map[string]interface{}{propertyKeyMaxAttempts: 5}, 5},
		{"float64 value", map[string]interface{}{propertyKeyMaxAttempts: float64(6)}, 6},
		{"invalid string uses default", map[string]interface{}{propertyKeyMaxAttempts: "bad"}, defaultMaxAuthAttempts},
		{"zero uses default", map[string]interface{}{propertyKeyMaxAttempts: 0}, defaultMaxAuthAttempts},
	}
	for _, tc := range cases {
		ts.Run(tc.name, func() {
			ctx := &providers.NodeContext{NodeProperties: tc.props}
			ts.Equal(tc.want, maxAuthAttemptsFromContext(ctx))
		})
	}
}

type AuthAttemptsExecutorTestSuite struct {
	suite.Suite
}

func TestAuthAttemptsExecutorTestSuite(t *testing.T) {
	suite.Run(t, new(AuthAttemptsExecutorTestSuite))
}
