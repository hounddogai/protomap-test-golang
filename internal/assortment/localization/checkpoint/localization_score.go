package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationScoreStatus where a localization score is in its life cycle.
type LocalizationScoreStatus string

const (
	LocalizationScoreStatusDraft     LocalizationScoreStatus = "draft"
	LocalizationScoreStatusPending   LocalizationScoreStatus = "pending"
	LocalizationScoreStatusActive    LocalizationScoreStatus = "active"
	LocalizationScoreStatusSuspended LocalizationScoreStatus = "suspended"
	LocalizationScoreStatusClosed    LocalizationScoreStatus = "closed"
)

// LocalizationScore is a localization score as the localization team keeps it.
type LocalizationScore struct {
	Code     string
	Label    string
	Sequence int
	Checksum string
	Segment  string
	Country  string
	Status   LocalizationScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationScore) IsTerminal() bool {
	switch l.Status {
	case LocalizationScoreStatusClosed:
		return true
	}
	return false
}

func (l *LocalizationScore) CanMoveTo(next LocalizationScoreStatus) bool {
	switch l.Status {
	case LocalizationScoreStatusDraft:
		return next == LocalizationScoreStatusClosed
	case LocalizationScoreStatusPending:
		switch next {
		case LocalizationScoreStatusActive:
			return true
		}
		return false
	case LocalizationScoreStatusActive:
		return next == LocalizationScoreStatusSuspended
	case LocalizationScoreStatusSuspended:
		switch next {
		case LocalizationScoreStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationScore) MoveTo(next LocalizationScoreStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization score %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationScore) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "localization score", l.Code)
}

func (l *LocalizationScore) MeasuredValue() float64 {
	return float64(l.Sequence)
}

func (l *LocalizationScore) Copy() *LocalizationScore {
	return &LocalizationScore{
		Code:     l.Code,
		Label:    l.Label,
		Sequence: l.Sequence,
		Checksum: l.Checksum,
		Segment:  l.Segment,
		Country:  l.Country,
		Status:   l.Status,
	}
}

func (l *LocalizationScore) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLocalizationScore starts a localization score in status draft.
func NewLocalizationScore(code string, label string) *LocalizationScore {
	return &LocalizationScore{
		Code:     code,
		Label:    label,
		Sequence: 0,
		Checksum: "",
		Segment:  "",
		Country:  "",
		Status:   LocalizationScoreStatusDraft,
	}
}

// LocalizationScoreRule is a rule a localization score must pass. Check returns its problems, or none.
type LocalizationScoreRule interface {
	Check(item *LocalizationScore) []string
}

type LocalizationScoreRequiredChecksumRule struct {
	Message string
}

var _ LocalizationScoreRule = (*LocalizationScoreRequiredChecksumRule)(nil)

func (l *LocalizationScoreRequiredChecksumRule) Check(item *LocalizationScore) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationScoreRequiredLabelRule struct {
	Message string
}

var _ LocalizationScoreRule = (*LocalizationScoreRequiredLabelRule)(nil)

func (l *LocalizationScoreRequiredLabelRule) Check(item *LocalizationScore) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationScoreRequiredCodeRule struct {
	Message string
}

var _ LocalizationScoreRule = (*LocalizationScoreRequiredCodeRule)(nil)

