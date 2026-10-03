package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationMetricStatus where a reconciliation metric is in its life cycle.
type ReconciliationMetricStatus string

const (
	ReconciliationMetricStatusOpen     ReconciliationMetricStatus = "open"
	ReconciliationMetricStatusInReview ReconciliationMetricStatus = "in_review"
	ReconciliationMetricStatusResolved ReconciliationMetricStatus = "resolved"
	ReconciliationMetricStatusReopened ReconciliationMetricStatus = "reopened"
	ReconciliationMetricStatusArchived ReconciliationMetricStatus = "archived"
)

// ReconciliationMetric is the record of a reconciliation metric and its current status.
type ReconciliationMetric struct {
	Code            string
	Label           string
	Approved        bool
	Locale          string
	DurationMinutes int
	Title           string
	Revision        int
	Limit           int
	Currency        string
	MarginRate      float64
	Status          ReconciliationMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationMetric) IsTerminal() bool {
	switch r.Status {
	case ReconciliationMetricStatusArchived:
		return true
	}
	return false
}

func (r *ReconciliationMetric) CanMoveTo(next ReconciliationMetricStatus) bool {
	switch r.Status {
	case ReconciliationMetricStatusOpen:
		switch next {
		case ReconciliationMetricStatusInReview, ReconciliationMetricStatusResolved:
			return true
		}
		return false
	case ReconciliationMetricStatusInReview:
		switch next {
		case ReconciliationMetricStatusResolved, ReconciliationMetricStatusReopened:
			return true
		}
		return false
	case ReconciliationMetricStatusResolved:
		switch next {
		case ReconciliationMetricStatusReopened:
			return true
		}
		return false
	case ReconciliationMetricStatusReopened:
		return next == ReconciliationMetricStatusArchived
	}
	return false
}

func (r *ReconciliationMetric) MoveTo(next ReconciliationMetricStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation metric %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *ReconciliationMetric) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *ReconciliationMetric) AdjustedTotal() float64 {
	return math.Round((float64(r.Revision)+float64(r.Limit))*100) / 100
}

func (r *ReconciliationMetric) Copy() *ReconciliationMetric {
	return &ReconciliationMetric{
		Code:            r.Code,
		Label:           r.Label,
		Approved:        r.Approved,
		Locale:          r.Locale,
		DurationMinutes: r.DurationMinutes,
		Title:           r.Title,
		Revision:        r.Revision,
		Limit:           r.Limit,
		Currency:        r.Currency,
		MarginRate:      r.MarginRate,
		Status:          r.Status,
	}
}

func (r *ReconciliationMetric) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewReconciliationMetric starts a reconciliation metric in status open.
func NewReconciliationMetric(code string, label string) *ReconciliationMetric {
	return &ReconciliationMetric{
		Code:            code,
		Label:           label,
		Approved:        false,
		Locale:          "",
		DurationMinutes: 0,
		Title:           "",
		Revision:        0,
		Limit:           0,
		Currency:        "",
		MarginRate:      0.0,
		Status:          ReconciliationMetricStatusOpen,
	}
}

// ReconciliationMetricRule is a rule a reconciliation metric must pass. Check returns its problems, or none.
type ReconciliationMetricRule interface {
	Check(item *ReconciliationMetric) []string
}

type ReconciliationMetricRequiredCodeRule struct {
	Message string
}

var _ ReconciliationMetricRule = (*ReconciliationMetricRequiredCodeRule)(nil)

func (r *ReconciliationMetricRequiredCodeRule) Check(item *ReconciliationMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationMetricRequiredTitleRule struct {
	Message string
}

var _ ReconciliationMetricRule = (*ReconciliationMetricRequiredTitleRule)(nil)

func (r *ReconciliationMetricRequiredTitleRule) Check(item *ReconciliationMetric) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationMetricAllowedTitleRule struct {
	Allowed []string
}

var _ ReconciliationMetricRule = (*ReconciliationMetricAllowedTitleRule)(nil)

func (r *ReconciliationMetricAllowedTitleRule) Check(item *ReconciliationMetric) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is stale", item.Title)}
	}
	return []string{}
}

type ReconciliationMetricLabelLengthRule struct {
	MaxLength int
}

var _ ReconciliationMetricRule = (*ReconciliationMetricLabelLengthRule)(nil)

func (r *ReconciliationMetricLabelLengthRule) Check(item *ReconciliationMetric) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationMetricLimitRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationMetricRule = (*ReconciliationMetricLimitRangeRule)(nil)

func (r *ReconciliationMetricLimitRangeRule) Check(item *ReconciliationMetric) []string {
	value := item.Limit
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, r.Max))
	}
	return problems
}

// ReconciliationMetricValidator runs every rule of a reconciliation metric.
type ReconciliationMetricValidator struct {
	Rules []ReconciliationMetricRule
}

