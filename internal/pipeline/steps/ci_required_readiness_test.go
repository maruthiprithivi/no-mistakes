package steps

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kunchenguid/no-mistakes/internal/scm"
)

type requiredChecksHost struct {
	scm.Host
	head    string
	base    string
	baseErr error
}

func (h requiredChecksHost) GetPRCheckTarget(context.Context, *scm.PR) (string, string, error) {
	return h.head, h.base, h.baseErr
}

func TestRequiredCIReadinessRejectsSecretScanOnly(t *testing.T) {
	const current = "current-head"
	policy := map[string][]string{
		"dev":  {"CI Summary", "secret-scan"},
		"main": {"CI Summary", "secret-scan", "Control Hygiene"},
	}
	secretScan := scm.Check{Name: "secret-scan", Bucket: scm.CheckBucketPass}
	summary := scm.Check{Name: "CI Summary", Bucket: scm.CheckBucketPass}
	tests := []struct {
		name       string
		base       string
		head       string
		checks     []scm.Check
		wantReason string
	}{
		{name: "secret-scan only", base: "dev", head: current, checks: []scm.Check{secretScan}, wantReason: "CI Summary"},
		{name: "empty response", base: "dev", head: current, wantReason: "CI Summary"},
		{name: "required pending", base: "dev", head: current, checks: []scm.Check{secretScan, {Name: "CI Summary", Bucket: scm.CheckBucketPending}}, wantReason: "CI Summary"},
		{name: "required failed", base: "dev", head: current, checks: []scm.Check{secretScan, {Name: "CI Summary", Bucket: scm.CheckBucketFail}}, wantReason: "CI Summary"},
		{name: "required skipped alongside same-name pass", base: "dev", head: current, checks: []scm.Check{secretScan, summary, {Name: "CI Summary", Bucket: scm.CheckBucketSkip}}, wantReason: "CI Summary"},
		{name: "all required passed", base: "dev", head: current, checks: []scm.Check{secretScan, summary}},
		{name: "old head", base: "dev", head: "old-head", checks: []scm.Check{secretScan, summary}, wantReason: "head is unverified"},
		{name: "retargeted to stricter base", base: "main", head: current, checks: []scm.Check{secretScan, summary}, wantReason: "Control Hygiene"},
		{name: "unlisted base", base: "release", head: current, checks: []scm.Check{secretScan, summary}, wantReason: "no configured check set"},
		{name: "missing base", head: current, checks: []scm.Check{secretScan, summary}, wantReason: "target branch is unverified"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pr := &scm.PR{HeadSHA: tc.head, BaseBranch: "dev"}
			reason := requiredCIWaitingReason(t.Context(), requiredChecksHost{head: current, base: tc.base}, pr, policy, tc.checks)
			if tc.wantReason == "" && reason != "" || tc.wantReason != "" && !strings.Contains(reason, tc.wantReason) {
				t.Fatalf("readiness reason = %q, want %q", reason, tc.wantReason)
			}
		})
	}
}

func TestRequiredCIReadinessRejectsHeadChangedAfterCheckRead(t *testing.T) {
	pr := &scm.PR{HeadSHA: "queried-head"}
	host := requiredChecksHost{head: "new-head", base: "dev"}
	policy := map[string][]string{"dev": {"secret-scan"}}
	checks := []scm.Check{{Name: "secret-scan", Bucket: scm.CheckBucketPass}}
	if reason := requiredCIWaitingReason(t.Context(), host, pr, policy, checks); !strings.Contains(reason, "head is unverified") {
		t.Fatalf("readiness reason = %q, want stale head", reason)
	}
}

func TestRequiredCIReadinessWaitsWhenTargetLookupFails(t *testing.T) {
	pr := &scm.PR{HeadSHA: "current", BaseBranch: "dev"}
	host := requiredChecksHost{base: "dev", baseErr: errors.New("forge unavailable")}
	policy := map[string][]string{"dev": {"secret-scan"}}
	checks := []scm.Check{{Name: "secret-scan", Bucket: scm.CheckBucketPass}}
	if reason := requiredCIWaitingReason(t.Context(), host, pr, policy, checks); !strings.Contains(reason, "target branch is unverified") {
		t.Fatalf("readiness reason = %q, want unresolved target", reason)
	}
}
