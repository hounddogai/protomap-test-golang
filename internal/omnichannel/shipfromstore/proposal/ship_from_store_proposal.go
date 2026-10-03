// Package proposal holds the ship from store proposal records of omnichannel's ship from store work, and the
// rules, stores, and calculations around them.
package proposal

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

// ShipFromStoreProposalStatus where a ship from store proposal is in its life cycle.
type ShipFromStoreProposalStatus string

const (
	ShipFromStoreProposalStatusDraft     ShipFromStoreProposalStatus = "draft"
	ShipFromStoreProposalStatusPending   ShipFromStoreProposalStatus = "pending"
	ShipFromStoreProposalStatusActive    ShipFromStoreProposalStatus = "active"
	ShipFromStoreProposalStatusSuspended ShipFromStoreProposalStatus = "suspended"
	ShipFromStoreProposalStatusClosed    ShipFromStoreProposalStatus = "closed"
)

// ShipFromStoreProposal is a ship from store proposal as the ship from store team keeps it.
type ShipFromStoreProposal struct {
	Code         string
	Name         string
	VendorID     string
	LeadTimeDays int
	Currency     string
	BasketSize   int
	Status       ShipFromStoreProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreProposal) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreProposalStatusClosed:
		return true
	}
	return false
}

func (s *ShipFromStoreProposal) CanMoveTo(next ShipFromStoreProposalStatus) bool {
	switch s.Status {
	case ShipFromStoreProposalStatusDraft:
		return next == ShipFromStoreProposalStatusPending
	case ShipFromStoreProposalStatusPending:
		switch next {
		case ShipFromStoreProposalStatusActive:
			return true
		}
		return false
	case ShipFromStoreProposalStatusActive:
		return next == ShipFromStoreProposalStatusClosed
	case ShipFromStoreProposalStatusSuspended:
		return next == ShipFromStoreProposalStatusClosed
	}
	return false
}

func (s *ShipFromStoreProposal) MoveTo(next ShipFromStoreProposalStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store proposal %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreProposal) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ShipFromStoreProposal) WeightedValue() float64 {
	return math.Round((float64(s.BasketSize)+float64(s.LeadTimeDays))*100) / 100
}

