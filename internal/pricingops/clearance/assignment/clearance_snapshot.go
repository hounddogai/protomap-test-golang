package assignment

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceSnapshotStatus where a clearance snapshot is in its life cycle.
type ClearanceSnapshotStatus string

const (
	ClearanceSnapshotStatusRequested ClearanceSnapshotStatus = "requested"
	ClearanceSnapshotStatusGranted   ClearanceSnapshotStatus = "granted"
	ClearanceSnapshotStatusRevoked   ClearanceSnapshotStatus = "revoked"
	ClearanceSnapshotStatusExpired   ClearanceSnapshotStatus = "expired"
)

// ClearanceSnapshot is one clearance snapshot, with what the planners need to act on it.
type ClearanceSnapshot struct {
	Code        string
	Title       string
	Capacity    int
	BatchSize   int
	Sequence    int
	CreatedAt   int
	Retries     int
	Limit       int
	FloorValue  float64
	Description string
	Attempts    int
	Status      ClearanceSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceSnapshot) IsTerminal() bool {
	switch c.Status {
	case ClearanceSnapshotStatusExpired:
		return true
	}
	return false
}

func (c *ClearanceSnapshot) CanMoveTo(next ClearanceSnapshotStatus) bool {
	switch c.Status {
	case ClearanceSnapshotStatusRequested:
		switch next {
		case ClearanceSnapshotStatusGranted, ClearanceSnapshotStatusExpired:
			return true
		}
		return false
	case ClearanceSnapshotStatusGranted:
		return next == ClearanceSnapshotStatusExpired
	case ClearanceSnapshotStatusRevoked:
		return next == ClearanceSnapshotStatusExpired
	}
	return false
}

func (c *ClearanceSnapshot) MoveTo(next ClearanceSnapshotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance snapshot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClearanceSnapshot) Label() string {
	return fmt.Sprintf("%v %v", "clearance snapshot", c.Code)
}

func (c *ClearanceSnapshot) EffectiveValue() float64 {
	return math.Round((float64(c.CreatedAt)-float64(c.Sequence))*100) / 100
}

func (c *ClearanceSnapshot) Copy() *ClearanceSnapshot {
	return &ClearanceSnapshot{
		Code:        c.Code,
		Title:       c.Title,
		Capacity:    c.Capacity,
		BatchSize:   c.BatchSize,
		Sequence:    c.Sequence,
		CreatedAt:   c.CreatedAt,
		Retries:     c.Retries,
		Limit:       c.Limit,
		FloorValue:  c.FloorValue,
		Description: c.Description,
		Attempts:    c.Attempts,
		Status:      c.Status,
	}
}

func (c *ClearanceSnapshot) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClearanceSnapshot starts a clearance snapshot in status requested.
func NewClearanceSnapshot(code string, title string) *ClearanceSnapshot {
	return &ClearanceSnapshot{
		Code:        code,
		Title:       title,
		Capacity:    0,
		BatchSize:   0,
		Sequence:    0,
		CreatedAt:   0,
		Retries:     0,
		Limit:       0,
		FloorValue:  0.0,
		Description: "",
		Attempts:    0,
		Status:      ClearanceSnapshotStatusRequested,
	}
}

// ClearanceSnapshotRule is a rule a clearance snapshot must pass. Check returns its problems, or none.
type ClearanceSnapshotRule interface {
	Check(item *ClearanceSnapshot) []string
}

type ClearanceSnapshotRequiredDescriptionRule struct {
	Message string
}

var _ ClearanceSnapshotRule = (*ClearanceSnapshotRequiredDescriptionRule)(nil)

func (c *ClearanceSnapshotRequiredDescriptionRule) Check(item *ClearanceSnapshot) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceSnapshotTitleLengthRule struct {
	MaxLength int
}

var _ ClearanceSnapshotRule = (*ClearanceSnapshotTitleLengthRule)(nil)

func (c *ClearanceSnapshotTitleLengthRule) Check(item *ClearanceSnapshot) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceSnapshotSequenceRangeRule struct {
	Min int
	Max int
}

var _ ClearanceSnapshotRule = (*ClearanceSnapshotSequenceRangeRule)(nil)

