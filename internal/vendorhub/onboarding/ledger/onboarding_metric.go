package ledger

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingMetricStatus where a onboarding metric is in its life cycle.
type OnboardingMetricStatus string

const (
	OnboardingMetricStatusProposed  OnboardingMetricStatus = "proposed"
	OnboardingMetricStatusApproved  OnboardingMetricStatus = "approved"
	OnboardingMetricStatusRejected  OnboardingMetricStatus = "rejected"
	OnboardingMetricStatusWithdrawn OnboardingMetricStatus = "withdrawn"
)

// OnboardingMetric is one onboarding metric, with what the planners need to act on it.
type OnboardingMetric struct {
	Code         string
	Label        string
	Sequence     int
	LeadTimeDays int
	ShelfCode    string
	WindowDays   int
	ReorderPoint int
	Attributes   map[string]string
	Status       OnboardingMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingMetric) IsTerminal() bool {
	switch o.Status {
	case OnboardingMetricStatusWithdrawn:
		return true
	}
	return false
}

func (o *OnboardingMetric) CanMoveTo(next OnboardingMetricStatus) bool {
	switch o.Status {
	case OnboardingMetricStatusProposed:
		switch next {
		case OnboardingMetricStatusRejected, OnboardingMetricStatusWithdrawn:
			return true
		}
		return false
	case OnboardingMetricStatusApproved:
		return next == OnboardingMetricStatusRejected || next == OnboardingMetricStatusWithdrawn
	case OnboardingMetricStatusRejected:
		switch next {
		case OnboardingMetricStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingMetric) MoveTo(next OnboardingMetricStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding metric %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingMetric) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OnboardingMetric) Attribute(key string, fallback string) string {
	found, ok := o.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (o *OnboardingMetric) AdjustedLoad() float64 {
	return math.Round((float64(o.WindowDays)-float64(o.ReorderPoint))*100) / 100
}

func (o *OnboardingMetric) Copy() *OnboardingMetric {
	return &OnboardingMetric{
		Code:         o.Code,
		Label:        o.Label,
		Sequence:     o.Sequence,
		LeadTimeDays: o.LeadTimeDays,
		ShelfCode:    o.ShelfCode,
		WindowDays:   o.WindowDays,
		ReorderPoint: o.ReorderPoint,
		Attributes:   o.Attributes,
		Status:       o.Status,
	}
}

func (o *OnboardingMetric) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOnboardingMetric starts a onboarding metric in status proposed.
func NewOnboardingMetric(code string, label string) *OnboardingMetric {
	return &OnboardingMetric{
		Code:         code,
		Label:        label,
		Sequence:     0,
		LeadTimeDays: 0,
		ShelfCode:    "",
		WindowDays:   0,
		ReorderPoint: 0,
		Attributes:   map[string]string{},
		Status:       OnboardingMetricStatusProposed,
	}
}

// OnboardingMetricRule is a rule a onboarding metric must pass. Check returns its problems, or none.
type OnboardingMetricRule interface {
	Check(item *OnboardingMetric) []string
}

type OnboardingMetricShelfCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingMetricRule = (*OnboardingMetricShelfCodeLengthRule)(nil)

func (o *OnboardingMetricShelfCodeLengthRule) Check(item *OnboardingMetric) []string {
	size := len(item.ShelfCode)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingMetricRequiredShelfCodeRule struct {
	Message string
}

var _ OnboardingMetricRule = (*OnboardingMetricRequiredShelfCodeRule)(nil)

func (o *OnboardingMetricRequiredShelfCodeRule) Check(item *OnboardingMetric) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingMetricReorderPointRangeRule struct {
	Min int
	Max int
}

var _ OnboardingMetricRule = (*OnboardingMetricReorderPointRangeRule)(nil)

func (o *OnboardingMetricReorderPointRangeRule) Check(item *OnboardingMetric) []string {
	value := item.ReorderPoint
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingMetricSequenceRangeRule struct {
	Min int
	Max int
}

var _ OnboardingMetricRule = (*OnboardingMetricSequenceRangeRule)(nil)

func (o *OnboardingMetricSequenceRangeRule) Check(item *OnboardingMetric) []string {
	value := item.Sequence
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, o.Max))
	}
	return problems
}

// OnboardingMetricValidator runs every rule of a onboarding metric.
type OnboardingMetricValidator struct {
	Rules []OnboardingMetricRule
}

func (o *OnboardingMetricValidator) Validate(item *OnboardingMetric) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingMetricValidator) RequireValid(item *OnboardingMetric) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingMetricValidator) ValidateAll(items []*OnboardingMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingMetricValidator() *OnboardingMetricValidator {
	return &OnboardingMetricValidator{
		Rules: []OnboardingMetricRule{
			&OnboardingMetricShelfCodeLengthRule{MaxLength: 86400},
			&OnboardingMetricRequiredShelfCodeRule{Message: "onboarding metric needs a value"},
			&OnboardingMetricReorderPointRangeRule{Min: 64, Max: 120},
			&OnboardingMetricSequenceRangeRule{Min: 3600, Max: 3600},
		},
	}
}

// OnboardingMetricStore keeps onboarding metrics by code.
type OnboardingMetricStore interface {
	Find(code string) (*OnboardingMetric, bool)
	Save(item *OnboardingMetric)
	Remove(code string) bool
	List() []*OnboardingMetric
}

// MemoryOnboardingMetricStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingMetricStore struct {
	Items map[string]*OnboardingMetric
	Order []string
}

