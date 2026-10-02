package plan

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldRollupStatus where a payout hold rollup is in its life cycle.
type PayoutHoldRollupStatus string

const (
	PayoutHoldRollupStatusRequested PayoutHoldRollupStatus = "requested"
	PayoutHoldRollupStatusGranted   PayoutHoldRollupStatus = "granted"
	PayoutHoldRollupStatusRevoked   PayoutHoldRollupStatus = "revoked"
	PayoutHoldRollupStatusExpired   PayoutHoldRollupStatus = "expired"
)

// PayoutHoldRollup is one payout hold rollup, with what the planners need to act on it.
type PayoutHoldRollup struct {
	Code         string
	Label        string
	ReorderPoint int
	Maximum      float64
	MarginRate   float64
	Retries      int
	TaxCode      string
	Status       PayoutHoldRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldRollup) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldRollupStatusExpired:
		return true
	}
	return false
}

func (p *PayoutHoldRollup) CanMoveTo(next PayoutHoldRollupStatus) bool {
	switch p.Status {
	case PayoutHoldRollupStatusRequested:
		switch next {
		case PayoutHoldRollupStatusRevoked, PayoutHoldRollupStatusExpired:
			return true
		}
		return false
	case PayoutHoldRollupStatusGranted:
		switch next {
		case PayoutHoldRollupStatusRevoked:
			return true
		}
		return false
	case PayoutHoldRollupStatusRevoked:
		switch next {
		case PayoutHoldRollupStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldRollup) MoveTo(next PayoutHoldRollupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold rollup %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldRollup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PayoutHoldRollup) ProjectedVolume() float64 {
	return math.Round((float64(p.Retries)+p.MarginRate)*100) / 100
}

func (p *PayoutHoldRollup) Copy() *PayoutHoldRollup {
	return &PayoutHoldRollup{
		Code:         p.Code,
		Label:        p.Label,
		ReorderPoint: p.ReorderPoint,
		Maximum:      p.Maximum,
		MarginRate:   p.MarginRate,
		Retries:      p.Retries,
		TaxCode:      p.TaxCode,
		Status:       p.Status,
	}
}

func (p *PayoutHoldRollup) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldRollup starts a payout hold rollup in status requested.
func NewPayoutHoldRollup(code string, label string) *PayoutHoldRollup {
	return &PayoutHoldRollup{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		Maximum:      0.0,
		MarginRate:   0.0,
		Retries:      0,
		TaxCode:      "",
		Status:       PayoutHoldRollupStatusRequested,
	}
}

// PayoutHoldRollupRule is a rule a payout hold rollup must pass. Check returns its problems, or none.
type PayoutHoldRollupRule interface {
	Check(item *PayoutHoldRollup) []string
}

type PayoutHoldRollupAllowedLabelRule struct {
	Allowed []string
}

var _ PayoutHoldRollupRule = (*PayoutHoldRollupAllowedLabelRule)(nil)

func (p *PayoutHoldRollupAllowedLabelRule) Check(item *PayoutHoldRollup) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is inconsistent", item.Label)}
	}
	return []string{}
}

type PayoutHoldRollupRetriesRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldRollupRule = (*PayoutHoldRollupRetriesRangeRule)(nil)

