// Package cycle holds the safety stock cycle records of replenishment's safety stock work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockCycleStatus where a safety stock cycle is in its life cycle.
type SafetyStockCycleStatus string

const (
	SafetyStockCycleStatusRequested SafetyStockCycleStatus = "requested"
	SafetyStockCycleStatusGranted   SafetyStockCycleStatus = "granted"
	SafetyStockCycleStatusRevoked   SafetyStockCycleStatus = "revoked"
	SafetyStockCycleStatusExpired   SafetyStockCycleStatus = "expired"
)

// SafetyStockCycle is a safety stock cycle as the safety stock team keeps it.
type SafetyStockCycle struct {
	Code       string
	Title      string
	BasketSize int
	GraceDays  int
	Unit       string
	Checksum   string
	Limit      int
	Budget     float64
	Attempts   int
	Status     SafetyStockCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockCycle) IsTerminal() bool {
	switch s.Status {
	case SafetyStockCycleStatusExpired:
		return true
	}
	return false
}

func (s *SafetyStockCycle) CanMoveTo(next SafetyStockCycleStatus) bool {
	switch s.Status {
	case SafetyStockCycleStatusRequested:
		switch next {
		case SafetyStockCycleStatusRevoked, SafetyStockCycleStatusExpired:
			return true
		}
		return false
	case SafetyStockCycleStatusGranted:
		return next == SafetyStockCycleStatusRevoked
	case SafetyStockCycleStatusRevoked:
		switch next {
		case SafetyStockCycleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockCycle) MoveTo(next SafetyStockCycleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock cycle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockCycle) Label() string {
	return fmt.Sprintf("%v %v", "safety stock cycle", s.Code)
}

func (s *SafetyStockCycle) AdjustedExposure() float64 {
	return math.Round((s.Budget+float64(s.Limit))*100) / 100
}

func (s *SafetyStockCycle) Copy() *SafetyStockCycle {
	return &SafetyStockCycle{
		Code:       s.Code,
		Title:      s.Title,
		BasketSize: s.BasketSize,
		GraceDays:  s.GraceDays,
		Unit:       s.Unit,
		Checksum:   s.Checksum,
		Limit:      s.Limit,
		Budget:     s.Budget,
		Attempts:   s.Attempts,
		Status:     s.Status,
	}
}

func (s *SafetyStockCycle) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewSafetyStockCycle starts a safety stock cycle in status requested.
func NewSafetyStockCycle(code string, title string) *SafetyStockCycle {
	return &SafetyStockCycle{
		Code:       code,
		Title:      title,
		BasketSize: 0,
		GraceDays:  0,
		Unit:       "",
		Checksum:   "",
		Limit:      0,
		Budget:     0.0,
		Attempts:   0,
		Status:     SafetyStockCycleStatusRequested,
	}
}

// SafetyStockCycleStore keeps safety stock cycles by code.
type SafetyStockCycleStore interface {
	Find(code string) (*SafetyStockCycle, bool)
	Save(item *SafetyStockCycle)
	Remove(code string) bool
	List() []*SafetyStockCycle
}

// MemorySafetyStockCycleStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockCycleStore struct {
	Items map[string]*SafetyStockCycle
	Order []string
}

var _ SafetyStockCycleStore = (*MemorySafetyStockCycleStore)(nil)

func (m *MemorySafetyStockCycleStore) Find(code string) (*SafetyStockCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockCycleStore) Save(item *SafetyStockCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockCycleStore) Remove(code string) bool {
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

func (m *MemorySafetyStockCycleStore) List() []*SafetyStockCycle {
	out := []*SafetyStockCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockCycleStore() SafetyStockCycleStore {
	return &MemorySafetyStockCycleStore{Items: map[string]*SafetyStockCycle{}, Order: []string{}}
}

// CachedSafetyStockCycleStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockCycleStore struct {
	Inner  SafetyStockCycleStore
	Cache  *cache.TTLCache[*SafetyStockCycle]
	Hits   int
	Misses int
}

var _ SafetyStockCycleStore = (*CachedSafetyStockCycleStore)(nil)

func (c *CachedSafetyStockCycleStore) Find(code string) (*SafetyStockCycle, bool) {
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

func (c *CachedSafetyStockCycleStore) Save(item *SafetyStockCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockCycleStore) List() []*SafetyStockCycle {
	return c.Inner.List()
}

func NewCachedSafetyStockCycleStore(inner SafetyStockCycleStore, ttl int, clockValue clock.Clock) SafetyStockCycleStore {
	return &CachedSafetyStockCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockCycleQuery selects safety stock cycles. Empty fields match all.
type SafetyStockCycleQuery struct {
	Unit      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *SafetyStockCycleQuery) Matches(item *SafetyStockCycle) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockCycleQuery) Apply(items []*SafetyStockCycle) []*SafetyStockCycle {
	matched := collections.Filter(items, func(candidate *SafetyStockCycle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockCycles(store SafetyStockCycleStore, query *SafetyStockCycleQuery) []*SafetyStockCycle {
	return query.Apply(store.List())
}

// SafetyStockCycleStep is one step of the safety stock cycle calculation.
type SafetyStockCycleStep interface {
	Describe() string
	Adjust(item *SafetyStockCycle, value float64) float64
}

type MinimumSafetyStockCycleAdjuster struct {
	Minimum float64
}

var _ SafetyStockCycleStep = (*MinimumSafetyStockCycleAdjuster)(nil)

func (m *MinimumSafetyStockCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockCycleAdjuster) Adjust(item *SafetyStockCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSafetyStockCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockCycleStep = (*TieredSafetyStockCycleAdjuster)(nil)

func (tssca *TieredSafetyStockCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssca.Bounds))
}

func (tssca *TieredSafetyStockCycleAdjuster) Adjust(item *SafetyStockCycle, value float64) float64 {
	for index := range len(tssca.Bounds) {
		if value <= tssca.Bounds[index] && index < len(tssca.Rates) {
			return value * tssca.Rates[index]
		}
	}
	return value
}

type PercentSafetyStockCycleAdjuster struct {
	Percent float64
}

var _ SafetyStockCycleStep = (*PercentSafetyStockCycleAdjuster)(nil)

func (p *PercentSafetyStockCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockCycleAdjuster) Adjust(item *SafetyStockCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingSafetyStockCycleAdjuster struct {
	Step float64
}

var _ SafetyStockCycleStep = (*RoundingSafetyStockCycleAdjuster)(nil)

func (r *RoundingSafetyStockCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockCycleAdjuster) Adjust(item *SafetyStockCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitSafetyStockCycleAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockCycleStep = (*UnitSafetyStockCycleAdjuster)(nil)

func (u *UnitSafetyStockCycleAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitSafetyStockCycleAdjuster) Adjust(item *SafetyStockCycle, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SafetyStockCycleEngine runs the safety stock cycle steps in order and keeps a trace of each.
type SafetyStockCycleEngine struct {
	Steps   []SafetyStockCycleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockCycleEngine) Run(item *SafetyStockCycle) float64 {
	current := item.AdjustedExposure()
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

func (s *SafetyStockCycleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockCycleEngine) EvaluateAll(items []*SafetyStockCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSafetyStockCycleEngine() *SafetyStockCycleEngine {
	return &SafetyStockCycleEngine{
		Steps: []SafetyStockCycleStep{
			&MinimumSafetyStockCycleAdjuster{Minimum: 8.9},
			&TieredSafetyStockCycleAdjuster{
				Bounds: []float64{2484.0, 3228.0, 9929.0},
				Rates:  []float64{0.8, 0.91, 1.14},
			},
			&PercentSafetyStockCycleAdjuster{Percent: -9.1},
			&RoundingSafetyStockCycleAdjuster{Step: 5.0},
			&UnitSafetyStockCycleAdjuster{
				Factors: map[string]float64{"west": 0.8, "online": 0.71, "central": 1.23},
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 26584.1,
	}
}

// SafetyStockCycleView how screens and exports show a safety stock cycle.
type SafetyStockCycleView struct {
	CodeText    string
	Title       string
	BasketSize  string
	GraceDays   string
	Unit        string
	Checksum    string
	Limit       string
	BudgetText  string
	Attempts    string
	StatusLabel string
}

func ToSafetyStockCycleView(item *SafetyStockCycle) *SafetyStockCycleView {
	return &SafetyStockCycleView{
		CodeText:    item.Code,
		Title:       item.Title,
		BasketSize:  strconv.Itoa(item.BasketSize),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Unit:        item.Unit,
		Checksum:    item.Checksum,
		Limit:       strconv.Itoa(item.Limit),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockCycleViews(items []*SafetyStockCycle) []*SafetyStockCycleView {
	views := []*SafetyStockCycleView{}
	for _, item := range items {
		views = append(views, ToSafetyStockCycleView(item))
	}
	return views
}

func SumSafetyStockCycleView(view *SafetyStockCycleView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedGraceDays) + float64(parsedLimit), nil
}

func SafetyStockCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeSafetyStockCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeSafetyStockCycleCode puts a safety stock cycle code in its canonical SSC- form.
func NormalizeSafetyStockCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSC-") {
		return clean
	}
	return fmt.Sprintf("SSC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifySafetyStockCycle names the band a safety stock cycle score falls in.
func ClassifySafetyStockCycle(score float64) string {
	if score < 21.1 {
		return "high"
	}
	if score < 33.3 {
		return "low"
	}
	if score < 57.9 {
		return "medium"
	}
	return "elevated"
}