var _ OnboardingMetricStore = (*MemoryOnboardingMetricStore)(nil)

func (m *MemoryOnboardingMetricStore) Find(code string) (*OnboardingMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingMetricStore) Save(item *OnboardingMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingMetricStore) Remove(code string) bool {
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

func (m *MemoryOnboardingMetricStore) List() []*OnboardingMetric {
	out := []*OnboardingMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingMetricStore() OnboardingMetricStore {
	return &MemoryOnboardingMetricStore{Items: map[string]*OnboardingMetric{}, Order: []string{}}
}

// CachedOnboardingMetricStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingMetricStore struct {
	Inner  OnboardingMetricStore
	Cache  *cache.TTLCache[*OnboardingMetric]
	Hits   int
	Misses int
}

var _ OnboardingMetricStore = (*CachedOnboardingMetricStore)(nil)

func (c *CachedOnboardingMetricStore) Find(code string) (*OnboardingMetric, bool) {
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

func (c *CachedOnboardingMetricStore) Save(item *OnboardingMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingMetricStore) List() []*OnboardingMetric {
	return c.Inner.List()
}

func NewCachedOnboardingMetricStore(inner OnboardingMetricStore, ttl int, clockValue clock.Clock) OnboardingMetricStore {
	return &CachedOnboardingMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingMetricQuery selects onboarding metrics. Empty fields match all.
type OnboardingMetricQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (o *OnboardingMetricQuery) Matches(item *OnboardingMetric) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.LeadTimeDays < o.MinLeadTimeDays {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingMetricQuery) Apply(items []*OnboardingMetric) []*OnboardingMetric {
	matched := collections.Filter(items, func(candidate *OnboardingMetric) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingMetrics(store OnboardingMetricStore, query *OnboardingMetricQuery) []*OnboardingMetric {
	return query.Apply(store.List())
}

// OnboardingMetricManager moves onboarding metrics through their life cycle and keeps a journal of what it
// did.
type OnboardingMetricManager struct {
	Store     OnboardingMetricStore
	Validator *OnboardingMetricValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OnboardingMetricManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingMetricManager) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding metric %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingMetricStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (o *OnboardingMetricManager) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding metric %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingMetricStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (o *OnboardingMetricManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingMetricManager(store OnboardingMetricStore, clockValue clock.Clock) *OnboardingMetricManager {
	return &OnboardingMetricManager{
		Store:     store,
		Validator: DefaultOnboardingMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyOnboardingMetric names the band a onboarding metric score falls in.
func ClassifyOnboardingMetric(score float64) string {
	if score < 34.4 {
		return "low"
	}
	if score < 42.7 {
		return "elevated"
	}
	if score < 65.9 {
		return "high"
	}
	return "critical"
}

func OnboardingMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func MergeOnboardingMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
