package threshold

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderSummaryStatus where a price ladder summary is in its life cycle.
type PriceLadderSummaryStatus string

const (
	PriceLadderSummaryStatusIdle     PriceLadderSummaryStatus = "idle"
	PriceLadderSummaryStatusWarming  PriceLadderSummaryStatus = "warming"
	PriceLadderSummaryStatusReady    PriceLadderSummaryStatus = "ready"
	PriceLadderSummaryStatusDraining PriceLadderSummaryStatus = "draining"
	PriceLadderSummaryStatusStopped  PriceLadderSummaryStatus = "stopped"
)

// PriceLadderSummary is a price ladder summary. Its code is unique within a tenant.
type PriceLadderSummary struct {
	Code    string
	Title   string
	Unit    string
	Country string
	Segment string
	Score   float64
	Status  PriceLadderSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderSummary) IsTerminal() bool {
	switch p.Status {
	case PriceLadderSummaryStatusStopped:
		return true
	}
	return false
}

func (p *PriceLadderSummary) CanMoveTo(next PriceLadderSummaryStatus) bool {
	switch p.Status {
	case PriceLadderSummaryStatusIdle:
		switch next {
		case PriceLadderSummaryStatusReady, PriceLadderSummaryStatusDraining:
			return true
		}
		return false
	case PriceLadderSummaryStatusWarming:
		switch next {
		case PriceLadderSummaryStatusDraining, PriceLadderSummaryStatusStopped:
			return true
		}
		return false
	case PriceLadderSummaryStatusReady:
		switch next {
		case PriceLadderSummaryStatusDraining, PriceLadderSummaryStatusStopped:
			return true
		}
		return false
	case PriceLadderSummaryStatusDraining:
		switch next {
		case PriceLadderSummaryStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderSummary) MoveTo(next PriceLadderSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderSummary) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PriceLadderSummary) MeasuredValue() float64 {
	return p.Score
}

func (p *PriceLadderSummary) Copy() *PriceLadderSummary {
	return &PriceLadderSummary{
		Code:    p.Code,
		Title:   p.Title,
		Unit:    p.Unit,
		Country: p.Country,
		Segment: p.Segment,
		Score:   p.Score,
		Status:  p.Status,
	}
}

func (p *PriceLadderSummary) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPriceLadderSummary starts a price ladder summary in status idle.
func NewPriceLadderSummary(code string, title string) *PriceLadderSummary {
	return &PriceLadderSummary{
		Code:    code,
		Title:   title,
		Unit:    "",
		Country: "",
		Segment: "",
		Score:   0.0,
		Status:  PriceLadderSummaryStatusIdle,
	}
}

// PriceLadderSummaryRule is a rule a price ladder summary must pass. Check returns its problems, or none.
type PriceLadderSummaryRule interface {
	Check(item *PriceLadderSummary) []string
}

type PriceLadderSummaryCountryLengthRule struct {
	MaxLength int
}

var _ PriceLadderSummaryRule = (*PriceLadderSummaryCountryLengthRule)(nil)

func (p *PriceLadderSummaryCountryLengthRule) Check(item *PriceLadderSummary) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderSummaryScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderSummaryRule = (*PriceLadderSummaryScoreRangeRule)(nil)

func (p *PriceLadderSummaryScoreRangeRule) Check(item *PriceLadderSummary) []string {
	value := item.Score
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderSummaryAllowedCountryRule struct {
	Allowed []string
}

var _ PriceLadderSummaryRule = (*PriceLadderSummaryAllowedCountryRule)(nil)

func (p *PriceLadderSummaryAllowedCountryRule) Check(item *PriceLadderSummary) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is below minimum", item.Country)}
	}
	return []string{}
}

type PriceLadderSummaryRequiredCountryRule struct {
	Message string
}

var _ PriceLadderSummaryRule = (*PriceLadderSummaryRequiredCountryRule)(nil)

func (p *PriceLadderSummaryRequiredCountryRule) Check(item *PriceLadderSummary) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderSummaryTitleLengthRule struct {
	MaxLength int
}

var _ PriceLadderSummaryRule = (*PriceLadderSummaryTitleLengthRule)(nil)

func (p *PriceLadderSummaryTitleLengthRule) Check(item *PriceLadderSummary) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderSummaryCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderSummaryRule = (*PriceLadderSummaryCodeLengthRule)(nil)

func (p *PriceLadderSummaryCodeLengthRule) Check(item *PriceLadderSummary) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderSummaryValidator runs every rule of a price ladder summary.
type PriceLadderSummaryValidator struct {
	Rules []PriceLadderSummaryRule
}

