package quota

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingScoreStatus where a onboarding score is in its life cycle.
type OnboardingScoreStatus string

const (
	OnboardingScoreStatusRequested OnboardingScoreStatus = "requested"
	OnboardingScoreStatusGranted   OnboardingScoreStatus = "granted"
	OnboardingScoreStatusRevoked   OnboardingScoreStatus = "revoked"
	OnboardingScoreStatusExpired   OnboardingScoreStatus = "expired"
)

// OnboardingScore is a onboarding score. Its code is unique within a tenant.
type OnboardingScore struct {
	Code       string
	Label      string
	MarginRate float64
	Phone      string
	Country    string
	Status     OnboardingScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingScore) IsTerminal() bool {
	switch o.Status {
	case OnboardingScoreStatusExpired:
		return true
	}
	return false
}

func (o *OnboardingScore) CanMoveTo(next OnboardingScoreStatus) bool {
	switch o.Status {
	case OnboardingScoreStatusRequested:
		switch next {
		case OnboardingScoreStatusRevoked, OnboardingScoreStatusExpired:
			return true
		}
		return false
	case OnboardingScoreStatusGranted:
		return next == OnboardingScoreStatusExpired
	case OnboardingScoreStatusRevoked:
		switch next {
		case OnboardingScoreStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingScore) MoveTo(next OnboardingScoreStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding score %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingScore) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Label)
}

func (o *OnboardingScore) MeasuredValue() float64 {
	return o.MarginRate
}

func (o *OnboardingScore) Copy() *OnboardingScore {
	return &OnboardingScore{
		Code:       o.Code,
		Label:      o.Label,
		MarginRate: o.MarginRate,
		Phone:      o.Phone,
		Country:    o.Country,
		Status:     o.Status,
	}
}

func (o *OnboardingScore) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOnboardingScore starts a onboarding score in status requested.
func NewOnboardingScore(code string, label string) *OnboardingScore {
	return &OnboardingScore{
		Code:       code,
		Label:      label,
		MarginRate: 0.0,
		Phone:      "",
		Country:    "",
		Status:     OnboardingScoreStatusRequested,
	}
}

// OnboardingScoreRule is a rule a onboarding score must pass. Check returns its problems, or none.
type OnboardingScoreRule interface {
	Check(item *OnboardingScore) []string
}

type OnboardingScoreCodePrefixRule struct {
	Prefix string
}

var _ OnboardingScoreRule = (*OnboardingScoreCodePrefixRule)(nil)

func (o *OnboardingScoreCodePrefixRule) Check(item *OnboardingScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingScoreAllowedCodeRule struct {
	Allowed []string
}

var _ OnboardingScoreRule = (*OnboardingScoreAllowedCodeRule)(nil)

func (o *OnboardingScoreAllowedCodeRule) Check(item *OnboardingScore) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type OnboardingScoreRequiredCountryRule struct {
	Message string
}

var _ OnboardingScoreRule = (*OnboardingScoreRequiredCountryRule)(nil)

func (o *OnboardingScoreRequiredCountryRule) Check(item *OnboardingScore) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OnboardingScoreValidator runs every rule of a onboarding score.
type OnboardingScoreValidator struct {
	Rules []OnboardingScoreRule
}

func (o *OnboardingScoreValidator) Validate(item *OnboardingScore) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingScoreValidator) RequireValid(item *OnboardingScore) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingScoreValidator) ValidateAll(items []*OnboardingScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingScoreValidator() *OnboardingScoreValidator {
	return &OnboardingScoreValidator{
		Rules: []OnboardingScoreRule{
			&OnboardingScoreCodePrefixRule{Prefix: "OPS"},
			&OnboardingScoreAllowedCodeRule{Allowed: []string{}},
			&OnboardingScoreRequiredCountryRule{Message: "onboarding score needs a value"},
		},
	}
}

// OnboardingScoreStore keeps onboarding scores by code.
type OnboardingScoreStore interface {
	Find(code string) (*OnboardingScore, bool)
	Save(item *OnboardingScore)
	Remove(code string) bool
	List() []*OnboardingScore
}

// MemoryOnboardingScoreStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingScoreStore struct {
	Items map[string]*OnboardingScore
	Order []string
}

var _ OnboardingScoreStore = (*MemoryOnboardingScoreStore)(nil)

func (m *MemoryOnboardingScoreStore) Find(code string) (*OnboardingScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingScoreStore) Save(item *OnboardingScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingScoreStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryOnboardingScoreStore) List() []*OnboardingScore {
	out := []*OnboardingScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingScoreStore() OnboardingScoreStore {
	return &MemoryOnboardingScoreStore{Items: map[string]*OnboardingScore{}, Order: []string{}}
}

// CachedOnboardingScoreStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingScoreStore struct {
	Inner  OnboardingScoreStore
	Cache  *cache.TTLCache[*OnboardingScore]
	Hits   int
	Misses int
}

var _ OnboardingScoreStore = (*CachedOnboardingScoreStore)(nil)

func (c *CachedOnboardingScoreStore) Find(code string) (*OnboardingScore, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedOnboardingScoreStore) Save(item *OnboardingScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingScoreStore) List() []*OnboardingScore {
	return c.Inner.List()
}

func NewCachedOnboardingScoreStore(inner OnboardingScoreStore, ttl int, clockValue clock.Clock) OnboardingScoreStore {
	return &CachedOnboardingScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingScoreQuery selects onboarding scores. Empty fields match all.
type OnboardingScoreQuery struct {
	Country       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (o *OnboardingScoreQuery) Matches(item *OnboardingScore) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.MarginRate < o.MinMarginRate {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingScoreQuery) Apply(items []*OnboardingScore) []*OnboardingScore {
	matched := collections.Filter(items, func(candidate *OnboardingScore) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingScores(store OnboardingScoreStore, query *OnboardingScoreQuery) []*OnboardingScore {
	return query.Apply(store.List())
}

// OnboardingScoreView how screens and exports show a onboarding score.
type OnboardingScoreView struct {
	Code        string
	Label       string
	MarginRate  string
	Phone       string
	CountryText string
	StatusLabel string
}

func ToOnboardingScoreView(item *OnboardingScore) *OnboardingScoreView {
	return &OnboardingScoreView{
		Code:        text.Truncate(item.Code, 120),
		Label:       text.Truncate(item.Label, 80),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Phone:       item.Phone,
		CountryText: item.Country,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingScoreViews(items []*OnboardingScore) []*OnboardingScoreView {
	views := []*OnboardingScoreView{}
	for _, item := range items {
		views = append(views, ToOnboardingScoreView(item))
	}
	return views
}

func SumOnboardingScoreView(view *OnboardingScoreView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedMarginRate, nil
}

// OnboardingScoreReport totals of onboarding scores by country.
type OnboardingScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingScoreReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"country", "count", "total", "share"})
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

func BuildOnboardingScoreReport(title string, items []*OnboardingScore, clockValue clock.Clock) *OnboardingScoreReport {
	groups := collections.GroupBy(items, func(entry *OnboardingScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OnboardingScore) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &OnboardingScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func OnboardingScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeOnboardingScore runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingScore() int {
	policy := retry.DefaultPolicy("onboarding-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
