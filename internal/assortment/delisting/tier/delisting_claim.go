package tier

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingClaimStatus where a delisting claim is in its life cycle.
type DelistingClaimStatus string

const (
	DelistingClaimStatusDraft     DelistingClaimStatus = "draft"
	DelistingClaimStatusPending   DelistingClaimStatus = "pending"
	DelistingClaimStatusActive    DelistingClaimStatus = "active"
	DelistingClaimStatusSuspended DelistingClaimStatus = "suspended"
	DelistingClaimStatusClosed    DelistingClaimStatus = "closed"
)

// DelistingClaim is one delisting claim, with what the planners need to act on it.
type DelistingClaim struct {
	Code         string
	Name         string
	DiscountRate float64
	Notes        string
	Limit        int
	Revision     int
	Status       DelistingClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingClaim) IsTerminal() bool {
	switch d.Status {
	case DelistingClaimStatusClosed:
		return true
	}
	return false
}

func (d *DelistingClaim) CanMoveTo(next DelistingClaimStatus) bool {
	switch d.Status {
	case DelistingClaimStatusDraft:
		switch next {
		case DelistingClaimStatusPending, DelistingClaimStatusSuspended:
			return true
		}
		return false
	case DelistingClaimStatusPending:
		return next == DelistingClaimStatusSuspended
	case DelistingClaimStatusActive:
		return next == DelistingClaimStatusSuspended || next == DelistingClaimStatusClosed
	case DelistingClaimStatusSuspended:
		return next == DelistingClaimStatusClosed
	}
	return false
}

func (d *DelistingClaim) MoveTo(next DelistingClaimStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting claim %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DelistingClaim) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DelistingClaim) EffectiveTotal() float64 {
	return math.Round((d.DiscountRate+float64(d.Limit))*100) / 100
}

func (d *DelistingClaim) Copy() *DelistingClaim {
	return &DelistingClaim{
		Code:         d.Code,
		Name:         d.Name,
		DiscountRate: d.DiscountRate,
		Notes:        d.Notes,
		Limit:        d.Limit,
		Revision:     d.Revision,
		Status:       d.Status,
	}
}

func (d *DelistingClaim) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDelistingClaim starts a delisting claim in status draft.
func NewDelistingClaim(code string, name string) *DelistingClaim {
	return &DelistingClaim{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Notes:        "",
		Limit:        0,
		Revision:     0,
		Status:       DelistingClaimStatusDraft,
	}
}

// DelistingClaimRule is a rule a delisting claim must pass. Check returns its problems, or none.
type DelistingClaimRule interface {
	Check(item *DelistingClaim) []string
}

type DelistingClaimRequiredNameRule struct {
	Message string
}

var _ DelistingClaimRule = (*DelistingClaimRequiredNameRule)(nil)

func (d *DelistingClaimRequiredNameRule) Check(item *DelistingClaim) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingClaimRequiredNotesRule struct {
	Message string
}

var _ DelistingClaimRule = (*DelistingClaimRequiredNotesRule)(nil)

func (d *DelistingClaimRequiredNotesRule) Check(item *DelistingClaim) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingClaimCodePrefixRule struct {
	Prefix string
}

var _ DelistingClaimRule = (*DelistingClaimCodePrefixRule)(nil)

