// Package notice holds the localization notice records of assortment's localization work, and the rules,
// stores, and calculations around them.
package notice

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

// LocalizationNoticeStatus where a localization notice is in its life cycle.
type LocalizationNoticeStatus string

const (
	LocalizationNoticeStatusRequested LocalizationNoticeStatus = "requested"
	LocalizationNoticeStatusGranted   LocalizationNoticeStatus = "granted"
	LocalizationNoticeStatusRevoked   LocalizationNoticeStatus = "revoked"
	LocalizationNoticeStatusExpired   LocalizationNoticeStatus = "expired"
)

// LocalizationNotice is one localization notice, with what the planners need to act on it.
type LocalizationNotice struct {
	Code         string
	Label        string
	ShelfCode    string
	Sequence     int
	Rate         float64
	Maximum      float64
	LeadTimeDays int
	Archived     bool
	Channel      string
	Status       LocalizationNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationNotice) IsTerminal() bool {
	switch l.Status {
	case LocalizationNoticeStatusExpired:
		return true
	}
	return false
}

func (l *LocalizationNotice) CanMoveTo(next LocalizationNoticeStatus) bool {
	switch l.Status {
	case LocalizationNoticeStatusRequested:
		switch next {
		case LocalizationNoticeStatusRevoked, LocalizationNoticeStatusExpired:
			return true
		}
		return false
	case LocalizationNoticeStatusGranted:
		switch next {
		case LocalizationNoticeStatusRevoked, LocalizationNoticeStatusExpired:
			return true
		}
		return false
	case LocalizationNoticeStatusRevoked:
		switch next {
		case LocalizationNoticeStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationNotice) MoveTo(next LocalizationNoticeStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization notice %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationNotice) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *LocalizationNotice) EffectiveValue() float64 {
	return math.Round((float64(l.Sequence)-l.Rate)*100) / 100
}

func (l *LocalizationNotice) Copy() *LocalizationNotice {
	return &LocalizationNotice{
		Code:         l.Code,
		Label:        l.Label,
		ShelfCode:    l.ShelfCode,
		Sequence:     l.Sequence,
		Rate:         l.Rate,
		Maximum:      l.Maximum,
		LeadTimeDays: l.LeadTimeDays,
		Archived:     l.Archived,
		Channel:      l.Channel,
		Status:       l.Status,
	}
}

func (l *LocalizationNotice) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLocalizationNotice starts a localization notice in status requested.
func NewLocalizationNotice(code string, label string) *LocalizationNotice {
	return &LocalizationNotice{
		Code:         code,
		Label:        label,
		ShelfCode:    "",
		Sequence:     0,
		Rate:         0.0,
		Maximum:      0.0,
		LeadTimeDays: 0,
		Archived:     false,
		Channel:      "",
		Status:       LocalizationNoticeStatusRequested,
	}
}

// LocalizationNoticeRule is a rule a localization notice must pass. Check returns its problems, or none.
type LocalizationNoticeRule interface {
	Check(item *LocalizationNotice) []string
}

type LocalizationNoticeRateRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationNoticeRule = (*LocalizationNoticeRateRangeRule)(nil)

func (l *LocalizationNoticeRateRangeRule) Check(item *LocalizationNotice) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationNoticeRequiredChannelRule struct {
	Message string
}

var _ LocalizationNoticeRule = (*LocalizationNoticeRequiredChannelRule)(nil)

func (l *LocalizationNoticeRequiredChannelRule) Check(item *LocalizationNotice) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationNoticeLabelLengthRule struct {
	MaxLength int
}

var _ LocalizationNoticeRule = (*LocalizationNoticeLabelLengthRule)(nil)

func (l *LocalizationNoticeLabelLengthRule) Check(item *LocalizationNotice) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationNoticeSequenceRangeRule struct {
	Min int
	Max int
}

var _ LocalizationNoticeRule = (*LocalizationNoticeSequenceRangeRule)(nil)

func (l *LocalizationNoticeSequenceRangeRule) Check(item *LocalizationNotice) []string {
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

type LocalizationNoticeShelfCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationNoticeRule = (*LocalizationNoticeShelfCodeLengthRule)(nil)

func (l *LocalizationNoticeShelfCodeLengthRule) Check(item *LocalizationNotice) []string {
	size := len(item.ShelfCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationNoticeValidator runs every rule of a localization notice.
type LocalizationNoticeValidator struct {
	Rules []LocalizationNoticeRule
}

func (l *LocalizationNoticeValidator) Validate(item *LocalizationNotice) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationNoticeValidator) RequireValid(item *LocalizationNotice) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationNoticeValidator) ValidateAll(items []*LocalizationNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationNoticeValidator() *LocalizationNoticeValidator {
	return &LocalizationNoticeValidator{
		Rules: []LocalizationNoticeRule{
			&LocalizationNoticeRateRangeRule{Min: 5.8, Max: 1123.4},
			&LocalizationNoticeRequiredChannelRule{Message: "localization notice needs this field"},
			&LocalizationNoticeLabelLengthRule{MaxLength: 255},
			&LocalizationNoticeSequenceRangeRule{Min: 3600, Max: 86400},
			&LocalizationNoticeShelfCodeLengthRule{MaxLength: 80},
		},
	}
}

// LocalizationNoticeStore keeps localization notices by code.
type LocalizationNoticeStore interface {
	Find(code string) (*LocalizationNotice, bool)
	Save(item *LocalizationNotice)
	Remove(code string) bool
	List() []*LocalizationNotice
}

// MemoryLocalizationNoticeStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationNoticeStore struct {
	Items map[string]*LocalizationNotice
	Order []string
}

var _ LocalizationNoticeStore = (*MemoryLocalizationNoticeStore)(nil)

func (m *MemoryLocalizationNoticeStore) Find(code string) (*LocalizationNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationNoticeStore) Save(item *LocalizationNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationNoticeStore) Remove(code string) bool {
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

func (m *MemoryLocalizationNoticeStore) List() []*LocalizationNotice {
	out := []*LocalizationNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationNoticeStore() LocalizationNoticeStore {
	return &MemoryLocalizationNoticeStore{Items: map[string]*LocalizationNotice{}, Order: []string{}}
}

// CachedLocalizationNoticeStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationNoticeStore struct {
	Inner  LocalizationNoticeStore
	Cache  *cache.TTLCache[*LocalizationNotice]
	Hits   int
	Misses int
}

var _ LocalizationNoticeStore = (*CachedLocalizationNoticeStore)(nil)

func (c *CachedLocalizationNoticeStore) Find(code string) (*LocalizationNotice, bool) {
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

func (c *CachedLocalizationNoticeStore) Save(item *LocalizationNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationNoticeStore) List() []*LocalizationNotice {
	return c.Inner.List()
}

func NewCachedLocalizationNoticeStore(inner LocalizationNoticeStore, ttl int, clockValue clock.Clock) LocalizationNoticeStore {
	return &CachedLocalizationNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationNotice](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationNoticeQuery selects localization notices. Empty fields match all.
type LocalizationNoticeQuery struct {
	Channel     string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (l *LocalizationNoticeQuery) Matches(item *LocalizationNotice) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Sequence < l.MinSequence {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationNoticeQuery) Apply(items []*LocalizationNotice) []*LocalizationNotice {
	matched := collections.Filter(items, func(candidate *LocalizationNotice) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationNotices(store LocalizationNoticeStore, query *LocalizationNoticeQuery) []*LocalizationNotice {
	return query.Apply(store.List())
}

// LocalizationNoticeFactor is one step of the localization notice calculation.
type LocalizationNoticeFactor interface {
	Describe() string
	Adjust(item *LocalizationNotice, value float64) float64
}

type FlaggedLocalizationNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationNoticeFactor = (*FlaggedLocalizationNoticeAdjuster)(nil)

func (f *FlaggedLocalizationNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationNoticeAdjuster) Adjust(item *LocalizationNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentLocalizationNoticeAdjuster struct {
	Percent float64
}

var _ LocalizationNoticeFactor = (*PercentLocalizationNoticeAdjuster)(nil)

func (p *PercentLocalizationNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationNoticeAdjuster) Adjust(item *LocalizationNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingLocalizationNoticeAdjuster struct {
	Step float64
}

var _ LocalizationNoticeFactor = (*RoundingLocalizationNoticeAdjuster)(nil)

func (r *RoundingLocalizationNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLocalizationNoticeAdjuster) Adjust(item *LocalizationNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LocalizationNoticeSequenceOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationNoticeFactor = (*LocalizationNoticeSequenceOffsetAdjuster)(nil)

func (l *LocalizationNoticeSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", l.Weight)
}

func (l *LocalizationNoticeSequenceOffsetAdjuster) Adjust(item *LocalizationNotice, value float64) float64 {
	return value + float64(item.Sequence)*l.Weight
}

type MinimumLocalizationNoticeAdjuster struct {
	Minimum float64
}

var _ LocalizationNoticeFactor = (*MinimumLocalizationNoticeAdjuster)(nil)

func (m *MinimumLocalizationNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationNoticeAdjuster) Adjust(item *LocalizationNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LocalizationNoticeEngine runs the localization notice steps in order and keeps a trace of each.
type LocalizationNoticeEngine struct {
	Steps   []LocalizationNoticeFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationNoticeEngine) Evaluate(item *LocalizationNotice) float64 {
	current := item.EffectiveValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationNoticeEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationNoticeEngine) EvaluateAll(items []*LocalizationNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLocalizationNoticeEngine(flagsValue *flags.Registry) *LocalizationNoticeEngine {
	return &LocalizationNoticeEngine{
		Steps: []LocalizationNoticeFactor{
			&FlaggedLocalizationNoticeAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-notice-batched",
				Percent: -4.1,
			},
			&PercentLocalizationNoticeAdjuster{Percent: -1.3},
			&RoundingLocalizationNoticeAdjuster{Step: 0.5},
			&LocalizationNoticeSequenceOffsetAdjuster{Weight: 0.21},
			&MinimumLocalizationNoticeAdjuster{Minimum: 27.1},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 60830.1,
	}
}

// LocalizationNoticeReport totals of localization notices by channel.
type LocalizationNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationNoticeReport) Render() string {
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

func BuildLocalizationNoticeReport(title string, items []*LocalizationNotice, clockValue clock.Clock) *LocalizationNoticeReport {
	groups := collections.GroupBy(items, func(entry *LocalizationNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LocalizationNotice) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LocalizationNoticeReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LocalizationNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeLocalizationNotice runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationNotice() int {
	policy := retry.DefaultPolicy("localization-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeLocalizationNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LocalizationNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
