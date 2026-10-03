// Package snapshot holds the rolling churn snapshot records of insights's churn work, and the rules, stores,
// and calculations around them.
package snapshot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingChurnSnapshotStatus where a rolling churn snapshot is in its life cycle.
type RollingChurnSnapshotStatus string

const (
	RollingChurnSnapshotStatusProposed  RollingChurnSnapshotStatus = "proposed"
	RollingChurnSnapshotStatusApproved  RollingChurnSnapshotStatus = "approved"
	RollingChurnSnapshotStatusRejected  RollingChurnSnapshotStatus = "rejected"
	RollingChurnSnapshotStatusWithdrawn RollingChurnSnapshotStatus = "withdrawn"
)

// RollingChurnSnapshot is a rolling churn snapshot as the churn team keeps it.
type RollingChurnSnapshot struct {
	Code         string
	Title        string
	Discount     float64
	Country      string
	ContactEmail string
	Limit        int
	Status       RollingChurnSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingChurnSnapshot) IsTerminal() bool {
	switch r.Status {
	case RollingChurnSnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingChurnSnapshot) CanMoveTo(next RollingChurnSnapshotStatus) bool {
	switch r.Status {
	case RollingChurnSnapshotStatusProposed:
		switch next {
		case RollingChurnSnapshotStatusRejected, RollingChurnSnapshotStatusWithdrawn:
			return true
		}
		return false
	case RollingChurnSnapshotStatusApproved:
		return next == RollingChurnSnapshotStatusRejected || next == RollingChurnSnapshotStatusWithdrawn
	case RollingChurnSnapshotStatusRejected:
		switch next {
		case RollingChurnSnapshotStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RollingChurnSnapshot) MoveTo(next RollingChurnSnapshotStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling churn snapshot %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingChurnSnapshot) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RollingChurnSnapshot) NetVolume() float64 {
	return math.Round((float64(r.Limit)+r.Discount)*100) / 100
}

func (r *RollingChurnSnapshot) Copy() *RollingChurnSnapshot {
	return &RollingChurnSnapshot{
		Code:         r.Code,
		Title:        r.Title,
		Discount:     r.Discount,
		Country:      r.Country,
		ContactEmail: r.ContactEmail,
		Limit:        r.Limit,
		Status:       r.Status,
	}
}

func (r *RollingChurnSnapshot) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRollingChurnSnapshot starts a rolling churn snapshot in status proposed.
func NewRollingChurnSnapshot(code string, title string) *RollingChurnSnapshot {
	return &RollingChurnSnapshot{
		Code:         code,
		Title:        title,
		Discount:     0.0,
		Country:      "",
		ContactEmail: "",
		Limit:        0,
		Status:       RollingChurnSnapshotStatusProposed,
	}
}

// RollingChurnSnapshotRule is a rule a rolling churn snapshot must pass. Check returns its problems, or none.
type RollingChurnSnapshotRule interface {
	Check(item *RollingChurnSnapshot) []string
}

type RollingChurnSnapshotContactEmailLengthRule struct {
	MaxLength int
}

var _ RollingChurnSnapshotRule = (*RollingChurnSnapshotContactEmailLengthRule)(nil)

func (r *RollingChurnSnapshotContactEmailLengthRule) Check(item *RollingChurnSnapshot) []string {
	size := len(item.ContactEmail)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingChurnSnapshotRequiredCodeRule struct {
	Message string
}

var _ RollingChurnSnapshotRule = (*RollingChurnSnapshotRequiredCodeRule)(nil)

func (r *RollingChurnSnapshotRequiredCodeRule) Check(item *RollingChurnSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingChurnSnapshotRequiredContactEmailRule struct {
	Message string
}

var _ RollingChurnSnapshotRule = (*RollingChurnSnapshotRequiredContactEmailRule)(nil)

func (r *RollingChurnSnapshotRequiredContactEmailRule) Check(item *RollingChurnSnapshot) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingChurnSnapshotRequiredTitleRule struct {
	Message string
}

var _ RollingChurnSnapshotRule = (*RollingChurnSnapshotRequiredTitleRule)(nil)

func (r *RollingChurnSnapshotRequiredTitleRule) Check(item *RollingChurnSnapshot) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingChurnSnapshotValidator runs every rule of a rolling churn snapshot.
type RollingChurnSnapshotValidator struct {
	Rules []RollingChurnSnapshotRule
}

func (r *RollingChurnSnapshotValidator) Validate(item *RollingChurnSnapshot) []string {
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

func (r *RollingChurnSnapshotValidator) RequireValid(item *RollingChurnSnapshot) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingChurnSnapshotValidator) ValidateAll(items []*RollingChurnSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingChurnSnapshotValidator() *RollingChurnSnapshotValidator {
	return &RollingChurnSnapshotValidator{
		Rules: []RollingChurnSnapshotRule{
			&RollingChurnSnapshotContactEmailLengthRule{MaxLength: 120},
			&RollingChurnSnapshotRequiredCodeRule{Message: "rolling churn snapshot needs this field"},
			&RollingChurnSnapshotRequiredContactEmailRule{Message: "rolling churn snapshot needs this field"},
			&RollingChurnSnapshotRequiredTitleRule{Message: "rolling churn snapshot needs a value"},
		},
	}
}

// RollingChurnSnapshotAdjuster is one step of the rolling churn snapshot calculation.
type RollingChurnSnapshotAdjuster interface {
	Describe() string
	Adjust(item *RollingChurnSnapshot, value float64) float64
}

type MinimumRollingChurnSnapshotAdjuster struct {
	Minimum float64
}

var _ RollingChurnSnapshotAdjuster = (*MinimumRollingChurnSnapshotAdjuster)(nil)

func (m *MinimumRollingChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingChurnSnapshotAdjuster) Adjust(item *RollingChurnSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentRollingChurnSnapshotAdjuster struct {
	Percent float64
}

var _ RollingChurnSnapshotAdjuster = (*PercentRollingChurnSnapshotAdjuster)(nil)

func (p *PercentRollingChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingChurnSnapshotAdjuster) Adjust(item *RollingChurnSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRollingChurnSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingChurnSnapshotAdjuster = (*TieredRollingChurnSnapshotAdjuster)(nil)

func (trcsa *TieredRollingChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcsa.Bounds))
}

func (trcsa *TieredRollingChurnSnapshotAdjuster) Adjust(item *RollingChurnSnapshot, value float64) float64 {
	for index := range len(trcsa.Bounds) {
		if value <= trcsa.Bounds[index] && index < len(trcsa.Rates) {
			return value * trcsa.Rates[index]
		}
	}
	return value
}

type CountryRollingChurnSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ RollingChurnSnapshotAdjuster = (*CountryRollingChurnSnapshotAdjuster)(nil)

func (c *CountryRollingChurnSnapshotAdjuster) Describe() string {
	return "by country"
}

func (c *CountryRollingChurnSnapshotAdjuster) Adjust(item *RollingChurnSnapshot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RollingChurnSnapshotDiscountOffsetAdjuster struct {
	Weight float64
}

var _ RollingChurnSnapshotAdjuster = (*RollingChurnSnapshotDiscountOffsetAdjuster)(nil)

func (r *RollingChurnSnapshotDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", r.Weight)
}

func (r *RollingChurnSnapshotDiscountOffsetAdjuster) Adjust(item *RollingChurnSnapshot, value float64) float64 {
	return value + item.Discount*r.Weight
}

type CapRollingChurnSnapshotAdjuster struct {
	Cap float64
}

var _ RollingChurnSnapshotAdjuster = (*CapRollingChurnSnapshotAdjuster)(nil)

func (c *CapRollingChurnSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingChurnSnapshotAdjuster) Adjust(item *RollingChurnSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

// RollingChurnSnapshotEngine runs the rolling churn snapshot steps in order and keeps a trace of each.
type RollingChurnSnapshotEngine struct {
	Steps   []RollingChurnSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingChurnSnapshotEngine) Run(item *RollingChurnSnapshot) float64 {
	current := item.NetVolume()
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

func (r *RollingChurnSnapshotEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingChurnSnapshotEngine) EvaluateAll(items []*RollingChurnSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRollingChurnSnapshotEngine() *RollingChurnSnapshotEngine {
	return &RollingChurnSnapshotEngine{
		Steps: []RollingChurnSnapshotAdjuster{
			&MinimumRollingChurnSnapshotAdjuster{Minimum: 40.0},
			&PercentRollingChurnSnapshotAdjuster{Percent: -15.7},
			&TieredRollingChurnSnapshotAdjuster{Bounds: []float64{5504.0, 5609.0}, Rates: []float64{0.93, 0.82}},
			&CountryRollingChurnSnapshotAdjuster{
				Factors: map[string]float64{"central": 1.13, "east": 0.89, "north": 0.84},
			},
			&RollingChurnSnapshotDiscountOffsetAdjuster{Weight: 0.7},
			&CapRollingChurnSnapshotAdjuster{Cap: 13535.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 5441.6,
	}
}

// RollingChurnSnapshotView how screens and exports show a rolling churn snapshot.
type RollingChurnSnapshotView struct {
	Code             string
	TitleText        string
	Discount         string
	CountryText      string
	ContactEmailText string
	LimitText        string
	StatusLabel      string
}

func ToRollingChurnSnapshotView(item *RollingChurnSnapshot) *RollingChurnSnapshotView {
	return &RollingChurnSnapshotView{
		Code:             item.Code,
		TitleText:        item.Title,
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CountryText:      text.Truncate(item.Country, 40),
		ContactEmailText: item.ContactEmail,
		LimitText:        strconv.Itoa(item.Limit),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRollingChurnSnapshotViews(items []*RollingChurnSnapshot) []*RollingChurnSnapshotView {
	views := []*RollingChurnSnapshotView{}
	for _, item := range items {
		views = append(views, ToRollingChurnSnapshotView(item))
	}
	return views
}

func SumRollingChurnSnapshotView(view *RollingChurnSnapshotView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedDiscount + float64(parsedLimit), nil
}

func MergeRollingChurnSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyRollingChurnSnapshot names the band a rolling churn snapshot score falls in.
func ClassifyRollingChurnSnapshot(score float64) string {
	if score < 5.9 {
		return "high"
	}
	if score < 9.1 {
		return "watch"
	}
	if score < 22.1 {
		return "medium"
	}
	if score < 82.1 {
		return "ok"
	}
	return "minimal"
}

func RollingChurnSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
