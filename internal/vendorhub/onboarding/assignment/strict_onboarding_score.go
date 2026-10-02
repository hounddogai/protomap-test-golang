package assignment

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

// StrictOnboardingScoreStatus where a strict onboarding score is in its life cycle.
type StrictOnboardingScoreStatus string

const (
	StrictOnboardingScoreStatusNew     StrictOnboardingScoreStatus = "new"
	StrictOnboardingScoreStatusQueued  StrictOnboardingScoreStatus = "queued"
	StrictOnboardingScoreStatusRunning StrictOnboardingScoreStatus = "running"
	StrictOnboardingScoreStatusDone    StrictOnboardingScoreStatus = "done"
	StrictOnboardingScoreStatusFailed  StrictOnboardingScoreStatus = "failed"
)

// StrictOnboardingScore is the record of a strict onboarding score and its current status.
type StrictOnboardingScore struct {
	Code         string
	Title        string
	OwnerID      string
	Maximum      float64
	Amount       float64
	PackSize     int
	Ratio        float64
	ReorderPoint int
	Status       StrictOnboardingScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictOnboardingScore) IsTerminal() bool {
	switch s.Status {
	case StrictOnboardingScoreStatusFailed:
		return true
	}
	return false
}

func (s *StrictOnboardingScore) CanMoveTo(next StrictOnboardingScoreStatus) bool {
	switch s.Status {
	case StrictOnboardingScoreStatusNew:
		return next == StrictOnboardingScoreStatusQueued || next == StrictOnboardingScoreStatusDone
	case StrictOnboardingScoreStatusQueued:
		return next == StrictOnboardingScoreStatusDone
	case StrictOnboardingScoreStatusRunning:
		return next == StrictOnboardingScoreStatusDone
	case StrictOnboardingScoreStatusDone:
		return next == StrictOnboardingScoreStatusFailed
	}
	return false
}

func (s *StrictOnboardingScore) MoveTo(next StrictOnboardingScoreStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict onboarding score %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictOnboardingScore) Label() string {
	return fmt.Sprintf("%v %v", "strict onboarding score", s.Code)
}

func (s *StrictOnboardingScore) WeightedTotal() float64 {
	return math.Round(float64(s.PackSize)*float64(s.ReorderPoint)*100) / 100
}

