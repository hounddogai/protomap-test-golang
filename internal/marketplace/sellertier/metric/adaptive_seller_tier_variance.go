package metric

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveSellerTierVarianceStatus where a adaptive seller tier variance is in its life cycle.
type AdaptiveSellerTierVarianceStatus string

const (
	AdaptiveSellerTierVarianceStatusNew     AdaptiveSellerTierVarianceStatus = "new"
	AdaptiveSellerTierVarianceStatusQueued  AdaptiveSellerTierVarianceStatus = "queued"
	AdaptiveSellerTierVarianceStatusRunning AdaptiveSellerTierVarianceStatus = "running"
	AdaptiveSellerTierVarianceStatusDone    AdaptiveSellerTierVarianceStatus = "done"
	AdaptiveSellerTierVarianceStatusFailed  AdaptiveSellerTierVarianceStatus = "failed"
)

// AdaptiveSellerTierVariance is one adaptive seller tier variance, with what the planners need to act on it.
type AdaptiveSellerTierVariance struct {
	Code         string
	Title        string
	Priority     int
	ContactEmail string
	Ceiling      float64
	Region       string
	Rate         float64
	Status       AdaptiveSellerTierVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveSellerTierVariance) IsTerminal() bool {
	switch a.Status {
	case AdaptiveSellerTierVarianceStatusFailed:
		return true
	}
	return false
}

func (a *AdaptiveSellerTierVariance) CanMoveTo(next AdaptiveSellerTierVarianceStatus) bool {
	switch a.Status {
	case AdaptiveSellerTierVarianceStatusNew:
		switch next {
		case AdaptiveSellerTierVarianceStatusFailed:
			return true
		}
		return false
	case AdaptiveSellerTierVarianceStatusQueued:
		switch next {
		case AdaptiveSellerTierVarianceStatusFailed:
			return true
		}
		return false
	case AdaptiveSellerTierVarianceStatusRunning:
		return next == AdaptiveSellerTierVarianceStatusDone || next == AdaptiveSellerTierVarianceStatusFailed
	case AdaptiveSellerTierVarianceStatusDone:
		switch next {
		case AdaptiveSellerTierVarianceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveSellerTierVariance) MoveTo(next AdaptiveSellerTierVarianceStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive seller tier variance %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveSellerTierVariance) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AdaptiveSellerTierVariance) ProjectedTotal() float64 {
	return math.Round((float64(a.Priority)+a.Ceiling)*100) / 100
}

func (a *AdaptiveSellerTierVariance) Copy() *AdaptiveSellerTierVariance {
	return &AdaptiveSellerTierVariance{
		Code:         a.Code,
		Title:        a.Title,
		Priority:     a.Priority,
		ContactEmail: a.ContactEmail,
		Ceiling:      a.Ceiling,
		Region:       a.Region,
		Rate:         a.Rate,
		Status:       a.Status,
	}
}

func (a *AdaptiveSellerTierVariance) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAdaptiveSellerTierVariance starts a adaptive seller tier variance in status new.
func NewAdaptiveSellerTierVariance(code string, title string) *AdaptiveSellerTierVariance {
	return &AdaptiveSellerTierVariance{
		Code:         code,
		Title:        title,
		Priority:     0,
		ContactEmail: "",
		Ceiling:      0.0,
		Region:       "",
		Rate:         0.0,
		Status:       AdaptiveSellerTierVarianceStatusNew,
	}
}

// AdaptiveSellerTierVarianceRule is a rule a adaptive seller tier variance must pass. Check returns its
// problems, or none.
type AdaptiveSellerTierVarianceRule interface {
	Check(item *AdaptiveSellerTierVariance) []string
}

type AdaptiveSellerTierVarianceRequiredTitleRule struct {
	Message string
}

var _ AdaptiveSellerTierVarianceRule = (*AdaptiveSellerTierVarianceRequiredTitleRule)(nil)

func (a *AdaptiveSellerTierVarianceRequiredTitleRule) Check(item *AdaptiveSellerTierVariance) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveSellerTierVarianceTitleLengthRule struct {
	MaxLength int
}

var _ AdaptiveSellerTierVarianceRule = (*AdaptiveSellerTierVarianceTitleLengthRule)(nil)

func (a *AdaptiveSellerTierVarianceTitleLengthRule) Check(item *AdaptiveSellerTierVariance) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveSellerTierVarianceRequiredContactEmailRule struct {
	Message string
}

var _ AdaptiveSellerTierVarianceRule = (*AdaptiveSellerTierVarianceRequiredContactEmailRule)(nil)

func (a *AdaptiveSellerTierVarianceRequiredContactEmailRule) Check(item *AdaptiveSellerTierVariance) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AdaptiveSellerTierVarianceValidator runs every rule of a adaptive seller tier variance.
type AdaptiveSellerTierVarianceValidator struct {
	Rules []AdaptiveSellerTierVarianceRule
}

func (a *AdaptiveSellerTierVarianceValidator) Validate(item *AdaptiveSellerTierVariance) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveSellerTierVarianceValidator) RequireValid(item *AdaptiveSellerTierVariance) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveSellerTierVarianceValidator) ValidateAll(items []*AdaptiveSellerTierVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveSellerTierVarianceValidator() *AdaptiveSellerTierVarianceValidator {
	return &AdaptiveSellerTierVarianceValidator{
		Rules: []AdaptiveSellerTierVarianceRule{
			&AdaptiveSellerTierVarianceRequiredTitleRule{
				Message: "adaptive seller tier variance needs this field",
			},
			&AdaptiveSellerTierVarianceTitleLengthRule{MaxLength: 255},
			&AdaptiveSellerTierVarianceRequiredContactEmailRule{
				Message: "adaptive seller tier variance needs a value",
			},
		},
	}
}

// AdaptiveSellerTierVarianceStore keeps adaptive seller tier variances by code.
type AdaptiveSellerTierVarianceStore interface {
	Find(code string) (*AdaptiveSellerTierVariance, bool)
	Save(item *AdaptiveSellerTierVariance)
	Remove(code string) bool
	List() []*AdaptiveSellerTierVariance
}

// MemoryAdaptiveSellerTierVarianceStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveSellerTierVarianceStore struct {
	Items map[string]*AdaptiveSellerTierVariance
	Order []string
}

