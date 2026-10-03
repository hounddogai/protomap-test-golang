package draft

import (
	"fmt"
	"maps"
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

// ChurnProfileStatus where a churn profile is in its life cycle.
type ChurnProfileStatus string

const (
	ChurnProfileStatusProposed  ChurnProfileStatus = "proposed"
	ChurnProfileStatusApproved  ChurnProfileStatus = "approved"
	ChurnProfileStatusRejected  ChurnProfileStatus = "rejected"
	ChurnProfileStatusWithdrawn ChurnProfileStatus = "withdrawn"
)

// ChurnProfile is a churn profile as the churn team keeps it.
type ChurnProfile struct {
	Code        string
	Name        string
	FloorValue  float64
	OwnerID     string
	ExternalRef string
	Status      ChurnProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnProfile) IsTerminal() bool {
	switch c.Status {
	case ChurnProfileStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChurnProfile) CanMoveTo(next ChurnProfileStatus) bool {
	switch c.Status {
	case ChurnProfileStatusProposed:
		return next == ChurnProfileStatusRejected
	case ChurnProfileStatusApproved:
		return next == ChurnProfileStatusRejected || next == ChurnProfileStatusWithdrawn
	case ChurnProfileStatusRejected:
		return next == ChurnProfileStatusWithdrawn
	}
	return false
}

func (c *ChurnProfile) MoveTo(next ChurnProfileStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn profile %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnProfile) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *ChurnProfile) MeasuredValue() float64 {
	return c.FloorValue
}

func (c *ChurnProfile) Copy() *ChurnProfile {
	return &ChurnProfile{
		Code:        c.Code,
		Name:        c.Name,
		FloorValue:  c.FloorValue,
		OwnerID:     c.OwnerID,
		ExternalRef: c.ExternalRef,
		Status:      c.Status,
	}
}

func (c *ChurnProfile) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewChurnProfile starts a churn profile in status proposed.
func NewChurnProfile(code string, name string) *ChurnProfile {
	return &ChurnProfile{
		Code:        code,
		Name:        name,
		FloorValue:  0.0,
		OwnerID:     "",
		ExternalRef: "",
		Status:      ChurnProfileStatusProposed,
	}
}

// ChurnProfileRule is a rule a churn profile must pass. Check returns its problems, or none.
type ChurnProfileRule interface {
	Check(item *ChurnProfile) []string
}

type ChurnProfileCodeLengthRule struct {
	MaxLength int
}

var _ ChurnProfileRule = (*ChurnProfileCodeLengthRule)(nil)

func (c *ChurnProfileCodeLengthRule) Check(item *ChurnProfile) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnProfileRequiredCodeRule struct {
	Message string
}

var _ ChurnProfileRule = (*ChurnProfileRequiredCodeRule)(nil)

func (c *ChurnProfileRequiredCodeRule) Check(item *ChurnProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnProfileRequiredNameRule struct {
	Message string
}

var _ ChurnProfileRule = (*ChurnProfileRequiredNameRule)(nil)

func (c *ChurnProfileRequiredNameRule) Check(item *ChurnProfile) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnProfileExternalRefLengthRule struct {
	MaxLength int
}

var _ ChurnProfileRule = (*ChurnProfileExternalRefLengthRule)(nil)

func (c *ChurnProfileExternalRefLengthRule) Check(item *ChurnProfile) []string {
	size := len(item.ExternalRef)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnProfileRequiredOwnerIDRule struct {
	Message string
}

var _ ChurnProfileRule = (*ChurnProfileRequiredOwnerIDRule)(nil)

func (c *ChurnProfileRequiredOwnerIDRule) Check(item *ChurnProfile) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnProfileRequiredExternalRefRule struct {
	Message string
}

var _ ChurnProfileRule = (*ChurnProfileRequiredExternalRefRule)(nil)

func (c *ChurnProfileRequiredExternalRefRule) Check(item *ChurnProfile) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnProfileValidator runs every rule of a churn profile.
type ChurnProfileValidator struct {
	Rules []ChurnProfileRule
}

func (c *ChurnProfileValidator) Validate(item *ChurnProfile) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnProfileValidator) RequireValid(item *ChurnProfile) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnProfileValidator) ValidateAll(items []*ChurnProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnProfileValidator() *ChurnProfileValidator {
	return &ChurnProfileValidator{
		Rules: []ChurnProfileRule{
			&ChurnProfileCodeLengthRule{MaxLength: 1000},
			&ChurnProfileRequiredCodeRule{Message: "churn profile needs this field"},
			&ChurnProfileRequiredNameRule{Message: "churn profile needs an entry"},
			&ChurnProfileExternalRefLengthRule{MaxLength: 16},
			&ChurnProfileRequiredOwnerIDRule{Message: "churn profile needs an entry"},
			&ChurnProfileRequiredExternalRefRule{Message: "churn profile needs an entry"},
		},
	}
}

// ChurnProfileStore keeps churn profiles by code.
type ChurnProfileStore interface {
	Find(code string) (*ChurnProfile, bool)
	Save(item *ChurnProfile)
	Remove(code string) bool
	List() []*ChurnProfile
}

// MemoryChurnProfileStore keeps records in memory, in the order they were first saved.
type MemoryChurnProfileStore struct {
	Items map[string]*ChurnProfile
	Order []string
}

var _ ChurnProfileStore = (*MemoryChurnProfileStore)(nil)

func (m *MemoryChurnProfileStore) Find(code string) (*ChurnProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnProfileStore) Save(item *ChurnProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnProfileStore) Remove(code string) bool {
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

func (m *MemoryChurnProfileStore) List() []*ChurnProfile {
	out := []*ChurnProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnProfileStore() ChurnProfileStore {
	return &MemoryChurnProfileStore{Items: map[string]*ChurnProfile{}, Order: []string{}}
}

// CachedChurnProfileStore serves reads from a short-lived cache in front of another store.
type CachedChurnProfileStore struct {
	Inner  ChurnProfileStore
	Cache  *cache.TTLCache[*ChurnProfile]
	Hits   int
	Misses int
}

var _ ChurnProfileStore = (*CachedChurnProfileStore)(nil)

func (c *CachedChurnProfileStore) Find(code string) (*ChurnProfile, bool) {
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

func (c *CachedChurnProfileStore) Save(item *ChurnProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnProfileStore) List() []*ChurnProfile {
	return c.Inner.List()
}

func NewCachedChurnProfileStore(inner ChurnProfileStore, ttl int, clockValue clock.Clock) ChurnProfileStore {
	return &CachedChurnProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnProfileQuery selects churn profiles. Empty fields match all.
type ChurnProfileQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *ChurnProfileQuery) Matches(item *ChurnProfile) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnProfileQuery) Apply(items []*ChurnProfile) []*ChurnProfile {
	matched := collections.Filter(items, func(candidate *ChurnProfile) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnProfiles(store ChurnProfileStore, query *ChurnProfileQuery) []*ChurnProfile {
	return query.Apply(store.List())
}

// ChurnProfileModifier is one step of the churn profile calculation.
type ChurnProfileModifier interface {
	Describe() string
	Adjust(item *ChurnProfile, value float64) float64
}

type TieredChurnProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnProfileModifier = (*TieredChurnProfileAdjuster)(nil)

func (tcpa *TieredChurnProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredChurnProfileAdjuster) Adjust(item *ChurnProfile, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type NameChurnProfileAdjuster struct {
	Factors map[string]float64
}

var _ ChurnProfileModifier = (*NameChurnProfileAdjuster)(nil)

func (n *NameChurnProfileAdjuster) Describe() string {
	return "by name"
}

func (n *NameChurnProfileAdjuster) Adjust(item *ChurnProfile, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ChurnProfileFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ChurnProfileModifier = (*ChurnProfileFloorValueOffsetAdjuster)(nil)

func (c *ChurnProfileFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", c.Weight)
}

func (c *ChurnProfileFloorValueOffsetAdjuster) Adjust(item *ChurnProfile, value float64) float64 {
	return value + item.FloorValue*c.Weight
}

type MinimumChurnProfileAdjuster struct {
	Minimum float64
}

var _ ChurnProfileModifier = (*MinimumChurnProfileAdjuster)(nil)

func (m *MinimumChurnProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnProfileAdjuster) Adjust(item *ChurnProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingChurnProfileAdjuster struct {
	Step float64
}

var _ ChurnProfileModifier = (*RoundingChurnProfileAdjuster)(nil)

func (r *RoundingChurnProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnProfileAdjuster) Adjust(item *ChurnProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedChurnProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnProfileModifier = (*FlaggedChurnProfileAdjuster)(nil)

func (f *FlaggedChurnProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnProfileAdjuster) Adjust(item *ChurnProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ChurnProfileEngine runs the churn profile steps in order and keeps a trace of each.
type ChurnProfileEngine struct {
	Steps   []ChurnProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnProfileEngine) Price(item *ChurnProfile) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ChurnProfileEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnProfileEngine) EvaluateAll(items []*ChurnProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChurnProfileEngine(flagsValue *flags.Registry) *ChurnProfileEngine {
	return &ChurnProfileEngine{
		Steps: []ChurnProfileModifier{
			&TieredChurnProfileAdjuster{Bounds: []float64{780.0, 4654.0}, Rates: []float64{0.87, 0.82}},
			&NameChurnProfileAdjuster{Factors: map[string]float64{"south": 1.1}},
			&ChurnProfileFloorValueOffsetAdjuster{Weight: 1.08},
			&MinimumChurnProfileAdjuster{Minimum: 14.0},
			&RoundingChurnProfileAdjuster{Step: 0.25},
			&FlaggedChurnProfileAdjuster{Flags: flagsValue, Flag: "churn-profile-weighted", Percent: 4.9},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 79821.0,
	}
}

// ChurnProfileReport totals of churn profiles by name.
type ChurnProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnProfileReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChurnProfileReport(title string, items []*ChurnProfile, clockValue clock.Clock) *ChurnProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ChurnProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnProfileBudgetFit counts how many amounts fit in a budget of 54013.0, in order.
func ChurnProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54013.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyChurnProfile names the band a churn profile score falls in.
func ClassifyChurnProfile(score float64) string {
	if score < 7.9 {
		return "low"
	}
	if score < 71.1 {
		return "elevated"
	}
	if score < 90.4 {
		return "watch"
	}
	return "high"
}
