package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyListingNoticeStatus where a legacy listing notice is in its life cycle.
type LegacyListingNoticeStatus string

const (
	LegacyListingNoticeStatusRequested LegacyListingNoticeStatus = "requested"
	LegacyListingNoticeStatusGranted   LegacyListingNoticeStatus = "granted"
	LegacyListingNoticeStatusRevoked   LegacyListingNoticeStatus = "revoked"
	LegacyListingNoticeStatusExpired   LegacyListingNoticeStatus = "expired"
)

// LegacyListingNotice is a legacy listing notice. Its code is unique within a tenant.
type LegacyListingNotice struct {
	Code            string
	Name            string
	DurationMinutes int
	Sequence        int
	Channel         string
	Cost            float64
	Attempts        int
	SKU             string
	Aisle           string
	Pinned          bool
	WindowDays      int
	Status          LegacyListingNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyListingNotice) IsTerminal() bool {
	switch l.Status {
	case LegacyListingNoticeStatusExpired:
		return true
	}
	return false
}

func (l *LegacyListingNotice) CanMoveTo(next LegacyListingNoticeStatus) bool {
	switch l.Status {
	case LegacyListingNoticeStatusRequested:
		return next == LegacyListingNoticeStatusGranted || next == LegacyListingNoticeStatusExpired
	case LegacyListingNoticeStatusGranted:
		switch next {
		case LegacyListingNoticeStatusExpired:
			return true
		}
		return false
	case LegacyListingNoticeStatusRevoked:
		return next == LegacyListingNoticeStatusExpired
	}
	return false
}

func (l *LegacyListingNotice) MoveTo(next LegacyListingNoticeStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy listing notice %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyListingNotice) Label() string {
	return fmt.Sprintf("%v %v", "legacy listing notice", l.Code)
}

func (l *LegacyListingNotice) ProjectedExposure() float64 {
	return math.Round(float64(l.Attempts)*float64(l.WindowDays)*100) / 100
}

func (l *LegacyListingNotice) Copy() *LegacyListingNotice {
	return &LegacyListingNotice{
		Code:            l.Code,
		Name:            l.Name,
		DurationMinutes: l.DurationMinutes,
		Sequence:        l.Sequence,
		Channel:         l.Channel,
		Cost:            l.Cost,
		Attempts:        l.Attempts,
		SKU:             l.SKU,
		Aisle:           l.Aisle,
		Pinned:          l.Pinned,
		WindowDays:      l.WindowDays,
		Status:          l.Status,
	}
}

func (l *LegacyListingNotice) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLegacyListingNotice starts a legacy listing notice in status requested.
func NewLegacyListingNotice(code string, name string) *LegacyListingNotice {
	return &LegacyListingNotice{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Sequence:        0,
		Channel:         "",
		Cost:            0.0,
		Attempts:        0,
		SKU:             "",
		Aisle:           "",
		Pinned:          false,
		WindowDays:      0,
		Status:          LegacyListingNoticeStatusRequested,
	}
}

// LegacyListingNoticeRule is a rule a legacy listing notice must pass. Check returns its problems, or none.
type LegacyListingNoticeRule interface {
	Check(item *LegacyListingNotice) []string
}

type LegacyListingNoticeRequiredCodeRule struct {
	Message string
}

var _ LegacyListingNoticeRule = (*LegacyListingNoticeRequiredCodeRule)(nil)

