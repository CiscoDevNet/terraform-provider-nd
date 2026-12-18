// Copyright (c) 2026 Cisco Systems, Inc. and its affiliates
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// SPDX-License-Identifier: MPL-2.0

package deployment

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"terraform-provider-nd/internal/common/ndapi"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	attachmentPollInterval   = 5 * time.Second
	attachmentMaxSubmissions = 3
	// Retain the existing idle retry gate independently of the polling cadence.
	attachmentNoProgressPolls    = 6
	attachmentNoProgressInterval = 49 * time.Second
)

// ErrNotAdmitted distinguishes work that never started from a deployment
// group that was admitted and then failed.
var ErrNotAdmitted = errors.New("attachment deployment group was not admitted")

// attachmentWorkflowReservations serialize complete attachment-convergence
// workflows per fabric. Deploy locks must be acquired after the reservation.
var attachmentWorkflowReservations sync.Map // map[fabricName]chan struct{}

// AttachmentConvergenceMode distinguishes an ordinary deployment from
// mandatory cleanup. Cleanup may finish from the first terminal read.
// Ordinary deployment needs evidence that the selected intent was processed.
type AttachmentConvergenceMode uint8

const (
	AttachmentDeploy AttachmentConvergenceMode = iota
	AttachmentCleanup
)

// AttachmentSubmitOutcome records how far a deploy submission got.
type AttachmentSubmitOutcome uint8

const (
	AttachmentSubmitRejected AttachmentSubmitOutcome = iota
	AttachmentSubmitNotSent
	AttachmentSubmitAmbiguous
	AttachmentSubmitAccepted
)

// AttachmentPair identifies one selected attachment within a fabric and resource kind.
type AttachmentPair struct {
	Name     string
	SwitchID string
}

func (pair AttachmentPair) String() string { return pair.Name + "/" + pair.SwitchID }

// AttachmentObservation contains the fields used to decide whether to submit
// and to report a failure. IdentityVerified is required to resume a previously
// active retry without submitting again.
type AttachmentObservation struct {
	Attached         bool
	Status           string
	HasError         bool
	IdentityVerified bool
}

type AttachmentConvergenceRequest struct {
	Kind    string
	Mode    AttachmentConvergenceMode
	Pairs   []AttachmentPair
	Resume  map[AttachmentPair]bool
	Observe func(context.Context, []string, []string) (map[AttachmentPair]AttachmentObservation, error)
	Submit  func(context.Context, []string, []string) (AttachmentSubmitOutcome, error)
	// Preview refreshes the exact accepted deployment scope before readback.
	Preview func(context.Context, []string, []string) error
}

type AttachmentConvergenceResult struct {
	Attempts int
	Err      error
}

// WithAttachmentDeployLock reserves the workflow before acquiring the fabric
// write lock. The callback runs convergence and any required final observation
// under that guard. It must finish all guarded requests before returning.
func WithAttachmentDeployLock(ctx context.Context, fabricName string, run func(*ndapi.LockGuard, func(AttachmentConvergenceRequest) map[AttachmentPair]AttachmentConvergenceResult)) error {
	releaseReservation, err := acquireAttachmentWorkflowReservation(ctx, fabricName)
	if err != nil {
		return err
	}
	defer releaseReservation()

	waitStarted := time.Now()
	guard := ndapi.Acquire(fabricName, "", ndapi.LockDeploy)
	defer guard.Release()
	if err := ctx.Err(); err != nil {
		return err
	}
	tflog.Debug(ctx, "Acquired attachment workflow deploy lock", map[string]any{
		"fabric_name": fabricName,
		"wait":        time.Since(waitStarted).String(),
	})
	run(guard, func(request AttachmentConvergenceRequest) map[AttachmentPair]AttachmentConvergenceResult {
		return convergeAttachmentBatches(ctx, request)
	})
	return nil
}

func acquireAttachmentWorkflowReservation(ctx context.Context, fabricName string) (func(), error) {
	reservation := make(chan struct{}, 1)
	reservation <- struct{}{}
	actual, _ := attachmentWorkflowReservations.LoadOrStore(fabricName, reservation)
	available := actual.(chan struct{})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-available:
		if err := ctx.Err(); err != nil {
			available <- struct{}{}
			return nil, err
		}
		return func() { available <- struct{}{} }, nil
	}
}

type attachmentConvergenceState struct {
	observed        AttachmentObservation
	found           bool
	seen            bool
	active          bool
	unchangedChecks int
	baselineSince   time.Time
	accepted        bool
	deployedBefore  bool
	previewErr      error
	ambiguous       bool
	sawNonterminal  bool
	sawActivity     bool
	resumeActivity  bool
	admitted        bool
	resume          bool
	result          AttachmentConvergenceResult
}

