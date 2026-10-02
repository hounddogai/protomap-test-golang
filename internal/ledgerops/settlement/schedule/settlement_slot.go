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

// SettlementSlotStatus where a settlement slot is in its life cycle.
type SettlementSlotStatus string

const (
	SettlementSlotStatusRequested SettlementSlotStatus = "requested"
	SettlementSlotStatusGranted   SettlementSlotStatus = "granted"
	SettlementSlotStatusRevoked   SettlementSlotStatus = "revoked"
	SettlementSlotStatusExpired   SettlementSlotStatus = "expired"
)

// SettlementSlot is a settlement slot. Its code is unique within a tenant.
type SettlementSlot struct {
	Code         string
	Title        string
	Discount     float64
	Approved     bool
	BasketSize   int
	ListPrice    float64
	Country      string
	LeadTimeDays int
	Amount       float64
	Minimum      float64
	Status       SettlementSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementSlot) IsTerminal() bool {
	switch s.Status {
	case SettlementSlotStatusExpired:
		return true
	}
	return false
}

func (s *SettlementSlot) CanMoveTo(next SettlementSlotStatus) bool {
	switch s.Status {
	case SettlementSlotStatusRequested:
		switch next {
		case SettlementSlotStatusRevoked:
			return true
		}
		return false
	case SettlementSlotStatusGranted:
		return next == SettlementSlotStatusExpired
	case SettlementSlotStatusRevoked:
		return next == SettlementSlotStatusExpired
	}
	return false
}

func (s *SettlementSlot) MoveTo(next SettlementSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementSlot) Label() string {
	return fmt.Sprintf("%v %v", "settlement slot", s.Code)
}

func (s *SettlementSlot) WeightedLoad() float64 {
	return math.Round((float64(s.BasketSize)+float64(s.LeadTimeDays))*100) / 100
}

func (s *SettlementSlot) Copy() *SettlementSlot {
	return &SettlementSlot{
		Code:         s.Code,
		Title:        s.Title,
		Discount:     s.Discount,
		Approved:     s.Approved,
		BasketSize:   s.BasketSize,
		ListPrice:    s.ListPrice,
		Country:      s.Country,
		LeadTimeDays: s.LeadTimeDays,
		Amount:       s.Amount,
		Minimum:      s.Minimum,
		Status:       s.Status,
	}
}

func (s *SettlementSlot) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSettlementSlot starts a settlement slot in status requested.
func NewSettlementSlot(code string, title string) *SettlementSlot {
	return &SettlementSlot{
		Code:         code,
		Title:        title,
		Discount:     0.0,
		Approved:     false,
		BasketSize:   0,
		ListPrice:    0.0,
		Country:      "",
		LeadTimeDays: 0,
		Amount:       0.0,
		Minimum:      0.0,
		Status:       SettlementSlotStatusRequested,
	}
}

// SettlementSlotRule is a rule a settlement slot must pass. Check returns its problems, or none.
type SettlementSlotRule interface {
	Check(item *SettlementSlot) []string
}

type SettlementSlotApprovedGuardRule struct {
	Limit float64
}

var _ SettlementSlotRule = (*SettlementSlotApprovedGuardRule)(nil)

func (s *SettlementSlotApprovedGuardRule) Check(item *SettlementSlot) []string {
	if item.Approved && item.Discount > s.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while approved", item.Discount, s.Limit)}
	}
	return []string{}
}

type SettlementSlotAllowedCountryRule struct {
	Allowed []string
}

var _ SettlementSlotRule = (*SettlementSlotAllowedCountryRule)(nil)

func (s *SettlementSlotAllowedCountryRule) Check(item *SettlementSlot) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Country)) {
		return []string{fmt.Sprintf("country %v is blocked", item.Country)}
	}
	return []string{}
}

type SettlementSlotLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ SettlementSlotRule = (*SettlementSlotLeadTimeDaysRangeRule)(nil)

func (s *SettlementSlotLeadTimeDaysRangeRule) Check(item *SettlementSlot) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementSlotListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementSlotRule = (*SettlementSlotListPriceRangeRule)(nil)

