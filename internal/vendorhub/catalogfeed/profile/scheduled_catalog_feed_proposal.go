package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledCatalogFeedProposalStatus where a scheduled catalog feed proposal is in its life cycle.
type ScheduledCatalogFeedProposalStatus string

const (
	ScheduledCatalogFeedProposalStatusRequested ScheduledCatalogFeedProposalStatus = "requested"
	ScheduledCatalogFeedProposalStatusGranted   ScheduledCatalogFeedProposalStatus = "granted"
	ScheduledCatalogFeedProposalStatusRevoked   ScheduledCatalogFeedProposalStatus = "revoked"
	ScheduledCatalogFeedProposalStatusExpired   ScheduledCatalogFeedProposalStatus = "expired"
)

// ScheduledCatalogFeedProposal is a scheduled catalog feed proposal as the catalog feed team keeps it.
type ScheduledCatalogFeedProposal struct {
	Code     string
	Name     string
	Currency string
	Quantity int
	SKU      string
	Status   ScheduledCatalogFeedProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCatalogFeedProposal) IsTerminal() bool {
	switch s.Status {
	case ScheduledCatalogFeedProposalStatusExpired:
		return true
	}
	return false
}

func (s *ScheduledCatalogFeedProposal) CanMoveTo(next ScheduledCatalogFeedProposalStatus) bool {
	switch s.Status {
	case ScheduledCatalogFeedProposalStatusRequested:
		return next == ScheduledCatalogFeedProposalStatusRevoked
	case ScheduledCatalogFeedProposalStatusGranted:
		return next == ScheduledCatalogFeedProposalStatusRevoked || next == ScheduledCatalogFeedProposalStatusExpired
	case ScheduledCatalogFeedProposalStatusRevoked:
		return next == ScheduledCatalogFeedProposalStatusExpired
	}
	return false
}

func (s *ScheduledCatalogFeedProposal) MoveTo(next ScheduledCatalogFeedProposalStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled catalog feed proposal %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledCatalogFeedProposal) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ScheduledCatalogFeedProposal) MeasuredValue() float64 {
	return float64(s.Quantity)
}

func (s *ScheduledCatalogFeedProposal) Copy() *ScheduledCatalogFeedProposal {
	return &ScheduledCatalogFeedProposal{
		Code:     s.Code,
		Name:     s.Name,
		Currency: s.Currency,
		Quantity: s.Quantity,
		SKU:      s.SKU,
		Status:   s.Status,
	}
}

func (s *ScheduledCatalogFeedProposal) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewScheduledCatalogFeedProposal starts a scheduled catalog feed proposal in status requested.
func NewScheduledCatalogFeedProposal(code string, name string) *ScheduledCatalogFeedProposal {
	return &ScheduledCatalogFeedProposal{
		Code:     code,
		Name:     name,
		Currency: "",
		Quantity: 0,
		SKU:      "",
		Status:   ScheduledCatalogFeedProposalStatusRequested,
	}
}

// ScheduledCatalogFeedProposalRule is a rule a scheduled catalog feed proposal must pass. Check returns its
// problems, or none.
type ScheduledCatalogFeedProposalRule interface {
	Check(item *ScheduledCatalogFeedProposal) []string
}

type ScheduledCatalogFeedProposalNameLengthRule struct {
	MaxLength int
}

var _ ScheduledCatalogFeedProposalRule = (*ScheduledCatalogFeedProposalNameLengthRule)(nil)

func (s *ScheduledCatalogFeedProposalNameLengthRule) Check(item *ScheduledCatalogFeedProposal) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCatalogFeedProposalSKULengthRule struct {
	MaxLength int
}

var _ ScheduledCatalogFeedProposalRule = (*ScheduledCatalogFeedProposalSKULengthRule)(nil)