// observe recognizes readback evidence only after a relevant submission or
// previously confirmed retry. An ordinary pre-submit deployed row may be stale.
func (state *attachmentConvergenceState) observe(now time.Time, row AttachmentObservation, found bool, mode AttachmentConvergenceMode, postDeploy bool) bool {
	active := found && (row.Status == "inProgress" || row.Status == "deploymentInProgress" || row.Status == "previewInProgress")
	if !state.seen || state.found != found || state.observed != row {
		state.unchangedChecks = 0
		if state.seen && state.active {
			state.baselineSince = now
		}
	} else if !postDeploy {
		state.unchangedChecks++
	}
	state.observed, state.found, state.seen, state.active = row, found, true, active
	state.sawActivity = state.sawActivity || active
	if mode == AttachmentCleanup {
		return !found || !row.Attached && row.Status == "notApplicable"
	}
	terminal := found && row.Attached && row.Status == "deployed"
	if state.ambiguous && !terminal {
		state.sawNonterminal = true
	}
	if state.resume && active && row.Attached && row.IdentityVerified {
		state.resumeActivity = true
	}
	// If the attachment already reported deployed before submission, let the
	// ordinary polling interval pass before using the same status as evidence.
	if postDeploy && state.deployedBefore {
		return false
	}
	return terminal && (state.accepted || state.ambiguous && state.sawNonterminal ||
		state.resumeActivity && row.IdentityVerified)
}

func (state *attachmentConvergenceState) ready(now time.Time, mode AttachmentConvergenceMode) bool {
	if !state.found || state.active || state.result.Attempts >= attachmentMaxSubmissions {
		return false
	}
	switch state.observed.Status {
	case "pending", "outOfSync", "failed":
	case "deployed":
		// Fresh desired work still requires a submission. For detach this
		// status can persist while ND reconciles the removed configuration.
	default:
		return false
	}
	if mode == AttachmentDeploy && !state.observed.Attached || mode == AttachmentCleanup && state.observed.Attached {
		return false
	}
	return state.idle(now)
}

func (state *attachmentConvergenceState) idle(now time.Time) bool {
	return state.baselineSince.IsZero() ||
		state.unchangedChecks >= attachmentNoProgressPolls && now.Sub(state.baselineSince) >= attachmentNoProgressInterval
}

func (state *attachmentConvergenceState) description() string {
	if !state.seen {
		return "unobserved"
	}
	if !state.found {
		return "absent"
	}
	detail := fmt.Sprintf("attach:%t,status:%s", state.observed.Attached, state.observed.Status)
	if state.observed.HasError {
		detail += ", controller error present"
	}
	return detail
}

type attachmentBatch struct {
	names    []string
	switches []string
}

// attachmentBatches inverts ready pairs into each switch's exact name list.
// Switches with identical names share one request. No request can contain a
// pair outside the selected ready set, even when the original scope is sparse.
func attachmentBatches(pairs []AttachmentPair) []attachmentBatch {
	bySwitch := make(map[string][]string)
	for _, pair := range pairs {
		bySwitch[pair.SwitchID] = append(bySwitch[pair.SwitchID], pair.Name)
	}
	byNames := make(map[string]int)
	var batches []attachmentBatch
	for _, switchID := range slices.Sorted(maps.Keys(bySwitch)) {
		names := bySwitch[switchID]
		slices.Sort(names)
		key := strings.Join(names, "\x00") // Names cannot contain a NUL.
		if index, exists := byNames[key]; exists {
			batches[index].switches = append(batches[index].switches, switchID)
		} else {
			byNames[key] = len(batches)
			batches = append(batches, attachmentBatch{names: names, switches: []string{switchID}})
		}
	}
	return batches
}

