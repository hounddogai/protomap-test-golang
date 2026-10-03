// Package allocation holds the ship from store allocation records of omnichannel's ship from store work, and
// the rules, stores, and calculations around them.
package allocation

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

// ShipFromStoreAllocationStatus where a ship from store allocation is in its life cycle.
type ShipFromStoreAllocationStatus string

const (
	ShipFromStoreAllocationStatusProposed  ShipFromStoreAllocationStatus = "proposed"
	ShipFromStoreAllocationStatusApproved  ShipFromStoreAllocationStatus = "approved"
	ShipFromStoreAllocationStatusRejected  ShipFromStoreAllocationStatus = "rejected"
	ShipFromStoreAllocationStatusWithdrawn ShipFromStoreAllocationStatus = "withdrawn"
)

// ShipFromStoreAllocation is a ship from store allocation as the ship from store team keeps it.
type ShipFromStoreAllocation struct {
	Code        string
	Title       string
	ExternalRef string
	PackSize    int
	Timezone    string
	PromoCode   string
	Visible     bool
	Discount    float64
	Status      ShipFromStoreAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreAllocation) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (s *ShipFromStoreAllocation) CanMoveTo(next ShipFromStoreAllocationStatus) bool {
	switch s.Status {
	case ShipFromStoreAllocationStatusProposed:
		switch next {
		case ShipFromStoreAllocationStatusApproved:
			return true
		}
		return false
	case ShipFromStoreAllocationStatusApproved:
		return next == ShipFromStoreAllocationStatusRejected
	case ShipFromStoreAllocationStatusRejected:
		return next == ShipFromStoreAllocationStatusWithdrawn
	}
	return false
}

func (s *ShipFromStoreAllocation) MoveTo(next ShipFromStoreAllocationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store allocation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ShipFromStoreAllocation) NetExposure() float64 {
	return math.Round((s.Discount+float64(s.PackSize))*100) / 100
}

func (s *ShipFromStoreAllocation) Copy() *ShipFromStoreAllocation {
	return &ShipFromStoreAllocation{
		Code:        s.Code,
		Title:       s.Title,
		ExternalRef: s.ExternalRef,
		PackSize:    s.PackSize,
		Timezone:    s.Timezone,
		PromoCode:   s.PromoCode,
		Visible:     s.Visible,
		Discount:    s.Discount,
		Status:      s.Status,
	}
}

func (s *ShipFromStoreAllocation) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShipFromStoreAllocation starts a ship from store allocation in status proposed.
func NewShipFromStoreAllocation(code string, title string) *ShipFromStoreAllocation {
	return &ShipFromStoreAllocation{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		PackSize:    0,
		Timezone:    "",
		PromoCode:   "",
		Visible:     false,
		Discount:    0.0,
		Status:      ShipFromStoreAllocationStatusProposed,
	}
}

// ShipFromStoreAllocationRule is a rule a ship from store allocation must pass. Check returns its problems,
// or none.
type ShipFromStoreAllocationRule interface {
	Check(item *ShipFromStoreAllocation) []string
}

type ShipFromStoreAllocationRequiredTitleRule struct {
	Message string
}

var _ ShipFromStoreAllocationRule = (*ShipFromStoreAllocationRequiredTitleRule)(nil)

func (s *ShipFromStoreAllocationRequiredTitleRule) Check(item *ShipFromStoreAllocation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreAllocationPackSizeRangeRule struct {
	Min int
	Max int
}

var _ ShipFromStoreAllocationRule = (*ShipFromStoreAllocationPackSizeRangeRule)(nil)

func (s *ShipFromStoreAllocationPackSizeRangeRule) Check(item *ShipFromStoreAllocation) []string {
	value := item.PackSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, s.Max))
	}
	return problems
}

type ShipFromStoreAllocationRequiredExternalRefRule struct {
	Message string
}

var _ ShipFromStoreAllocationRule = (*ShipFromStoreAllocationRequiredExternalRefRule)(nil)

func (s *ShipFromStoreAllocationRequiredExternalRefRule) Check(item *ShipFromStoreAllocation) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShipFromStoreAllocationValidator runs every rule of a ship from store allocation.
type ShipFromStoreAllocationValidator struct {
	Rules []ShipFromStoreAllocationRule
}

