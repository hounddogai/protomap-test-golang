// Package snapshot holds the lenient click reserve snapshot records of omnichannel's click reserve work, and
// the rules, stores, and calculations around them.
package snapshot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientClickReserveSnapshotStatus where a lenient click reserve snapshot is in its life cycle.
type LenientClickReserveSnapshotStatus string

const (
	LenientClickReserveSnapshotStatusIdle     LenientClickReserveSnapshotStatus = "idle"
	LenientClickReserveSnapshotStatusWarming  LenientClickReserveSnapshotStatus = "warming"
	LenientClickReserveSnapshotStatusReady    LenientClickReserveSnapshotStatus = "ready"
	LenientClickReserveSnapshotStatusDraining LenientClickReserveSnapshotStatus = "draining"
	LenientClickReserveSnapshotStatusStopped  LenientClickReserveSnapshotStatus = "stopped"
)

// LenientClickReserveSnapshot is one lenient click reserve snapshot, with what the planners need to act on
// it.
type LenientClickReserveSnapshot struct {
	Code       string
	Name       string
	Source     string
	Region     string
	ExpiresAt  int
	Label      string
	GraceDays  int
	Title      string
	Visible    bool
	Locale     string
	MarginRate float64
	Status     LenientClickReserveSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientClickReserveSnapshot) IsTerminal() bool {
	switch l.Status {
	case LenientClickReserveSnapshotStatusStopped:
		return true
	}
	return false
}

func (l *LenientClickReserveSnapshot) CanMoveTo(next LenientClickReserveSnapshotStatus) bool {
	switch l.Status {
	case LenientClickReserveSnapshotStatusIdle:
		switch next {
		case LenientClickReserveSnapshotStatusDraining:
			return true
		}
		return false
	case LenientClickReserveSnapshotStatusWarming:
		switch next {
		case LenientClickReserveSnapshotStatusReady:
			return true
		}
		return false
	case LenientClickReserveSnapshotStatusReady:
		return next == LenientClickReserveSnapshotStatusStopped
	case LenientClickReserveSnapshotStatusDraining:
		return next == LenientClickReserveSnapshotStatusStopped
	}
	return false
}

func (l *LenientClickReserveSnapshot) MoveTo(next LenientClickReserveSnapshotStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient click reserve snapshot %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LenientClickReserveSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient click reserve snapshot", l.Code)
}

func (l *LenientClickReserveSnapshot) WeightedTotal() float64 {
	return math.Round(float64(l.ExpiresAt)*float64(l.GraceDays)*100) / 100
}

func (l *LenientClickReserveSnapshot) Copy() *LenientClickReserveSnapshot {
	return &LenientClickReserveSnapshot{
		Code:       l.Code,
		Name:       l.Name,
		Source:     l.Source,
		Region:     l.Region,
		ExpiresAt:  l.ExpiresAt,
		Label:      l.Label,
		GraceDays:  l.GraceDays,
		Title:      l.Title,
		Visible:    l.Visible,
		Locale:     l.Locale,
		MarginRate: l.MarginRate,
		Status:     l.Status,
	}
}

func (l *LenientClickReserveSnapshot) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientClickReserveSnapshot starts a lenient click reserve snapshot in status idle.
func NewLenientClickReserveSnapshot(code string, name string) *LenientClickReserveSnapshot {
	return &LenientClickReserveSnapshot{
		Code:       code,
		Name:       name,
		Source:     "",
		Region:     "",
		ExpiresAt:  0,
		Label:      "",
		GraceDays:  0,
		Title:      "",
		Visible:    false,
		Locale:     "",
		MarginRate: 0.0,
		Status:     LenientClickReserveSnapshotStatusIdle,
	}
}

// LenientClickReserveSnapshotRule is a rule a lenient click reserve snapshot must pass. Check returns its
// problems, or none.
type LenientClickReserveSnapshotRule interface {
	Check(item *LenientClickReserveSnapshot) []string
}

type LenientClickReserveSnapshotAllowedCodeRule struct {
	Allowed []string
}

var _ LenientClickReserveSnapshotRule = (*LenientClickReserveSnapshotAllowedCodeRule)(nil)

