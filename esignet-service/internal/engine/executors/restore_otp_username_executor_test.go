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
)

func (ts *RestoreOtpUsernameExecutorTestSuite) TestNameAndType() {
	e := NewRestoreOtpUsernameExecutor()
	ts.Equal(ExecutorNameEsignetRestoreOtpUsername, e.GetName())
	ts.Equal(providers.ExecutorTypeUtility, e.GetType())
	ts.Empty(e.GetPrerequisites())
	ts.True(e.HasRequiredInputs(&providers.NodeContext{}, &providers.ExecutorResponse{}))
}

func (ts *RestoreOtpUsernameExecutorTestSuite) TestExecuteRestoresMissingUsername() {
	// The state after a wrong OTP: the engine has deleted username and otp, and the next submit
	// carries only the new otp.
	ctx := &providers.NodeContext{
		Context:     context.Background(),
		UserInputs:  map[string]string{"otp": "111122"},
		RuntimeData: map[string]string{otpUsernameKey: "user1"},
	}

	resp, err := NewRestoreOtpUsernameExecutor().Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp.Status)
	ts.Equal("user1", ctx.UserInputs[usernameAttr])
	ts.Equal("111122", ctx.UserInputs["otp"])
	ts.Equal("user1", ctx.RuntimeData[otpUsernameKey], "saved ID must survive for later retries")
}

func (ts *RestoreOtpUsernameExecutorTestSuite) TestExecuteOverridesDifferentUsername() {
	ctx := &providers.NodeContext{
		Context:     context.Background(),
		UserInputs:  map[string]string{usernameAttr: "user2", "otp": "111122"},
		RuntimeData: map[string]string{otpUsernameKey: "user1"},
	}

	resp, err := NewRestoreOtpUsernameExecutor().Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp.Status)
	ts.Equal("user1", ctx.UserInputs[usernameAttr], "the OTP must be verified against the ID it was sent to")
}

func (ts *RestoreOtpUsernameExecutorTestSuite) TestExecuteCreatesUserInputsWhenNil() {
	ctx := &providers.NodeContext{
		Context:     context.Background(),
		RuntimeData: map[string]string{otpUsernameKey: "user1"},
	}

	resp, err := NewRestoreOtpUsernameExecutor().Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp.Status)
	ts.Equal("user1", ctx.UserInputs[usernameAttr])
}

func (ts *RestoreOtpUsernameExecutorTestSuite) TestExecuteWithoutSavedUsernameChangesNothing() {
	ctx := &providers.NodeContext{
		Context:     context.Background(),
		UserInputs:  map[string]string{usernameAttr: "user1", "otp": "111122"},
		RuntimeData: map[string]string{},
	}

	resp, err := NewRestoreOtpUsernameExecutor().Execute(ctx)
	ts.Require().NoError(err)
	ts.Equal(providers.ExecComplete, resp.Status)
	ts.Equal(map[string]string{usernameAttr: "user1", "otp": "111122"}, ctx.UserInputs)
}

type RestoreOtpUsernameExecutorTestSuite struct {
	suite.Suite
}

func TestRestoreOtpUsernameExecutorTestSuite(t *testing.T) {
	suite.Run(t, new(RestoreOtpUsernameExecutorTestSuite))
}
