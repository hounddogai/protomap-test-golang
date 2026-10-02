package handoverschedule

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyHandoverRollupStatus where a legacy handover rollup is in its life cycle.
type LegacyHandoverRollupStatus string

const (
	LegacyHandoverRollupStatusCreated   LegacyHandoverRollupStatus = "created"
	LegacyHandoverRollupStatusValidated LegacyHandoverRollupStatus = "validated"
	LegacyHandoverRollupStatusPublished LegacyHandoverRollupStatus = "published"
	LegacyHandoverRollupStatusRetired   LegacyHandoverRollupStatus = "retired"
)

// LegacyHandoverRollup is one legacy handover rollup, with what the planners need to act on it.
type LegacyHandoverRollup struct {
	Code      string
	Name      string
	PackSize  int
	Priority  int
	Rate      float64
	CreatedAt int
	Visible   bool
	VendorID  string
	Archived  bool
	BatchSize int
	Version   int
	Status    LegacyHandoverRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyHandoverRollup) IsTerminal() bool {
	switch l.Status {
	case LegacyHandoverRollupStatusRetired:
		return true
	}
	return false
}

func (l *LegacyHandoverRollup) CanMoveTo(next LegacyHandoverRollupStatus) bool {
	switch l.Status {
	case LegacyHandoverRollupStatusCreated:
		switch next {
		case LegacyHandoverRollupStatusPublished, LegacyHandoverRollupStatusRetired:
			return true
		}
		return false
	case LegacyHandoverRollupStatusValidated:
		return next == LegacyHandoverRollupStatusRetired
	case LegacyHandoverRollupStatusPublished:
		switch next {
		case LegacyHandoverRollupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyHandoverRollup) MoveTo(next LegacyHandoverRollupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy handover rollup %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	l.Version += 1
	return nil
}

func (l *LegacyHandoverRollup) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LegacyHandoverRollup) NetLoad() float64 {
	return math.Round((float64(l.BatchSize)+l.Rate)*100) / 100
}

func (l *LegacyHandoverRollup) Copy() *LegacyHandoverRollup {
	return &LegacyHandoverRollup{
		Code:      l.Code,
		Name:      l.Name,
		PackSize:  l.PackSize,
		Priority:  l.Priority,
		Rate:      l.Rate,
		CreatedAt: l.CreatedAt,
		Visible:   l.Visible,
		VendorID:  l.VendorID,
		Archived:  l.Archived,
		BatchSize: l.BatchSize,
		Version:   l.Version,
		Status:    l.Status,
	}
}

func (l *LegacyHandoverRollup) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyHandoverRollup starts a legacy handover rollup in status created.
func NewLegacyHandoverRollup(code string, name string) *LegacyHandoverRollup {
	return &LegacyHandoverRollup{
		Code:      code,
		Name:      name,
		PackSize:  0,
		Priority:  0,
		Rate:      0.0,
		CreatedAt: 0,
		Visible:   false,
		VendorID:  "",
		Archived:  false,
		BatchSize: 0,
		Version:   0,
		Status:    LegacyHandoverRollupStatusCreated,
	}
}

// LegacyHandoverRollupRule is a rule a legacy handover rollup must pass. Check returns its problems, or none.
type LegacyHandoverRollupRule interface {
	Check(item *LegacyHandoverRollup) []string
}

type LegacyHandoverRollupVendorIDLengthRule struct {
	MaxLength int
}

var _ LegacyHandoverRollupRule = (*LegacyHandoverRollupVendorIDLengthRule)(nil)

func (l *LegacyHandoverRollupVendorIDLengthRule) Check(item *LegacyHandoverRollup) []string {
	size := len(item.VendorID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyHandoverRollupRateRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyHandoverRollupRule = (*LegacyHandoverRollupRateRangeRule)(nil)

func (l *LegacyHandoverRollupRateRangeRule) Check(item *LegacyHandoverRollup) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyHandoverRollupAllowedVendorIDRule struct {
	Allowed []string
}

var _ LegacyHandoverRollupRule = (*LegacyHandoverRollupAllowedVendorIDRule)(nil)

func (l *LegacyHandoverRollupAllowedVendorIDRule) Check(item *LegacyHandoverRollup) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is inconsistent", item.VendorID)}
	}
	return []string{}
}

type LegacyHandoverRollupCodePrefixRule struct {
	Prefix string
}

var _ LegacyHandoverRollupRule = (*LegacyHandoverRollupCodePrefixRule)(nil)

func (l *LegacyHandoverRollupCodePrefixRule) Check(item *LegacyHandoverRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LegacyHandoverRollupValidator runs every rule of a legacy handover rollup.
type LegacyHandoverRollupValidator struct {
	Rules []LegacyHandoverRollupRule
}

func (l *LegacyHandoverRollupValidator) Validate(item *LegacyHandoverRollup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyHandoverRollupValidator) RequireValid(item *LegacyHandoverRollup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyHandoverRollupValidator) ValidateAll(items []*LegacyHandoverRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyHandoverRollupValidator() *LegacyHandoverRollupValidator {
	return &LegacyHandoverRollupValidator{
		Rules: []LegacyHandoverRollupRule{
			&LegacyHandoverRollupVendorIDLengthRule{MaxLength: 3600},
			&LegacyHandoverRollupRateRangeRule{Min: 6.0, Max: 523.9},
			&LegacyHandoverRollupAllowedVendorIDRule{Allowed: []string{"rolling", "adaptive", "manual"}},
			&LegacyHandoverRollupCodePrefixRule{Prefix: "REF"},
		},
	}
}

// LegacyHandoverRollupFactor is one step of the legacy handover rollup calculation.
type LegacyHandoverRollupFactor interface {
	Describe() string
	Adjust(item *LegacyHandoverRollup, value float64) float64
}

type FlaggedLegacyHandoverRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyHandoverRollupFactor = (*FlaggedLegacyHandoverRollupAdjuster)(nil)

func (f *FlaggedLegacyHandoverRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyHandoverRollupAdjuster) Adjust(item *LegacyHandoverRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumLegacyHandoverRollupAdjuster struct {
	Minimum float64
}

var _ LegacyHandoverRollupFactor = (*MinimumLegacyHandoverRollupAdjuster)(nil)

func (m *MinimumLegacyHandoverRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyHandoverRollupAdjuster) Adjust(item *LegacyHandoverRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapLegacyHandoverRollupAdjuster struct {
	Cap float64
}

var _ LegacyHandoverRollupFactor = (*CapLegacyHandoverRollupAdjuster)(nil)

func (c *CapLegacyHandoverRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyHandoverRollupAdjuster) Adjust(item *LegacyHandoverRollup, value float64) float64 {
	return min(value, c.Cap)
}

type NameLegacyHandoverRollupAdjuster struct {
	Factors map[string]float64
}

var _ LegacyHandoverRollupFactor = (*NameLegacyHandoverRollupAdjuster)(nil)

func (n *NameLegacyHandoverRollupAdjuster) Describe() string {
	return "by name"
}

func (n *NameLegacyHandoverRollupAdjuster) Adjust(item *LegacyHandoverRollup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LegacyHandoverRollupEngine runs the legacy handover rollup steps in order and keeps a trace of each.
type LegacyHandoverRollupEngine struct {
	Steps   []LegacyHandoverRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyHandoverRollupEngine) Compute(item *LegacyHandoverRollup) float64 {
	current := item.NetLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LegacyHandoverRollupEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyHandoverRollupEngine) EvaluateAll(items []*LegacyHandoverRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyHandoverRollupEngine(flagsValue *flags.Registry) *LegacyHandoverRollupEngine {
	return &LegacyHandoverRollupEngine{
		Steps: []LegacyHandoverRollupFactor{
			&FlaggedLegacyHandoverRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-handover-rollup-default",
				Percent: -3.8,
			},
			&MinimumLegacyHandoverRollupAdjuster{Minimum: 28.1},
			&CapLegacyHandoverRollupAdjuster{Cap: 32350.0},
			&NameLegacyHandoverRollupAdjuster{Factors: map[string]float64{"south": 0.99, "central": 0.74}},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 11098.6,
	}
}

func LegacyHandoverRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func LegacyHandoverRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
