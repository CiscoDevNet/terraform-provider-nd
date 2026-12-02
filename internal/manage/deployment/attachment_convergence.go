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
	"net"
	"net/http"
	"sync"
	"time"

	"terraform-provider-nd/internal/common/ndapi"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	attachmentPollInterval       = 7 * time.Second
	attachmentConvergenceTimeout = 2 * time.Minute
	attachmentMaxSubmissions     = 3
	// Six unchanged observations after the first post-submit observation make
	// the retry gate 49 seconds at the fixed seven-second cadence. This avoids
	// resubmitting an ordinary controller deployment that is still progressing.
	attachmentNoProgressPolls    = 6
	attachmentNoProgressInterval = 49 * time.Second
)

// ErrNotAdmitted distinguishes work that never started from a deployment
// group that was admitted and then failed.
var ErrNotAdmitted = errors.New("attachment deployment group was not admitted")

// attachmentWorkflowReservations serialize complete attachment-convergence
// workflows per fabric. Deploy locks must be acquired after the reservation.
var attachmentWorkflowReservations sync.Map // map[fabricName]chan struct{}

// AttachmentConvergenceNeedsRetry reports every incomplete scope, including a
// scope cancelled before admission. Callers use it to persist deploy=false so
// a later apply cannot mistake unattempted work for a successful deployment.
func AttachmentConvergenceNeedsRetry(err error) bool {
	return err != nil
}

// AttachmentConvergenceFailed excludes work that never crossed admission.
// Mutation progress can therefore distinguish a failed scope from one that was
// not attempted even though both scopes remain retryable.
func AttachmentConvergenceFailed(err error) bool {
	return err != nil && !errors.Is(err, ErrNotAdmitted)
}

// AttachmentConvergenceMode distinguishes an ordinary deployment from
// mandatory cleanup. Cleanup may finish from an immediately terminal read;
// deployment requires evidence from a submission made by this operation.
type AttachmentConvergenceMode uint8

const (
	AttachmentDeploy AttachmentConvergenceMode = iota
	AttachmentCleanup
)

// AttachmentSubmitOutcome records how far a preview/deploy submission got.
type AttachmentSubmitOutcome uint8

const (
	AttachmentSubmitRejected AttachmentSubmitOutcome = iota
	AttachmentSubmitNotSent
	AttachmentSubmitAmbiguous
	AttachmentSubmitAccepted
)

// AttachmentObservation is the adapter's interpretation of one exact-scope
// attachment read. Signature must be deterministic for no-progress detection.
type AttachmentObservation struct {
	Terminal   bool
	Signature  string
	Unresolved []string
	Detail     string
}

// AttachmentConvergenceRequest supplies resource-specific observation and
// submission operations to the shared convergence runner.
type AttachmentConvergenceRequest struct {
	GroupLabel        string
	SwitchIDs         []string
	InitialUnresolved []string
	Mode              AttachmentConvergenceMode
	Observe           func(context.Context) (AttachmentObservation, error)
	Submit            func(context.Context) (AttachmentSubmitOutcome, error)
}

// ConvergeAttachmentGroups reserves the fabric for this complete asynchronous
// workflow, then admits ordered exact-scope groups without a group or worker
// limit. The shared reservation prevents independent VRF and Network resource
// invocations from interleaving on one fabric; different fabrics remain
// independent. Within one invocation, disjoint groups are admitted after the
// preceding group's first submission returns, while a group sharing a switch
// with unfinished earlier work waits for that work to finish.
func ConvergeAttachmentGroups(ctx context.Context, fabricName string, requests []AttachmentConvergenceRequest) []error {
	if len(requests) == 0 {
		return []error{}
	}
	releaseReservation, err := acquireAttachmentWorkflowReservation(ctx, fabricName)
	if err != nil {
		results := make([]error, len(requests))
		markAttachmentGroupsNotAdmitted(requests, results, err)
		return results
	}
	defer releaseReservation()
	return convergeAttachmentGroups(ctx, requests)
}

// WithAttachmentDeployLock reserves the workflow before acquiring the fabric
// write lock. The callback runs convergence and any required final observation
// under that guard. It must finish all guarded requests before returning.
func WithAttachmentDeployLock(ctx context.Context, fabricName string, run func(*ndapi.LockGuard, func([]AttachmentConvergenceRequest) []error)) error {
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
	run(guard, func(requests []AttachmentConvergenceRequest) []error {
		return convergeAttachmentGroups(ctx, requests)
	})
	return nil
}

