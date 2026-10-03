package allocation

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderForecastStatus where a price ladder forecast is in its life cycle.
type PriceLadderForecastStatus string

const (
	PriceLadderForecastStatusIdle     PriceLadderForecastStatus = "idle"
	PriceLadderForecastStatusWarming  PriceLadderForecastStatus = "warming"
	PriceLadderForecastStatusReady    PriceLadderForecastStatus = "ready"
	PriceLadderForecastStatusDraining PriceLadderForecastStatus = "draining"
	PriceLadderForecastStatusStopped  PriceLadderForecastStatus = "stopped"
)

// PriceLadderForecast is a price ladder forecast as the price ladder team keeps it.
type PriceLadderForecast struct {
	Code       string
	Title      string
	Label      string
	Priority   int
	Attributes map[string]string
	Ratio      float64
	BatchSize  int
	StartsAt   int
	Source     string
	Status     PriceLadderForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderForecast) IsTerminal() bool {
	switch p.Status {
	case PriceLadderForecastStatusStopped:
		return true
	}
	return false
}

func (p *PriceLadderForecast) CanMoveTo(next PriceLadderForecastStatus) bool {
	switch p.Status {
	case PriceLadderForecastStatusIdle:
		switch next {
		case PriceLadderForecastStatusDraining, PriceLadderForecastStatusStopped:
			return true
		}
		return false
	case PriceLadderForecastStatusWarming:
		return next == PriceLadderForecastStatusReady || next == PriceLadderForecastStatusDraining
	case PriceLadderForecastStatusReady:
		switch next {
		case PriceLadderForecastStatusDraining, PriceLadderForecastStatusStopped:
			return true
		}
		return false
	case PriceLadderForecastStatusDraining:
		return next == PriceLadderForecastStatusStopped
	}
	return false
}

func (p *PriceLadderForecast) MoveTo(next PriceLadderForecastStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder forecast %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "price ladder forecast", p.Code)
}

func (p *PriceLadderForecast) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PriceLadderForecast) WeightedTotal() float64 {
	return math.Round((p.Ratio+float64(p.StartsAt))*100) / 100
}

func (p *PriceLadderForecast) Copy() *PriceLadderForecast {
	return &PriceLadderForecast{
		Code:       p.Code,
		Title:      p.Title,
		Label:      p.Label,
		Priority:   p.Priority,
		Attributes: p.Attributes,
		Ratio:      p.Ratio,
		BatchSize:  p.BatchSize,
		StartsAt:   p.StartsAt,
		Source:     p.Source,
		Status:     p.Status,
	}
}

func (p *PriceLadderForecast) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPriceLadderForecast starts a price ladder forecast in status idle.
func NewPriceLadderForecast(code string, title string) *PriceLadderForecast {
	return &PriceLadderForecast{
		Code:       code,
		Title:      title,
		Label:      "",
		Priority:   0,
		Attributes: map[string]string{},
		Ratio:      0.0,
		BatchSize:  0,
		StartsAt:   0,
		Source:     "",
		Status:     PriceLadderForecastStatusIdle,
	}
}

// PriceLadderForecastRule is a rule a price ladder forecast must pass. Check returns its problems, or none.
type PriceLadderForecastRule interface {
	Check(item *PriceLadderForecast) []string
}

type PriceLadderForecastSourceLengthRule struct {
	MaxLength int
}

var _ PriceLadderForecastRule = (*PriceLadderForecastSourceLengthRule)(nil)

func (p *PriceLadderForecastSourceLengthRule) Check(item *PriceLadderForecast) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderForecastRequiredTitleRule struct {
	Message string
}

var _ PriceLadderForecastRule = (*PriceLadderForecastRequiredTitleRule)(nil)

func (p *PriceLadderForecastRequiredTitleRule) Check(item *PriceLadderForecast) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderForecastRequiredLabelRule struct {
	Message string
}

var _ PriceLadderForecastRule = (*PriceLadderForecastRequiredLabelRule)(nil)