func (l *LenientClickReserveSnapshotAllowedCodeRule) Check(item *LenientClickReserveSnapshot) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type LenientClickReserveSnapshotMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientClickReserveSnapshotRule = (*LenientClickReserveSnapshotMarginRateRangeRule)(nil)

func (l *LenientClickReserveSnapshotMarginRateRangeRule) Check(item *LenientClickReserveSnapshot) []string {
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

type LenientClickReserveSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ LenientClickReserveSnapshotRule = (*LenientClickReserveSnapshotCodeLengthRule)(nil)

func (l *LenientClickReserveSnapshotCodeLengthRule) Check(item *LenientClickReserveSnapshot) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LenientClickReserveSnapshotValidator runs every rule of a lenient click reserve snapshot.
type LenientClickReserveSnapshotValidator struct {
	Rules []LenientClickReserveSnapshotRule
}

func (l *LenientClickReserveSnapshotValidator) Validate(item *LenientClickReserveSnapshot) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientClickReserveSnapshotValidator) RequireValid(item *LenientClickReserveSnapshot) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientClickReserveSnapshotValidator) ValidateAll(items []*LenientClickReserveSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientClickReserveSnapshotValidator() *LenientClickReserveSnapshotValidator {
	return &LenientClickReserveSnapshotValidator{
		Rules: []LenientClickReserveSnapshotRule{
			&LenientClickReserveSnapshotAllowedCodeRule{Allowed: []string{"tiered"}},
			&LenientClickReserveSnapshotMarginRateRangeRule{Min: 4.6, Max: 1059.4},
			&LenientClickReserveSnapshotCodeLengthRule{MaxLength: 32},
		},
	}
}

// LenientClickReserveSnapshotStore keeps lenient click reserve snapshots by code.
type LenientClickReserveSnapshotStore interface {
	Find(code string) (*LenientClickReserveSnapshot, bool)
	Save(item *LenientClickReserveSnapshot)
	Remove(code string) bool
	List() []*LenientClickReserveSnapshot
}

// MemoryLenientClickReserveSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryLenientClickReserveSnapshotStore struct {
	Items map[string]*LenientClickReserveSnapshot
	Order []string
}

var _ LenientClickReserveSnapshotStore = (*MemoryLenientClickReserveSnapshotStore)(nil)

