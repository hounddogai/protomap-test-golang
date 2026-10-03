package notice

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferAllocationStatus where a transfer allocation is in its life cycle.
type TransferAllocationStatus string

const (
	TransferAllocationStatusPlanned    TransferAllocationStatus = "planned"
	TransferAllocationStatusScheduled  TransferAllocationStatus = "scheduled"
	TransferAllocationStatusInProgress TransferAllocationStatus = "in_progress"
	TransferAllocationStatusCompleted  TransferAllocationStatus = "completed"
	TransferAllocationStatusCancelled  TransferAllocationStatus = "cancelled"
)

// TransferAllocation is the record of a transfer allocation and its current status.
type TransferAllocation struct {
	Code     string
	Name     string
	Version  int
	Ratio    float64
	Reviewer string
	Status   TransferAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ta *TransferAllocation) IsTerminal() bool {
	switch ta.Status {
	case TransferAllocationStatusCancelled:
		return true
	}
	return false
}

func (ta *TransferAllocation) CanMoveTo(next TransferAllocationStatus) bool {
	switch ta.Status {
	case TransferAllocationStatusPlanned:
		switch next {
		case TransferAllocationStatusInProgress, TransferAllocationStatusCancelled:
			return true
		}
		return false
	case TransferAllocationStatusScheduled:
		switch next {
		case TransferAllocationStatusInProgress:
			return true
		}
		return false
	case TransferAllocationStatusInProgress:
		return next == TransferAllocationStatusCompleted || next == TransferAllocationStatusCancelled
	case TransferAllocationStatusCompleted:
		return next == TransferAllocationStatusCancelled
	}
	return false
}

func (ta *TransferAllocation) MoveTo(next TransferAllocationStatus) error {
	if !ta.CanMoveTo(next) {
		return fmt.Errorf("transfer allocation %v cannot move from %v to %v", ta.Code, ta.Status, next)
	}
	ta.Status = next
	ta.Version += 1
	return nil
}

func (ta *TransferAllocation) Label() string {
	return fmt.Sprintf("%v / %v", ta.Code, ta.Name)
}

func (ta *TransferAllocation) ProjectedExposure() float64 {
	return math.Round(ta.Ratio*float64(ta.Version)*100) / 100
}

func (ta *TransferAllocation) Copy() *TransferAllocation {
	return &TransferAllocation{
		Code:     ta.Code,
		Name:     ta.Name,
		Version:  ta.Version,
		Ratio:    ta.Ratio,
		Reviewer: ta.Reviewer,
		Status:   ta.Status,
	}
}

func (ta *TransferAllocation) GroupKey() string {
	return text.Normalize(ta.Name)
}

// NewTransferAllocation starts a transfer allocation in status planned.
func NewTransferAllocation(code string, name string) *TransferAllocation {
	return &TransferAllocation{
		Code:     code,
		Name:     name,
		Version:  0,
		Ratio:    0.0,
		Reviewer: "",
		Status:   TransferAllocationStatusPlanned,
	}
}

// TransferAllocationRule is a rule a transfer allocation must pass. Check returns its problems, or none.
type TransferAllocationRule interface {
	Check(item *TransferAllocation) []string
}

type TransferAllocationRatioRangeRule struct {
	Min float64
	Max float64
}

var _ TransferAllocationRule = (*TransferAllocationRatioRangeRule)(nil)

func (tarrr *TransferAllocationRatioRangeRule) Check(item *TransferAllocation) []string {
	value := item.Ratio
	if value < tarrr.Min || value > tarrr.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, tarrr.Min, tarrr.Max)}
	}
	return []string{}
}

type TransferAllocationVersionRangeRule struct {
	Min int
	Max int
}

var _ TransferAllocationRule = (*TransferAllocationVersionRangeRule)(nil)

func (tavrr *TransferAllocationVersionRangeRule) Check(item *TransferAllocation) []string {
	value := item.Version
	problems := []string{}
	if value < tavrr.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, tavrr.Min))
	}
	if value > tavrr.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, tavrr.Max))
	}
	return problems
}

type TransferAllocationReviewerLengthRule struct {
	MaxLength int
}

var _ TransferAllocationRule = (*TransferAllocationReviewerLengthRule)(nil)

func (tarlr *TransferAllocationReviewerLengthRule) Check(item *TransferAllocation) []string {
	size := len(item.Reviewer)
	if size > tarlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, tarlr.MaxLength)}
	}
	return []string{}
}

type TransferAllocationAllowedCodeRule struct {
	Allowed []string
}

var _ TransferAllocationRule = (*TransferAllocationAllowedCodeRule)(nil)

