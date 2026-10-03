package cycle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramAllocationStatus where a planogram allocation is in its life cycle.
type PlanogramAllocationStatus string

const (
	PlanogramAllocationStatusRequested PlanogramAllocationStatus = "requested"
	PlanogramAllocationStatusGranted   PlanogramAllocationStatus = "granted"
	PlanogramAllocationStatusRevoked   PlanogramAllocationStatus = "revoked"
	PlanogramAllocationStatusExpired   PlanogramAllocationStatus = "expired"
)

// PlanogramAllocation is a planogram allocation. Its code is unique within a tenant.
type PlanogramAllocation struct {
	Code        string
	Label       string
	Threshold   float64
	Active      bool
	Description string
	Timezone    string
	Score       float64
	Minimum     float64
	Limit       int
	Status      PlanogramAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramAllocation) IsTerminal() bool {
	switch p.Status {
	case PlanogramAllocationStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramAllocation) CanMoveTo(next PlanogramAllocationStatus) bool {
	switch p.Status {
	case PlanogramAllocationStatusRequested:
		return next == PlanogramAllocationStatusExpired
	case PlanogramAllocationStatusGranted:
		return next == PlanogramAllocationStatusRevoked || next == PlanogramAllocationStatusExpired
	case PlanogramAllocationStatusRevoked:
		switch next {
		case PlanogramAllocationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramAllocation) MoveTo(next PlanogramAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PlanogramAllocation) WeightedValue() float64 {
	return math.Round((p.Score-p.Minimum)*100) / 100
}

func (p *PlanogramAllocation) Copy() *PlanogramAllocation {
	return &PlanogramAllocation{
		Code:        p.Code,
		Label:       p.Label,
		Threshold:   p.Threshold,
		Active:      p.Active,
		Description: p.Description,
		Timezone:    p.Timezone,
		Score:       p.Score,
		Minimum:     p.Minimum,
		Limit:       p.Limit,
		Status:      p.Status,
	}
}

func (p *PlanogramAllocation) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPlanogramAllocation starts a planogram allocation in status requested.
func NewPlanogramAllocation(code string, label string) *PlanogramAllocation {
	return &PlanogramAllocation{
		Code:        code,
		Label:       label,
		Threshold:   0.0,
		Active:      false,
		Description: "",
		Timezone:    "",
		Score:       0.0,
		Minimum:     0.0,
		Limit:       0,
		Status:      PlanogramAllocationStatusRequested,
	}
}

// PlanogramAllocationStore keeps planogram allocations by code.
type PlanogramAllocationStore interface {
	Find(code string) (*PlanogramAllocation, bool)
	Save(item *PlanogramAllocation)
	Remove(code string) bool
	List() []*PlanogramAllocation
}

// MemoryPlanogramAllocationStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramAllocationStore struct {
	Items map[string]*PlanogramAllocation
	Order []string
}

var _ PlanogramAllocationStore = (*MemoryPlanogramAllocationStore)(nil)

func (m *MemoryPlanogramAllocationStore) Find(code string) (*PlanogramAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramAllocationStore) Save(item *PlanogramAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramAllocationStore) Remove(code string) bool {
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

func (m *MemoryPlanogramAllocationStore) List() []*PlanogramAllocation {
	out := []*PlanogramAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramAllocationStore() PlanogramAllocationStore {
	return &MemoryPlanogramAllocationStore{Items: map[string]*PlanogramAllocation{}, Order: []string{}}
}

// CachedPlanogramAllocationStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramAllocationStore struct {
	Inner  PlanogramAllocationStore
	Cache  *cache.TTLCache[*PlanogramAllocation]
	Hits   int
	Misses int
}

var _ PlanogramAllocationStore = (*CachedPlanogramAllocationStore)(nil)

func (c *CachedPlanogramAllocationStore) Find(code string) (*PlanogramAllocation, bool) {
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

func (c *CachedPlanogramAllocationStore) Save(item *PlanogramAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramAllocationStore) List() []*PlanogramAllocation {
	return c.Inner.List()
}

func NewCachedPlanogramAllocationStore(inner PlanogramAllocationStore, ttl int, clockValue clock.Clock) PlanogramAllocationStore {
	return &CachedPlanogramAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramAllocation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramAllocationQuery selects planogram allocations. Empty fields match all.
type PlanogramAllocationQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (p *PlanogramAllocationQuery) Matches(item *PlanogramAllocation) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Limit < p.MinLimit {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramAllocationQuery) Apply(items []*PlanogramAllocation) []*PlanogramAllocation {
	matched := collections.Filter(items, func(candidate *PlanogramAllocation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramAllocations(store PlanogramAllocationStore, query *PlanogramAllocationQuery) []*PlanogramAllocation {
	return query.Apply(store.List())
}

// PlanogramAllocationStep is one step of the planogram allocation calculation.
type PlanogramAllocationStep interface {
	Describe() string
	Adjust(item *PlanogramAllocation, value float64) float64
}

type FlaggedPlanogramAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramAllocationStep = (*FlaggedPlanogramAllocationAdjuster)(nil)

func (f *FlaggedPlanogramAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramAllocationAdjuster) Adjust(item *PlanogramAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PlanogramAllocationLimitOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramAllocationStep = (*PlanogramAllocationLimitOffsetAdjuster)(nil)

func (p *PlanogramAllocationLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", p.Weight)
}

func (p *PlanogramAllocationLimitOffsetAdjuster) Adjust(item *PlanogramAllocation, value float64) float64 {
	return value + float64(item.Limit)*p.Weight
}

type RoundingPlanogramAllocationAdjuster struct {
	Step float64
}

var _ PlanogramAllocationStep = (*RoundingPlanogramAllocationAdjuster)(nil)

func (r *RoundingPlanogramAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramAllocationAdjuster) Adjust(item *PlanogramAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PlanogramAllocationEngine runs the planogram allocation steps in order and keeps a trace of each.
type PlanogramAllocationEngine struct {
	Steps   []PlanogramAllocationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramAllocationEngine) Compute(item *PlanogramAllocation) float64 {
	current := item.WeightedValue()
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

func (p *PlanogramAllocationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramAllocationEngine) EvaluateAll(items []*PlanogramAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPlanogramAllocationEngine(flagsValue *flags.Registry) *PlanogramAllocationEngine {
	return &PlanogramAllocationEngine{
		Steps: []PlanogramAllocationStep{
			&FlaggedPlanogramAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "planogram-allocation-capped",
				Percent: 9.5,
			},
			&PlanogramAllocationLimitOffsetAdjuster{Weight: 0.15},
			&RoundingPlanogramAllocationAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 18677.9,
	}
}

// PlanogramAllocationView how screens and exports show a planogram allocation.
type PlanogramAllocationView struct {
	Code          string
	Label         string
	ThresholdText string
	Active        string
	Description   string
	Timezone      string
	Score         string
	MinimumText   string
	LimitText     string
	StatusLabel   string
}

func ToPlanogramAllocationView(item *PlanogramAllocation) *PlanogramAllocationView {
	return &PlanogramAllocationView{
		Code:          text.Truncate(item.Code, 64),
		Label:         text.Truncate(item.Label, 80),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Active:        fmt.Sprintf("%v", item.Active),
		Description:   item.Description,
		Timezone:      text.Truncate(item.Timezone, 120),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		LimitText:     strconv.Itoa(item.Limit),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramAllocationViews(items []*PlanogramAllocation) []*PlanogramAllocationView {
	views := []*PlanogramAllocationView{}
	for _, item := range items {
		views = append(views, ToPlanogramAllocationView(item))
	}
	return views
}

func SumPlanogramAllocationView(view *PlanogramAllocationView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedThreshold + parsedScore + parsedMinimum, nil
}

func PlanogramAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// PlanogramAllocationBudgetFit counts how many amounts fit in a budget of 58149.0, in order.
func PlanogramAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 58149.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
