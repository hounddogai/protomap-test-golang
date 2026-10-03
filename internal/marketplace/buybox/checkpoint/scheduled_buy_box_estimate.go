package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledBuyBoxEstimateStatus where a scheduled buy box estimate is in its life cycle.
type ScheduledBuyBoxEstimateStatus string

const (
	ScheduledBuyBoxEstimateStatusIdle     ScheduledBuyBoxEstimateStatus = "idle"
	ScheduledBuyBoxEstimateStatusWarming  ScheduledBuyBoxEstimateStatus = "warming"
	ScheduledBuyBoxEstimateStatusReady    ScheduledBuyBoxEstimateStatus = "ready"
	ScheduledBuyBoxEstimateStatusDraining ScheduledBuyBoxEstimateStatus = "draining"
	ScheduledBuyBoxEstimateStatusStopped  ScheduledBuyBoxEstimateStatus = "stopped"
)

// ScheduledBuyBoxEstimate is the record of a scheduled buy box estimate and its current status.
type ScheduledBuyBoxEstimate struct {
	Code     string
	Name     string
	Source   string
	Margin   float64
	Approved bool
	Channel  string
	Aisle    string
	Sequence int
	Label    string
	Status   ScheduledBuyBoxEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledBuyBoxEstimate) IsTerminal() bool {
	switch s.Status {
	case ScheduledBuyBoxEstimateStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledBuyBoxEstimate) CanMoveTo(next ScheduledBuyBoxEstimateStatus) bool {
	switch s.Status {
	case ScheduledBuyBoxEstimateStatusIdle:
		return next == ScheduledBuyBoxEstimateStatusDraining
	case ScheduledBuyBoxEstimateStatusWarming:
		return next == ScheduledBuyBoxEstimateStatusDraining
	case ScheduledBuyBoxEstimateStatusReady:
		return next == ScheduledBuyBoxEstimateStatusDraining || next == ScheduledBuyBoxEstimateStatusStopped
	case ScheduledBuyBoxEstimateStatusDraining:
		return next == ScheduledBuyBoxEstimateStatusStopped
	}
	return false
}

func (s *ScheduledBuyBoxEstimate) MoveTo(next ScheduledBuyBoxEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled buy box estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledBuyBoxEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ScheduledBuyBoxEstimate) ProjectedTotal() float64 {
	return math.Round((s.Margin+float64(s.Sequence))*100) / 100
}

func (s *ScheduledBuyBoxEstimate) Copy() *ScheduledBuyBoxEstimate {
	return &ScheduledBuyBoxEstimate{
		Code:     s.Code,
		Name:     s.Name,
		Source:   s.Source,
		Margin:   s.Margin,
		Approved: s.Approved,
		Channel:  s.Channel,
		Aisle:    s.Aisle,
		Sequence: s.Sequence,
		Label:    s.Label,
		Status:   s.Status,
	}
}

func (s *ScheduledBuyBoxEstimate) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledBuyBoxEstimate starts a scheduled buy box estimate in status idle.
func NewScheduledBuyBoxEstimate(code string, name string) *ScheduledBuyBoxEstimate {
	return &ScheduledBuyBoxEstimate{
		Code:     code,
		Name:     name,
		Source:   "",
		Margin:   0.0,
		Approved: false,
		Channel:  "",
		Aisle:    "",
		Sequence: 0,
		Label:    "",
		Status:   ScheduledBuyBoxEstimateStatusIdle,
	}
}

// ScheduledBuyBoxEstimateRule is a rule a scheduled buy box estimate must pass. Check returns its problems,
// or none.
type ScheduledBuyBoxEstimateRule interface {
	Check(item *ScheduledBuyBoxEstimate) []string
}

type ScheduledBuyBoxEstimateSourceLengthRule struct {
	MaxLength int
}

var _ ScheduledBuyBoxEstimateRule = (*ScheduledBuyBoxEstimateSourceLengthRule)(nil)

func (s *ScheduledBuyBoxEstimateSourceLengthRule) Check(item *ScheduledBuyBoxEstimate) []string {
	size := len(item.Source)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledBuyBoxEstimateSequenceRangeRule struct {
	Min int
	Max int
}

var _ ScheduledBuyBoxEstimateRule = (*ScheduledBuyBoxEstimateSequenceRangeRule)(nil)

func (s *ScheduledBuyBoxEstimateSequenceRangeRule) Check(item *ScheduledBuyBoxEstimate) []string {
	value := item.Sequence
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledBuyBoxEstimateAllowedLabelRule struct {
	Allowed []string
}

var _ ScheduledBuyBoxEstimateRule = (*ScheduledBuyBoxEstimateAllowedLabelRule)(nil)

func (s *ScheduledBuyBoxEstimateAllowedLabelRule) Check(item *ScheduledBuyBoxEstimate) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

// ScheduledBuyBoxEstimateValidator runs every rule of a scheduled buy box estimate.
type ScheduledBuyBoxEstimateValidator struct {
	Rules []ScheduledBuyBoxEstimateRule
}

func (s *ScheduledBuyBoxEstimateValidator) Validate(item *ScheduledBuyBoxEstimate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScheduledBuyBoxEstimateValidator) RequireValid(item *ScheduledBuyBoxEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledBuyBoxEstimateValidator) ValidateAll(items []*ScheduledBuyBoxEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledBuyBoxEstimateValidator() *ScheduledBuyBoxEstimateValidator {
	return &ScheduledBuyBoxEstimateValidator{
		Rules: []ScheduledBuyBoxEstimateRule{
			&ScheduledBuyBoxEstimateSourceLengthRule{MaxLength: 1000},
			&ScheduledBuyBoxEstimateSequenceRangeRule{Min: 16, Max: 86400},
			&ScheduledBuyBoxEstimateAllowedLabelRule{Allowed: []string{"pending"}},
		},
	}
}

// ScheduledBuyBoxEstimateStore keeps scheduled buy box estimates by code.
type ScheduledBuyBoxEstimateStore interface {
	Find(code string) (*ScheduledBuyBoxEstimate, bool)
	Save(item *ScheduledBuyBoxEstimate)
	Remove(code string) bool
	List() []*ScheduledBuyBoxEstimate
}

// MemoryScheduledBuyBoxEstimateStore keeps records in memory, in the order they were first saved.
type MemoryScheduledBuyBoxEstimateStore struct {
	Items map[string]*ScheduledBuyBoxEstimate
	Order []string
}

var _ ScheduledBuyBoxEstimateStore = (*MemoryScheduledBuyBoxEstimateStore)(nil)

func (m *MemoryScheduledBuyBoxEstimateStore) Find(code string) (*ScheduledBuyBoxEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledBuyBoxEstimateStore) Save(item *ScheduledBuyBoxEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledBuyBoxEstimateStore) Remove(code string) bool {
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

func (m *MemoryScheduledBuyBoxEstimateStore) List() []*ScheduledBuyBoxEstimate {
	out := []*ScheduledBuyBoxEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledBuyBoxEstimateStore() ScheduledBuyBoxEstimateStore {
	return &MemoryScheduledBuyBoxEstimateStore{Items: map[string]*ScheduledBuyBoxEstimate{}, Order: []string{}}
}

// CachedScheduledBuyBoxEstimateStore serves reads from a short-lived cache in front of another store.
type CachedScheduledBuyBoxEstimateStore struct {
	Inner  ScheduledBuyBoxEstimateStore
	Cache  *cache.TTLCache[*ScheduledBuyBoxEstimate]
	Hits   int
	Misses int
}

var _ ScheduledBuyBoxEstimateStore = (*CachedScheduledBuyBoxEstimateStore)(nil)

func (c *CachedScheduledBuyBoxEstimateStore) Find(code string) (*ScheduledBuyBoxEstimate, bool) {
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

func (c *CachedScheduledBuyBoxEstimateStore) Save(item *ScheduledBuyBoxEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledBuyBoxEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledBuyBoxEstimateStore) List() []*ScheduledBuyBoxEstimate {
	return c.Inner.List()
}

func NewCachedScheduledBuyBoxEstimateStore(inner ScheduledBuyBoxEstimateStore, ttl int, clockValue clock.Clock) ScheduledBuyBoxEstimateStore {
	return &CachedScheduledBuyBoxEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledBuyBoxEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledBuyBoxEstimateQuery selects scheduled buy box estimates. Empty fields match all.
type ScheduledBuyBoxEstimateQuery struct {
	Source    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledBuyBoxEstimateQuery) Matches(item *ScheduledBuyBoxEstimate) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.Margin < s.MinMargin {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledBuyBoxEstimateQuery) Apply(items []*ScheduledBuyBoxEstimate) []*ScheduledBuyBoxEstimate {
	matched := collections.Filter(items, func(candidate *ScheduledBuyBoxEstimate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledBuyBoxEstimates(store ScheduledBuyBoxEstimateStore, query *ScheduledBuyBoxEstimateQuery) []*ScheduledBuyBoxEstimate {
	return query.Apply(store.List())
}

// ScheduledBuyBoxEstimateView how screens and exports show a scheduled buy box estimate.
type ScheduledBuyBoxEstimateView struct {
	CodeText     string
	NameText     string
	Source       string
	MarginText   string
	Approved     string
	ChannelText  string
	AisleText    string
	SequenceText string
	Label        string
	StatusLabel  string
}

func ToScheduledBuyBoxEstimateView(item *ScheduledBuyBoxEstimate) *ScheduledBuyBoxEstimateView {
	return &ScheduledBuyBoxEstimateView{
		CodeText:     item.Code,
		NameText:     item.Name,
		Source:       item.Source,
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		ChannelText:  text.Truncate(item.Channel, 120),
		AisleText:    text.Truncate(item.Aisle, 120),
		SequenceText: strconv.Itoa(item.Sequence),
		Label:        item.Label,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledBuyBoxEstimateViews(items []*ScheduledBuyBoxEstimate) []*ScheduledBuyBoxEstimateView {
	views := []*ScheduledBuyBoxEstimateView{}
	for _, item := range items {
		views = append(views, ToScheduledBuyBoxEstimateView(item))
	}
	return views
}

func SumScheduledBuyBoxEstimateView(view *ScheduledBuyBoxEstimateView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedMargin + float64(parsedSequence), nil
}

// ScheduledBuyBoxEstimateManager moves scheduled buy box estimates through their life cycle and keeps a
// journal of what it did.
type ScheduledBuyBoxEstimateManager struct {
	Store     ScheduledBuyBoxEstimateStore
	Validator *ScheduledBuyBoxEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScheduledBuyBoxEstimateManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledBuyBoxEstimateManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled buy box estimate %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledBuyBoxEstimateStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ScheduledBuyBoxEstimateManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled buy box estimate %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledBuyBoxEstimateStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ScheduledBuyBoxEstimateManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScheduledBuyBoxEstimateManager(store ScheduledBuyBoxEstimateStore, clockValue clock.Clock) *ScheduledBuyBoxEstimateManager {
	return &ScheduledBuyBoxEstimateManager{
		Store:     store,
		Validator: DefaultScheduledBuyBoxEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeScheduledBuyBoxEstimate runs the default retry policy against a probe that succeeds late.
func ProbeScheduledBuyBoxEstimate() int {
	policy := retry.DefaultPolicy("scheduled-buy-box-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeScheduledBuyBoxEstimateCode puts a scheduled buy box estimate code in its canonical SBBE- form.
func NormalizeScheduledBuyBoxEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SBBE-") {
		return clean
	}
	return fmt.Sprintf("SBBE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScheduledBuyBoxEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ScheduledBuyBoxEstimateBudgetFit counts how many amounts fit in a budget of 25086.0, in order.
func ScheduledBuyBoxEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25086.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
