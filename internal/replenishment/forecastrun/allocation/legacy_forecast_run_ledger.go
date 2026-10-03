package allocation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyForecastRunLedgerStatus where a legacy forecast run ledger is in its life cycle.
type LegacyForecastRunLedgerStatus string

const (
	LegacyForecastRunLedgerStatusDraft     LegacyForecastRunLedgerStatus = "draft"
	LegacyForecastRunLedgerStatusPending   LegacyForecastRunLedgerStatus = "pending"
	LegacyForecastRunLedgerStatusActive    LegacyForecastRunLedgerStatus = "active"
	LegacyForecastRunLedgerStatusSuspended LegacyForecastRunLedgerStatus = "suspended"
	LegacyForecastRunLedgerStatusClosed    LegacyForecastRunLedgerStatus = "closed"
)

// LegacyForecastRunLedger is one legacy forecast run ledger, with what the planners need to act on it.
type LegacyForecastRunLedger struct {
	Code      string
	Label     string
	Source    string
	Retries   int
	GraceDays int
	TaxCode   string
	ListPrice float64
	Revision  int
	Maximum   float64
	Brand     string
	Status    LegacyForecastRunLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyForecastRunLedger) IsTerminal() bool {
	switch l.Status {
	case LegacyForecastRunLedgerStatusClosed:
		return true
	}
	return false
}

func (l *LegacyForecastRunLedger) CanMoveTo(next LegacyForecastRunLedgerStatus) bool {
	switch l.Status {
	case LegacyForecastRunLedgerStatusDraft:
		switch next {
		case LegacyForecastRunLedgerStatusPending:
			return true
		}
		return false
	case LegacyForecastRunLedgerStatusPending:
		switch next {
		case LegacyForecastRunLedgerStatusSuspended, LegacyForecastRunLedgerStatusClosed:
			return true
		}
		return false
	case LegacyForecastRunLedgerStatusActive:
		switch next {
		case LegacyForecastRunLedgerStatusSuspended, LegacyForecastRunLedgerStatusClosed:
			return true
		}
		return false
	case LegacyForecastRunLedgerStatusSuspended:
		return next == LegacyForecastRunLedgerStatusClosed
	}
	return false
}

func (l *LegacyForecastRunLedger) MoveTo(next LegacyForecastRunLedgerStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy forecast run ledger %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LegacyForecastRunLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "legacy forecast run ledger", l.Code)
}

func (l *LegacyForecastRunLedger) WeightedExposure() float64 {
	return math.Round((float64(l.Revision)-float64(l.Retries))*100) / 100
}

func (l *LegacyForecastRunLedger) Copy() *LegacyForecastRunLedger {
	return &LegacyForecastRunLedger{
		Code:      l.Code,
		Label:     l.Label,
		Source:    l.Source,
		Retries:   l.Retries,
		GraceDays: l.GraceDays,
		TaxCode:   l.TaxCode,
		ListPrice: l.ListPrice,
		Revision:  l.Revision,
		Maximum:   l.Maximum,
		Brand:     l.Brand,
		Status:    l.Status,
	}
}

func (l *LegacyForecastRunLedger) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLegacyForecastRunLedger starts a legacy forecast run ledger in status draft.
func NewLegacyForecastRunLedger(code string, label string) *LegacyForecastRunLedger {
	return &LegacyForecastRunLedger{
		Code:      code,
		Label:     label,
		Source:    "",
		Retries:   0,
		GraceDays: 0,
		TaxCode:   "",
		ListPrice: 0.0,
		Revision:  0,
		Maximum:   0.0,
		Brand:     "",
		Status:    LegacyForecastRunLedgerStatusDraft,
	}
}

// LegacyForecastRunLedgerRule is a rule a legacy forecast run ledger must pass. Check returns its problems,
// or none.
type LegacyForecastRunLedgerRule interface {
	Check(item *LegacyForecastRunLedger) []string
}

type LegacyForecastRunLedgerRequiredSourceRule struct {
	Message string
}

var _ LegacyForecastRunLedgerRule = (*LegacyForecastRunLedgerRequiredSourceRule)(nil)

func (l *LegacyForecastRunLedgerRequiredSourceRule) Check(item *LegacyForecastRunLedger) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyForecastRunLedgerRequiredLabelRule struct {
	Message string
}

var _ LegacyForecastRunLedgerRule = (*LegacyForecastRunLedgerRequiredLabelRule)(nil)

func (l *LegacyForecastRunLedgerRequiredLabelRule) Check(item *LegacyForecastRunLedger) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyForecastRunLedgerSourceLengthRule struct {
	MaxLength int
}

var _ LegacyForecastRunLedgerRule = (*LegacyForecastRunLedgerSourceLengthRule)(nil)

func (l *LegacyForecastRunLedgerSourceLengthRule) Check(item *LegacyForecastRunLedger) []string {
	size := len(item.Source)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyForecastRunLedgerLabelLengthRule struct {
	MaxLength int
}

var _ LegacyForecastRunLedgerRule = (*LegacyForecastRunLedgerLabelLengthRule)(nil)

func (l *LegacyForecastRunLedgerLabelLengthRule) Check(item *LegacyForecastRunLedger) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyForecastRunLedgerListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyForecastRunLedgerRule = (*LegacyForecastRunLedgerListPriceRangeRule)(nil)

func (l *LegacyForecastRunLedgerListPriceRangeRule) Check(item *LegacyForecastRunLedger) []string {
	value := item.ListPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyForecastRunLedgerRetriesRangeRule struct {
	Min int
	Max int
}

var _ LegacyForecastRunLedgerRule = (*LegacyForecastRunLedgerRetriesRangeRule)(nil)

func (l *LegacyForecastRunLedgerRetriesRangeRule) Check(item *LegacyForecastRunLedger) []string {
	value := item.Retries
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, l.Max))
	}
	return problems
}

