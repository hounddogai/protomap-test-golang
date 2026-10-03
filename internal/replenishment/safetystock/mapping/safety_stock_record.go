package mapping

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockRecordStatus where a safety stock record is in its life cycle.
type SafetyStockRecordStatus string

const (
	SafetyStockRecordStatusPlanned    SafetyStockRecordStatus = "planned"
	SafetyStockRecordStatusScheduled  SafetyStockRecordStatus = "scheduled"
	SafetyStockRecordStatusInProgress SafetyStockRecordStatus = "in_progress"
	SafetyStockRecordStatusCompleted  SafetyStockRecordStatus = "completed"
	SafetyStockRecordStatusCancelled  SafetyStockRecordStatus = "cancelled"
)

// SafetyStockRecord is a safety stock record as the safety stock team keeps it.
type SafetyStockRecord struct {
	Code            string
	Name            string
	DurationMinutes int
	Discount        float64
	Reviewer        string
	Budget          float64
	Pinned          bool
	BasketSize      int
	Status          SafetyStockRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockRecord) IsTerminal() bool {
	switch s.Status {
	case SafetyStockRecordStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockRecord) CanMoveTo(next SafetyStockRecordStatus) bool {
	switch s.Status {
	case SafetyStockRecordStatusPlanned:
		return next == SafetyStockRecordStatusScheduled || next == SafetyStockRecordStatusCompleted
	case SafetyStockRecordStatusScheduled:
		return next == SafetyStockRecordStatusInProgress || next == SafetyStockRecordStatusCompleted
	case SafetyStockRecordStatusInProgress:
		return next == SafetyStockRecordStatusCompleted || next == SafetyStockRecordStatusCancelled
	case SafetyStockRecordStatusCompleted:
		switch next {
		case SafetyStockRecordStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockRecord) MoveTo(next SafetyStockRecordStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock record %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockRecord) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SafetyStockRecord) AdjustedLoad() float64 {
	return math.Round(float64(s.DurationMinutes)*s.Discount*100) / 100
}

func (s *SafetyStockRecord) Copy() *SafetyStockRecord {
	return &SafetyStockRecord{
		Code:            s.Code,
		Name:            s.Name,
		DurationMinutes: s.DurationMinutes,
		Discount:        s.Discount,
		Reviewer:        s.Reviewer,
		Budget:          s.Budget,
		Pinned:          s.Pinned,
		BasketSize:      s.BasketSize,
		Status:          s.Status,
	}
}

func (s *SafetyStockRecord) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSafetyStockRecord starts a safety stock record in status planned.
func NewSafetyStockRecord(code string, name string) *SafetyStockRecord {
	return &SafetyStockRecord{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Discount:        0.0,
		Reviewer:        "",
		Budget:          0.0,
		Pinned:          false,
		BasketSize:      0,
		Status:          SafetyStockRecordStatusPlanned,
	}
}

// SafetyStockRecordRule is a rule a safety stock record must pass. Check returns its problems, or none.
type SafetyStockRecordRule interface {
	Check(item *SafetyStockRecord) []string
}

type SafetyStockRecordPinnedGuardRule struct {
	Limit int
}

var _ SafetyStockRecordRule = (*SafetyStockRecordPinnedGuardRule)(nil)

func (s *SafetyStockRecordPinnedGuardRule) Check(item *SafetyStockRecord) []string {
	if item.Pinned && item.DurationMinutes > s.Limit {
		return []string{fmt.Sprintf("duration minutes %v exceeds %v while pinned", item.DurationMinutes, s.Limit)}
	}
	return []string{}
}

type SafetyStockRecordBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockRecordRule = (*SafetyStockRecordBasketSizeRangeRule)(nil)

func (s *SafetyStockRecordBasketSizeRangeRule) Check(item *SafetyStockRecord) []string {
	value := item.BasketSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockRecordBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockRecordRule = (*SafetyStockRecordBudgetRangeRule)(nil)

func (s *SafetyStockRecordBudgetRangeRule) Check(item *SafetyStockRecord) []string {
	value := item.Budget
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SafetyStockRecordValidator runs every rule of a safety stock record.
type SafetyStockRecordValidator struct {
	Rules []SafetyStockRecordRule
}

func (s *SafetyStockRecordValidator) Validate(item *SafetyStockRecord) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SafetyStockRecordValidator) RequireValid(item *SafetyStockRecord) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockRecordValidator) ValidateAll(items []*SafetyStockRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockRecordValidator() *SafetyStockRecordValidator {
	return &SafetyStockRecordValidator{
		Rules: []SafetyStockRecordRule{
			&SafetyStockRecordPinnedGuardRule{Limit: 80},
			&SafetyStockRecordBasketSizeRangeRule{Min: 255, Max: 3600},
			&SafetyStockRecordBudgetRangeRule{Min: 4.9, Max: 3525.9},
		},
	}
}

// SafetyStockRecordStore keeps safety stock records by code.
type SafetyStockRecordStore interface {
	Find(code string) (*SafetyStockRecord, bool)
	Save(item *SafetyStockRecord)
	Remove(code string) bool
	List() []*SafetyStockRecord
}

// MemorySafetyStockRecordStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockRecordStore struct {
	Items map[string]*SafetyStockRecord
	Order []string
}

var _ SafetyStockRecordStore = (*MemorySafetyStockRecordStore)(nil)

func (m *MemorySafetyStockRecordStore) Find(code string) (*SafetyStockRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockRecordStore) Save(item *SafetyStockRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockRecordStore) Remove(code string) bool {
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

func (m *MemorySafetyStockRecordStore) List() []*SafetyStockRecord {
	out := []*SafetyStockRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockRecordStore() SafetyStockRecordStore {
	return &MemorySafetyStockRecordStore{Items: map[string]*SafetyStockRecord{}, Order: []string{}}
}

// CachedSafetyStockRecordStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockRecordStore struct {
	Inner  SafetyStockRecordStore
	Cache  *cache.TTLCache[*SafetyStockRecord]
	Hits   int
	Misses int
}

var _ SafetyStockRecordStore = (*CachedSafetyStockRecordStore)(nil)

func (c *CachedSafetyStockRecordStore) Find(code string) (*SafetyStockRecord, bool) {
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

func (c *CachedSafetyStockRecordStore) Save(item *SafetyStockRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockRecordStore) List() []*SafetyStockRecord {
	return c.Inner.List()
}

func NewCachedSafetyStockRecordStore(inner SafetyStockRecordStore, ttl int, clockValue clock.Clock) SafetyStockRecordStore {
	return &CachedSafetyStockRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockRecordQuery selects safety stock records. Empty fields match all.
type SafetyStockRecordQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *SafetyStockRecordQuery) Matches(item *SafetyStockRecord) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockRecordQuery) Apply(items []*SafetyStockRecord) []*SafetyStockRecord {
	matched := collections.Filter(items, func(candidate *SafetyStockRecord) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockRecords(store SafetyStockRecordStore, query *SafetyStockRecordQuery) []*SafetyStockRecord {
	return query.Apply(store.List())
}

// SafetyStockRecordStep is one step of the safety stock record calculation.
type SafetyStockRecordStep interface {
	Describe() string
	Adjust(item *SafetyStockRecord, value float64) float64
}

type CapSafetyStockRecordAdjuster struct {
	Cap float64
}

var _ SafetyStockRecordStep = (*CapSafetyStockRecordAdjuster)(nil)

func (c *CapSafetyStockRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockRecordAdjuster) Adjust(item *SafetyStockRecord, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSafetyStockRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockRecordStep = (*TieredSafetyStockRecordAdjuster)(nil)

func (tssra *TieredSafetyStockRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssra.Bounds))
}

func (tssra *TieredSafetyStockRecordAdjuster) Adjust(item *SafetyStockRecord, value float64) float64 {
	for index := range len(tssra.Bounds) {
		if value <= tssra.Bounds[index] && index < len(tssra.Rates) {
			return value * tssra.Rates[index]
		}
	}
	return value
}

type SafetyStockRecordBudgetOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockRecordStep = (*SafetyStockRecordBudgetOffsetAdjuster)(nil)

func (s *SafetyStockRecordBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", s.Weight)
}

func (s *SafetyStockRecordBudgetOffsetAdjuster) Adjust(item *SafetyStockRecord, value float64) float64 {
	return value + item.Budget*s.Weight
}

type NameSafetyStockRecordAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockRecordStep = (*NameSafetyStockRecordAdjuster)(nil)

func (n *NameSafetyStockRecordAdjuster) Describe() string {
	return "by name"
}

func (n *NameSafetyStockRecordAdjuster) Adjust(item *SafetyStockRecord, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SafetyStockRecordEngine runs the safety stock record steps in order and keeps a trace of each.
type SafetyStockRecordEngine struct {
	Steps   []SafetyStockRecordStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockRecordEngine) Run(item *SafetyStockRecord) float64 {
	current := item.AdjustedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockRecordEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockRecordEngine) EvaluateAll(items []*SafetyStockRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSafetyStockRecordEngine() *SafetyStockRecordEngine {
	return &SafetyStockRecordEngine{
		Steps: []SafetyStockRecordStep{
			&CapSafetyStockRecordAdjuster{Cap: 16819.0},
			&TieredSafetyStockRecordAdjuster{
				Bounds: []float64{1106.0, 2915.0, 6723.0},
				Rates:  []float64{0.9, 0.95, 0.94},
			},
			&SafetyStockRecordBudgetOffsetAdjuster{Weight: 1.22},
			&NameSafetyStockRecordAdjuster{
				Factors: map[string]float64{"south": 0.92, "retail": 0.86, "west": 1.1},
			},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 44942.0,
	}
}

// SafetyStockRecordView how screens and exports show a safety stock record.
type SafetyStockRecordView struct {
	CodeText        string
	NameText        string
	DurationMinutes string
	DiscountText    string
	Reviewer        string
	BudgetText      string
	Pinned          string
	BasketSize      string
	StatusLabel     string
}

func ToSafetyStockRecordView(item *SafetyStockRecord) *SafetyStockRecordView {
	return &SafetyStockRecordView{
		CodeText:        text.Truncate(item.Code, 64),
		NameText:        text.Truncate(item.Name, 80),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		DiscountText:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Reviewer:        text.Truncate(item.Reviewer, 120),
		BudgetText:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		BasketSize:      strconv.Itoa(item.BasketSize),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockRecordViews(items []*SafetyStockRecord) []*SafetyStockRecordView {
	views := []*SafetyStockRecordView{}
	for _, item := range items {
		views = append(views, ToSafetyStockRecordView(item))
	}
	return views
}

func SumSafetyStockRecordView(view *SafetyStockRecordView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedDiscount + parsedBudget, nil
}

// SafetyStockRecordReport totals of safety stock records by name.
type SafetyStockRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockRecordReport) Render() string {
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

func BuildSafetyStockRecordReport(title string, items []*SafetyStockRecord, clockValue clock.Clock) *SafetyStockRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &SafetyStockRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockRecordWorkflow moves safety stock records through their life cycle and keeps a journal of what
// it did.
type SafetyStockRecordWorkflow struct {
	Store     SafetyStockRecordStore
	Validator *SafetyStockRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SafetyStockRecordEngine
}

func (s *SafetyStockRecordWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockRecordWorkflow) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock record %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockRecordStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SafetyStockRecordWorkflow) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock record %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockRecordStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SafetyStockRecordWorkflow) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("safety stock record %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SafetyStockRecordWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSafetyStockRecordWorkflow(store SafetyStockRecordStore, clockValue clock.Clock) *SafetyStockRecordWorkflow {
	return &SafetyStockRecordWorkflow{
		Store:     store,
		Validator: DefaultSafetyStockRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSafetyStockRecordEngine(),
	}
}

func SafetyStockRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// SafetyStockRecordBudgetFit counts how many amounts fit in a budget of 58452.0, in order.
func SafetyStockRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 58452.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SafetyStockRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
