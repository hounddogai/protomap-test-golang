// Package variancebaseline holds the manual variance baseline records of ledgerops's variance work, and the
// rules, stores, and calculations around them.
package variancebaseline

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualVarianceBaselineStatus where a manual variance baseline is in its life cycle.
type ManualVarianceBaselineStatus string

const (
	ManualVarianceBaselineStatusIdle     ManualVarianceBaselineStatus = "idle"
	ManualVarianceBaselineStatusWarming  ManualVarianceBaselineStatus = "warming"
	ManualVarianceBaselineStatusReady    ManualVarianceBaselineStatus = "ready"
	ManualVarianceBaselineStatusDraining ManualVarianceBaselineStatus = "draining"
	ManualVarianceBaselineStatusStopped  ManualVarianceBaselineStatus = "stopped"
)

// ManualVarianceBaseline is one manual variance baseline, with what the planners need to act on it.
type ManualVarianceBaseline struct {
	Code       string
	Title      string
	Pinned     bool
	MarginRate float64
	StartsAt   int
	Source     string
	Capacity   int
	Maximum    float64
	OwnerID    string
	Status     ManualVarianceBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualVarianceBaseline) IsTerminal() bool {
	switch m.Status {
	case ManualVarianceBaselineStatusStopped:
		return true
	}
	return false
}

