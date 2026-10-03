package audit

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

// PreferenceScoreStatus where a preference score is in its life cycle.
type PreferenceScoreStatus string

const (
	PreferenceScoreStatusPlanned    PreferenceScoreStatus = "planned"
	PreferenceScoreStatusScheduled  PreferenceScoreStatus = "scheduled"
	PreferenceScoreStatusInProgress PreferenceScoreStatus = "in_progress"
	PreferenceScoreStatusCompleted  PreferenceScoreStatus = "completed"
	PreferenceScoreStatusCancelled  PreferenceScoreStatus = "cancelled"
)

// PreferenceScore is a preference score as the preference team keeps it.
type PreferenceScore struct {
	Code         string
	Title        string
	Capacity     int
	Source       string
	ContactEmail string
	Archived     bool
	MarginRate   float64
	UnitPrice    float64
	Segment      string
	Status       PreferenceScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceScore) IsTerminal() bool {
	switch p.Status {
	case PreferenceScoreStatusCancelled:
		return true
	}
	return false
}

func (p *PreferenceScore) CanMoveTo(next PreferenceScoreStatus) bool {
	switch p.Status {
	case PreferenceScoreStatusPlanned:
		return next == PreferenceScoreStatusCancelled
	case PreferenceScoreStatusScheduled:
		switch next {
		case PreferenceScoreStatusCancelled:
			return true
		}
		return false
	case PreferenceScoreStatusInProgress:
		return next == PreferenceScoreStatusCancelled
	case PreferenceScoreStatusCompleted:
		return next == PreferenceScoreStatusCancelled
	}
	return false
}

func (p *PreferenceScore) MoveTo(next PreferenceScoreStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference score %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceScore) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PreferenceScore) EffectiveTotal() float64 {
	return math.Round(p.MarginRate*p.UnitPrice*100) / 100
}

func (p *PreferenceScore) Copy() *PreferenceScore {
	return &PreferenceScore{
		Code:         p.Code,
		Title:        p.Title,
		Capacity:     p.Capacity,
		Source:       p.Source,
		ContactEmail: p.ContactEmail,
		Archived:     p.Archived,
		MarginRate:   p.MarginRate,
		UnitPrice:    p.UnitPrice,
		Segment:      p.Segment,
		Status:       p.Status,
	}
}

func (p *PreferenceScore) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPreferenceScore starts a preference score in status planned.
func NewPreferenceScore(code string, title string) *PreferenceScore {
	return &PreferenceScore{
		Code:         code,
		Title:        title,
		Capacity:     0,
		Source:       "",
		ContactEmail: "",
		Archived:     false,
		MarginRate:   0.0,
		UnitPrice:    0.0,
		Segment:      "",
		Status:       PreferenceScoreStatusPlanned,
	}
}

// PreferenceScoreRule is a rule a preference score must pass. Check returns its problems, or none.
type PreferenceScoreRule interface {
	Check(item *PreferenceScore) []string
}

type PreferenceScoreRequiredTitleRule struct {
	Message string
}

var _ PreferenceScoreRule = (*PreferenceScoreRequiredTitleRule)(nil)

