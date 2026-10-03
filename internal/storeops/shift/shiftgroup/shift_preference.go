package shiftgroup

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftPreferenceStatus where a shift preference is in its life cycle.
type ShiftPreferenceStatus string

const (
	ShiftPreferenceStatusIdle     ShiftPreferenceStatus = "idle"
	ShiftPreferenceStatusWarming  ShiftPreferenceStatus = "warming"
	ShiftPreferenceStatusReady    ShiftPreferenceStatus = "ready"
	ShiftPreferenceStatusDraining ShiftPreferenceStatus = "draining"
	ShiftPreferenceStatusStopped  ShiftPreferenceStatus = "stopped"
)

// ShiftPreference is a shift preference as the shift team keeps it.
type ShiftPreference struct {
	Code       string
	Name       string
	Discount   float64
	Tags       []string
	BasketSize int
	StoreID    string
	Threshold  float64
	ExpiresAt  int
	EndsAt     int
	Status     ShiftPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftPreference) IsTerminal() bool {
	switch s.Status {
	case ShiftPreferenceStatusStopped:
		return true
	}
	return false
}

func (s *ShiftPreference) CanMoveTo(next ShiftPreferenceStatus) bool {
	switch s.Status {
	case ShiftPreferenceStatusIdle:
		switch next {
		case ShiftPreferenceStatusWarming:
			return true
		}
		return false
	case ShiftPreferenceStatusWarming:
		switch next {
		case ShiftPreferenceStatusReady:
			return true
		}
		return false
	case ShiftPreferenceStatusReady:
		switch next {
		case ShiftPreferenceStatusStopped:
			return true
		}
		return false
	case ShiftPreferenceStatusDraining:
		return next == ShiftPreferenceStatusStopped
	}
	return false
}

func (s *ShiftPreference) MoveTo(next ShiftPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftPreference) Label() string {
	return fmt.Sprintf("%v %v", "shift preference", s.Code)
}

func (s *ShiftPreference) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShiftPreference) EffectiveValue() float64 {
	return math.Round(s.Discount*float64(s.EndsAt)*100) / 100
}

func (s *ShiftPreference) Copy() *ShiftPreference {
	return &ShiftPreference{
		Code:       s.Code,
		Name:       s.Name,
		Discount:   s.Discount,
		Tags:       s.Tags,
		BasketSize: s.BasketSize,
		StoreID:    s.StoreID,
		Threshold:  s.Threshold,
		ExpiresAt:  s.ExpiresAt,
		EndsAt:     s.EndsAt,
		Status:     s.Status,
	}
}

func (s *ShiftPreference) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftPreference starts a shift preference in status idle.
func NewShiftPreference(code string, name string) *ShiftPreference {
	return &ShiftPreference{
		Code:       code,
		Name:       name,
		Discount:   0.0,
		Tags:       []string{},
		BasketSize: 0,
		StoreID:    "",
		Threshold:  0.0,
		ExpiresAt:  0,
		EndsAt:     0,
		Status:     ShiftPreferenceStatusIdle,
	}
}

// ShiftPreferenceRule is a rule a shift preference must pass. Check returns its problems, or none.
type ShiftPreferenceRule interface {
	Check(item *ShiftPreference) []string
}

type ShiftPreferenceBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ShiftPreferenceRule = (*ShiftPreferenceBasketSizeRangeRule)(nil)

