// Package manifest holds the legacy onboarding manifest records of vendorhub's onboarding work, and the
// rules, stores, and calculations around them.
package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyOnboardingManifestStatus where a legacy onboarding manifest is in its life cycle.
type LegacyOnboardingManifestStatus string

const (
	LegacyOnboardingManifestStatusRequested LegacyOnboardingManifestStatus = "requested"
	LegacyOnboardingManifestStatusGranted   LegacyOnboardingManifestStatus = "granted"
	LegacyOnboardingManifestStatusRevoked   LegacyOnboardingManifestStatus = "revoked"
	LegacyOnboardingManifestStatusExpired   LegacyOnboardingManifestStatus = "expired"
)

// LegacyOnboardingManifest is the record of a legacy onboarding manifest and its current status.
type LegacyOnboardingManifest struct {
	Code     string
	Name     string
	Rate     float64
	Tags     []string
	Currency string
	Country  string
	StartsAt int
	Locale   string
	Status   LegacyOnboardingManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyOnboardingManifest) IsTerminal() bool {
	switch l.Status {
	case LegacyOnboardingManifestStatusExpired:
		return true
	}
	return false
}

func (l *LegacyOnboardingManifest) CanMoveTo(next LegacyOnboardingManifestStatus) bool {
	switch l.Status {
	case LegacyOnboardingManifestStatusRequested:
		switch next {
		case LegacyOnboardingManifestStatusGranted:
			return true
		}
		return false
	case LegacyOnboardingManifestStatusGranted:
		switch next {
		case LegacyOnboardingManifestStatusRevoked, LegacyOnboardingManifestStatusExpired:
			return true
		}
		return false
	case LegacyOnboardingManifestStatusRevoked:
		switch next {
		case LegacyOnboardingManifestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyOnboardingManifest) MoveTo(next LegacyOnboardingManifestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy onboarding manifest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyOnboardingManifest) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LegacyOnboardingManifest) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LegacyOnboardingManifest) ProjectedExposure() float64 {
	return math.Round((l.Rate+float64(l.StartsAt))*100) / 100
}

func (l *LegacyOnboardingManifest) Copy() *LegacyOnboardingManifest {
	return &LegacyOnboardingManifest{
		Code:     l.Code,
		Name:     l.Name,
		Rate:     l.Rate,
		Tags:     l.Tags,
		Currency: l.Currency,
		Country:  l.Country,
		StartsAt: l.StartsAt,
		Locale:   l.Locale,
		Status:   l.Status,
	}
}

func (l *LegacyOnboardingManifest) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLegacyOnboardingManifest starts a legacy onboarding manifest in status requested.
func NewLegacyOnboardingManifest(code string, name string) *LegacyOnboardingManifest {
	return &LegacyOnboardingManifest{
		Code:     code,
		Name:     name,
		Rate:     0.0,
		Tags:     []string{},
		Currency: "",
		Country:  "",
		StartsAt: 0,
		Locale:   "",
		Status:   LegacyOnboardingManifestStatusRequested,
	}
}

// LegacyOnboardingManifestRule is a rule a legacy onboarding manifest must pass. Check returns its problems,
// or none.
type LegacyOnboardingManifestRule interface {
	Check(item *LegacyOnboardingManifest) []string
}

type LegacyOnboardingManifestCodeLengthRule struct {
	MaxLength int
}

var _ LegacyOnboardingManifestRule = (*LegacyOnboardingManifestCodeLengthRule)(nil)

func (l *LegacyOnboardingManifestCodeLengthRule) Check(item *LegacyOnboardingManifest) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyOnboardingManifestRequiredCodeRule struct {
	Message string
}

var _ LegacyOnboardingManifestRule = (*LegacyOnboardingManifestRequiredCodeRule)(nil)

func (l *LegacyOnboardingManifestRequiredCodeRule) Check(item *LegacyOnboardingManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyOnboardingManifestCodePrefixRule struct {
	Prefix string
}

var _ LegacyOnboardingManifestRule = (*LegacyOnboardingManifestCodePrefixRule)(nil)

func (l *LegacyOnboardingManifestCodePrefixRule) Check(item *LegacyOnboardingManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyOnboardingManifestRateRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyOnboardingManifestRule = (*LegacyOnboardingManifestRateRangeRule)(nil)

func (l *LegacyOnboardingManifestRateRangeRule) Check(item *LegacyOnboardingManifest) []string {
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

type LegacyOnboardingManifestAllowedNameRule struct {
	Allowed []string
}

var _ LegacyOnboardingManifestRule = (*LegacyOnboardingManifestAllowedNameRule)(nil)

func (l *LegacyOnboardingManifestAllowedNameRule) Check(item *LegacyOnboardingManifest) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is blocked", item.Name)}
	}
	return []string{}
}

// LegacyOnboardingManifestValidator runs every rule of a legacy onboarding manifest.
type LegacyOnboardingManifestValidator struct {
	Rules []LegacyOnboardingManifestRule
}

func (l *LegacyOnboardingManifestValidator) Validate(item *LegacyOnboardingManifest) []string {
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

func (l *LegacyOnboardingManifestValidator) RequireValid(item *LegacyOnboardingManifest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyOnboardingManifestValidator) ValidateAll(items []*LegacyOnboardingManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyOnboardingManifestValidator() *LegacyOnboardingManifestValidator {
	return &LegacyOnboardingManifestValidator{
		Rules: []LegacyOnboardingManifestRule{
			&LegacyOnboardingManifestCodeLengthRule{MaxLength: 255},
			&LegacyOnboardingManifestRequiredCodeRule{Message: "legacy onboarding manifest needs a value"},
			&LegacyOnboardingManifestCodePrefixRule{Prefix: "ACM"},
			&LegacyOnboardingManifestRateRangeRule{Min: 4.9, Max: 803.1},
			&LegacyOnboardingManifestAllowedNameRule{Allowed: []string{"scheduled"}},
		},
	}
}

// LegacyOnboardingManifestReport totals of legacy onboarding manifests by country.
type LegacyOnboardingManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyOnboardingManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyOnboardingManifestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyOnboardingManifestReport(title string, items []*LegacyOnboardingManifest, clockValue clock.Clock) *LegacyOnboardingManifestReport {
	groups := collections.GroupBy(items, func(entry *LegacyOnboardingManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyOnboardingManifest) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyOnboardingManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyLegacyOnboardingManifest names the band a legacy onboarding manifest score falls in.
func ClassifyLegacyOnboardingManifest(score float64) string {
	if score < 1.1 {
		return "watch"
	}
	if score < 97.3 {
		return "elevated"
	}
	return "medium"
}

func LegacyOnboardingManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func LegacyOnboardingManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeLegacyOnboardingManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
