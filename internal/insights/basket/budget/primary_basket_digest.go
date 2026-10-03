package budget

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryBasketDigestStatus where a primary basket digest is in its life cycle.
type PrimaryBasketDigestStatus string

const (
	PrimaryBasketDigestStatusIdle     PrimaryBasketDigestStatus = "idle"
	PrimaryBasketDigestStatusWarming  PrimaryBasketDigestStatus = "warming"
	PrimaryBasketDigestStatusReady    PrimaryBasketDigestStatus = "ready"
	PrimaryBasketDigestStatusDraining PrimaryBasketDigestStatus = "draining"
	PrimaryBasketDigestStatusStopped  PrimaryBasketDigestStatus = "stopped"
)

// PrimaryBasketDigest is the record of a primary basket digest and its current status.
type PrimaryBasketDigest struct {
	Code       string
	Title      string
	StartsAt   int
	Pinned     bool
	Brand      string
	BasketSize int
	MarginRate float64
	Phone      string
	Weight     float64
	GraceDays  int
	Sequence   int
	Status     PrimaryBasketDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryBasketDigest) IsTerminal() bool {
	switch p.Status {
	case PrimaryBasketDigestStatusStopped:
		return true
	}
	return false
}

func (p *PrimaryBasketDigest) CanMoveTo(next PrimaryBasketDigestStatus) bool {
	switch p.Status {
	case PrimaryBasketDigestStatusIdle:
		switch next {
		case PrimaryBasketDigestStatusWarming, PrimaryBasketDigestStatusStopped:
			return true
		}
		return false
	case PrimaryBasketDigestStatusWarming:
		return next == PrimaryBasketDigestStatusDraining || next == PrimaryBasketDigestStatusStopped
	case PrimaryBasketDigestStatusReady:
		switch next {
		case PrimaryBasketDigestStatusDraining, PrimaryBasketDigestStatusStopped:
			return true
		}
		return false
	case PrimaryBasketDigestStatusDraining:
		return next == PrimaryBasketDigestStatusStopped
	}
	return false
}

func (p *PrimaryBasketDigest) MoveTo(next PrimaryBasketDigestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary basket digest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryBasketDigest) Label() string {
	return fmt.Sprintf("%v %v", "primary basket digest", p.Code)
}

func (p *PrimaryBasketDigest) ProjectedVolume() float64 {
	return math.Round((float64(p.Sequence)-p.MarginRate)*100) / 100
}

func (p *PrimaryBasketDigest) Copy() *PrimaryBasketDigest {
	return &PrimaryBasketDigest{
		Code:       p.Code,
		Title:      p.Title,
		StartsAt:   p.StartsAt,
		Pinned:     p.Pinned,
		Brand:      p.Brand,
		BasketSize: p.BasketSize,
		MarginRate: p.MarginRate,
		Phone:      p.Phone,
		Weight:     p.Weight,
		GraceDays:  p.GraceDays,
		Sequence:   p.Sequence,
		Status:     p.Status,
	}
}

func (p *PrimaryBasketDigest) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryBasketDigest starts a primary basket digest in status idle.
func NewPrimaryBasketDigest(code string, title string) *PrimaryBasketDigest {
	return &PrimaryBasketDigest{
		Code:       code,
		Title:      title,
		StartsAt:   0,
		Pinned:     false,
		Brand:      "",
		BasketSize: 0,
		MarginRate: 0.0,
		Phone:      "",
		Weight:     0.0,
		GraceDays:  0,
		Sequence:   0,
		Status:     PrimaryBasketDigestStatusIdle,
	}
}

// PrimaryBasketDigestRule is a rule a primary basket digest must pass. Check returns its problems, or none.
type PrimaryBasketDigestRule interface {
	Check(item *PrimaryBasketDigest) []string
}

type PrimaryBasketDigestBrandLengthRule struct {
	MaxLength int
}

var _ PrimaryBasketDigestRule = (*PrimaryBasketDigestBrandLengthRule)(nil)

func (p *PrimaryBasketDigestBrandLengthRule) Check(item *PrimaryBasketDigest) []string {
	size := len(item.Brand)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryBasketDigestTitleLengthRule struct {
	MaxLength int
}

var _ PrimaryBasketDigestRule = (*PrimaryBasketDigestTitleLengthRule)(nil)

func (p *PrimaryBasketDigestTitleLengthRule) Check(item *PrimaryBasketDigest) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryBasketDigestMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryBasketDigestRule = (*PrimaryBasketDigestMarginRateRangeRule)(nil)

func (p *PrimaryBasketDigestMarginRateRangeRule) Check(item *PrimaryBasketDigest) []string {
	value := item.MarginRate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryBasketDigestAllowedPhoneRule struct {
	Allowed []string
}

var _ PrimaryBasketDigestRule = (*PrimaryBasketDigestAllowedPhoneRule)(nil)

func (p *PrimaryBasketDigestAllowedPhoneRule) Check(item *PrimaryBasketDigest) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is blocked", item.Phone)}
	}
	return []string{}
}

// PrimaryBasketDigestValidator runs every rule of a primary basket digest.
type PrimaryBasketDigestValidator struct {
	Rules []PrimaryBasketDigestRule
}

