package batchedmarkdownwindow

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

// MarkdownOverrideStatus where a markdown override is in its life cycle.
type MarkdownOverrideStatus string

const (
	MarkdownOverrideStatusPlanned    MarkdownOverrideStatus = "planned"
	MarkdownOverrideStatusScheduled  MarkdownOverrideStatus = "scheduled"
	MarkdownOverrideStatusInProgress MarkdownOverrideStatus = "in_progress"
	MarkdownOverrideStatusCompleted  MarkdownOverrideStatus = "completed"
	MarkdownOverrideStatusCancelled  MarkdownOverrideStatus = "cancelled"
)

// MarkdownOverride is the record of a markdown override and its current status.
type MarkdownOverride struct {
	Code      string
	Name      string
	BatchSize int
	Margin    float64
	ShelfCode string
	Revision  int
	Status    MarkdownOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownOverride) IsTerminal() bool {
	switch m.Status {
	case MarkdownOverrideStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownOverride) CanMoveTo(next MarkdownOverrideStatus) bool {
	switch m.Status {
	case MarkdownOverrideStatusPlanned:
		switch next {
		case MarkdownOverrideStatusInProgress, MarkdownOverrideStatusCancelled:
			return true
		}
		return false
	case MarkdownOverrideStatusScheduled:
		return next == MarkdownOverrideStatusCompleted || next == MarkdownOverrideStatusCancelled
	case MarkdownOverrideStatusInProgress:
		return next == MarkdownOverrideStatusCompleted || next == MarkdownOverrideStatusCancelled
	case MarkdownOverrideStatusCompleted:
		switch next {
		case MarkdownOverrideStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownOverride) MoveTo(next MarkdownOverrideStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown override %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Revision += 1
	return nil
}

func (m *MarkdownOverride) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Name)
}

func (m *MarkdownOverride) NetLoad() float64 {
	return math.Round((m.Margin-float64(m.Revision))*100) / 100
}

func (m *MarkdownOverride) Copy() *MarkdownOverride {
	return &MarkdownOverride{
		Code:      m.Code,
		Name:      m.Name,
		BatchSize: m.BatchSize,
		Margin:    m.Margin,
		ShelfCode: m.ShelfCode,
		Revision:  m.Revision,
		Status:    m.Status,
	}
}

func (m *MarkdownOverride) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewMarkdownOverride starts a markdown override in status planned.
func NewMarkdownOverride(code string, name string) *MarkdownOverride {
	return &MarkdownOverride{
		Code:      code,
		Name:      name,
		BatchSize: 0,
		Margin:    0.0,
		ShelfCode: "",
		Revision:  0,
		Status:    MarkdownOverrideStatusPlanned,
	}
}

// MarkdownOverrideRule is a rule a markdown override must pass. Check returns its problems, or none.
type MarkdownOverrideRule interface {
	Check(item *MarkdownOverride) []string
}

type MarkdownOverrideShelfCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownOverrideRule = (*MarkdownOverrideShelfCodeLengthRule)(nil)

func (m *MarkdownOverrideShelfCodeLengthRule) Check(item *MarkdownOverride) []string {
	size := len(item.ShelfCode)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownOverrideCodePrefixRule struct {
	Prefix string
}

var _ MarkdownOverrideRule = (*MarkdownOverrideCodePrefixRule)(nil)

func (m *MarkdownOverrideCodePrefixRule) Check(item *MarkdownOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownOverrideCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownOverrideRule = (*MarkdownOverrideCodeLengthRule)(nil)

func (m *MarkdownOverrideCodeLengthRule) Check(item *MarkdownOverride) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownOverrideRequiredCodeRule struct {
	Message string
}

var _ MarkdownOverrideRule = (*MarkdownOverrideRequiredCodeRule)(nil)

func (m *MarkdownOverrideRequiredCodeRule) Check(item *MarkdownOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownOverrideBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ MarkdownOverrideRule = (*MarkdownOverrideBatchSizeRangeRule)(nil)

func (m *MarkdownOverrideBatchSizeRangeRule) Check(item *MarkdownOverride) []string {
	value := item.BatchSize
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

// MarkdownOverrideValidator runs every rule of a markdown override.
type MarkdownOverrideValidator struct {
	Rules []MarkdownOverrideRule
}

func (m *MarkdownOverrideValidator) Validate(item *MarkdownOverride) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownOverrideValidator) RequireValid(item *MarkdownOverride) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownOverrideValidator) ValidateAll(items []*MarkdownOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownOverrideValidator() *MarkdownOverrideValidator {
	return &MarkdownOverrideValidator{
		Rules: []MarkdownOverrideRule{
			&MarkdownOverrideShelfCodeLengthRule{MaxLength: 86400},
			&MarkdownOverrideCodePrefixRule{Prefix: "REF"},
			&MarkdownOverrideCodeLengthRule{MaxLength: 64},
			&MarkdownOverrideRequiredCodeRule{Message: "markdown override needs an entry"},
			&MarkdownOverrideBatchSizeRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// MarkdownOverrideStore keeps markdown overrides by code.
type MarkdownOverrideStore interface {
	Find(code string) (*MarkdownOverride, bool)
	Save(item *MarkdownOverride)
	Remove(code string) bool
	List() []*MarkdownOverride
}

// MemoryMarkdownOverrideStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownOverrideStore struct {
	Items map[string]*MarkdownOverride
	Order []string
}

var _ MarkdownOverrideStore = (*MemoryMarkdownOverrideStore)(nil)

func (m *MemoryMarkdownOverrideStore) Find(code string) (*MarkdownOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownOverrideStore) Save(item *MarkdownOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownOverrideStore) Remove(code string) bool {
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

func (m *MemoryMarkdownOverrideStore) List() []*MarkdownOverride {
	out := []*MarkdownOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownOverrideStore() MarkdownOverrideStore {
	return &MemoryMarkdownOverrideStore{Items: map[string]*MarkdownOverride{}, Order: []string{}}
}

// CachedMarkdownOverrideStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownOverrideStore struct {
	Inner  MarkdownOverrideStore
	Cache  *cache.TTLCache[*MarkdownOverride]
	Hits   int
	Misses int
}

var _ MarkdownOverrideStore = (*CachedMarkdownOverrideStore)(nil)

func (c *CachedMarkdownOverrideStore) Find(code string) (*MarkdownOverride, bool) {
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

func (c *CachedMarkdownOverrideStore) Save(item *MarkdownOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownOverrideStore) List() []*MarkdownOverride {
	return c.Inner.List()
}

func NewCachedMarkdownOverrideStore(inner MarkdownOverrideStore, ttl int, clockValue clock.Clock) MarkdownOverrideStore {
	return &CachedMarkdownOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownOverride](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownOverrideQuery selects markdown overrides. Empty fields match all.
type MarkdownOverrideQuery struct {
	Name        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (m *MarkdownOverrideQuery) Matches(item *MarkdownOverride) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.Revision < m.MinRevision {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownOverrideQuery) Apply(items []*MarkdownOverride) []*MarkdownOverride {
	matched := collections.Filter(items, func(candidate *MarkdownOverride) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownOverrides(store MarkdownOverrideStore, query *MarkdownOverrideQuery) []*MarkdownOverride {
	return query.Apply(store.List())
}

// MarkdownOverrideModifier is one step of the markdown override calculation.
type MarkdownOverrideModifier interface {
	Describe() string
	Adjust(item *MarkdownOverride, value float64) float64
}

type FlaggedMarkdownOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownOverrideModifier = (*FlaggedMarkdownOverrideAdjuster)(nil)

func (f *FlaggedMarkdownOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownOverrideAdjuster) Adjust(item *MarkdownOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MarkdownOverrideMarginOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownOverrideModifier = (*MarkdownOverrideMarginOffsetAdjuster)(nil)

func (m *MarkdownOverrideMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", m.Weight)
}

func (m *MarkdownOverrideMarginOffsetAdjuster) Adjust(item *MarkdownOverride, value float64) float64 {
	return value + item.Margin*m.Weight
}

type RoundingMarkdownOverrideAdjuster struct {
	Step float64
}

var _ MarkdownOverrideModifier = (*RoundingMarkdownOverrideAdjuster)(nil)

func (r *RoundingMarkdownOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownOverrideAdjuster) Adjust(item *MarkdownOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredMarkdownOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownOverrideModifier = (*TieredMarkdownOverrideAdjuster)(nil)

func (tmoa *TieredMarkdownOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmoa.Bounds))
}

func (tmoa *TieredMarkdownOverrideAdjuster) Adjust(item *MarkdownOverride, value float64) float64 {
	for index := range len(tmoa.Bounds) {
		if value <= tmoa.Bounds[index] && index < len(tmoa.Rates) {
			return value * tmoa.Rates[index]
		}
	}
	return value
}

type MinimumMarkdownOverrideAdjuster struct {
	Minimum float64
}

var _ MarkdownOverrideModifier = (*MinimumMarkdownOverrideAdjuster)(nil)

func (m *MinimumMarkdownOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownOverrideAdjuster) Adjust(item *MarkdownOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// MarkdownOverrideEngine runs the markdown override steps in order and keeps a trace of each.
type MarkdownOverrideEngine struct {
	Steps   []MarkdownOverrideModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownOverrideEngine) Compute(item *MarkdownOverride) float64 {
	current := item.NetLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownOverrideEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownOverrideEngine) EvaluateAll(items []*MarkdownOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultMarkdownOverrideEngine(flagsValue *flags.Registry) *MarkdownOverrideEngine {
	return &MarkdownOverrideEngine{
		Steps: []MarkdownOverrideModifier{
			&FlaggedMarkdownOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "markdown-override-batched",
				Percent: -6.3,
			},
			&MarkdownOverrideMarginOffsetAdjuster{Weight: 0.6},
			&RoundingMarkdownOverrideAdjuster{Step: 0.25},
			&TieredMarkdownOverrideAdjuster{
				Bounds: []float64{2927.0, 3050.0, 5348.0, 7397.0},
				Rates:  []float64{0.83, 0.93, 0.87, 0.86},
			},
			&MinimumMarkdownOverrideAdjuster{Minimum: 0.4},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 94377.9,
	}
}

// MarkdownOverrideView how screens and exports show a markdown override.
type MarkdownOverrideView struct {
	Code        string
	Name        string
	BatchSize   string
	Margin      string
	ShelfCode   string
	Revision    string
	StatusLabel string
}

func ToMarkdownOverrideView(item *MarkdownOverride) *MarkdownOverrideView {
	return &MarkdownOverrideView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 80),
		BatchSize:   strconv.Itoa(item.BatchSize),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ShelfCode:   item.ShelfCode,
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownOverrideViews(items []*MarkdownOverride) []*MarkdownOverrideView {
	views := []*MarkdownOverrideView{}
	for _, item := range items {
		views = append(views, ToMarkdownOverrideView(item))
	}
	return views
}

func SumMarkdownOverrideView(view *MarkdownOverrideView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedBatchSize) + parsedMargin + float64(parsedRevision), nil
}

// MarkdownOverrideReport totals of markdown overrides by name.
type MarkdownOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownOverrideReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownOverrideReport(title string, items []*MarkdownOverride, clockValue clock.Clock) *MarkdownOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &MarkdownOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeMarkdownOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func MarkdownOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.08
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
