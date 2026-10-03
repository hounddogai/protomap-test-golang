package mapping

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingFeeEstimateStatus where a pending fee estimate is in its life cycle.
type PendingFeeEstimateStatus string

const (
	PendingFeeEstimateStatusIdle     PendingFeeEstimateStatus = "idle"
	PendingFeeEstimateStatusWarming  PendingFeeEstimateStatus = "warming"
	PendingFeeEstimateStatusReady    PendingFeeEstimateStatus = "ready"
	PendingFeeEstimateStatusDraining PendingFeeEstimateStatus = "draining"
	PendingFeeEstimateStatusStopped  PendingFeeEstimateStatus = "stopped"
)

// PendingFeeEstimate is one pending fee estimate, with what the planners need to act on it.
type PendingFeeEstimate struct {
	Code         string
	Name         string
	Region       string
	SKU          string
	Source       string
	DiscountRate float64
	Segment      string
	Status       PendingFeeEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingFeeEstimate) IsTerminal() bool {
	switch p.Status {
	case PendingFeeEstimateStatusStopped:
		return true
	}
	return false
}

func (p *PendingFeeEstimate) CanMoveTo(next PendingFeeEstimateStatus) bool {
	switch p.Status {
	case PendingFeeEstimateStatusIdle:
		switch next {
		case PendingFeeEstimateStatusWarming, PendingFeeEstimateStatusStopped:
			return true
		}
		return false
	case PendingFeeEstimateStatusWarming:
		switch next {
		case PendingFeeEstimateStatusReady:
			return true
		}
		return false
	case PendingFeeEstimateStatusReady:
		switch next {
		case PendingFeeEstimateStatusDraining:
			return true
		}
		return false
	case PendingFeeEstimateStatusDraining:
		return next == PendingFeeEstimateStatusStopped
	}
	return false
}

func (p *PendingFeeEstimate) MoveTo(next PendingFeeEstimateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending fee estimate %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingFeeEstimate) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PendingFeeEstimate) MeasuredValue() float64 {
	return p.DiscountRate
}

func (p *PendingFeeEstimate) Copy() *PendingFeeEstimate {
	return &PendingFeeEstimate{
		Code:         p.Code,
		Name:         p.Name,
		Region:       p.Region,
		SKU:          p.SKU,
		Source:       p.Source,
		DiscountRate: p.DiscountRate,
		Segment:      p.Segment,
		Status:       p.Status,
	}
}

func (p *PendingFeeEstimate) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPendingFeeEstimate starts a pending fee estimate in status idle.
func NewPendingFeeEstimate(code string, name string) *PendingFeeEstimate {
	return &PendingFeeEstimate{
		Code:         code,
		Name:         name,
		Region:       "",
		SKU:          "",
		Source:       "",
		DiscountRate: 0.0,
		Segment:      "",
		Status:       PendingFeeEstimateStatusIdle,
	}
}

// PendingFeeEstimateRule is a rule a pending fee estimate must pass. Check returns its problems, or none.
type PendingFeeEstimateRule interface {
	Check(item *PendingFeeEstimate) []string
}

type PendingFeeEstimateRequiredSKURule struct {
	Message string
}

var _ PendingFeeEstimateRule = (*PendingFeeEstimateRequiredSKURule)(nil)

func (p *PendingFeeEstimateRequiredSKURule) Check(item *PendingFeeEstimate) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingFeeEstimateSKULengthRule struct {
	MaxLength int
}

var _ PendingFeeEstimateRule = (*PendingFeeEstimateSKULengthRule)(nil)

