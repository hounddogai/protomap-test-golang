// Package estimate holds the legacy basket estimate records of insights's basket work, and the rules, stores,
// and calculations around them.
package estimate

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

// LegacyBasketEstimateStatus where a legacy basket estimate is in its life cycle.
type LegacyBasketEstimateStatus string

const (
	LegacyBasketEstimateStatusRequested LegacyBasketEstimateStatus = "requested"
	LegacyBasketEstimateStatusGranted   LegacyBasketEstimateStatus = "granted"
	LegacyBasketEstimateStatusRevoked   LegacyBasketEstimateStatus = "revoked"
	LegacyBasketEstimateStatusExpired   LegacyBasketEstimateStatus = "expired"
)

// LegacyBasketEstimate is the record of a legacy basket estimate and its current status.
type LegacyBasketEstimate struct {
	Code         string
	Title        string
	FloorValue   float64
	ExternalRef  string
	ContactEmail string
	Visible      bool
	Country      string
	Status       LegacyBasketEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyBasketEstimate) IsTerminal() bool {
	switch l.Status {
	case LegacyBasketEstimateStatusExpired:
		return true
	}
	return false
}

func (l *LegacyBasketEstimate) CanMoveTo(next LegacyBasketEstimateStatus) bool {
	switch l.Status {
	case LegacyBasketEstimateStatusRequested:
		return next == LegacyBasketEstimateStatusRevoked
	case LegacyBasketEstimateStatusGranted:
		return next == LegacyBasketEstimateStatusRevoked || next == LegacyBasketEstimateStatusExpired
	case LegacyBasketEstimateStatusRevoked:
		switch next {
		case LegacyBasketEstimateStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyBasketEstimate) MoveTo(next LegacyBasketEstimateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy basket estimate %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyBasketEstimate) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *LegacyBasketEstimate) MeasuredValue() float64 {
	return l.FloorValue
}

func (l *LegacyBasketEstimate) Copy() *LegacyBasketEstimate {
	return &LegacyBasketEstimate{
		Code:         l.Code,
		Title:        l.Title,
		FloorValue:   l.FloorValue,
		ExternalRef:  l.ExternalRef,
		ContactEmail: l.ContactEmail,
		Visible:      l.Visible,
		Country:      l.Country,
		Status:       l.Status,
	}
}

func (l *LegacyBasketEstimate) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLegacyBasketEstimate starts a legacy basket estimate in status requested.
func NewLegacyBasketEstimate(code string, title string) *LegacyBasketEstimate {
	return &LegacyBasketEstimate{
		Code:         code,
		Title:        title,
		FloorValue:   0.0,
		ExternalRef:  "",
		ContactEmail: "",
		Visible:      false,
		Country:      "",
		Status:       LegacyBasketEstimateStatusRequested,
	}
}

// LegacyBasketEstimateRule is a rule a legacy basket estimate must pass. Check returns its problems, or none.
type LegacyBasketEstimateRule interface {
	Check(item *LegacyBasketEstimate) []string
}

type LegacyBasketEstimateTitleLengthRule struct {
	MaxLength int
}

var _ LegacyBasketEstimateRule = (*LegacyBasketEstimateTitleLengthRule)(nil)

func (l *LegacyBasketEstimateTitleLengthRule) Check(item *LegacyBasketEstimate) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyBasketEstimateRequiredContactEmailRule struct {
	Message string
}

var _ LegacyBasketEstimateRule = (*LegacyBasketEstimateRequiredContactEmailRule)(nil)

func (l *LegacyBasketEstimateRequiredContactEmailRule) Check(item *LegacyBasketEstimate) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyBasketEstimateContactEmailLengthRule struct {
	MaxLength int
}

var _ LegacyBasketEstimateRule = (*LegacyBasketEstimateContactEmailLengthRule)(nil)

func (l *LegacyBasketEstimateContactEmailLengthRule) Check(item *LegacyBasketEstimate) []string {
	size := len(item.ContactEmail)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyBasketEstimateRequiredExternalRefRule struct {
	Message string
}

var _ LegacyBasketEstimateRule = (*LegacyBasketEstimateRequiredExternalRefRule)(nil)

func (l *LegacyBasketEstimateRequiredExternalRefRule) Check(item *LegacyBasketEstimate) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyBasketEstimateValidator runs every rule of a legacy basket estimate.
type LegacyBasketEstimateValidator struct {
	Rules []LegacyBasketEstimateRule
}

func (l *LegacyBasketEstimateValidator) Validate(item *LegacyBasketEstimate) []string {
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

func (l *LegacyBasketEstimateValidator) RequireValid(item *LegacyBasketEstimate) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyBasketEstimateValidator) ValidateAll(items []*LegacyBasketEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyBasketEstimateValidator() *LegacyBasketEstimateValidator {
	return &LegacyBasketEstimateValidator{
		Rules: []LegacyBasketEstimateRule{
			&LegacyBasketEstimateTitleLengthRule{MaxLength: 120},
			&LegacyBasketEstimateRequiredContactEmailRule{Message: "legacy basket estimate needs a value"},
			&LegacyBasketEstimateContactEmailLengthRule{MaxLength: 32},
			&LegacyBasketEstimateRequiredExternalRefRule{Message: "legacy basket estimate needs a value"},
		},
	}
}

// LegacyBasketEstimateStore keeps legacy basket estimates by code.
type LegacyBasketEstimateStore interface {
	Find(code string) (*LegacyBasketEstimate, bool)
	Save(item *LegacyBasketEstimate)
	Remove(code string) bool
	List() []*LegacyBasketEstimate
}

// MemoryLegacyBasketEstimateStore keeps records in memory, in the order they were first saved.
type MemoryLegacyBasketEstimateStore struct {
	Items map[string]*LegacyBasketEstimate
	Order []string
}

var _ LegacyBasketEstimateStore = (*MemoryLegacyBasketEstimateStore)(nil)

func (m *MemoryLegacyBasketEstimateStore) Find(code string) (*LegacyBasketEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyBasketEstimateStore) Save(item *LegacyBasketEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyBasketEstimateStore) Remove(code string) bool {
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

func (m *MemoryLegacyBasketEstimateStore) List() []*LegacyBasketEstimate {
	out := []*LegacyBasketEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyBasketEstimateStore() LegacyBasketEstimateStore {
	return &MemoryLegacyBasketEstimateStore{Items: map[string]*LegacyBasketEstimate{}, Order: []string{}}
}

// CachedLegacyBasketEstimateStore serves reads from a short-lived cache in front of another store.
type CachedLegacyBasketEstimateStore struct {
	Inner  LegacyBasketEstimateStore
	Cache  *cache.TTLCache[*LegacyBasketEstimate]
	Hits   int
	Misses int
}

var _ LegacyBasketEstimateStore = (*CachedLegacyBasketEstimateStore)(nil)

func (c *CachedLegacyBasketEstimateStore) Find(code string) (*LegacyBasketEstimate, bool) {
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

func (c *CachedLegacyBasketEstimateStore) Save(item *LegacyBasketEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyBasketEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyBasketEstimateStore) List() []*LegacyBasketEstimate {
	return c.Inner.List()
}

func NewCachedLegacyBasketEstimateStore(inner LegacyBasketEstimateStore, ttl int, clockValue clock.Clock) LegacyBasketEstimateStore {
	return &CachedLegacyBasketEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyBasketEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyBasketEstimateQuery selects legacy basket estimates. Empty fields match all.
type LegacyBasketEstimateQuery struct {
	Country       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (l *LegacyBasketEstimateQuery) Matches(item *LegacyBasketEstimate) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.FloorValue < l.MinFloorValue {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyBasketEstimateQuery) Apply(items []*LegacyBasketEstimate) []*LegacyBasketEstimate {
	matched := collections.Filter(items, func(candidate *LegacyBasketEstimate) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyBasketEstimates(store LegacyBasketEstimateStore, query *LegacyBasketEstimateQuery) []*LegacyBasketEstimate {
	return query.Apply(store.List())
}

// LegacyBasketEstimateReport totals of legacy basket estimates by country.
type LegacyBasketEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyBasketEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyBasketEstimateReport) Render() string {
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

func BuildLegacyBasketEstimateReport(title string, items []*LegacyBasketEstimate, clockValue clock.Clock) *LegacyBasketEstimateReport {
	groups := collections.GroupBy(items, func(entry *LegacyBasketEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyBasketEstimate) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyBasketEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LegacyBasketEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeLegacyBasketEstimate runs the default retry policy against a probe that succeeds late.
func ProbeLegacyBasketEstimate() int {
	policy := retry.DefaultPolicy("legacy-basket-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LegacyBasketEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// LegacyBasketEstimateBudgetFit counts how many amounts fit in a budget of 5981.0, in order.
func LegacyBasketEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 5981.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
