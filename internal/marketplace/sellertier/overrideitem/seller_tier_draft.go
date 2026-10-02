package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierDraftStatus where a seller tier draft is in its life cycle.
type SellerTierDraftStatus string

const (
	SellerTierDraftStatusIdle     SellerTierDraftStatus = "idle"
	SellerTierDraftStatusWarming  SellerTierDraftStatus = "warming"
	SellerTierDraftStatusReady    SellerTierDraftStatus = "ready"
	SellerTierDraftStatusDraining SellerTierDraftStatus = "draining"
	SellerTierDraftStatusStopped  SellerTierDraftStatus = "stopped"
)

// SellerTierDraft is a seller tier draft. Its code is unique within a tenant.
type SellerTierDraft struct {
	Code            string
	Title           string
	Amount          float64
	Brand           string
	Discount        float64
	Country         string
	ListPrice       float64
	VendorID        string
	Rate            float64
	DurationMinutes int
	Reviewer        string
	Status          SellerTierDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierDraft) IsTerminal() bool {
	switch s.Status {
	case SellerTierDraftStatusStopped:
		return true
	}
	return false
}

func (s *SellerTierDraft) CanMoveTo(next SellerTierDraftStatus) bool {
	switch s.Status {
	case SellerTierDraftStatusIdle:
		switch next {
		case SellerTierDraftStatusWarming, SellerTierDraftStatusDraining:
			return true
		}
		return false
	case SellerTierDraftStatusWarming:
		return next == SellerTierDraftStatusReady || next == SellerTierDraftStatusStopped
	case SellerTierDraftStatusReady:
		switch next {
		case SellerTierDraftStatusDraining, SellerTierDraftStatusStopped:
			return true
		}
		return false
	case SellerTierDraftStatusDraining:
		return next == SellerTierDraftStatusStopped
	}
	return false
}

func (s *SellerTierDraft) MoveTo(next SellerTierDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierDraft) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SellerTierDraft) ProjectedVolume() float64 {
	return math.Round((s.Amount+float64(s.DurationMinutes))*100) / 100
}

func (s *SellerTierDraft) Copy() *SellerTierDraft {
	return &SellerTierDraft{
		Code:            s.Code,
		Title:           s.Title,
		Amount:          s.Amount,
		Brand:           s.Brand,
		Discount:        s.Discount,
		Country:         s.Country,
		ListPrice:       s.ListPrice,
		VendorID:        s.VendorID,
		Rate:            s.Rate,
		DurationMinutes: s.DurationMinutes,
		Reviewer:        s.Reviewer,
		Status:          s.Status,
	}
}

func (s *SellerTierDraft) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSellerTierDraft starts a seller tier draft in status idle.
func NewSellerTierDraft(code string, title string) *SellerTierDraft {
	return &SellerTierDraft{
		Code:            code,
		Title:           title,
		Amount:          0.0,
		Brand:           "",
		Discount:        0.0,
		Country:         "",
		ListPrice:       0.0,
		VendorID:        "",
		Rate:            0.0,
		DurationMinutes: 0,
		Reviewer:        "",
		Status:          SellerTierDraftStatusIdle,
	}
}

// SellerTierDraftRule is a rule a seller tier draft must pass. Check returns its problems, or none.
type SellerTierDraftRule interface {
	Check(item *SellerTierDraft) []string
}

type SellerTierDraftAmountRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierDraftRule = (*SellerTierDraftAmountRangeRule)(nil)