func (p *PriceLadderForecastRequiredLabelRule) Check(item *PriceLadderForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderForecastLabelLengthRule struct {
	MaxLength int
}

var _ PriceLadderForecastRule = (*PriceLadderForecastLabelLengthRule)(nil)

func (p *PriceLadderForecastLabelLengthRule) Check(item *PriceLadderForecast) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderForecastCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderForecastRule = (*PriceLadderForecastCodeLengthRule)(nil)

func (p *PriceLadderForecastCodeLengthRule) Check(item *PriceLadderForecast) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderForecastValidator runs every rule of a price ladder forecast.
type PriceLadderForecastValidator struct {
	Rules []PriceLadderForecastRule
}

func (p *PriceLadderForecastValidator) Validate(item *PriceLadderForecast) []string {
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

func (p *PriceLadderForecastValidator) RequireValid(item *PriceLadderForecast) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderForecastValidator) ValidateAll(items []*PriceLadderForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderForecastValidator() *PriceLadderForecastValidator {
	return &PriceLadderForecastValidator{
		Rules: []PriceLadderForecastRule{
			&PriceLadderForecastSourceLengthRule{MaxLength: 64},
			&PriceLadderForecastRequiredTitleRule{Message: "price ladder forecast needs a value"},
			&PriceLadderForecastRequiredLabelRule{Message: "price ladder forecast needs an entry"},
			&PriceLadderForecastLabelLengthRule{MaxLength: 3600},
			&PriceLadderForecastCodeLengthRule{MaxLength: 1000},
		},
	}
}

// PriceLadderForecastStore keeps price ladder forecasts by code.
type PriceLadderForecastStore interface {
	Find(code string) (*PriceLadderForecast, bool)
	Save(item *PriceLadderForecast)
	Remove(code string) bool
	List() []*PriceLadderForecast
}

// MemoryPriceLadderForecastStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderForecastStore struct {
	Items map[string]*PriceLadderForecast
	Order []string
}

var _ PriceLadderForecastStore = (*MemoryPriceLadderForecastStore)(nil)

func (m *MemoryPriceLadderForecastStore) Find(code string) (*PriceLadderForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderForecastStore) Save(item *PriceLadderForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderForecastStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderForecastStore) List() []*PriceLadderForecast {
	out := []*PriceLadderForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderForecastStore() PriceLadderForecastStore {
	return &MemoryPriceLadderForecastStore{Items: map[string]*PriceLadderForecast{}, Order: []string{}}
}

// CachedPriceLadderForecastStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderForecastStore struct {
	Inner  PriceLadderForecastStore
	Cache  *cache.TTLCache[*PriceLadderForecast]
	Hits   int
	Misses int
}

var _ PriceLadderForecastStore = (*CachedPriceLadderForecastStore)(nil)

func (c *CachedPriceLadderForecastStore) Find(code string) (*PriceLadderForecast, bool) {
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

func (c *CachedPriceLadderForecastStore) Save(item *PriceLadderForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderForecastStore) List() []*PriceLadderForecast {
	return c.Inner.List()
}

func NewCachedPriceLadderForecastStore(inner PriceLadderForecastStore, ttl int, clockValue clock.Clock) PriceLadderForecastStore {
	return &CachedPriceLadderForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderForecast](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderForecastQuery selects price ladder forecasts. Empty fields match all.
type PriceLadderForecastQuery struct {
	Source      string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PriceLadderForecastQuery) Matches(item *PriceLadderForecast) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.StartsAt < p.MinStartsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderForecastQuery) Apply(items []*PriceLadderForecast) []*PriceLadderForecast {
	matched := collections.Filter(items, func(candidate *PriceLadderForecast) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderForecasts(store PriceLadderForecastStore, query *PriceLadderForecastQuery) []*PriceLadderForecast {
	return query.Apply(store.List())
}

// PriceLadderForecastCoordinator moves price ladder forecasts through their life cycle and keeps a journal of
// what it did.
type PriceLadderForecastCoordinator struct {
	Store     PriceLadderForecastStore
	Validator *PriceLadderForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PriceLadderForecastCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderForecastCoordinator) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder forecast %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderForecastStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PriceLadderForecastCoordinator) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder forecast %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderForecastStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PriceLadderForecastCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewPriceLadderForecastCoordinator(store PriceLadderForecastStore, clockValue clock.Clock) *PriceLadderForecastCoordinator {
	return &PriceLadderForecastCoordinator{
		Store:     store,
		Validator: DefaultPriceLadderForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PriceLadderForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PriceLadderForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func PriceLadderForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPriceLadderForecast names the band a price ladder forecast score falls in.
func ClassifyPriceLadderForecast(score float64) string {
	if score < 37.0 {
		return "watch"
	}
	if score < 55.6 {
		return "critical"
	}
	return "medium"
}
