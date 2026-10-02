package reservation

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferSummaryStatus where a transfer summary is in its life cycle.
type TransferSummaryStatus string

const (
	TransferSummaryStatusDraft     TransferSummaryStatus = "draft"
	TransferSummaryStatusPending   TransferSummaryStatus = "pending"
	TransferSummaryStatusActive    TransferSummaryStatus = "active"
	TransferSummaryStatusSuspended TransferSummaryStatus = "suspended"
	TransferSummaryStatusClosed    TransferSummaryStatus = "closed"
)

// TransferSummary is one transfer summary, with what the planners need to act on it.
type TransferSummary struct {
	Code     string
	Title    string
	StoreID  string
	Reviewer string
	Revision int
	Retries  int
	Minimum  float64
	Segment  string
	Quantity int
	StartsAt int
	Amount   float64
	Status   TransferSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TransferSummary) IsTerminal() bool {
	switch ts.Status {
	case TransferSummaryStatusClosed:
		return true
	}
	return false
}

func (ts *TransferSummary) CanMoveTo(next TransferSummaryStatus) bool {
	switch ts.Status {
	case TransferSummaryStatusDraft:
		return next == TransferSummaryStatusPending
	case TransferSummaryStatusPending:
		return next == TransferSummaryStatusSuspended
	case TransferSummaryStatusActive:
		return next == TransferSummaryStatusSuspended || next == TransferSummaryStatusClosed
	case TransferSummaryStatusSuspended:
		switch next {
		case TransferSummaryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (ts *TransferSummary) MoveTo(next TransferSummaryStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("transfer summary %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	ts.StartsAt = int(time.Now().Unix())
	ts.Revision += 1
	return nil
}

func (ts *TransferSummary) Label() string {
	return fmt.Sprintf("%v (%v)", ts.Code, ts.Title)
}

func (ts *TransferSummary) AdjustedLoad() float64 {
	return math.Round((float64(ts.Quantity)-float64(ts.StartsAt))*100) / 100
}

func (ts *TransferSummary) Copy() *TransferSummary {
	return &TransferSummary{
		Code:     ts.Code,
		Title:    ts.Title,
		StoreID:  ts.StoreID,
		Reviewer: ts.Reviewer,
		Revision: ts.Revision,
		Retries:  ts.Retries,
		Minimum:  ts.Minimum,
		Segment:  ts.Segment,
		Quantity: ts.Quantity,
		StartsAt: ts.StartsAt,
		Amount:   ts.Amount,
		Status:   ts.Status,
	}
}

func (ts *TransferSummary) GroupKey() string {
	return text.Normalize(ts.Segment)
}

// NewTransferSummary starts a transfer summary in status draft.
func NewTransferSummary(code string, title string) *TransferSummary {
	return &TransferSummary{
		Code:     code,
		Title:    title,
		StoreID:  "",
		Reviewer: "",
		Revision: 0,
		Retries:  0,
		Minimum:  0.0,
		Segment:  "",
		Quantity: 0,
		StartsAt: 0,
		Amount:   0.0,
		Status:   TransferSummaryStatusDraft,
	}
}

// TransferSummaryRule is a rule a transfer summary must pass. Check returns its problems, or none.
type TransferSummaryRule interface {
	Check(item *TransferSummary) []string
}

type TransferSummaryRequiredTitleRule struct {
	Message string
}

var _ TransferSummaryRule = (*TransferSummaryRequiredTitleRule)(nil)

func (tsrtr *TransferSummaryRequiredTitleRule) Check(item *TransferSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tsrtr.Message}
	}
	return []string{}
}

type TransferSummaryReviewerLengthRule struct {
	MaxLength int
}

var _ TransferSummaryRule = (*TransferSummaryReviewerLengthRule)(nil)

func (tsrlr *TransferSummaryReviewerLengthRule) Check(item *TransferSummary) []string {
	size := len(item.Reviewer)
	if size > tsrlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, tsrlr.MaxLength)}
	}
	return []string{}
}

type TransferSummaryCodeLengthRule struct {
	MaxLength int
}

var _ TransferSummaryRule = (*TransferSummaryCodeLengthRule)(nil)

func (tsclr *TransferSummaryCodeLengthRule) Check(item *TransferSummary) []string {
	size := len(item.Code)
	if size > tsclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tsclr.MaxLength)}
	}
	return []string{}
}

type TransferSummaryRequiredStoreIDRule struct {
	Message string
}

var _ TransferSummaryRule = (*TransferSummaryRequiredStoreIDRule)(nil)

func (tsrsir *TransferSummaryRequiredStoreIDRule) Check(item *TransferSummary) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{tsrsir.Message}
	}
	return []string{}
}

type TransferSummaryQuantityRangeRule struct {
	Min int
	Max int
}

var _ TransferSummaryRule = (*TransferSummaryQuantityRangeRule)(nil)

func (tsqrr *TransferSummaryQuantityRangeRule) Check(item *TransferSummary) []string {
	value := item.Quantity
	problems := []string{}
	if value < tsqrr.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, tsqrr.Min))
	}
	if value > tsqrr.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, tsqrr.Max))
	}
	return problems
}

type TransferSummaryTitleLengthRule struct {
	MaxLength int
}

