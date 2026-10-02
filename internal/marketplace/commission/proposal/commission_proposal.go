// Package proposal holds the commission proposal records of marketplace's commission work, and the rules,
// stores, and calculations around them.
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

// CommissionProposalStatus where a commission proposal is in its life cycle.
type CommissionProposalStatus string

const (
	CommissionProposalStatusCreated   CommissionProposalStatus = "created"
	CommissionProposalStatusValidated CommissionProposalStatus = "validated"
	CommissionProposalStatusPublished CommissionProposalStatus = "published"
	CommissionProposalStatusRetired   CommissionProposalStatus = "retired"
)

// CommissionProposal is one commission proposal, with what the planners need to act on it.
type CommissionProposal struct {
	Code            string
	Name            string
	Pinned          bool
	DiscountRate    float64
	DurationMinutes int
	FloorValue      float64
	ListPrice       float64
	Status          CommissionProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionProposal) IsTerminal() bool {
	switch c.Status {
	case CommissionProposalStatusRetired:
		return true
	}
	return false
}

func (c *CommissionProposal) CanMoveTo(next CommissionProposalStatus) bool {
	switch c.Status {
	case CommissionProposalStatusCreated:
		return next == CommissionProposalStatusValidated
	case CommissionProposalStatusValidated:
		switch next {
		case CommissionProposalStatusPublished, CommissionProposalStatusRetired:
			return true
		}
		return false
	case CommissionProposalStatusPublished:
		return next == CommissionProposalStatusRetired
	}
	return false
}

func (c *CommissionProposal) MoveTo(next CommissionProposalStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission proposal %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionProposal) Label() string {
	return fmt.Sprintf("%v %v", "commission proposal", c.Code)
}

func (c *CommissionProposal) WeightedVolume() float64 {
	return math.Round((float64(c.DurationMinutes)+c.FloorValue)*100) / 100
}

func (c *CommissionProposal) Copy() *CommissionProposal {
	return &CommissionProposal{
		Code:            c.Code,
		Name:            c.Name,
		Pinned:          c.Pinned,
		DiscountRate:    c.DiscountRate,
		DurationMinutes: c.DurationMinutes,
		FloorValue:      c.FloorValue,
		ListPrice:       c.ListPrice,
		Status:          c.Status,
	}
}

func (c *CommissionProposal) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionProposal starts a commission proposal in status created.
func NewCommissionProposal(code string, name string) *CommissionProposal {
	return &CommissionProposal{
		Code:            code,
		Name:            name,
		Pinned:          false,
		DiscountRate:    0.0,
		DurationMinutes: 0,
		FloorValue:      0.0,
		ListPrice:       0.0,
		Status:          CommissionProposalStatusCreated,
	}
}

// CommissionProposalRule is a rule a commission proposal must pass. Check returns its problems, or none.
type CommissionProposalRule interface {
	Check(item *CommissionProposal) []string
}

type CommissionProposalDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ CommissionProposalRule = (*CommissionProposalDurationMinutesRangeRule)(nil)