func (s *StrictOnboardingScore) Copy() *StrictOnboardingScore {
	return &StrictOnboardingScore{
		Code:         s.Code,
		Title:        s.Title,
		OwnerID:      s.OwnerID,
		Maximum:      s.Maximum,
		Amount:       s.Amount,
		PackSize:     s.PackSize,
		Ratio:        s.Ratio,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *StrictOnboardingScore) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictOnboardingScore starts a strict onboarding score in status new.
func NewStrictOnboardingScore(code string, title string) *StrictOnboardingScore {
	return &StrictOnboardingScore{
		Code:         code,
		Title:        title,
		OwnerID:      "",
		Maximum:      0.0,
		Amount:       0.0,
		PackSize:     0,
		Ratio:        0.0,
		ReorderPoint: 0,
		Status:       StrictOnboardingScoreStatusNew,
	}
}

// StrictOnboardingScoreRule is a rule a strict onboarding score must pass. Check returns its problems, or
// none.
type StrictOnboardingScoreRule interface {
	Check(item *StrictOnboardingScore) []string
}

type StrictOnboardingScoreTitleLengthRule struct {
	MaxLength int
}

var _ StrictOnboardingScoreRule = (*StrictOnboardingScoreTitleLengthRule)(nil)

func (s *StrictOnboardingScoreTitleLengthRule) Check(item *StrictOnboardingScore) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictOnboardingScoreRequiredTitleRule struct {
	Message string
}

var _ StrictOnboardingScoreRule = (*StrictOnboardingScoreRequiredTitleRule)(nil)

func (s *StrictOnboardingScoreRequiredTitleRule) Check(item *StrictOnboardingScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictOnboardingScoreCodePrefixRule struct {
	Prefix string
}

var _ StrictOnboardingScoreRule = (*StrictOnboardingScoreCodePrefixRule)(nil)

func (s *StrictOnboardingScoreCodePrefixRule) Check(item *StrictOnboardingScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// StrictOnboardingScoreValidator runs every rule of a strict onboarding score.
type StrictOnboardingScoreValidator struct {
	Rules []StrictOnboardingScoreRule
}

func (s *StrictOnboardingScoreValidator) Validate(item *StrictOnboardingScore) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictOnboardingScoreValidator) RequireValid(item *StrictOnboardingScore) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictOnboardingScoreValidator) ValidateAll(items []*StrictOnboardingScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictOnboardingScoreValidator() *StrictOnboardingScoreValidator {
	return &StrictOnboardingScoreValidator{
		Rules: []StrictOnboardingScoreRule{
			&StrictOnboardingScoreTitleLengthRule{MaxLength: 255},
			&StrictOnboardingScoreRequiredTitleRule{Message: "strict onboarding score needs this field"},
			&StrictOnboardingScoreCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// StrictOnboardingScoreStore keeps strict onboarding scores by code.
type StrictOnboardingScoreStore interface {
	Find(code string) (*StrictOnboardingScore, bool)
	Save(item *StrictOnboardingScore)
	Remove(code string) bool
	List() []*StrictOnboardingScore
}

// MemoryStrictOnboardingScoreStore keeps records in memory, in the order they were first saved.
type MemoryStrictOnboardingScoreStore struct {
	Items map[string]*StrictOnboardingScore
	Order []string
}

var _ StrictOnboardingScoreStore = (*MemoryStrictOnboardingScoreStore)(nil)

func (m *MemoryStrictOnboardingScoreStore) Find(code string) (*StrictOnboardingScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictOnboardingScoreStore) Save(item *StrictOnboardingScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictOnboardingScoreStore) Remove(code string) bool {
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

func (m *MemoryStrictOnboardingScoreStore) List() []*StrictOnboardingScore {
	out := []*StrictOnboardingScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictOnboardingScoreStore() StrictOnboardingScoreStore {
	return &MemoryStrictOnboardingScoreStore{Items: map[string]*StrictOnboardingScore{}, Order: []string{}}
}

// CachedStrictOnboardingScoreStore serves reads from a short-lived cache in front of another store.
type CachedStrictOnboardingScoreStore struct {
	Inner  StrictOnboardingScoreStore
	Cache  *cache.TTLCache[*StrictOnboardingScore]
	Hits   int
	Misses int
}

var _ StrictOnboardingScoreStore = (*CachedStrictOnboardingScoreStore)(nil)

func (c *CachedStrictOnboardingScoreStore) Find(code string) (*StrictOnboardingScore, bool) {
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

func (c *CachedStrictOnboardingScoreStore) Save(item *StrictOnboardingScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictOnboardingScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictOnboardingScoreStore) List() []*StrictOnboardingScore {
	return c.Inner.List()
}

func NewCachedStrictOnboardingScoreStore(inner StrictOnboardingScoreStore, ttl int, clockValue clock.Clock) StrictOnboardingScoreStore {
	return &CachedStrictOnboardingScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictOnboardingScore](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictOnboardingScoreQuery selects strict onboarding scores. Empty fields match all.
type StrictOnboardingScoreQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (s *StrictOnboardingScoreQuery) Matches(item *StrictOnboardingScore) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Maximum < s.MinMaximum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictOnboardingScoreQuery) Apply(items []*StrictOnboardingScore) []*StrictOnboardingScore {
	matched := collections.Filter(items, func(candidate *StrictOnboardingScore) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictOnboardingScores(store StrictOnboardingScoreStore, query *StrictOnboardingScoreQuery) []*StrictOnboardingScore {
	return query.Apply(store.List())
}

// StrictOnboardingScoreAdjuster is one step of the strict onboarding score calculation.
type StrictOnboardingScoreAdjuster interface {
	Describe() string
	Adjust(item *StrictOnboardingScore, value float64) float64
}

type StrictOnboardingScoreRatioOffsetAdjuster struct {
	Weight float64
}

var _ StrictOnboardingScoreAdjuster = (*StrictOnboardingScoreRatioOffsetAdjuster)(nil)

func (s *StrictOnboardingScoreRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", s.Weight)
}

func (s *StrictOnboardingScoreRatioOffsetAdjuster) Adjust(item *StrictOnboardingScore, value float64) float64 {
	return value + item.Ratio*s.Weight
}

type TieredStrictOnboardingScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictOnboardingScoreAdjuster = (*TieredStrictOnboardingScoreAdjuster)(nil)

func (tsosa *TieredStrictOnboardingScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsosa.Bounds))
}

func (tsosa *TieredStrictOnboardingScoreAdjuster) Adjust(item *StrictOnboardingScore, value float64) float64 {
	for index := range len(tsosa.Bounds) {
		if value <= tsosa.Bounds[index] && index < len(tsosa.Rates) {
			return value * tsosa.Rates[index]
		}
	}
	return value
}

type CapStrictOnboardingScoreAdjuster struct {
	Cap float64
}

var _ StrictOnboardingScoreAdjuster = (*CapStrictOnboardingScoreAdjuster)(nil)

func (c *CapStrictOnboardingScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictOnboardingScoreAdjuster) Adjust(item *StrictOnboardingScore, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingStrictOnboardingScoreAdjuster struct {
	Step float64
}

var _ StrictOnboardingScoreAdjuster = (*RoundingStrictOnboardingScoreAdjuster)(nil)

func (r *RoundingStrictOnboardingScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictOnboardingScoreAdjuster) Adjust(item *StrictOnboardingScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumStrictOnboardingScoreAdjuster struct {
	Minimum float64
}

var _ StrictOnboardingScoreAdjuster = (*MinimumStrictOnboardingScoreAdjuster)(nil)

func (m *MinimumStrictOnboardingScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictOnboardingScoreAdjuster) Adjust(item *StrictOnboardingScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// StrictOnboardingScoreEngine runs the strict onboarding score steps in order and keeps a trace of each.
type StrictOnboardingScoreEngine struct {
	Steps   []StrictOnboardingScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictOnboardingScoreEngine) Run(item *StrictOnboardingScore) float64 {
	current := item.WeightedTotal()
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

func (s *StrictOnboardingScoreEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictOnboardingScoreEngine) EvaluateAll(items []*StrictOnboardingScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStrictOnboardingScoreEngine() *StrictOnboardingScoreEngine {
	return &StrictOnboardingScoreEngine{
		Steps: []StrictOnboardingScoreAdjuster{
			&StrictOnboardingScoreRatioOffsetAdjuster{Weight: 0.4},
			&TieredStrictOnboardingScoreAdjuster{
				Bounds: []float64{441.0, 4310.0, 6085.0, 9913.0},
				Rates:  []float64{1.08, 0.85, 0.94, 1.03},
			},
			&CapStrictOnboardingScoreAdjuster{Cap: 5103.0},
			&RoundingStrictOnboardingScoreAdjuster{Step: 0.05},
			&MinimumStrictOnboardingScoreAdjuster{Minimum: 7.0},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 96656.7,
	}
}

// StrictOnboardingScoreReport totals of strict onboarding scores by title.
type StrictOnboardingScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictOnboardingScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictOnboardingScoreReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildStrictOnboardingScoreReport(title string, items []*StrictOnboardingScore, clockValue clock.Clock) *StrictOnboardingScoreReport {
	groups := collections.GroupBy(items, func(entry *StrictOnboardingScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StrictOnboardingScore) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &StrictOnboardingScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeStrictOnboardingScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyStrictOnboardingScore names the band a strict onboarding score score falls in.
func ClassifyStrictOnboardingScore(score float64) string {
	if score < 2.4 {
		return "high"
	}
	if score < 80.9 {
		return "medium"
	}
	return "elevated"
}

// ProbeStrictOnboardingScore runs the default retry policy against a probe that succeeds late.
func ProbeStrictOnboardingScore() int {
	policy := retry.DefaultPolicy("strict-onboarding-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeStrictOnboardingScoreCode puts a strict onboarding score code in its canonical SOS- form.
func NormalizeStrictOnboardingScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SOS-") {
		return clean
	}
	return fmt.Sprintf("SOS-%v", strings.ReplaceAll(clean, " ", "-"))
}
