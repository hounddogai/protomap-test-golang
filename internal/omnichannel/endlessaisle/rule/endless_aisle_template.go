package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleTemplateStatus where a endless aisle template is in its life cycle.
type EndlessAisleTemplateStatus string

const (
	EndlessAisleTemplateStatusRequested EndlessAisleTemplateStatus = "requested"
	EndlessAisleTemplateStatusGranted   EndlessAisleTemplateStatus = "granted"
	EndlessAisleTemplateStatusRevoked   EndlessAisleTemplateStatus = "revoked"
	EndlessAisleTemplateStatusExpired   EndlessAisleTemplateStatus = "expired"
)

// EndlessAisleTemplate is a endless aisle template as the endless aisle team keeps it.
type EndlessAisleTemplate struct {
	Code            string
	Title           string
	LeadTimeDays    int
	DurationMinutes int
	Ceiling         float64
	Minimum         float64
	Timezone        string
	Status          EndlessAisleTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleTemplate) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleTemplateStatusExpired:
		return true
	}
	return false
}

func (e *EndlessAisleTemplate) CanMoveTo(next EndlessAisleTemplateStatus) bool {
	switch e.Status {
	case EndlessAisleTemplateStatusRequested:
		switch next {
		case EndlessAisleTemplateStatusRevoked, EndlessAisleTemplateStatusExpired:
			return true
		}
		return false
	case EndlessAisleTemplateStatusGranted:
		return next == EndlessAisleTemplateStatusRevoked || next == EndlessAisleTemplateStatusExpired
	case EndlessAisleTemplateStatusRevoked:
		return next == EndlessAisleTemplateStatusExpired
	}
	return false
}

func (e *EndlessAisleTemplate) MoveTo(next EndlessAisleTemplateStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle template %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleTemplate) Label() string {
	return fmt.Sprintf("%v %v", "endless aisle template", e.Code)
}

func (e *EndlessAisleTemplate) WeightedLoad() float64 {
	return math.Round(e.Ceiling*float64(e.LeadTimeDays)*100) / 100
}

func (e *EndlessAisleTemplate) Copy() *EndlessAisleTemplate {
	return &EndlessAisleTemplate{
		Code:            e.Code,
		Title:           e.Title,
		LeadTimeDays:    e.LeadTimeDays,
		DurationMinutes: e.DurationMinutes,
		Ceiling:         e.Ceiling,
		Minimum:         e.Minimum,
		Timezone:        e.Timezone,
		Status:          e.Status,
	}
}

func (e *EndlessAisleTemplate) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleTemplate starts a endless aisle template in status requested.
func NewEndlessAisleTemplate(code string, title string) *EndlessAisleTemplate {
	return &EndlessAisleTemplate{
		Code:            code,
		Title:           title,
		LeadTimeDays:    0,
		DurationMinutes: 0,
		Ceiling:         0.0,
		Minimum:         0.0,
		Timezone:        "",
		Status:          EndlessAisleTemplateStatusRequested,
	}
}

// EndlessAisleTemplateRule is a rule a endless aisle template must pass. Check returns its problems, or none.
type EndlessAisleTemplateRule interface {
	Check(item *EndlessAisleTemplate) []string
}

type EndlessAisleTemplateLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleTemplateRule = (*EndlessAisleTemplateLeadTimeDaysRangeRule)(nil)

func (e *EndlessAisleTemplateLeadTimeDaysRangeRule) Check(item *EndlessAisleTemplate) []string {
	value := item.LeadTimeDays
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleTemplateRequiredTimezoneRule struct {
	Message string
}

var _ EndlessAisleTemplateRule = (*EndlessAisleTemplateRequiredTimezoneRule)(nil)

func (e *EndlessAisleTemplateRequiredTimezoneRule) Check(item *EndlessAisleTemplate) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleTemplateAllowedTimezoneRule struct {
	Allowed []string
}

var _ EndlessAisleTemplateRule = (*EndlessAisleTemplateAllowedTimezoneRule)(nil)

func (e *EndlessAisleTemplateAllowedTimezoneRule) Check(item *EndlessAisleTemplate) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is unknown", item.Timezone)}
	}
	return []string{}
}

// EndlessAisleTemplateValidator runs every rule of a endless aisle template.
type EndlessAisleTemplateValidator struct {
	Rules []EndlessAisleTemplateRule
}

