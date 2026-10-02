// Package agreement holds the onboarding agreement records of vendorhub's onboarding work, and the rules,
// stores, and calculations around them.
package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingAgreementStatus where a onboarding agreement is in its life cycle.
type OnboardingAgreementStatus string

const (
	OnboardingAgreementStatusNew     OnboardingAgreementStatus = "new"
	OnboardingAgreementStatusQueued  OnboardingAgreementStatus = "queued"
	OnboardingAgreementStatusRunning OnboardingAgreementStatus = "running"
	OnboardingAgreementStatusDone    OnboardingAgreementStatus = "done"
	OnboardingAgreementStatusFailed  OnboardingAgreementStatus = "failed"
)

// OnboardingAgreement is a onboarding agreement. Its code is unique within a tenant.
type OnboardingAgreement struct {
	Code            string
	Title           string
	DurationMinutes int
	Threshold       float64
	ListPrice       float64
	Attempts        int
	Amount          float64
	CreatedAt       int
	Currency        string
	PromoCode       string
	Status          OnboardingAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingAgreement) IsTerminal() bool {
	switch o.Status {
	case OnboardingAgreementStatusFailed:
		return true
	}
	return false
}

func (o *OnboardingAgreement) CanMoveTo(next OnboardingAgreementStatus) bool {
	switch o.Status {
	case OnboardingAgreementStatusNew:
		switch next {
		case OnboardingAgreementStatusQueued, OnboardingAgreementStatusDone:
			return true
		}
		return false
	case OnboardingAgreementStatusQueued:
		return next == OnboardingAgreementStatusRunning
	case OnboardingAgreementStatusRunning:
		return next == OnboardingAgreementStatusDone
	case OnboardingAgreementStatusDone:
		return next == OnboardingAgreementStatusFailed
	}
	return false
}

func (o *OnboardingAgreement) MoveTo(next OnboardingAgreementStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding agreement %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingAgreement) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Title)
}

func (o *OnboardingAgreement) AdjustedVolume() float64 {
	return math.Round((float64(o.DurationMinutes)+float64(o.Attempts))*100) / 100
}

func (o *OnboardingAgreement) Copy() *OnboardingAgreement {
	return &OnboardingAgreement{
		Code:            o.Code,
		Title:           o.Title,
		DurationMinutes: o.DurationMinutes,
		Threshold:       o.Threshold,
		ListPrice:       o.ListPrice,
		Attempts:        o.Attempts,
		Amount:          o.Amount,
		CreatedAt:       o.CreatedAt,
		Currency:        o.Currency,
		PromoCode:       o.PromoCode,
		Status:          o.Status,
	}
}

func (o *OnboardingAgreement) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingAgreement starts a onboarding agreement in status new.
func NewOnboardingAgreement(code string, title string) *OnboardingAgreement {
	return &OnboardingAgreement{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Threshold:       0.0,
		ListPrice:       0.0,
		Attempts:        0,
		Amount:          0.0,
		CreatedAt:       0,
		Currency:        "",
		PromoCode:       "",
		Status:          OnboardingAgreementStatusNew,
	}
}

// OnboardingAgreementStore keeps onboarding agreements by code.
type OnboardingAgreementStore interface {
	Find(code string) (*OnboardingAgreement, bool)
	Save(item *OnboardingAgreement)
	Remove(code string) bool
	List() []*OnboardingAgreement
}

// MemoryOnboardingAgreementStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingAgreementStore struct {
	Items map[string]*OnboardingAgreement
	Order []string
}

var _ OnboardingAgreementStore = (*MemoryOnboardingAgreementStore)(nil)