func (taacr *TransferAllocationAllowedCodeRule) Check(item *TransferAllocation) []string {
	if len(taacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(taacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type TransferAllocationRequiredReviewerRule struct {
	Message string
}

var _ TransferAllocationRule = (*TransferAllocationRequiredReviewerRule)(nil)

func (tarrr *TransferAllocationRequiredReviewerRule) Check(item *TransferAllocation) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{tarrr.Message}
	}
	return []string{}
}

// TransferAllocationValidator runs every rule of a transfer allocation.
type TransferAllocationValidator struct {
	Rules []TransferAllocationRule
}

func (tav *TransferAllocationValidator) Validate(item *TransferAllocation) []string {
	problems := []string{}
	for _, rule := range tav.Rules {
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

func (tav *TransferAllocationValidator) RequireValid(item *TransferAllocation) error {
	problems := tav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tav *TransferAllocationValidator) ValidateAll(items []*TransferAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferAllocationValidator() *TransferAllocationValidator {
	return &TransferAllocationValidator{
		Rules: []TransferAllocationRule{
			&TransferAllocationRatioRangeRule{Min: 9.1, Max: 2422.8},
			&TransferAllocationVersionRangeRule{Min: 80, Max: 1000},
			&TransferAllocationReviewerLengthRule{MaxLength: 3600},
			&TransferAllocationAllowedCodeRule{Allowed: []string{}},
			&TransferAllocationRequiredReviewerRule{Message: "transfer allocation needs a value"},
		},
	}
}

// TransferAllocationModifier is one step of the transfer allocation calculation.
type TransferAllocationModifier interface {
	Describe() string
	Adjust(item *TransferAllocation, value float64) float64
}

type PercentTransferAllocationAdjuster struct {
	Percent float64
}

var _ TransferAllocationModifier = (*PercentTransferAllocationAdjuster)(nil)

func (p *PercentTransferAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferAllocationAdjuster) Adjust(item *TransferAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapTransferAllocationAdjuster struct {
	Cap float64
}

var _ TransferAllocationModifier = (*CapTransferAllocationAdjuster)(nil)

func (c *CapTransferAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferAllocationAdjuster) Adjust(item *TransferAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingTransferAllocationAdjuster struct {
	Step float64
}

var _ TransferAllocationModifier = (*RoundingTransferAllocationAdjuster)(nil)

func (r *RoundingTransferAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferAllocationAdjuster) Adjust(item *TransferAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TransferAllocationEngine runs the transfer allocation steps in order and keeps a trace of each.
type TransferAllocationEngine struct {
	Steps   []TransferAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tae *TransferAllocationEngine) Price(item *TransferAllocation) float64 {
	current := item.ProjectedExposure()
	tae.Trace = []string{}
	for index := range len(tae.Steps) {
		step := tae.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tae.Trace = append(tae.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tae.Floor {
		return tae.Floor
	}
	if current > tae.Ceiling {
		return tae.Ceiling
	}
	return current
}

func (tae *TransferAllocationEngine) Explain() string {
	return strings.Join(tae.Trace, "\n")
}

func (tae *TransferAllocationEngine) EvaluateAll(items []*TransferAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tae.Price(item)
	}
	return results
}

func DefaultTransferAllocationEngine() *TransferAllocationEngine {
	return &TransferAllocationEngine{
		Steps: []TransferAllocationModifier{
			&PercentTransferAllocationAdjuster{Percent: 4.6},
			&CapTransferAllocationAdjuster{Cap: 9866.0},
			&RoundingTransferAllocationAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 11135.4,
	}
}

// TransferAllocationView how screens and exports show a transfer allocation.
type TransferAllocationView struct {
	Code        string
	Name        string
	VersionText string
	RatioText   string
	Reviewer    string
	StatusLabel string
}

func ToTransferAllocationView(item *TransferAllocation) *TransferAllocationView {
	return &TransferAllocationView{
		Code:        text.Truncate(item.Code, 120),
		Name:        item.Name,
		VersionText: strconv.Itoa(item.Version),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Reviewer:    item.Reviewer,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTransferAllocationViews(items []*TransferAllocation) []*TransferAllocationView {
	views := []*TransferAllocationView{}
	for _, item := range items {
		views = append(views, ToTransferAllocationView(item))
	}
	return views
}

func SumTransferAllocationView(view *TransferAllocationView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedVersion) + parsedRatio, nil
}

// TransferAllocationReport totals of transfer allocations by name.
type TransferAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tar *TransferAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tar.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tar.Totals[key] })
	return collections.Take(ranked, count)
}

func (tar *TransferAllocationReport) Render() string {
	tableValue := table.NewTable(tar.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tar.Totals)) {
		total := tar.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tar.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferAllocationReport(title string, items []*TransferAllocation, clockValue clock.Clock) *TransferAllocationReport {
	groups := collections.GroupBy(items, func(entry *TransferAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferAllocation) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func TransferAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func TransferAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
