package window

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

// MarkdownExceptionStatus where a markdown exception is in its life cycle.
type MarkdownExceptionStatus string

const (
	MarkdownExceptionStatusOpen     MarkdownExceptionStatus = "open"
	MarkdownExceptionStatusInReview MarkdownExceptionStatus = "in_review"
	MarkdownExceptionStatusResolved MarkdownExceptionStatus = "resolved"
	MarkdownExceptionStatusReopened MarkdownExceptionStatus = "reopened"
	MarkdownExceptionStatusArchived MarkdownExceptionStatus = "archived"
)

// MarkdownException is the record of a markdown exception and its current status.
type MarkdownException struct {
	Code      string
	Title     string
	Cost      float64
	Attempts  int
	Channel   string
	Rate      float64
	Phone     string
	Budget    float64
	Country   string
	ListPrice float64
	Status    MarkdownExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownException) IsTerminal() bool {
	switch m.Status {
	case MarkdownExceptionStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownException) CanMoveTo(next MarkdownExceptionStatus) bool {
	switch m.Status {
	case MarkdownExceptionStatusOpen:
		switch next {
		case MarkdownExceptionStatusInReview, MarkdownExceptionStatusArchived:
			return true
		}
		return false
	case MarkdownExceptionStatusInReview:
		return next == MarkdownExceptionStatusReopened || next == MarkdownExceptionStatusArchived
	case MarkdownExceptionStatusResolved:
		return next == MarkdownExceptionStatusReopened || next == MarkdownExceptionStatusArchived
	case MarkdownExceptionStatusReopened:
		switch next {
		case MarkdownExceptionStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownException) MoveTo(next MarkdownExceptionStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown exception %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownException) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Title)
}

func (m *MarkdownException) NetValue() float64 {
	return math.Round((m.ListPrice+m.Cost)*100) / 100
}

func (m *MarkdownException) Copy() *MarkdownException {
	return &MarkdownException{
		Code:      m.Code,
		Title:     m.Title,
		Cost:      m.Cost,
		Attempts:  m.Attempts,
		Channel:   m.Channel,
		Rate:      m.Rate,
		Phone:     m.Phone,
		Budget:    m.Budget,
		Country:   m.Country,
		ListPrice: m.ListPrice,
		Status:    m.Status,
	}
}

func (m *MarkdownException) GroupKey() string {
	return text.Normalize(m.Channel)
}

// NewMarkdownException starts a markdown exception in status open.
func NewMarkdownException(code string, title string) *MarkdownException {
	return &MarkdownException{
		Code:      code,
		Title:     title,
		Cost:      0.0,
		Attempts:  0,
		Channel:   "",
		Rate:      0.0,
		Phone:     "",
		Budget:    0.0,
		Country:   "",
		ListPrice: 0.0,
		Status:    MarkdownExceptionStatusOpen,
	}
}

// MarkdownExceptionRule is a rule a markdown exception must pass. Check returns its problems, or none.
type MarkdownExceptionRule interface {
	Check(item *MarkdownException) []string
}

type MarkdownExceptionRateRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownExceptionRule = (*MarkdownExceptionRateRangeRule)(nil)

func (m *MarkdownExceptionRateRangeRule) Check(item *MarkdownException) []string {
	value := item.Rate
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownExceptionChannelLengthRule struct {
	MaxLength int
}

var _ MarkdownExceptionRule = (*MarkdownExceptionChannelLengthRule)(nil)

func (m *MarkdownExceptionChannelLengthRule) Check(item *MarkdownException) []string {
	size := len(item.Channel)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownExceptionCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownExceptionRule = (*MarkdownExceptionCodeLengthRule)(nil)

func (m *MarkdownExceptionCodeLengthRule) Check(item *MarkdownException) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownExceptionRequiredChannelRule struct {
	Message string
}

var _ MarkdownExceptionRule = (*MarkdownExceptionRequiredChannelRule)(nil)

func (m *MarkdownExceptionRequiredChannelRule) Check(item *MarkdownException) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownExceptionCostRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownExceptionRule = (*MarkdownExceptionCostRangeRule)(nil)

func (m *MarkdownExceptionCostRangeRule) Check(item *MarkdownException) []string {
	value := item.Cost
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownExceptionCodePrefixRule struct {
	Prefix string
}

var _ MarkdownExceptionRule = (*MarkdownExceptionCodePrefixRule)(nil)

func (m *MarkdownExceptionCodePrefixRule) Check(item *MarkdownException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

// MarkdownExceptionValidator runs every rule of a markdown exception.
type MarkdownExceptionValidator struct {
	Rules []MarkdownExceptionRule
}

func (m *MarkdownExceptionValidator) Validate(item *MarkdownException) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownExceptionValidator) RequireValid(item *MarkdownException) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownExceptionValidator) ValidateAll(items []*MarkdownException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownExceptionValidator() *MarkdownExceptionValidator {
	return &MarkdownExceptionValidator{
		Rules: []MarkdownExceptionRule{
			&MarkdownExceptionRateRangeRule{Min: 2.8, Max: 4066.2},
			&MarkdownExceptionChannelLengthRule{MaxLength: 120},
			&MarkdownExceptionCodeLengthRule{MaxLength: 32},
			&MarkdownExceptionRequiredChannelRule{Message: "markdown exception needs an entry"},
			&MarkdownExceptionCostRangeRule{Min: 1.9, Max: 4462.3},
			&MarkdownExceptionCodePrefixRule{Prefix: "Q"},
		},
	}
}

// MarkdownExceptionStore keeps markdown exceptions by code.
type MarkdownExceptionStore interface {
	Find(code string) (*MarkdownException, bool)
	Save(item *MarkdownException)
	Remove(code string) bool
	List() []*MarkdownException
}

// MemoryMarkdownExceptionStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownExceptionStore struct {
	Items map[string]*MarkdownException
	Order []string
}

var _ MarkdownExceptionStore = (*MemoryMarkdownExceptionStore)(nil)

func (m *MemoryMarkdownExceptionStore) Find(code string) (*MarkdownException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownExceptionStore) Save(item *MarkdownException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownExceptionStore) Remove(code string) bool {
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

func (m *MemoryMarkdownExceptionStore) List() []*MarkdownException {
	out := []*MarkdownException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownExceptionStore() MarkdownExceptionStore {
	return &MemoryMarkdownExceptionStore{Items: map[string]*MarkdownException{}, Order: []string{}}
}

// CachedMarkdownExceptionStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownExceptionStore struct {
	Inner  MarkdownExceptionStore
	Cache  *cache.TTLCache[*MarkdownException]
	Hits   int
	Misses int
}

var _ MarkdownExceptionStore = (*CachedMarkdownExceptionStore)(nil)

func (c *CachedMarkdownExceptionStore) Find(code string) (*MarkdownException, bool) {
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

func (c *CachedMarkdownExceptionStore) Save(item *MarkdownException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownExceptionStore) List() []*MarkdownException {
	return c.Inner.List()
}

func NewCachedMarkdownExceptionStore(inner MarkdownExceptionStore, ttl int, clockValue clock.Clock) MarkdownExceptionStore {
	return &CachedMarkdownExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownException](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownExceptionQuery selects markdown exceptions. Empty fields match all.
type MarkdownExceptionQuery struct {
	Channel  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (m *MarkdownExceptionQuery) Matches(item *MarkdownException) bool {
	if m.Channel != "" && text.Normalize(item.Channel) != text.Normalize(m.Channel) {
		return false
	}
	if item.Rate < m.MinRate {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownExceptionQuery) Apply(items []*MarkdownException) []*MarkdownException {
	matched := collections.Filter(items, func(candidate *MarkdownException) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownExceptions(store MarkdownExceptionStore, query *MarkdownExceptionQuery) []*MarkdownException {
	return query.Apply(store.List())
}

// MarkdownExceptionAdjuster is one step of the markdown exception calculation.
type MarkdownExceptionAdjuster interface {
	Describe() string
	Adjust(item *MarkdownException, value float64) float64
}

type PercentMarkdownExceptionAdjuster struct {
	Percent float64
}

var _ MarkdownExceptionAdjuster = (*PercentMarkdownExceptionAdjuster)(nil)

func (p *PercentMarkdownExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownExceptionAdjuster) Adjust(item *MarkdownException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MarkdownExceptionBudgetOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownExceptionAdjuster = (*MarkdownExceptionBudgetOffsetAdjuster)(nil)

func (m *MarkdownExceptionBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", m.Weight)
}

func (m *MarkdownExceptionBudgetOffsetAdjuster) Adjust(item *MarkdownException, value float64) float64 {
	return value + item.Budget*m.Weight
}

type FlaggedMarkdownExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownExceptionAdjuster = (*FlaggedMarkdownExceptionAdjuster)(nil)

func (f *FlaggedMarkdownExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownExceptionAdjuster) Adjust(item *MarkdownException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingMarkdownExceptionAdjuster struct {
	Step float64
}

var _ MarkdownExceptionAdjuster = (*RoundingMarkdownExceptionAdjuster)(nil)

func (r *RoundingMarkdownExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownExceptionAdjuster) Adjust(item *MarkdownException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// MarkdownExceptionEngine runs the markdown exception steps in order and keeps a trace of each.
type MarkdownExceptionEngine struct {
	Steps   []MarkdownExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownExceptionEngine) Evaluate(item *MarkdownException) float64 {
	current := item.NetValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownExceptionEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownExceptionEngine) EvaluateAll(items []*MarkdownException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownExceptionEngine(flagsValue *flags.Registry) *MarkdownExceptionEngine {
	return &MarkdownExceptionEngine{
		Steps: []MarkdownExceptionAdjuster{
			&PercentMarkdownExceptionAdjuster{Percent: 20.8},
			&MarkdownExceptionBudgetOffsetAdjuster{Weight: 1.88},
			&FlaggedMarkdownExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "markdown-exception-global",
				Percent: -9.5,
			},
			&RoundingMarkdownExceptionAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 63719.7,
	}
}

// MarkdownExceptionWorkflow moves markdown exceptions through their life cycle and keeps a journal of what it
// did.
type MarkdownExceptionWorkflow struct {
	Store     MarkdownExceptionStore
	Validator *MarkdownExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownExceptionEngine
}

func (m *MarkdownExceptionWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownExceptionWorkflow) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown exception %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownExceptionStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (m *MarkdownExceptionWorkflow) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown exception %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownExceptionStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (m *MarkdownExceptionWorkflow) Evaluate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown exception %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownExceptionWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownExceptionWorkflow(store MarkdownExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownExceptionWorkflow {
	return &MarkdownExceptionWorkflow{
		Store:     store,
		Validator: DefaultMarkdownExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownExceptionEngine(flagsValue),
	}
}

// ProbeMarkdownException runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownException() int {
	policy := retry.DefaultPolicy("markdown-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MarkdownExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
