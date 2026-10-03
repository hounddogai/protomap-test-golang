package policy

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreAdjustmentStatus where a ship from store adjustment is in its life cycle.
type ShipFromStoreAdjustmentStatus string

const (
	ShipFromStoreAdjustmentStatusCreated   ShipFromStoreAdjustmentStatus = "created"
	ShipFromStoreAdjustmentStatusValidated ShipFromStoreAdjustmentStatus = "validated"
	ShipFromStoreAdjustmentStatusPublished ShipFromStoreAdjustmentStatus = "published"
	ShipFromStoreAdjustmentStatusRetired   ShipFromStoreAdjustmentStatus = "retired"
)

// ShipFromStoreAdjustment is a ship from store adjustment. Its code is unique within a tenant.
type ShipFromStoreAdjustment struct {
	Code      string
	Title     string
	SKU       string
	Approved  bool
	Threshold float64
	BatchSize int
	StartsAt  int
	Status    ShipFromStoreAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreAdjustment) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreAdjustmentStatusRetired:
		return true
	}
	return false
}

func (s *ShipFromStoreAdjustment) CanMoveTo(next ShipFromStoreAdjustmentStatus) bool {
	switch s.Status {
	case ShipFromStoreAdjustmentStatusCreated:
		return next == ShipFromStoreAdjustmentStatusRetired
	case ShipFromStoreAdjustmentStatusValidated:
		return next == ShipFromStoreAdjustmentStatusRetired
	case ShipFromStoreAdjustmentStatusPublished:
		return next == ShipFromStoreAdjustmentStatusRetired
	}
	return false
}

func (s *ShipFromStoreAdjustment) MoveTo(next ShipFromStoreAdjustmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store adjustment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ShipFromStoreAdjustment) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ShipFromStoreAdjustment) WeightedValue() float64 {
	return math.Round((float64(s.BatchSize)+float64(s.StartsAt))*100) / 100
}

func (s *ShipFromStoreAdjustment) Copy() *ShipFromStoreAdjustment {
	return &ShipFromStoreAdjustment{
		Code:      s.Code,
		Title:     s.Title,
		SKU:       s.SKU,
		Approved:  s.Approved,
		Threshold: s.Threshold,
		BatchSize: s.BatchSize,
		StartsAt:  s.StartsAt,
		Status:    s.Status,
	}
}

func (s *ShipFromStoreAdjustment) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShipFromStoreAdjustment starts a ship from store adjustment in status created.
func NewShipFromStoreAdjustment(code string, title string) *ShipFromStoreAdjustment {
	return &ShipFromStoreAdjustment{
		Code:      code,
		Title:     title,
		SKU:       "",
		Approved:  false,
		Threshold: 0.0,
		BatchSize: 0,
		StartsAt:  0,
		Status:    ShipFromStoreAdjustmentStatusCreated,
	}
}

// ShipFromStoreAdjustmentStore keeps ship from store adjustments by code.
type ShipFromStoreAdjustmentStore interface {
	Find(code string) (*ShipFromStoreAdjustment, bool)
	Save(item *ShipFromStoreAdjustment)
	Remove(code string) bool
	List() []*ShipFromStoreAdjustment
}

// MemoryShipFromStoreAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreAdjustmentStore struct {
	Items map[string]*ShipFromStoreAdjustment
	Order []string
}

var _ ShipFromStoreAdjustmentStore = (*MemoryShipFromStoreAdjustmentStore)(nil)

func (m *MemoryShipFromStoreAdjustmentStore) Find(code string) (*ShipFromStoreAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreAdjustmentStore) Save(item *ShipFromStoreAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreAdjustmentStore) List() []*ShipFromStoreAdjustment {
	out := []*ShipFromStoreAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreAdjustmentStore() ShipFromStoreAdjustmentStore {
	return &MemoryShipFromStoreAdjustmentStore{Items: map[string]*ShipFromStoreAdjustment{}, Order: []string{}}
}

// CachedShipFromStoreAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreAdjustmentStore struct {
	Inner  ShipFromStoreAdjustmentStore
	Cache  *cache.TTLCache[*ShipFromStoreAdjustment]
	Hits   int
	Misses int
}

var _ ShipFromStoreAdjustmentStore = (*CachedShipFromStoreAdjustmentStore)(nil)

