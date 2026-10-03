package profile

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

// LegacyBuyBoxSummaryStatus where a legacy buy box summary is in its life cycle.
type LegacyBuyBoxSummaryStatus string

const (
	LegacyBuyBoxSummaryStatusIdle     LegacyBuyBoxSummaryStatus = "idle"
	LegacyBuyBoxSummaryStatusWarming  LegacyBuyBoxSummaryStatus = "warming"
	LegacyBuyBoxSummaryStatusReady    LegacyBuyBoxSummaryStatus = "ready"
	LegacyBuyBoxSummaryStatusDraining LegacyBuyBoxSummaryStatus = "draining"
	LegacyBuyBoxSummaryStatusStopped  LegacyBuyBoxSummaryStatus = "stopped"
)

// LegacyBuyBoxSummary is the record of a legacy buy box summary and its current status.
type LegacyBuyBoxSummary struct {
	Code            string
	Name            string
	Ceiling         float64
	DurationMinutes int
	TaxCode         string
	Maximum         float64
	VendorID        string
	Category        string
	Attributes      map[string]string
	Title           string
	DiscountRate    float64
	Status          LegacyBuyBoxSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyBuyBoxSummary) IsTerminal() bool {
	switch l.Status {
	case LegacyBuyBoxSummaryStatusStopped:
		return true
	}
	return false
}

func (l *LegacyBuyBoxSummary) CanMoveTo(next LegacyBuyBoxSummaryStatus) bool {
	switch l.Status {
	case LegacyBuyBoxSummaryStatusIdle:
		switch next {
		case LegacyBuyBoxSummaryStatusDraining:
			return true
		}
		return false
	case LegacyBuyBoxSummaryStatusWarming:
		switch next {
		case LegacyBuyBoxSummaryStatusReady, LegacyBuyBoxSummaryStatusDraining:
			return true
		}
		return false
	case LegacyBuyBoxSummaryStatusReady:
		switch next {
		case LegacyBuyBoxSummaryStatusDraining, LegacyBuyBoxSummaryStatusStopped:
			return true
		}
		return false
	case LegacyBuyBoxSummaryStatusDraining:
		switch next {
		case LegacyBuyBoxSummaryStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyBuyBoxSummary) MoveTo(next LegacyBuyBoxSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy buy box summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyBuyBoxSummary) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LegacyBuyBoxSummary) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LegacyBuyBoxSummary) NetLoad() float64 {
	return math.Round((l.Maximum-float64(l.DurationMinutes))*100) / 100
}

func (l *LegacyBuyBoxSummary) Copy() *LegacyBuyBoxSummary {
	return &LegacyBuyBoxSummary{
		Code:            l.Code,
		Name:            l.Name,
		Ceiling:         l.Ceiling,
		DurationMinutes: l.DurationMinutes,
		TaxCode:         l.TaxCode,
		Maximum:         l.Maximum,
		VendorID:        l.VendorID,
		Category:        l.Category,
		Attributes:      l.Attributes,
		Title:           l.Title,
		DiscountRate:    l.DiscountRate,
		Status:          l.Status,
	}
}

func (l *LegacyBuyBoxSummary) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLegacyBuyBoxSummary starts a legacy buy box summary in status idle.
func NewLegacyBuyBoxSummary(code string, name string) *LegacyBuyBoxSummary {
	return &LegacyBuyBoxSummary{
		Code:            code,
		Name:            name,
		Ceiling:         0.0,
		DurationMinutes: 0,
		TaxCode:         "",
		Maximum:         0.0,
		VendorID:        "",
		Category:        "",
		Attributes:      map[string]string{},
		Title:           "",
		DiscountRate:    0.0,
		Status:          LegacyBuyBoxSummaryStatusIdle,
	}
}

// LegacyBuyBoxSummaryRule is a rule a legacy buy box summary must pass. Check returns its problems, or none.
type LegacyBuyBoxSummaryRule interface {
	Check(item *LegacyBuyBoxSummary) []string
}

type LegacyBuyBoxSummaryCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyBuyBoxSummaryRule = (*LegacyBuyBoxSummaryCeilingRangeRule)(nil)