func (p *PriceLadderSummaryValidator) Validate(item *PriceLadderSummary) []string {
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

func (p *PriceLadderSummaryValidator) RequireValid(item *PriceLadderSummary) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderSummaryValidator) ValidateAll(items []*PriceLadderSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderSummaryValidator() *PriceLadderSummaryValidator {
	return &PriceLadderSummaryValidator{
		Rules: []PriceLadderSummaryRule{
			&PriceLadderSummaryCountryLengthRule{MaxLength: 32},
			&PriceLadderSummaryScoreRangeRule{Min: 8.5, Max: 3180.1},
			&PriceLadderSummaryAllowedCountryRule{Allowed: []string{"primary", "default", "seasonal"}},
			&PriceLadderSummaryRequiredCountryRule{Message: "price ladder summary needs this field"},
			&PriceLadderSummaryTitleLengthRule{MaxLength: 80},
			&PriceLadderSummaryCodeLengthRule{MaxLength: 80},
		},
	}
}

// PriceLadderSummaryStore keeps price ladder summaries by code.
type PriceLadderSummaryStore interface {
	Find(code string) (*PriceLadderSummary, bool)
	Save(item *PriceLadderSummary)
	Remove(code string) bool
	List() []*PriceLadderSummary
}

// MemoryPriceLadderSummaryStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderSummaryStore struct {
	Items map[string]*PriceLadderSummary
	Order []string
}

var _ PriceLadderSummaryStore = (*MemoryPriceLadderSummaryStore)(nil)

func (m *MemoryPriceLadderSummaryStore) Find(code string) (*PriceLadderSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderSummaryStore) Save(item *PriceLadderSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderSummaryStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderSummaryStore) List() []*PriceLadderSummary {
	out := []*PriceLadderSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderSummaryStore() PriceLadderSummaryStore {
	return &MemoryPriceLadderSummaryStore{Items: map[string]*PriceLadderSummary{}, Order: []string{}}
}

// CachedPriceLadderSummaryStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderSummaryStore struct {
	Inner  PriceLadderSummaryStore
	Cache  *cache.TTLCache[*PriceLadderSummary]
	Hits   int
	Misses int
}

var _ PriceLadderSummaryStore = (*CachedPriceLadderSummaryStore)(nil)

func (c *CachedPriceLadderSummaryStore) Find(code string) (*PriceLadderSummary, bool) {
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

func (c *CachedPriceLadderSummaryStore) Save(item *PriceLadderSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderSummaryStore) List() []*PriceLadderSummary {
	return c.Inner.List()
}

func NewCachedPriceLadderSummaryStore(inner PriceLadderSummaryStore, ttl int, clockValue clock.Clock) PriceLadderSummaryStore {
	return &CachedPriceLadderSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderSummaryQuery selects price ladder summaries. Empty fields match all.
type PriceLadderSummaryQuery struct {
	Unit     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (p *PriceLadderSummaryQuery) Matches(item *PriceLadderSummary) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.Score < p.MinScore {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderSummaryQuery) Apply(items []*PriceLadderSummary) []*PriceLadderSummary {
	matched := collections.Filter(items, func(candidate *PriceLadderSummary) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderSummaries(store PriceLadderSummaryStore, query *PriceLadderSummaryQuery) []*PriceLadderSummary {
	return query.Apply(store.List())
}

// PriceLadderSummaryCoordinator moves price ladder summaries through their life cycle and keeps a journal of
// what it did.
type PriceLadderSummaryCoordinator struct {
	Store     PriceLadderSummaryStore
	Validator *PriceLadderSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PriceLadderSummaryCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderSummaryCoordinator) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder summary %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderSummaryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PriceLadderSummaryCoordinator) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder summary %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderSummaryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PriceLadderSummaryCoordinator) Audit(cutoff int) int {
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

func NewPriceLadderSummaryCoordinator(store PriceLadderSummaryStore, clockValue clock.Clock) *PriceLadderSummaryCoordinator {
	return &PriceLadderSummaryCoordinator{
		Store:     store,
		Validator: DefaultPriceLadderSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePriceLadderSummary runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderSummary() int {
	policy := retry.DefaultPolicy("price-ladder-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PriceLadderSummaryBudgetFit counts how many amounts fit in a budget of 38762.0, in order.
func PriceLadderSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38762.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPriceLadderSummary names the band a price ladder summary score falls in.
func ClassifyPriceLadderSummary(score float64) string {
	if score < 1.7 {
		return "elevated"
	}
	if score < 17.8 {
		return "low"
	}
	if score < 25.3 {
		return "medium"
	}
	if score < 43.8 {
		return "critical"
	}
	return "watch"
}
