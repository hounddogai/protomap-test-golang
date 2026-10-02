package draft

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryAppointmentBundleStatus where a primary appointment bundle is in its life cycle.
type PrimaryAppointmentBundleStatus string

const (
	PrimaryAppointmentBundleStatusCreated   PrimaryAppointmentBundleStatus = "created"
	PrimaryAppointmentBundleStatusValidated PrimaryAppointmentBundleStatus = "validated"
	PrimaryAppointmentBundleStatusPublished PrimaryAppointmentBundleStatus = "published"
	PrimaryAppointmentBundleStatusRetired   PrimaryAppointmentBundleStatus = "retired"
)

// PrimaryAppointmentBundle is the record of a primary appointment bundle and its current status.
type PrimaryAppointmentBundle struct {
	Code         string
	Name         string
	Aisle        string
	ContactEmail string
	ExternalRef  string
	Tags         []string
	StartsAt     int
	Status       PrimaryAppointmentBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryAppointmentBundle) IsTerminal() bool {
	switch p.Status {
	case PrimaryAppointmentBundleStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryAppointmentBundle) CanMoveTo(next PrimaryAppointmentBundleStatus) bool {
	switch p.Status {
	case PrimaryAppointmentBundleStatusCreated:
		return next == PrimaryAppointmentBundleStatusPublished || next == PrimaryAppointmentBundleStatusRetired
	case PrimaryAppointmentBundleStatusValidated:
		return next == PrimaryAppointmentBundleStatusPublished
	case PrimaryAppointmentBundleStatusPublished:
		return next == PrimaryAppointmentBundleStatusRetired
	}
	return false
}

func (p *PrimaryAppointmentBundle) MoveTo(next PrimaryAppointmentBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary appointment bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryAppointmentBundle) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PrimaryAppointmentBundle) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PrimaryAppointmentBundle) MeasuredValue() float64 {
	return float64(p.StartsAt)
}

func (p *PrimaryAppointmentBundle) Copy() *PrimaryAppointmentBundle {
	return &PrimaryAppointmentBundle{
		Code:         p.Code,
		Name:         p.Name,
		Aisle:        p.Aisle,
		ContactEmail: p.ContactEmail,
		ExternalRef:  p.ExternalRef,
		Tags:         p.Tags,
		StartsAt:     p.StartsAt,
		Status:       p.Status,
	}
}

func (p *PrimaryAppointmentBundle) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryAppointmentBundle starts a primary appointment bundle in status created.
func NewPrimaryAppointmentBundle(code string, name string) *PrimaryAppointmentBundle {
	return &PrimaryAppointmentBundle{
		Code:         code,
		Name:         name,
		Aisle:        "",
		ContactEmail: "",
		ExternalRef:  "",
		Tags:         []string{},
		StartsAt:     0,
		Status:       PrimaryAppointmentBundleStatusCreated,
	}
}

// PrimaryAppointmentBundleStore keeps primary appointment bundles by code.
type PrimaryAppointmentBundleStore interface {
	Find(code string) (*PrimaryAppointmentBundle, bool)
	Save(item *PrimaryAppointmentBundle)
	Remove(code string) bool
	List() []*PrimaryAppointmentBundle
}

// MemoryPrimaryAppointmentBundleStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryAppointmentBundleStore struct {
	Items map[string]*PrimaryAppointmentBundle
	Order []string
}

var _ PrimaryAppointmentBundleStore = (*MemoryPrimaryAppointmentBundleStore)(nil)