func (s *SettlementSlotListPriceRangeRule) Check(item *SettlementSlot) []string {
	value := item.ListPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementSlotCodeLengthRule struct {
	MaxLength int
}

var _ SettlementSlotRule = (*SettlementSlotCodeLengthRule)(nil)

func (s *SettlementSlotCodeLengthRule) Check(item *SettlementSlot) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementSlotDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementSlotRule = (*SettlementSlotDiscountRangeRule)(nil)

func (s *SettlementSlotDiscountRangeRule) Check(item *SettlementSlot) []string {
	value := item.Discount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SettlementSlotValidator runs every rule of a settlement slot.
type SettlementSlotValidator struct {
	Rules []SettlementSlotRule
}

func (s *SettlementSlotValidator) Validate(item *SettlementSlot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementSlotValidator) RequireValid(item *SettlementSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementSlotValidator) ValidateAll(items []*SettlementSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementSlotValidator() *SettlementSlotValidator {
	return &SettlementSlotValidator{
		Rules: []SettlementSlotRule{
			&SettlementSlotApprovedGuardRule{Limit: 1.7},
			&SettlementSlotAllowedCountryRule{Allowed: []string{"lenient", "weighted", "seasonal"}},
			&SettlementSlotLeadTimeDaysRangeRule{Min: 32, Max: 1000},
			&SettlementSlotListPriceRangeRule{Min: 9.9, Max: 3437.9},
			&SettlementSlotCodeLengthRule{MaxLength: 64},
			&SettlementSlotDiscountRangeRule{Min: 4.5, Max: 756.5},
		},
	}
}

// SettlementSlotStore keeps settlement slots by code.
type SettlementSlotStore interface {
	Find(code string) (*SettlementSlot, bool)
	Save(item *SettlementSlot)
	Remove(code string) bool
	List() []*SettlementSlot
}

// MemorySettlementSlotStore keeps records in memory, in the order they were first saved.
type MemorySettlementSlotStore struct {
	Items map[string]*SettlementSlot
	Order []string
}

var _ SettlementSlotStore = (*MemorySettlementSlotStore)(nil)

func (m *MemorySettlementSlotStore) Find(code string) (*SettlementSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementSlotStore) Save(item *SettlementSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementSlotStore) Remove(code string) bool {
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

func (m *MemorySettlementSlotStore) List() []*SettlementSlot {
	out := []*SettlementSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementSlotStore() SettlementSlotStore {
	return &MemorySettlementSlotStore{Items: map[string]*SettlementSlot{}, Order: []string{}}
}

// CachedSettlementSlotStore serves reads from a short-lived cache in front of another store.
type CachedSettlementSlotStore struct {
	Inner  SettlementSlotStore
	Cache  *cache.TTLCache[*SettlementSlot]
	Hits   int
	Misses int
}

var _ SettlementSlotStore = (*CachedSettlementSlotStore)(nil)

func (c *CachedSettlementSlotStore) Find(code string) (*SettlementSlot, bool) {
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

func (c *CachedSettlementSlotStore) Save(item *SettlementSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementSlotStore) List() []*SettlementSlot {
	return c.Inner.List()
}

func NewCachedSettlementSlotStore(inner SettlementSlotStore, ttl int, clockValue clock.Clock) SettlementSlotStore {
	return &CachedSettlementSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementSlot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementSlotQuery selects settlement slots. Empty fields match all.
type SettlementSlotQuery struct {
	Country    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *SettlementSlotQuery) Matches(item *SettlementSlot) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementSlotQuery) Apply(items []*SettlementSlot) []*SettlementSlot {
	matched := collections.Filter(items, func(candidate *SettlementSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementSlots(store SettlementSlotStore, query *SettlementSlotQuery) []*SettlementSlot {
	return query.Apply(store.List())
}

// SettlementSlotAdjuster is one step of the settlement slot calculation.
type SettlementSlotAdjuster interface {
	Describe() string
	Adjust(item *SettlementSlot, value float64) float64
}

type PercentSettlementSlotAdjuster struct {
	Percent float64
}

var _ SettlementSlotAdjuster = (*PercentSettlementSlotAdjuster)(nil)

func (p *PercentSettlementSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementSlotAdjuster) Adjust(item *SettlementSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedSettlementSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementSlotAdjuster = (*FlaggedSettlementSlotAdjuster)(nil)

func (f *FlaggedSettlementSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementSlotAdjuster) Adjust(item *SettlementSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSettlementSlotAdjuster struct {
	Cap float64
}

var _ SettlementSlotAdjuster = (*CapSettlementSlotAdjuster)(nil)

func (c *CapSettlementSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementSlotAdjuster) Adjust(item *SettlementSlot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSettlementSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementSlotAdjuster = (*TieredSettlementSlotAdjuster)(nil)

func (tssa *TieredSettlementSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredSettlementSlotAdjuster) Adjust(item *SettlementSlot, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type MinimumSettlementSlotAdjuster struct {
	Minimum float64
}

var _ SettlementSlotAdjuster = (*MinimumSettlementSlotAdjuster)(nil)

func (m *MinimumSettlementSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementSlotAdjuster) Adjust(item *SettlementSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingSettlementSlotAdjuster struct {
	Step float64
}

var _ SettlementSlotAdjuster = (*RoundingSettlementSlotAdjuster)(nil)

func (r *RoundingSettlementSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSettlementSlotAdjuster) Adjust(item *SettlementSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// SettlementSlotEngine runs the settlement slot steps in order and keeps a trace of each.
type SettlementSlotEngine struct {
	Steps   []SettlementSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementSlotEngine) Compute(item *SettlementSlot) float64 {
	current := item.WeightedLoad()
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

func (s *SettlementSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementSlotEngine) EvaluateAll(items []*SettlementSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSettlementSlotEngine(flagsValue *flags.Registry) *SettlementSlotEngine {
	return &SettlementSlotEngine{
		Steps: []SettlementSlotAdjuster{
			&PercentSettlementSlotAdjuster{Percent: 12.2},
			&FlaggedSettlementSlotAdjuster{Flags: flagsValue, Flag: "settlement-slot-tiered", Percent: 1.0},
			&CapSettlementSlotAdjuster{Cap: 11120.0},
			&TieredSettlementSlotAdjuster{Bounds: []float64{6049.0, 9683.0}, Rates: []float64{0.82, 1.04}},
			&MinimumSettlementSlotAdjuster{Minimum: 13.5},
			&RoundingSettlementSlotAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 8429.5,
	}
}

// SettlementSlotView how screens and exports show a settlement slot.
type SettlementSlotView struct {
	Code             string
	Title            string
	Discount         string
	ApprovedText     string
	BasketSize       string
	ListPrice        string
	Country          string
	LeadTimeDaysText string
	Amount           string
	Minimum          string
	StatusLabel      string
}

func ToSettlementSlotView(item *SettlementSlot) *SettlementSlotView {
	return &SettlementSlotView{
		Code:             item.Code,
		Title:            text.Truncate(item.Title, 64),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ApprovedText:     fmt.Sprintf("%v", item.Approved),
		BasketSize:       strconv.Itoa(item.BasketSize),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Country:          text.Truncate(item.Country, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementSlotViews(items []*SettlementSlot) []*SettlementSlotView {
	views := []*SettlementSlotView{}
	for _, item := range items {
		views = append(views, ToSettlementSlotView(item))
	}
	return views
}

func SumSettlementSlotView(view *SettlementSlotView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedDiscount + float64(parsedBasketSize) + parsedListPrice, nil
}

// SettlementSlotReport totals of settlement slots by country.
type SettlementSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementSlotReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildSettlementSlotReport(title string, items []*SettlementSlot, clockValue clock.Clock) *SettlementSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &SettlementSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// SettlementSlotWorkflow moves settlement slots through their life cycle and keeps a journal of what it did.
type SettlementSlotWorkflow struct {
	Store     SettlementSlotStore
	Validator *SettlementSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementSlotEngine
}

func (s *SettlementSlotWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementSlotWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement slot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementSlotStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SettlementSlotWorkflow) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement slot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementSlotStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SettlementSlotWorkflow) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement slot %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementSlotWorkflow) Sweep(cutoff int) int {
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

func NewSettlementSlotWorkflow(store SettlementSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *SettlementSlotWorkflow {
	return &SettlementSlotWorkflow{
		Store:     store,
		Validator: DefaultSettlementSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementSlotEngine(flagsValue),
	}
}

func SettlementSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifySettlementSlot names the band a settlement slot score falls in.
func ClassifySettlementSlot(score float64) string {
	if score < 10.3 {
		return "minimal"
	}
	if score < 39.3 {
		return "medium"
	}
	if score < 46.3 {
		return "high"
	}
	return "ok"
}

// ProbeSettlementSlot runs the default retry policy against a probe that succeeds late.
func ProbeSettlementSlot() int {
	policy := retry.DefaultPolicy("settlement-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