var _ AdaptiveSellerTierVarianceStore = (*MemoryAdaptiveSellerTierVarianceStore)(nil)

func (m *MemoryAdaptiveSellerTierVarianceStore) Find(code string) (*AdaptiveSellerTierVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveSellerTierVarianceStore) Save(item *AdaptiveSellerTierVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveSellerTierVarianceStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveSellerTierVarianceStore) List() []*AdaptiveSellerTierVariance {
	out := []*AdaptiveSellerTierVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveSellerTierVarianceStore() AdaptiveSellerTierVarianceStore {
	return &MemoryAdaptiveSellerTierVarianceStore{
		Items: map[string]*AdaptiveSellerTierVariance{},
		Order: []string{},
	}
}

// CachedAdaptiveSellerTierVarianceStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveSellerTierVarianceStore struct {
	Inner  AdaptiveSellerTierVarianceStore
	Cache  *cache.TTLCache[*AdaptiveSellerTierVariance]
	Hits   int
	Misses int
}

var _ AdaptiveSellerTierVarianceStore = (*CachedAdaptiveSellerTierVarianceStore)(nil)

func (c *CachedAdaptiveSellerTierVarianceStore) Find(code string) (*AdaptiveSellerTierVariance, bool) {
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

func (c *CachedAdaptiveSellerTierVarianceStore) Save(item *AdaptiveSellerTierVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveSellerTierVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveSellerTierVarianceStore) List() []*AdaptiveSellerTierVariance {
	return c.Inner.List()
}

func NewCachedAdaptiveSellerTierVarianceStore(inner AdaptiveSellerTierVarianceStore, ttl int, clockValue clock.Clock) AdaptiveSellerTierVarianceStore {
	return &CachedAdaptiveSellerTierVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveSellerTierVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveSellerTierVarianceQuery selects adaptive seller tier variances. Empty fields match all.
type AdaptiveSellerTierVarianceQuery struct {
	Region   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (a *AdaptiveSellerTierVarianceQuery) Matches(item *AdaptiveSellerTierVariance) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
		return false
	}
	if item.Rate < a.MinRate {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveSellerTierVarianceQuery) Apply(items []*AdaptiveSellerTierVariance) []*AdaptiveSellerTierVariance {
	matched := collections.Filter(items, func(candidate *AdaptiveSellerTierVariance) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveSellerTierVariances(store AdaptiveSellerTierVarianceStore, query *AdaptiveSellerTierVarianceQuery) []*AdaptiveSellerTierVariance {
	return query.Apply(store.List())
}

// AdaptiveSellerTierVarianceView how screens and exports show a adaptive seller tier variance.
type AdaptiveSellerTierVarianceView struct {
	Code             string
	Title            string
	Priority         string
	ContactEmailText string
	Ceiling          string
	RegionText       string
	RateText         string
	StatusLabel      string
}

func ToAdaptiveSellerTierVarianceView(item *AdaptiveSellerTierVariance) *AdaptiveSellerTierVarianceView {
	return &AdaptiveSellerTierVarianceView{
		Code:             item.Code,
		Title:            item.Title,
		Priority:         strconv.Itoa(item.Priority),
		ContactEmailText: item.ContactEmail,
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		RegionText:       item.Region,
		RateText:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveSellerTierVarianceViews(items []*AdaptiveSellerTierVariance) []*AdaptiveSellerTierVarianceView {
	views := []*AdaptiveSellerTierVarianceView{}
	for _, item := range items {
		views = append(views, ToAdaptiveSellerTierVarianceView(item))
	}
	return views
}

func SumAdaptiveSellerTierVarianceView(view *AdaptiveSellerTierVarianceView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedPriority) + parsedCeiling + parsedRate, nil
}

// AdaptiveSellerTierVarianceReport totals of adaptive seller tier variances by region.
type AdaptiveSellerTierVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveSellerTierVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveSellerTierVarianceReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveSellerTierVarianceReport(title string, items []*AdaptiveSellerTierVariance, clockValue clock.Clock) *AdaptiveSellerTierVarianceReport {
	groups := collections.GroupBy(items, func(entry *AdaptiveSellerTierVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AdaptiveSellerTierVariance) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &AdaptiveSellerTierVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveSellerTierVarianceCoordinator moves adaptive seller tier variances through their life cycle and
// keeps a journal of what it did.
type AdaptiveSellerTierVarianceCoordinator struct {
	Store     AdaptiveSellerTierVarianceStore
	Validator *AdaptiveSellerTierVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveSellerTierVarianceCoordinator) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveSellerTierVarianceCoordinator) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive seller tier variance %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveSellerTierVarianceStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AdaptiveSellerTierVarianceCoordinator) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive seller tier variance %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveSellerTierVarianceStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AdaptiveSellerTierVarianceCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveSellerTierVarianceCoordinator(store AdaptiveSellerTierVarianceStore, clockValue clock.Clock) *AdaptiveSellerTierVarianceCoordinator {
	return &AdaptiveSellerTierVarianceCoordinator{
		Store:     store,
		Validator: DefaultAdaptiveSellerTierVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyAdaptiveSellerTierVariance names the band a adaptive seller tier variance score falls in.
func ClassifyAdaptiveSellerTierVariance(score float64) string {
	if score < 52.7 {
		return "low"
	}
	if score < 85.6 {
		return "critical"
	}
	if score < 98.4 {
		return "high"
	}
	return "elevated"
}

// ProbeAdaptiveSellerTierVariance runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveSellerTierVariance() int {
	policy := retry.DefaultPolicy("adaptive-seller-tier-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