func (c *CommissionProposalDurationMinutesRangeRule) Check(item *CommissionProposal) []string {
	value := item.DurationMinutes
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionProposalPinnedGuardRule struct {
	Limit float64
}

var _ CommissionProposalRule = (*CommissionProposalPinnedGuardRule)(nil)

func (c *CommissionProposalPinnedGuardRule) Check(item *CommissionProposal) []string {
	if item.Pinned && item.DiscountRate > c.Limit {
		return []string{fmt.Sprintf("discount rate %v exceeds %v while pinned", item.DiscountRate, c.Limit)}
	}
	return []string{}
}

type CommissionProposalRequiredNameRule struct {
	Message string
}

var _ CommissionProposalRule = (*CommissionProposalRequiredNameRule)(nil)

func (c *CommissionProposalRequiredNameRule) Check(item *CommissionProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionProposalNameLengthRule struct {
	MaxLength int
}

var _ CommissionProposalRule = (*CommissionProposalNameLengthRule)(nil)

func (c *CommissionProposalNameLengthRule) Check(item *CommissionProposal) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionProposalValidator runs every rule of a commission proposal.
type CommissionProposalValidator struct {
	Rules []CommissionProposalRule
}

func (c *CommissionProposalValidator) Validate(item *CommissionProposal) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionProposalValidator) RequireValid(item *CommissionProposal) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionProposalValidator) ValidateAll(items []*CommissionProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionProposalValidator() *CommissionProposalValidator {
	return &CommissionProposalValidator{
		Rules: []CommissionProposalRule{
			&CommissionProposalDurationMinutesRangeRule{Min: 16, Max: 1000},
			&CommissionProposalPinnedGuardRule{Limit: 6.2},
			&CommissionProposalRequiredNameRule{Message: "commission proposal needs an entry"},
			&CommissionProposalNameLengthRule{MaxLength: 86400},
		},
	}
}

// CommissionProposalStore keeps commission proposals by code.
type CommissionProposalStore interface {
	Find(code string) (*CommissionProposal, bool)
	Save(item *CommissionProposal)
	Remove(code string) bool
	List() []*CommissionProposal
}

// MemoryCommissionProposalStore keeps records in memory, in the order they were first saved.
type MemoryCommissionProposalStore struct {
	Items map[string]*CommissionProposal
	Order []string
}

var _ CommissionProposalStore = (*MemoryCommissionProposalStore)(nil)

func (m *MemoryCommissionProposalStore) Find(code string) (*CommissionProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionProposalStore) Save(item *CommissionProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionProposalStore) Remove(code string) bool {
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

func (m *MemoryCommissionProposalStore) List() []*CommissionProposal {
	out := []*CommissionProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionProposalStore() CommissionProposalStore {
	return &MemoryCommissionProposalStore{Items: map[string]*CommissionProposal{}, Order: []string{}}
}

// CachedCommissionProposalStore serves reads from a short-lived cache in front of another store.
type CachedCommissionProposalStore struct {
	Inner  CommissionProposalStore
	Cache  *cache.TTLCache[*CommissionProposal]
	Hits   int
	Misses int
}

var _ CommissionProposalStore = (*CachedCommissionProposalStore)(nil)

func (c *CachedCommissionProposalStore) Find(code string) (*CommissionProposal, bool) {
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

func (c *CachedCommissionProposalStore) Save(item *CommissionProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionProposalStore) List() []*CommissionProposal {
	return c.Inner.List()
}

func NewCachedCommissionProposalStore(inner CommissionProposalStore, ttl int, clockValue clock.Clock) CommissionProposalStore {
	return &CachedCommissionProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionProposal](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionProposalQuery selects commission proposals. Empty fields match all.
type CommissionProposalQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (c *CommissionProposalQuery) Matches(item *CommissionProposal) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.DurationMinutes < c.MinDurationMinutes {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionProposalQuery) Apply(items []*CommissionProposal) []*CommissionProposal {
	matched := collections.Filter(items, func(candidate *CommissionProposal) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionProposals(store CommissionProposalStore, query *CommissionProposalQuery) []*CommissionProposal {
	return query.Apply(store.List())
}

// CommissionProposalFactor is one step of the commission proposal calculation.
type CommissionProposalFactor interface {
	Describe() string
	Adjust(item *CommissionProposal, value float64) float64
}

type PercentCommissionProposalAdjuster struct {
	Percent float64
}

var _ CommissionProposalFactor = (*PercentCommissionProposalAdjuster)(nil)

func (p *PercentCommissionProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionProposalAdjuster) Adjust(item *CommissionProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameCommissionProposalAdjuster struct {
	Factors map[string]float64
}

var _ CommissionProposalFactor = (*NameCommissionProposalAdjuster)(nil)

func (n *NameCommissionProposalAdjuster) Describe() string {
	return "by name"
}

func (n *NameCommissionProposalAdjuster) Adjust(item *CommissionProposal, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCommissionProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionProposalFactor = (*TieredCommissionProposalAdjuster)(nil)

func (tcpa *TieredCommissionProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredCommissionProposalAdjuster) Adjust(item *CommissionProposal, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type MinimumCommissionProposalAdjuster struct {
	Minimum float64
}

var _ CommissionProposalFactor = (*MinimumCommissionProposalAdjuster)(nil)

func (m *MinimumCommissionProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionProposalAdjuster) Adjust(item *CommissionProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCommissionProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionProposalFactor = (*FlaggedCommissionProposalAdjuster)(nil)

func (f *FlaggedCommissionProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionProposalAdjuster) Adjust(item *CommissionProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CommissionProposalFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ CommissionProposalFactor = (*CommissionProposalFloorValueOffsetAdjuster)(nil)

func (c *CommissionProposalFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", c.Weight)
}

func (c *CommissionProposalFloorValueOffsetAdjuster) Adjust(item *CommissionProposal, value float64) float64 {
	return value + item.FloorValue*c.Weight
}

// CommissionProposalEngine runs the commission proposal steps in order and keeps a trace of each.
type CommissionProposalEngine struct {
	Steps   []CommissionProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionProposalEngine) Compute(item *CommissionProposal) float64 {
	current := item.WeightedVolume()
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

func (c *CommissionProposalEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionProposalEngine) EvaluateAll(items []*CommissionProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCommissionProposalEngine(flagsValue *flags.Registry) *CommissionProposalEngine {
	return &CommissionProposalEngine{
		Steps: []CommissionProposalFactor{
			&PercentCommissionProposalAdjuster{Percent: -8.8},
			&NameCommissionProposalAdjuster{Factors: map[string]float64{"north": 0.87, "central": 1.36}},
			&TieredCommissionProposalAdjuster{
				Bounds: []float64{812.0, 6551.0, 6600.0},
				Rates:  []float64{1.06, 1.13, 0.9},
			},
			&MinimumCommissionProposalAdjuster{Minimum: 49.5},
			&FlaggedCommissionProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-proposal-pending",
				Percent: 0.5,
			},
			&CommissionProposalFloorValueOffsetAdjuster{Weight: 0.35},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 9789.2,
	}
}

// CommissionProposalView how screens and exports show a commission proposal.
type CommissionProposalView struct {
	CodeText        string
	Name            string
	Pinned          string
	DiscountRate    string
	DurationMinutes string
	FloorValue      string
	ListPrice       string
	StatusLabel     string
}

func ToCommissionProposalView(item *CommissionProposal) *CommissionProposalView {
	return &CommissionProposalView{
		CodeText:        item.Code,
		Name:            item.Name,
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		FloorValue:      strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionProposalViews(items []*CommissionProposal) []*CommissionProposalView {
	views := []*CommissionProposalView{}
	for _, item := range items {
		views = append(views, ToCommissionProposalView(item))
	}
	return views
}

func SumCommissionProposalView(view *CommissionProposalView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedDiscountRate + float64(parsedDurationMinutes) + parsedFloorValue, nil
}

// CommissionProposalReport totals of commission proposals by name.
type CommissionProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionProposalReport) Render() string {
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

func BuildCommissionProposalReport(title string, items []*CommissionProposal, clockValue clock.Clock) *CommissionProposalReport {
	groups := collections.GroupBy(items, func(entry *CommissionProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionProposal) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeCommissionProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeCommissionProposal runs the default retry policy against a probe that succeeds late.
func ProbeCommissionProposal() int {
	policy := retry.DefaultPolicy("commission-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CommissionProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