func (p *PrimaryBasketDigestValidator) Validate(item *PrimaryBasketDigest) []string {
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

func (p *PrimaryBasketDigestValidator) RequireValid(item *PrimaryBasketDigest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryBasketDigestValidator) ValidateAll(items []*PrimaryBasketDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryBasketDigestValidator() *PrimaryBasketDigestValidator {
	return &PrimaryBasketDigestValidator{
		Rules: []PrimaryBasketDigestRule{
			&PrimaryBasketDigestBrandLengthRule{MaxLength: 64},
			&PrimaryBasketDigestTitleLengthRule{MaxLength: 3600},
			&PrimaryBasketDigestMarginRateRangeRule{Min: 2.5, Max: 2199.1},
			&PrimaryBasketDigestAllowedPhoneRule{Allowed: []string{"global", "regional", "rolling"}},
		},
	}
}

// PrimaryBasketDigestStore keeps primary basket digests by code.
type PrimaryBasketDigestStore interface {
	Find(code string) (*PrimaryBasketDigest, bool)
	Save(item *PrimaryBasketDigest)
	Remove(code string) bool
	List() []*PrimaryBasketDigest
}

// MemoryPrimaryBasketDigestStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryBasketDigestStore struct {
	Items map[string]*PrimaryBasketDigest
	Order []string
}

var _ PrimaryBasketDigestStore = (*MemoryPrimaryBasketDigestStore)(nil)

func (m *MemoryPrimaryBasketDigestStore) Find(code string) (*PrimaryBasketDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryBasketDigestStore) Save(item *PrimaryBasketDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryBasketDigestStore) Remove(code string) bool {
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

func (m *MemoryPrimaryBasketDigestStore) List() []*PrimaryBasketDigest {
	out := []*PrimaryBasketDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryBasketDigestStore() PrimaryBasketDigestStore {
	return &MemoryPrimaryBasketDigestStore{Items: map[string]*PrimaryBasketDigest{}, Order: []string{}}
}

// CachedPrimaryBasketDigestStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryBasketDigestStore struct {
	Inner  PrimaryBasketDigestStore
	Cache  *cache.TTLCache[*PrimaryBasketDigest]
	Hits   int
	Misses int
}

var _ PrimaryBasketDigestStore = (*CachedPrimaryBasketDigestStore)(nil)

func (c *CachedPrimaryBasketDigestStore) Find(code string) (*PrimaryBasketDigest, bool) {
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

func (c *CachedPrimaryBasketDigestStore) Save(item *PrimaryBasketDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryBasketDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryBasketDigestStore) List() []*PrimaryBasketDigest {
	return c.Inner.List()
}

func NewCachedPrimaryBasketDigestStore(inner PrimaryBasketDigestStore, ttl int, clockValue clock.Clock) PrimaryBasketDigestStore {
	return &CachedPrimaryBasketDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryBasketDigest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryBasketDigestQuery selects primary basket digests. Empty fields match all.
type PrimaryBasketDigestQuery struct {
	Title         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PrimaryBasketDigestQuery) Matches(item *PrimaryBasketDigest) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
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

func (p *PrimaryBasketDigestQuery) Apply(items []*PrimaryBasketDigest) []*PrimaryBasketDigest {
	matched := collections.Filter(items, func(candidate *PrimaryBasketDigest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryBasketDigests(store PrimaryBasketDigestStore, query *PrimaryBasketDigestQuery) []*PrimaryBasketDigest {
	return query.Apply(store.List())
}

// PrimaryBasketDigestStep is one step of the primary basket digest calculation.
type PrimaryBasketDigestStep interface {
	Describe() string
	Adjust(item *PrimaryBasketDigest, value float64) float64
}

type PercentPrimaryBasketDigestAdjuster struct {
	Percent float64
}

var _ PrimaryBasketDigestStep = (*PercentPrimaryBasketDigestAdjuster)(nil)

func (p *PercentPrimaryBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryBasketDigestAdjuster) Adjust(item *PrimaryBasketDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPrimaryBasketDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryBasketDigestStep = (*FlaggedPrimaryBasketDigestAdjuster)(nil)

func (f *FlaggedPrimaryBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryBasketDigestAdjuster) Adjust(item *PrimaryBasketDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPrimaryBasketDigestAdjuster struct {
	Minimum float64
}

var _ PrimaryBasketDigestStep = (*MinimumPrimaryBasketDigestAdjuster)(nil)

func (m *MinimumPrimaryBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryBasketDigestAdjuster) Adjust(item *PrimaryBasketDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPrimaryBasketDigestAdjuster struct {
	Step float64
}

var _ PrimaryBasketDigestStep = (*RoundingPrimaryBasketDigestAdjuster)(nil)

func (r *RoundingPrimaryBasketDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryBasketDigestAdjuster) Adjust(item *PrimaryBasketDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PrimaryBasketDigestEngine runs the primary basket digest steps in order and keeps a trace of each.
type PrimaryBasketDigestEngine struct {
	Steps   []PrimaryBasketDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryBasketDigestEngine) Price(item *PrimaryBasketDigest) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryBasketDigestEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryBasketDigestEngine) EvaluateAll(items []*PrimaryBasketDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryBasketDigestEngine(flagsValue *flags.Registry) *PrimaryBasketDigestEngine {
	return &PrimaryBasketDigestEngine{
		Steps: []PrimaryBasketDigestStep{
			&PercentPrimaryBasketDigestAdjuster{Percent: 5.8},
			&FlaggedPrimaryBasketDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-basket-digest-rolling",
				Percent: -9.1,
			},
			&MinimumPrimaryBasketDigestAdjuster{Minimum: 2.7},
			&RoundingPrimaryBasketDigestAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 99854.2,
	}
}

// NormalizePrimaryBasketDigestCode puts a primary basket digest code in its canonical PBD- form.
func NormalizePrimaryBasketDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PBD-") {
		return clean
	}
	return fmt.Sprintf("PBD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePrimaryBasketDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
