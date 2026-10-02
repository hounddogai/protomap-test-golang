package segment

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

// ListingTargetStatus where a listing target is in its life cycle.
type ListingTargetStatus string

const (
	ListingTargetStatusNew     ListingTargetStatus = "new"
	ListingTargetStatusQueued  ListingTargetStatus = "queued"
	ListingTargetStatusRunning ListingTargetStatus = "running"
	ListingTargetStatusDone    ListingTargetStatus = "done"
	ListingTargetStatusFailed  ListingTargetStatus = "failed"
)

// ListingTarget is the record of a listing target and its current status.
type ListingTarget struct {
	Code       string
	Name       string
	Limit      int
	Threshold  float64
	MarginRate float64
	Status     ListingTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingTarget) IsTerminal() bool {
	switch l.Status {
	case ListingTargetStatusFailed:
		return true
	}
	return false
}

func (l *ListingTarget) CanMoveTo(next ListingTargetStatus) bool {
	switch l.Status {
	case ListingTargetStatusNew:
		switch next {
		case ListingTargetStatusRunning, ListingTargetStatusDone:
			return true
		}
		return false
	case ListingTargetStatusQueued:
		switch next {
		case ListingTargetStatusFailed:
			return true
		}
		return false
	case ListingTargetStatusRunning:
		switch next {
		case ListingTargetStatusDone:
			return true
		}
		return false
	case ListingTargetStatusDone:
		return next == ListingTargetStatusFailed
	}
	return false
}

func (l *ListingTarget) MoveTo(next ListingTargetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing target %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingTarget) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *ListingTarget) AdjustedValue() float64 {
	return math.Round((float64(l.Limit)-l.MarginRate)*100) / 100
}

func (l *ListingTarget) Copy() *ListingTarget {
	return &ListingTarget{
		Code:       l.Code,
		Name:       l.Name,
		Limit:      l.Limit,
		Threshold:  l.Threshold,
		MarginRate: l.MarginRate,
		Status:     l.Status,
	}
}

func (l *ListingTarget) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingTarget starts a listing target in status new.
func NewListingTarget(code string, name string) *ListingTarget {
	return &ListingTarget{
		Code:       code,
		Name:       name,
		Limit:      0,
		Threshold:  0.0,
		MarginRate: 0.0,
		Status:     ListingTargetStatusNew,
	}
}

// ListingTargetRule is a rule a listing target must pass. Check returns its problems, or none.
type ListingTargetRule interface {
	Check(item *ListingTarget) []string
}

type ListingTargetRequiredNameRule struct {
	Message string
}

var _ ListingTargetRule = (*ListingTargetRequiredNameRule)(nil)

func (l *ListingTargetRequiredNameRule) Check(item *ListingTarget) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingTargetMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingTargetRule = (*ListingTargetMarginRateRangeRule)(nil)

func (l *ListingTargetMarginRateRangeRule) Check(item *ListingTarget) []string {
	value := item.MarginRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, l.Max))
	}
	return problems
}

type ListingTargetCodePrefixRule struct {
	Prefix string
}

var _ ListingTargetRule = (*ListingTargetCodePrefixRule)(nil)