func (l *LocalizationScoreRequiredCodeRule) Check(item *LocalizationScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationScoreCodePrefixRule struct {
	Prefix string
}

var _ LocalizationScoreRule = (*LocalizationScoreCodePrefixRule)(nil)

func (l *LocalizationScoreCodePrefixRule) Check(item *LocalizationScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LocalizationScoreChecksumLengthRule struct {
	MaxLength int
}

var _ LocalizationScoreRule = (*LocalizationScoreChecksumLengthRule)(nil)

func (l *LocalizationScoreChecksumLengthRule) Check(item *LocalizationScore) []string {
	size := len(item.Checksum)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationScoreCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationScoreRule = (*LocalizationScoreCodeLengthRule)(nil)

func (l *LocalizationScoreCodeLengthRule) Check(item *LocalizationScore) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationScoreValidator runs every rule of a localization score.
type LocalizationScoreValidator struct {
	Rules []LocalizationScoreRule
}

func (l *LocalizationScoreValidator) Validate(item *LocalizationScore) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationScoreValidator) RequireValid(item *LocalizationScore) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationScoreValidator) ValidateAll(items []*LocalizationScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationScoreValidator() *LocalizationScoreValidator {
	return &LocalizationScoreValidator{
		Rules: []LocalizationScoreRule{
			&LocalizationScoreRequiredChecksumRule{Message: "localization score needs an entry"},
			&LocalizationScoreRequiredLabelRule{Message: "localization score needs a value"},
			&LocalizationScoreRequiredCodeRule{Message: "localization score needs this field"},
			&LocalizationScoreCodePrefixRule{Prefix: "Q"},
			&LocalizationScoreChecksumLengthRule{MaxLength: 120},
			&LocalizationScoreCodeLengthRule{MaxLength: 1000},
		},
	}
}

// LocalizationScoreStore keeps localization scores by code.
type LocalizationScoreStore interface {
	Find(code string) (*LocalizationScore, bool)
	Save(item *LocalizationScore)
	Remove(code string) bool
	List() []*LocalizationScore
}

// MemoryLocalizationScoreStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationScoreStore struct {
	Items map[string]*LocalizationScore
	Order []string
}

var _ LocalizationScoreStore = (*MemoryLocalizationScoreStore)(nil)

func (m *MemoryLocalizationScoreStore) Find(code string) (*LocalizationScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationScoreStore) Save(item *LocalizationScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationScoreStore) Remove(code string) bool {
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

func (m *MemoryLocalizationScoreStore) List() []*LocalizationScore {
	out := []*LocalizationScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationScoreStore() LocalizationScoreStore {
	return &MemoryLocalizationScoreStore{Items: map[string]*LocalizationScore{}, Order: []string{}}
}

// CachedLocalizationScoreStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationScoreStore struct {
	Inner  LocalizationScoreStore
	Cache  *cache.TTLCache[*LocalizationScore]
	Hits   int
	Misses int
}

var _ LocalizationScoreStore = (*CachedLocalizationScoreStore)(nil)

func (c *CachedLocalizationScoreStore) Find(code string) (*LocalizationScore, bool) {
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

func (c *CachedLocalizationScoreStore) Save(item *LocalizationScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationScoreStore) List() []*LocalizationScore {
	return c.Inner.List()
}

func NewCachedLocalizationScoreStore(inner LocalizationScoreStore, ttl int, clockValue clock.Clock) LocalizationScoreStore {
	return &CachedLocalizationScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationScoreQuery selects localization scores. Empty fields match all.
type LocalizationScoreQuery struct {
	Segment     string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (l *LocalizationScoreQuery) Matches(item *LocalizationScore) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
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

func (l *LocalizationScoreQuery) Apply(items []*LocalizationScore) []*LocalizationScore {
	matched := collections.Filter(items, func(candidate *LocalizationScore) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationScores(store LocalizationScoreStore, query *LocalizationScoreQuery) []*LocalizationScore {
	return query.Apply(store.List())
}

// LocalizationScoreAdjuster is one step of the localization score calculation.
type LocalizationScoreAdjuster interface {
	Describe() string
	Adjust(item *LocalizationScore, value float64) float64
}

type PercentLocalizationScoreAdjuster struct {
	Percent float64
}

var _ LocalizationScoreAdjuster = (*PercentLocalizationScoreAdjuster)(nil)

func (p *PercentLocalizationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationScoreAdjuster) Adjust(item *LocalizationScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocalizationScoreSequenceOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationScoreAdjuster = (*LocalizationScoreSequenceOffsetAdjuster)(nil)

func (l *LocalizationScoreSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", l.Weight)
}

func (l *LocalizationScoreSequenceOffsetAdjuster) Adjust(item *LocalizationScore, value float64) float64 {
	return value + float64(item.Sequence)*l.Weight
}

type SegmentLocalizationScoreAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationScoreAdjuster = (*SegmentLocalizationScoreAdjuster)(nil)

func (s *SegmentLocalizationScoreAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentLocalizationScoreAdjuster) Adjust(item *LocalizationScore, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LocalizationScoreEngine runs the localization score steps in order and keeps a trace of each.
type LocalizationScoreEngine struct {
	Steps   []LocalizationScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationScoreEngine) Run(item *LocalizationScore) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationScoreEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationScoreEngine) EvaluateAll(items []*LocalizationScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLocalizationScoreEngine() *LocalizationScoreEngine {
	return &LocalizationScoreEngine{
		Steps: []LocalizationScoreAdjuster{
			&PercentLocalizationScoreAdjuster{Percent: 2.9},
			&LocalizationScoreSequenceOffsetAdjuster{Weight: 1.03},
			&SegmentLocalizationScoreAdjuster{Factors: map[string]float64{"retail": 1.16, "south": 1.18}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 80518.7,
	}
}

// LocalizationScoreService moves localization scores through their life cycle and keeps a journal of what it
// did.
type LocalizationScoreService struct {
	Store     LocalizationScoreStore
	Validator *LocalizationScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationScoreEngine
}

func (l *LocalizationScoreService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationScoreService) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization score %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationScoreStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LocalizationScoreService) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization score %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationScoreStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LocalizationScoreService) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization score %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationScoreService) Scan(cutoff int) int {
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

func NewLocalizationScoreService(store LocalizationScoreStore, clockValue clock.Clock) *LocalizationScoreService {
	return &LocalizationScoreService{
		Store:     store,
		Validator: DefaultLocalizationScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationScoreEngine(),
	}
}

// ProbeLocalizationScore runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationScore() int {
	policy := retry.DefaultPolicy("localization-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeLocalizationScoreCode puts a localization score code in its canonical LS- form.
func NormalizeLocalizationScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LS-") {
		return clean
	}
	return fmt.Sprintf("LS-%v", strings.ReplaceAll(clean, " ", "-"))
}
