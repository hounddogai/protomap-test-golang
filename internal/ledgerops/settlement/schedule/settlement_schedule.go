// Package schedule holds the settlement schedule records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package schedule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementScheduleStatus where a settlement schedule is in its life cycle.
type SettlementScheduleStatus string

const (
	SettlementScheduleStatusRequested SettlementScheduleStatus = "requested"
	SettlementScheduleStatusGranted   SettlementScheduleStatus = "granted"
	SettlementScheduleStatusRevoked   SettlementScheduleStatus = "revoked"
	SettlementScheduleStatusExpired   SettlementScheduleStatus = "expired"
)

// SettlementSchedule is a settlement schedule as the settlement team keeps it.
type SettlementSchedule struct {
	Code         string
	Name         string
	Amount       float64
	TaxCode      string
	Sequence     int
	ReorderPoint int
	MarginRate   float64
	Status       SettlementScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementSchedule) IsTerminal() bool {
	switch s.Status {
	case SettlementScheduleStatusExpired:
		return true
	}
	return false
}

func (s *SettlementSchedule) CanMoveTo(next SettlementScheduleStatus) bool {
	switch s.Status {
	case SettlementScheduleStatusRequested:
		return next == SettlementScheduleStatusGranted || next == SettlementScheduleStatusRevoked
	case SettlementScheduleStatusGranted:
		return next == SettlementScheduleStatusExpired
	case SettlementScheduleStatusRevoked:
		return next == SettlementScheduleStatusExpired
	}
	return false
}

func (s *SettlementSchedule) MoveTo(next SettlementScheduleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement schedule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementSchedule) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *SettlementSchedule) NetValue() float64 {
	return math.Round((float64(s.ReorderPoint)-float64(s.Sequence))*100) / 100
}

func (s *SettlementSchedule) Copy() *SettlementSchedule {
	return &SettlementSchedule{
		Code:         s.Code,
		Name:         s.Name,
		Amount:       s.Amount,
		TaxCode:      s.TaxCode,
		Sequence:     s.Sequence,
		ReorderPoint: s.ReorderPoint,
		MarginRate:   s.MarginRate,
		Status:       s.Status,
	}
}

func (s *SettlementSchedule) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementSchedule starts a settlement schedule in status requested.
func NewSettlementSchedule(code string, name string) *SettlementSchedule {
	return &SettlementSchedule{
		Code:         code,
		Name:         name,
		Amount:       0.0,
		TaxCode:      "",
		Sequence:     0,
		ReorderPoint: 0,
		MarginRate:   0.0,
		Status:       SettlementScheduleStatusRequested,
	}
}

// SettlementScheduleRule is a rule a settlement schedule must pass. Check returns its problems, or none.
type SettlementScheduleRule interface {
	Check(item *SettlementSchedule) []string
}

type SettlementScheduleMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementScheduleRule = (*SettlementScheduleMarginRateRangeRule)(nil)

func (s *SettlementScheduleMarginRateRangeRule) Check(item *SettlementSchedule) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementScheduleRequiredNameRule struct {
	Message string
}

var _ SettlementScheduleRule = (*SettlementScheduleRequiredNameRule)(nil)