func (s *ShipFromStoreAllocationValidator) Validate(item *ShipFromStoreAllocation) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreAllocationValidator) RequireValid(item *ShipFromStoreAllocation) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreAllocationValidator) ValidateAll(items []*ShipFromStoreAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreAllocationValidator() *ShipFromStoreAllocationValidator {
	return &ShipFromStoreAllocationValidator{
		Rules: []ShipFromStoreAllocationRule{
			&ShipFromStoreAllocationRequiredTitleRule{Message: "ship from store allocation needs this field"},
			&ShipFromStoreAllocationPackSizeRangeRule{Min: 16, Max: 255},
			&ShipFromStoreAllocationRequiredExternalRefRule{
				Message: "ship from store allocation needs an entry",
			},
		},
	}
}

// ShipFromStoreAllocationStore keeps ship from store allocations by code.
type ShipFromStoreAllocationStore interface {
	Find(code string) (*ShipFromStoreAllocation, bool)
	Save(item *ShipFromStoreAllocation)
	Remove(code string) bool
	List() []*ShipFromStoreAllocation
}

// MemoryShipFromStoreAllocationStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreAllocationStore struct {
	Items map[string]*ShipFromStoreAllocation
	Order []string
}

var _ ShipFromStoreAllocationStore = (*MemoryShipFromStoreAllocationStore)(nil)

func (m *MemoryShipFromStoreAllocationStore) Find(code string) (*ShipFromStoreAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreAllocationStore) Save(item *ShipFromStoreAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreAllocationStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreAllocationStore) List() []*ShipFromStoreAllocation {
	out := []*ShipFromStoreAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreAllocationStore() ShipFromStoreAllocationStore {
	return &MemoryShipFromStoreAllocationStore{Items: map[string]*ShipFromStoreAllocation{}, Order: []string{}}
}

// CachedShipFromStoreAllocationStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreAllocationStore struct {
	Inner  ShipFromStoreAllocationStore
	Cache  *cache.TTLCache[*ShipFromStoreAllocation]
	Hits   int
	Misses int
}

var _ ShipFromStoreAllocationStore = (*CachedShipFromStoreAllocationStore)(nil)