func (c *ClearanceSnapshotSequenceRangeRule) Check(item *ClearanceSnapshot) []string {
	value := item.Sequence
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceSnapshotCodePrefixRule struct {
	Prefix string
}

var _ ClearanceSnapshotRule = (*ClearanceSnapshotCodePrefixRule)(nil)

func (c *ClearanceSnapshotCodePrefixRule) Check(item *ClearanceSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClearanceSnapshotValidator runs every rule of a clearance snapshot.
type ClearanceSnapshotValidator struct {
	Rules []ClearanceSnapshotRule
}

func (c *ClearanceSnapshotValidator) Validate(item *ClearanceSnapshot) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceSnapshotValidator) RequireValid(item *ClearanceSnapshot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceSnapshotValidator) ValidateAll(items []*ClearanceSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceSnapshotValidator() *ClearanceSnapshotValidator {
	return &ClearanceSnapshotValidator{
		Rules: []ClearanceSnapshotRule{
			&ClearanceSnapshotRequiredDescriptionRule{Message: "clearance snapshot needs this field"},
			&ClearanceSnapshotTitleLengthRule{MaxLength: 86400},
			&ClearanceSnapshotSequenceRangeRule{Min: 255, Max: 86400},
			&ClearanceSnapshotCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// ClearanceSnapshotFactor is one step of the clearance snapshot calculation.
type ClearanceSnapshotFactor interface {
	Describe() string
	Adjust(item *ClearanceSnapshot, value float64) float64
}

type CapClearanceSnapshotAdjuster struct {
	Cap float64
}

var _ ClearanceSnapshotFactor = (*CapClearanceSnapshotAdjuster)(nil)

func (c *CapClearanceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceSnapshotAdjuster) Adjust(item *ClearanceSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumClearanceSnapshotAdjuster struct {
	Minimum float64
}

var _ ClearanceSnapshotFactor = (*MinimumClearanceSnapshotAdjuster)(nil)

func (m *MinimumClearanceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearanceSnapshotAdjuster) Adjust(item *ClearanceSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedClearanceSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceSnapshotFactor = (*FlaggedClearanceSnapshotAdjuster)(nil)

func (f *FlaggedClearanceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceSnapshotAdjuster) Adjust(item *ClearanceSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentClearanceSnapshotAdjuster struct {
	Percent float64
}

var _ ClearanceSnapshotFactor = (*PercentClearanceSnapshotAdjuster)(nil)

func (p *PercentClearanceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceSnapshotAdjuster) Adjust(item *ClearanceSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ClearanceSnapshotEngine runs the clearance snapshot steps in order and keeps a trace of each.
type ClearanceSnapshotEngine struct {
	Steps   []ClearanceSnapshotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceSnapshotEngine) Run(item *ClearanceSnapshot) float64 {
	current := item.EffectiveValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClearanceSnapshotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceSnapshotEngine) EvaluateAll(items []*ClearanceSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClearanceSnapshotEngine(flagsValue *flags.Registry) *ClearanceSnapshotEngine {
	return &ClearanceSnapshotEngine{
		Steps: []ClearanceSnapshotFactor{
			&CapClearanceSnapshotAdjuster{Cap: 47581.0},
			&MinimumClearanceSnapshotAdjuster{Minimum: 23.6},
			&FlaggedClearanceSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-snapshot-manual",
				Percent: -7.4,
			},
			&PercentClearanceSnapshotAdjuster{Percent: -1.9},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 79009.6,
	}
}

// ProbeClearanceSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeClearanceSnapshot() int {
	policy := retry.DefaultPolicy("clearance-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeClearanceSnapshotCode puts a clearance snapshot code in its canonical CS- form.
func NormalizeClearanceSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CS-") {
		return clean
	}
	return fmt.Sprintf("CS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyClearanceSnapshot names the band a clearance snapshot score falls in.
func ClassifyClearanceSnapshot(score float64) string {
	if score < 2.5 {
		return "medium"
	}
	if score < 36.4 {
		return "elevated"
	}
	if score < 46.0 {
		return "high"
	}
	if score < 82.7 {
		return "minimal"
	}
	return "ok"
}

func ClearanceSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
