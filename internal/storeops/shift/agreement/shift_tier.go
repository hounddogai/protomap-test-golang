package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftTierStatus where a shift tier is in its life cycle.
type ShiftTierStatus string

const (
	ShiftTierStatusIdle     ShiftTierStatus = "idle"
	ShiftTierStatusWarming  ShiftTierStatus = "warming"
	ShiftTierStatusReady    ShiftTierStatus = "ready"
	ShiftTierStatusDraining ShiftTierStatus = "draining"
	ShiftTierStatusStopped  ShiftTierStatus = "stopped"
)

// ShiftTier is the record of a shift tier and its current status.
type ShiftTier struct {
	Code         string
	Label        string
	Active       bool
	SKU          string
	Currency     string
	Source       string
	ContactEmail string
	Name         string
	Minimum      float64
	Description  string
	ListPrice    float64
	Status       ShiftTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftTier) IsTerminal() bool {
	switch s.Status {
	case ShiftTierStatusStopped:
		return true
	}
	return false
}

func (s *ShiftTier) CanMoveTo(next ShiftTierStatus) bool {
	switch s.Status {
	case ShiftTierStatusIdle:
		switch next {
		case ShiftTierStatusWarming, ShiftTierStatusDraining:
			return true
		}
		return false
	case ShiftTierStatusWarming:
		switch next {
		case ShiftTierStatusReady, ShiftTierStatusStopped:
			return true
		}
		return false
	case ShiftTierStatusReady:
		switch next {
		case ShiftTierStatusDraining, ShiftTierStatusStopped:
			return true
		}
		return false
	case ShiftTierStatusDraining:
		switch next {
		case ShiftTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftTier) MoveTo(next ShiftTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftTier) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ShiftTier) AdjustedValue() float64 {
	return math.Round(s.Minimum*s.ListPrice*100) / 100
}

func (s *ShiftTier) Copy() *ShiftTier {
	return &ShiftTier{
		Code:         s.Code,
		Label:        s.Label,
		Active:       s.Active,
		SKU:          s.SKU,
		Currency:     s.Currency,
		Source:       s.Source,
		ContactEmail: s.ContactEmail,
		Name:         s.Name,
		Minimum:      s.Minimum,
		Description:  s.Description,
		ListPrice:    s.ListPrice,
		Status:       s.Status,
	}
}

func (s *ShiftTier) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewShiftTier starts a shift tier in status idle.
func NewShiftTier(code string, label string) *ShiftTier {
	return &ShiftTier{
		Code:         code,
		Label:        label,
		Active:       false,
		SKU:          "",
		Currency:     "",
		Source:       "",
		ContactEmail: "",
		Name:         "",
		Minimum:      0.0,
		Description:  "",
		ListPrice:    0.0,
		Status:       ShiftTierStatusIdle,
	}
}

// ShiftTierRule is a rule a shift tier must pass. Check returns its problems, or none.
type ShiftTierRule interface {
	Check(item *ShiftTier) []string
}

type ShiftTierListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftTierRule = (*ShiftTierListPriceRangeRule)(nil)

func (s *ShiftTierListPriceRangeRule) Check(item *ShiftTier) []string {
	value := item.ListPrice
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftTierCodePrefixRule struct {
	Prefix string
}

var _ ShiftTierRule = (*ShiftTierCodePrefixRule)(nil)

func (s *ShiftTierCodePrefixRule) Check(item *ShiftTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShiftTierActiveGuardRule struct {
	Limit float64
}

var _ ShiftTierRule = (*ShiftTierActiveGuardRule)(nil)

func (s *ShiftTierActiveGuardRule) Check(item *ShiftTier) []string {
	if item.Active && item.Minimum > s.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while active", item.Minimum, s.Limit)}
	}
	return []string{}
}

type ShiftTierRequiredCurrencyRule struct {
	Message string
}

var _ ShiftTierRule = (*ShiftTierRequiredCurrencyRule)(nil)

func (s *ShiftTierRequiredCurrencyRule) Check(item *ShiftTier) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftTierRequiredLabelRule struct {
	Message string
}

var _ ShiftTierRule = (*ShiftTierRequiredLabelRule)(nil)

func (s *ShiftTierRequiredLabelRule) Check(item *ShiftTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftTierValidator runs every rule of a shift tier.
type ShiftTierValidator struct {
	Rules []ShiftTierRule
}

func (s *ShiftTierValidator) Validate(item *ShiftTier) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftTierValidator) RequireValid(item *ShiftTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftTierValidator) ValidateAll(items []*ShiftTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftTierValidator() *ShiftTierValidator {
	return &ShiftTierValidator{
		Rules: []ShiftTierRule{
			&ShiftTierListPriceRangeRule{Min: 1.2, Max: 924.6},
			&ShiftTierCodePrefixRule{Prefix: "REF"},
			&ShiftTierActiveGuardRule{Limit: 9.5},
			&ShiftTierRequiredCurrencyRule{Message: "shift tier needs an entry"},
			&ShiftTierRequiredLabelRule{Message: "shift tier needs this field"},
		},
	}
}

// ShiftTierStore keeps shift tiers by code.
type ShiftTierStore interface {
	Find(code string) (*ShiftTier, bool)
	Save(item *ShiftTier)
	Remove(code string) bool
	List() []*ShiftTier
}

// MemoryShiftTierStore keeps records in memory, in the order they were first saved.
type MemoryShiftTierStore struct {
	Items map[string]*ShiftTier
	Order []string
}

var _ ShiftTierStore = (*MemoryShiftTierStore)(nil)

func (m *MemoryShiftTierStore) Find(code string) (*ShiftTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftTierStore) Save(item *ShiftTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftTierStore) Remove(code string) bool {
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

func (m *MemoryShiftTierStore) List() []*ShiftTier {
	out := []*ShiftTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftTierStore() ShiftTierStore {
	return &MemoryShiftTierStore{Items: map[string]*ShiftTier{}, Order: []string{}}
}

// CachedShiftTierStore serves reads from a short-lived cache in front of another store.
type CachedShiftTierStore struct {
	Inner  ShiftTierStore
	Cache  *cache.TTLCache[*ShiftTier]
	Hits   int
	Misses int
}

var _ ShiftTierStore = (*CachedShiftTierStore)(nil)

func (c *CachedShiftTierStore) Find(code string) (*ShiftTier, bool) {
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

func (c *CachedShiftTierStore) Save(item *ShiftTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftTierStore) List() []*ShiftTier {
	return c.Inner.List()
}

func NewCachedShiftTierStore(inner ShiftTierStore, ttl int, clockValue clock.Clock) ShiftTierStore {
	return &CachedShiftTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftTierQuery selects shift tiers. Empty fields match all.
type ShiftTierQuery struct {
	Source     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *ShiftTierQuery) Matches(item *ShiftTier) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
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

func (s *ShiftTierQuery) Apply(items []*ShiftTier) []*ShiftTier {
	matched := collections.Filter(items, func(candidate *ShiftTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftTiers(store ShiftTierStore, query *ShiftTierQuery) []*ShiftTier {
	return query.Apply(store.List())
}

// ShiftTierModifier is one step of the shift tier calculation.
type ShiftTierModifier interface {
	Describe() string
	Adjust(item *ShiftTier, value float64) float64
}

type ShiftTierMinimumOffsetAdjuster struct {
	Weight float64
}

var _ ShiftTierModifier = (*ShiftTierMinimumOffsetAdjuster)(nil)

func (s *ShiftTierMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", s.Weight)
}

func (s *ShiftTierMinimumOffsetAdjuster) Adjust(item *ShiftTier, value float64) float64 {
	return value + item.Minimum*s.Weight
}

type FlaggedShiftTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftTierModifier = (*FlaggedShiftTierAdjuster)(nil)

func (f *FlaggedShiftTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftTierAdjuster) Adjust(item *ShiftTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceShiftTierAdjuster struct {
	Factors map[string]float64
}

var _ ShiftTierModifier = (*SourceShiftTierAdjuster)(nil)

func (s *SourceShiftTierAdjuster) Describe() string {
	return "by source"
}

func (s *SourceShiftTierAdjuster) Adjust(item *ShiftTier, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingShiftTierAdjuster struct {
	Step float64
}

var _ ShiftTierModifier = (*RoundingShiftTierAdjuster)(nil)

func (r *RoundingShiftTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftTierAdjuster) Adjust(item *ShiftTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapShiftTierAdjuster struct {
	Cap float64
}

var _ ShiftTierModifier = (*CapShiftTierAdjuster)(nil)

func (c *CapShiftTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftTierAdjuster) Adjust(item *ShiftTier, value float64) float64 {
	return min(value, c.Cap)
}

// ShiftTierEngine runs the shift tier steps in order and keeps a trace of each.
type ShiftTierEngine struct {
	Steps   []ShiftTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftTierEngine) Price(item *ShiftTier) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftTierEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftTierEngine) EvaluateAll(items []*ShiftTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShiftTierEngine(flagsValue *flags.Registry) *ShiftTierEngine {
	return &ShiftTierEngine{
		Steps: []ShiftTierModifier{
			&ShiftTierMinimumOffsetAdjuster{Weight: 1.62},
			&FlaggedShiftTierAdjuster{Flags: flagsValue, Flag: "shift-tier-weighted", Percent: 2.3},
			&SourceShiftTierAdjuster{Factors: map[string]float64{"central": 1.01, "online": 1.36, "east": 0.94}},
			&RoundingShiftTierAdjuster{Step: 1.0},
			&CapShiftTierAdjuster{Cap: 30396.0},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 31734.8,
	}
}

// ShiftTierView how screens and exports show a shift tier.
type ShiftTierView struct {
	Code          string
	LabelText     string
	ActiveText    string
	SKU           string
	CurrencyText  string
	SourceText    string
	ContactEmail  string
	NameText      string
	Minimum       string
	Description   string
	ListPriceText string
	StatusLabel   string
}

func ToShiftTierView(item *ShiftTier) *ShiftTierView {
	return &ShiftTierView{
		Code:          item.Code,
		LabelText:     item.Label,
		ActiveText:    fmt.Sprintf("%v", item.Active),
		SKU:           item.SKU,
		CurrencyText:  item.Currency,
		SourceText:    item.Source,
		ContactEmail:  item.ContactEmail,
		NameText:      text.Truncate(item.Name, 40),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Description:   item.Description,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShiftTierViews(items []*ShiftTier) []*ShiftTierView {
	views := []*ShiftTierView{}
	for _, item := range items {
		views = append(views, ToShiftTierView(item))
	}
	return views
}

func SumShiftTierView(view *ShiftTierView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedMinimum + parsedListPrice, nil
}

// ShiftTierReport totals of shift tiers by source.
type ShiftTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftTierReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"source", "count", "total", "share"})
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

func BuildShiftTierReport(title string, items []*ShiftTier, clockValue clock.Clock) *ShiftTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ShiftTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftTierManager moves shift tiers through their life cycle and keeps a journal of what it did.
type ShiftTierManager struct {
	Store     ShiftTierStore
	Validator *ShiftTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftTierEngine
}

func (s *ShiftTierManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftTierManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift tier %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftTierStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShiftTierManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift tier %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftTierStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShiftTierManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift tier %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftTierManager) Sweep(cutoff int) int {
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

func NewShiftTierManager(store ShiftTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShiftTierManager {
	return &ShiftTierManager{
		Store:     store,
		Validator: DefaultShiftTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftTierEngine(flagsValue),
	}
}

func ShiftTierBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ShiftTierBudgetFit counts how many amounts fit in a budget of 41230.0, in order.
func ShiftTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41230.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