func (c *CachedShipFromStoreAdjustmentStore) Find(code string) (*ShipFromStoreAdjustment, bool) {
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

func (c *CachedShipFromStoreAdjustmentStore) Save(item *ShipFromStoreAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreAdjustmentStore) List() []*ShipFromStoreAdjustment {
	return c.Inner.List()
}

func NewCachedShipFromStoreAdjustmentStore(inner ShipFromStoreAdjustmentStore, ttl int, clockValue clock.Clock) ShipFromStoreAdjustmentStore {
	return &CachedShipFromStoreAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreAdjustmentQuery selects ship from store adjustments. Empty fields match all.
type ShipFromStoreAdjustmentQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (s *ShipFromStoreAdjustmentQuery) Matches(item *ShipFromStoreAdjustment) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Threshold < s.MinThreshold {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreAdjustmentQuery) Apply(items []*ShipFromStoreAdjustment) []*ShipFromStoreAdjustment {
	matched := collections.Filter(items, func(candidate *ShipFromStoreAdjustment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreAdjustments(store ShipFromStoreAdjustmentStore, query *ShipFromStoreAdjustmentQuery) []*ShipFromStoreAdjustment {
	return query.Apply(store.List())
}

// ShipFromStoreAdjustmentFactor is one step of the ship from store adjustment calculation.
type ShipFromStoreAdjustmentFactor interface {
	Describe() string
	Adjust(item *ShipFromStoreAdjustment, value float64) float64
}

type RoundingShipFromStoreAdjustmentAdjuster struct {
	Step float64
}

var _ ShipFromStoreAdjustmentFactor = (*RoundingShipFromStoreAdjustmentAdjuster)(nil)

func (r *RoundingShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreAdjustmentAdjuster) Adjust(item *ShipFromStoreAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredShipFromStoreAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShipFromStoreAdjustmentFactor = (*TieredShipFromStoreAdjustmentAdjuster)(nil)

func (tsfsaa *TieredShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfsaa.Bounds))
}

func (tsfsaa *TieredShipFromStoreAdjustmentAdjuster) Adjust(item *ShipFromStoreAdjustment, value float64) float64 {
	for index := range len(tsfsaa.Bounds) {
		if value <= tsfsaa.Bounds[index] && index < len(tsfsaa.Rates) {
			return value * tsfsaa.Rates[index]
		}
	}
	return value
}

type ShipFromStoreAdjustmentThresholdOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreAdjustmentFactor = (*ShipFromStoreAdjustmentThresholdOffsetAdjuster)(nil)

func (s *ShipFromStoreAdjustmentThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", s.Weight)
}

func (s *ShipFromStoreAdjustmentThresholdOffsetAdjuster) Adjust(item *ShipFromStoreAdjustment, value float64) float64 {
	return value + item.Threshold*s.Weight
}

type PercentShipFromStoreAdjustmentAdjuster struct {
	Percent float64
}

var _ ShipFromStoreAdjustmentFactor = (*PercentShipFromStoreAdjustmentAdjuster)(nil)

func (p *PercentShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreAdjustmentAdjuster) Adjust(item *ShipFromStoreAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumShipFromStoreAdjustmentAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreAdjustmentFactor = (*MinimumShipFromStoreAdjustmentAdjuster)(nil)

func (m *MinimumShipFromStoreAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreAdjustmentAdjuster) Adjust(item *ShipFromStoreAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShipFromStoreAdjustmentEngine runs the ship from store adjustment steps in order and keeps a trace of each.
type ShipFromStoreAdjustmentEngine struct {
	Steps   []ShipFromStoreAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreAdjustmentEngine) Compute(item *ShipFromStoreAdjustment) float64 {
	current := item.WeightedValue()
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

func (s *ShipFromStoreAdjustmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreAdjustmentEngine) EvaluateAll(items []*ShipFromStoreAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShipFromStoreAdjustmentEngine() *ShipFromStoreAdjustmentEngine {
	return &ShipFromStoreAdjustmentEngine{
		Steps: []ShipFromStoreAdjustmentFactor{
			&RoundingShipFromStoreAdjustmentAdjuster{Step: 0.1},
			&TieredShipFromStoreAdjustmentAdjuster{
				Bounds: []float64{2951.0, 3732.0, 5920.0, 8172.0},
				Rates:  []float64{0.98, 1.14, 0.98, 0.99},
			},
			&ShipFromStoreAdjustmentThresholdOffsetAdjuster{Weight: 0.66},
			&PercentShipFromStoreAdjustmentAdjuster{Percent: -19.8},
			&MinimumShipFromStoreAdjustmentAdjuster{Minimum: 22.2},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 7628.5,
	}
}

// ShipFromStoreAdjustmentView how screens and exports show a ship from store adjustment.
type ShipFromStoreAdjustmentView struct {
	Code          string
	TitleText     string
	SKUText       string
	Approved      string
	ThresholdText string
	BatchSize     string
	StartsAt      string
	StatusLabel   string
}

func ToShipFromStoreAdjustmentView(item *ShipFromStoreAdjustment) *ShipFromStoreAdjustmentView {
	return &ShipFromStoreAdjustmentView{
		Code:          text.Truncate(item.Code, 40),
		TitleText:     text.Truncate(item.Title, 40),
		SKUText:       item.SKU,
		Approved:      fmt.Sprintf("%v", item.Approved),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		BatchSize:     strconv.Itoa(item.BatchSize),
		StartsAt:      strconv.Itoa(item.StartsAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreAdjustmentViews(items []*ShipFromStoreAdjustment) []*ShipFromStoreAdjustmentView {
	views := []*ShipFromStoreAdjustmentView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreAdjustmentView(item))
	}
	return views
}

func SumShipFromStoreAdjustmentView(view *ShipFromStoreAdjustmentView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedThreshold + float64(parsedBatchSize) + float64(parsedStartsAt), nil
}

func ShipFromStoreAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ShipFromStoreAdjustmentBudgetFit counts how many amounts fit in a budget of 48667.0, in order.
func ShipFromStoreAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48667.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeShipFromStoreAdjustmentCode puts a ship from store adjustment code in its canonical SFSA- form.
func NormalizeShipFromStoreAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFSA-") {
		return clean
	}
	return fmt.Sprintf("SFSA-%v", strings.ReplaceAll(clean, " ", "-"))
}
