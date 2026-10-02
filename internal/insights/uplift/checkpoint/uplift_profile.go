package checkpoint

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftProfileStatus where a uplift profile is in its life cycle.
type UpliftProfileStatus string

const (
	UpliftProfileStatusPlanned    UpliftProfileStatus = "planned"
	UpliftProfileStatusScheduled  UpliftProfileStatus = "scheduled"
	UpliftProfileStatusInProgress UpliftProfileStatus = "in_progress"
	UpliftProfileStatusCompleted  UpliftProfileStatus = "completed"
	UpliftProfileStatusCancelled  UpliftProfileStatus = "cancelled"
)

// UpliftProfile is a uplift profile. Its code is unique within a tenant.
type UpliftProfile struct {
	Code     string
	Title    string
	Weight   float64
	Locale   string
	PackSize int
	Status   UpliftProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftProfile) IsTerminal() bool {
	switch u.Status {
	case UpliftProfileStatusCancelled:
		return true
	}
	return false
}

func (u *UpliftProfile) CanMoveTo(next UpliftProfileStatus) bool {
	switch u.Status {
	case UpliftProfileStatusPlanned:
		return next == UpliftProfileStatusCompleted
	case UpliftProfileStatusScheduled:
		return next == UpliftProfileStatusInProgress || next == UpliftProfileStatusCancelled
	case UpliftProfileStatusInProgress:
		switch next {
		case UpliftProfileStatusCancelled:
			return true
		}
		return false
	case UpliftProfileStatusCompleted:
		return next == UpliftProfileStatusCancelled
	}
	return false
}

func (u *UpliftProfile) MoveTo(next UpliftProfileStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift profile %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftProfile) Label() string {
	return fmt.Sprintf("%v: %v", u.Code, u.Title)
}

func (u *UpliftProfile) AdjustedLoad() float64 {
	return math.Round(float64(u.PackSize)*u.Weight*100) / 100
}

func (u *UpliftProfile) Copy() *UpliftProfile {
	return &UpliftProfile{
		Code:     u.Code,
		Title:    u.Title,
		Weight:   u.Weight,
		Locale:   u.Locale,
		PackSize: u.PackSize,
		Status:   u.Status,
	}
}

func (u *UpliftProfile) GroupKey() string {
	return text.Normalize(u.Locale)
}

// NewUpliftProfile starts a uplift profile in status planned.
func NewUpliftProfile(code string, title string) *UpliftProfile {
	return &UpliftProfile{
		Code:     code,
		Title:    title,
		Weight:   0.0,
		Locale:   "",
		PackSize: 0,
		Status:   UpliftProfileStatusPlanned,
	}
}

// UpliftProfileRule is a rule a uplift profile must pass. Check returns its problems, or none.
type UpliftProfileRule interface {
	Check(item *UpliftProfile) []string
}

type UpliftProfileRequiredLocaleRule struct {
	Message string
}

var _ UpliftProfileRule = (*UpliftProfileRequiredLocaleRule)(nil)

func (u *UpliftProfileRequiredLocaleRule) Check(item *UpliftProfile) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftProfileRequiredTitleRule struct {
	Message string
}

var _ UpliftProfileRule = (*UpliftProfileRequiredTitleRule)(nil)

func (u *UpliftProfileRequiredTitleRule) Check(item *UpliftProfile) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftProfileRequiredCodeRule struct {
	Message string
}

var _ UpliftProfileRule = (*UpliftProfileRequiredCodeRule)(nil)

func (u *UpliftProfileRequiredCodeRule) Check(item *UpliftProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftProfileValidator runs every rule of a uplift profile.
type UpliftProfileValidator struct {
	Rules []UpliftProfileRule
}

func (u *UpliftProfileValidator) Validate(item *UpliftProfile) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftProfileValidator) RequireValid(item *UpliftProfile) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftProfileValidator) ValidateAll(items []*UpliftProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftProfileValidator() *UpliftProfileValidator {
	return &UpliftProfileValidator{
		Rules: []UpliftProfileRule{
			&UpliftProfileRequiredLocaleRule{Message: "uplift profile needs an entry"},
			&UpliftProfileRequiredTitleRule{Message: "uplift profile needs an entry"},
			&UpliftProfileRequiredCodeRule{Message: "uplift profile needs this field"},
		},
	}
}

// UpliftProfileStep is one step of the uplift profile calculation.
type UpliftProfileStep interface {
	Describe() string
	Adjust(item *UpliftProfile, value float64) float64
}

type TieredUpliftProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftProfileStep = (*TieredUpliftProfileAdjuster)(nil)

func (tupa *TieredUpliftProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tupa.Bounds))
}

