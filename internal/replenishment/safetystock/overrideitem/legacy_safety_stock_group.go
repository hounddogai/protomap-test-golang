package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacySafetyStockGroupStatus where a legacy safety stock group is in its life cycle.
type LegacySafetyStockGroupStatus string

const (
	LegacySafetyStockGroupStatusCreated   LegacySafetyStockGroupStatus = "created"
	LegacySafetyStockGroupStatusValidated LegacySafetyStockGroupStatus = "validated"
	LegacySafetyStockGroupStatusPublished LegacySafetyStockGroupStatus = "published"
	LegacySafetyStockGroupStatusRetired   LegacySafetyStockGroupStatus = "retired"
)

// LegacySafetyStockGroup is one legacy safety stock group, with what the planners need to act on it.
type LegacySafetyStockGroup struct {
	Code      string
	Title     string
	BatchSize int
	ShelfCode string
	Archived  bool
	Maximum   float64
	Status    LegacySafetyStockGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacySafetyStockGroup) IsTerminal() bool {
	switch l.Status {
	case LegacySafetyStockGroupStatusRetired:
		return true
	}
	return false
}

func (l *LegacySafetyStockGroup) CanMoveTo(next LegacySafetyStockGroupStatus) bool {
	switch l.Status {
	case LegacySafetyStockGroupStatusCreated:
		switch next {
		case LegacySafetyStockGroupStatusPublished:
			return true
		}
		return false
	case LegacySafetyStockGroupStatusValidated:
		return next == LegacySafetyStockGroupStatusPublished || next == LegacySafetyStockGroupStatusRetired
	case LegacySafetyStockGroupStatusPublished:
		return next == LegacySafetyStockGroupStatusRetired
	}
	return false
}

func (l *LegacySafetyStockGroup) MoveTo(next LegacySafetyStockGroupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy safety stock group %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacySafetyStockGroup) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *LegacySafetyStockGroup) WeightedLoad() float64 {
	return math.Round(float64(l.BatchSize)*l.Maximum*100) / 100
}

func (l *LegacySafetyStockGroup) Copy() *LegacySafetyStockGroup {
	return &LegacySafetyStockGroup{
		Code:      l.Code,
		Title:     l.Title,
		BatchSize: l.BatchSize,
		ShelfCode: l.ShelfCode,
		Archived:  l.Archived,
		Maximum:   l.Maximum,
		Status:    l.Status,
	}
}

func (l *LegacySafetyStockGroup) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacySafetyStockGroup starts a legacy safety stock group in status created.
func NewLegacySafetyStockGroup(code string, title string) *LegacySafetyStockGroup {
	return &LegacySafetyStockGroup{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		ShelfCode: "",
		Archived:  false,
		Maximum:   0.0,
		Status:    LegacySafetyStockGroupStatusCreated,
	}
}

// LegacySafetyStockGroupRule is a rule a legacy safety stock group must pass. Check returns its problems, or
// none.
type LegacySafetyStockGroupRule interface {
	Check(item *LegacySafetyStockGroup) []string
}

type LegacySafetyStockGroupArchivedGuardRule struct {
	Limit int
}

var _ LegacySafetyStockGroupRule = (*LegacySafetyStockGroupArchivedGuardRule)(nil)

func (l *LegacySafetyStockGroupArchivedGuardRule) Check(item *LegacySafetyStockGroup) []string {
	if item.Archived && item.BatchSize > l.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while archived", item.BatchSize, l.Limit)}
	}
	return []string{}
}

type LegacySafetyStockGroupCodeLengthRule struct {
	MaxLength int
}

var _ LegacySafetyStockGroupRule = (*LegacySafetyStockGroupCodeLengthRule)(nil)

func (l *LegacySafetyStockGroupCodeLengthRule) Check(item *LegacySafetyStockGroup) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacySafetyStockGroupTitleLengthRule struct {
	MaxLength int
}

var _ LegacySafetyStockGroupRule = (*LegacySafetyStockGroupTitleLengthRule)(nil)

func (l *LegacySafetyStockGroupTitleLengthRule) Check(item *LegacySafetyStockGroup) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacySafetyStockGroupCodePrefixRule struct {
	Prefix string
}

var _ LegacySafetyStockGroupRule = (*LegacySafetyStockGroupCodePrefixRule)(nil)

