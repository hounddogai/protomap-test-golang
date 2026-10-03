// Package preference holds the pending click reserve preference records of omnichannel's click reserve work,
// and the rules, stores, and calculations around them.
package preference

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingClickReservePreferenceStatus where a pending click reserve preference is in its life cycle.
type PendingClickReservePreferenceStatus string

const (
	PendingClickReservePreferenceStatusIdle     PendingClickReservePreferenceStatus = "idle"
	PendingClickReservePreferenceStatusWarming  PendingClickReservePreferenceStatus = "warming"
	PendingClickReservePreferenceStatusReady    PendingClickReservePreferenceStatus = "ready"
	PendingClickReservePreferenceStatusDraining PendingClickReservePreferenceStatus = "draining"
	PendingClickReservePreferenceStatusStopped  PendingClickReservePreferenceStatus = "stopped"
)

// PendingClickReservePreference is the record of a pending click reserve preference and its current status.
type PendingClickReservePreference struct {
	Code     string
	Label    string
	Amount   float64
	Country  string
	Attempts int
	Locale   string
	Segment  string
	Status   PendingClickReservePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingClickReservePreference) IsTerminal() bool {
	switch p.Status {
	case PendingClickReservePreferenceStatusStopped:
		return true
	}
	return false
}

func (p *PendingClickReservePreference) CanMoveTo(next PendingClickReservePreferenceStatus) bool {
	switch p.Status {
	case PendingClickReservePreferenceStatusIdle:
		return next == PendingClickReservePreferenceStatusWarming || next == PendingClickReservePreferenceStatusStopped
	case PendingClickReservePreferenceStatusWarming:
		switch next {
		case PendingClickReservePreferenceStatusReady, PendingClickReservePreferenceStatusDraining:
			return true
		}
		return false
	case PendingClickReservePreferenceStatusReady:
		switch next {
		case PendingClickReservePreferenceStatusStopped:
			return true
		}
		return false
	case PendingClickReservePreferenceStatusDraining:
		switch next {
		case PendingClickReservePreferenceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PendingClickReservePreference) MoveTo(next PendingClickReservePreferenceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending click reserve preference %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingClickReservePreference) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PendingClickReservePreference) EffectiveExposure() float64 {
	return math.Round((p.Amount+float64(p.Attempts))*100) / 100
}

func (p *PendingClickReservePreference) Copy() *PendingClickReservePreference {
	return &PendingClickReservePreference{
		Code:     p.Code,
		Label:    p.Label,
		Amount:   p.Amount,
		Country:  p.Country,
		Attempts: p.Attempts,
		Locale:   p.Locale,
		Segment:  p.Segment,
		Status:   p.Status,
	}
}

func (p *PendingClickReservePreference) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPendingClickReservePreference starts a pending click reserve preference in status idle.
func NewPendingClickReservePreference(code string, label string) *PendingClickReservePreference {
	return &PendingClickReservePreference{
		Code:     code,
		Label:    label,
		Amount:   0.0,
		Country:  "",
		Attempts: 0,
		Locale:   "",
		Segment:  "",
		Status:   PendingClickReservePreferenceStatusIdle,
	}
}

// PendingClickReservePreferenceStore keeps pending click reserve preferences by code.
type PendingClickReservePreferenceStore interface {
	Find(code string) (*PendingClickReservePreference, bool)
	Save(item *PendingClickReservePreference)
	Remove(code string) bool
	List() []*PendingClickReservePreference
}

// MemoryPendingClickReservePreferenceStore keeps records in memory, in the order they were first saved.
type MemoryPendingClickReservePreferenceStore struct {
	Items map[string]*PendingClickReservePreference
	Order []string
}

var _ PendingClickReservePreferenceStore = (*MemoryPendingClickReservePreferenceStore)(nil)

func (m *MemoryPendingClickReservePreferenceStore) Find(code string) (*PendingClickReservePreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingClickReservePreferenceStore) Save(item *PendingClickReservePreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingClickReservePreferenceStore) Remove(code string) bool {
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

func (m *MemoryPendingClickReservePreferenceStore) List() []*PendingClickReservePreference {
	out := []*PendingClickReservePreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingClickReservePreferenceStore() PendingClickReservePreferenceStore {
	return &MemoryPendingClickReservePreferenceStore{
		Items: map[string]*PendingClickReservePreference{},
		Order: []string{},
	}
}

// CachedPendingClickReservePreferenceStore serves reads from a short-lived cache in front of another store.
type CachedPendingClickReservePreferenceStore struct {
	Inner  PendingClickReservePreferenceStore
	Cache  *cache.TTLCache[*PendingClickReservePreference]
	Hits   int
	Misses int
}

var _ PendingClickReservePreferenceStore = (*CachedPendingClickReservePreferenceStore)(nil)

func (c *CachedPendingClickReservePreferenceStore) Find(code string) (*PendingClickReservePreference, bool) {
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

func (c *CachedPendingClickReservePreferenceStore) Save(item *PendingClickReservePreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingClickReservePreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingClickReservePreferenceStore) List() []*PendingClickReservePreference {
	return c.Inner.List()
}

func NewCachedPendingClickReservePreferenceStore(inner PendingClickReservePreferenceStore, ttl int, clockValue clock.Clock) PendingClickReservePreferenceStore {
	return &CachedPendingClickReservePreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingClickReservePreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingClickReservePreferenceQuery selects pending click reserve preferences. Empty fields match all.
type PendingClickReservePreferenceQuery struct {
	Country   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (p *PendingClickReservePreferenceQuery) Matches(item *PendingClickReservePreference) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.Amount < p.MinAmount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingClickReservePreferenceQuery) Apply(items []*PendingClickReservePreference) []*PendingClickReservePreference {
	matched := collections.Filter(items, func(candidate *PendingClickReservePreference) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingClickReservePreferences(store PendingClickReservePreferenceStore, query *PendingClickReservePreferenceQuery) []*PendingClickReservePreference {
	return query.Apply(store.List())
}

// PendingClickReservePreferenceModifier is one step of the pending click reserve preference calculation.
type PendingClickReservePreferenceModifier interface {
	Describe() string
	Adjust(item *PendingClickReservePreference, value float64) float64
}

type FlaggedPendingClickReservePreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingClickReservePreferenceModifier = (*FlaggedPendingClickReservePreferenceAdjuster)(nil)

func (f *FlaggedPendingClickReservePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingClickReservePreferenceAdjuster) Adjust(item *PendingClickReservePreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPendingClickReservePreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingClickReservePreferenceModifier = (*TieredPendingClickReservePreferenceAdjuster)(nil)

func (tpcrpa *TieredPendingClickReservePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpcrpa.Bounds))
}

func (tpcrpa *TieredPendingClickReservePreferenceAdjuster) Adjust(item *PendingClickReservePreference, value float64) float64 {
	for index := range len(tpcrpa.Bounds) {
		if value <= tpcrpa.Bounds[index] && index < len(tpcrpa.Rates) {
			return value * tpcrpa.Rates[index]
		}
	}
	return value
}

type CountryPendingClickReservePreferenceAdjuster struct {
	Factors map[string]float64
}

var _ PendingClickReservePreferenceModifier = (*CountryPendingClickReservePreferenceAdjuster)(nil)

func (c *CountryPendingClickReservePreferenceAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPendingClickReservePreferenceAdjuster) Adjust(item *PendingClickReservePreference, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPendingClickReservePreferenceAdjuster struct {
	Cap float64
}

var _ PendingClickReservePreferenceModifier = (*CapPendingClickReservePreferenceAdjuster)(nil)

func (c *CapPendingClickReservePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingClickReservePreferenceAdjuster) Adjust(item *PendingClickReservePreference, value float64) float64 {
	return min(value, c.Cap)
}

// PendingClickReservePreferenceEngine runs the pending click reserve preference steps in order and keeps a
// trace of each.
type PendingClickReservePreferenceEngine struct {
	Steps   []PendingClickReservePreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingClickReservePreferenceEngine) Evaluate(item *PendingClickReservePreference) float64 {
	current := item.EffectiveExposure()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PendingClickReservePreferenceEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingClickReservePreferenceEngine) EvaluateAll(items []*PendingClickReservePreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingClickReservePreferenceEngine(flagsValue *flags.Registry) *PendingClickReservePreferenceEngine {
	return &PendingClickReservePreferenceEngine{
		Steps: []PendingClickReservePreferenceModifier{
			&FlaggedPendingClickReservePreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-click-reserve-preference-primary",
				Percent: -1.5,
			},
			&TieredPendingClickReservePreferenceAdjuster{
				Bounds: []float64{2461.0, 6237.0},
				Rates:  []float64{1.09, 1.2},
			},
			&CountryPendingClickReservePreferenceAdjuster{Factors: map[string]float64{"east": 0.81}},
			&CapPendingClickReservePreferenceAdjuster{Cap: 40665.0},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 42428.1,
	}
}

// PendingClickReservePreferenceView how screens and exports show a pending click reserve preference.
type PendingClickReservePreferenceView struct {
	Code         string
	Label        string
	Amount       string
	CountryText  string
	AttemptsText string
	Locale       string
	SegmentText  string
	StatusLabel  string
}

func ToPendingClickReservePreferenceView(item *PendingClickReservePreference) *PendingClickReservePreferenceView {
	return &PendingClickReservePreferenceView{
		Code:         text.Truncate(item.Code, 120),
		Label:        item.Label,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CountryText:  item.Country,
		AttemptsText: strconv.Itoa(item.Attempts),
		Locale:       item.Locale,
		SegmentText:  item.Segment,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingClickReservePreferenceViews(items []*PendingClickReservePreference) []*PendingClickReservePreferenceView {
	views := []*PendingClickReservePreferenceView{}
	for _, item := range items {
		views = append(views, ToPendingClickReservePreferenceView(item))
	}
	return views
}

func SumPendingClickReservePreferenceView(view *PendingClickReservePreferenceView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedAmount + float64(parsedAttempts), nil
}

// ProbePendingClickReservePreference runs the default retry policy against a probe that succeeds late.
func ProbePendingClickReservePreference() int {
	policy := retry.DefaultPolicy("pending-click-reserve-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PendingClickReservePreferenceBudgetFit counts how many amounts fit in a budget of 40524.0, in order.
func PendingClickReservePreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40524.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingClickReservePreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
