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

// ExecutorNameEsignetClearInputs clears this node's configured inputs from the engine
// context so a subsequent PROMPT node re-asks the user for them.
const ExecutorNameEsignetClearInputs = "eSignetClearInputsExecutor"

type clearInputsExecutor struct {
	baseExecutor
}

var _ providers.Executor = (*clearInputsExecutor)(nil)

// NewClearInputsExecutor creates an executor that removes its configured inputs
// (the node's executor.inputs) from UserInputs and RuntimeData.
func NewClearInputsExecutor() providers.Executor {
	return &clearInputsExecutor{}
}

func (e *clearInputsExecutor) GetName() string {
	return ExecutorNameEsignetClearInputs
}

func (e *clearInputsExecutor) GetType() providers.ExecutorType {
	return providers.ExecutorTypeUtility
}

// Execute deletes each of this node's configured inputs from UserInputs and RuntimeData, and
// resets the selected action. This forces a downstream PROMPT node to treat those inputs as
// unsatisfied and re-ask the user for them, and drops values saved by executors (such as the
// individual ID the last OTP was sent to). ForwardedData is not touched.
func (e *clearInputsExecutor) Execute(ctx *providers.NodeContext) (*providers.ExecutorResponse, error) {
	for _, input := range ctx.NodeInputs {
		delete(ctx.UserInputs, input.Identifier)
		delete(ctx.RuntimeData, input.Identifier)
		applog.GetLogger().Debug(ctx.Context, "cleared input from engine context",
			applog.String("identifier", input.Identifier))
	}
	// Reset the selected action so the target PROMPT node re-renders its inputs
	// instead of auto-advancing on a stale action.
	ctx.CurrentAction = ""

	return &providers.ExecutorResponse{Status: providers.ExecComplete}, nil
}