func (s *ScheduledCatalogFeedProposalSKULengthRule) Check(item *ScheduledCatalogFeedProposal) []string {
	size := len(item.SKU)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCatalogFeedProposalRequiredCurrencyRule struct {
	Message string
}

var _ ScheduledCatalogFeedProposalRule = (*ScheduledCatalogFeedProposalRequiredCurrencyRule)(nil)

func (s *ScheduledCatalogFeedProposalRequiredCurrencyRule) Check(item *ScheduledCatalogFeedProposal) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCatalogFeedProposalRequiredSKURule struct {
	Message string
}

var _ ScheduledCatalogFeedProposalRule = (*ScheduledCatalogFeedProposalRequiredSKURule)(nil)

func (s *ScheduledCatalogFeedProposalRequiredSKURule) Check(item *ScheduledCatalogFeedProposal) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledCatalogFeedProposalValidator runs every rule of a scheduled catalog feed proposal.
type ScheduledCatalogFeedProposalValidator struct {
	Rules []ScheduledCatalogFeedProposalRule
}

func (s *ScheduledCatalogFeedProposalValidator) Validate(item *ScheduledCatalogFeedProposal) []string {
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

func (s *ScheduledCatalogFeedProposalValidator) RequireValid(item *ScheduledCatalogFeedProposal) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledCatalogFeedProposalValidator) ValidateAll(items []*ScheduledCatalogFeedProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledCatalogFeedProposalValidator() *ScheduledCatalogFeedProposalValidator {
	return &ScheduledCatalogFeedProposalValidator{
		Rules: []ScheduledCatalogFeedProposalRule{
			&ScheduledCatalogFeedProposalNameLengthRule{MaxLength: 64},
			&ScheduledCatalogFeedProposalSKULengthRule{MaxLength: 80},
			&ScheduledCatalogFeedProposalRequiredCurrencyRule{
				Message: "scheduled catalog feed proposal needs a value",
			},
			&ScheduledCatalogFeedProposalRequiredSKURule{
				Message: "scheduled catalog feed proposal needs an entry",
			},
		},
	}
}

// ScheduledCatalogFeedProposalStore keeps scheduled catalog feed proposals by code.
type ScheduledCatalogFeedProposalStore interface {
	Find(code string) (*ScheduledCatalogFeedProposal, bool)
	Save(item *ScheduledCatalogFeedProposal)
	Remove(code string) bool
	List() []*ScheduledCatalogFeedProposal
}

// MemoryScheduledCatalogFeedProposalStore keeps records in memory, in the order they were first saved.
type MemoryScheduledCatalogFeedProposalStore struct {
	Items map[string]*ScheduledCatalogFeedProposal
	Order []string
}

var _ ScheduledCatalogFeedProposalStore = (*MemoryScheduledCatalogFeedProposalStore)(nil)

func (m *MemoryScheduledCatalogFeedProposalStore) Find(code string) (*ScheduledCatalogFeedProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledCatalogFeedProposalStore) Save(item *ScheduledCatalogFeedProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledCatalogFeedProposalStore) Remove(code string) bool {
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

func (m *MemoryScheduledCatalogFeedProposalStore) List() []*ScheduledCatalogFeedProposal {
	out := []*ScheduledCatalogFeedProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledCatalogFeedProposalStore() ScheduledCatalogFeedProposalStore {
	return &MemoryScheduledCatalogFeedProposalStore{
		Items: map[string]*ScheduledCatalogFeedProposal{},
		Order: []string{},
	}
}

// CachedScheduledCatalogFeedProposalStore serves reads from a short-lived cache in front of another store.
type CachedScheduledCatalogFeedProposalStore struct {
	Inner  ScheduledCatalogFeedProposalStore
	Cache  *cache.TTLCache[*ScheduledCatalogFeedProposal]
	Hits   int
	Misses int
}

var _ ScheduledCatalogFeedProposalStore = (*CachedScheduledCatalogFeedProposalStore)(nil)

func (c *CachedScheduledCatalogFeedProposalStore) Find(code string) (*ScheduledCatalogFeedProposal, bool) {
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

func (c *CachedScheduledCatalogFeedProposalStore) Save(item *ScheduledCatalogFeedProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledCatalogFeedProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledCatalogFeedProposalStore) List() []*ScheduledCatalogFeedProposal {
	return c.Inner.List()
}

func NewCachedScheduledCatalogFeedProposalStore(inner ScheduledCatalogFeedProposalStore, ttl int, clockValue clock.Clock) ScheduledCatalogFeedProposalStore {
	return &CachedScheduledCatalogFeedProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledCatalogFeedProposal](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledCatalogFeedProposalQuery selects scheduled catalog feed proposals. Empty fields match all.
type ScheduledCatalogFeedProposalQuery struct {
	Name        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (s *ScheduledCatalogFeedProposalQuery) Matches(item *ScheduledCatalogFeedProposal) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Quantity < s.MinQuantity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledCatalogFeedProposalQuery) Apply(items []*ScheduledCatalogFeedProposal) []*ScheduledCatalogFeedProposal {
	matched := collections.Filter(items, func(candidate *ScheduledCatalogFeedProposal) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledCatalogFeedProposals(store ScheduledCatalogFeedProposalStore, query *ScheduledCatalogFeedProposalQuery) []*ScheduledCatalogFeedProposal {
	return query.Apply(store.List())
}

// ScheduledCatalogFeedProposalModifier is one step of the scheduled catalog feed proposal calculation.
type ScheduledCatalogFeedProposalModifier interface {
	Describe() string
	Adjust(item *ScheduledCatalogFeedProposal, value float64) float64
}

type FlaggedScheduledCatalogFeedProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledCatalogFeedProposalModifier = (*FlaggedScheduledCatalogFeedProposalAdjuster)(nil)

func (f *FlaggedScheduledCatalogFeedProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledCatalogFeedProposalAdjuster) Adjust(item *ScheduledCatalogFeedProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameScheduledCatalogFeedProposalAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledCatalogFeedProposalModifier = (*NameScheduledCatalogFeedProposalAdjuster)(nil)

func (n *NameScheduledCatalogFeedProposalAdjuster) Describe() string {
	return "by name"
}

func (n *NameScheduledCatalogFeedProposalAdjuster) Adjust(item *ScheduledCatalogFeedProposal, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredScheduledCatalogFeedProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledCatalogFeedProposalModifier = (*TieredScheduledCatalogFeedProposalAdjuster)(nil)

func (tscfpa *TieredScheduledCatalogFeedProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tscfpa.Bounds))
}

func (tscfpa *TieredScheduledCatalogFeedProposalAdjuster) Adjust(item *ScheduledCatalogFeedProposal, value float64) float64 {
	for index := range len(tscfpa.Bounds) {
		if value <= tscfpa.Bounds[index] && index < len(tscfpa.Rates) {
			return value * tscfpa.Rates[index]
		}
	}
	return value
}

// ScheduledCatalogFeedProposalEngine runs the scheduled catalog feed proposal steps in order and keeps a
// trace of each.
type ScheduledCatalogFeedProposalEngine struct {
	Steps   []ScheduledCatalogFeedProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledCatalogFeedProposalEngine) Run(item *ScheduledCatalogFeedProposal) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledCatalogFeedProposalEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledCatalogFeedProposalEngine) EvaluateAll(items []*ScheduledCatalogFeedProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledCatalogFeedProposalEngine(flagsValue *flags.Registry) *ScheduledCatalogFeedProposalEngine {
	return &ScheduledCatalogFeedProposalEngine{
		Steps: []ScheduledCatalogFeedProposalModifier{
			&FlaggedScheduledCatalogFeedProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-catalog-feed-proposal-primary",
				Percent: 7.4,
			},
			&NameScheduledCatalogFeedProposalAdjuster{
				Factors: map[string]float64{"online": 1.3, "retail": 0.82},
			},
			&TieredScheduledCatalogFeedProposalAdjuster{
				Bounds: []float64{452.0, 664.0, 5290.0, 7149.0},
				Rates:  []float64{0.98, 0.85, 0.81, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 99091.1,
	}
}

// ScheduledCatalogFeedProposalBudgetFit counts how many amounts fit in a budget of 49777.0, in order.
func ScheduledCatalogFeedProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49777.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyScheduledCatalogFeedProposal names the band a scheduled catalog feed proposal score falls in.
func ClassifyScheduledCatalogFeedProposal(score float64) string {
	if score < 30.0 {
		return "critical"
	}
	if score < 43.3 {
		return "ok"
	}
	if score < 84.8 {
		return "elevated"
	}
	return "low"
}