func (p *PayoutHoldRollupRetriesRangeRule) Check(item *PayoutHoldRollup) []string {
	value := item.Retries
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldRollupMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldRollupRule = (*PayoutHoldRollupMarginRateRangeRule)(nil)

func (p *PayoutHoldRollupMarginRateRangeRule) Check(item *PayoutHoldRollup) []string {
	value := item.MarginRate
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldRollupMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldRollupRule = (*PayoutHoldRollupMaximumRangeRule)(nil)

func (p *PayoutHoldRollupMaximumRangeRule) Check(item *PayoutHoldRollup) []string {
	value := item.Maximum
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldRollupRequiredLabelRule struct {
	Message string
}

var _ PayoutHoldRollupRule = (*PayoutHoldRollupRequiredLabelRule)(nil)

func (p *PayoutHoldRollupRequiredLabelRule) Check(item *PayoutHoldRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldRollupValidator runs every rule of a payout hold rollup.
type PayoutHoldRollupValidator struct {
	Rules []PayoutHoldRollupRule
}

func (p *PayoutHoldRollupValidator) Validate(item *PayoutHoldRollup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PayoutHoldRollupValidator) RequireValid(item *PayoutHoldRollup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldRollupValidator) ValidateAll(items []*PayoutHoldRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldRollupValidator() *PayoutHoldRollupValidator {
	return &PayoutHoldRollupValidator{
		Rules: []PayoutHoldRollupRule{
			&PayoutHoldRollupAllowedLabelRule{Allowed: []string{"primary", "strict"}},
			&PayoutHoldRollupRetriesRangeRule{Min: 80, Max: 120},
			&PayoutHoldRollupMarginRateRangeRule{Min: 6.5, Max: 1785.4},
			&PayoutHoldRollupMaximumRangeRule{Min: 2.4, Max: 2824.6},
			&PayoutHoldRollupRequiredLabelRule{Message: "payout hold rollup needs an entry"},
		},
	}
}

// PayoutHoldRollupStore keeps payout hold rollups by code.
type PayoutHoldRollupStore interface {
	Find(code string) (*PayoutHoldRollup, bool)
	Save(item *PayoutHoldRollup)
	Remove(code string) bool
	List() []*PayoutHoldRollup
}

// MemoryPayoutHoldRollupStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldRollupStore struct {
	Items map[string]*PayoutHoldRollup
	Order []string
}

var _ PayoutHoldRollupStore = (*MemoryPayoutHoldRollupStore)(nil)

func (m *MemoryPayoutHoldRollupStore) Find(code string) (*PayoutHoldRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldRollupStore) Save(item *PayoutHoldRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldRollupStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldRollupStore) List() []*PayoutHoldRollup {
	out := []*PayoutHoldRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldRollupStore() PayoutHoldRollupStore {
	return &MemoryPayoutHoldRollupStore{Items: map[string]*PayoutHoldRollup{}, Order: []string{}}
}

// CachedPayoutHoldRollupStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldRollupStore struct {
	Inner  PayoutHoldRollupStore
	Cache  *cache.TTLCache[*PayoutHoldRollup]
	Hits   int
	Misses int
}

var _ PayoutHoldRollupStore = (*CachedPayoutHoldRollupStore)(nil)

func (c *CachedPayoutHoldRollupStore) Find(code string) (*PayoutHoldRollup, bool) {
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

func (c *CachedPayoutHoldRollupStore) Save(item *PayoutHoldRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldRollupStore) List() []*PayoutHoldRollup {
	return c.Inner.List()
}

func NewCachedPayoutHoldRollupStore(inner PayoutHoldRollupStore, ttl int, clockValue clock.Clock) PayoutHoldRollupStore {
	return &CachedPayoutHoldRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldRollupQuery selects payout hold rollups. Empty fields match all.
type PayoutHoldRollupQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PayoutHoldRollupQuery) Matches(item *PayoutHoldRollup) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldRollupQuery) Apply(items []*PayoutHoldRollup) []*PayoutHoldRollup {
	matched := collections.Filter(items, func(candidate *PayoutHoldRollup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldRollups(store PayoutHoldRollupStore, query *PayoutHoldRollupQuery) []*PayoutHoldRollup {
	return query.Apply(store.List())
}

// PayoutHoldRollupDesk moves payout hold rollups through their life cycle and keeps a journal of what it did.
type PayoutHoldRollupDesk struct {
	Store     PayoutHoldRollupStore
	Validator *PayoutHoldRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldRollupDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldRollupDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold rollup %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldRollupStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PayoutHoldRollupDesk) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold rollup %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldRollupStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PayoutHoldRollupDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPayoutHoldRollupDesk(store PayoutHoldRollupStore, clockValue clock.Clock) *PayoutHoldRollupDesk {
	return &PayoutHoldRollupDesk{
		Store:     store,
		Validator: DefaultPayoutHoldRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PayoutHoldRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizePayoutHoldRollupCode puts a payout hold rollup code in its canonical PHR- form.
func NormalizePayoutHoldRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHR-") {
		return clean
	}
	return fmt.Sprintf("PHR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PayoutHoldRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