func (l *LegacyBuyBoxSummaryCeilingRangeRule) Check(item *LegacyBuyBoxSummary) []string {
	value := item.Ceiling
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyBuyBoxSummaryRequiredTaxCodeRule struct {
	Message string
}

var _ LegacyBuyBoxSummaryRule = (*LegacyBuyBoxSummaryRequiredTaxCodeRule)(nil)

func (l *LegacyBuyBoxSummaryRequiredTaxCodeRule) Check(item *LegacyBuyBoxSummary) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyBuyBoxSummaryDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ LegacyBuyBoxSummaryRule = (*LegacyBuyBoxSummaryDurationMinutesRangeRule)(nil)

func (l *LegacyBuyBoxSummaryDurationMinutesRangeRule) Check(item *LegacyBuyBoxSummary) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyBuyBoxSummaryRequiredCodeRule struct {
	Message string
}

var _ LegacyBuyBoxSummaryRule = (*LegacyBuyBoxSummaryRequiredCodeRule)(nil)

func (l *LegacyBuyBoxSummaryRequiredCodeRule) Check(item *LegacyBuyBoxSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyBuyBoxSummaryRequiredNameRule struct {
	Message string
}

var _ LegacyBuyBoxSummaryRule = (*LegacyBuyBoxSummaryRequiredNameRule)(nil)

func (l *LegacyBuyBoxSummaryRequiredNameRule) Check(item *LegacyBuyBoxSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyBuyBoxSummaryValidator runs every rule of a legacy buy box summary.
type LegacyBuyBoxSummaryValidator struct {
	Rules []LegacyBuyBoxSummaryRule
}

func (l *LegacyBuyBoxSummaryValidator) Validate(item *LegacyBuyBoxSummary) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyBuyBoxSummaryValidator) RequireValid(item *LegacyBuyBoxSummary) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyBuyBoxSummaryValidator) ValidateAll(items []*LegacyBuyBoxSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyBuyBoxSummaryValidator() *LegacyBuyBoxSummaryValidator {
	return &LegacyBuyBoxSummaryValidator{
		Rules: []LegacyBuyBoxSummaryRule{
			&LegacyBuyBoxSummaryCeilingRangeRule{Min: 0.2, Max: 2525.4},
			&LegacyBuyBoxSummaryRequiredTaxCodeRule{Message: "legacy buy box summary needs an entry"},
			&LegacyBuyBoxSummaryDurationMinutesRangeRule{Min: 80, Max: 3600},
			&LegacyBuyBoxSummaryRequiredCodeRule{Message: "legacy buy box summary needs a value"},
			&LegacyBuyBoxSummaryRequiredNameRule{Message: "legacy buy box summary needs this field"},
		},
	}
}

// LegacyBuyBoxSummaryStore keeps legacy buy box summaries by code.
type LegacyBuyBoxSummaryStore interface {
	Find(code string) (*LegacyBuyBoxSummary, bool)
	Save(item *LegacyBuyBoxSummary)
	Remove(code string) bool
	List() []*LegacyBuyBoxSummary
}

// MemoryLegacyBuyBoxSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLegacyBuyBoxSummaryStore struct {
	Items map[string]*LegacyBuyBoxSummary
	Order []string
}

var _ LegacyBuyBoxSummaryStore = (*MemoryLegacyBuyBoxSummaryStore)(nil)

func (m *MemoryLegacyBuyBoxSummaryStore) Find(code string) (*LegacyBuyBoxSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyBuyBoxSummaryStore) Save(item *LegacyBuyBoxSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyBuyBoxSummaryStore) Remove(code string) bool {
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

func (m *MemoryLegacyBuyBoxSummaryStore) List() []*LegacyBuyBoxSummary {
	out := []*LegacyBuyBoxSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyBuyBoxSummaryStore() LegacyBuyBoxSummaryStore {
	return &MemoryLegacyBuyBoxSummaryStore{Items: map[string]*LegacyBuyBoxSummary{}, Order: []string{}}
}

// CachedLegacyBuyBoxSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLegacyBuyBoxSummaryStore struct {
	Inner  LegacyBuyBoxSummaryStore
	Cache  *cache.TTLCache[*LegacyBuyBoxSummary]
	Hits   int
	Misses int
}

var _ LegacyBuyBoxSummaryStore = (*CachedLegacyBuyBoxSummaryStore)(nil)

func (c *CachedLegacyBuyBoxSummaryStore) Find(code string) (*LegacyBuyBoxSummary, bool) {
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

func (c *CachedLegacyBuyBoxSummaryStore) Save(item *LegacyBuyBoxSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyBuyBoxSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyBuyBoxSummaryStore) List() []*LegacyBuyBoxSummary {
	return c.Inner.List()
}

func NewCachedLegacyBuyBoxSummaryStore(inner LegacyBuyBoxSummaryStore, ttl int, clockValue clock.Clock) LegacyBuyBoxSummaryStore {
	return &CachedLegacyBuyBoxSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyBuyBoxSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyBuyBoxSummaryQuery selects legacy buy box summaries. Empty fields match all.
type LegacyBuyBoxSummaryQuery struct {
	Category           string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (l *LegacyBuyBoxSummaryQuery) Matches(item *LegacyBuyBoxSummary) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.DurationMinutes < l.MinDurationMinutes {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyBuyBoxSummaryQuery) Apply(items []*LegacyBuyBoxSummary) []*LegacyBuyBoxSummary {
	matched := collections.Filter(items, func(candidate *LegacyBuyBoxSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyBuyBoxSummaries(store LegacyBuyBoxSummaryStore, query *LegacyBuyBoxSummaryQuery) []*LegacyBuyBoxSummary {
	return query.Apply(store.List())
}

// LegacyBuyBoxSummaryView how screens and exports show a legacy buy box summary.
type LegacyBuyBoxSummaryView struct {
	CodeText            string
	Name                string
	Ceiling             string
	DurationMinutesText string
	TaxCode             string
	MaximumText         string
	VendorIDText        string
	Category            string
	Title               string
	DiscountRate        string
	StatusLabel         string
}

func ToLegacyBuyBoxSummaryView(item *LegacyBuyBoxSummary) *LegacyBuyBoxSummaryView {
	return &LegacyBuyBoxSummaryView{
		CodeText:            text.Truncate(item.Code, 80),
		Name:                item.Name,
		Ceiling:             strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		TaxCode:             text.Truncate(item.TaxCode, 120),
		MaximumText:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		VendorIDText:        item.VendorID,
		Category:            item.Category,
		Title:               item.Title,
		DiscountRate:        strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyBuyBoxSummaryViews(items []*LegacyBuyBoxSummary) []*LegacyBuyBoxSummaryView {
	views := []*LegacyBuyBoxSummaryView{}
	for _, item := range items {
		views = append(views, ToLegacyBuyBoxSummaryView(item))
	}
	return views
}

func SumLegacyBuyBoxSummaryView(view *LegacyBuyBoxSummaryView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedCeiling + float64(parsedDurationMinutes) + parsedMaximum, nil
}

// LegacyBuyBoxSummaryCoordinator moves legacy buy box summaries through their life cycle and keeps a journal
// of what it did.
type LegacyBuyBoxSummaryCoordinator struct {
	Store     LegacyBuyBoxSummaryStore
	Validator *LegacyBuyBoxSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LegacyBuyBoxSummaryCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyBuyBoxSummaryCoordinator) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy buy box summary %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyBuyBoxSummaryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LegacyBuyBoxSummaryCoordinator) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy buy box summary %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyBuyBoxSummaryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LegacyBuyBoxSummaryCoordinator) Scan(cutoff int) int {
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

func NewLegacyBuyBoxSummaryCoordinator(store LegacyBuyBoxSummaryStore, clockValue clock.Clock) *LegacyBuyBoxSummaryCoordinator {
	return &LegacyBuyBoxSummaryCoordinator{
		Store:     store,
		Validator: DefaultLegacyBuyBoxSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LegacyBuyBoxSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyLegacyBuyBoxSummary names the band a legacy buy box summary score falls in.
func ClassifyLegacyBuyBoxSummary(score float64) string {
	if score < 30.2 {
		return "high"
	}
	if score < 45.1 {
		return "minimal"
	}
	if score < 82.9 {
		return "elevated"
	}
	return "medium"
}

func LegacyBuyBoxSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func LegacyBuyBoxSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