func (r *ReconciliationMetricValidator) Validate(item *ReconciliationMetric) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationMetricValidator) RequireValid(item *ReconciliationMetric) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationMetricValidator) ValidateAll(items []*ReconciliationMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationMetricValidator() *ReconciliationMetricValidator {
	return &ReconciliationMetricValidator{
		Rules: []ReconciliationMetricRule{
			&ReconciliationMetricRequiredCodeRule{Message: "reconciliation metric needs this field"},
			&ReconciliationMetricRequiredTitleRule{Message: "reconciliation metric needs an entry"},
			&ReconciliationMetricAllowedTitleRule{Allowed: []string{"manual", "batched", "tiered"}},
			&ReconciliationMetricLabelLengthRule{MaxLength: 1000},
			&ReconciliationMetricLimitRangeRule{Min: 16, Max: 86400},
		},
	}
}

// ReconciliationMetricStore keeps reconciliation metrics by code.
type ReconciliationMetricStore interface {
	Find(code string) (*ReconciliationMetric, bool)
	Save(item *ReconciliationMetric)
	Remove(code string) bool
	List() []*ReconciliationMetric
}

// MemoryReconciliationMetricStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationMetricStore struct {
	Items map[string]*ReconciliationMetric
	Order []string
}

var _ ReconciliationMetricStore = (*MemoryReconciliationMetricStore)(nil)

func (m *MemoryReconciliationMetricStore) Find(code string) (*ReconciliationMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationMetricStore) Save(item *ReconciliationMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationMetricStore) Remove(code string) bool {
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

func (m *MemoryReconciliationMetricStore) List() []*ReconciliationMetric {
	out := []*ReconciliationMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationMetricStore() ReconciliationMetricStore {
	return &MemoryReconciliationMetricStore{Items: map[string]*ReconciliationMetric{}, Order: []string{}}
}

// CachedReconciliationMetricStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationMetricStore struct {
	Inner  ReconciliationMetricStore
	Cache  *cache.TTLCache[*ReconciliationMetric]
	Hits   int
	Misses int
}

var _ ReconciliationMetricStore = (*CachedReconciliationMetricStore)(nil)

func (c *CachedReconciliationMetricStore) Find(code string) (*ReconciliationMetric, bool) {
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

func (c *CachedReconciliationMetricStore) Save(item *ReconciliationMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationMetricStore) List() []*ReconciliationMetric {
	return c.Inner.List()
}

func NewCachedReconciliationMetricStore(inner ReconciliationMetricStore, ttl int, clockValue clock.Clock) ReconciliationMetricStore {
	return &CachedReconciliationMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationMetricQuery selects reconciliation metrics. Empty fields match all.
type ReconciliationMetricQuery struct {
	Locale        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *ReconciliationMetricQuery) Matches(item *ReconciliationMetric) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationMetricQuery) Apply(items []*ReconciliationMetric) []*ReconciliationMetric {
	matched := collections.Filter(items, func(candidate *ReconciliationMetric) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationMetrics(store ReconciliationMetricStore, query *ReconciliationMetricQuery) []*ReconciliationMetric {
	return query.Apply(store.List())
}

// ReconciliationMetricView how screens and exports show a reconciliation metric.
type ReconciliationMetricView struct {
	Code            string
	LabelText       string
	ApprovedText    string
	Locale          string
	DurationMinutes string
	Title           string
	Revision        string
	LimitText       string
	Currency        string
	MarginRate      string
	StatusLabel     string
}

func ToReconciliationMetricView(item *ReconciliationMetric) *ReconciliationMetricView {
	return &ReconciliationMetricView{
		Code:            item.Code,
		LabelText:       text.Truncate(item.Label, 40),
		ApprovedText:    fmt.Sprintf("%v", item.Approved),
		Locale:          item.Locale,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Title:           item.Title,
		Revision:        strconv.Itoa(item.Revision),
		LimitText:       strconv.Itoa(item.Limit),
		Currency:        text.Truncate(item.Currency, 40),
		MarginRate:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationMetricViews(items []*ReconciliationMetric) []*ReconciliationMetricView {
	views := []*ReconciliationMetricView{}
	for _, item := range items {
		views = append(views, ToReconciliationMetricView(item))
	}
	return views
}

func SumReconciliationMetricView(view *ReconciliationMetricView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedRevision) + float64(parsedLimit), nil
}

// ReconciliationMetricDesk moves reconciliation metrics through their life cycle and keeps a journal of what
// it did.
type ReconciliationMetricDesk struct {
	Store     ReconciliationMetricStore
	Validator *ReconciliationMetricValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *ReconciliationMetricDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationMetricDesk) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation metric %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationMetricStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *ReconciliationMetricDesk) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation metric %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationMetricStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *ReconciliationMetricDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationMetricDesk(store ReconciliationMetricStore, clockValue clock.Clock) *ReconciliationMetricDesk {
	return &ReconciliationMetricDesk{
		Store:     store,
		Validator: DefaultReconciliationMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyReconciliationMetric names the band a reconciliation metric score falls in.
func ClassifyReconciliationMetric(score float64) string {
	if score < 38.2 {
		return "watch"
	}
	if score < 62.3 {
		return "low"
	}
	return "medium"
}

func ReconciliationMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
