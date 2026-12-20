/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */

package executors

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/thunder-id/thunderid/pkg/thunderidengine/common"
	"github.com/thunder-id/thunderid/pkg/thunderidengine/providers"

	"github.com/mosip/esignet/internal/engine/shared"
)

// fakeAuthnProvider is a hand-written stub of shared.ConsolidatedAuthnProvider used to drive
// otpExecutor without any real MOSIP/mock-identity-system dependency.
type fakeAuthnProvider struct {
	sendOTPResult   *shared.SendOTPResult
	sendOTPErr      *common.ServiceError
	lastIdentifiers map[string]interface{}
	lastMetadata    *providers.AuthnMetadata
}

func (f *fakeAuthnProvider) InitiateAuthentication(_ context.Context, _ string, _ any,
	_ *providers.AuthnMetadata) (any, *common.ServiceError) {
	return nil, nil
}

func (f *fakeAuthnProvider) Authenticate(_ context.Context, _, _ map[string]interface{},
	_ *providers.AuthnMetadata) (*providers.AuthnResult, *common.ServiceError) {
	return nil, nil
}

func (f *fakeAuthnProvider) GetEntityReference(_ context.Context, _ any) (*providers.EntityReference,
	*common.ServiceError) {
	return nil, nil
}

func (f *fakeAuthnProvider) GetAttributes(_ context.Context, _ any, _ *providers.RequestedAttributes,
	_ *providers.GetAttributesMetadata) (*providers.AttributesResponse, *common.ServiceError) {
	return nil, nil
}

func (f *fakeAuthnProvider) InitiateEnrollment(_ context.Context, _ string, _ any,
	_ *providers.AuthnMetadata) (any, *common.ServiceError) {
	return nil, nil
}

func (f *fakeAuthnProvider) Enroll(_ context.Context, _, _ map[string]interface{},
	_ *providers.AuthnMetadata) (*providers.AuthnResult, *common.ServiceError) {
	return nil, nil
}

func (f *fakeAuthnProvider) SendOTP(_ context.Context, identifiers map[string]interface{},
	metadata *providers.AuthnMetadata) (*shared.SendOTPResult, *common.ServiceError) {
	f.lastIdentifiers = identifiers
	f.lastMetadata = metadata
	return f.sendOTPResult, f.sendOTPErr
}

func (f *fakeAuthnProvider) GetSigningCertificates(_ context.Context) ([]shared.CertificateData, *common.ServiceError) {
	return nil, nil
}

func newOtpNodeContext(userInputs, runtimeData map[string]string) *providers.NodeContext {
	if runtimeData == nil {
		runtimeData = map[string]string{}
	}
	return &providers.NodeContext{
		Context:     context.Background(),
		UserInputs:  userInputs,
		RuntimeData: runtimeData,
	}
}

func (ts *OtpExecutorTestSuite) TestNameTypeAndPrerequisites() {
	t := ts.T()
	e := NewOtpExecutor(&fakeAuthnProvider{}, 3)

	if e.GetName() != ExecutorNameEsignetOTP {
		t.Errorf("GetName() = %q, want %q", e.GetName(), ExecutorNameEsignetOTP)
	}
	if e.GetType() != providers.ExecutorTypeAuthentication {
		t.Errorf("GetType() = %q, want %q", e.GetType(), providers.ExecutorTypeAuthentication)
	}
	prereqs := e.GetPrerequisites()
	if len(prereqs) != 1 || prereqs[0].Identifier != usernameAttr {
		t.Errorf("GetPrerequisites() = %v, want single %q input", prereqs, usernameAttr)
	}
}

func (ts *OtpExecutorTestSuite) TestGetRequiredInputs() {
	t := ts.T()
	e := NewOtpExecutor(&fakeAuthnProvider{}, 3)

	t.Run("with configured node inputs", func(t *testing.T) {
		ctx := &providers.NodeContext{NodeInputs: []providers.Input{{Identifier: "custom"}}}
		got := e.GetRequiredInputs(ctx)
		if len(got) != 1 || got[0].Identifier != "custom" {
			t.Errorf("GetRequiredInputs() = %v, want configured node inputs", got)
		}
	})

	t.Run("without configured node inputs falls back to defaults", func(t *testing.T) {
		ctx := &providers.NodeContext{}
		got := e.GetRequiredInputs(ctx)
		if got != nil {
			t.Errorf("GetRequiredInputs() = %v, want nil default", got)
		}
	})
}