func (s *ShiftPreferenceBasketSizeRangeRule) Check(item *ShiftPreference) []string {
	value := item.BasketSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftPreferenceRequiredCodeRule struct {
	Message string
}

var _ ShiftPreferenceRule = (*ShiftPreferenceRequiredCodeRule)(nil)

func (s *ShiftPreferenceRequiredCodeRule) Check(item *ShiftPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftPreferenceRequiredNameRule struct {
	Message string
}

var _ ShiftPreferenceRule = (*ShiftPreferenceRequiredNameRule)(nil)

func (s *ShiftPreferenceRequiredNameRule) Check(item *ShiftPreference) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftPreferenceValidator runs every rule of a shift preference.
type ShiftPreferenceValidator struct {
	Rules []ShiftPreferenceRule
}

func (s *ShiftPreferenceValidator) Validate(item *ShiftPreference) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftPreferenceValidator) RequireValid(item *ShiftPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftPreferenceValidator) ValidateAll(items []*ShiftPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftPreferenceValidator() *ShiftPreferenceValidator {
	return &ShiftPreferenceValidator{
		Rules: []ShiftPreferenceRule{
			&ShiftPreferenceBasketSizeRangeRule{Min: 64, Max: 80},
			&ShiftPreferenceRequiredCodeRule{Message: "shift preference needs a value"},
			&ShiftPreferenceRequiredNameRule{Message: "shift preference needs an entry"},
		},
	}
}

// ShiftPreferenceStore keeps shift preferences by code.
type ShiftPreferenceStore interface {
	Find(code string) (*ShiftPreference, bool)
	Save(item *ShiftPreference)
	Remove(code string) bool
	List() []*ShiftPreference
}

// MemoryShiftPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryShiftPreferenceStore struct {
	Items map[string]*ShiftPreference
	Order []string
}

var _ ShiftPreferenceStore = (*MemoryShiftPreferenceStore)(nil)

func (m *MemoryShiftPreferenceStore) Find(code string) (*ShiftPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftPreferenceStore) Save(item *ShiftPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftPreferenceStore) Remove(code string) bool {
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

func (m *MemoryShiftPreferenceStore) List() []*ShiftPreference {
	out := []*ShiftPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftPreferenceStore() ShiftPreferenceStore {
	return &MemoryShiftPreferenceStore{Items: map[string]*ShiftPreference{}, Order: []string{}}
}

// CachedShiftPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedShiftPreferenceStore struct {
	Inner  ShiftPreferenceStore
	Cache  *cache.TTLCache[*ShiftPreference]
	Hits   int
	Misses int
}

var _ ShiftPreferenceStore = (*CachedShiftPreferenceStore)(nil)

func (c *CachedShiftPreferenceStore) Find(code string) (*ShiftPreference, bool) {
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

func (c *CachedShiftPreferenceStore) Save(item *ShiftPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftPreferenceStore) List() []*ShiftPreference {
	return c.Inner.List()
}

func NewCachedShiftPreferenceStore(inner ShiftPreferenceStore, ttl int, clockValue clock.Clock) ShiftPreferenceStore {
	return &CachedShiftPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftPreferenceQuery selects shift preferences. Empty fields match all.
type ShiftPreferenceQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (s *ShiftPreferenceQuery) Matches(item *ShiftPreference) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.ExpiresAt < s.MinExpiresAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftPreferenceQuery) Apply(items []*ShiftPreference) []*ShiftPreference {
	matched := collections.Filter(items, func(candidate *ShiftPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftPreferences(store ShiftPreferenceStore, query *ShiftPreferenceQuery) []*ShiftPreference {
	return query.Apply(store.List())
}

// ShiftPreferenceFactor is one step of the shift preference calculation.
type ShiftPreferenceFactor interface {
	Describe() string
	Adjust(item *ShiftPreference, value float64) float64
}

type TieredShiftPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftPreferenceFactor = (*TieredShiftPreferenceAdjuster)(nil)

func (tspa *TieredShiftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredShiftPreferenceAdjuster) Adjust(item *ShiftPreference, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

type NameShiftPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ ShiftPreferenceFactor = (*NameShiftPreferenceAdjuster)(nil)

func (n *NameShiftPreferenceAdjuster) Describe() string {
	return "by name"
}

func (n *NameShiftPreferenceAdjuster) Adjust(item *ShiftPreference, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentShiftPreferenceAdjuster struct {
	Percent float64
}

var _ ShiftPreferenceFactor = (*PercentShiftPreferenceAdjuster)(nil)

func (p *PercentShiftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftPreferenceAdjuster) Adjust(item *ShiftPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumShiftPreferenceAdjuster struct {
	Minimum float64
}

var _ ShiftPreferenceFactor = (*MinimumShiftPreferenceAdjuster)(nil)

func (m *MinimumShiftPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftPreferenceAdjuster) Adjust(item *ShiftPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShiftPreferenceEngine runs the shift preference steps in order and keeps a trace of each.
type ShiftPreferenceEngine struct {
	Steps   []ShiftPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftPreferenceEngine) Price(item *ShiftPreference) float64 {
	current := item.EffectiveValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftPreferenceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftPreferenceEngine) EvaluateAll(items []*ShiftPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShiftPreferenceEngine() *ShiftPreferenceEngine {
	return &ShiftPreferenceEngine{
		Steps: []ShiftPreferenceFactor{
			&TieredShiftPreferenceAdjuster{
				Bounds: []float64{2573.0, 3868.0, 5125.0, 5747.0},
				Rates:  []float64{1.0, 1.12, 1.12, 0.84},
			},
			&NameShiftPreferenceAdjuster{Factors: map[string]float64{"central": 1.0}},
			&PercentShiftPreferenceAdjuster{Percent: -14.8},
			&MinimumShiftPreferenceAdjuster{Minimum: 11.1},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 57896.4,
	}
}

// ShiftPreferenceView how screens and exports show a shift preference.
type ShiftPreferenceView struct {
	CodeText       string
	Name           string
	Discount       string
	BasketSizeText string
	StoreID        string
	ThresholdText  string
	ExpiresAtText  string
	EndsAt         string
	StatusLabel    string
}

func ToShiftPreferenceView(item *ShiftPreference) *ShiftPreferenceView {
	return &ShiftPreferenceView{
		CodeText:       item.Code,
		Name:           text.Truncate(item.Name, 120),
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		StoreID:        item.StoreID,
		ThresholdText:  strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ExpiresAtText:  strconv.Itoa(item.ExpiresAt),
		EndsAt:         strconv.Itoa(item.EndsAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToShiftPreferenceViews(items []*ShiftPreference) []*ShiftPreferenceView {
	views := []*ShiftPreferenceView{}
	for _, item := range items {
		views = append(views, ToShiftPreferenceView(item))
	}
	return views
}

func SumShiftPreferenceView(view *ShiftPreferenceView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedDiscount + float64(parsedBasketSize) + parsedThreshold, nil
}

// ShiftPreferenceReport totals of shift preferences by name.
type ShiftPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftPreferenceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShiftPreferenceReport(title string, items []*ShiftPreference, clockValue clock.Clock) *ShiftPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &ShiftPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ShiftPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ProbeShiftPreference runs the default retry policy against a probe that succeeds late.
func ProbeShiftPreference() int {
	policy := retry.DefaultPolicy("shift-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyShiftPreference names the band a shift preference score falls in.
func ClassifyShiftPreference(score float64) string {
	if score < 22.6 {
		return "medium"
	}
	if score < 90.6 {
		return "ok"
	}
	return "critical"
}

// ShiftPreferenceBudgetFit counts how many amounts fit in a budget of 11555.0, in order.
func ShiftPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11555.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
