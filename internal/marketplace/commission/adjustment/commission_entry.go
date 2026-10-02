package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionEntryStatus where a commission entry is in its life cycle.
type CommissionEntryStatus string

const (
	CommissionEntryStatusRequested CommissionEntryStatus = "requested"
	CommissionEntryStatusGranted   CommissionEntryStatus = "granted"
	CommissionEntryStatusRevoked   CommissionEntryStatus = "revoked"
	CommissionEntryStatusExpired   CommissionEntryStatus = "expired"
)

// CommissionEntry is a commission entry. Its code is unique within a tenant.
type CommissionEntry struct {
	Code         string
	Name         string
	Summary      string
	LeadTimeDays int
	FloorValue   float64
	Title        string
	Visible      bool
	Status       CommissionEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionEntry) IsTerminal() bool {
	switch c.Status {
	case CommissionEntryStatusExpired:
		return true
	}
	return false
}

func (c *CommissionEntry) CanMoveTo(next CommissionEntryStatus) bool {
	switch c.Status {
	case CommissionEntryStatusRequested:
		return next == CommissionEntryStatusGranted || next == CommissionEntryStatusExpired
	case CommissionEntryStatusGranted:
		switch next {
		case CommissionEntryStatusRevoked, CommissionEntryStatusExpired:
			return true
		}
		return false
	case CommissionEntryStatusRevoked:
		return next == CommissionEntryStatusExpired
	}
	return false
}

func (c *CommissionEntry) MoveTo(next CommissionEntryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission entry %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionEntry) Label() string {
	return fmt.Sprintf("%v %v", "commission entry", c.Code)
}

func (c *CommissionEntry) ProjectedLoad() float64 {
	return math.Round(float64(c.LeadTimeDays)*c.FloorValue*100) / 100
}

func (c *CommissionEntry) Copy() *CommissionEntry {
	return &CommissionEntry{
		Code:         c.Code,
		Name:         c.Name,
		Summary:      c.Summary,
		LeadTimeDays: c.LeadTimeDays,
		FloorValue:   c.FloorValue,
		Title:        c.Title,
		Visible:      c.Visible,
		Status:       c.Status,
	}
}

func (c *CommissionEntry) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionEntry starts a commission entry in status requested.
func NewCommissionEntry(code string, name string) *CommissionEntry {
	return &CommissionEntry{
		Code:         code,
		Name:         name,
		Summary:      "",
		LeadTimeDays: 0,
		FloorValue:   0.0,
		Title:        "",
		Visible:      false,
		Status:       CommissionEntryStatusRequested,
	}
}

// CommissionEntryRule is a rule a commission entry must pass. Check returns its problems, or none.
type CommissionEntryRule interface {
	Check(item *CommissionEntry) []string
}

type CommissionEntryRequiredSummaryRule struct {
	Message string
}

var _ CommissionEntryRule = (*CommissionEntryRequiredSummaryRule)(nil)

func (c *CommissionEntryRequiredSummaryRule) Check(item *CommissionEntry) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionEntrySummaryLengthRule struct {
	MaxLength int
}

var _ CommissionEntryRule = (*CommissionEntrySummaryLengthRule)(nil)