func (ts *OtpExecutorTestSuite) TestValidatePrerequisites() {
	t := ts.T()
	e := NewOtpExecutor(&fakeAuthnProvider{}, 3)

	t.Run("username in user inputs", func(t *testing.T) {
		ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, nil)
		if !e.ValidatePrerequisites(ctx, &providers.ExecutorResponse{}, nil) {
			t.Error("expected ValidatePrerequisites to be true")
		}
	})

	t.Run("username missing", func(t *testing.T) {
		ctx := newOtpNodeContext(map[string]string{}, nil)
		if e.ValidatePrerequisites(ctx, &providers.ExecutorResponse{}, nil) {
			t.Error("expected ValidatePrerequisites to be false")
		}
	})
}

func (ts *OtpExecutorTestSuite) TestExecuteMissingUsernameRequestsInput() {
	t := ts.T()
	e := NewOtpExecutor(&fakeAuthnProvider{}, 3)
	ctx := newOtpNodeContext(map[string]string{}, nil)

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecUserInputRequired {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecUserInputRequired)
	}
	if len(resp.Inputs) != 1 || resp.Inputs[0].Identifier != usernameAttr {
		t.Errorf("Inputs = %v, want single %q input", resp.Inputs, usernameAttr)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteSuccessViaUserInputs() {
	t := ts.T()
	provider := &fakeAuthnProvider{
		sendOTPResult: &shared.SendOTPResult{
			TransactionID: "txn-1",
			MaskedEmail:   "j***@example.com",
			MaskedMobile:  "9***789",
		},
	}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecComplete {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecComplete)
	}
	if resp.ForwardedData[maskedEmail] != provider.sendOTPResult.MaskedEmail {
		t.Errorf("ForwardedData[maskedEmail] = %v, want %v", resp.ForwardedData[maskedEmail], provider.sendOTPResult.MaskedEmail)
	}
	if resp.ForwardedData[maskedMobile] != provider.sendOTPResult.MaskedMobile {
		t.Errorf("ForwardedData[maskedMobile] = %v, want %v", resp.ForwardedData[maskedMobile], provider.sendOTPResult.MaskedMobile)
	}
	if provider.lastIdentifiers[usernameAttr] != "user1" {
		t.Errorf("SendOTP identifiers[username] = %v, want user1", provider.lastIdentifiers[usernameAttr])
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteSuccessSetsTimingAndAttemptsAdditionalData() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-3"}}
	e := NewOtpExecutor(provider, 5)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{otpAttemptCountKey: "1"})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	want := map[string]string{
		additionalKeyTimeLeft:        "300",
		additionalKeyOTPValidityMins: "5",
		additionalKeyAttemptsLeft:    "1", // default max 3, 2 used
		additionalKeyTotalAttempts:   "3",
	}
	for k, v := range want {
		if resp.AdditionalData[k] != v {
			t.Errorf("AdditionalData[%q] = %q, want %q", k, resp.AdditionalData[k], v)
		}
	}
	if ctx.RuntimeData[otpLastSentAtKey] == "" {
		t.Errorf("RuntimeData[%q] not set", otpLastSentAtKey)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteClientErrorSetsAttemptsLeft() {
	t := ts.T()
	e := NewOtpExecutor(&fakeAuthnProvider{sendOTPErr: shared.SendOTPFailedError}, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "bad"}, map[string]string{})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := resp.AdditionalData[additionalKeyAttemptsLeft]; got != "2" {
		t.Errorf("AdditionalData[attemptsLeft] = %q, want 2", got)
	}
	if got := resp.AdditionalData[additionalKeyTotalAttempts]; got != "3" {
		t.Errorf("AdditionalData[totalAttempts] = %q, want 3", got)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteReportsConfiguredTotalAttempts() {
	t := ts.T()
	for _, used := range []string{"0", "1", "5"} {
		t.Run("used_"+used, func(t *testing.T) {
			provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{}}
			e := NewOtpExecutor(provider, 1)
			ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"},
				map[string]string{otpAttemptCountKey: used})
			ctx.NodeProperties = map[string]interface{}{propertyKeyMaxAttempts: "5"}

			resp, err := e.Execute(ctx)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if got := resp.AdditionalData[additionalKeyTotalAttempts]; got != "5" {
				t.Errorf("AdditionalData[totalAttempts] = %q, want 5", got)
			}
			count, _ := strconv.Atoi(used)
			remaining := attemptsLeft(5, count+1)
			if got := resp.AdditionalData[additionalKeyAttemptsLeft]; got != strconv.Itoa(remaining) {
				t.Errorf("AdditionalData[attemptsLeft] = %q, want %d", got, remaining)
			}
		})
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteResendTooEarlyIsRejected() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-4"}}
	e := NewOtpExecutor(provider, 3)
	sentAt := time.Now().Add(-60 * time.Second).Unix()
	ctx := newOtpNodeContext(map[string]string{}, map[string]string{
		otpUsernameKey:     "user1",
		otpAttemptCountKey: "1",
		otpLastSentAtKey:   strconv.FormatInt(sentAt, 10),
	})
	ctx.CurrentAction = actionResendOTP

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecUserInputRequired {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecUserInputRequired)
	}
	if resp.Error != shared.OTPResendTooEarlyError {
		t.Errorf("Error = %v, want OTPResendTooEarlyError", resp.Error)
	}
	if provider.lastIdentifiers != nil {
		t.Error("SendOTP must not be called")
	}
	if ctx.RuntimeData[otpAttemptCountKey] != "1" {
		t.Errorf("attempt count = %q, want unchanged 1", ctx.RuntimeData[otpAttemptCountKey])
	}
	left, _ := strconv.Atoi(resp.AdditionalData[additionalKeyTimeLeft])
	if left < 115 || left > 120 {
		t.Errorf("AdditionalData[timeLeft] = %d, want ~120", left)
	}
	if resp.AdditionalData[additionalKeyAttemptsLeft] != "2" {
		t.Errorf("AdditionalData[attemptsLeft] = %q, want 2", resp.AdditionalData[additionalKeyAttemptsLeft])
	}
	if got := resp.AdditionalData[additionalKeyTotalAttempts]; got != "3" {
		t.Errorf("AdditionalData[totalAttempts] = %q, want 3", got)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteResendAfterOTPExpiredIsAllowed() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-5"}}
	e := NewOtpExecutor(provider, 3)
	sentAt := time.Now().Add(-4 * time.Minute).Unix()
	ctx := newOtpNodeContext(map[string]string{}, map[string]string{
		otpUsernameKey:     "user1",
		otpAttemptCountKey: "1",
		otpLastSentAtKey:   strconv.FormatInt(sentAt, 10),
	})
	ctx.CurrentAction = actionResendOTP

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecComplete {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecComplete)
	}
	if ctx.RuntimeData[otpAttemptCountKey] != "2" {
		t.Errorf("attempt count = %q, want 2", ctx.RuntimeData[otpAttemptCountKey])
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteNonResendActionWithinOTPValidityIsRejected() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-6"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{
		otpAttemptCountKey: "1",
		otpLastSentAtKey:   strconv.FormatInt(time.Now().Unix(), 10),
	})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecUserInputRequired {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecUserInputRequired)
	}
	if resp.Error != shared.OTPResendTooEarlyError {
		t.Errorf("Error = %v, want OTPResendTooEarlyError", resp.Error)
	}
	if provider.lastIdentifiers != nil {
		t.Error("SendOTP must not be called")
	}
	if ctx.RuntimeData[otpAttemptCountKey] != "1" {
		t.Errorf("attempt count = %q, want unchanged 1", ctx.RuntimeData[otpAttemptCountKey])
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteMaxAttemptsTakesPrecedenceOverTooEarly() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-7"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{
		otpAttemptCountKey: "3",
		otpLastSentAtKey:   strconv.FormatInt(time.Now().Unix(), 10),
	})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecFailure {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecFailure)
	}
	if resp.Error != shared.MaxOTPAttemptsReachedError {
		t.Errorf("Error = %v, want MaxOTPAttemptsReachedError", resp.Error)
	}
	if provider.lastIdentifiers != nil {
		t.Error("SendOTP must not be called")
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteInvalidLastSentAtIsTreatedAsNoOTPSent() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-8"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{
		otpLastSentAtKey: "not-a-number",
	})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecComplete {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecComplete)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteJustAfterOTPExpiryIsAllowed() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-9"}}
	e := NewOtpExecutor(provider, 3)
	sentAt := time.Now().Add(-3*time.Minute - 2*time.Second).Unix()
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{
		otpAttemptCountKey: "1",
		otpLastSentAtKey:   strconv.FormatInt(sentAt, 10),
	})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecComplete {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecComplete)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteClientErrorWithinOTPValidityDoesNotCountAttempt() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPErr: shared.SendOTPFailedError}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{
		otpAttemptCountKey: "1",
		otpLastSentAtKey:   strconv.FormatInt(time.Now().Unix(), 10),
	})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Error != shared.OTPResendTooEarlyError {
		t.Errorf("Error = %v, want OTPResendTooEarlyError", resp.Error)
	}
	if provider.lastIdentifiers != nil {
		t.Error("SendOTP must not be called")
	}
	if ctx.RuntimeData[otpAttemptCountKey] != "1" {
		t.Errorf("attempt count = %q, want unchanged 1", ctx.RuntimeData[otpAttemptCountKey])
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteSuccessViaRuntimeData() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-2"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{}, map[string]string{otpUsernameKey: "user2"})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecComplete {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecComplete)
	}
	if provider.lastIdentifiers[usernameAttr] != "user2" {
		t.Errorf("SendOTP identifiers[username] = %v, want user2", provider.lastIdentifiers[usernameAttr])
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteIgnoresUsernameInRuntimeData() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-2"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{}, map[string]string{usernameAttr: "user2"})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecUserInputRequired {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecUserInputRequired)
	}
	if provider.lastIdentifiers != nil {
		t.Errorf("SendOTP called with %v, want no call", provider.lastIdentifiers)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteSuccessSavesUsername() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-4"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{})

	if _, err := e.Execute(ctx); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := ctx.RuntimeData[otpUsernameKey]; got != "user1" {
		t.Errorf("RuntimeData[%q] = %q, want user1", otpUsernameKey, got)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteSuccessReplacesSavedUsername() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-5"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user2"},
		map[string]string{otpUsernameKey: "user1"})

	if _, err := e.Execute(ctx); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if provider.lastIdentifiers[usernameAttr] != "user2" {
		t.Errorf("SendOTP identifiers[username] = %v, want user2", provider.lastIdentifiers[usernameAttr])
	}
	if got := ctx.RuntimeData[otpUsernameKey]; got != "user2" {
		t.Errorf("RuntimeData[%q] = %q, want user2", otpUsernameKey, got)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteFailedSendDoesNotSaveUsername() {
	t := ts.T()
	cases := map[string]*common.ServiceError{
		"client error": shared.SendOTPFailedError,
		"server error": {Code: "internal_error", Type: common.ServerErrorType},
	}
	for name, sendErr := range cases {
		t.Run(name, func(t *testing.T) {
			e := NewOtpExecutor(&fakeAuthnProvider{sendOTPErr: sendErr}, 3)
			ctx := newOtpNodeContext(map[string]string{usernameAttr: "bad"}, map[string]string{})

			_, _ = e.Execute(ctx)
			if got, ok := ctx.RuntimeData[otpUsernameKey]; ok {
				t.Errorf("RuntimeData[%q] = %q, want unset", otpUsernameKey, got)
			}
		})
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteClientErrorReturnsUserInputRequiredStatus() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPErr: shared.SendOTPFailedError}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v, want nil (client error surfaces via response)", err)
	}
	// ExecUserInputRequired (not ExecFailure) keeps the flow session alive so the user can
	// correct the individual ID and retry, instead of terminating with flowStatus: ERROR.
	if resp.Status != providers.ExecUserInputRequired {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecUserInputRequired)
	}
	if len(resp.Inputs) != 1 || resp.Inputs[0].Identifier != usernameAttr {
		t.Errorf("Inputs = %v, want [%s]", resp.Inputs, usernameAttr)
	}
	if resp.Error != shared.SendOTPFailedError {
		t.Errorf("Error = %v, want %v", resp.Error, shared.SendOTPFailedError)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteClientErrorIncrementsAttemptCount() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPErr: shared.SendOTPFailedError}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{})

	if _, err := e.Execute(ctx); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := ctx.RuntimeData[otpAttemptCountKey]; got != "1" {
		t.Errorf("RuntimeData[otpAttemptCountKey] = %q, want %q", got, "1")
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteServerErrorPropagatesAsGoError() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPErr: &common.ServiceError{Code: "internal_error", Type: common.ServerErrorType}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{})

	resp, err := e.Execute(ctx)
	if err == nil {
		t.Fatal("expected non-nil error for server-side failure")
	}
	if resp.Status == providers.ExecComplete {
		t.Errorf("Status = %q, want non-complete", resp.Status)
	}
}

