package engine

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"flaky-evidence/internal/model"
	"flaky-evidence/internal/probe"
	"flaky-evidence/internal/resource"
	"flaky-evidence/internal/version"
)

const DefaultTarget = "mock.unstable_sample_check"

type Options struct {
	ArchiveRoot string
	ModuleDir   string
	Now         func() time.Time
	IDFunc      func(prefix string, at time.Time) string
	CodeVersion *model.CodeVersion
}

type Runner struct {
	opts        Options
	codeVersion model.CodeVersion
}

func NewRunner(opts Options) (*Runner, error) {
	cv, err := version.Capture(moduleDir(opts.ModuleDir))
	if err != nil {
		return nil, fmt.Errorf("capture code version: %w", err)
	}
	return NewRunnerWithCodeVersion(opts, cv), nil
}

func NewRunnerWithCodeVersion(opts Options, cv model.CodeVersion) *Runner {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.IDFunc == nil {
		opts.IDFunc = newID
	}
	return &Runner{opts: opts, codeVersion: cv}
}

func (r *Runner) CodeVersion() model.CodeVersion { return r.codeVersion }

// Rebind keeps the runner's seed/clock policy but binds future campaigns to
// the freshly checked-out code version.
func (r *Runner) Rebind(cv model.CodeVersion) *Runner {
	return &Runner{opts: r.opts, codeVersion: cv}
}

func (r *Runner) Run(req model.CampaignRequest) (*model.Campaign, error) {
	if err := normalizeRequest(&req); err != nil {
		return nil, err
	}
	now := r.opts.Now
	createdAt := now()
	campaignID := r.opts.IDFunc("cmp", createdAt)
	fpShort := version.ShortFingerprint(r.codeVersion.Fingerprint)

	c := &model.Campaign{
		SchemaVersion: model.SchemaVersion,
		ID:            campaignID,
		Target:        req.Target,
		Caller:        model.Caller{Name: req.Caller, Kind: "cli"},
		Note:          req.Note,
		Status:        "running",
		Verdict:       "pending",
		Request:       req,
		CodeVersion:   r.codeVersion,
		CreatedAt:     createdAt.UTC(),
		Attempts:      make([]model.Attempt, 0, req.Runs),
		Handling:      model.Handling{State: "running", History: []model.HandlingEvent{}},
		Events:        []model.Event{},
		ArchiveDir:    campaignArchiveDir(r.opts.ArchiveRoot, campaignID),
		ReceiptID:     ReceiptID(campaignID),
	}
	c.Events = append(c.Events, model.Event{
		At: createdAt.UTC(), Type: "campaign_created", Actor: req.Caller,
		Message: fmt.Sprintf("runs=%d seed=%d fingerprint=%s", req.Runs, req.Profile.Seed, fpShort),
	})
	c.StartedAt = now().UTC()
	c.Events = append(c.Events, model.Event{
		At: c.StartedAt, Type: "campaign_started", Actor: req.Caller,
		Message: fmt.Sprintf("executing %d attempts against bound code version %s", req.Runs, fpShort),
	})

	lock := resource.New(probe.LockPool)
	for attempt := 1; attempt <= req.Runs; attempt++ {
		att := probe.Execute(req.Profile.Seed, attempt, req.Profile, probe.Options{
			Now:    r.opts.Now,
			Lock:   lock,
			Target: req.Target,
			ReplayCommand: func(index int) string {
				return replayCommand(r.opts.ArchiveRoot, campaignID, index)
			},
		})
		c.Attempts = append(c.Attempts, att)
		c.Events = append(c.Events, model.Event{
			At: att.FinishedAt.UTC(), Type: "attempt_completed",
			Message: fmt.Sprintf("attempt %d passed=%t causes=[%s]", att.Index, att.Passed, strings.Join(att.Causes, " ")),
		})
	}

	c.CompletedAt = now().UTC()
	verdict, autoPass, review := classifyVerdict(countPassed(c.Attempts), len(c.Attempts))
	c.Verdict = verdict
	c.AutoPass = autoPass
	c.RequiresManualReview = review
	c.Status = "completed"
	c.Handling.State = handlingStateForVerdict(verdict)
	c.Fluctuation = BuildFluctuation(c.Attempts, req.Profile, r.codeVersion.Fingerprint)
	c.Events = append(c.Events, model.Event{
		At: c.CompletedAt, Type: "campaign_completed", Actor: req.Caller,
		Message: fmt.Sprintf("verdict=%s passed=%d failed=%d", verdict, c.Fluctuation.Passed, c.Fluctuation.Failed),
	})
	return c, nil
}

func normalizeRequest(req *model.CampaignRequest) error {
	if req.Runs <= 0 {
		return fmt.Errorf("runs must be positive: %d", req.Runs)
	}
	if req.Runs > 10000 {
		return fmt.Errorf("runs must not exceed 10000: %d", req.Runs)
	}
	if req.Caller == "" {
		req.Caller = "local-runner"
	}
	if req.Target == "" {
		req.Target = DefaultTarget
	}
	if err := req.Profile.Validate(); err != nil {
		return err
	}
	return nil
}

func countPassed(attempts []model.Attempt) int {
	n := 0
	for _, a := range attempts {
		if a.Passed {
			n++
		}
	}
	return n
}

func handlingStateForVerdict(verdict string) string {
	switch verdict {
	case "stable_pass":
		return "auto_verified"
	case "stable_fail":
		return "awaiting_fix"
	case "flaky":
		return "awaiting_human_review"
	default:
		return "pending"
	}
}

func moduleDir(dir string) string {
	if dir == "" {
		return "."
	}
	return dir
}

func campaignArchiveDir(root, campaignID string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, campaignID)
}

func replayCommand(root, campaignID string, attempt int) string {
	return fmt.Sprintf("flaky-evidence replay --archive %s --campaign %s --attempt %d", root, campaignID, attempt)
}

// MinimalFailure picks the failure with the most contributing axes; ties go
// to the earliest attempt so the repro is stable.
func MinimalFailure(c *model.Campaign) *model.Attempt {
	var best *model.Attempt
	for i := range c.Attempts {
		a := &c.Attempts[i]
		if a.Passed {
			continue
		}
		if best == nil || len(a.Causes) > len(best.Causes) {
			best = a
		}
	}
	return best
}

// Freshness marks a stored conclusion expired when the code fingerprint moved.
func Freshness(c *model.Campaign, current model.CodeVersion) model.Freshness {
	stale, reason := version.Compare(c.CodeVersion, current)
	status := c.Verdict
	if stale {
		status = "expired"
	}
	return model.Freshness{
		Stale:               stale,
		ArchivedFingerprint: c.CodeVersion.Fingerprint,
		CurrentFingerprint:  current.Fingerprint,
		Reason:              reason,
		EffectiveStatus:     status,
	}
}
