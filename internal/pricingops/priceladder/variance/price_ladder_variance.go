// Package variance holds the price ladder variance records of pricingops's price ladder work, and the rules,
// stores, and calculations around them.
package variance

import (
	"fmt"
	"maps"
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

// PriceLadderVarianceStatus where a price ladder variance is in its life cycle.
type PriceLadderVarianceStatus string

const (
	PriceLadderVarianceStatusIdle     PriceLadderVarianceStatus = "idle"
	PriceLadderVarianceStatusWarming  PriceLadderVarianceStatus = "warming"
	PriceLadderVarianceStatusReady    PriceLadderVarianceStatus = "ready"
	PriceLadderVarianceStatusDraining PriceLadderVarianceStatus = "draining"
	PriceLadderVarianceStatusStopped  PriceLadderVarianceStatus = "stopped"
)

// PriceLadderVariance is the record of a price ladder variance and its current status.
type PriceLadderVariance struct {
	Code     string
	Title    string
	Priority int
	Brand    string
	Reviewer string
	Country  string
	Category string
	Status   PriceLadderVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderVariance) IsTerminal() bool {
	switch p.Status {
	case PriceLadderVarianceStatusStopped:
		return true
	}
	return false
}

func (p *PriceLadderVariance) CanMoveTo(next PriceLadderVarianceStatus) bool {
	switch p.Status {
	case PriceLadderVarianceStatusIdle:
		return next == PriceLadderVarianceStatusStopped
	case PriceLadderVarianceStatusWarming:
		switch next {
		case PriceLadderVarianceStatusReady, PriceLadderVarianceStatusStopped:
			return true
		}
		return false
	case PriceLadderVarianceStatusReady:
		switch next {
		case PriceLadderVarianceStatusDraining, PriceLadderVarianceStatusStopped:
			return true
		}
		return false
	case PriceLadderVarianceStatusDraining:
		switch next {
		case PriceLadderVarianceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderVariance) MoveTo(next PriceLadderVarianceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder variance %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderVariance) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PriceLadderVariance) MeasuredValue() float64 {
	return float64(p.Priority)
}

func (p *PriceLadderVariance) Copy() *PriceLadderVariance {
	return &PriceLadderVariance{
		Code:     p.Code,
		Title:    p.Title,
		Priority: p.Priority,
		Brand:    p.Brand,
		Reviewer: p.Reviewer,
		Country:  p.Country,
		Category: p.Category,
		Status:   p.Status,
	}
}

func (p *PriceLadderVariance) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPriceLadderVariance starts a price ladder variance in status idle.
func NewPriceLadderVariance(code string, title string) *PriceLadderVariance {
	return &PriceLadderVariance{
		Code:     code,
		Title:    title,
		Priority: 0,
		Brand:    "",
		Reviewer: "",
		Country:  "",
		Category: "",
		Status:   PriceLadderVarianceStatusIdle,
	}
}

// PriceLadderVarianceRule is a rule a price ladder variance must pass. Check returns its problems, or none.
type PriceLadderVarianceRule interface {
	Check(item *PriceLadderVariance) []string
}

type PriceLadderVarianceReviewerLengthRule struct {
	MaxLength int
}

var _ PriceLadderVarianceRule = (*PriceLadderVarianceReviewerLengthRule)(nil)

func (p *PriceLadderVarianceReviewerLengthRule) Check(item *PriceLadderVariance) []string {
	size := len(item.Reviewer)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderVarianceCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderVarianceRule = (*PriceLadderVarianceCodePrefixRule)(nil)

func (p *PriceLadderVarianceCodePrefixRule) Check(item *PriceLadderVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceLadderVarianceRequiredReviewerRule struct {
	Message string
}

var _ PriceLadderVarianceRule = (*PriceLadderVarianceRequiredReviewerRule)(nil)

func (p *PriceLadderVarianceRequiredReviewerRule) Check(item *PriceLadderVariance) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderVarianceRequiredBrandRule struct {
	Message string
}

var _ PriceLadderVarianceRule = (*PriceLadderVarianceRequiredBrandRule)(nil)

func (p *PriceLadderVarianceRequiredBrandRule) Check(item *PriceLadderVariance) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderVarianceTitleLengthRule struct {
	MaxLength int
}

var _ PriceLadderVarianceRule = (*PriceLadderVarianceTitleLengthRule)(nil)

func (p *PriceLadderVarianceTitleLengthRule) Check(item *PriceLadderVariance) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderVarianceValidator runs every rule of a price ladder variance.
type PriceLadderVarianceValidator struct {
	Rules []PriceLadderVarianceRule
}

func (p *PriceLadderVarianceValidator) Validate(item *PriceLadderVariance) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderVarianceValidator) RequireValid(item *PriceLadderVariance) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderVarianceValidator) ValidateAll(items []*PriceLadderVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderVarianceValidator() *PriceLadderVarianceValidator {
	return &PriceLadderVarianceValidator{
		Rules: []PriceLadderVarianceRule{
			&PriceLadderVarianceReviewerLengthRule{MaxLength: 64},
			&PriceLadderVarianceCodePrefixRule{Prefix: "Q"},
			&PriceLadderVarianceRequiredReviewerRule{Message: "price ladder variance needs this field"},
			&PriceLadderVarianceRequiredBrandRule{Message: "price ladder variance needs an entry"},
			&PriceLadderVarianceTitleLengthRule{MaxLength: 64},
		},
	}
}

// PriceLadderVarianceStore keeps price ladder variances by code.
type PriceLadderVarianceStore interface {
	Find(code string) (*PriceLadderVariance, bool)
	Save(item *PriceLadderVariance)
	Remove(code string) bool
	List() []*PriceLadderVariance
}

// MemoryPriceLadderVarianceStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderVarianceStore struct {
	Items map[string]*PriceLadderVariance
	Order []string
}

var _ PriceLadderVarianceStore = (*MemoryPriceLadderVarianceStore)(nil)

func (m *MemoryPriceLadderVarianceStore) Find(code string) (*PriceLadderVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderVarianceStore) Save(item *PriceLadderVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderVarianceStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderVarianceStore) List() []*PriceLadderVariance {
	out := []*PriceLadderVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderVarianceStore() PriceLadderVarianceStore {
	return &MemoryPriceLadderVarianceStore{Items: map[string]*PriceLadderVariance{}, Order: []string{}}
}

// CachedPriceLadderVarianceStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderVarianceStore struct {
	Inner  PriceLadderVarianceStore
	Cache  *cache.TTLCache[*PriceLadderVariance]
	Hits   int
	Misses int
}

var _ PriceLadderVarianceStore = (*CachedPriceLadderVarianceStore)(nil)

func (c *CachedPriceLadderVarianceStore) Find(code string) (*PriceLadderVariance, bool) {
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

func (c *CachedPriceLadderVarianceStore) Save(item *PriceLadderVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderVarianceStore) List() []*PriceLadderVariance {
	return c.Inner.List()
}

func NewCachedPriceLadderVarianceStore(inner PriceLadderVarianceStore, ttl int, clockValue clock.Clock) PriceLadderVarianceStore {
	return &CachedPriceLadderVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderVarianceQuery selects price ladder variances. Empty fields match all.
type PriceLadderVarianceQuery struct {
	Country     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (p *PriceLadderVarianceQuery) Matches(item *PriceLadderVariance) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.Priority < p.MinPriority {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderVarianceQuery) Apply(items []*PriceLadderVariance) []*PriceLadderVariance {
	matched := collections.Filter(items, func(candidate *PriceLadderVariance) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderVariances(store PriceLadderVarianceStore, query *PriceLadderVarianceQuery) []*PriceLadderVariance {
	return query.Apply(store.List())
}

// PriceLadderVarianceView how screens and exports show a price ladder variance.
type PriceLadderVarianceView struct {
	Code         string
	Title        string
	PriorityText string
	BrandText    string
	Reviewer     string
	Country      string
	Category     string
	StatusLabel  string
}

func ToPriceLadderVarianceView(item *PriceLadderVariance) *PriceLadderVarianceView {
	return &PriceLadderVarianceView{
		Code:         item.Code,
		Title:        item.Title,
		PriorityText: strconv.Itoa(item.Priority),
		BrandText:    text.Truncate(item.Brand, 80),
		Reviewer:     text.Truncate(item.Reviewer, 64),
		Country:      text.Truncate(item.Country, 40),
		Category:     item.Category,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderVarianceViews(items []*PriceLadderVariance) []*PriceLadderVarianceView {
	views := []*PriceLadderVarianceView{}
	for _, item := range items {
		views = append(views, ToPriceLadderVarianceView(item))
	}
	return views
}

func SumPriceLadderVarianceView(view *PriceLadderVarianceView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedPriority), nil
}

// PriceLadderVarianceReport totals of price ladder variances by country.
type PriceLadderVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderVarianceReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPriceLadderVarianceReport(title string, items []*PriceLadderVariance, clockValue clock.Clock) *PriceLadderVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PriceLadderVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceLadderVarianceService moves price ladder variances through their life cycle and keeps a journal of
// what it did.
type PriceLadderVarianceService struct {
	Store     PriceLadderVarianceStore
	Validator *PriceLadderVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PriceLadderVarianceService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderVarianceService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder variance %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderVarianceStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PriceLadderVarianceService) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder variance %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderVarianceStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PriceLadderVarianceService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPriceLadderVarianceService(store PriceLadderVarianceStore, clockValue clock.Clock) *PriceLadderVarianceService {
	return &PriceLadderVarianceService{
		Store:     store,
		Validator: DefaultPriceLadderVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPriceLadderVariance names the band a price ladder variance score falls in.
func ClassifyPriceLadderVariance(score float64) string {
	if score < 35.6 {
		return "medium"
	}
	if score < 42.4 {
		return "high"
	}
	if score < 45.8 {
		return "critical"
	}
	if score < 47.6 {
		return "low"
	}
	return "minimal"
}

func PriceLadderVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbePriceLadderVariance runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderVariance() int {
	policy := retry.DefaultPolicy("price-ladder-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceLadderVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