func (p *PendingFeeEstimateSKULengthRule) Check(item *PendingFeeEstimate) []string {
	size := len(item.SKU)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingFeeEstimateRequiredRegionRule struct {
	Message string
}

var _ PendingFeeEstimateRule = (*PendingFeeEstimateRequiredRegionRule)(nil)

func (p *PendingFeeEstimateRequiredRegionRule) Check(item *PendingFeeEstimate) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingFeeEstimateValidator runs every rule of a pending fee estimate.
type PendingFeeEstimateValidator struct {
	Rules []PendingFeeEstimateRule
}

func (p *PendingFeeEstimateValidator) Validate(item *PendingFeeEstimate) []string {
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

func (p *PendingFeeEstimateValidator) RequireValid(item *PendingFeeEstimate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingFeeEstimateValidator) ValidateAll(items []*PendingFeeEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingFeeEstimateValidator() *PendingFeeEstimateValidator {
	return &PendingFeeEstimateValidator{
		Rules: []PendingFeeEstimateRule{
			&PendingFeeEstimateRequiredSKURule{Message: "pending fee estimate needs this field"},
			&PendingFeeEstimateSKULengthRule{MaxLength: 32},
			&PendingFeeEstimateRequiredRegionRule{Message: "pending fee estimate needs an entry"},
		},
	}
}

// PendingFeeEstimateStore keeps pending fee estimates by code.
type PendingFeeEstimateStore interface {
	Find(code string) (*PendingFeeEstimate, bool)
	Save(item *PendingFeeEstimate)
	Remove(code string) bool
	List() []*PendingFeeEstimate
}

// MemoryPendingFeeEstimateStore keeps records in memory, in the order they were first saved.
type MemoryPendingFeeEstimateStore struct {
	Items map[string]*PendingFeeEstimate
	Order []string
}

var _ PendingFeeEstimateStore = (*MemoryPendingFeeEstimateStore)(nil)

func (m *MemoryPendingFeeEstimateStore) Find(code string) (*PendingFeeEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingFeeEstimateStore) Save(item *PendingFeeEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingFeeEstimateStore) Remove(code string) bool {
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

func (m *MemoryPendingFeeEstimateStore) List() []*PendingFeeEstimate {
	out := []*PendingFeeEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingFeeEstimateStore() PendingFeeEstimateStore {
	return &MemoryPendingFeeEstimateStore{Items: map[string]*PendingFeeEstimate{}, Order: []string{}}
}

// CachedPendingFeeEstimateStore serves reads from a short-lived cache in front of another store.
type CachedPendingFeeEstimateStore struct {
	Inner  PendingFeeEstimateStore
	Cache  *cache.TTLCache[*PendingFeeEstimate]
	Hits   int
	Misses int
}

var _ PendingFeeEstimateStore = (*CachedPendingFeeEstimateStore)(nil)

func (c *CachedPendingFeeEstimateStore) Find(code string) (*PendingFeeEstimate, bool) {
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

func (c *CachedPendingFeeEstimateStore) Save(item *PendingFeeEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingFeeEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingFeeEstimateStore) List() []*PendingFeeEstimate {
	return c.Inner.List()
}

func NewCachedPendingFeeEstimateStore(inner PendingFeeEstimateStore, ttl int, clockValue clock.Clock) PendingFeeEstimateStore {
	return &CachedPendingFeeEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingFeeEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingFeeEstimateQuery selects pending fee estimates. Empty fields match all.
type PendingFeeEstimateQuery struct {
	Region          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (p *PendingFeeEstimateQuery) Matches(item *PendingFeeEstimate) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.DiscountRate < p.MinDiscountRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingFeeEstimateQuery) Apply(items []*PendingFeeEstimate) []*PendingFeeEstimate {
	matched := collections.Filter(items, func(candidate *PendingFeeEstimate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingFeeEstimates(store PendingFeeEstimateStore, query *PendingFeeEstimateQuery) []*PendingFeeEstimate {
	return query.Apply(store.List())
}

// PendingFeeEstimateService moves pending fee estimates through their life cycle and keeps a journal of what
// it did.
type PendingFeeEstimateService struct {
	Store     PendingFeeEstimateStore
	Validator *PendingFeeEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PendingFeeEstimateService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingFeeEstimateService) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending fee estimate %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingFeeEstimateStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PendingFeeEstimateService) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending fee estimate %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingFeeEstimateStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PendingFeeEstimateService) Audit(cutoff int) int {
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

func NewPendingFeeEstimateService(store PendingFeeEstimateStore, clockValue clock.Clock) *PendingFeeEstimateService {
	return &PendingFeeEstimateService{
		Store:     store,
		Validator: DefaultPendingFeeEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PendingFeeEstimateBudgetFit counts how many amounts fit in a budget of 92735.0, in order.
func PendingFeeEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92735.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePendingFeeEstimateCode puts a pending fee estimate code in its canonical PFE- form.
func NormalizePendingFeeEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PFE-") {
		return clean
	}
	return fmt.Sprintf("PFE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPendingFeeEstimate names the band a pending fee estimate score falls in.
func ClassifyPendingFeeEstimate(score float64) string {
	if score < 41.4 {
		return "minimal"
	}
	if score < 55.2 {
		return "elevated"
	}
	return "watch"
}