func (l *LegacySafetyStockGroupCodePrefixRule) Check(item *LegacySafetyStockGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacySafetyStockGroupRequiredTitleRule struct {
	Message string
}

var _ LegacySafetyStockGroupRule = (*LegacySafetyStockGroupRequiredTitleRule)(nil)

func (l *LegacySafetyStockGroupRequiredTitleRule) Check(item *LegacySafetyStockGroup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacySafetyStockGroupRequiredShelfCodeRule struct {
	Message string
}

var _ LegacySafetyStockGroupRule = (*LegacySafetyStockGroupRequiredShelfCodeRule)(nil)

func (l *LegacySafetyStockGroupRequiredShelfCodeRule) Check(item *LegacySafetyStockGroup) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacySafetyStockGroupValidator runs every rule of a legacy safety stock group.
type LegacySafetyStockGroupValidator struct {
	Rules []LegacySafetyStockGroupRule
}

func (l *LegacySafetyStockGroupValidator) Validate(item *LegacySafetyStockGroup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (l *LegacySafetyStockGroupValidator) RequireValid(item *LegacySafetyStockGroup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacySafetyStockGroupValidator) ValidateAll(items []*LegacySafetyStockGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacySafetyStockGroupValidator() *LegacySafetyStockGroupValidator {
	return &LegacySafetyStockGroupValidator{
		Rules: []LegacySafetyStockGroupRule{
			&LegacySafetyStockGroupArchivedGuardRule{Limit: 80},
			&LegacySafetyStockGroupCodeLengthRule{MaxLength: 120},
			&LegacySafetyStockGroupTitleLengthRule{MaxLength: 1000},
			&LegacySafetyStockGroupCodePrefixRule{Prefix: "Q"},
			&LegacySafetyStockGroupRequiredTitleRule{Message: "legacy safety stock group needs a value"},
			&LegacySafetyStockGroupRequiredShelfCodeRule{Message: "legacy safety stock group needs an entry"},
		},
	}
}

// LegacySafetyStockGroupModifier is one step of the legacy safety stock group calculation.
type LegacySafetyStockGroupModifier interface {
	Describe() string
	Adjust(item *LegacySafetyStockGroup, value float64) float64
}

type TitleLegacySafetyStockGroupAdjuster struct {
	Factors map[string]float64
}

var _ LegacySafetyStockGroupModifier = (*TitleLegacySafetyStockGroupAdjuster)(nil)

func (tlssga *TitleLegacySafetyStockGroupAdjuster) Describe() string {
	return "by title"
}

func (tlssga *TitleLegacySafetyStockGroupAdjuster) Adjust(item *LegacySafetyStockGroup, value float64) float64 {
	factor, ok := tlssga.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingLegacySafetyStockGroupAdjuster struct {
	Step float64
}

var _ LegacySafetyStockGroupModifier = (*RoundingLegacySafetyStockGroupAdjuster)(nil)

func (r *RoundingLegacySafetyStockGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacySafetyStockGroupAdjuster) Adjust(item *LegacySafetyStockGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLegacySafetyStockGroupAdjuster struct {
	Minimum float64
}

var _ LegacySafetyStockGroupModifier = (*MinimumLegacySafetyStockGroupAdjuster)(nil)

func (m *MinimumLegacySafetyStockGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacySafetyStockGroupAdjuster) Adjust(item *LegacySafetyStockGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LegacySafetyStockGroupEngine runs the legacy safety stock group steps in order and keeps a trace of each.
type LegacySafetyStockGroupEngine struct {
	Steps   []LegacySafetyStockGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacySafetyStockGroupEngine) Run(item *LegacySafetyStockGroup) float64 {
	current := item.WeightedLoad()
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

func (l *LegacySafetyStockGroupEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacySafetyStockGroupEngine) EvaluateAll(items []*LegacySafetyStockGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacySafetyStockGroupEngine() *LegacySafetyStockGroupEngine {
	return &LegacySafetyStockGroupEngine{
		Steps: []LegacySafetyStockGroupModifier{
			&TitleLegacySafetyStockGroupAdjuster{Factors: map[string]float64{"retail": 1.36}},
			&RoundingLegacySafetyStockGroupAdjuster{Step: 0.25},
			&MinimumLegacySafetyStockGroupAdjuster{Minimum: 13.1},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 52936.6,
	}
}

// ClassifyLegacySafetyStockGroup names the band a legacy safety stock group score falls in.
func ClassifyLegacySafetyStockGroup(score float64) string {
	if score < 42.7 {
		return "elevated"
	}
	if score < 87.9 {
		return "high"
	}
	if score < 90.0 {
		return "critical"
	}
	return "watch"
}

// ProbeLegacySafetyStockGroup runs the default retry policy against a probe that succeeds late.
func ProbeLegacySafetyStockGroup() int {
	policy := retry.DefaultPolicy("legacy-safety-stock-group")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeLegacySafetyStockGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
