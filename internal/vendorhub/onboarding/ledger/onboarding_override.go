package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingOverrideStatus where a onboarding override is in its life cycle.
type OnboardingOverrideStatus string

const (
	OnboardingOverrideStatusPlanned    OnboardingOverrideStatus = "planned"
	OnboardingOverrideStatusScheduled  OnboardingOverrideStatus = "scheduled"
	OnboardingOverrideStatusInProgress OnboardingOverrideStatus = "in_progress"
	OnboardingOverrideStatusCompleted  OnboardingOverrideStatus = "completed"
	OnboardingOverrideStatusCancelled  OnboardingOverrideStatus = "cancelled"
)

// OnboardingOverride is one onboarding override, with what the planners need to act on it.
type OnboardingOverride struct {
	Code         string
	Title        string
	OwnerID      string
	Channel      string
	DiscountRate float64
	ListPrice    float64
	StoreID      string
	Attempts     int
	Version      int
	PromoCode    string
	ContactEmail string
	Status       OnboardingOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingOverride) IsTerminal() bool {
	switch o.Status {
	case OnboardingOverrideStatusCancelled:
		return true
	}
	return false
}

func (o *OnboardingOverride) CanMoveTo(next OnboardingOverrideStatus) bool {
	switch o.Status {
	case OnboardingOverrideStatusPlanned:
		return next == OnboardingOverrideStatusInProgress
	case OnboardingOverrideStatusScheduled:
		return next == OnboardingOverrideStatusCompleted || next == OnboardingOverrideStatusCancelled
	case OnboardingOverrideStatusInProgress:
		return next == OnboardingOverrideStatusCompleted
	case OnboardingOverrideStatusCompleted:
		switch next {
		case OnboardingOverrideStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingOverride) MoveTo(next OnboardingOverrideStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding override %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Version += 1
	return nil
}

func (o *OnboardingOverride) Label() string {
	return fmt.Sprintf("%v %v", "onboarding override", o.Code)
}

func (o *OnboardingOverride) NetValue() float64 {
	return math.Round((o.ListPrice+float64(o.Version))*100) / 100
}

func (o *OnboardingOverride) Copy() *OnboardingOverride {
	return &OnboardingOverride{
		Code:         o.Code,
		Title:        o.Title,
		OwnerID:      o.OwnerID,
		Channel:      o.Channel,
		DiscountRate: o.DiscountRate,
		ListPrice:    o.ListPrice,
		StoreID:      o.StoreID,
		Attempts:     o.Attempts,
		Version:      o.Version,
		PromoCode:    o.PromoCode,
		ContactEmail: o.ContactEmail,
		Status:       o.Status,
	}
}

func (o *OnboardingOverride) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOnboardingOverride starts a onboarding override in status planned.
func NewOnboardingOverride(code string, title string) *OnboardingOverride {
	return &OnboardingOverride{
		Code:         code,
		Title:        title,
		OwnerID:      "",
		Channel:      "",
		DiscountRate: 0.0,
		ListPrice:    0.0,
		StoreID:      "",
		Attempts:     0,
		Version:      0,
		PromoCode:    "",
		ContactEmail: "",
		Status:       OnboardingOverrideStatusPlanned,
	}
}

// OnboardingOverrideRule is a rule a onboarding override must pass. Check returns its problems, or none.
type OnboardingOverrideRule interface {
	Check(item *OnboardingOverride) []string
}

type OnboardingOverrideChannelLengthRule struct {
	MaxLength int
}

var _ OnboardingOverrideRule = (*OnboardingOverrideChannelLengthRule)(nil)

func (o *OnboardingOverrideChannelLengthRule) Check(item *OnboardingOverride) []string {
	size := len(item.Channel)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingOverrideRequiredChannelRule struct {
	Message string
}

var _ OnboardingOverrideRule = (*OnboardingOverrideRequiredChannelRule)(nil)

func (o *OnboardingOverrideRequiredChannelRule) Check(item *OnboardingOverride) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingOverrideDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ OnboardingOverrideRule = (*OnboardingOverrideDiscountRateRangeRule)(nil)

func (o *OnboardingOverrideDiscountRateRangeRule) Check(item *OnboardingOverride) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingOverrideRequiredOwnerIDRule struct {
	Message string
}

var _ OnboardingOverrideRule = (*OnboardingOverrideRequiredOwnerIDRule)(nil)

func (o *OnboardingOverrideRequiredOwnerIDRule) Check(item *OnboardingOverride) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingOverrideAttemptsRangeRule struct {
	Min int
	Max int
}

var _ OnboardingOverrideRule = (*OnboardingOverrideAttemptsRangeRule)(nil)

func (o *OnboardingOverrideAttemptsRangeRule) Check(item *OnboardingOverride) []string {
	value := item.Attempts
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OnboardingOverrideValidator runs every rule of a onboarding override.
type OnboardingOverrideValidator struct {
	Rules []OnboardingOverrideRule
}

func (o *OnboardingOverrideValidator) Validate(item *OnboardingOverride) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingOverrideValidator) RequireValid(item *OnboardingOverride) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingOverrideValidator) ValidateAll(items []*OnboardingOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingOverrideValidator() *OnboardingOverrideValidator {
	return &OnboardingOverrideValidator{
		Rules: []OnboardingOverrideRule{
			&OnboardingOverrideChannelLengthRule{MaxLength: 255},
			&OnboardingOverrideRequiredChannelRule{Message: "onboarding override needs this field"},
			&OnboardingOverrideDiscountRateRangeRule{Min: 7.4, Max: 3360.8},
			&OnboardingOverrideRequiredOwnerIDRule{Message: "onboarding override needs a value"},
			&OnboardingOverrideAttemptsRangeRule{Min: 80, Max: 1000},
		},
	}
}

// OnboardingOverrideReport totals of onboarding overrides by channel.
type OnboardingOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingOverrideReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingOverrideReport(title string, items []*OnboardingOverride, clockValue clock.Clock) *OnboardingOverrideReport {
	groups := collections.GroupBy(items, func(entry *OnboardingOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingOverride) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeOnboardingOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyOnboardingOverride names the band a onboarding override score falls in.
func ClassifyOnboardingOverride(score float64) string {
	if score < 19.2 {
		return "elevated"
	}
	if score < 45.2 {
		return "critical"
	}
	return "minimal"
}

// NormalizeOnboardingOverrideCode puts a onboarding override code in its canonical OO- form.
func NormalizeOnboardingOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OO-") {
		return clean
	}
	return fmt.Sprintf("OO-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeOnboardingOverride runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingOverride() int {
	policy := retry.DefaultPolicy("onboarding-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
