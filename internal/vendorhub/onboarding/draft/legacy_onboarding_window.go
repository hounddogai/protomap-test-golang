package draft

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

// LegacyOnboardingWindowStatus where a legacy onboarding window is in its life cycle.
type LegacyOnboardingWindowStatus string

const (
	LegacyOnboardingWindowStatusCreated   LegacyOnboardingWindowStatus = "created"
	LegacyOnboardingWindowStatusValidated LegacyOnboardingWindowStatus = "validated"
	LegacyOnboardingWindowStatusPublished LegacyOnboardingWindowStatus = "published"
	LegacyOnboardingWindowStatusRetired   LegacyOnboardingWindowStatus = "retired"
)

// LegacyOnboardingWindow is one legacy onboarding window, with what the planners need to act on it.
type LegacyOnboardingWindow struct {
	Code        string
	Name        string
	EndsAt      int
	Source      string
	Phone       string
	ExternalRef string
	UnitPrice   float64
	Limit       int
	Channel     string
	Status      LegacyOnboardingWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyOnboardingWindow) IsTerminal() bool {
	switch l.Status {
	case LegacyOnboardingWindowStatusRetired:
		return true
	}
	return false
}

func (l *LegacyOnboardingWindow) CanMoveTo(next LegacyOnboardingWindowStatus) bool {
	switch l.Status {
	case LegacyOnboardingWindowStatusCreated:
		switch next {
		case LegacyOnboardingWindowStatusValidated:
			return true
		}
		return false
	case LegacyOnboardingWindowStatusValidated:
		switch next {
		case LegacyOnboardingWindowStatusRetired:
			return true
		}
		return false
	case LegacyOnboardingWindowStatusPublished:
		switch next {
		case LegacyOnboardingWindowStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyOnboardingWindow) MoveTo(next LegacyOnboardingWindowStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy onboarding window %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyOnboardingWindow) Label() string {
	return fmt.Sprintf("%v %v", "legacy onboarding window", l.Code)
}

func (l *LegacyOnboardingWindow) WeightedValue() float64 {
	return math.Round(l.UnitPrice*float64(l.Limit)*100) / 100
}

func (l *LegacyOnboardingWindow) Copy() *LegacyOnboardingWindow {
	return &LegacyOnboardingWindow{
		Code:        l.Code,
		Name:        l.Name,
		EndsAt:      l.EndsAt,
		Source:      l.Source,
		Phone:       l.Phone,
		ExternalRef: l.ExternalRef,
		UnitPrice:   l.UnitPrice,
		Limit:       l.Limit,
		Channel:     l.Channel,
		Status:      l.Status,
	}
}

func (l *LegacyOnboardingWindow) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLegacyOnboardingWindow starts a legacy onboarding window in status created.
func NewLegacyOnboardingWindow(code string, name string) *LegacyOnboardingWindow {
	return &LegacyOnboardingWindow{
		Code:        code,
		Name:        name,
		EndsAt:      0,
		Source:      "",
		Phone:       "",
		ExternalRef: "",
		UnitPrice:   0.0,
		Limit:       0,
		Channel:     "",
		Status:      LegacyOnboardingWindowStatusCreated,
	}
}

// LegacyOnboardingWindowRule is a rule a legacy onboarding window must pass. Check returns its problems, or
// none.
type LegacyOnboardingWindowRule interface {
	Check(item *LegacyOnboardingWindow) []string
}

type LegacyOnboardingWindowNameLengthRule struct {
	MaxLength int
}

var _ LegacyOnboardingWindowRule = (*LegacyOnboardingWindowNameLengthRule)(nil)

func (l *LegacyOnboardingWindowNameLengthRule) Check(item *LegacyOnboardingWindow) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyOnboardingWindowAllowedPhoneRule struct {
	Allowed []string
}

var _ LegacyOnboardingWindowRule = (*LegacyOnboardingWindowAllowedPhoneRule)(nil)

func (l *LegacyOnboardingWindowAllowedPhoneRule) Check(item *LegacyOnboardingWindow) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is out of range", item.Phone)}
	}
	return []string{}
}

type LegacyOnboardingWindowRequiredPhoneRule struct {
	Message string
}

var _ LegacyOnboardingWindowRule = (*LegacyOnboardingWindowRequiredPhoneRule)(nil)