func (ts *OtpExecutorTestSuite) TestGetMetaDeclaresMaxAttemptsProperty() {
	t := ts.T()
	e := NewOtpExecutor(&fakeAuthnProvider{}, 3)

	meta := e.GetMeta()
	if len(meta.SupportedProperties) != 1 || meta.SupportedProperties[0].Property != propertyKeyMaxAttempts {
		t.Errorf("GetMeta().SupportedProperties = %v, want single %q property", meta.SupportedProperties, propertyKeyMaxAttempts)
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteAttemptCountIncrementsOnSuccess() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-1"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"}, map[string]string{})

	if _, err := e.Execute(ctx); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := ctx.RuntimeData[otpAttemptCountKey]; got != "1" {
		t.Errorf("RuntimeData[otpAttemptCountKey] = %q, want %q", got, "1")
	}

	// Simulate the previous OTP having expired so the next send is allowed.
	ctx.RuntimeData[otpLastSentAtKey] = strconv.FormatInt(time.Now().Add(-4*time.Minute).Unix(), 10)
	if _, err := e.Execute(ctx); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got := ctx.RuntimeData[otpAttemptCountKey]; got != "2" {
		t.Errorf("RuntimeData[otpAttemptCountKey] = %q, want %q", got, "2")
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteBlocksAtDefaultMaxAttempts() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-1"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"},
		map[string]string{otpAttemptCountKey: "3"})

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecFailure {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecFailure)
	}
	if resp.Error != shared.MaxOTPAttemptsReachedError {
		t.Errorf("Error = %v, want %v", resp.Error, shared.MaxOTPAttemptsReachedError)
	}
	if provider.lastIdentifiers != nil {
		t.Errorf("SendOTP was called, want no call once max attempts reached")
	}
}

