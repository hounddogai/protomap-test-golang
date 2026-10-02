package plan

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

// LocalizationPolicyRule is a rule a localization policy must pass. Check returns its problems, or none.
type LocalizationPolicyRule interface {
	Check(item *LocalizationPolicy) []string
}

type LocalizationPolicyBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ LocalizationPolicyRule = (*LocalizationPolicyBatchSizeRangeRule)(nil)

func (l *LocalizationPolicyBatchSizeRangeRule) Check(item *LocalizationPolicy) []string {
	value := item.BatchSize
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationPolicyTitleLengthRule struct {
	MaxLength int
}

var _ LocalizationPolicyRule = (*LocalizationPolicyTitleLengthRule)(nil)

func (l *LocalizationPolicyTitleLengthRule) Check(item *LocalizationPolicy) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationPolicyFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationPolicyRule = (*LocalizationPolicyFloorValueRangeRule)(nil)

func (l *LocalizationPolicyFloorValueRangeRule) Check(item *LocalizationPolicy) []string {
	value := item.FloorValue
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationPolicySegmentLengthRule struct {
	MaxLength int
}

var _ LocalizationPolicyRule = (*LocalizationPolicySegmentLengthRule)(nil)

func (l *LocalizationPolicySegmentLengthRule) Check(item *LocalizationPolicy) []string {
	size := len(item.Segment)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationPolicyLabelLengthRule struct {
	MaxLength int
}

var _ LocalizationPolicyRule = (*LocalizationPolicyLabelLengthRule)(nil)

func (l *LocalizationPolicyLabelLengthRule) Check(item *LocalizationPolicy) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationPolicyCodePrefixRule struct {
	Prefix string
}

var _ LocalizationPolicyRule = (*LocalizationPolicyCodePrefixRule)(nil)

func (l *LocalizationPolicyCodePrefixRule) Check(item *LocalizationPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LocalizationPolicyValidator runs every rule of a localization policy.
type LocalizationPolicyValidator struct {
	Rules []LocalizationPolicyRule
}

func (l *LocalizationPolicyValidator) Validate(item *LocalizationPolicy) []string {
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

func (l *LocalizationPolicyValidator) RequireValid(item *LocalizationPolicy) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationPolicyValidator) ValidateAll(items []*LocalizationPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationPolicyValidator() *LocalizationPolicyValidator {
	return &LocalizationPolicyValidator{
		Rules: []LocalizationPolicyRule{
			&LocalizationPolicyBatchSizeRangeRule{Min: 32, Max: 86400},
			&LocalizationPolicyTitleLengthRule{MaxLength: 1000},
			&LocalizationPolicyFloorValueRangeRule{Min: 6.6, Max: 3303.9},
			&LocalizationPolicySegmentLengthRule{MaxLength: 32},
			&LocalizationPolicyLabelLengthRule{MaxLength: 255},
			&LocalizationPolicyCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// LocalizationPolicyStore keeps localization policies by code.
type LocalizationPolicyStore interface {
	Find(code string) (*LocalizationPolicy, bool)
	Save(item *LocalizationPolicy)
	Remove(code string) bool
	List() []*LocalizationPolicy
}

// MemoryLocalizationPolicyStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationPolicyStore struct {
	Items map[string]*LocalizationPolicy
	Order []string
}

var _ LocalizationPolicyStore = (*MemoryLocalizationPolicyStore)(nil)

func (m *MemoryLocalizationPolicyStore) Find(code string) (*LocalizationPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationPolicyStore) Save(item *LocalizationPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationPolicyStore) Remove(code string) bool {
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

func (m *MemoryLocalizationPolicyStore) List() []*LocalizationPolicy {
	out := []*LocalizationPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationPolicyStore() LocalizationPolicyStore {
	return &MemoryLocalizationPolicyStore{Items: map[string]*LocalizationPolicy{}, Order: []string{}}
}

// CachedLocalizationPolicyStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationPolicyStore struct {
	Inner  LocalizationPolicyStore
	Cache  *cache.TTLCache[*LocalizationPolicy]
	Hits   int
	Misses int
}

var _ LocalizationPolicyStore = (*CachedLocalizationPolicyStore)(nil)

func (c *CachedLocalizationPolicyStore) Find(code string) (*LocalizationPolicy, bool) {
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

func (c *CachedLocalizationPolicyStore) Save(item *LocalizationPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationPolicyStore) List() []*LocalizationPolicy {
	return c.Inner.List()
}

func NewCachedLocalizationPolicyStore(inner LocalizationPolicyStore, ttl int, clockValue clock.Clock) LocalizationPolicyStore {
	return &CachedLocalizationPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationPolicy](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationPolicyQuery selects localization policies. Empty fields match all.
type LocalizationPolicyQuery struct {
	Segment      string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (l *LocalizationPolicyQuery) Matches(item *LocalizationPolicy) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.BatchSize < l.MinBatchSize {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationPolicyQuery) Apply(items []*LocalizationPolicy) []*LocalizationPolicy {
	matched := collections.Filter(items, func(candidate *LocalizationPolicy) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationPolicies(store LocalizationPolicyStore, query *LocalizationPolicyQuery) []*LocalizationPolicy {
	return query.Apply(store.List())
}

// LocalizationPolicyStep is one step of the localization policy calculation.
type LocalizationPolicyStep interface {
	Describe() string
	Adjust(item *LocalizationPolicy, value float64) float64
}

type TieredLocalizationPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationPolicyStep = (*TieredLocalizationPolicyAdjuster)(nil)

func (tlpa *TieredLocalizationPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlpa.Bounds))
}

func (tlpa *TieredLocalizationPolicyAdjuster) Adjust(item *LocalizationPolicy, value float64) float64 {
	for index := range len(tlpa.Bounds) {
		if value <= tlpa.Bounds[index] && index < len(tlpa.Rates) {
			return value * tlpa.Rates[index]
		}
	}
	return value
}

type FlaggedLocalizationPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationPolicyStep = (*FlaggedLocalizationPolicyAdjuster)(nil)

func (f *FlaggedLocalizationPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationPolicyAdjuster) Adjust(item *LocalizationPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentLocalizationPolicyAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationPolicyStep = (*SegmentLocalizationPolicyAdjuster)(nil)

func (s *SegmentLocalizationPolicyAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentLocalizationPolicyAdjuster) Adjust(item *LocalizationPolicy, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLocalizationPolicyAdjuster struct {
	Percent float64
}

var _ LocalizationPolicyStep = (*PercentLocalizationPolicyAdjuster)(nil)

func (p *PercentLocalizationPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationPolicyAdjuster) Adjust(item *LocalizationPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LocalizationPolicyEngine runs the localization policy steps in order and keeps a trace of each.
type LocalizationPolicyEngine struct {
	Steps   []LocalizationPolicyStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationPolicyEngine) Compute(item *LocalizationPolicy) float64 {
	current := item.AdjustedTotal()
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

func (l *LocalizationPolicyEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationPolicyEngine) EvaluateAll(items []*LocalizationPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLocalizationPolicyEngine(flagsValue *flags.Registry) *LocalizationPolicyEngine {
	return &LocalizationPolicyEngine{
		Steps: []LocalizationPolicyStep{
			&TieredLocalizationPolicyAdjuster{
				Bounds: []float64{2035.0, 2970.0, 3155.0},
				Rates:  []float64{1.04, 1.1, 0.81},
			},
			&FlaggedLocalizationPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-policy-tiered",
				Percent: -7.8,
			},
			&SegmentLocalizationPolicyAdjuster{
				Factors: map[string]float64{"central": 1.34, "south": 1.16, "north": 0.76},
			},
			&PercentLocalizationPolicyAdjuster{Percent: 8.5},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 49564.2,
	}
}

// LocalizationPolicyView how screens and exports show a localization policy.
type LocalizationPolicyView struct {
	Code          string
	LabelText     string
	Segment       string
	Title         string
	ExternalRef   string
	BatchSize     string
	ShelfCodeText string
	FloorValue    string
	StatusLabel   string
}

func ToLocalizationPolicyView(item *LocalizationPolicy) *LocalizationPolicyView {
	return &LocalizationPolicyView{
		Code:          item.Code,
		LabelText:     text.Truncate(item.Label, 120),
		Segment:       item.Segment,
		Title:         item.Title,
		ExternalRef:   item.ExternalRef,
		BatchSize:     strconv.Itoa(item.BatchSize),
		ShelfCodeText: text.Truncate(item.ShelfCode, 80),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationPolicyViews(items []*LocalizationPolicy) []*LocalizationPolicyView {
	views := []*LocalizationPolicyView{}
	for _, item := range items {
		views = append(views, ToLocalizationPolicyView(item))
	}
	return views
}

func SumLocalizationPolicyView(view *LocalizationPolicyView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedBatchSize) + parsedFloorValue, nil
}

// LocalizationPolicyReport totals of localization policies by segment.
type LocalizationPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationPolicyReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"segment", "count", "total", "share"})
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

func BuildLocalizationPolicyReport(title string, items []*LocalizationPolicy, clockValue clock.Clock) *LocalizationPolicyReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &LocalizationPolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LocalizationPolicyManager moves localization policies through their life cycle and keeps a journal of what
// it did.
type LocalizationPolicyManager struct {
	Store     LocalizationPolicyStore
	Validator *LocalizationPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationPolicyEngine
}

func (l *LocalizationPolicyManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationPolicyManager) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization policy %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationPolicyStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LocalizationPolicyManager) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization policy %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationPolicyStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LocalizationPolicyManager) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization policy %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationPolicyManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLocalizationPolicyManager(store LocalizationPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *LocalizationPolicyManager {
	return &LocalizationPolicyManager{
		Store:     store,
		Validator: DefaultLocalizationPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationPolicyEngine(flagsValue),
	}
}

func MergeLocalizationPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLocalizationPolicyCode puts a localization policy code in its canonical LP- form.
func NormalizeLocalizationPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LP-") {
		return clean
	}
	return fmt.Sprintf("LP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LocalizationPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
