package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkClaimStatus where a shrink claim is in its life cycle.
type ShrinkClaimStatus string

const (
	ShrinkClaimStatusDraft     ShrinkClaimStatus = "draft"
	ShrinkClaimStatusPending   ShrinkClaimStatus = "pending"
	ShrinkClaimStatusActive    ShrinkClaimStatus = "active"
	ShrinkClaimStatusSuspended ShrinkClaimStatus = "suspended"
	ShrinkClaimStatusClosed    ShrinkClaimStatus = "closed"
)

// ShrinkClaim is a shrink claim as the shrink team keeps it.
type ShrinkClaim struct {
	Code     string
	Label    string
	Priority int
	Tags     []string
	Active   bool
	StartsAt int
	Limit    int
	Status   ShrinkClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkClaim) IsTerminal() bool {
	switch s.Status {
	case ShrinkClaimStatusClosed:
		return true
	}
	return false
}

func (s *ShrinkClaim) CanMoveTo(next ShrinkClaimStatus) bool {
	switch s.Status {
	case ShrinkClaimStatusDraft:
		return next == ShrinkClaimStatusPending || next == ShrinkClaimStatusSuspended
	case ShrinkClaimStatusPending:
		return next == ShrinkClaimStatusActive || next == ShrinkClaimStatusClosed
	case ShrinkClaimStatusActive:
		switch next {
		case ShrinkClaimStatusSuspended:
			return true
		}
		return false
	case ShrinkClaimStatusSuspended:
		switch next {
		case ShrinkClaimStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkClaim) MoveTo(next ShrinkClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkClaim) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShrinkClaim) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShrinkClaim) ProjectedExposure() float64 {
	return math.Round(float64(s.Priority)*float64(s.StartsAt)*100) / 100
}

func (s *ShrinkClaim) Copy() *ShrinkClaim {
	return &ShrinkClaim{
		Code:     s.Code,
		Label:    s.Label,
		Priority: s.Priority,
		Tags:     s.Tags,
		Active:   s.Active,
		StartsAt: s.StartsAt,
		Limit:    s.Limit,
		Status:   s.Status,
	}
}

func (s *ShrinkClaim) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShrinkClaim starts a shrink claim in status draft.
func NewShrinkClaim(code string, label string) *ShrinkClaim {
	return &ShrinkClaim{
		Code:     code,
		Label:    label,
		Priority: 0,
		Tags:     []string{},
		Active:   false,
		StartsAt: 0,
		Limit:    0,
		Status:   ShrinkClaimStatusDraft,
	}
}

// ShrinkClaimRule is a rule a shrink claim must pass. Check returns its problems, or none.
type ShrinkClaimRule interface {
	Check(item *ShrinkClaim) []string
}

type ShrinkClaimLimitRangeRule struct {
	Min int
	Max int
}

var _ ShrinkClaimRule = (*ShrinkClaimLimitRangeRule)(nil)