func (tupa *TieredUpliftProfileAdjuster) Adjust(item *UpliftProfile, value float64) float64 {
	for index := range len(tupa.Bounds) {
		if value <= tupa.Bounds[index] && index < len(tupa.Rates) {
			return value * tupa.Rates[index]
		}
	}
	return value
}

type PercentUpliftProfileAdjuster struct {
	Percent float64
}

var _ UpliftProfileStep = (*PercentUpliftProfileAdjuster)(nil)

func (p *PercentUpliftProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftProfileAdjuster) Adjust(item *UpliftProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type UpliftProfileWeightOffsetAdjuster struct {
	Weight float64
}

var _ UpliftProfileStep = (*UpliftProfileWeightOffsetAdjuster)(nil)

func (u *UpliftProfileWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", u.Weight)
}

func (u *UpliftProfileWeightOffsetAdjuster) Adjust(item *UpliftProfile, value float64) float64 {
	return value + item.Weight*u.Weight
}

type CapUpliftProfileAdjuster struct {
	Cap float64
}

var _ UpliftProfileStep = (*CapUpliftProfileAdjuster)(nil)

func (c *CapUpliftProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftProfileAdjuster) Adjust(item *UpliftProfile, value float64) float64 {
	return min(value, c.Cap)
}

// UpliftProfileEngine runs the uplift profile steps in order and keeps a trace of each.
type UpliftProfileEngine struct {
	Steps   []UpliftProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftProfileEngine) Run(item *UpliftProfile) float64 {
	current := item.AdjustedLoad()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftProfileEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftProfileEngine) EvaluateAll(items []*UpliftProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftProfileEngine() *UpliftProfileEngine {
	return &UpliftProfileEngine{
		Steps: []UpliftProfileStep{
			&TieredUpliftProfileAdjuster{
				Bounds: []float64{376.0, 2056.0, 4552.0, 8559.0},
				Rates:  []float64{1.07, 1.16, 0.9, 1.13},
			},
			&PercentUpliftProfileAdjuster{Percent: -23.3},
			&UpliftProfileWeightOffsetAdjuster{Weight: 1.61},
			&CapUpliftProfileAdjuster{Cap: 22807.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 84781.2,
	}
}

// UpliftProfileView how screens and exports show a uplift profile.
type UpliftProfileView struct {
	Code        string
	Title       string
	WeightText  string
	LocaleText  string
	PackSize    string
	StatusLabel string
}

func ToUpliftProfileView(item *UpliftProfile) *UpliftProfileView {
	return &UpliftProfileView{
		Code:        item.Code,
		Title:       item.Title,
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		LocaleText:  item.Locale,
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftProfileViews(items []*UpliftProfile) []*UpliftProfileView {
	views := []*UpliftProfileView{}
	for _, item := range items {
		views = append(views, ToUpliftProfileView(item))
	}
	return views
}

func SumUpliftProfileView(view *UpliftProfileView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedWeight + float64(parsedPackSize), nil
}

// ProbeUpliftProfile runs the default retry policy against a probe that succeeds late.
func ProbeUpliftProfile() int {
	policy := retry.DefaultPolicy("uplift-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// UpliftProfileBudgetFit counts how many amounts fit in a budget of 2220.0, in order.
func UpliftProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2220.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeUpliftProfileCode puts a uplift profile code in its canonical UP- form.
func NormalizeUpliftProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UP-") {
		return clean
	}
	return fmt.Sprintf("UP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func UpliftProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