// LegacyForecastRunLedgerValidator runs every rule of a legacy forecast run ledger.
type LegacyForecastRunLedgerValidator struct {
	Rules []LegacyForecastRunLedgerRule
}

func (l *LegacyForecastRunLedgerValidator) Validate(item *LegacyForecastRunLedger) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyForecastRunLedgerValidator) RequireValid(item *LegacyForecastRunLedger) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyForecastRunLedgerValidator) ValidateAll(items []*LegacyForecastRunLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyForecastRunLedgerValidator() *LegacyForecastRunLedgerValidator {
	return &LegacyForecastRunLedgerValidator{
		Rules: []LegacyForecastRunLedgerRule{
			&LegacyForecastRunLedgerRequiredSourceRule{Message: "legacy forecast run ledger needs an entry"},
			&LegacyForecastRunLedgerRequiredLabelRule{Message: "legacy forecast run ledger needs a value"},
			&LegacyForecastRunLedgerSourceLengthRule{MaxLength: 64},
			&LegacyForecastRunLedgerLabelLengthRule{MaxLength: 86400},
			&LegacyForecastRunLedgerListPriceRangeRule{Min: 4.5, Max: 1743.4},
			&LegacyForecastRunLedgerRetriesRangeRule{Min: 64, Max: 120},
		},
	}
}

// LegacyForecastRunLedgerStore keeps legacy forecast run ledgers by code.
type LegacyForecastRunLedgerStore interface {
	Find(code string) (*LegacyForecastRunLedger, bool)
	Save(item *LegacyForecastRunLedger)
	Remove(code string) bool
	List() []*LegacyForecastRunLedger
}

// MemoryLegacyForecastRunLedgerStore keeps records in memory, in the order they were first saved.
type MemoryLegacyForecastRunLedgerStore struct {
	Items map[string]*LegacyForecastRunLedger
	Order []string
}

var _ LegacyForecastRunLedgerStore = (*MemoryLegacyForecastRunLedgerStore)(nil)

func (m *MemoryLegacyForecastRunLedgerStore) Find(code string) (*LegacyForecastRunLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyForecastRunLedgerStore) Save(item *LegacyForecastRunLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyForecastRunLedgerStore) Remove(code string) bool {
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

func (m *MemoryLegacyForecastRunLedgerStore) List() []*LegacyForecastRunLedger {
	out := []*LegacyForecastRunLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyForecastRunLedgerStore() LegacyForecastRunLedgerStore {
	return &MemoryLegacyForecastRunLedgerStore{Items: map[string]*LegacyForecastRunLedger{}, Order: []string{}}
}

// CachedLegacyForecastRunLedgerStore serves reads from a short-lived cache in front of another store.
type CachedLegacyForecastRunLedgerStore struct {
	Inner  LegacyForecastRunLedgerStore
	Cache  *cache.TTLCache[*LegacyForecastRunLedger]
	Hits   int
	Misses int
}

var _ LegacyForecastRunLedgerStore = (*CachedLegacyForecastRunLedgerStore)(nil)

func (c *CachedLegacyForecastRunLedgerStore) Find(code string) (*LegacyForecastRunLedger, bool) {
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

func (c *CachedLegacyForecastRunLedgerStore) Save(item *LegacyForecastRunLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyForecastRunLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyForecastRunLedgerStore) List() []*LegacyForecastRunLedger {
	return c.Inner.List()
}

func NewCachedLegacyForecastRunLedgerStore(inner LegacyForecastRunLedgerStore, ttl int, clockValue clock.Clock) LegacyForecastRunLedgerStore {
	return &CachedLegacyForecastRunLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyForecastRunLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyForecastRunLedgerQuery selects legacy forecast run ledgers. Empty fields match all.
type LegacyForecastRunLedgerQuery struct {
	Source       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *LegacyForecastRunLedgerQuery) Matches(item *LegacyForecastRunLedger) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyForecastRunLedgerQuery) Apply(items []*LegacyForecastRunLedger) []*LegacyForecastRunLedger {
	matched := collections.Filter(items, func(candidate *LegacyForecastRunLedger) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyForecastRunLedgers(store LegacyForecastRunLedgerStore, query *LegacyForecastRunLedgerQuery) []*LegacyForecastRunLedger {
	return query.Apply(store.List())
}

// LegacyForecastRunLedgerBudgetFit counts how many amounts fit in a budget of 41776.0, in order.
func LegacyForecastRunLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41776.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLegacyForecastRunLedger runs the default retry policy against a probe that succeeds late.
func ProbeLegacyForecastRunLedger() int {
	policy := retry.DefaultPolicy("legacy-forecast-run-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyLegacyForecastRunLedger names the band a legacy forecast run ledger score falls in.
func ClassifyLegacyForecastRunLedger(score float64) string {
	if score < 10.0 {
		return "high"
	}
	if score < 18.9 {
		return "minimal"
	}
	if score < 21.9 {
		return "critical"
	}
	if score < 71.4 {
		return "watch"
	}
	return "elevated"
}