func (s *SellerTierDraftAmountRangeRule) Check(item *SellerTierDraft) []string {
	value := item.Amount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierDraftAllowedCodeRule struct {
	Allowed []string
}

var _ SellerTierDraftRule = (*SellerTierDraftAllowedCodeRule)(nil)

func (s *SellerTierDraftAllowedCodeRule) Check(item *SellerTierDraft) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type SellerTierDraftListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierDraftRule = (*SellerTierDraftListPriceRangeRule)(nil)

func (s *SellerTierDraftListPriceRangeRule) Check(item *SellerTierDraft) []string {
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

type SellerTierDraftRequiredTitleRule struct {
	Message string
}

var _ SellerTierDraftRule = (*SellerTierDraftRequiredTitleRule)(nil)

func (s *SellerTierDraftRequiredTitleRule) Check(item *SellerTierDraft) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SellerTierDraftValidator runs every rule of a seller tier draft.
type SellerTierDraftValidator struct {
	Rules []SellerTierDraftRule
}

func (s *SellerTierDraftValidator) Validate(item *SellerTierDraft) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierDraftValidator) RequireValid(item *SellerTierDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierDraftValidator) ValidateAll(items []*SellerTierDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierDraftValidator() *SellerTierDraftValidator {
	return &SellerTierDraftValidator{
		Rules: []SellerTierDraftRule{
			&SellerTierDraftAmountRangeRule{Min: 7.7, Max: 2582.7},
			&SellerTierDraftAllowedCodeRule{Allowed: []string{"fallback", "pending", "strict"}},
			&SellerTierDraftListPriceRangeRule{Min: 5.0, Max: 1174.8},
			&SellerTierDraftRequiredTitleRule{Message: "seller tier draft needs a value"},
		},
	}
}

// SellerTierDraftStore keeps seller tier drafts by code.
type SellerTierDraftStore interface {
	Find(code string) (*SellerTierDraft, bool)
	Save(item *SellerTierDraft)
	Remove(code string) bool
	List() []*SellerTierDraft
}

// MemorySellerTierDraftStore keeps records in memory, in the order they were first saved.
type MemorySellerTierDraftStore struct {
	Items map[string]*SellerTierDraft
	Order []string
}

var _ SellerTierDraftStore = (*MemorySellerTierDraftStore)(nil)

func (m *MemorySellerTierDraftStore) Find(code string) (*SellerTierDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierDraftStore) Save(item *SellerTierDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierDraftStore) Remove(code string) bool {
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

func (m *MemorySellerTierDraftStore) List() []*SellerTierDraft {
	out := []*SellerTierDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierDraftStore() SellerTierDraftStore {
	return &MemorySellerTierDraftStore{Items: map[string]*SellerTierDraft{}, Order: []string{}}
}

// CachedSellerTierDraftStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierDraftStore struct {
	Inner  SellerTierDraftStore
	Cache  *cache.TTLCache[*SellerTierDraft]
	Hits   int
	Misses int
}

var _ SellerTierDraftStore = (*CachedSellerTierDraftStore)(nil)

func (c *CachedSellerTierDraftStore) Find(code string) (*SellerTierDraft, bool) {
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

func (c *CachedSellerTierDraftStore) Save(item *SellerTierDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierDraftStore) List() []*SellerTierDraft {
	return c.Inner.List()
}

func NewCachedSellerTierDraftStore(inner SellerTierDraftStore, ttl int, clockValue clock.Clock) SellerTierDraftStore {
	return &CachedSellerTierDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierDraftQuery selects seller tier drafts. Empty fields match all.
type SellerTierDraftQuery struct {
	Country      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *SellerTierDraftQuery) Matches(item *SellerTierDraft) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierDraftQuery) Apply(items []*SellerTierDraft) []*SellerTierDraft {
	matched := collections.Filter(items, func(candidate *SellerTierDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierDrafts(store SellerTierDraftStore, query *SellerTierDraftQuery) []*SellerTierDraft {
	return query.Apply(store.List())
}

// SellerTierDraftAdjuster is one step of the seller tier draft calculation.
type SellerTierDraftAdjuster interface {
	Describe() string
	Adjust(item *SellerTierDraft, value float64) float64
}

type SellerTierDraftRateOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierDraftAdjuster = (*SellerTierDraftRateOffsetAdjuster)(nil)

func (s *SellerTierDraftRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", s.Weight)
}

func (s *SellerTierDraftRateOffsetAdjuster) Adjust(item *SellerTierDraft, value float64) float64 {
	return value + item.Rate*s.Weight
}

type TieredSellerTierDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierDraftAdjuster = (*TieredSellerTierDraftAdjuster)(nil)

func (tstda *TieredSellerTierDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstda.Bounds))
}

func (tstda *TieredSellerTierDraftAdjuster) Adjust(item *SellerTierDraft, value float64) float64 {
	for index := range len(tstda.Bounds) {
		if value <= tstda.Bounds[index] && index < len(tstda.Rates) {
			return value * tstda.Rates[index]
		}
	}
	return value
}

type RoundingSellerTierDraftAdjuster struct {
	Step float64
}

var _ SellerTierDraftAdjuster = (*RoundingSellerTierDraftAdjuster)(nil)

func (r *RoundingSellerTierDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierDraftAdjuster) Adjust(item *SellerTierDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapSellerTierDraftAdjuster struct {
	Cap float64
}

var _ SellerTierDraftAdjuster = (*CapSellerTierDraftAdjuster)(nil)

func (c *CapSellerTierDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierDraftAdjuster) Adjust(item *SellerTierDraft, value float64) float64 {
	return min(value, c.Cap)
}

type CountrySellerTierDraftAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierDraftAdjuster = (*CountrySellerTierDraftAdjuster)(nil)

func (c *CountrySellerTierDraftAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySellerTierDraftAdjuster) Adjust(item *SellerTierDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SellerTierDraftEngine runs the seller tier draft steps in order and keeps a trace of each.
type SellerTierDraftEngine struct {
	Steps   []SellerTierDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierDraftEngine) Run(item *SellerTierDraft) float64 {
	current := item.ProjectedVolume()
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

func (s *SellerTierDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierDraftEngine) EvaluateAll(items []*SellerTierDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSellerTierDraftEngine() *SellerTierDraftEngine {
	return &SellerTierDraftEngine{
		Steps: []SellerTierDraftAdjuster{
			&SellerTierDraftRateOffsetAdjuster{Weight: 0.84},
			&TieredSellerTierDraftAdjuster{
				Bounds: []float64{1699.0, 5505.0, 7665.0},
				Rates:  []float64{0.99, 1.19, 0.85},
			},
			&RoundingSellerTierDraftAdjuster{Step: 0.5},
			&CapSellerTierDraftAdjuster{Cap: 45882.0},
			&CountrySellerTierDraftAdjuster{
				Factors: map[string]float64{"north": 0.9, "online": 0.91, "south": 0.71},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 53526.4,
	}
}

// SellerTierDraftReport totals of seller tier drafts by country.
type SellerTierDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierDraftReport) Render() string {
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

func BuildSellerTierDraftReport(title string, items []*SellerTierDraft, clockValue clock.Clock) *SellerTierDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &SellerTierDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// SellerTierDraftDesk moves seller tier drafts through their life cycle and keeps a journal of what it did.
type SellerTierDraftDesk struct {
	Store     SellerTierDraftStore
	Validator *SellerTierDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierDraftEngine
}

func (s *SellerTierDraftDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierDraftDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier draft %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierDraftStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *SellerTierDraftDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier draft %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierDraftStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *SellerTierDraftDesk) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier draft %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierDraftDesk) Sweep(cutoff int) int {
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

func NewSellerTierDraftDesk(store SellerTierDraftStore, clockValue clock.Clock) *SellerTierDraftDesk {
	return &SellerTierDraftDesk{
		Store:     store,
		Validator: DefaultSellerTierDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierDraftEngine(),
	}
}

func SellerTierDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// SellerTierDraftBudgetFit counts how many amounts fit in a budget of 51031.0, in order.
func SellerTierDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51031.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeSellerTierDraft runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierDraft() int {
	policy := retry.DefaultPolicy("seller-tier-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
