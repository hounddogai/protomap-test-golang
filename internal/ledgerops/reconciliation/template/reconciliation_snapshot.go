package template

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationSnapshotStatus where a reconciliation snapshot is in its life cycle.
type ReconciliationSnapshotStatus string

const (
	ReconciliationSnapshotStatusRequested ReconciliationSnapshotStatus = "requested"
	ReconciliationSnapshotStatusGranted   ReconciliationSnapshotStatus = "granted"
	ReconciliationSnapshotStatusRevoked   ReconciliationSnapshotStatus = "revoked"
	ReconciliationSnapshotStatusExpired   ReconciliationSnapshotStatus = "expired"
)

// ReconciliationSnapshot is the record of a reconciliation snapshot and its current status.
type ReconciliationSnapshot struct {
	Code      string
	Label     string
	Name      string
	Locale    string
	Weight    float64
	Notes     string
	PromoCode string
	Rate      float64
	Priority  int
	Status    ReconciliationSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationSnapshot) IsTerminal() bool {
	switch r.Status {
	case ReconciliationSnapshotStatusExpired:
		return true
	}
	return false
}

func (r *ReconciliationSnapshot) CanMoveTo(next ReconciliationSnapshotStatus) bool {
	switch r.Status {
	case ReconciliationSnapshotStatusRequested:
		switch next {
		case ReconciliationSnapshotStatusGranted, ReconciliationSnapshotStatusExpired:
			return true
		}
		return false
	case ReconciliationSnapshotStatusGranted:
		switch next {
		case ReconciliationSnapshotStatusRevoked, ReconciliationSnapshotStatusExpired:
			return true
		}
		return false
	case ReconciliationSnapshotStatusRevoked:
		switch next {
		case ReconciliationSnapshotStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationSnapshot) MoveTo(next ReconciliationSnapshotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation snapshot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *ReconciliationSnapshot) WeightedVolume() float64 {
	return math.Round(float64(r.Priority)*r.Rate*100) / 100
}

func (r *ReconciliationSnapshot) Copy() *ReconciliationSnapshot {
	return &ReconciliationSnapshot{
		Code:      r.Code,
		Label:     r.Label,
		Name:      r.Name,
		Locale:    r.Locale,
		Weight:    r.Weight,
		Notes:     r.Notes,
		PromoCode: r.PromoCode,
		Rate:      r.Rate,
		Priority:  r.Priority,
		Status:    r.Status,
	}
}

func (r *ReconciliationSnapshot) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewReconciliationSnapshot starts a reconciliation snapshot in status requested.
func NewReconciliationSnapshot(code string, label string) *ReconciliationSnapshot {
	return &ReconciliationSnapshot{
		Code:      code,
		Label:     label,
		Name:      "",
		Locale:    "",
		Weight:    0.0,
		Notes:     "",
		PromoCode: "",
		Rate:      0.0,
		Priority:  0,
		Status:    ReconciliationSnapshotStatusRequested,
	}
}

// ReconciliationSnapshotRule is a rule a reconciliation snapshot must pass. Check returns its problems, or
// none.
type ReconciliationSnapshotRule interface {
	Check(item *ReconciliationSnapshot) []string
}

type ReconciliationSnapshotRequiredNameRule struct {
	Message string
}

var _ ReconciliationSnapshotRule = (*ReconciliationSnapshotRequiredNameRule)(nil)

func (r *ReconciliationSnapshotRequiredNameRule) Check(item *ReconciliationSnapshot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationSnapshotRule = (*ReconciliationSnapshotCodeLengthRule)(nil)

func (r *ReconciliationSnapshotCodeLengthRule) Check(item *ReconciliationSnapshot) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationSnapshotNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationSnapshotRule = (*ReconciliationSnapshotNameLengthRule)(nil)

func (r *ReconciliationSnapshotNameLengthRule) Check(item *ReconciliationSnapshot) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationSnapshotRateRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationSnapshotRule = (*ReconciliationSnapshotRateRangeRule)(nil)

func (r *ReconciliationSnapshotRateRangeRule) Check(item *ReconciliationSnapshot) []string {
	value := item.Rate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationSnapshotRequiredLocaleRule struct {
	Message string
}

var _ ReconciliationSnapshotRule = (*ReconciliationSnapshotRequiredLocaleRule)(nil)

func (r *ReconciliationSnapshotRequiredLocaleRule) Check(item *ReconciliationSnapshot) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationSnapshotValidator runs every rule of a reconciliation snapshot.
type ReconciliationSnapshotValidator struct {
	Rules []ReconciliationSnapshotRule
}

func (r *ReconciliationSnapshotValidator) Validate(item *ReconciliationSnapshot) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationSnapshotValidator) RequireValid(item *ReconciliationSnapshot) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationSnapshotValidator) ValidateAll(items []*ReconciliationSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationSnapshotValidator() *ReconciliationSnapshotValidator {
	return &ReconciliationSnapshotValidator{
		Rules: []ReconciliationSnapshotRule{
			&ReconciliationSnapshotRequiredNameRule{Message: "reconciliation snapshot needs this field"},
			&ReconciliationSnapshotCodeLengthRule{MaxLength: 64},
			&ReconciliationSnapshotNameLengthRule{MaxLength: 86400},
			&ReconciliationSnapshotRateRangeRule{Min: 5.1, Max: 2423.3},
			&ReconciliationSnapshotRequiredLocaleRule{Message: "reconciliation snapshot needs this field"},
		},
	}
}

// ReconciliationSnapshotAdjuster is one step of the reconciliation snapshot calculation.
type ReconciliationSnapshotAdjuster interface {
	Describe() string
	Adjust(item *ReconciliationSnapshot, value float64) float64
}

type CapReconciliationSnapshotAdjuster struct {
	Cap float64
}

var _ ReconciliationSnapshotAdjuster = (*CapReconciliationSnapshotAdjuster)(nil)

func (c *CapReconciliationSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationSnapshotAdjuster) Adjust(item *ReconciliationSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingReconciliationSnapshotAdjuster struct {
	Step float64
}

var _ ReconciliationSnapshotAdjuster = (*RoundingReconciliationSnapshotAdjuster)(nil)

func (r *RoundingReconciliationSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationSnapshotAdjuster) Adjust(item *ReconciliationSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedReconciliationSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationSnapshotAdjuster = (*FlaggedReconciliationSnapshotAdjuster)(nil)

func (f *FlaggedReconciliationSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationSnapshotAdjuster) Adjust(item *ReconciliationSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ReconciliationSnapshotEngine runs the reconciliation snapshot steps in order and keeps a trace of each.
type ReconciliationSnapshotEngine struct {
	Steps   []ReconciliationSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationSnapshotEngine) Evaluate(item *ReconciliationSnapshot) float64 {
	current := item.WeightedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *ReconciliationSnapshotEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationSnapshotEngine) EvaluateAll(items []*ReconciliationSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultReconciliationSnapshotEngine(flagsValue *flags.Registry) *ReconciliationSnapshotEngine {
	return &ReconciliationSnapshotEngine{
		Steps: []ReconciliationSnapshotAdjuster{
			&CapReconciliationSnapshotAdjuster{Cap: 45209.0},
			&RoundingReconciliationSnapshotAdjuster{Step: 5.0},
			&FlaggedReconciliationSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-snapshot-global",
				Percent: -4.3,
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 25856.1,
	}
}

// ReconciliationSnapshotView how screens and exports show a reconciliation snapshot.
type ReconciliationSnapshotView struct {
	Code         string
	LabelText    string
	Name         string
	Locale       string
	Weight       string
	Notes        string
	PromoCode    string
	RateText     string
	PriorityText string
	StatusLabel  string
}

func ToReconciliationSnapshotView(item *ReconciliationSnapshot) *ReconciliationSnapshotView {
	return &ReconciliationSnapshotView{
		Code:         item.Code,
		LabelText:    item.Label,
		Name:         text.Truncate(item.Name, 64),
		Locale:       item.Locale,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Notes:        item.Notes,
		PromoCode:    item.PromoCode,
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		PriorityText: strconv.Itoa(item.Priority),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationSnapshotViews(items []*ReconciliationSnapshot) []*ReconciliationSnapshotView {
	views := []*ReconciliationSnapshotView{}
	for _, item := range items {
		views = append(views, ToReconciliationSnapshotView(item))
	}
	return views
}

func SumReconciliationSnapshotView(view *ReconciliationSnapshotView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedWeight + parsedRate + float64(parsedPriority), nil
}

// ReconciliationSnapshotBudgetFit counts how many amounts fit in a budget of 14840.0, in order.
func ReconciliationSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14840.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeReconciliationSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ReconciliationSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeReconciliationSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationSnapshot() int {
	policy := retry.DefaultPolicy("reconciliation-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