func (s *ShrinkClaimLimitRangeRule) Check(item *ShrinkClaim) []string {
	value := item.Limit
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkClaimCodePrefixRule struct {
	Prefix string
}

var _ ShrinkClaimRule = (*ShrinkClaimCodePrefixRule)(nil)

func (s *ShrinkClaimCodePrefixRule) Check(item *ShrinkClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkClaimLabelLengthRule struct {
	MaxLength int
}

var _ ShrinkClaimRule = (*ShrinkClaimLabelLengthRule)(nil)

func (s *ShrinkClaimLabelLengthRule) Check(item *ShrinkClaim) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkClaimCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkClaimRule = (*ShrinkClaimCodeLengthRule)(nil)

func (s *ShrinkClaimCodeLengthRule) Check(item *ShrinkClaim) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkClaimTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ShrinkClaimRule = (*ShrinkClaimTagsLimitRule)(nil)

func (s *ShrinkClaimTagsLimitRule) Check(item *ShrinkClaim) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// ShrinkClaimValidator runs every rule of a shrink claim.
type ShrinkClaimValidator struct {
	Rules []ShrinkClaimRule
}

func (s *ShrinkClaimValidator) Validate(item *ShrinkClaim) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkClaimValidator) RequireValid(item *ShrinkClaim) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkClaimValidator) ValidateAll(items []*ShrinkClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkClaimValidator() *ShrinkClaimValidator {
	return &ShrinkClaimValidator{
		Rules: []ShrinkClaimRule{
			&ShrinkClaimLimitRangeRule{Min: 64, Max: 1000},
			&ShrinkClaimCodePrefixRule{Prefix: "OPS"},
			&ShrinkClaimLabelLengthRule{MaxLength: 80},
			&ShrinkClaimCodeLengthRule{MaxLength: 120},
			&ShrinkClaimTagsLimitRule{MaxCount: 32, Banned: []string{"batched", "global", "adaptive"}},
		},
	}
}

// ShrinkClaimStore keeps shrink claims by code.
type ShrinkClaimStore interface {
	Find(code string) (*ShrinkClaim, bool)
	Save(item *ShrinkClaim)
	Remove(code string) bool
	List() []*ShrinkClaim
}

// MemoryShrinkClaimStore keeps records in memory, in the order they were first saved.
type MemoryShrinkClaimStore struct {
	Items map[string]*ShrinkClaim
	Order []string
}

var _ ShrinkClaimStore = (*MemoryShrinkClaimStore)(nil)

func (m *MemoryShrinkClaimStore) Find(code string) (*ShrinkClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkClaimStore) Save(item *ShrinkClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkClaimStore) Remove(code string) bool {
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

func (m *MemoryShrinkClaimStore) List() []*ShrinkClaim {
	out := []*ShrinkClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkClaimStore() ShrinkClaimStore {
	return &MemoryShrinkClaimStore{Items: map[string]*ShrinkClaim{}, Order: []string{}}
}

// CachedShrinkClaimStore serves reads from a short-lived cache in front of another store.
type CachedShrinkClaimStore struct {
	Inner  ShrinkClaimStore
	Cache  *cache.TTLCache[*ShrinkClaim]
	Hits   int
	Misses int
}

var _ ShrinkClaimStore = (*CachedShrinkClaimStore)(nil)

func (c *CachedShrinkClaimStore) Find(code string) (*ShrinkClaim, bool) {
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

func (c *CachedShrinkClaimStore) Save(item *ShrinkClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkClaimStore) List() []*ShrinkClaim {
	return c.Inner.List()
}

func NewCachedShrinkClaimStore(inner ShrinkClaimStore, ttl int, clockValue clock.Clock) ShrinkClaimStore {
	return &CachedShrinkClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkClaimQuery selects shrink claims. Empty fields match all.
type ShrinkClaimQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *ShrinkClaimQuery) Matches(item *ShrinkClaim) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkClaimQuery) Apply(items []*ShrinkClaim) []*ShrinkClaim {
	matched := collections.Filter(items, func(candidate *ShrinkClaim) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkClaims(store ShrinkClaimStore, query *ShrinkClaimQuery) []*ShrinkClaim {
	return query.Apply(store.List())
}

// ShrinkClaimAdjuster is one step of the shrink claim calculation.
type ShrinkClaimAdjuster interface {
	Describe() string
	Adjust(item *ShrinkClaim, value float64) float64
}

type ShrinkClaimPriorityOffsetAdjuster struct {
	Weight float64
}

var _ ShrinkClaimAdjuster = (*ShrinkClaimPriorityOffsetAdjuster)(nil)

func (s *ShrinkClaimPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", s.Weight)
}

func (s *ShrinkClaimPriorityOffsetAdjuster) Adjust(item *ShrinkClaim, value float64) float64 {
	return value + float64(item.Priority)*s.Weight
}

type PercentShrinkClaimAdjuster struct {
	Percent float64
}

var _ ShrinkClaimAdjuster = (*PercentShrinkClaimAdjuster)(nil)

func (p *PercentShrinkClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkClaimAdjuster) Adjust(item *ShrinkClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumShrinkClaimAdjuster struct {
	Minimum float64
}

var _ ShrinkClaimAdjuster = (*MinimumShrinkClaimAdjuster)(nil)

func (m *MinimumShrinkClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShrinkClaimAdjuster) Adjust(item *ShrinkClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShrinkClaimEngine runs the shrink claim steps in order and keeps a trace of each.
type ShrinkClaimEngine struct {
	Steps   []ShrinkClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkClaimEngine) Run(item *ShrinkClaim) float64 {
	current := item.ProjectedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkClaimEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkClaimEngine) EvaluateAll(items []*ShrinkClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShrinkClaimEngine() *ShrinkClaimEngine {
	return &ShrinkClaimEngine{
		Steps: []ShrinkClaimAdjuster{
			&ShrinkClaimPriorityOffsetAdjuster{Weight: 0.66},
			&PercentShrinkClaimAdjuster{Percent: -7.7},
			&MinimumShrinkClaimAdjuster{Minimum: 31.0},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 83828.8,
	}
}

// ShrinkClaimReport totals of shrink claims by label.
type ShrinkClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkClaimReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShrinkClaimReport(title string, items []*ShrinkClaim, clockValue clock.Clock) *ShrinkClaimReport {
	groups := collections.GroupBy(items, func(entry *ShrinkClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkClaim) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkClaimDesk moves shrink claims through their life cycle and keeps a journal of what it did.
type ShrinkClaimDesk struct {
	Store     ShrinkClaimStore
	Validator *ShrinkClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkClaimEngine
}

func (s *ShrinkClaimDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkClaimDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink claim %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkClaimStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShrinkClaimDesk) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink claim %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkClaimStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShrinkClaimDesk) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink claim %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkClaimDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewShrinkClaimDesk(store ShrinkClaimStore, clockValue clock.Clock) *ShrinkClaimDesk {
	return &ShrinkClaimDesk{
		Store:     store,
		Validator: DefaultShrinkClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkClaimEngine(),
	}
}

func ShrinkClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyShrinkClaim names the band a shrink claim score falls in.
func ClassifyShrinkClaim(score float64) string {
	if score < 15.5 {
		return "elevated"
	}
	if score < 29.7 {
		return "ok"
	}
	if score < 65.7 {
		return "critical"
	}
	return "high"
}

// ProbeShrinkClaim runs the default retry policy against a probe that succeeds late.
func ProbeShrinkClaim() int {
	policy := retry.DefaultPolicy("shrink-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