func convergeAttachmentBatches(ctx context.Context, request AttachmentConvergenceRequest) map[AttachmentPair]AttachmentConvergenceResult {
	states := make(map[AttachmentPair]*attachmentConvergenceState, len(request.Pairs))
	for _, pair := range request.Pairs {
		states[pair] = &attachmentConvergenceState{resume: request.Resume[pair]}
	}
	results := make(map[AttachmentPair]AttachmentConvergenceResult, len(states))
	if len(states) == 0 {
		return results
	}
	started := time.Now()
	statusBudget := max(60, len(states)*10)
	checks := 0
	defer func() {
		failed := 0
		for _, result := range results {
			if result.Err != nil {
				failed++
			}
		}
		tflog.Info(ctx, "Attachment deployment convergence completed", map[string]any{
			"kind": request.Kind, "checks": checks, "elapsed": time.Since(started).String(),
			"resolved": len(results) - failed, "failed": failed,
		})
	}()

	var finalErr, lastTransient error
	// Immediate readback is limited to accepted batches so another switch's
	// active attachments retain their ordinary polling interval.
	var postDeployScope map[AttachmentPair]*attachmentConvergenceState
	for checks < statusBudget && len(states) != 0 {
		if ctx.Err() != nil {
			break
		}
		observedStates := states
		postDeploy := len(postDeployScope) != 0
		if postDeploy {
			observedStates = postDeployScope
			postDeployScope = nil
		}
		names, switches := attachmentQueryScope(observedStates)
		observeStarted := time.Now()
		rows, err := request.Observe(ctx, names, switches)
		checks++
		tflog.Trace(ctx, "Observed attachment deployment workflow", map[string]any{
			"kind": request.Kind, "check": checks, "unresolved_count": len(states),
			"row_count": len(rows), "response_error": err != nil, "post_deploy": postDeploy,
			"elapsed": time.Since(observeStarted).String(),
		})
		if err != nil {
			if !RetryableAttachmentError(ctx, err) {
				finalErr = fmt.Errorf("attachment deployment polling failed: %w", err)
				break
			}
			// An incomplete read cannot authorize a new or repeated POST.
			lastTransient = AttachmentRequestError("attachment status query failed", err)
		} else if ctx.Err() == nil {
			now := time.Now()
			for pair, state := range observedStates {
				row, found := rows[pair]
				if state.observe(now, row, found, request.Mode, postDeploy) {
					results[pair] = state.result
					delete(states, pair)
				} else if state.active {
					state.admitted = true
				}
			}
			if !postDeploy && checks < statusBudget {
				var transient error
				postDeployScope, transient = dispatchAttachmentBatches(ctx, request, states, results, now)
				if transient != nil {
					lastTransient = transient
				}
				if len(postDeployScope) != 0 {
					continue
				}
			}
		}
		if len(states) == 0 || checks == statusBudget {
			break
		}
		if err := waitAttachmentPoll(ctx); err != nil {
			break
		}
	}
	if ctx.Err() != nil {
		finalErr = fmt.Errorf("attachment deployment was cancelled: %w", ctx.Err())
	}
	if finalErr == nil && len(states) != 0 {
		tflog.Warn(ctx, "Attachment deployment workflow exhausted its status checks", map[string]any{
			"kind": request.Kind, "checks": checks, "unresolved_count": len(states),
		})
		finalErr = fmt.Errorf("attachments did not converge within %d status checks", statusBudget)
		if lastTransient != nil {
			finalErr = fmt.Errorf("%w; last transient failure: %s", finalErr, lastTransient)
		}
	}
	for _, pair := range request.Pairs {
		state, unfinished := states[pair]
		if !unfinished {
			continue
		}
		cause := finalErr
		if !state.admitted {
			cause = fmt.Errorf("%w: %w", ErrNotAdmitted, cause)
		}
		if state.previewErr != nil {
			cause = fmt.Errorf("%w; last post-deploy preview failure: %s", cause, state.previewErr)
		}
		state.result.Err = attachmentConvergenceError(request.Kind, pair, state, cause)
		results[pair] = state.result
	}
	return results
}

func attachmentQueryScope(states map[AttachmentPair]*attachmentConvergenceState) (names, switches []string) {
	nameSet := make(map[string]struct{})
	switchSet := make(map[string]struct{})
	for pair := range states {
		nameSet[pair.Name] = struct{}{}
		switchSet[pair.SwitchID] = struct{}{}
	}
	return slices.Sorted(maps.Keys(nameSet)), slices.Sorted(maps.Keys(switchSet))
}