func (s *ShipFromStoreProposal) Copy() *ShipFromStoreProposal {
	return &ShipFromStoreProposal{
		Code:         s.Code,
		Name:         s.Name,
		VendorID:     s.VendorID,
		LeadTimeDays: s.LeadTimeDays,
		Currency:     s.Currency,
		BasketSize:   s.BasketSize,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreProposal) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShipFromStoreProposal starts a ship from store proposal in status draft.
func NewShipFromStoreProposal(code string, name string) *ShipFromStoreProposal {
	return &ShipFromStoreProposal{
		Code:         code,
		Name:         name,
		VendorID:     "",
		LeadTimeDays: 0,
		Currency:     "",
		BasketSize:   0,
		Status:       ShipFromStoreProposalStatusDraft,
	}
}

// ShipFromStoreProposalRule is a rule a ship from store proposal must pass. Check returns its problems, or
// none.
type ShipFromStoreProposalRule interface {
	Check(item *ShipFromStoreProposal) []string
}

type ShipFromStoreProposalCurrencyLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreProposalRule = (*ShipFromStoreProposalCurrencyLengthRule)(nil)

func (s *ShipFromStoreProposalCurrencyLengthRule) Check(item *ShipFromStoreProposal) []string {
	size := len(item.Currency)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreProposalLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ShipFromStoreProposalRule = (*ShipFromStoreProposalLeadTimeDaysRangeRule)(nil)

func (s *ShipFromStoreProposalLeadTimeDaysRangeRule) Check(item *ShipFromStoreProposal) []string {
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

type ShipFromStoreProposalNameLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreProposalRule = (*ShipFromStoreProposalNameLengthRule)(nil)

func (s *ShipFromStoreProposalNameLengthRule) Check(item *ShipFromStoreProposal) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreProposalVendorIDLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreProposalRule = (*ShipFromStoreProposalVendorIDLengthRule)(nil)

func (s *ShipFromStoreProposalVendorIDLengthRule) Check(item *ShipFromStoreProposal) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShipFromStoreProposalValidator runs every rule of a ship from store proposal.
type ShipFromStoreProposalValidator struct {
	Rules []ShipFromStoreProposalRule
}

func (s *ShipFromStoreProposalValidator) Validate(item *ShipFromStoreProposal) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreProposalValidator) RequireValid(item *ShipFromStoreProposal) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreProposalValidator) ValidateAll(items []*ShipFromStoreProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreProposalValidator() *ShipFromStoreProposalValidator {
	return &ShipFromStoreProposalValidator{
		Rules: []ShipFromStoreProposalRule{
			&ShipFromStoreProposalCurrencyLengthRule{MaxLength: 1000},
			&ShipFromStoreProposalLeadTimeDaysRangeRule{Min: 80, Max: 255},
			&ShipFromStoreProposalNameLengthRule{MaxLength: 16},
			&ShipFromStoreProposalVendorIDLengthRule{MaxLength: 1000},
		},
	}
}

// ShipFromStoreProposalStore keeps ship from store proposals by code.
type ShipFromStoreProposalStore interface {
	Find(code string) (*ShipFromStoreProposal, bool)
	Save(item *ShipFromStoreProposal)
	Remove(code string) bool
	List() []*ShipFromStoreProposal
}

// MemoryShipFromStoreProposalStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreProposalStore struct {
	Items map[string]*ShipFromStoreProposal
	Order []string
}

var _ ShipFromStoreProposalStore = (*MemoryShipFromStoreProposalStore)(nil)

func (m *MemoryShipFromStoreProposalStore) Find(code string) (*ShipFromStoreProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreProposalStore) Save(item *ShipFromStoreProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreProposalStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreProposalStore) List() []*ShipFromStoreProposal {
	out := []*ShipFromStoreProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreProposalStore() ShipFromStoreProposalStore {
	return &MemoryShipFromStoreProposalStore{Items: map[string]*ShipFromStoreProposal{}, Order: []string{}}
}

// CachedShipFromStoreProposalStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreProposalStore struct {
	Inner  ShipFromStoreProposalStore
	Cache  *cache.TTLCache[*ShipFromStoreProposal]
	Hits   int
	Misses int
}

var _ ShipFromStoreProposalStore = (*CachedShipFromStoreProposalStore)(nil)

func (c *CachedShipFromStoreProposalStore) Find(code string) (*ShipFromStoreProposal, bool) {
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

func (c *CachedShipFromStoreProposalStore) Save(item *ShipFromStoreProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreProposalStore) List() []*ShipFromStoreProposal {
	return c.Inner.List()
}

func NewCachedShipFromStoreProposalStore(inner ShipFromStoreProposalStore, ttl int, clockValue clock.Clock) ShipFromStoreProposalStore {
	return &CachedShipFromStoreProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreProposal](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreProposalQuery selects ship from store proposals. Empty fields match all.
type ShipFromStoreProposalQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ShipFromStoreProposalQuery) Matches(item *ShipFromStoreProposal) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreProposalQuery) Apply(items []*ShipFromStoreProposal) []*ShipFromStoreProposal {
	matched := collections.Filter(items, func(candidate *ShipFromStoreProposal) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreProposals(store ShipFromStoreProposalStore, query *ShipFromStoreProposalQuery) []*ShipFromStoreProposal {
	return query.Apply(store.List())
}

// ShipFromStoreProposalAdjuster is one step of the ship from store proposal calculation.
type ShipFromStoreProposalAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStoreProposal, value float64) float64
}

type CapShipFromStoreProposalAdjuster struct {
	Cap float64
}

var _ ShipFromStoreProposalAdjuster = (*CapShipFromStoreProposalAdjuster)(nil)

func (c *CapShipFromStoreProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStoreProposalAdjuster) Adjust(item *ShipFromStoreProposal, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedShipFromStoreProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShipFromStoreProposalAdjuster = (*FlaggedShipFromStoreProposalAdjuster)(nil)

func (f *FlaggedShipFromStoreProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShipFromStoreProposalAdjuster) Adjust(item *ShipFromStoreProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumShipFromStoreProposalAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreProposalAdjuster = (*MinimumShipFromStoreProposalAdjuster)(nil)

func (m *MinimumShipFromStoreProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreProposalAdjuster) Adjust(item *ShipFromStoreProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ShipFromStoreProposalLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreProposalAdjuster = (*ShipFromStoreProposalLeadTimeDaysOffsetAdjuster)(nil)

func (s *ShipFromStoreProposalLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", s.Weight)
}

func (s *ShipFromStoreProposalLeadTimeDaysOffsetAdjuster) Adjust(item *ShipFromStoreProposal, value float64) float64 {
	return value + float64(item.LeadTimeDays)*s.Weight
}

// ShipFromStoreProposalEngine runs the ship from store proposal steps in order and keeps a trace of each.
type ShipFromStoreProposalEngine struct {
	Steps   []ShipFromStoreProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreProposalEngine) Compute(item *ShipFromStoreProposal) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShipFromStoreProposalEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreProposalEngine) EvaluateAll(items []*ShipFromStoreProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShipFromStoreProposalEngine(flagsValue *flags.Registry) *ShipFromStoreProposalEngine {
	return &ShipFromStoreProposalEngine{
		Steps: []ShipFromStoreProposalAdjuster{
			&CapShipFromStoreProposalAdjuster{Cap: 666.0},
			&FlaggedShipFromStoreProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "ship-from-store-proposal-fallback",
				Percent: 9.7,
			},
			&MinimumShipFromStoreProposalAdjuster{Minimum: 28.8},
			&ShipFromStoreProposalLeadTimeDaysOffsetAdjuster{Weight: 1.78},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 45439.1,
	}
}

// ShipFromStoreProposalView how screens and exports show a ship from store proposal.
type ShipFromStoreProposalView struct {
	Code             string
	Name             string
	VendorID         string
	LeadTimeDaysText string
	CurrencyText     string
	BasketSizeText   string
	StatusLabel      string
}

func ToShipFromStoreProposalView(item *ShipFromStoreProposal) *ShipFromStoreProposalView {
	return &ShipFromStoreProposalView{
		Code:             item.Code,
		Name:             item.Name,
		VendorID:         text.Truncate(item.VendorID, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		CurrencyText:     text.Truncate(item.Currency, 80),
		BasketSizeText:   strconv.Itoa(item.BasketSize),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreProposalViews(items []*ShipFromStoreProposal) []*ShipFromStoreProposalView {
	views := []*ShipFromStoreProposalView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreProposalView(item))
	}
	return views
}

func SumShipFromStoreProposalView(view *ShipFromStoreProposalView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedBasketSize), nil
}

// ShipFromStoreProposalReport totals of ship from store proposals by name.
type ShipFromStoreProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreProposalReport) Render() string {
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

func BuildShipFromStoreProposalReport(title string, items []*ShipFromStoreProposal, clockValue clock.Clock) *ShipFromStoreProposalReport {
	groups := collections.GroupBy(items, func(entry *ShipFromStoreProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShipFromStoreProposal) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ShipFromStoreProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ShipFromStoreProposalCoordinator moves ship from store proposals through their life cycle and keeps a
// journal of what it did.
type ShipFromStoreProposalCoordinator struct {
	Store     ShipFromStoreProposalStore
	Validator *ShipFromStoreProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStoreProposalEngine
}

func (s *ShipFromStoreProposalCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreProposalCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store proposal %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreProposalStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShipFromStoreProposalCoordinator) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store proposal %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreProposalStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShipFromStoreProposalCoordinator) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store proposal %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStoreProposalCoordinator) ReviewStale(cutoff int) int {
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

func NewShipFromStoreProposalCoordinator(store ShipFromStoreProposalStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShipFromStoreProposalCoordinator {
	return &ShipFromStoreProposalCoordinator{
		Store:     store,
		Validator: DefaultShipFromStoreProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStoreProposalEngine(flagsValue),
	}
}

func MergeShipFromStoreProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ShipFromStoreProposalBudgetFit counts how many amounts fit in a budget of 3359.0, in order.
func ShipFromStoreProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3359.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeShipFromStoreProposal runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreProposal() int {
	policy := retry.DefaultPolicy("ship-from-store-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyShipFromStoreProposal names the band a ship from store proposal score falls in.
func ClassifyShipFromStoreProposal(score float64) string {
	if score < 60.0 {
		return "ok"
	}
	if score < 77.5 {
		return "critical"
	}
	if score < 86.0 {
		return "watch"
	}
	return "elevated"
}
