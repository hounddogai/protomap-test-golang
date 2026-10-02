package tier

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationClaimStatus where a reconciliation claim is in its life cycle.
type ReconciliationClaimStatus string

const (
	ReconciliationClaimStatusNew     ReconciliationClaimStatus = "new"
	ReconciliationClaimStatusQueued  ReconciliationClaimStatus = "queued"
	ReconciliationClaimStatusRunning ReconciliationClaimStatus = "running"
	ReconciliationClaimStatusDone    ReconciliationClaimStatus = "done"
	ReconciliationClaimStatusFailed  ReconciliationClaimStatus = "failed"
)

// ReconciliationClaim is a reconciliation claim. Its code is unique within a tenant.
type ReconciliationClaim struct {
	Code        string
	Name        string
	CreatedAt   int
	Notes       string
	Discount    float64
	ExternalRef string
	ShelfCode   string
	Version     int
	Margin      float64
	Retries     int
	Pinned      bool
	Status      ReconciliationClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationClaim) IsTerminal() bool {
	switch r.Status {
	case ReconciliationClaimStatusFailed:
		return true
	}
	return false
}

func (r *ReconciliationClaim) CanMoveTo(next ReconciliationClaimStatus) bool {
	switch r.Status {
	case ReconciliationClaimStatusNew:
		switch next {
		case ReconciliationClaimStatusQueued:
			return true
		}
		return false
	case ReconciliationClaimStatusQueued:
		return next == ReconciliationClaimStatusRunning || next == ReconciliationClaimStatusDone
	case ReconciliationClaimStatusRunning:
		switch next {
		case ReconciliationClaimStatusFailed:
			return true
		}
		return false
	case ReconciliationClaimStatusDone:
		return next == ReconciliationClaimStatusFailed
	}
	return false
}

func (r *ReconciliationClaim) MoveTo(next ReconciliationClaimStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation claim %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	r.Version += 1
	return nil
}

func (r *ReconciliationClaim) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *ReconciliationClaim) EffectiveExposure() float64 {
	return math.Round((float64(r.Retries)-r.Discount)*100) / 100
}

func (r *ReconciliationClaim) Copy() *ReconciliationClaim {
	return &ReconciliationClaim{
		Code:        r.Code,
		Name:        r.Name,
		CreatedAt:   r.CreatedAt,
		Notes:       r.Notes,
		Discount:    r.Discount,
		ExternalRef: r.ExternalRef,
		ShelfCode:   r.ShelfCode,
		Version:     r.Version,
		Margin:      r.Margin,
		Retries:     r.Retries,
		Pinned:      r.Pinned,
		Status:      r.Status,
	}
}

func (r *ReconciliationClaim) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationClaim starts a reconciliation claim in status new.
func NewReconciliationClaim(code string, name string) *ReconciliationClaim {
	return &ReconciliationClaim{
		Code:        code,
		Name:        name,
		CreatedAt:   0,
		Notes:       "",
		Discount:    0.0,
		ExternalRef: "",
		ShelfCode:   "",
		Version:     0,
		Margin:      0.0,
		Retries:     0,
		Pinned:      false,
		Status:      ReconciliationClaimStatusNew,
	}
}

// ReconciliationClaimRule is a rule a reconciliation claim must pass. Check returns its problems, or none.
type ReconciliationClaimRule interface {
	Check(item *ReconciliationClaim) []string
}

type ReconciliationClaimRequiredNotesRule struct {
	Message string
}

var _ ReconciliationClaimRule = (*ReconciliationClaimRequiredNotesRule)(nil)

func (r *ReconciliationClaimRequiredNotesRule) Check(item *ReconciliationClaim) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationClaimMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationClaimRule = (*ReconciliationClaimMarginRangeRule)(nil)

func (r *ReconciliationClaimMarginRangeRule) Check(item *ReconciliationClaim) []string {
	value := item.Margin
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationClaimVersionRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationClaimRule = (*ReconciliationClaimVersionRangeRule)(nil)

func (r *ReconciliationClaimVersionRangeRule) Check(item *ReconciliationClaim) []string {
	value := item.Version
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationClaimAllowedShelfCodeRule struct {
	Allowed []string
}

var _ ReconciliationClaimRule = (*ReconciliationClaimAllowedShelfCodeRule)(nil)

func (r *ReconciliationClaimAllowedShelfCodeRule) Check(item *ReconciliationClaim) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is expired", item.ShelfCode)}
	}
	return []string{}
}

type ReconciliationClaimCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationClaimRule = (*ReconciliationClaimCodeLengthRule)(nil)

func (r *ReconciliationClaimCodeLengthRule) Check(item *ReconciliationClaim) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// ReconciliationClaimValidator runs every rule of a reconciliation claim.
type ReconciliationClaimValidator struct {
	Rules []ReconciliationClaimRule
}