func (l *LegacyListingNoticeRequiredCodeRule) Check(item *LegacyListingNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyListingNoticeSequenceRangeRule struct {
	Min int
	Max int
}

var _ LegacyListingNoticeRule = (*LegacyListingNoticeSequenceRangeRule)(nil)

func (l *LegacyListingNoticeSequenceRangeRule) Check(item *LegacyListingNotice) []string {
	value := item.Sequence
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyListingNoticeChannelLengthRule struct {
	MaxLength int
}

var _ LegacyListingNoticeRule = (*LegacyListingNoticeChannelLengthRule)(nil)

func (l *LegacyListingNoticeChannelLengthRule) Check(item *LegacyListingNotice) []string {
	size := len(item.Channel)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyListingNoticeRequiredChannelRule struct {
	Message string
}

var _ LegacyListingNoticeRule = (*LegacyListingNoticeRequiredChannelRule)(nil)

func (l *LegacyListingNoticeRequiredChannelRule) Check(item *LegacyListingNotice) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyListingNoticeCodeLengthRule struct {
	MaxLength int
}

var _ LegacyListingNoticeRule = (*LegacyListingNoticeCodeLengthRule)(nil)

func (l *LegacyListingNoticeCodeLengthRule) Check(item *LegacyListingNotice) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyListingNoticeSKULengthRule struct {
	MaxLength int
}

var _ LegacyListingNoticeRule = (*LegacyListingNoticeSKULengthRule)(nil)

func (l *LegacyListingNoticeSKULengthRule) Check(item *LegacyListingNotice) []string {
	size := len(item.SKU)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyListingNoticeValidator runs every rule of a legacy listing notice.
type LegacyListingNoticeValidator struct {
	Rules []LegacyListingNoticeRule
}

func (l *LegacyListingNoticeValidator) Validate(item *LegacyListingNotice) []string {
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

func (l *LegacyListingNoticeValidator) RequireValid(item *LegacyListingNotice) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyListingNoticeValidator) ValidateAll(items []*LegacyListingNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyListingNoticeValidator() *LegacyListingNoticeValidator {
	return &LegacyListingNoticeValidator{
		Rules: []LegacyListingNoticeRule{
			&LegacyListingNoticeRequiredCodeRule{Message: "legacy listing notice needs a value"},
			&LegacyListingNoticeSequenceRangeRule{Min: 64, Max: 64},
			&LegacyListingNoticeChannelLengthRule{MaxLength: 16},
			&LegacyListingNoticeRequiredChannelRule{Message: "legacy listing notice needs an entry"},
			&LegacyListingNoticeCodeLengthRule{MaxLength: 16},
			&LegacyListingNoticeSKULengthRule{MaxLength: 64},
		},
	}
}

// LegacyListingNoticeStore keeps legacy listing notices by code.
type LegacyListingNoticeStore interface {
	Find(code string) (*LegacyListingNotice, bool)
	Save(item *LegacyListingNotice)
	Remove(code string) bool
	List() []*LegacyListingNotice
}

// MemoryLegacyListingNoticeStore keeps records in memory, in the order they were first saved.
type MemoryLegacyListingNoticeStore struct {
	Items map[string]*LegacyListingNotice
	Order []string
}

var _ LegacyListingNoticeStore = (*MemoryLegacyListingNoticeStore)(nil)

func (m *MemoryLegacyListingNoticeStore) Find(code string) (*LegacyListingNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyListingNoticeStore) Save(item *LegacyListingNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyListingNoticeStore) Remove(code string) bool {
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

func (m *MemoryLegacyListingNoticeStore) List() []*LegacyListingNotice {
	out := []*LegacyListingNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyListingNoticeStore() LegacyListingNoticeStore {
	return &MemoryLegacyListingNoticeStore{Items: map[string]*LegacyListingNotice{}, Order: []string{}}
}

// CachedLegacyListingNoticeStore serves reads from a short-lived cache in front of another store.
type CachedLegacyListingNoticeStore struct {
	Inner  LegacyListingNoticeStore
	Cache  *cache.TTLCache[*LegacyListingNotice]
	Hits   int
	Misses int
}

var _ LegacyListingNoticeStore = (*CachedLegacyListingNoticeStore)(nil)

func (c *CachedLegacyListingNoticeStore) Find(code string) (*LegacyListingNotice, bool) {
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

func (c *CachedLegacyListingNoticeStore) Save(item *LegacyListingNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyListingNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyListingNoticeStore) List() []*LegacyListingNotice {
	return c.Inner.List()
}

func NewCachedLegacyListingNoticeStore(inner LegacyListingNoticeStore, ttl int, clockValue clock.Clock) LegacyListingNoticeStore {
	return &CachedLegacyListingNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyListingNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyListingNoticeQuery selects legacy listing notices. Empty fields match all.
type LegacyListingNoticeQuery struct {
	Channel  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (l *LegacyListingNoticeQuery) Matches(item *LegacyListingNotice) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Cost < l.MinCost {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyListingNoticeQuery) Apply(items []*LegacyListingNotice) []*LegacyListingNotice {
	matched := collections.Filter(items, func(candidate *LegacyListingNotice) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyListingNotices(store LegacyListingNoticeStore, query *LegacyListingNoticeQuery) []*LegacyListingNotice {
	return query.Apply(store.List())
}

// LegacyListingNoticeFactor is one step of the legacy listing notice calculation.
type LegacyListingNoticeFactor interface {
	Describe() string
	Adjust(item *LegacyListingNotice, value float64) float64
}

type MinimumLegacyListingNoticeAdjuster struct {
	Minimum float64
}

var _ LegacyListingNoticeFactor = (*MinimumLegacyListingNoticeAdjuster)(nil)

func (m *MinimumLegacyListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyListingNoticeAdjuster) Adjust(item *LegacyListingNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedLegacyListingNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyListingNoticeFactor = (*FlaggedLegacyListingNoticeAdjuster)(nil)

func (f *FlaggedLegacyListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyListingNoticeAdjuster) Adjust(item *LegacyListingNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelLegacyListingNoticeAdjuster struct {
	Factors map[string]float64
}

var _ LegacyListingNoticeFactor = (*ChannelLegacyListingNoticeAdjuster)(nil)

func (c *ChannelLegacyListingNoticeAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelLegacyListingNoticeAdjuster) Adjust(item *LegacyListingNotice, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLegacyListingNoticeAdjuster struct {
	Percent float64
}

var _ LegacyListingNoticeFactor = (*PercentLegacyListingNoticeAdjuster)(nil)

func (p *PercentLegacyListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyListingNoticeAdjuster) Adjust(item *LegacyListingNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LegacyListingNoticeEngine runs the legacy listing notice steps in order and keeps a trace of each.
type LegacyListingNoticeEngine struct {
	Steps   []LegacyListingNoticeFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyListingNoticeEngine) Price(item *LegacyListingNotice) float64 {
	current := item.ProjectedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyListingNoticeEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyListingNoticeEngine) EvaluateAll(items []*LegacyListingNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyListingNoticeEngine(flagsValue *flags.Registry) *LegacyListingNoticeEngine {
	return &LegacyListingNoticeEngine{
		Steps: []LegacyListingNoticeFactor{
			&MinimumLegacyListingNoticeAdjuster{Minimum: 36.4},
			&FlaggedLegacyListingNoticeAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-listing-notice-fallback",
				Percent: 1.5,
			},
			&ChannelLegacyListingNoticeAdjuster{Factors: map[string]float64{"north": 0.81}},
			&PercentLegacyListingNoticeAdjuster{Percent: -17.4},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 15042.8,
	}
}

// LegacyListingNoticeManager moves legacy listing notices through their life cycle and keeps a journal of
// what it did.
type LegacyListingNoticeManager struct {
	Store     LegacyListingNoticeStore
	Validator *LegacyListingNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyListingNoticeEngine
}

func (l *LegacyListingNoticeManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyListingNoticeManager) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy listing notice %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyListingNoticeStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *LegacyListingNoticeManager) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy listing notice %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyListingNoticeStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *LegacyListingNoticeManager) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy listing notice %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyListingNoticeManager) ReviewStale(cutoff int) int {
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

func NewLegacyListingNoticeManager(store LegacyListingNoticeStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyListingNoticeManager {
	return &LegacyListingNoticeManager{
		Store:     store,
		Validator: DefaultLegacyListingNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyListingNoticeEngine(flagsValue),
	}
}

// NormalizeLegacyListingNoticeCode puts a legacy listing notice code in its canonical LLN- form.
func NormalizeLegacyListingNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LLN-") {
		return clean
	}
	return fmt.Sprintf("LLN-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyLegacyListingNotice names the band a legacy listing notice score falls in.
func ClassifyLegacyListingNotice(score float64) string {
	if score < 19.8 {
		return "minimal"
	}
	if score < 33.7 {
		return "low"
	}
	if score < 62.7 {
		return "high"
	}
	return "watch"
}

// ProbeLegacyListingNotice runs the default retry policy against a probe that succeeds late.
func ProbeLegacyListingNotice() int {
	policy := retry.DefaultPolicy("legacy-listing-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
