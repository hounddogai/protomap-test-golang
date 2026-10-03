package reservation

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

// SettlementMetricStatus where a settlement metric is in its life cycle.
type SettlementMetricStatus string

const (
	SettlementMetricStatusCreated   SettlementMetricStatus = "created"
	SettlementMetricStatusValidated SettlementMetricStatus = "validated"
	SettlementMetricStatusPublished SettlementMetricStatus = "published"
	SettlementMetricStatusRetired   SettlementMetricStatus = "retired"
)

// SettlementMetric is a settlement metric. Its code is unique within a tenant.
type SettlementMetric struct {
	Code        string
	Title       string
	StoreID     string
	Locale      string
	Brand       string
	Description string
	Score       float64
	Status      SettlementMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementMetric) IsTerminal() bool {
	switch s.Status {
	case SettlementMetricStatusRetired:
		return true
	}
	return false
}

func (s *SettlementMetric) CanMoveTo(next SettlementMetricStatus) bool {
	switch s.Status {
	case SettlementMetricStatusCreated:
		switch next {
		case SettlementMetricStatusValidated, SettlementMetricStatusRetired:
			return true
		}
		return false
	case SettlementMetricStatusValidated:
		switch next {
		case SettlementMetricStatusPublished:
			return true
		}
		return false
	case SettlementMetricStatusPublished:
		return next == SettlementMetricStatusRetired
	}
	return false
}

func (s *SettlementMetric) MoveTo(next SettlementMetricStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement metric %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementMetric) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SettlementMetric) MeasuredValue() float64 {
	return s.Score
}

func (s *SettlementMetric) Copy() *SettlementMetric {
	return &SettlementMetric{
		Code:        s.Code,
		Title:       s.Title,
		StoreID:     s.StoreID,
		Locale:      s.Locale,
		Brand:       s.Brand,
		Description: s.Description,
		Score:       s.Score,
		Status:      s.Status,
	}
}

func (s *SettlementMetric) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSettlementMetric starts a settlement metric in status created.
func NewSettlementMetric(code string, title string) *SettlementMetric {
	return &SettlementMetric{
		Code:        code,
		Title:       title,
		StoreID:     "",
		Locale:      "",
		Brand:       "",
		Description: "",
		Score:       0.0,
		Status:      SettlementMetricStatusCreated,
	}
}

// SettlementMetricRule is a rule a settlement metric must pass. Check returns its problems, or none.
type SettlementMetricRule interface {
	Check(item *SettlementMetric) []string
}

type SettlementMetricCodePrefixRule struct {
	Prefix string
}

var _ SettlementMetricRule = (*SettlementMetricCodePrefixRule)(nil)

