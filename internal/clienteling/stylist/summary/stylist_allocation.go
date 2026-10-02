package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistAllocationStatus where a stylist allocation is in its life cycle.
type StylistAllocationStatus string

const (
	StylistAllocationStatusNew     StylistAllocationStatus = "new"
	StylistAllocationStatusQueued  StylistAllocationStatus = "queued"
	StylistAllocationStatusRunning StylistAllocationStatus = "running"
	StylistAllocationStatusDone    StylistAllocationStatus = "done"
	StylistAllocationStatusFailed  StylistAllocationStatus = "failed"
)

// StylistAllocation is one stylist allocation, with what the planners need to act on it.
type StylistAllocation struct {
	Code       string
	Label      string
	Summary    string
	Approved   bool
	Quantity   int
	Aisle      string
	Title      string
	Revision   int
	FloorValue float64
	UnitPrice  float64
	Phone      string
	Status     StylistAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistAllocation) IsTerminal() bool {
	switch s.Status {
	case StylistAllocationStatusFailed:
		return true
	}
	return false
}

func (s *StylistAllocation) CanMoveTo(next StylistAllocationStatus) bool {
	switch s.Status {
	case StylistAllocationStatusNew:
		switch next {
		case StylistAllocationStatusDone:
			return true
		}
		return false
	case StylistAllocationStatusQueued:
		return next == StylistAllocationStatusRunning
	case StylistAllocationStatusRunning:
		return next == StylistAllocationStatusFailed
	case StylistAllocationStatusDone:
		switch next {
		case StylistAllocationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *StylistAllocation) MoveTo(next StylistAllocationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist allocation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *StylistAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "stylist allocation", s.Code)
}

func (s *StylistAllocation) WeightedExposure() float64 {
	return math.Round((float64(s.Quantity)+float64(s.Revision))*100) / 100
}

func (s *StylistAllocation) Copy() *StylistAllocation {
	return &StylistAllocation{
		Code:       s.Code,
		Label:      s.Label,
		Summary:    s.Summary,
		Approved:   s.Approved,
		Quantity:   s.Quantity,
		Aisle:      s.Aisle,
		Title:      s.Title,
		Revision:   s.Revision,
		FloorValue: s.FloorValue,
		UnitPrice:  s.UnitPrice,
		Phone:      s.Phone,
		Status:     s.Status,
	}
}

func (s *StylistAllocation) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStylistAllocation starts a stylist allocation in status new.
func NewStylistAllocation(code string, label string) *StylistAllocation {
	return &StylistAllocation{
		Code:       code,
		Label:      label,
		Summary:    "",
		Approved:   false,
		Quantity:   0,
		Aisle:      "",
		Title:      "",
		Revision:   0,
		FloorValue: 0.0,
		UnitPrice:  0.0,
		Phone:      "",
		Status:     StylistAllocationStatusNew,
	}
}

// StylistAllocationStore keeps stylist allocations by code.
type StylistAllocationStore interface {
	Find(code string) (*StylistAllocation, bool)
	Save(item *StylistAllocation)
	Remove(code string) bool
	List() []*StylistAllocation
}

// MemoryStylistAllocationStore keeps records in memory, in the order they were first saved.
type MemoryStylistAllocationStore struct {
	Items map[string]*StylistAllocation
	Order []string
}

var _ StylistAllocationStore = (*MemoryStylistAllocationStore)(nil)

func (m *MemoryStylistAllocationStore) Find(code string) (*StylistAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistAllocationStore) Save(item *StylistAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistAllocationStore) Remove(code string) bool {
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

func (m *MemoryStylistAllocationStore) List() []*StylistAllocation {
	out := []*StylistAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistAllocationStore() StylistAllocationStore {
	return &MemoryStylistAllocationStore{Items: map[string]*StylistAllocation{}, Order: []string{}}
}

// CachedStylistAllocationStore serves reads from a short-lived cache in front of another store.
type CachedStylistAllocationStore struct {
	Inner  StylistAllocationStore
	Cache  *cache.TTLCache[*StylistAllocation]
	Hits   int
	Misses int
}

var _ StylistAllocationStore = (*CachedStylistAllocationStore)(nil)

func (c *CachedStylistAllocationStore) Find(code string) (*StylistAllocation, bool) {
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

func (c *CachedStylistAllocationStore) Save(item *StylistAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistAllocationStore) List() []*StylistAllocation {
	return c.Inner.List()
}

func NewCachedStylistAllocationStore(inner StylistAllocationStore, ttl int, clockValue clock.Clock) StylistAllocationStore {
	return &CachedStylistAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistAllocationQuery selects stylist allocations. Empty fields match all.
type StylistAllocationQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (s *StylistAllocationQuery) Matches(item *StylistAllocation) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Revision < s.MinRevision {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistAllocationQuery) Apply(items []*StylistAllocation) []*StylistAllocation {
	matched := collections.Filter(items, func(candidate *StylistAllocation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistAllocations(store StylistAllocationStore, query *StylistAllocationQuery) []*StylistAllocation {
	return query.Apply(store.List())
}

// StylistAllocationFactor is one step of the stylist allocation calculation.
type StylistAllocationFactor interface {
	Describe() string
	Adjust(item *StylistAllocation, value float64) float64
}

type LabelStylistAllocationAdjuster struct {
	Factors map[string]float64
}

var _ StylistAllocationFactor = (*LabelStylistAllocationAdjuster)(nil)

func (l *LabelStylistAllocationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelStylistAllocationAdjuster) Adjust(item *StylistAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingStylistAllocationAdjuster struct {
	Step float64
}

var _ StylistAllocationFactor = (*RoundingStylistAllocationAdjuster)(nil)

func (r *RoundingStylistAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistAllocationAdjuster) Adjust(item *StylistAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapStylistAllocationAdjuster struct {
	Cap float64
}

var _ StylistAllocationFactor = (*CapStylistAllocationAdjuster)(nil)

func (c *CapStylistAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistAllocationAdjuster) Adjust(item *StylistAllocation, value float64) float64 {
	return min(value, c.Cap)
}

// StylistAllocationEngine runs the stylist allocation steps in order and keeps a trace of each.
type StylistAllocationEngine struct {
	Steps   []StylistAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistAllocationEngine) Run(item *StylistAllocation) float64 {
	current := item.WeightedExposure()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StylistAllocationEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistAllocationEngine) EvaluateAll(items []*StylistAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStylistAllocationEngine() *StylistAllocationEngine {
	return &StylistAllocationEngine{
		Steps: []StylistAllocationFactor{
			&LabelStylistAllocationAdjuster{Factors: map[string]float64{"east": 1.05}},
			&RoundingStylistAllocationAdjuster{Step: 0.5},
			&CapStylistAllocationAdjuster{Cap: 45481.0},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 35531.5,
	}
}

// StylistAllocationView how screens and exports show a stylist allocation.
type StylistAllocationView struct {
	Code         string
	Label        string
	Summary      string
	ApprovedText string
	QuantityText string
	Aisle        string
	TitleText    string
	RevisionText string
	FloorValue   string
	UnitPrice    string
	PhoneText    string
	StatusLabel  string
}

func ToStylistAllocationView(item *StylistAllocation) *StylistAllocationView {
	return &StylistAllocationView{
		Code:         item.Code,
		Label:        item.Label,
		Summary:      item.Summary,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		QuantityText: strconv.Itoa(item.Quantity),
		Aisle:        item.Aisle,
		TitleText:    text.Truncate(item.Title, 64),
		RevisionText: strconv.Itoa(item.Revision),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		PhoneText:    text.Truncate(item.Phone, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistAllocationViews(items []*StylistAllocation) []*StylistAllocationView {
	views := []*StylistAllocationView{}
	for _, item := range items {
		views = append(views, ToStylistAllocationView(item))
	}
	return views
}

func SumStylistAllocationView(view *StylistAllocationView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedRevision) + parsedFloorValue, nil
}

// StylistAllocationBudgetFit counts how many amounts fit in a budget of 72694.0, in order.
func StylistAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72694.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeStylistAllocation runs the default retry policy against a probe that succeeds late.
func ProbeStylistAllocation() int {
	policy := retry.DefaultPolicy("stylist-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