func (l *ListingTargetCodePrefixRule) Check(item *ListingTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingTargetAllowedNameRule struct {
	Allowed []string
}

var _ ListingTargetRule = (*ListingTargetAllowedNameRule)(nil)

func (l *ListingTargetAllowedNameRule) Check(item *ListingTarget) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

// ListingTargetValidator runs every rule of a listing target.
type ListingTargetValidator struct {
	Rules []ListingTargetRule
}

func (l *ListingTargetValidator) Validate(item *ListingTarget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *ListingTargetValidator) RequireValid(item *ListingTarget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingTargetValidator) ValidateAll(items []*ListingTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingTargetValidator() *ListingTargetValidator {
	return &ListingTargetValidator{
		Rules: []ListingTargetRule{
			&ListingTargetRequiredNameRule{Message: "listing target needs this field"},
			&ListingTargetMarginRateRangeRule{Min: 8.2, Max: 353.3},
			&ListingTargetCodePrefixRule{Prefix: "REF"},
			&ListingTargetAllowedNameRule{Allowed: []string{}},
		},
	}
}

// ListingTargetStore keeps listing targets by code.
type ListingTargetStore interface {
	Find(code string) (*ListingTarget, bool)
	Save(item *ListingTarget)
	Remove(code string) bool
	List() []*ListingTarget
}

// MemoryListingTargetStore keeps records in memory, in the order they were first saved.
type MemoryListingTargetStore struct {
	Items map[string]*ListingTarget
	Order []string
}

var _ ListingTargetStore = (*MemoryListingTargetStore)(nil)

func (m *MemoryListingTargetStore) Find(code string) (*ListingTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingTargetStore) Save(item *ListingTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingTargetStore) Remove(code string) bool {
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

func (m *MemoryListingTargetStore) List() []*ListingTarget {
	out := []*ListingTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingTargetStore() ListingTargetStore {
	return &MemoryListingTargetStore{Items: map[string]*ListingTarget{}, Order: []string{}}
}

// CachedListingTargetStore serves reads from a short-lived cache in front of another store.
type CachedListingTargetStore struct {
	Inner  ListingTargetStore
	Cache  *cache.TTLCache[*ListingTarget]
	Hits   int
	Misses int
}

var _ ListingTargetStore = (*CachedListingTargetStore)(nil)

func (c *CachedListingTargetStore) Find(code string) (*ListingTarget, bool) {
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

func (c *CachedListingTargetStore) Save(item *ListingTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingTargetStore) List() []*ListingTarget {
	return c.Inner.List()
}

func NewCachedListingTargetStore(inner ListingTargetStore, ttl int, clockValue clock.Clock) ListingTargetStore {
	return &CachedListingTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingTarget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingTargetQuery selects listing targets. Empty fields match all.
type ListingTargetQuery struct {
	Name          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (l *ListingTargetQuery) Matches(item *ListingTarget) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.MarginRate < l.MinMarginRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingTargetQuery) Apply(items []*ListingTarget) []*ListingTarget {
	matched := collections.Filter(items, func(candidate *ListingTarget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingTargets(store ListingTargetStore, query *ListingTargetQuery) []*ListingTarget {
	return query.Apply(store.List())
}

// ListingTargetFactor is one step of the listing target calculation.
type ListingTargetFactor interface {
	Describe() string
	Adjust(item *ListingTarget, value float64) float64
}

type CapListingTargetAdjuster struct {
	Cap float64
}

var _ ListingTargetFactor = (*CapListingTargetAdjuster)(nil)

func (c *CapListingTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingTargetAdjuster) Adjust(item *ListingTarget, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedListingTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingTargetFactor = (*FlaggedListingTargetAdjuster)(nil)

func (f *FlaggedListingTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingTargetAdjuster) Adjust(item *ListingTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentListingTargetAdjuster struct {
	Percent float64
}

var _ ListingTargetFactor = (*PercentListingTargetAdjuster)(nil)

func (p *PercentListingTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingTargetAdjuster) Adjust(item *ListingTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredListingTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingTargetFactor = (*TieredListingTargetAdjuster)(nil)

func (tlta *TieredListingTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlta.Bounds))
}

func (tlta *TieredListingTargetAdjuster) Adjust(item *ListingTarget, value float64) float64 {
	for index := range len(tlta.Bounds) {
		if value <= tlta.Bounds[index] && index < len(tlta.Rates) {
			return value * tlta.Rates[index]
		}
	}
	return value
}

// ListingTargetEngine runs the listing target steps in order and keeps a trace of each.
type ListingTargetEngine struct {
	Steps   []ListingTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingTargetEngine) Compute(item *ListingTarget) float64 {
	current := item.AdjustedValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingTargetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingTargetEngine) EvaluateAll(items []*ListingTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingTargetEngine(flagsValue *flags.Registry) *ListingTargetEngine {
	return &ListingTargetEngine{
		Steps: []ListingTargetFactor{
			&CapListingTargetAdjuster{Cap: 12157.0},
			&FlaggedListingTargetAdjuster{Flags: flagsValue, Flag: "listing-target-batched", Percent: -0.4},
			&PercentListingTargetAdjuster{Percent: -21.0},
			&TieredListingTargetAdjuster{
				Bounds: []float64{2874.0, 7008.0, 7269.0, 7753.0},
				Rates:  []float64{1.06, 0.94, 0.93, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 48971.9,
	}
}

// ListingTargetView how screens and exports show a listing target.
type ListingTargetView struct {
	CodeText      string
	NameText      string
	Limit         string
	ThresholdText string
	MarginRate    string
	StatusLabel   string
}

func ToListingTargetView(item *ListingTarget) *ListingTargetView {
	return &ListingTargetView{
		CodeText:      item.Code,
		NameText:      item.Name,
		Limit:         strconv.Itoa(item.Limit),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToListingTargetViews(items []*ListingTarget) []*ListingTargetView {
	views := []*ListingTargetView{}
	for _, item := range items {
		views = append(views, ToListingTargetView(item))
	}
	return views
}

func SumListingTargetView(view *ListingTargetView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedLimit) + parsedThreshold + parsedMarginRate, nil
}

// ListingTargetReport totals of listing targets by name.
type ListingTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingTargetReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingTargetReport(title string, items []*ListingTarget, clockValue clock.Clock) *ListingTargetReport {
	groups := collections.GroupBy(items, func(entry *ListingTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ListingTarget) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ListingTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ListingTargetBudgetFit counts how many amounts fit in a budget of 69886.0, in order.
func ListingTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69886.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ListingTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeListingTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
