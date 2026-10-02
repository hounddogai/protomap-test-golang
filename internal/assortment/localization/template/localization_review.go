package template

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationReviewStatus where a localization review is in its life cycle.
type LocalizationReviewStatus string

const (
	LocalizationReviewStatusNew     LocalizationReviewStatus = "new"
	LocalizationReviewStatusQueued  LocalizationReviewStatus = "queued"
	LocalizationReviewStatusRunning LocalizationReviewStatus = "running"
	LocalizationReviewStatusDone    LocalizationReviewStatus = "done"
	LocalizationReviewStatusFailed  LocalizationReviewStatus = "failed"
)

// LocalizationReview is the record of a localization review and its current status.
type LocalizationReview struct {
	Code        string
	Name        string
	Locale      string
	PackSize    int
	EndsAt      int
	Priority    int
	Version     int
	ExternalRef string
	Segment     string
	Checksum    string
	Status      LocalizationReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationReview) IsTerminal() bool {
	switch l.Status {
	case LocalizationReviewStatusFailed:
		return true
	}
	return false
}

func (l *LocalizationReview) CanMoveTo(next LocalizationReviewStatus) bool {
	switch l.Status {
	case LocalizationReviewStatusNew:
		return next == LocalizationReviewStatusRunning
	case LocalizationReviewStatusQueued:
		return next == LocalizationReviewStatusRunning
	case LocalizationReviewStatusRunning:
		return next == LocalizationReviewStatusDone || next == LocalizationReviewStatusFailed
	case LocalizationReviewStatusDone:
		switch next {
		case LocalizationReviewStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationReview) MoveTo(next LocalizationReviewStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization review %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	l.Version += 1
	return nil
}

func (l *LocalizationReview) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LocalizationReview) EffectiveLoad() float64 {
	return math.Round((float64(l.PackSize)-float64(l.EndsAt))*100) / 100
}

func (l *LocalizationReview) Copy() *LocalizationReview {
	return &LocalizationReview{
		Code:        l.Code,
		Name:        l.Name,
		Locale:      l.Locale,
		PackSize:    l.PackSize,
		EndsAt:      l.EndsAt,
		Priority:    l.Priority,
		Version:     l.Version,
		ExternalRef: l.ExternalRef,
		Segment:     l.Segment,
		Checksum:    l.Checksum,
		Status:      l.Status,
	}
}

func (l *LocalizationReview) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewLocalizationReview starts a localization review in status new.
func NewLocalizationReview(code string, name string) *LocalizationReview {
	return &LocalizationReview{
		Code:        code,
		Name:        name,
		Locale:      "",
		PackSize:    0,
		EndsAt:      0,
		Priority:    0,
		Version:     0,
		ExternalRef: "",
		Segment:     "",
		Checksum:    "",
		Status:      LocalizationReviewStatusNew,
	}
}

// LocalizationReviewRule is a rule a localization review must pass. Check returns its problems, or none.
type LocalizationReviewRule interface {
	Check(item *LocalizationReview) []string
}

type LocalizationReviewEndsAtRangeRule struct {
	Min int
	Max int
}

var _ LocalizationReviewRule = (*LocalizationReviewEndsAtRangeRule)(nil)

func (l *LocalizationReviewEndsAtRangeRule) Check(item *LocalizationReview) []string {
	value := item.EndsAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationReviewRequiredNameRule struct {
	Message string
}

var _ LocalizationReviewRule = (*LocalizationReviewRequiredNameRule)(nil)

func (l *LocalizationReviewRequiredNameRule) Check(item *LocalizationReview) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationReviewPackSizeRangeRule struct {
	Min int
	Max int
}

var _ LocalizationReviewRule = (*LocalizationReviewPackSizeRangeRule)(nil)

func (l *LocalizationReviewPackSizeRangeRule) Check(item *LocalizationReview) []string {
	value := item.PackSize
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationReviewRequiredCodeRule struct {
	Message string
}

var _ LocalizationReviewRule = (*LocalizationReviewRequiredCodeRule)(nil)

func (l *LocalizationReviewRequiredCodeRule) Check(item *LocalizationReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationReviewLocaleLengthRule struct {
	MaxLength int
}

var _ LocalizationReviewRule = (*LocalizationReviewLocaleLengthRule)(nil)

func (l *LocalizationReviewLocaleLengthRule) Check(item *LocalizationReview) []string {
	size := len(item.Locale)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationReviewValidator runs every rule of a localization review.
type LocalizationReviewValidator struct {
	Rules []LocalizationReviewRule
}

func (l *LocalizationReviewValidator) Validate(item *LocalizationReview) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationReviewValidator) RequireValid(item *LocalizationReview) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationReviewValidator) ValidateAll(items []*LocalizationReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationReviewValidator() *LocalizationReviewValidator {
	return &LocalizationReviewValidator{
		Rules: []LocalizationReviewRule{
			&LocalizationReviewEndsAtRangeRule{Min: 120, Max: 255},
			&LocalizationReviewRequiredNameRule{Message: "localization review needs a value"},
			&LocalizationReviewPackSizeRangeRule{Min: 16, Max: 1000},
			&LocalizationReviewRequiredCodeRule{Message: "localization review needs an entry"},
			&LocalizationReviewLocaleLengthRule{MaxLength: 80},
		},
	}
}

// LocalizationReviewStore keeps localization reviews by code.
type LocalizationReviewStore interface {
	Find(code string) (*LocalizationReview, bool)
	Save(item *LocalizationReview)
	Remove(code string) bool
	List() []*LocalizationReview
}

// MemoryLocalizationReviewStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationReviewStore struct {
	Items map[string]*LocalizationReview
	Order []string
}

var _ LocalizationReviewStore = (*MemoryLocalizationReviewStore)(nil)

func (m *MemoryLocalizationReviewStore) Find(code string) (*LocalizationReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationReviewStore) Save(item *LocalizationReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationReviewStore) Remove(code string) bool {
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

func (m *MemoryLocalizationReviewStore) List() []*LocalizationReview {
	out := []*LocalizationReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationReviewStore() LocalizationReviewStore {
	return &MemoryLocalizationReviewStore{Items: map[string]*LocalizationReview{}, Order: []string{}}
}

// CachedLocalizationReviewStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationReviewStore struct {
	Inner  LocalizationReviewStore
	Cache  *cache.TTLCache[*LocalizationReview]
	Hits   int
	Misses int
}

var _ LocalizationReviewStore = (*CachedLocalizationReviewStore)(nil)

func (c *CachedLocalizationReviewStore) Find(code string) (*LocalizationReview, bool) {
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

func (c *CachedLocalizationReviewStore) Save(item *LocalizationReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationReviewStore) List() []*LocalizationReview {
	return c.Inner.List()
}

func NewCachedLocalizationReviewStore(inner LocalizationReviewStore, ttl int, clockValue clock.Clock) LocalizationReviewStore {
	return &CachedLocalizationReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationReview](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationReviewQuery selects localization reviews. Empty fields match all.
type LocalizationReviewQuery struct {
	Locale      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (l *LocalizationReviewQuery) Matches(item *LocalizationReview) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
		return false
	}
	if item.Priority < l.MinPriority {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationReviewQuery) Apply(items []*LocalizationReview) []*LocalizationReview {
	matched := collections.Filter(items, func(candidate *LocalizationReview) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationReviews(store LocalizationReviewStore, query *LocalizationReviewQuery) []*LocalizationReview {
	return query.Apply(store.List())
}

// LocalizationReviewFactor is one step of the localization review calculation.
type LocalizationReviewFactor interface {
	Describe() string
	Adjust(item *LocalizationReview, value float64) float64
}

type PercentLocalizationReviewAdjuster struct {
	Percent float64
}

var _ LocalizationReviewFactor = (*PercentLocalizationReviewAdjuster)(nil)

func (p *PercentLocalizationReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationReviewAdjuster) Adjust(item *LocalizationReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLocalizationReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationReviewFactor = (*FlaggedLocalizationReviewAdjuster)(nil)

func (f *FlaggedLocalizationReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationReviewAdjuster) Adjust(item *LocalizationReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LocaleLocalizationReviewAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationReviewFactor = (*LocaleLocalizationReviewAdjuster)(nil)

func (l *LocaleLocalizationReviewAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleLocalizationReviewAdjuster) Adjust(item *LocalizationReview, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type LocalizationReviewPriorityOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationReviewFactor = (*LocalizationReviewPriorityOffsetAdjuster)(nil)

func (l *LocalizationReviewPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", l.Weight)
}

func (l *LocalizationReviewPriorityOffsetAdjuster) Adjust(item *LocalizationReview, value float64) float64 {
	return value + float64(item.Priority)*l.Weight
}

type CapLocalizationReviewAdjuster struct {
	Cap float64
}

var _ LocalizationReviewFactor = (*CapLocalizationReviewAdjuster)(nil)

func (c *CapLocalizationReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLocalizationReviewAdjuster) Adjust(item *LocalizationReview, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLocalizationReviewAdjuster struct {
	Minimum float64
}

var _ LocalizationReviewFactor = (*MinimumLocalizationReviewAdjuster)(nil)

func (m *MinimumLocalizationReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationReviewAdjuster) Adjust(item *LocalizationReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LocalizationReviewEngine runs the localization review steps in order and keeps a trace of each.
type LocalizationReviewEngine struct {
	Steps   []LocalizationReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationReviewEngine) Price(item *LocalizationReview) float64 {
	current := item.EffectiveLoad()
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

func (l *LocalizationReviewEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationReviewEngine) EvaluateAll(items []*LocalizationReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLocalizationReviewEngine(flagsValue *flags.Registry) *LocalizationReviewEngine {
	return &LocalizationReviewEngine{
		Steps: []LocalizationReviewFactor{
			&PercentLocalizationReviewAdjuster{Percent: -21.0},
			&FlaggedLocalizationReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-review-strict",
				Percent: 8.0,
			},
			&LocaleLocalizationReviewAdjuster{Factors: map[string]float64{"west": 1.38, "north": 1.29}},
			&LocalizationReviewPriorityOffsetAdjuster{Weight: 0.18},
			&CapLocalizationReviewAdjuster{Cap: 17434.0},
			&MinimumLocalizationReviewAdjuster{Minimum: 49.6},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 40742.3,
	}
}

// LocalizationReviewWorkflow moves localization reviews through their life cycle and keeps a journal of what
// it did.
type LocalizationReviewWorkflow struct {
	Store     LocalizationReviewStore
	Validator *LocalizationReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationReviewEngine
}

func (l *LocalizationReviewWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationReviewWorkflow) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization review %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationReviewStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LocalizationReviewWorkflow) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization review %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationReviewStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LocalizationReviewWorkflow) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization review %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationReviewWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewLocalizationReviewWorkflow(store LocalizationReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *LocalizationReviewWorkflow {
	return &LocalizationReviewWorkflow{
		Store:     store,
		Validator: DefaultLocalizationReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationReviewEngine(flagsValue),
	}
}

// ProbeLocalizationReview runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationReview() int {
	policy := retry.DefaultPolicy("localization-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LocalizationReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