func (ts *OtpExecutorTestSuite) TestExecuteRespectsConfiguredMaxAttempts() {
	t := ts.T()
	provider := &fakeAuthnProvider{sendOTPResult: &shared.SendOTPResult{TransactionID: "txn-1"}}
	e := NewOtpExecutor(provider, 3)
	ctx := newOtpNodeContext(map[string]string{usernameAttr: "user1"},
		map[string]string{otpAttemptCountKey: "1"})
	ctx.NodeProperties = map[string]interface{}{propertyKeyMaxAttempts: "1"}

	resp, err := e.Execute(ctx)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if resp.Status != providers.ExecFailure {
		t.Errorf("Status = %q, want %q", resp.Status, providers.ExecFailure)
	}
	if provider.lastIdentifiers != nil {
		t.Errorf("SendOTP was called, want no call once configured max attempts reached")
	}
}

func (ts *OtpExecutorTestSuite) TestMaxOTPAttemptsFromContext() {
	t := ts.T()

	cases := []struct {
		name       string
		properties map[string]interface{}
		want       int
	}{
		{"absent falls back to default", nil, defaultMaxOTPAttempts},
		{"string value", map[string]interface{}{propertyKeyMaxAttempts: "5"}, 5},
		{"int value", map[string]interface{}{propertyKeyMaxAttempts: 5}, 5},
		{"float64 value", map[string]interface{}{propertyKeyMaxAttempts: float64(5)}, 5},
		{"invalid string falls back to default", map[string]interface{}{propertyKeyMaxAttempts: "not-a-number"}, defaultMaxOTPAttempts},
		{"zero falls back to default", map[string]interface{}{propertyKeyMaxAttempts: 0}, defaultMaxOTPAttempts},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := &providers.NodeContext{NodeProperties: c.properties}
			if got := maxOTPAttemptsFromContext(ctx); got != c.want {
				t.Errorf("maxOTPAttemptsFromContext() = %d, want %d", got, c.want)
			}
		})
	}
}

type OtpExecutorTestSuite struct {
	suite.Suite
}

func TestOtpExecutorTestSuite(t *testing.T) {
	suite.Run(t, new(OtpExecutorTestSuite))
}
