package types

import "github.com/justadvancetechnology/ja-platform-api/internal/service"

// PullRequestStatus is the HTTP response type for pull request status.
// Uses the service layer type directly since JSON tags are defined there.
type PullRequestStatus = service.PullRequestStatus

// CheckResult is the HTTP response type for a single check outcome.
type CheckResult = service.CheckResult