func (e *EndlessAisleTemplateValidator) Validate(item *EndlessAisleTemplate) []string {
	problems := []string{}
	for _, ruleValue := range e.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (e *EndlessAisleTemplateValidator) RequireValid(item *EndlessAisleTemplate) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleTemplateValidator) ValidateAll(items []*EndlessAisleTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleTemplateValidator() *EndlessAisleTemplateValidator {
	return &EndlessAisleTemplateValidator{
		Rules: []EndlessAisleTemplateRule{
			&EndlessAisleTemplateLeadTimeDaysRangeRule{Min: 64, Max: 86400},
			&EndlessAisleTemplateRequiredTimezoneRule{Message: "endless aisle template needs this field"},
			&EndlessAisleTemplateAllowedTimezoneRule{Allowed: []string{"adaptive"}},
		},
	}
}

// EndlessAisleTemplateStore keeps endless aisle templates by code.
type EndlessAisleTemplateStore interface {
	Find(code string) (*EndlessAisleTemplate, bool)
	Save(item *EndlessAisleTemplate)
	Remove(code string) bool
	List() []*EndlessAisleTemplate
}

// MemoryEndlessAisleTemplateStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleTemplateStore struct {
	Items map[string]*EndlessAisleTemplate
	Order []string
}

var _ EndlessAisleTemplateStore = (*MemoryEndlessAisleTemplateStore)(nil)

func (m *MemoryEndlessAisleTemplateStore) Find(code string) (*EndlessAisleTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleTemplateStore) Save(item *EndlessAisleTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleTemplateStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleTemplateStore) List() []*EndlessAisleTemplate {
	out := []*EndlessAisleTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleTemplateStore() EndlessAisleTemplateStore {
	return &MemoryEndlessAisleTemplateStore{Items: map[string]*EndlessAisleTemplate{}, Order: []string{}}
}

// CachedEndlessAisleTemplateStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleTemplateStore struct {
	Inner  EndlessAisleTemplateStore
	Cache  *cache.TTLCache[*EndlessAisleTemplate]
	Hits   int
	Misses int
}

var _ EndlessAisleTemplateStore = (*CachedEndlessAisleTemplateStore)(nil)

func (c *CachedEndlessAisleTemplateStore) Find(code string) (*EndlessAisleTemplate, bool) {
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

func (c *CachedEndlessAisleTemplateStore) Save(item *EndlessAisleTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleTemplateStore) List() []*EndlessAisleTemplate {
	return c.Inner.List()
}

func NewCachedEndlessAisleTemplateStore(inner EndlessAisleTemplateStore, ttl int, clockValue clock.Clock) EndlessAisleTemplateStore {
	return &CachedEndlessAisleTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleTemplateQuery selects endless aisle templates. Empty fields match all.
type EndlessAisleTemplateQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (e *EndlessAisleTemplateQuery) Matches(item *EndlessAisleTemplate) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.DurationMinutes < e.MinDurationMinutes {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleTemplateQuery) Apply(items []*EndlessAisleTemplate) []*EndlessAisleTemplate {
	matched := collections.Filter(items, func(candidate *EndlessAisleTemplate) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleTemplates(store EndlessAisleTemplateStore, query *EndlessAisleTemplateQuery) []*EndlessAisleTemplate {
	return query.Apply(store.List())
}

// EndlessAisleTemplateView how screens and exports show a endless aisle template.
type EndlessAisleTemplateView struct {
	CodeText         string
	Title            string
	LeadTimeDaysText string
	DurationMinutes  string
	Ceiling          string
	Minimum          string
	Timezone         string
	StatusLabel      string
}

func ToEndlessAisleTemplateView(item *EndlessAisleTemplate) *EndlessAisleTemplateView {
	return &EndlessAisleTemplateView{
		CodeText:         item.Code,
		Title:            item.Title,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		DurationMinutes:  strconv.Itoa(item.DurationMinutes),
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Timezone:         item.Timezone,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleTemplateViews(items []*EndlessAisleTemplate) []*EndlessAisleTemplateView {
	views := []*EndlessAisleTemplateView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleTemplateView(item))
	}
	return views
}

func SumEndlessAisleTemplateView(view *EndlessAisleTemplateView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedDurationMinutes) + parsedCeiling, nil
}

// EndlessAisleTemplateReport totals of endless aisle templates by title.
type EndlessAisleTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleTemplateReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleTemplateReport(title string, items []*EndlessAisleTemplate, clockValue clock.Clock) *EndlessAisleTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &EndlessAisleTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// EndlessAisleTemplateService moves endless aisle templates through their life cycle and keeps a journal of
// what it did.
type EndlessAisleTemplateService struct {
	Store     EndlessAisleTemplateStore
	Validator *EndlessAisleTemplateValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *EndlessAisleTemplateService) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleTemplateService) Open(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle template %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleTemplateStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (e *EndlessAisleTemplateService) Close(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle template %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleTemplateStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (e *EndlessAisleTemplateService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleTemplateService(store EndlessAisleTemplateStore, clockValue clock.Clock) *EndlessAisleTemplateService {
	return &EndlessAisleTemplateService{
		Store:     store,
		Validator: DefaultEndlessAisleTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func EndlessAisleTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func EndlessAisleTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