var _ TransferSummaryRule = (*TransferSummaryTitleLengthRule)(nil)

func (tstlr *TransferSummaryTitleLengthRule) Check(item *TransferSummary) []string {
	size := len(item.Title)
	if size > tstlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tstlr.MaxLength)}
	}
	return []string{}
}

// TransferSummaryValidator runs every rule of a transfer summary.
type TransferSummaryValidator struct {
	Rules []TransferSummaryRule
}

func (tsv *TransferSummaryValidator) Validate(item *TransferSummary) []string {
	problems := []string{}
	for _, rule := range tsv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tsv *TransferSummaryValidator) RequireValid(item *TransferSummary) error {
	problems := tsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsv *TransferSummaryValidator) ValidateAll(items []*TransferSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferSummaryValidator() *TransferSummaryValidator {
	return &TransferSummaryValidator{
		Rules: []TransferSummaryRule{
			&TransferSummaryRequiredTitleRule{Message: "transfer summary needs a value"},
			&TransferSummaryReviewerLengthRule{MaxLength: 1000},
			&TransferSummaryCodeLengthRule{MaxLength: 86400},
			&TransferSummaryRequiredStoreIDRule{Message: "transfer summary needs an entry"},
			&TransferSummaryQuantityRangeRule{Min: 80, Max: 120},
			&TransferSummaryTitleLengthRule{MaxLength: 32},
		},
	}
}

// TransferSummaryAdjuster is one step of the transfer summary calculation.
type TransferSummaryAdjuster interface {
	Describe() string
	Adjust(item *TransferSummary, value float64) float64
}

type TieredTransferSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferSummaryAdjuster = (*TieredTransferSummaryAdjuster)(nil)

func (ttsa *TieredTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttsa.Bounds))
}

func (ttsa *TieredTransferSummaryAdjuster) Adjust(item *TransferSummary, value float64) float64 {
	for index := range len(ttsa.Bounds) {
		if value <= ttsa.Bounds[index] && index < len(ttsa.Rates) {
			return value * ttsa.Rates[index]
		}
	}
	return value
}

type SegmentTransferSummaryAdjuster struct {
	Factors map[string]float64
}

var _ TransferSummaryAdjuster = (*SegmentTransferSummaryAdjuster)(nil)

func (s *SegmentTransferSummaryAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentTransferSummaryAdjuster) Adjust(item *TransferSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingTransferSummaryAdjuster struct {
	Step float64
}

var _ TransferSummaryAdjuster = (*RoundingTransferSummaryAdjuster)(nil)

func (r *RoundingTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferSummaryAdjuster) Adjust(item *TransferSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedTransferSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferSummaryAdjuster = (*FlaggedTransferSummaryAdjuster)(nil)

func (f *FlaggedTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferSummaryAdjuster) Adjust(item *TransferSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentTransferSummaryAdjuster struct {
	Percent float64
}

var _ TransferSummaryAdjuster = (*PercentTransferSummaryAdjuster)(nil)

func (p *PercentTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferSummaryAdjuster) Adjust(item *TransferSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumTransferSummaryAdjuster struct {
	Minimum float64
}

var _ TransferSummaryAdjuster = (*MinimumTransferSummaryAdjuster)(nil)

func (m *MinimumTransferSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferSummaryAdjuster) Adjust(item *TransferSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// TransferSummaryEngine runs the transfer summary steps in order and keeps a trace of each.
type TransferSummaryEngine struct {
	Steps   []TransferSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tse *TransferSummaryEngine) Compute(item *TransferSummary) float64 {
	current := item.AdjustedLoad()
	tse.Trace = []string{}
	for index := range len(tse.Steps) {
		step := tse.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tse.Trace = append(tse.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tse.Floor {
		return tse.Floor
	}
	if current > tse.Ceiling {
		return tse.Ceiling
	}
	return current
}

func (tse *TransferSummaryEngine) Explain() string {
	return strings.Join(tse.Trace, "\n")
}

func (tse *TransferSummaryEngine) EvaluateAll(items []*TransferSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tse.Compute(item)
	}
	return results
}

func DefaultTransferSummaryEngine(flagsValue *flags.Registry) *TransferSummaryEngine {
	return &TransferSummaryEngine{
		Steps: []TransferSummaryAdjuster{
			&TieredTransferSummaryAdjuster{
				Bounds: []float64{1940.0, 4499.0, 8015.0, 8484.0},
				Rates:  []float64{0.98, 0.91, 1.12, 0.82},
			},
			&SegmentTransferSummaryAdjuster{Factors: map[string]float64{"online": 0.72, "north": 0.81}},
			&RoundingTransferSummaryAdjuster{Step: 5.0},
			&FlaggedTransferSummaryAdjuster{Flags: flagsValue, Flag: "transfer-summary-seasonal", Percent: -9.4},
			&PercentTransferSummaryAdjuster{Percent: 18.1},
			&MinimumTransferSummaryAdjuster{Minimum: 9.9},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 32010.2,
	}
}

// ProbeTransferSummary runs the default retry policy against a probe that succeeds late.
func ProbeTransferSummary() int {
	policy := retry.DefaultPolicy("transfer-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TransferSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func TransferSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func TransferSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