func (d *DelistingClaimCodePrefixRule) Check(item *DelistingClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DelistingClaimValidator runs every rule of a delisting claim.
type DelistingClaimValidator struct {
	Rules []DelistingClaimRule
}

func (d *DelistingClaimValidator) Validate(item *DelistingClaim) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingClaimValidator) RequireValid(item *DelistingClaim) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingClaimValidator) ValidateAll(items []*DelistingClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingClaimValidator() *DelistingClaimValidator {
	return &DelistingClaimValidator{
		Rules: []DelistingClaimRule{
			&DelistingClaimRequiredNameRule{Message: "delisting claim needs a value"},
			&DelistingClaimRequiredNotesRule{Message: "delisting claim needs this field"},
			&DelistingClaimCodePrefixRule{Prefix: "REF"},
		},
	}
}

// DelistingClaimStep is one step of the delisting claim calculation.
type DelistingClaimStep interface {
	Describe() string
	Adjust(item *DelistingClaim, value float64) float64
}

type CapDelistingClaimAdjuster struct {
	Cap float64
}

var _ DelistingClaimStep = (*CapDelistingClaimAdjuster)(nil)

func (c *CapDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDelistingClaimAdjuster) Adjust(item *DelistingClaim, value float64) float64 {
	return min(value, c.Cap)
}

type DelistingClaimLimitOffsetAdjuster struct {
	Weight float64
}

var _ DelistingClaimStep = (*DelistingClaimLimitOffsetAdjuster)(nil)

func (d *DelistingClaimLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", d.Weight)
}

func (d *DelistingClaimLimitOffsetAdjuster) Adjust(item *DelistingClaim, value float64) float64 {
	return value + float64(item.Limit)*d.Weight
}

type MinimumDelistingClaimAdjuster struct {
	Minimum float64
}

var _ DelistingClaimStep = (*MinimumDelistingClaimAdjuster)(nil)

func (m *MinimumDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingClaimAdjuster) Adjust(item *DelistingClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameDelistingClaimAdjuster struct {
	Factors map[string]float64
}

var _ DelistingClaimStep = (*NameDelistingClaimAdjuster)(nil)

func (n *NameDelistingClaimAdjuster) Describe() string {
	return "by name"
}

func (n *NameDelistingClaimAdjuster) Adjust(item *DelistingClaim, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedDelistingClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingClaimStep = (*FlaggedDelistingClaimAdjuster)(nil)

func (f *FlaggedDelistingClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingClaimAdjuster) Adjust(item *DelistingClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DelistingClaimEngine runs the delisting claim steps in order and keeps a trace of each.
type DelistingClaimEngine struct {
	Steps   []DelistingClaimStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingClaimEngine) Run(item *DelistingClaim) float64 {
	current := item.EffectiveTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingClaimEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingClaimEngine) EvaluateAll(items []*DelistingClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDelistingClaimEngine(flagsValue *flags.Registry) *DelistingClaimEngine {
	return &DelistingClaimEngine{
		Steps: []DelistingClaimStep{
			&CapDelistingClaimAdjuster{Cap: 7193.0},
			&DelistingClaimLimitOffsetAdjuster{Weight: 1.19},
			&MinimumDelistingClaimAdjuster{Minimum: 6.2},
			&NameDelistingClaimAdjuster{Factors: map[string]float64{"east": 1.17, "west": 0.74}},
			&FlaggedDelistingClaimAdjuster{Flags: flagsValue, Flag: "delisting-claim-batched", Percent: 8.2},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 62485.2,
	}
}

// DelistingClaimView how screens and exports show a delisting claim.
type DelistingClaimView struct {
	Code         string
	Name         string
	DiscountRate string
	Notes        string
	Limit        string
	RevisionText string
	StatusLabel  string
}

func ToDelistingClaimView(item *DelistingClaim) *DelistingClaimView {
	return &DelistingClaimView{
		Code:         item.Code,
		Name:         item.Name,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Notes:        text.Truncate(item.Notes, 80),
		Limit:        strconv.Itoa(item.Limit),
		RevisionText: strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingClaimViews(items []*DelistingClaim) []*DelistingClaimView {
	views := []*DelistingClaimView{}
	for _, item := range items {
		views = append(views, ToDelistingClaimView(item))
	}
	return views
}

func SumDelistingClaimView(view *DelistingClaimView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedDiscountRate + float64(parsedLimit) + float64(parsedRevision), nil
}

// DelistingClaimReport totals of delisting claims by name.
type DelistingClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingClaimReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingClaimReport(title string, items []*DelistingClaim, clockValue clock.Clock) *DelistingClaimReport {
	groups := collections.GroupBy(items, func(entry *DelistingClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingClaim) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingClaimBudgetFit counts how many amounts fit in a budget of 74468.0, in order.
func DelistingClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74468.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DelistingClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeDelistingClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DelistingClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