func (m *MemoryOnboardingAgreementStore) Find(code string) (*OnboardingAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingAgreementStore) Save(item *OnboardingAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingAgreementStore) Remove(code string) bool {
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

func (m *MemoryOnboardingAgreementStore) List() []*OnboardingAgreement {
	out := []*OnboardingAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingAgreementStore() OnboardingAgreementStore {
	return &MemoryOnboardingAgreementStore{Items: map[string]*OnboardingAgreement{}, Order: []string{}}
}

// CachedOnboardingAgreementStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingAgreementStore struct {
	Inner  OnboardingAgreementStore
	Cache  *cache.TTLCache[*OnboardingAgreement]
	Hits   int
	Misses int
}

var _ OnboardingAgreementStore = (*CachedOnboardingAgreementStore)(nil)

func (c *CachedOnboardingAgreementStore) Find(code string) (*OnboardingAgreement, bool) {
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

func (c *CachedOnboardingAgreementStore) Save(item *OnboardingAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingAgreementStore) List() []*OnboardingAgreement {
	return c.Inner.List()
}

func NewCachedOnboardingAgreementStore(inner OnboardingAgreementStore, ttl int, clockValue clock.Clock) OnboardingAgreementStore {
	return &CachedOnboardingAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingAgreementQuery selects onboarding agreements. Empty fields match all.
type OnboardingAgreementQuery struct {
	Title     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (o *OnboardingAgreementQuery) Matches(item *OnboardingAgreement) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Amount < o.MinAmount {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingAgreementQuery) Apply(items []*OnboardingAgreement) []*OnboardingAgreement {
	matched := collections.Filter(items, func(candidate *OnboardingAgreement) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingAgreements(store OnboardingAgreementStore, query *OnboardingAgreementQuery) []*OnboardingAgreement {
	return query.Apply(store.List())
}

// OnboardingAgreementFactor is one step of the onboarding agreement calculation.
type OnboardingAgreementFactor interface {
	Describe() string
	Adjust(item *OnboardingAgreement, value float64) float64
}

type CapOnboardingAgreementAdjuster struct {
	Cap float64
}

var _ OnboardingAgreementFactor = (*CapOnboardingAgreementAdjuster)(nil)

func (c *CapOnboardingAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingAgreementAdjuster) Adjust(item *OnboardingAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type TieredOnboardingAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingAgreementFactor = (*TieredOnboardingAgreementAdjuster)(nil)

func (toaa *TieredOnboardingAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toaa.Bounds))
}

func (toaa *TieredOnboardingAgreementAdjuster) Adjust(item *OnboardingAgreement, value float64) float64 {
	for index := range len(toaa.Bounds) {
		if value <= toaa.Bounds[index] && index < len(toaa.Rates) {
			return value * toaa.Rates[index]
		}
	}
	return value
}

type MinimumOnboardingAgreementAdjuster struct {
	Minimum float64
}

var _ OnboardingAgreementFactor = (*MinimumOnboardingAgreementAdjuster)(nil)

func (m *MinimumOnboardingAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingAgreementAdjuster) Adjust(item *OnboardingAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentOnboardingAgreementAdjuster struct {
	Percent float64
}

var _ OnboardingAgreementFactor = (*PercentOnboardingAgreementAdjuster)(nil)

func (p *PercentOnboardingAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingAgreementAdjuster) Adjust(item *OnboardingAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleOnboardingAgreementAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingAgreementFactor = (*TitleOnboardingAgreementAdjuster)(nil)

func (toaa *TitleOnboardingAgreementAdjuster) Describe() string {
	return "by title"
}

func (toaa *TitleOnboardingAgreementAdjuster) Adjust(item *OnboardingAgreement, value float64) float64 {
	factor, ok := toaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OnboardingAgreementEngine runs the onboarding agreement steps in order and keeps a trace of each.
type OnboardingAgreementEngine struct {
	Steps   []OnboardingAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingAgreementEngine) Compute(item *OnboardingAgreement) float64 {
	current := item.AdjustedVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingAgreementEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingAgreementEngine) EvaluateAll(items []*OnboardingAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOnboardingAgreementEngine() *OnboardingAgreementEngine {
	return &OnboardingAgreementEngine{
		Steps: []OnboardingAgreementFactor{
			&CapOnboardingAgreementAdjuster{Cap: 24497.0},
			&TieredOnboardingAgreementAdjuster{
				Bounds: []float64{1171.0, 4745.0, 5509.0, 8883.0},
				Rates:  []float64{0.83, 1.17, 1.17, 0.87},
			},
			&MinimumOnboardingAgreementAdjuster{Minimum: 18.4},
			&PercentOnboardingAgreementAdjuster{Percent: 13.8},
			&TitleOnboardingAgreementAdjuster{
				Factors: map[string]float64{"south": 0.82, "east": 0.78, "west": 0.97},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 29471.4,
	}
}

func OnboardingAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeOnboardingAgreement runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingAgreement() int {
	policy := retry.DefaultPolicy("onboarding-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