func dispatchAttachmentBatches(ctx context.Context, request AttachmentConvergenceRequest, states map[AttachmentPair]*attachmentConvergenceState, results map[AttachmentPair]AttachmentConvergenceResult, now time.Time) (map[AttachmentPair]*attachmentConvergenceState, error) {
	activeSwitches := make(map[string]bool)
	for pair, state := range states {
		if state.active || (state.accepted || state.ambiguous || state.sawActivity) && !state.idle(now) {
			// A successful or ambiguous POST can still be provisioning while
			// ND briefly reports the original staged status.
			activeSwitches[pair.SwitchID] = true
		}
	}
	ready := make([]AttachmentPair, 0, len(states))
	for pair, state := range states {
		if !activeSwitches[pair.SwitchID] && state.ready(now, request.Mode) {
			ready = append(ready, pair)
		}
	}
	var accepted map[AttachmentPair]*attachmentConvergenceState
	var transientErr error
	for _, batch := range attachmentBatches(ready) {
		if ctx.Err() != nil {
			break
		}
		attempt := 1
		for _, name := range batch.names {
			for _, switchID := range batch.switches {
				pair := AttachmentPair{Name: name, SwitchID: switchID}
				attempt = max(attempt, states[pair].result.Attempts+1)
			}
		}
		if attempt > 1 {
			tflog.Warn(ctx, "Resubmitting attachment deployment batch after unchanged observations", map[string]any{
				"kind": request.Kind, "attempt": attempt, "pair_count": len(batch.names) * len(batch.switches),
			})
		}
		submitStarted := time.Now()
		outcome, err := request.Submit(ctx, batch.names, batch.switches)
		completed := time.Now()
		if err != nil && outcome != AttachmentSubmitRejected {
			transientErr = err
		}
		tflog.Debug(ctx, "Submitted attachment deployment batch", map[string]any{
			"kind": request.Kind, "names": batch.names, "switch_ids": batch.switches, "outcome": outcome,
			"attempt": attempt, "elapsed": completed.Sub(submitStarted).String(),
		})
		var previewErr error
		if outcome == AttachmentSubmitAccepted && ctx.Err() == nil {
			previewErr = request.Preview(ctx, batch.names, batch.switches)
			if previewErr != nil {
				tflog.Warn(ctx, "Attachment deployment preview failed after deploy acceptance", map[string]any{
					"kind": request.Kind, "names": batch.names, "switch_ids": batch.switches, "error": previewErr.Error(),
				})
			}
		}
		for _, name := range batch.names {
			for _, switchID := range batch.switches {
				pair := AttachmentPair{Name: name, SwitchID: switchID}
				state := states[pair]
				if outcome != AttachmentSubmitNotSent || ctx.Err() == nil {
					state.admitted = true
				}
				state.result.Attempts++
				state.baselineSince = completed
				state.unchangedChecks = 0
				switch outcome {
				case AttachmentSubmitAccepted:
					state.accepted = true
					state.deployedBefore = state.observed.Attached && state.observed.Status == "deployed"
					if previewErr != nil {
						state.previewErr = previewErr
					}
					if accepted == nil {
						accepted = make(map[AttachmentPair]*attachmentConvergenceState)
					}
					accepted[pair] = state
				case AttachmentSubmitAmbiguous:
					// A first stale deployed observation cannot establish an
					// ambiguous submission. Require a nonterminal observation.
					state.ambiguous = true
					state.sawNonterminal = state.sawNonterminal || state.observed.Status != "deployed" || !state.observed.Attached
				case AttachmentSubmitRejected:
					state.result.Err = attachmentConvergenceError(request.Kind, pair, state, err)
					results[pair] = state.result
					delete(states, pair)
				}
			}
		}
	}
	return accepted, transientErr
}

// AttachmentRequestError preserves the operation and HTTP status while leaving
// controller bodies and transport request details out of diagnostics.
func AttachmentRequestError(operation string, err error) error {
	return &attachmentRequestError{operation: operation, err: err}
}

type attachmentRequestError struct {
	operation string
	err       error
}

func (err *attachmentRequestError) Error() string {
	return err.operation + ": " + safeConvergenceError(err.err)
}

func (err *attachmentRequestError) Unwrap() error { return err.err }

func safeConvergenceError(err error) string {
	var requestErr *ndapi.RequestError
	if errors.As(err, &requestErr) {
		return fmt.Sprintf("HTTP %d", requestErr.StatusCode)
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded.Error()
	}
	return "controller request failed"
}

func attachmentConvergenceError(kind string, pair AttachmentPair, state *attachmentConvergenceState, cause error) error {
	return fmt.Errorf("%s attachment %s (%s) after %d submission attempts: %w",
		kind, pair, state.description(), state.result.Attempts, cause)
}

func waitAttachmentPoll(ctx context.Context) error {
	timer := time.NewTimer(attachmentPollInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// RetryableAttachmentError classifies transient controller and transport
// failures consistently for VRF and Network attachment convergence.
func RetryableAttachmentError(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	var requestErr *ndapi.RequestError
	if errors.As(err, &requestErr) {
		switch requestErr.StatusCode {
		case http.StatusRequestTimeout, http.StatusConflict, http.StatusLocked, http.StatusTooEarly, http.StatusTooManyRequests:
			return true
		default:
			return requestErr.StatusCode >= http.StatusInternalServerError
		}
	}
	var networkErr net.Error
	return errors.As(err, &networkErr)
}
