package draft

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

// LegacyCohortBaselineStatus where a legacy cohort baseline is in its life cycle.
type LegacyCohortBaselineStatus string

const (
	LegacyCohortBaselineStatusDraft     LegacyCohortBaselineStatus = "draft"
	LegacyCohortBaselineStatusPending   LegacyCohortBaselineStatus = "pending"
	LegacyCohortBaselineStatusActive    LegacyCohortBaselineStatus = "active"
	LegacyCohortBaselineStatusSuspended LegacyCohortBaselineStatus = "suspended"
	LegacyCohortBaselineStatusClosed    LegacyCohortBaselineStatus = "closed"
)

// LegacyCohortBaseline is the record of a legacy cohort baseline and its current status.
type LegacyCohortBaseline struct {
	Code     string
	Title    string
	Phone    string
	Channel  string
	Region   string
	Attempts int
	Score    float64
	Limit    int
	Status   LegacyCohortBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyCohortBaseline) IsTerminal() bool {
	switch l.Status {
	case LegacyCohortBaselineStatusClosed:
		return true
	}
	return false
}

func (l *LegacyCohortBaseline) CanMoveTo(next LegacyCohortBaselineStatus) bool {
	switch l.Status {
	case LegacyCohortBaselineStatusDraft:
		return next == LegacyCohortBaselineStatusActive
	case LegacyCohortBaselineStatusPending:
		switch next {
		case LegacyCohortBaselineStatusActive, LegacyCohortBaselineStatusSuspended:
			return true
		}
		return false
	case LegacyCohortBaselineStatusActive:
		switch next {
		case LegacyCohortBaselineStatusSuspended, LegacyCohortBaselineStatusClosed:
			return true
		}
		return false
	case LegacyCohortBaselineStatusSuspended:
		switch next {
		case LegacyCohortBaselineStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyCohortBaseline) MoveTo(next LegacyCohortBaselineStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy cohort baseline %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyCohortBaseline) Label() string {
	return fmt.Sprintf("%v %v", "legacy cohort baseline", l.Code)
}

func (l *LegacyCohortBaseline) EffectiveExposure() float64 {
	return math.Round(l.Score*float64(l.Limit)*100) / 100
}

func (l *LegacyCohortBaseline) Copy() *LegacyCohortBaseline {
	return &LegacyCohortBaseline{
		Code:     l.Code,
		Title:    l.Title,
		Phone:    l.Phone,
		Channel:  l.Channel,
		Region:   l.Region,
		Attempts: l.Attempts,
		Score:    l.Score,
		Limit:    l.Limit,
		Status:   l.Status,
	}
}

func (l *LegacyCohortBaseline) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyCohortBaseline starts a legacy cohort baseline in status draft.
func NewLegacyCohortBaseline(code string, title string) *LegacyCohortBaseline {
	return &LegacyCohortBaseline{
		Code:     code,
		Title:    title,
		Phone:    "",
		Channel:  "",
		Region:   "",
		Attempts: 0,
		Score:    0.0,
		Limit:    0,
		Status:   LegacyCohortBaselineStatusDraft,
	}
}

// LegacyCohortBaselineRule is a rule a legacy cohort baseline must pass. Check returns its problems, or none.
type LegacyCohortBaselineRule interface {
	Check(item *LegacyCohortBaseline) []string
}

type LegacyCohortBaselineRequiredChannelRule struct {
	Message string
}

var _ LegacyCohortBaselineRule = (*LegacyCohortBaselineRequiredChannelRule)(nil)

func (l *LegacyCohortBaselineRequiredChannelRule) Check(item *LegacyCohortBaseline) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCohortBaselineRequiredPhoneRule struct {
	Message string
}

var _ LegacyCohortBaselineRule = (*LegacyCohortBaselineRequiredPhoneRule)(nil)

func (l *LegacyCohortBaselineRequiredPhoneRule) Check(item *LegacyCohortBaseline) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCohortBaselineAttemptsRangeRule struct {
	Min int
	Max int
}

var _ LegacyCohortBaselineRule = (*LegacyCohortBaselineAttemptsRangeRule)(nil)

func (l *LegacyCohortBaselineAttemptsRangeRule) Check(item *LegacyCohortBaseline) []string {
	value := item.Attempts
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyCohortBaselineCodeLengthRule struct {
	MaxLength int
}

var _ LegacyCohortBaselineRule = (*LegacyCohortBaselineCodeLengthRule)(nil)

func (l *LegacyCohortBaselineCodeLengthRule) Check(item *LegacyCohortBaseline) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyCohortBaselineRequiredTitleRule struct {
	Message string
}

var _ LegacyCohortBaselineRule = (*LegacyCohortBaselineRequiredTitleRule)(nil)

func (l *LegacyCohortBaselineRequiredTitleRule) Check(item *LegacyCohortBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyCohortBaselineAllowedPhoneRule struct {
	Allowed []string
}

var _ LegacyCohortBaselineRule = (*LegacyCohortBaselineAllowedPhoneRule)(nil)

func (l *LegacyCohortBaselineAllowedPhoneRule) Check(item *LegacyCohortBaseline) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is stale", item.Phone)}
	}
	return []string{}
}

// LegacyCohortBaselineValidator runs every rule of a legacy cohort baseline.
type LegacyCohortBaselineValidator struct {
	Rules []LegacyCohortBaselineRule
}

func (l *LegacyCohortBaselineValidator) Validate(item *LegacyCohortBaseline) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyCohortBaselineValidator) RequireValid(item *LegacyCohortBaseline) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyCohortBaselineValidator) ValidateAll(items []*LegacyCohortBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyCohortBaselineValidator() *LegacyCohortBaselineValidator {
	return &LegacyCohortBaselineValidator{
		Rules: []LegacyCohortBaselineRule{
			&LegacyCohortBaselineRequiredChannelRule{Message: "legacy cohort baseline needs this field"},
			&LegacyCohortBaselineRequiredPhoneRule{Message: "legacy cohort baseline needs an entry"},
			&LegacyCohortBaselineAttemptsRangeRule{Min: 255, Max: 1000},
			&LegacyCohortBaselineCodeLengthRule{MaxLength: 120},
			&LegacyCohortBaselineRequiredTitleRule{Message: "legacy cohort baseline needs this field"},
			&LegacyCohortBaselineAllowedPhoneRule{Allowed: []string{"strict", "lenient"}},
		},
	}
}

// LegacyCohortBaselineStore keeps legacy cohort baselines by code.
type LegacyCohortBaselineStore interface {
	Find(code string) (*LegacyCohortBaseline, bool)
	Save(item *LegacyCohortBaseline)
	Remove(code string) bool
	List() []*LegacyCohortBaseline
}

// MemoryLegacyCohortBaselineStore keeps records in memory, in the order they were first saved.
type MemoryLegacyCohortBaselineStore struct {
	Items map[string]*LegacyCohortBaseline
	Order []string
}

var _ LegacyCohortBaselineStore = (*MemoryLegacyCohortBaselineStore)(nil)

func (m *MemoryLegacyCohortBaselineStore) Find(code string) (*LegacyCohortBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyCohortBaselineStore) Save(item *LegacyCohortBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyCohortBaselineStore) Remove(code string) bool {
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

func (m *MemoryLegacyCohortBaselineStore) List() []*LegacyCohortBaseline {
	out := []*LegacyCohortBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyCohortBaselineStore() LegacyCohortBaselineStore {
	return &MemoryLegacyCohortBaselineStore{Items: map[string]*LegacyCohortBaseline{}, Order: []string{}}
}

// CachedLegacyCohortBaselineStore serves reads from a short-lived cache in front of another store.
type CachedLegacyCohortBaselineStore struct {
	Inner  LegacyCohortBaselineStore
	Cache  *cache.TTLCache[*LegacyCohortBaseline]
	Hits   int
	Misses int
}

var _ LegacyCohortBaselineStore = (*CachedLegacyCohortBaselineStore)(nil)

func (c *CachedLegacyCohortBaselineStore) Find(code string) (*LegacyCohortBaseline, bool) {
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

func (c *CachedLegacyCohortBaselineStore) Save(item *LegacyCohortBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyCohortBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyCohortBaselineStore) List() []*LegacyCohortBaseline {
	return c.Inner.List()
}

func NewCachedLegacyCohortBaselineStore(inner LegacyCohortBaselineStore, ttl int, clockValue clock.Clock) LegacyCohortBaselineStore {
	return &CachedLegacyCohortBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyCohortBaseline](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyCohortBaselineQuery selects legacy cohort baselines. Empty fields match all.
type LegacyCohortBaselineQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *LegacyCohortBaselineQuery) Matches(item *LegacyCohortBaseline) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyCohortBaselineQuery) Apply(items []*LegacyCohortBaseline) []*LegacyCohortBaseline {
	matched := collections.Filter(items, func(candidate *LegacyCohortBaseline) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyCohortBaselines(store LegacyCohortBaselineStore, query *LegacyCohortBaselineQuery) []*LegacyCohortBaseline {
	return query.Apply(store.List())
}

// LegacyCohortBaselineAdjuster is one step of the legacy cohort baseline calculation.
type LegacyCohortBaselineAdjuster interface {
	Describe() string
	Adjust(item *LegacyCohortBaseline, value float64) float64
}

type FlaggedLegacyCohortBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyCohortBaselineAdjuster = (*FlaggedLegacyCohortBaselineAdjuster)(nil)

func (f *FlaggedLegacyCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyCohortBaselineAdjuster) Adjust(item *LegacyCohortBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingLegacyCohortBaselineAdjuster struct {
	Step float64
}

var _ LegacyCohortBaselineAdjuster = (*RoundingLegacyCohortBaselineAdjuster)(nil)

func (r *RoundingLegacyCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyCohortBaselineAdjuster) Adjust(item *LegacyCohortBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LegacyCohortBaselineScoreOffsetAdjuster struct {
	Weight float64
}

var _ LegacyCohortBaselineAdjuster = (*LegacyCohortBaselineScoreOffsetAdjuster)(nil)

func (l *LegacyCohortBaselineScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", l.Weight)
}

func (l *LegacyCohortBaselineScoreOffsetAdjuster) Adjust(item *LegacyCohortBaseline, value float64) float64 {
	return value + item.Score*l.Weight
}

type TieredLegacyCohortBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyCohortBaselineAdjuster = (*TieredLegacyCohortBaselineAdjuster)(nil)

func (tlcba *TieredLegacyCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlcba.Bounds))
}

func (tlcba *TieredLegacyCohortBaselineAdjuster) Adjust(item *LegacyCohortBaseline, value float64) float64 {
	for index := range len(tlcba.Bounds) {
		if value <= tlcba.Bounds[index] && index < len(tlcba.Rates) {
			return value * tlcba.Rates[index]
		}
	}
	return value
}

type CapLegacyCohortBaselineAdjuster struct {
	Cap float64
}

var _ LegacyCohortBaselineAdjuster = (*CapLegacyCohortBaselineAdjuster)(nil)

func (c *CapLegacyCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyCohortBaselineAdjuster) Adjust(item *LegacyCohortBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLegacyCohortBaselineAdjuster struct {
	Minimum float64
}

var _ LegacyCohortBaselineAdjuster = (*MinimumLegacyCohortBaselineAdjuster)(nil)

func (m *MinimumLegacyCohortBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyCohortBaselineAdjuster) Adjust(item *LegacyCohortBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LegacyCohortBaselineEngine runs the legacy cohort baseline steps in order and keeps a trace of each.
type LegacyCohortBaselineEngine struct {
	Steps   []LegacyCohortBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyCohortBaselineEngine) Price(item *LegacyCohortBaseline) float64 {
	current := item.EffectiveExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyCohortBaselineEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyCohortBaselineEngine) EvaluateAll(items []*LegacyCohortBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyCohortBaselineEngine(flagsValue *flags.Registry) *LegacyCohortBaselineEngine {
	return &LegacyCohortBaselineEngine{
		Steps: []LegacyCohortBaselineAdjuster{
			&FlaggedLegacyCohortBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-cohort-baseline-batched",
				Percent: -5.0,
			},
			&RoundingLegacyCohortBaselineAdjuster{Step: 0.1},
			&LegacyCohortBaselineScoreOffsetAdjuster{Weight: 1.78},
			&TieredLegacyCohortBaselineAdjuster{Bounds: []float64{4433.0, 5810.0}, Rates: []float64{0.85, 1.14}},
			&CapLegacyCohortBaselineAdjuster{Cap: 37633.0},
			&MinimumLegacyCohortBaselineAdjuster{Minimum: 8.8},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 60372.5,
	}
}

// LegacyCohortBaselineView how screens and exports show a legacy cohort baseline.
type LegacyCohortBaselineView struct {
	Code         string
	TitleText    string
	PhoneText    string
	ChannelText  string
	Region       string
	AttemptsText string
	Score        string
	LimitText    string
	StatusLabel  string
}

func ToLegacyCohortBaselineView(item *LegacyCohortBaseline) *LegacyCohortBaselineView {
	return &LegacyCohortBaselineView{
		Code:         text.Truncate(item.Code, 40),
		TitleText:    item.Title,
		PhoneText:    text.Truncate(item.Phone, 64),
		ChannelText:  item.Channel,
		Region:       text.Truncate(item.Region, 40),
		AttemptsText: strconv.Itoa(item.Attempts),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		LimitText:    strconv.Itoa(item.Limit),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyCohortBaselineViews(items []*LegacyCohortBaseline) []*LegacyCohortBaselineView {
	views := []*LegacyCohortBaselineView{}
	for _, item := range items {
		views = append(views, ToLegacyCohortBaselineView(item))
	}
	return views
}

func SumLegacyCohortBaselineView(view *LegacyCohortBaselineView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedAttempts) + parsedScore + float64(parsedLimit), nil
}

// LegacyCohortBaselineReport totals of legacy cohort baselines by channel.
type LegacyCohortBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyCohortBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyCohortBaselineReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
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

func BuildLegacyCohortBaselineReport(title string, items []*LegacyCohortBaseline, clockValue clock.Clock) *LegacyCohortBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &LegacyCohortBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeLegacyCohortBaseline runs the default retry policy against a probe that succeeds late.
func ProbeLegacyCohortBaseline() int {
	policy := retry.DefaultPolicy("legacy-cohort-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LegacyCohortBaselineBudgetFit counts how many amounts fit in a budget of 16664.0, in order.
func LegacyCohortBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16664.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLegacyCohortBaseline names the band a legacy cohort baseline score falls in.
func ClassifyLegacyCohortBaseline(score float64) string {
	if score < 35.9 {
		return "medium"
	}
	if score < 39.5 {
		return "minimal"
	}
	if score < 39.5 {
		return "elevated"
	}
	if score < 92.1 {
		return "high"
	}
	return "ok"
}

func MergeLegacyCohortBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