func markAttachmentGroupsNotAdmitted(requests []AttachmentConvergenceRequest, results []error, cause error) {
	for index, request := range requests {
		results[index] = fmt.Errorf("%w: %s attachment deployment cancelled before admission: %v", ErrNotAdmitted, request.GroupLabel, cause)
	}
}

func convergeAttachmentGroups(ctx context.Context, requests []AttachmentConvergenceRequest) []error {
	results := make([]error, len(requests))
	type admittedGroup struct {
		released  chan struct{}
		done      chan struct{}
		switchIDs map[string]struct{}
	}
	groups := make([]admittedGroup, 0, len(requests))
	var running sync.WaitGroup
	for index := range requests {
		if index > 0 {
			select {
			case <-groups[index-1].released:
			case <-ctx.Done():
				markAttachmentGroupsNotAdmitted(requests[index:], results[index:], ctx.Err())
				running.Wait()
				return results
			}
		}
		for earlier := range groups {
			if !switchSetsOverlap(groups[earlier].switchIDs, requests[index].SwitchIDs) {
				continue
			}
			select {
			case <-groups[earlier].done:
			case <-ctx.Done():
				markAttachmentGroupsNotAdmitted(requests[index:], results[index:], ctx.Err())
				running.Wait()
				return results
			}
		}
		if ctx.Err() != nil {
			markAttachmentGroupsNotAdmitted(requests[index:], results[index:], ctx.Err())
			break
		}

		handle := admittedGroup{
			released:  make(chan struct{}),
			done:      make(chan struct{}),
			switchIDs: stringSet(requests[index].SwitchIDs),
		}
		groups = append(groups, handle)
		tflog.Debug(ctx, "Admitting attachment deployment group", map[string]any{
			"group": requests[index].GroupLabel, "switch_count": len(handle.switchIDs),
		})
		running.Add(1)
		go func(index int, handle admittedGroup) {
			defer running.Done()
			defer close(handle.done)
			results[index] = convergeAttachments(ctx, requests[index], func() { close(handle.released) })
		}(index, handle)
	}
	running.Wait()
	return results
}

func acquireAttachmentWorkflowReservation(ctx context.Context, fabricName string) (func(), error) {
	candidate := make(chan struct{}, 1)
	candidate <- struct{}{}
	stored, _ := attachmentWorkflowReservations.LoadOrStore(fabricName, candidate)
	reservation := stored.(chan struct{})
	waitStarted := time.Now()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-reservation:
	}
	if err := ctx.Err(); err != nil {
		reservation <- struct{}{}
		return nil, err
	}
	tflog.Debug(ctx, "Acquired attachment convergence workflow reservation", map[string]any{
		"wait_elapsed": time.Since(waitStarted).String(),
	})
	var releaseOnce sync.Once
	return func() {
		releaseOnce.Do(func() { reservation <- struct{}{} })
	}, nil
}