func (m *ManualVarianceBaseline) CanMoveTo(next ManualVarianceBaselineStatus) bool {
	switch m.Status {
	case ManualVarianceBaselineStatusIdle:
		switch next {
		case ManualVarianceBaselineStatusReady, ManualVarianceBaselineStatusStopped:
			return true
		}
		return false
	case ManualVarianceBaselineStatusWarming:
		switch next {
		case ManualVarianceBaselineStatusReady:
			return true
		}
		return false
	case ManualVarianceBaselineStatusReady:
		switch next {
		case ManualVarianceBaselineStatusDraining:
			return true
		}
		return false
	case ManualVarianceBaselineStatusDraining:
		switch next {
		case ManualVarianceBaselineStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (m *ManualVarianceBaseline) MoveTo(next ManualVarianceBaselineStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual variance baseline %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.StartsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualVarianceBaseline) Label() string {
	return fmt.Sprintf("%v %v", "manual variance baseline", m.Code)
}

func (m *ManualVarianceBaseline) NetVolume() float64 {
	return math.Round((m.Maximum+float64(m.Capacity))*100) / 100
}

func (m *ManualVarianceBaseline) Copy() *ManualVarianceBaseline {
	return &ManualVarianceBaseline{
		Code:       m.Code,
		Title:      m.Title,
		Pinned:     m.Pinned,
		MarginRate: m.MarginRate,
		StartsAt:   m.StartsAt,
		Source:     m.Source,
		Capacity:   m.Capacity,
		Maximum:    m.Maximum,
		OwnerID:    m.OwnerID,
		Status:     m.Status,
	}
}

func (m *ManualVarianceBaseline) GroupKey() string {
	return text.Normalize(m.Source)
}

// NewManualVarianceBaseline starts a manual variance baseline in status idle.
func NewManualVarianceBaseline(code string, title string) *ManualVarianceBaseline {
	return &ManualVarianceBaseline{
		Code:       code,
		Title:      title,
		Pinned:     false,
		MarginRate: 0.0,
		StartsAt:   0,
		Source:     "",
		Capacity:   0,
		Maximum:    0.0,
		OwnerID:    "",
		Status:     ManualVarianceBaselineStatusIdle,
	}
}

// ManualVarianceBaselineRule is a rule a manual variance baseline must pass. Check returns its problems, or
// none.
type ManualVarianceBaselineRule interface {
	Check(item *ManualVarianceBaseline) []string
}

type ManualVarianceBaselineTitleLengthRule struct {
	MaxLength int
}

var _ ManualVarianceBaselineRule = (*ManualVarianceBaselineTitleLengthRule)(nil)

func (m *ManualVarianceBaselineTitleLengthRule) Check(item *ManualVarianceBaseline) []string {
	size := len(item.Title)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualVarianceBaselineCodeLengthRule struct {
	MaxLength int
}

var _ ManualVarianceBaselineRule = (*ManualVarianceBaselineCodeLengthRule)(nil)

func (m *ManualVarianceBaselineCodeLengthRule) Check(item *ManualVarianceBaseline) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualVarianceBaselineRequiredOwnerIDRule struct {
	Message string
}

var _ ManualVarianceBaselineRule = (*ManualVarianceBaselineRequiredOwnerIDRule)(nil)

func (m *ManualVarianceBaselineRequiredOwnerIDRule) Check(item *ManualVarianceBaseline) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualVarianceBaselineAllowedOwnerIDRule struct {
	Allowed []string
}

var _ ManualVarianceBaselineRule = (*ManualVarianceBaselineAllowedOwnerIDRule)(nil)

func (m *ManualVarianceBaselineAllowedOwnerIDRule) Check(item *ManualVarianceBaseline) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is expired", item.OwnerID)}
	}
	return []string{}
}

type ManualVarianceBaselineRequiredSourceRule struct {
	Message string
}

var _ ManualVarianceBaselineRule = (*ManualVarianceBaselineRequiredSourceRule)(nil)

func (m *ManualVarianceBaselineRequiredSourceRule) Check(item *ManualVarianceBaseline) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualVarianceBaselineValidator runs every rule of a manual variance baseline.
type ManualVarianceBaselineValidator struct {
	Rules []ManualVarianceBaselineRule
}

func (m *ManualVarianceBaselineValidator) Validate(item *ManualVarianceBaseline) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualVarianceBaselineValidator) RequireValid(item *ManualVarianceBaseline) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualVarianceBaselineValidator) ValidateAll(items []*ManualVarianceBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualVarianceBaselineValidator() *ManualVarianceBaselineValidator {
	return &ManualVarianceBaselineValidator{
		Rules: []ManualVarianceBaselineRule{
			&ManualVarianceBaselineTitleLengthRule{MaxLength: 255},
			&ManualVarianceBaselineCodeLengthRule{MaxLength: 3600},
			&ManualVarianceBaselineRequiredOwnerIDRule{Message: "manual variance baseline needs an entry"},
			&ManualVarianceBaselineAllowedOwnerIDRule{Allowed: []string{"regional", "lenient", "fallback"}},
			&ManualVarianceBaselineRequiredSourceRule{Message: "manual variance baseline needs a value"},
		},
	}
}

// ManualVarianceBaselineStore keeps manual variance baselines by code.
type ManualVarianceBaselineStore interface {
	Find(code string) (*ManualVarianceBaseline, bool)
	Save(item *ManualVarianceBaseline)
	Remove(code string) bool
	List() []*ManualVarianceBaseline
}

// MemoryManualVarianceBaselineStore keeps records in memory, in the order they were first saved.
type MemoryManualVarianceBaselineStore struct {
	Items map[string]*ManualVarianceBaseline
	Order []string
}

var _ ManualVarianceBaselineStore = (*MemoryManualVarianceBaselineStore)(nil)

func (m *MemoryManualVarianceBaselineStore) Find(code string) (*ManualVarianceBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualVarianceBaselineStore) Save(item *ManualVarianceBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualVarianceBaselineStore) Remove(code string) bool {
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

func (m *MemoryManualVarianceBaselineStore) List() []*ManualVarianceBaseline {
	out := []*ManualVarianceBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualVarianceBaselineStore() ManualVarianceBaselineStore {
	return &MemoryManualVarianceBaselineStore{Items: map[string]*ManualVarianceBaseline{}, Order: []string{}}
}

// CachedManualVarianceBaselineStore serves reads from a short-lived cache in front of another store.
type CachedManualVarianceBaselineStore struct {
	Inner  ManualVarianceBaselineStore
	Cache  *cache.TTLCache[*ManualVarianceBaseline]
	Hits   int
	Misses int
}

var _ ManualVarianceBaselineStore = (*CachedManualVarianceBaselineStore)(nil)

func (c *CachedManualVarianceBaselineStore) Find(code string) (*ManualVarianceBaseline, bool) {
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

func (c *CachedManualVarianceBaselineStore) Save(item *ManualVarianceBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualVarianceBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualVarianceBaselineStore) List() []*ManualVarianceBaseline {
	return c.Inner.List()
}

func NewCachedManualVarianceBaselineStore(inner ManualVarianceBaselineStore, ttl int, clockValue clock.Clock) ManualVarianceBaselineStore {
	return &CachedManualVarianceBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualVarianceBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualVarianceBaselineQuery selects manual variance baselines. Empty fields match all.
type ManualVarianceBaselineQuery struct {
	Source      string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (m *ManualVarianceBaselineQuery) Matches(item *ManualVarianceBaseline) bool {
	if m.Source != "" && text.Normalize(item.Source) != text.Normalize(m.Source) {
		return false
	}
	if item.StartsAt < m.MinStartsAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualVarianceBaselineQuery) Apply(items []*ManualVarianceBaseline) []*ManualVarianceBaseline {
	matched := collections.Filter(items, func(candidate *ManualVarianceBaseline) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualVarianceBaselines(store ManualVarianceBaselineStore, query *ManualVarianceBaselineQuery) []*ManualVarianceBaseline {
	return query.Apply(store.List())
}

// ManualVarianceBaselineModifier is one step of the manual variance baseline calculation.
type ManualVarianceBaselineModifier interface {
	Describe() string
	Adjust(item *ManualVarianceBaseline, value float64) float64
}

type FlaggedManualVarianceBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualVarianceBaselineModifier = (*FlaggedManualVarianceBaselineAdjuster)(nil)

func (f *FlaggedManualVarianceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualVarianceBaselineAdjuster) Adjust(item *ManualVarianceBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingManualVarianceBaselineAdjuster struct {
	Step float64
}

var _ ManualVarianceBaselineModifier = (*RoundingManualVarianceBaselineAdjuster)(nil)

func (r *RoundingManualVarianceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualVarianceBaselineAdjuster) Adjust(item *ManualVarianceBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapManualVarianceBaselineAdjuster struct {
	Cap float64
}

var _ ManualVarianceBaselineModifier = (*CapManualVarianceBaselineAdjuster)(nil)

func (c *CapManualVarianceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualVarianceBaselineAdjuster) Adjust(item *ManualVarianceBaseline, value float64) float64 {
	return min(value, c.Cap)
}

// ManualVarianceBaselineEngine runs the manual variance baseline steps in order and keeps a trace of each.
type ManualVarianceBaselineEngine struct {
	Steps   []ManualVarianceBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualVarianceBaselineEngine) Evaluate(item *ManualVarianceBaseline) float64 {
	current := item.NetVolume()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualVarianceBaselineEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualVarianceBaselineEngine) EvaluateAll(items []*ManualVarianceBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualVarianceBaselineEngine(flagsValue *flags.Registry) *ManualVarianceBaselineEngine {
	return &ManualVarianceBaselineEngine{
		Steps: []ManualVarianceBaselineModifier{
			&FlaggedManualVarianceBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-variance-baseline-weighted",
				Percent: -7.5,
			},
			&RoundingManualVarianceBaselineAdjuster{Step: 0.25},
			&CapManualVarianceBaselineAdjuster{Cap: 37302.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 61525.3,
	}
}

// ManualVarianceBaselineReport totals of manual variance baselines by source.
type ManualVarianceBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualVarianceBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualVarianceBaselineReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"source", "count", "total", "share"})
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

func BuildManualVarianceBaselineReport(title string, items []*ManualVarianceBaseline, clockValue clock.Clock) *ManualVarianceBaselineReport {
	groups := collections.GroupBy(items, func(entry *ManualVarianceBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualVarianceBaseline) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualVarianceBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyManualVarianceBaseline names the band a manual variance baseline score falls in.
func ClassifyManualVarianceBaseline(score float64) string {
	if score < 7.3 {
		return "minimal"
	}
	if score < 27.1 {
		return "elevated"
	}
	return "high"
}

// ProbeManualVarianceBaseline runs the default retry policy against a probe that succeeds late.
func ProbeManualVarianceBaseline() int {
	policy := retry.DefaultPolicy("manual-variance-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualVarianceBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