func (r *ReconciliationClaimValidator) Validate(item *ReconciliationClaim) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationClaimValidator) RequireValid(item *ReconciliationClaim) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationClaimValidator) ValidateAll(items []*ReconciliationClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationClaimValidator() *ReconciliationClaimValidator {
	return &ReconciliationClaimValidator{
		Rules: []ReconciliationClaimRule{
			&ReconciliationClaimRequiredNotesRule{Message: "reconciliation claim needs a value"},
			&ReconciliationClaimMarginRangeRule{Min: 3.4, Max: 822.7},
			&ReconciliationClaimVersionRangeRule{Min: 120, Max: 255},
			&ReconciliationClaimAllowedShelfCodeRule{Allowed: []string{}},
			&ReconciliationClaimCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ReconciliationClaimStep is one step of the reconciliation claim calculation.
type ReconciliationClaimStep interface {
	Describe() string
	Adjust(item *ReconciliationClaim, value float64) float64
}

type NameReconciliationClaimAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationClaimStep = (*NameReconciliationClaimAdjuster)(nil)

func (n *NameReconciliationClaimAdjuster) Describe() string {
	return "by name"
}

func (n *NameReconciliationClaimAdjuster) Adjust(item *ReconciliationClaim, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumReconciliationClaimAdjuster struct {
	Minimum float64
}

var _ ReconciliationClaimStep = (*MinimumReconciliationClaimAdjuster)(nil)

func (m *MinimumReconciliationClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationClaimAdjuster) Adjust(item *ReconciliationClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentReconciliationClaimAdjuster struct {
	Percent float64
}

var _ ReconciliationClaimStep = (*PercentReconciliationClaimAdjuster)(nil)

func (p *PercentReconciliationClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationClaimAdjuster) Adjust(item *ReconciliationClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapReconciliationClaimAdjuster struct {
	Cap float64
}

var _ ReconciliationClaimStep = (*CapReconciliationClaimAdjuster)(nil)

func (c *CapReconciliationClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationClaimAdjuster) Adjust(item *ReconciliationClaim, value float64) float64 {
	return min(value, c.Cap)
}

type TieredReconciliationClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationClaimStep = (*TieredReconciliationClaimAdjuster)(nil)

func (trca *TieredReconciliationClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trca.Bounds))
}

func (trca *TieredReconciliationClaimAdjuster) Adjust(item *ReconciliationClaim, value float64) float64 {
	for index := range len(trca.Bounds) {
		if value <= trca.Bounds[index] && index < len(trca.Rates) {
			return value * trca.Rates[index]
		}
	}
	return value
}

type RoundingReconciliationClaimAdjuster struct {
	Step float64
}

var _ ReconciliationClaimStep = (*RoundingReconciliationClaimAdjuster)(nil)

func (r *RoundingReconciliationClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationClaimAdjuster) Adjust(item *ReconciliationClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ReconciliationClaimEngine runs the reconciliation claim steps in order and keeps a trace of each.
type ReconciliationClaimEngine struct {
	Steps   []ReconciliationClaimStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationClaimEngine) Compute(item *ReconciliationClaim) float64 {
	current := item.EffectiveExposure()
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

func (r *ReconciliationClaimEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationClaimEngine) EvaluateAll(items []*ReconciliationClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultReconciliationClaimEngine() *ReconciliationClaimEngine {
	return &ReconciliationClaimEngine{
		Steps: []ReconciliationClaimStep{
			&NameReconciliationClaimAdjuster{Factors: map[string]float64{"retail": 0.75}},
			&MinimumReconciliationClaimAdjuster{Minimum: 47.7},
			&PercentReconciliationClaimAdjuster{Percent: -3.3},
			&CapReconciliationClaimAdjuster{Cap: 44385.0},
			&TieredReconciliationClaimAdjuster{Bounds: []float64{4607.0, 6672.0}, Rates: []float64{0.96, 0.84}},
			&RoundingReconciliationClaimAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 9286.1,
	}
}

// ReconciliationClaimReport totals of reconciliation claims by name.
type ReconciliationClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationClaimReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationClaimReport(title string, items []*ReconciliationClaim, clockValue clock.Clock) *ReconciliationClaimReport {
	groups := collections.GroupBy(items, func(entry *ReconciliationClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ReconciliationClaim) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ReconciliationClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeReconciliationClaim runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationClaim() int {
	policy := retry.DefaultPolicy("reconciliation-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ReconciliationClaimBudgetFit counts how many amounts fit in a budget of 40713.0, in order.
func ReconciliationClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40713.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