func (s *SettlementMetricCodePrefixRule) Check(item *SettlementMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SettlementMetricCodeLengthRule struct {
	MaxLength int
}

var _ SettlementMetricRule = (*SettlementMetricCodeLengthRule)(nil)

func (s *SettlementMetricCodeLengthRule) Check(item *SettlementMetric) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementMetricRequiredTitleRule struct {
	Message string
}

var _ SettlementMetricRule = (*SettlementMetricRequiredTitleRule)(nil)

func (s *SettlementMetricRequiredTitleRule) Check(item *SettlementMetric) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementMetricScoreRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementMetricRule = (*SettlementMetricScoreRangeRule)(nil)

func (s *SettlementMetricScoreRangeRule) Check(item *SettlementMetric) []string {
	value := item.Score
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementMetricRequiredStoreIDRule struct {
	Message string
}

var _ SettlementMetricRule = (*SettlementMetricRequiredStoreIDRule)(nil)

func (s *SettlementMetricRequiredStoreIDRule) Check(item *SettlementMetric) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementMetricTitleLengthRule struct {
	MaxLength int
}

var _ SettlementMetricRule = (*SettlementMetricTitleLengthRule)(nil)

func (s *SettlementMetricTitleLengthRule) Check(item *SettlementMetric) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SettlementMetricValidator runs every rule of a settlement metric.
type SettlementMetricValidator struct {
	Rules []SettlementMetricRule
}

func (s *SettlementMetricValidator) Validate(item *SettlementMetric) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementMetricValidator) RequireValid(item *SettlementMetric) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementMetricValidator) ValidateAll(items []*SettlementMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementMetricValidator() *SettlementMetricValidator {
	return &SettlementMetricValidator{
		Rules: []SettlementMetricRule{
			&SettlementMetricCodePrefixRule{Prefix: "ACM"},
			&SettlementMetricCodeLengthRule{MaxLength: 16},
			&SettlementMetricRequiredTitleRule{Message: "settlement metric needs an entry"},
			&SettlementMetricScoreRangeRule{Min: 4.0, Max: 4579.1},
			&SettlementMetricRequiredStoreIDRule{Message: "settlement metric needs this field"},
			&SettlementMetricTitleLengthRule{MaxLength: 120},
		},
	}
}

// SettlementMetricStore keeps settlement metrics by code.
type SettlementMetricStore interface {
	Find(code string) (*SettlementMetric, bool)
	Save(item *SettlementMetric)
	Remove(code string) bool
	List() []*SettlementMetric
}

// MemorySettlementMetricStore keeps records in memory, in the order they were first saved.
type MemorySettlementMetricStore struct {
	Items map[string]*SettlementMetric
	Order []string
}

var _ SettlementMetricStore = (*MemorySettlementMetricStore)(nil)

func (m *MemorySettlementMetricStore) Find(code string) (*SettlementMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementMetricStore) Save(item *SettlementMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementMetricStore) Remove(code string) bool {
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

func (m *MemorySettlementMetricStore) List() []*SettlementMetric {
	out := []*SettlementMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementMetricStore() SettlementMetricStore {
	return &MemorySettlementMetricStore{Items: map[string]*SettlementMetric{}, Order: []string{}}
}

// CachedSettlementMetricStore serves reads from a short-lived cache in front of another store.
type CachedSettlementMetricStore struct {
	Inner  SettlementMetricStore
	Cache  *cache.TTLCache[*SettlementMetric]
	Hits   int
	Misses int
}

var _ SettlementMetricStore = (*CachedSettlementMetricStore)(nil)

func (c *CachedSettlementMetricStore) Find(code string) (*SettlementMetric, bool) {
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

func (c *CachedSettlementMetricStore) Save(item *SettlementMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementMetricStore) List() []*SettlementMetric {
	return c.Inner.List()
}

func NewCachedSettlementMetricStore(inner SettlementMetricStore, ttl int, clockValue clock.Clock) SettlementMetricStore {
	return &CachedSettlementMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementMetricQuery selects settlement metrics. Empty fields match all.
type SettlementMetricQuery struct {
	Locale   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *SettlementMetricQuery) Matches(item *SettlementMetric) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementMetricQuery) Apply(items []*SettlementMetric) []*SettlementMetric {
	matched := collections.Filter(items, func(candidate *SettlementMetric) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementMetrics(store SettlementMetricStore, query *SettlementMetricQuery) []*SettlementMetric {
	return query.Apply(store.List())
}

// SettlementMetricAdjuster is one step of the settlement metric calculation.
type SettlementMetricAdjuster interface {
	Describe() string
	Adjust(item *SettlementMetric, value float64) float64
}

type PercentSettlementMetricAdjuster struct {
	Percent float64
}

var _ SettlementMetricAdjuster = (*PercentSettlementMetricAdjuster)(nil)

func (p *PercentSettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementMetricAdjuster) Adjust(item *SettlementMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingSettlementMetricAdjuster struct {
	Step float64
}

var _ SettlementMetricAdjuster = (*RoundingSettlementMetricAdjuster)(nil)

func (r *RoundingSettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSettlementMetricAdjuster) Adjust(item *SettlementMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapSettlementMetricAdjuster struct {
	Cap float64
}

var _ SettlementMetricAdjuster = (*CapSettlementMetricAdjuster)(nil)

func (c *CapSettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementMetricAdjuster) Adjust(item *SettlementMetric, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSettlementMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementMetricAdjuster = (*FlaggedSettlementMetricAdjuster)(nil)

func (f *FlaggedSettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementMetricAdjuster) Adjust(item *SettlementMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSettlementMetricAdjuster struct {
	Minimum float64
}

var _ SettlementMetricAdjuster = (*MinimumSettlementMetricAdjuster)(nil)

func (m *MinimumSettlementMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementMetricAdjuster) Adjust(item *SettlementMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SettlementMetricScoreOffsetAdjuster struct {
	Weight float64
}

var _ SettlementMetricAdjuster = (*SettlementMetricScoreOffsetAdjuster)(nil)

func (s *SettlementMetricScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *SettlementMetricScoreOffsetAdjuster) Adjust(item *SettlementMetric, value float64) float64 {
	return value + item.Score*s.Weight
}

// SettlementMetricEngine runs the settlement metric steps in order and keeps a trace of each.
type SettlementMetricEngine struct {
	Steps   []SettlementMetricAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementMetricEngine) Run(item *SettlementMetric) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SettlementMetricEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementMetricEngine) EvaluateAll(items []*SettlementMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSettlementMetricEngine(flagsValue *flags.Registry) *SettlementMetricEngine {
	return &SettlementMetricEngine{
		Steps: []SettlementMetricAdjuster{
			&PercentSettlementMetricAdjuster{Percent: 17.1},
			&RoundingSettlementMetricAdjuster{Step: 0.5},
			&CapSettlementMetricAdjuster{Cap: 26517.0},
			&FlaggedSettlementMetricAdjuster{Flags: flagsValue, Flag: "settlement-metric-pending", Percent: 9.7},
			&MinimumSettlementMetricAdjuster{Minimum: 39.2},
			&SettlementMetricScoreOffsetAdjuster{Weight: 1.39},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 32724.5,
	}
}

// SettlementMetricView how screens and exports show a settlement metric.
type SettlementMetricView struct {
	Code        string
	Title       string
	StoreID     string
	Locale      string
	BrandText   string
	Description string
	ScoreText   string
	StatusLabel string
}

func ToSettlementMetricView(item *SettlementMetric) *SettlementMetricView {
	return &SettlementMetricView{
		Code:        item.Code,
		Title:       item.Title,
		StoreID:     item.StoreID,
		Locale:      item.Locale,
		BrandText:   text.Truncate(item.Brand, 40),
		Description: item.Description,
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementMetricViews(items []*SettlementMetric) []*SettlementMetricView {
	views := []*SettlementMetricView{}
	for _, item := range items {
		views = append(views, ToSettlementMetricView(item))
	}
	return views
}

func SumSettlementMetricView(view *SettlementMetricView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// SettlementMetricReport totals of settlement metrics by locale.
type SettlementMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementMetricReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildSettlementMetricReport(title string, items []*SettlementMetric, clockValue clock.Clock) *SettlementMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &SettlementMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeSettlementMetric runs the default retry policy against a probe that succeeds late.
func ProbeSettlementMetric() int {
	policy := retry.DefaultPolicy("settlement-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SettlementMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeSettlementMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