func stringSet(values []string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func switchSetsOverlap(active map[string]struct{}, candidate []string) bool {
	for _, switchID := range candidate {
		if _, found := active[switchID]; found {
			return true
		}
	}
	return false
}

func convergeAttachments(ctx context.Context, request AttachmentConvergenceRequest, releaseNext func()) (resultErr error) {
	started := time.Now()
	attempts := 0
	var releaseOnce sync.Once
	releaseAdmission := func() {
		if releaseNext != nil {
			releaseOnce.Do(releaseNext)
		}
	}
	defer releaseAdmission()
	defer func() {
		fields := map[string]any{
			"group": request.GroupLabel, "attempts": attempts, "elapsed": time.Since(started).String(),
		}
		if resultErr != nil {
			fields["result"] = "failed"
		} else {
			fields["result"] = "converged"
		}
		tflog.Info(ctx, "Attachment deployment convergence completed", fields)
	}()

	operationCtx, cancel := context.WithTimeout(ctx, attachmentConvergenceTimeout)
	defer cancel()
	lastSignature := ""
	unchangedPolls := 0
	var lastSubmissionCompleted time.Time
	haveSignature := false
	lastUnresolved := request.InitialUnresolved
	acceptedSubmission := false
	acceptedPollElapsed := false
	ambiguousSubmission := false
	sawNonConvergedState := false
	var lastTransientErr error
	lastDetail := ""
	for {
		observation, err := request.Observe(operationCtx)
		if err != nil {
			if operationCtx.Err() != nil {
				return attachmentConvergenceContextError(ctx, operationCtx, request.GroupLabel, attempts, lastUnresolved, lastDetail, lastTransientErr)
			}
			if !RetryableAttachmentError(operationCtx, err) {
				return fmt.Errorf("%s attachment deployment polling failed: %w", request.GroupLabel, err)
			}
			lastTransientErr = err
		} else {
			lastUnresolved = observation.Unresolved
			if observation.Detail != "" {
				lastDetail = observation.Detail
			}
			tflog.Trace(ctx, "Observed attachment deployment group", map[string]any{
				"group": request.GroupLabel, "terminal": observation.Terminal, "unresolved_count": len(observation.Unresolved),
			})
			if observation.Terminal {
				if request.Mode == AttachmentCleanup || acceptedSubmission && acceptedPollElapsed || ambiguousSubmission && sawNonConvergedState {
					return nil
				}
			} else if acceptedSubmission || ambiguousSubmission {
				sawNonConvergedState = true
			}
			if haveSignature && observation.Signature == lastSignature {
				unchangedPolls++
			} else {
				lastSignature = observation.Signature
				unchangedPolls = 0
				haveSignature = true
			}

			shouldSubmit := attempts == 0 ||
				unchangedPolls >= attachmentNoProgressPolls &&
					attempts < attachmentMaxSubmissions &&
					time.Since(lastSubmissionCompleted) >= attachmentNoProgressInterval
			if shouldSubmit {
				attempts++
				if attempts > 1 {
					tflog.Warn(ctx, "Resubmitting attachment deployment group after unchanged observations", map[string]any{
						"group":            request.GroupLabel,
						"attempt":          attempts,
						"unresolved_count": len(lastUnresolved),
					})
				}
				submissionStarted := time.Now()
				outcome, submitErr := request.Submit(operationCtx)
				lastSubmissionCompleted = time.Now()
				releaseAdmission()
				tflog.Debug(ctx, "Submitted attachment deployment group", map[string]any{
					"group": request.GroupLabel, "attempt": attempts, "outcome": outcome, "elapsed": time.Since(submissionStarted).String(),
				})
				if operationCtx.Err() != nil {
					return attachmentConvergenceContextError(ctx, operationCtx, request.GroupLabel, attempts, lastUnresolved, lastDetail, lastTransientErr)
				}
				if submitErr != nil && outcome == AttachmentSubmitRejected {
					return submitErr
				}
				if submitErr != nil {
					lastTransientErr = submitErr
				}
				acceptedSubmission = acceptedSubmission || outcome == AttachmentSubmitAccepted
				ambiguousSubmission = ambiguousSubmission || outcome == AttachmentSubmitAmbiguous
				if outcome == AttachmentSubmitAmbiguous && !observation.Terminal {
					sawNonConvergedState = true
				}
				// Establish a fresh observation baseline after every submission. The
				// elapsed-time gate above also covers ambiguous and not-sent outcomes,
				// whose immediate observation otherwise reaches six polls at 42 seconds.
				haveSignature = false
				unchangedPolls = 0
				if outcome == AttachmentSubmitAccepted && request.Mode == AttachmentDeploy {
					if err := waitAttachmentPoll(operationCtx); err != nil {
						return attachmentConvergenceContextError(ctx, operationCtx, request.GroupLabel, attempts, lastUnresolved, lastDetail, lastTransientErr)
					}
					acceptedPollElapsed = true
				}
				continue
			}
		}
		if err := waitAttachmentPoll(operationCtx); err != nil {
			return attachmentConvergenceContextError(ctx, operationCtx, request.GroupLabel, attempts, lastUnresolved, lastDetail, lastTransientErr)
		}
		if acceptedSubmission {
			acceptedPollElapsed = true
		}
	}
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

func attachmentConvergenceContextError(parentCtx, operationCtx context.Context, groupLabel string, attempts int, unresolved []string, detail string, lastTransientErr error) error {
	if parentCtx.Err() != nil {
		return fmt.Errorf("%s attachment deployment was cancelled: %w", groupLabel, parentCtx.Err())
	}
	if errors.Is(operationCtx.Err(), context.DeadlineExceeded) {
		tflog.Warn(parentCtx, "Attachment deployment group timed out", map[string]any{
			"group":            groupLabel,
			"attempt":          attempts,
			"unresolved_count": len(unresolved),
		})
		detailText := ""
		if detail != "" {
			detailText = "; controller detail: " + detail
		}
		if lastTransientErr != nil {
			return fmt.Errorf("%s attachments did not converge within %s after %d submission attempts; unresolved=%v%s; last transient error: %v", groupLabel, attachmentConvergenceTimeout, attempts, unresolved, detailText, lastTransientErr)
		}
		return fmt.Errorf("%s attachments did not converge within %s after %d submission attempts; unresolved=%v%s", groupLabel, attachmentConvergenceTimeout, attempts, unresolved, detailText)
	}
	return fmt.Errorf("%s attachment deployment was cancelled: %w", groupLabel, operationCtx.Err())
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