func (m *MemoryPrimaryAppointmentBundleStore) Find(code string) (*PrimaryAppointmentBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryAppointmentBundleStore) Save(item *PrimaryAppointmentBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryAppointmentBundleStore) Remove(code string) bool {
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

func (m *MemoryPrimaryAppointmentBundleStore) List() []*PrimaryAppointmentBundle {
	out := []*PrimaryAppointmentBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryAppointmentBundleStore() PrimaryAppointmentBundleStore {
	return &MemoryPrimaryAppointmentBundleStore{
		Items: map[string]*PrimaryAppointmentBundle{},
		Order: []string{},
	}
}

// CachedPrimaryAppointmentBundleStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryAppointmentBundleStore struct {
	Inner  PrimaryAppointmentBundleStore
	Cache  *cache.TTLCache[*PrimaryAppointmentBundle]
	Hits   int
	Misses int
}

var _ PrimaryAppointmentBundleStore = (*CachedPrimaryAppointmentBundleStore)(nil)

func (c *CachedPrimaryAppointmentBundleStore) Find(code string) (*PrimaryAppointmentBundle, bool) {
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

func (c *CachedPrimaryAppointmentBundleStore) Save(item *PrimaryAppointmentBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryAppointmentBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryAppointmentBundleStore) List() []*PrimaryAppointmentBundle {
	return c.Inner.List()
}

func NewCachedPrimaryAppointmentBundleStore(inner PrimaryAppointmentBundleStore, ttl int, clockValue clock.Clock) PrimaryAppointmentBundleStore {
	return &CachedPrimaryAppointmentBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryAppointmentBundle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryAppointmentBundleQuery selects primary appointment bundles. Empty fields match all.
type PrimaryAppointmentBundleQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PrimaryAppointmentBundleQuery) Matches(item *PrimaryAppointmentBundle) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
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

func (p *PrimaryAppointmentBundleQuery) Apply(items []*PrimaryAppointmentBundle) []*PrimaryAppointmentBundle {
	matched := collections.Filter(items, func(candidate *PrimaryAppointmentBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryAppointmentBundles(store PrimaryAppointmentBundleStore, query *PrimaryAppointmentBundleQuery) []*PrimaryAppointmentBundle {
	return query.Apply(store.List())
}

// PrimaryAppointmentBundleStep is one step of the primary appointment bundle calculation.
type PrimaryAppointmentBundleStep interface {
	Describe() string
	Adjust(item *PrimaryAppointmentBundle, value float64) float64
}

type RoundingPrimaryAppointmentBundleAdjuster struct {
	Step float64
}

var _ PrimaryAppointmentBundleStep = (*RoundingPrimaryAppointmentBundleAdjuster)(nil)

func (r *RoundingPrimaryAppointmentBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryAppointmentBundleAdjuster) Adjust(item *PrimaryAppointmentBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPrimaryAppointmentBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryAppointmentBundleStep = (*TieredPrimaryAppointmentBundleAdjuster)(nil)

func (tpaba *TieredPrimaryAppointmentBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpaba.Bounds))
}

func (tpaba *TieredPrimaryAppointmentBundleAdjuster) Adjust(item *PrimaryAppointmentBundle, value float64) float64 {
	for index := range len(tpaba.Bounds) {
		if value <= tpaba.Bounds[index] && index < len(tpaba.Rates) {
			return value * tpaba.Rates[index]
		}
	}
	return value
}

type MinimumPrimaryAppointmentBundleAdjuster struct {
	Minimum float64
}

var _ PrimaryAppointmentBundleStep = (*MinimumPrimaryAppointmentBundleAdjuster)(nil)

func (m *MinimumPrimaryAppointmentBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryAppointmentBundleAdjuster) Adjust(item *PrimaryAppointmentBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPrimaryAppointmentBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryAppointmentBundleStep = (*FlaggedPrimaryAppointmentBundleAdjuster)(nil)

func (f *FlaggedPrimaryAppointmentBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryAppointmentBundleAdjuster) Adjust(item *PrimaryAppointmentBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NamePrimaryAppointmentBundleAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryAppointmentBundleStep = (*NamePrimaryAppointmentBundleAdjuster)(nil)

func (n *NamePrimaryAppointmentBundleAdjuster) Describe() string {
	return "by name"
}

func (n *NamePrimaryAppointmentBundleAdjuster) Adjust(item *PrimaryAppointmentBundle, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PrimaryAppointmentBundleEngine runs the primary appointment bundle steps in order and keeps a trace of
// each.
type PrimaryAppointmentBundleEngine struct {
	Steps   []PrimaryAppointmentBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryAppointmentBundleEngine) Compute(item *PrimaryAppointmentBundle) float64 {
	current := item.MeasuredValue()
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

func (p *PrimaryAppointmentBundleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryAppointmentBundleEngine) EvaluateAll(items []*PrimaryAppointmentBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryAppointmentBundleEngine(flagsValue *flags.Registry) *PrimaryAppointmentBundleEngine {
	return &PrimaryAppointmentBundleEngine{
		Steps: []PrimaryAppointmentBundleStep{
			&RoundingPrimaryAppointmentBundleAdjuster{Step: 0.05},
			&TieredPrimaryAppointmentBundleAdjuster{
				Bounds: []float64{1105.0, 9873.0},
				Rates:  []float64{1.13, 0.95},
			},
			&MinimumPrimaryAppointmentBundleAdjuster{Minimum: 34.5},
			&FlaggedPrimaryAppointmentBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-appointment-bundle-rolling",
				Percent: 0.4,
			},
			&NamePrimaryAppointmentBundleAdjuster{Factors: map[string]float64{"retail": 1.04}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 59250.2,
	}
}

// PrimaryAppointmentBundleView how screens and exports show a primary appointment bundle.
type PrimaryAppointmentBundleView struct {
	Code             string
	Name             string
	Aisle            string
	ContactEmailText string
	ExternalRef      string
	StartsAt         string
	StatusLabel      string
}

func ToPrimaryAppointmentBundleView(item *PrimaryAppointmentBundle) *PrimaryAppointmentBundleView {
	return &PrimaryAppointmentBundleView{
		Code:             item.Code,
		Name:             item.Name,
		Aisle:            item.Aisle,
		ContactEmailText: item.ContactEmail,
		ExternalRef:      text.Truncate(item.ExternalRef, 80),
		StartsAt:         strconv.Itoa(item.StartsAt),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryAppointmentBundleViews(items []*PrimaryAppointmentBundle) []*PrimaryAppointmentBundleView {
	views := []*PrimaryAppointmentBundleView{}
	for _, item := range items {
		views = append(views, ToPrimaryAppointmentBundleView(item))
	}
	return views
}

func SumPrimaryAppointmentBundleView(view *PrimaryAppointmentBundleView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedStartsAt), nil
}

// ProbePrimaryAppointmentBundle runs the default retry policy against a probe that succeeds late.
func ProbePrimaryAppointmentBundle() int {
	policy := retry.DefaultPolicy("primary-appointment-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PrimaryAppointmentBundleBudgetFit counts how many amounts fit in a budget of 98104.0, in order.
func PrimaryAppointmentBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98104.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryAppointmentBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