func (s *SettlementScheduleRequiredNameRule) Check(item *SettlementSchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementScheduleNameLengthRule struct {
	MaxLength int
}

var _ SettlementScheduleRule = (*SettlementScheduleNameLengthRule)(nil)

func (s *SettlementScheduleNameLengthRule) Check(item *SettlementSchedule) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementScheduleCodeLengthRule struct {
	MaxLength int
}

var _ SettlementScheduleRule = (*SettlementScheduleCodeLengthRule)(nil)

func (s *SettlementScheduleCodeLengthRule) Check(item *SettlementSchedule) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SettlementScheduleValidator runs every rule of a settlement schedule.
type SettlementScheduleValidator struct {
	Rules []SettlementScheduleRule
}

func (s *SettlementScheduleValidator) Validate(item *SettlementSchedule) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementScheduleValidator) RequireValid(item *SettlementSchedule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementScheduleValidator) ValidateAll(items []*SettlementSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementScheduleValidator() *SettlementScheduleValidator {
	return &SettlementScheduleValidator{
		Rules: []SettlementScheduleRule{
			&SettlementScheduleMarginRateRangeRule{Min: 9.8, Max: 1525.6},
			&SettlementScheduleRequiredNameRule{Message: "settlement schedule needs this field"},
			&SettlementScheduleNameLengthRule{MaxLength: 64},
			&SettlementScheduleCodeLengthRule{MaxLength: 32},
		},
	}
}

// SettlementScheduleStore keeps settlement schedules by code.
type SettlementScheduleStore interface {
	Find(code string) (*SettlementSchedule, bool)
	Save(item *SettlementSchedule)
	Remove(code string) bool
	List() []*SettlementSchedule
}

// MemorySettlementScheduleStore keeps records in memory, in the order they were first saved.
type MemorySettlementScheduleStore struct {
	Items map[string]*SettlementSchedule
	Order []string
}

var _ SettlementScheduleStore = (*MemorySettlementScheduleStore)(nil)

func (m *MemorySettlementScheduleStore) Find(code string) (*SettlementSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementScheduleStore) Save(item *SettlementSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementScheduleStore) Remove(code string) bool {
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

func (m *MemorySettlementScheduleStore) List() []*SettlementSchedule {
	out := []*SettlementSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementScheduleStore() SettlementScheduleStore {
	return &MemorySettlementScheduleStore{Items: map[string]*SettlementSchedule{}, Order: []string{}}
}

// CachedSettlementScheduleStore serves reads from a short-lived cache in front of another store.
type CachedSettlementScheduleStore struct {
	Inner  SettlementScheduleStore
	Cache  *cache.TTLCache[*SettlementSchedule]
	Hits   int
	Misses int
}

var _ SettlementScheduleStore = (*CachedSettlementScheduleStore)(nil)

func (c *CachedSettlementScheduleStore) Find(code string) (*SettlementSchedule, bool) {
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

func (c *CachedSettlementScheduleStore) Save(item *SettlementSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementScheduleStore) List() []*SettlementSchedule {
	return c.Inner.List()
}

func NewCachedSettlementScheduleStore(inner SettlementScheduleStore, ttl int, clockValue clock.Clock) SettlementScheduleStore {
	return &CachedSettlementScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementSchedule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementScheduleQuery selects settlement schedules. Empty fields match all.
type SettlementScheduleQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *SettlementScheduleQuery) Matches(item *SettlementSchedule) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementScheduleQuery) Apply(items []*SettlementSchedule) []*SettlementSchedule {
	matched := collections.Filter(items, func(candidate *SettlementSchedule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementSchedules(store SettlementScheduleStore, query *SettlementScheduleQuery) []*SettlementSchedule {
	return query.Apply(store.List())
}

// SettlementScheduleAdjuster is one step of the settlement schedule calculation.
type SettlementScheduleAdjuster interface {
	Describe() string
	Adjust(item *SettlementSchedule, value float64) float64
}

type TieredSettlementScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementScheduleAdjuster = (*TieredSettlementScheduleAdjuster)(nil)

func (tssa *TieredSettlementScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredSettlementScheduleAdjuster) Adjust(item *SettlementSchedule, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type FlaggedSettlementScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementScheduleAdjuster = (*FlaggedSettlementScheduleAdjuster)(nil)

func (f *FlaggedSettlementScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementScheduleAdjuster) Adjust(item *SettlementSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSettlementScheduleAdjuster struct {
	Cap float64
}

var _ SettlementScheduleAdjuster = (*CapSettlementScheduleAdjuster)(nil)

func (c *CapSettlementScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementScheduleAdjuster) Adjust(item *SettlementSchedule, value float64) float64 {
	return min(value, c.Cap)
}

// SettlementScheduleEngine runs the settlement schedule steps in order and keeps a trace of each.
type SettlementScheduleEngine struct {
	Steps   []SettlementScheduleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementScheduleEngine) Price(item *SettlementSchedule) float64 {
	current := item.NetValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SettlementScheduleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementScheduleEngine) EvaluateAll(items []*SettlementSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSettlementScheduleEngine(flagsValue *flags.Registry) *SettlementScheduleEngine {
	return &SettlementScheduleEngine{
		Steps: []SettlementScheduleAdjuster{
			&TieredSettlementScheduleAdjuster{Bounds: []float64{1656.0, 8443.0}, Rates: []float64{0.96, 1.12}},
			&FlaggedSettlementScheduleAdjuster{
				Flags:   flagsValue,
				Flag:    "settlement-schedule-rolling",
				Percent: -0.7,
			},
			&CapSettlementScheduleAdjuster{Cap: 15683.0},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 70824.1,
	}
}

// SettlementScheduleView how screens and exports show a settlement schedule.
type SettlementScheduleView struct {
	Code             string
	Name             string
	Amount           string
	TaxCode          string
	SequenceText     string
	ReorderPointText string
	MarginRate       string
	StatusLabel      string
}

func ToSettlementScheduleView(item *SettlementSchedule) *SettlementScheduleView {
	return &SettlementScheduleView{
		Code:             text.Truncate(item.Code, 64),
		Name:             item.Name,
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		TaxCode:          text.Truncate(item.TaxCode, 120),
		SequenceText:     strconv.Itoa(item.Sequence),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementScheduleViews(items []*SettlementSchedule) []*SettlementScheduleView {
	views := []*SettlementScheduleView{}
	for _, item := range items {
		views = append(views, ToSettlementScheduleView(item))
	}
	return views
}

func SumSettlementScheduleView(view *SettlementScheduleView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedAmount + float64(parsedSequence) + float64(parsedReorderPoint), nil
}

// SettlementScheduleReport totals of settlement schedules by name.
type SettlementScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementScheduleReport) Render() string {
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

func BuildSettlementScheduleReport(title string, items []*SettlementSchedule, clockValue clock.Clock) *SettlementScheduleReport {
	groups := collections.GroupBy(items, func(entry *SettlementSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SettlementSchedule) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SettlementScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeSettlementScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSettlementSchedule runs the default retry policy against a probe that succeeds late.
func ProbeSettlementSchedule() int {
	policy := retry.DefaultPolicy("settlement-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