func (l *LegacyOnboardingWindowRequiredPhoneRule) Check(item *LegacyOnboardingWindow) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyOnboardingWindowRequiredNameRule struct {
	Message string
}

var _ LegacyOnboardingWindowRule = (*LegacyOnboardingWindowRequiredNameRule)(nil)

func (l *LegacyOnboardingWindowRequiredNameRule) Check(item *LegacyOnboardingWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyOnboardingWindowPhoneLengthRule struct {
	MaxLength int
}

var _ LegacyOnboardingWindowRule = (*LegacyOnboardingWindowPhoneLengthRule)(nil)

func (l *LegacyOnboardingWindowPhoneLengthRule) Check(item *LegacyOnboardingWindow) []string {
	size := len(item.Phone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyOnboardingWindowRequiredSourceRule struct {
	Message string
}

var _ LegacyOnboardingWindowRule = (*LegacyOnboardingWindowRequiredSourceRule)(nil)

func (l *LegacyOnboardingWindowRequiredSourceRule) Check(item *LegacyOnboardingWindow) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyOnboardingWindowValidator runs every rule of a legacy onboarding window.
type LegacyOnboardingWindowValidator struct {
	Rules []LegacyOnboardingWindowRule
}

func (l *LegacyOnboardingWindowValidator) Validate(item *LegacyOnboardingWindow) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyOnboardingWindowValidator) RequireValid(item *LegacyOnboardingWindow) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyOnboardingWindowValidator) ValidateAll(items []*LegacyOnboardingWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyOnboardingWindowValidator() *LegacyOnboardingWindowValidator {
	return &LegacyOnboardingWindowValidator{
		Rules: []LegacyOnboardingWindowRule{
			&LegacyOnboardingWindowNameLengthRule{MaxLength: 32},
			&LegacyOnboardingWindowAllowedPhoneRule{Allowed: []string{"tiered", "regional"}},
			&LegacyOnboardingWindowRequiredPhoneRule{Message: "legacy onboarding window needs a value"},
			&LegacyOnboardingWindowRequiredNameRule{Message: "legacy onboarding window needs a value"},
			&LegacyOnboardingWindowPhoneLengthRule{MaxLength: 64},
			&LegacyOnboardingWindowRequiredSourceRule{Message: "legacy onboarding window needs this field"},
		},
	}
}

// LegacyOnboardingWindowStore keeps legacy onboarding windows by code.
type LegacyOnboardingWindowStore interface {
	Find(code string) (*LegacyOnboardingWindow, bool)
	Save(item *LegacyOnboardingWindow)
	Remove(code string) bool
	List() []*LegacyOnboardingWindow
}

// MemoryLegacyOnboardingWindowStore keeps records in memory, in the order they were first saved.
type MemoryLegacyOnboardingWindowStore struct {
	Items map[string]*LegacyOnboardingWindow
	Order []string
}

var _ LegacyOnboardingWindowStore = (*MemoryLegacyOnboardingWindowStore)(nil)

func (m *MemoryLegacyOnboardingWindowStore) Find(code string) (*LegacyOnboardingWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyOnboardingWindowStore) Save(item *LegacyOnboardingWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyOnboardingWindowStore) Remove(code string) bool {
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

func (m *MemoryLegacyOnboardingWindowStore) List() []*LegacyOnboardingWindow {
	out := []*LegacyOnboardingWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyOnboardingWindowStore() LegacyOnboardingWindowStore {
	return &MemoryLegacyOnboardingWindowStore{Items: map[string]*LegacyOnboardingWindow{}, Order: []string{}}
}

// CachedLegacyOnboardingWindowStore serves reads from a short-lived cache in front of another store.
type CachedLegacyOnboardingWindowStore struct {
	Inner  LegacyOnboardingWindowStore
	Cache  *cache.TTLCache[*LegacyOnboardingWindow]
	Hits   int
	Misses int
}

var _ LegacyOnboardingWindowStore = (*CachedLegacyOnboardingWindowStore)(nil)

func (c *CachedLegacyOnboardingWindowStore) Find(code string) (*LegacyOnboardingWindow, bool) {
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

func (c *CachedLegacyOnboardingWindowStore) Save(item *LegacyOnboardingWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyOnboardingWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyOnboardingWindowStore) List() []*LegacyOnboardingWindow {
	return c.Inner.List()
}

func NewCachedLegacyOnboardingWindowStore(inner LegacyOnboardingWindowStore, ttl int, clockValue clock.Clock) LegacyOnboardingWindowStore {
	return &CachedLegacyOnboardingWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyOnboardingWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyOnboardingWindowQuery selects legacy onboarding windows. Empty fields match all.
type LegacyOnboardingWindowQuery struct {
	Source   string
	MinLimit int
	Statuses []string
	Limit    int
}

func (l *LegacyOnboardingWindowQuery) Matches(item *LegacyOnboardingWindow) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.Limit < l.MinLimit {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyOnboardingWindowQuery) Apply(items []*LegacyOnboardingWindow) []*LegacyOnboardingWindow {
	matched := collections.Filter(items, func(candidate *LegacyOnboardingWindow) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyOnboardingWindows(store LegacyOnboardingWindowStore, query *LegacyOnboardingWindowQuery) []*LegacyOnboardingWindow {
	return query.Apply(store.List())
}

// LegacyOnboardingWindowFactor is one step of the legacy onboarding window calculation.
type LegacyOnboardingWindowFactor interface {
	Describe() string
	Adjust(item *LegacyOnboardingWindow, value float64) float64
}

type FlaggedLegacyOnboardingWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyOnboardingWindowFactor = (*FlaggedLegacyOnboardingWindowAdjuster)(nil)

func (f *FlaggedLegacyOnboardingWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyOnboardingWindowAdjuster) Adjust(item *LegacyOnboardingWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LegacyOnboardingWindowUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ LegacyOnboardingWindowFactor = (*LegacyOnboardingWindowUnitPriceOffsetAdjuster)(nil)

func (l *LegacyOnboardingWindowUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", l.Weight)
}

func (l *LegacyOnboardingWindowUnitPriceOffsetAdjuster) Adjust(item *LegacyOnboardingWindow, value float64) float64 {
	return value + item.UnitPrice*l.Weight
}

type MinimumLegacyOnboardingWindowAdjuster struct {
	Minimum float64
}

var _ LegacyOnboardingWindowFactor = (*MinimumLegacyOnboardingWindowAdjuster)(nil)

func (m *MinimumLegacyOnboardingWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyOnboardingWindowAdjuster) Adjust(item *LegacyOnboardingWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LegacyOnboardingWindowEngine runs the legacy onboarding window steps in order and keeps a trace of each.
type LegacyOnboardingWindowEngine struct {
	Steps   []LegacyOnboardingWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyOnboardingWindowEngine) Run(item *LegacyOnboardingWindow) float64 {
	current := item.WeightedValue()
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

func (l *LegacyOnboardingWindowEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyOnboardingWindowEngine) EvaluateAll(items []*LegacyOnboardingWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLegacyOnboardingWindowEngine(flagsValue *flags.Registry) *LegacyOnboardingWindowEngine {
	return &LegacyOnboardingWindowEngine{
		Steps: []LegacyOnboardingWindowFactor{
			&FlaggedLegacyOnboardingWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-onboarding-window-capped",
				Percent: 8.9,
			},
			&LegacyOnboardingWindowUnitPriceOffsetAdjuster{Weight: 1.78},
			&MinimumLegacyOnboardingWindowAdjuster{Minimum: 31.6},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 33645.1,
	}
}

// LegacyOnboardingWindowReport totals of legacy onboarding windows by source.
type LegacyOnboardingWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyOnboardingWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyOnboardingWindowReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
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

func BuildLegacyOnboardingWindowReport(title string, items []*LegacyOnboardingWindow, clockValue clock.Clock) *LegacyOnboardingWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &LegacyOnboardingWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeLegacyOnboardingWindow runs the default retry policy against a probe that succeeds late.
func ProbeLegacyOnboardingWindow() int {
	policy := retry.DefaultPolicy("legacy-onboarding-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeLegacyOnboardingWindowCode puts a legacy onboarding window code in its canonical LOW- form.
func NormalizeLegacyOnboardingWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LOW-") {
		return clean
	}
	return fmt.Sprintf("LOW-%v", strings.ReplaceAll(clean, " ", "-"))
}