func (c *CommissionEntrySummaryLengthRule) Check(item *CommissionEntry) []string {
	size := len(item.Summary)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionEntryRequiredTitleRule struct {
	Message string
}

var _ CommissionEntryRule = (*CommissionEntryRequiredTitleRule)(nil)

func (c *CommissionEntryRequiredTitleRule) Check(item *CommissionEntry) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionEntryTitleLengthRule struct {
	MaxLength int
}

var _ CommissionEntryRule = (*CommissionEntryTitleLengthRule)(nil)

func (c *CommissionEntryTitleLengthRule) Check(item *CommissionEntry) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionEntryFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionEntryRule = (*CommissionEntryFloorValueRangeRule)(nil)

func (c *CommissionEntryFloorValueRangeRule) Check(item *CommissionEntry) []string {
	value := item.FloorValue
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionEntryNameLengthRule struct {
	MaxLength int
}

var _ CommissionEntryRule = (*CommissionEntryNameLengthRule)(nil)

func (c *CommissionEntryNameLengthRule) Check(item *CommissionEntry) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionEntryValidator runs every rule of a commission entry.
type CommissionEntryValidator struct {
	Rules []CommissionEntryRule
}

func (c *CommissionEntryValidator) Validate(item *CommissionEntry) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionEntryValidator) RequireValid(item *CommissionEntry) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionEntryValidator) ValidateAll(items []*CommissionEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionEntryValidator() *CommissionEntryValidator {
	return &CommissionEntryValidator{
		Rules: []CommissionEntryRule{
			&CommissionEntryRequiredSummaryRule{Message: "commission entry needs this field"},
			&CommissionEntrySummaryLengthRule{MaxLength: 64},
			&CommissionEntryRequiredTitleRule{Message: "commission entry needs an entry"},
			&CommissionEntryTitleLengthRule{MaxLength: 64},
			&CommissionEntryFloorValueRangeRule{Min: 7.2, Max: 4500.1},
			&CommissionEntryNameLengthRule{MaxLength: 1000},
		},
	}
}

// CommissionEntryStore keeps commission entries by code.
type CommissionEntryStore interface {
	Find(code string) (*CommissionEntry, bool)
	Save(item *CommissionEntry)
	Remove(code string) bool
	List() []*CommissionEntry
}

// MemoryCommissionEntryStore keeps records in memory, in the order they were first saved.
type MemoryCommissionEntryStore struct {
	Items map[string]*CommissionEntry
	Order []string
}

var _ CommissionEntryStore = (*MemoryCommissionEntryStore)(nil)

func (m *MemoryCommissionEntryStore) Find(code string) (*CommissionEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionEntryStore) Save(item *CommissionEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionEntryStore) Remove(code string) bool {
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

func (m *MemoryCommissionEntryStore) List() []*CommissionEntry {
	out := []*CommissionEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionEntryStore() CommissionEntryStore {
	return &MemoryCommissionEntryStore{Items: map[string]*CommissionEntry{}, Order: []string{}}
}

// CachedCommissionEntryStore serves reads from a short-lived cache in front of another store.
type CachedCommissionEntryStore struct {
	Inner  CommissionEntryStore
	Cache  *cache.TTLCache[*CommissionEntry]
	Hits   int
	Misses int
}

var _ CommissionEntryStore = (*CachedCommissionEntryStore)(nil)

func (c *CachedCommissionEntryStore) Find(code string) (*CommissionEntry, bool) {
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

func (c *CachedCommissionEntryStore) Save(item *CommissionEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionEntryStore) List() []*CommissionEntry {
	return c.Inner.List()
}

func NewCachedCommissionEntryStore(inner CommissionEntryStore, ttl int, clockValue clock.Clock) CommissionEntryStore {
	return &CachedCommissionEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionEntry](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionEntryQuery selects commission entries. Empty fields match all.
type CommissionEntryQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *CommissionEntryQuery) Matches(item *CommissionEntry) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionEntryQuery) Apply(items []*CommissionEntry) []*CommissionEntry {
	matched := collections.Filter(items, func(candidate *CommissionEntry) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionEntries(store CommissionEntryStore, query *CommissionEntryQuery) []*CommissionEntry {
	return query.Apply(store.List())
}

// CommissionEntryModifier is one step of the commission entry calculation.
type CommissionEntryModifier interface {
	Describe() string
	Adjust(item *CommissionEntry, value float64) float64
}

type PercentCommissionEntryAdjuster struct {
	Percent float64
}

var _ CommissionEntryModifier = (*PercentCommissionEntryAdjuster)(nil)

func (p *PercentCommissionEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionEntryAdjuster) Adjust(item *CommissionEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumCommissionEntryAdjuster struct {
	Minimum float64
}

var _ CommissionEntryModifier = (*MinimumCommissionEntryAdjuster)(nil)

func (m *MinimumCommissionEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionEntryAdjuster) Adjust(item *CommissionEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredCommissionEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionEntryModifier = (*TieredCommissionEntryAdjuster)(nil)

func (tcea *TieredCommissionEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcea.Bounds))
}

func (tcea *TieredCommissionEntryAdjuster) Adjust(item *CommissionEntry, value float64) float64 {
	for index := range len(tcea.Bounds) {
		if value <= tcea.Bounds[index] && index < len(tcea.Rates) {
			return value * tcea.Rates[index]
		}
	}
	return value
}

type CapCommissionEntryAdjuster struct {
	Cap float64
}

var _ CommissionEntryModifier = (*CapCommissionEntryAdjuster)(nil)

func (c *CapCommissionEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionEntryAdjuster) Adjust(item *CommissionEntry, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCommissionEntryAdjuster struct {
	Step float64
}

var _ CommissionEntryModifier = (*RoundingCommissionEntryAdjuster)(nil)

func (r *RoundingCommissionEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCommissionEntryAdjuster) Adjust(item *CommissionEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CommissionEntryEngine runs the commission entry steps in order and keeps a trace of each.
type CommissionEntryEngine struct {
	Steps   []CommissionEntryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionEntryEngine) Price(item *CommissionEntry) float64 {
	current := item.ProjectedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionEntryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionEntryEngine) EvaluateAll(items []*CommissionEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCommissionEntryEngine() *CommissionEntryEngine {
	return &CommissionEntryEngine{
		Steps: []CommissionEntryModifier{
			&PercentCommissionEntryAdjuster{Percent: 6.4},
			&MinimumCommissionEntryAdjuster{Minimum: 41.5},
			&TieredCommissionEntryAdjuster{
				Bounds: []float64{1952.0, 2698.0, 8223.0},
				Rates:  []float64{0.98, 1.16, 0.82},
			},
			&CapCommissionEntryAdjuster{Cap: 23714.0},
			&RoundingCommissionEntryAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 34272.1,
	}
}

// CommissionEntryBudgetFit counts how many amounts fit in a budget of 30838.0, in order.
func CommissionEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30838.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCommissionEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CommissionEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