func (p *PreferenceScoreRequiredTitleRule) Check(item *PreferenceScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceScoreCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceScoreRule = (*PreferenceScoreCodeLengthRule)(nil)

func (p *PreferenceScoreCodeLengthRule) Check(item *PreferenceScore) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceScoreSourceLengthRule struct {
	MaxLength int
}

var _ PreferenceScoreRule = (*PreferenceScoreSourceLengthRule)(nil)

func (p *PreferenceScoreSourceLengthRule) Check(item *PreferenceScore) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceScoreCapacityRangeRule struct {
	Min int
	Max int
}

var _ PreferenceScoreRule = (*PreferenceScoreCapacityRangeRule)(nil)

func (p *PreferenceScoreCapacityRangeRule) Check(item *PreferenceScore) []string {
	value := item.Capacity
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceScoreRequiredSourceRule struct {
	Message string
}

var _ PreferenceScoreRule = (*PreferenceScoreRequiredSourceRule)(nil)

func (p *PreferenceScoreRequiredSourceRule) Check(item *PreferenceScore) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceScoreCodePrefixRule struct {
	Prefix string
}

var _ PreferenceScoreRule = (*PreferenceScoreCodePrefixRule)(nil)

func (p *PreferenceScoreCodePrefixRule) Check(item *PreferenceScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PreferenceScoreValidator runs every rule of a preference score.
type PreferenceScoreValidator struct {
	Rules []PreferenceScoreRule
}

func (p *PreferenceScoreValidator) Validate(item *PreferenceScore) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PreferenceScoreValidator) RequireValid(item *PreferenceScore) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceScoreValidator) ValidateAll(items []*PreferenceScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceScoreValidator() *PreferenceScoreValidator {
	return &PreferenceScoreValidator{
		Rules: []PreferenceScoreRule{
			&PreferenceScoreRequiredTitleRule{Message: "preference score needs a value"},
			&PreferenceScoreCodeLengthRule{MaxLength: 86400},
			&PreferenceScoreSourceLengthRule{MaxLength: 64},
			&PreferenceScoreCapacityRangeRule{Min: 3600, Max: 86400},
			&PreferenceScoreRequiredSourceRule{Message: "preference score needs a value"},
			&PreferenceScoreCodePrefixRule{Prefix: "REF"},
		},
	}
}

// PreferenceScoreStore keeps preference scores by code.
type PreferenceScoreStore interface {
	Find(code string) (*PreferenceScore, bool)
	Save(item *PreferenceScore)
	Remove(code string) bool
	List() []*PreferenceScore
}

// MemoryPreferenceScoreStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceScoreStore struct {
	Items map[string]*PreferenceScore
	Order []string
}

var _ PreferenceScoreStore = (*MemoryPreferenceScoreStore)(nil)

func (m *MemoryPreferenceScoreStore) Find(code string) (*PreferenceScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceScoreStore) Save(item *PreferenceScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceScoreStore) Remove(code string) bool {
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

func (m *MemoryPreferenceScoreStore) List() []*PreferenceScore {
	out := []*PreferenceScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceScoreStore() PreferenceScoreStore {
	return &MemoryPreferenceScoreStore{Items: map[string]*PreferenceScore{}, Order: []string{}}
}

// CachedPreferenceScoreStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceScoreStore struct {
	Inner  PreferenceScoreStore
	Cache  *cache.TTLCache[*PreferenceScore]
	Hits   int
	Misses int
}

var _ PreferenceScoreStore = (*CachedPreferenceScoreStore)(nil)

func (c *CachedPreferenceScoreStore) Find(code string) (*PreferenceScore, bool) {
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

func (c *CachedPreferenceScoreStore) Save(item *PreferenceScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceScoreStore) List() []*PreferenceScore {
	return c.Inner.List()
}

func NewCachedPreferenceScoreStore(inner PreferenceScoreStore, ttl int, clockValue clock.Clock) PreferenceScoreStore {
	return &CachedPreferenceScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceScore](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceScoreQuery selects preference scores. Empty fields match all.
type PreferenceScoreQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PreferenceScoreQuery) Matches(item *PreferenceScore) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceScoreQuery) Apply(items []*PreferenceScore) []*PreferenceScore {
	matched := collections.Filter(items, func(candidate *PreferenceScore) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceScores(store PreferenceScoreStore, query *PreferenceScoreQuery) []*PreferenceScore {
	return query.Apply(store.List())
}

// PreferenceScoreFactor is one step of the preference score calculation.
type PreferenceScoreFactor interface {
	Describe() string
	Adjust(item *PreferenceScore, value float64) float64
}

type PreferenceScoreUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ PreferenceScoreFactor = (*PreferenceScoreUnitPriceOffsetAdjuster)(nil)

func (p *PreferenceScoreUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", p.Weight)
}

func (p *PreferenceScoreUnitPriceOffsetAdjuster) Adjust(item *PreferenceScore, value float64) float64 {
	return value + item.UnitPrice*p.Weight
}

type RoundingPreferenceScoreAdjuster struct {
	Step float64
}

var _ PreferenceScoreFactor = (*RoundingPreferenceScoreAdjuster)(nil)

func (r *RoundingPreferenceScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceScoreAdjuster) Adjust(item *PreferenceScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPreferenceScoreAdjuster struct {
	Percent float64
}

var _ PreferenceScoreFactor = (*PercentPreferenceScoreAdjuster)(nil)

func (p *PercentPreferenceScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPreferenceScoreAdjuster) Adjust(item *PreferenceScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourcePreferenceScoreAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceScoreFactor = (*SourcePreferenceScoreAdjuster)(nil)

func (s *SourcePreferenceScoreAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePreferenceScoreAdjuster) Adjust(item *PreferenceScore, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPreferenceScoreAdjuster struct {
	Cap float64
}

var _ PreferenceScoreFactor = (*CapPreferenceScoreAdjuster)(nil)

func (c *CapPreferenceScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferenceScoreAdjuster) Adjust(item *PreferenceScore, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPreferenceScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceScoreFactor = (*FlaggedPreferenceScoreAdjuster)(nil)

func (f *FlaggedPreferenceScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceScoreAdjuster) Adjust(item *PreferenceScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PreferenceScoreEngine runs the preference score steps in order and keeps a trace of each.
type PreferenceScoreEngine struct {
	Steps   []PreferenceScoreFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceScoreEngine) Price(item *PreferenceScore) float64 {
	current := item.EffectiveTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PreferenceScoreEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceScoreEngine) EvaluateAll(items []*PreferenceScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPreferenceScoreEngine(flagsValue *flags.Registry) *PreferenceScoreEngine {
	return &PreferenceScoreEngine{
		Steps: []PreferenceScoreFactor{
			&PreferenceScoreUnitPriceOffsetAdjuster{Weight: 1.8},
			&RoundingPreferenceScoreAdjuster{Step: 0.5},
			&PercentPreferenceScoreAdjuster{Percent: -10.5},
			&SourcePreferenceScoreAdjuster{
				Factors: map[string]float64{"east": 0.73, "north": 1.33, "central": 0.89},
			},
			&CapPreferenceScoreAdjuster{Cap: 42197.0},
			&FlaggedPreferenceScoreAdjuster{Flags: flagsValue, Flag: "preference-score-global", Percent: 2.2},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 82112.6,
	}
}

// PreferenceScoreReport totals of preference scores by source.
type PreferenceScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceScoreReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPreferenceScoreReport(title string, items []*PreferenceScore, clockValue clock.Clock) *PreferenceScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &PreferenceScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizePreferenceScoreCode puts a preference score code in its canonical PS- form.
func NormalizePreferenceScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PS-") {
		return clean
	}
	return fmt.Sprintf("PS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PreferenceScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergePreferenceScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPreferenceScore names the band a preference score score falls in.
func ClassifyPreferenceScore(score float64) string {
	if score < 71.6 {
		return "low"
	}
	if score < 90.9 {
		return "ok"
	}
	return "minimal"
}