func (c *CachedShipFromStoreAllocationStore) Find(code string) (*ShipFromStoreAllocation, bool) {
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

func (c *CachedShipFromStoreAllocationStore) Save(item *ShipFromStoreAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreAllocationStore) List() []*ShipFromStoreAllocation {
	return c.Inner.List()
}

func NewCachedShipFromStoreAllocationStore(inner ShipFromStoreAllocationStore, ttl int, clockValue clock.Clock) ShipFromStoreAllocationStore {
	return &CachedShipFromStoreAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreAllocationQuery selects ship from store allocations. Empty fields match all.
type ShipFromStoreAllocationQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *ShipFromStoreAllocationQuery) Matches(item *ShipFromStoreAllocation) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreAllocationQuery) Apply(items []*ShipFromStoreAllocation) []*ShipFromStoreAllocation {
	matched := collections.Filter(items, func(candidate *ShipFromStoreAllocation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreAllocations(store ShipFromStoreAllocationStore, query *ShipFromStoreAllocationQuery) []*ShipFromStoreAllocation {
	return query.Apply(store.List())
}

// ShipFromStoreAllocationAdjuster is one step of the ship from store allocation calculation.
type ShipFromStoreAllocationAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStoreAllocation, value float64) float64
}

type PercentShipFromStoreAllocationAdjuster struct {
	Percent float64
}

var _ ShipFromStoreAllocationAdjuster = (*PercentShipFromStoreAllocationAdjuster)(nil)

func (p *PercentShipFromStoreAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreAllocationAdjuster) Adjust(item *ShipFromStoreAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingShipFromStoreAllocationAdjuster struct {
	Step float64
}

var _ ShipFromStoreAllocationAdjuster = (*RoundingShipFromStoreAllocationAdjuster)(nil)

func (r *RoundingShipFromStoreAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreAllocationAdjuster) Adjust(item *ShipFromStoreAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapShipFromStoreAllocationAdjuster struct {
	Cap float64
}

var _ ShipFromStoreAllocationAdjuster = (*CapShipFromStoreAllocationAdjuster)(nil)

func (c *CapShipFromStoreAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStoreAllocationAdjuster) Adjust(item *ShipFromStoreAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedShipFromStoreAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShipFromStoreAllocationAdjuster = (*FlaggedShipFromStoreAllocationAdjuster)(nil)

func (f *FlaggedShipFromStoreAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShipFromStoreAllocationAdjuster) Adjust(item *ShipFromStoreAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ShipFromStoreAllocationPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreAllocationAdjuster = (*ShipFromStoreAllocationPackSizeOffsetAdjuster)(nil)

func (s *ShipFromStoreAllocationPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", s.Weight)
}

func (s *ShipFromStoreAllocationPackSizeOffsetAdjuster) Adjust(item *ShipFromStoreAllocation, value float64) float64 {
	return value + float64(item.PackSize)*s.Weight
}

type TitleShipFromStoreAllocationAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreAllocationAdjuster = (*TitleShipFromStoreAllocationAdjuster)(nil)

func (tsfsaa *TitleShipFromStoreAllocationAdjuster) Describe() string {
	return "by title"
}

func (tsfsaa *TitleShipFromStoreAllocationAdjuster) Adjust(item *ShipFromStoreAllocation, value float64) float64 {
	factor, ok := tsfsaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShipFromStoreAllocationEngine runs the ship from store allocation steps in order and keeps a trace of each.
type ShipFromStoreAllocationEngine struct {
	Steps   []ShipFromStoreAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreAllocationEngine) Evaluate(item *ShipFromStoreAllocation) float64 {
	current := item.NetExposure()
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

func (s *ShipFromStoreAllocationEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreAllocationEngine) EvaluateAll(items []*ShipFromStoreAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShipFromStoreAllocationEngine(flagsValue *flags.Registry) *ShipFromStoreAllocationEngine {
	return &ShipFromStoreAllocationEngine{
		Steps: []ShipFromStoreAllocationAdjuster{
			&PercentShipFromStoreAllocationAdjuster{Percent: 19.3},
			&RoundingShipFromStoreAllocationAdjuster{Step: 1.0},
			&CapShipFromStoreAllocationAdjuster{Cap: 21561.0},
			&FlaggedShipFromStoreAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "ship-from-store-allocation-adaptive",
				Percent: 9.1,
			},
			&ShipFromStoreAllocationPackSizeOffsetAdjuster{Weight: 1.05},
			&TitleShipFromStoreAllocationAdjuster{
				Factors: map[string]float64{"north": 0.97, "central": 1.32, "retail": 1.08},
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 35125.7,
	}
}

// ShipFromStoreAllocationView how screens and exports show a ship from store allocation.
type ShipFromStoreAllocationView struct {
	Code          string
	Title         string
	ExternalRef   string
	PackSizeText  string
	TimezoneText  string
	PromoCodeText string
	Visible       string
	Discount      string
	StatusLabel   string
}

func ToShipFromStoreAllocationView(item *ShipFromStoreAllocation) *ShipFromStoreAllocationView {
	return &ShipFromStoreAllocationView{
		Code:          item.Code,
		Title:         item.Title,
		ExternalRef:   item.ExternalRef,
		PackSizeText:  strconv.Itoa(item.PackSize),
		TimezoneText:  item.Timezone,
		PromoCodeText: item.PromoCode,
		Visible:       fmt.Sprintf("%v", item.Visible),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreAllocationViews(items []*ShipFromStoreAllocation) []*ShipFromStoreAllocationView {
	views := []*ShipFromStoreAllocationView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreAllocationView(item))
	}
	return views
}

func SumShipFromStoreAllocationView(view *ShipFromStoreAllocationView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedPackSize) + parsedDiscount, nil
}

// ShipFromStoreAllocationReport totals of ship from store allocations by title.
type ShipFromStoreAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreAllocationReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildShipFromStoreAllocationReport(title string, items []*ShipFromStoreAllocation, clockValue clock.Clock) *ShipFromStoreAllocationReport {
	groups := collections.GroupBy(items, func(entry *ShipFromStoreAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShipFromStoreAllocation) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ShipFromStoreAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ShipFromStoreAllocationManager moves ship from store allocations through their life cycle and keeps a
// journal of what it did.
type ShipFromStoreAllocationManager struct {
	Store     ShipFromStoreAllocationStore
	Validator *ShipFromStoreAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStoreAllocationEngine
}

func (s *ShipFromStoreAllocationManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreAllocationManager) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store allocation %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreAllocationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *ShipFromStoreAllocationManager) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store allocation %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreAllocationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *ShipFromStoreAllocationManager) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store allocation %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStoreAllocationManager) ReviewStale(cutoff int) int {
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

func NewShipFromStoreAllocationManager(store ShipFromStoreAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShipFromStoreAllocationManager {
	return &ShipFromStoreAllocationManager{
		Store:     store,
		Validator: DefaultShipFromStoreAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStoreAllocationEngine(flagsValue),
	}
}

func ShipFromStoreAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyShipFromStoreAllocation names the band a ship from store allocation score falls in.
func ClassifyShipFromStoreAllocation(score float64) string {
	if score < 27.1 {
		return "low"
	}
	if score < 29.5 {
		return "high"
	}
	if score < 44.9 {
		return "medium"
	}
	return "minimal"
}