func (m *MemoryLenientClickReserveSnapshotStore) Find(code string) (*LenientClickReserveSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientClickReserveSnapshotStore) Save(item *LenientClickReserveSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientClickReserveSnapshotStore) Remove(code string) bool {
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

func (m *MemoryLenientClickReserveSnapshotStore) List() []*LenientClickReserveSnapshot {
	out := []*LenientClickReserveSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientClickReserveSnapshotStore() LenientClickReserveSnapshotStore {
	return &MemoryLenientClickReserveSnapshotStore{
		Items: map[string]*LenientClickReserveSnapshot{},
		Order: []string{},
	}
}

// CachedLenientClickReserveSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedLenientClickReserveSnapshotStore struct {
	Inner  LenientClickReserveSnapshotStore
	Cache  *cache.TTLCache[*LenientClickReserveSnapshot]
	Hits   int
	Misses int
}

var _ LenientClickReserveSnapshotStore = (*CachedLenientClickReserveSnapshotStore)(nil)

func (c *CachedLenientClickReserveSnapshotStore) Find(code string) (*LenientClickReserveSnapshot, bool) {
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

func (c *CachedLenientClickReserveSnapshotStore) Save(item *LenientClickReserveSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientClickReserveSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientClickReserveSnapshotStore) List() []*LenientClickReserveSnapshot {
	return c.Inner.List()
}

func NewCachedLenientClickReserveSnapshotStore(inner LenientClickReserveSnapshotStore, ttl int, clockValue clock.Clock) LenientClickReserveSnapshotStore {
	return &CachedLenientClickReserveSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientClickReserveSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientClickReserveSnapshotQuery selects lenient click reserve snapshots. Empty fields match all.
type LenientClickReserveSnapshotQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (l *LenientClickReserveSnapshotQuery) Matches(item *LenientClickReserveSnapshot) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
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

func (l *LenientClickReserveSnapshotQuery) Apply(items []*LenientClickReserveSnapshot) []*LenientClickReserveSnapshot {
	matched := collections.Filter(items, func(candidate *LenientClickReserveSnapshot) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientClickReserveSnapshots(store LenientClickReserveSnapshotStore, query *LenientClickReserveSnapshotQuery) []*LenientClickReserveSnapshot {
	return query.Apply(store.List())
}

// LenientClickReserveSnapshotFactor is one step of the lenient click reserve snapshot calculation.
type LenientClickReserveSnapshotFactor interface {
	Describe() string
	Adjust(item *LenientClickReserveSnapshot, value float64) float64
}

type PercentLenientClickReserveSnapshotAdjuster struct {
	Percent float64
}

var _ LenientClickReserveSnapshotFactor = (*PercentLenientClickReserveSnapshotAdjuster)(nil)

func (p *PercentLenientClickReserveSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientClickReserveSnapshotAdjuster) Adjust(item *LenientClickReserveSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceLenientClickReserveSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ LenientClickReserveSnapshotFactor = (*SourceLenientClickReserveSnapshotAdjuster)(nil)

func (s *SourceLenientClickReserveSnapshotAdjuster) Describe() string {
	return "by source"
}

func (s *SourceLenientClickReserveSnapshotAdjuster) Adjust(item *LenientClickReserveSnapshot, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLenientClickReserveSnapshotAdjuster struct {
	Minimum float64
}

var _ LenientClickReserveSnapshotFactor = (*MinimumLenientClickReserveSnapshotAdjuster)(nil)

func (m *MinimumLenientClickReserveSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientClickReserveSnapshotAdjuster) Adjust(item *LenientClickReserveSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LenientClickReserveSnapshotEngine runs the lenient click reserve snapshot steps in order and keeps a trace
// of each.
type LenientClickReserveSnapshotEngine struct {
	Steps   []LenientClickReserveSnapshotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientClickReserveSnapshotEngine) Run(item *LenientClickReserveSnapshot) float64 {
	current := item.WeightedTotal()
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

func (l *LenientClickReserveSnapshotEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientClickReserveSnapshotEngine) EvaluateAll(items []*LenientClickReserveSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientClickReserveSnapshotEngine() *LenientClickReserveSnapshotEngine {
	return &LenientClickReserveSnapshotEngine{
		Steps: []LenientClickReserveSnapshotFactor{
			&PercentLenientClickReserveSnapshotAdjuster{Percent: -17.5},
			&SourceLenientClickReserveSnapshotAdjuster{Factors: map[string]float64{"online": 1.35}},
			&MinimumLenientClickReserveSnapshotAdjuster{Minimum: 18.3},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 35232.6,
	}
}

// LenientClickReserveSnapshotView how screens and exports show a lenient click reserve snapshot.
type LenientClickReserveSnapshotView struct {
	Code        string
	NameText    string
	SourceText  string
	Region      string
	ExpiresAt   string
	Label       string
	GraceDays   string
	TitleText   string
	VisibleText string
	Locale      string
	MarginRate  string
	StatusLabel string
}

func ToLenientClickReserveSnapshotView(item *LenientClickReserveSnapshot) *LenientClickReserveSnapshotView {
	return &LenientClickReserveSnapshotView{
		Code:        item.Code,
		NameText:    text.Truncate(item.Name, 80),
		SourceText:  item.Source,
		Region:      item.Region,
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Label:       text.Truncate(item.Label, 40),
		GraceDays:   strconv.Itoa(item.GraceDays),
		TitleText:   item.Title,
		VisibleText: fmt.Sprintf("%v", item.Visible),
		Locale:      item.Locale,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientClickReserveSnapshotViews(items []*LenientClickReserveSnapshot) []*LenientClickReserveSnapshotView {
	views := []*LenientClickReserveSnapshotView{}
	for _, item := range items {
		views = append(views, ToLenientClickReserveSnapshotView(item))
	}
	return views
}

func SumLenientClickReserveSnapshotView(view *LenientClickReserveSnapshotView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedGraceDays) + parsedMarginRate, nil
}

// ProbeLenientClickReserveSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeLenientClickReserveSnapshot() int {
	policy := retry.DefaultPolicy("lenient-click-reserve-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LenientClickReserveSnapshotBudgetFit counts how many amounts fit in a budget of 50478.0, in order.
func LenientClickReserveSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50478.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
