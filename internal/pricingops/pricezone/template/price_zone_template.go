// Package template holds the price zone template records of pricingops's price zone work, and the rules,
// stores, and calculations around them.
package template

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneTemplateStatus where a price zone template is in its life cycle.
type PriceZoneTemplateStatus string

const (
	PriceZoneTemplateStatusIdle     PriceZoneTemplateStatus = "idle"
	PriceZoneTemplateStatusWarming  PriceZoneTemplateStatus = "warming"
	PriceZoneTemplateStatusReady    PriceZoneTemplateStatus = "ready"
	PriceZoneTemplateStatusDraining PriceZoneTemplateStatus = "draining"
	PriceZoneTemplateStatusStopped  PriceZoneTemplateStatus = "stopped"
)

// PriceZoneTemplate is a price zone template as the price zone team keeps it.
type PriceZoneTemplate struct {
	Code         string
	Title        string
	ExpiresAt    int
	Country      string
	Attributes   map[string]string
	Phone        string
	Score        float64
	GraceDays    int
	Attempts     int
	ContactEmail string
	Status       PriceZoneTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneTemplate) IsTerminal() bool {
	switch p.Status {
	case PriceZoneTemplateStatusStopped:
		return true
	}
	return false
}

func (p *PriceZoneTemplate) CanMoveTo(next PriceZoneTemplateStatus) bool {
	switch p.Status {
	case PriceZoneTemplateStatusIdle:
		return next == PriceZoneTemplateStatusWarming || next == PriceZoneTemplateStatusStopped
	case PriceZoneTemplateStatusWarming:
		return next == PriceZoneTemplateStatusDraining || next == PriceZoneTemplateStatusStopped
	case PriceZoneTemplateStatusReady:
		return next == PriceZoneTemplateStatusDraining || next == PriceZoneTemplateStatusStopped
	case PriceZoneTemplateStatusDraining:
		return next == PriceZoneTemplateStatusStopped
	}
	return false
}

func (p *PriceZoneTemplate) MoveTo(next PriceZoneTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PriceZoneTemplate) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PriceZoneTemplate) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PriceZoneTemplate) ProjectedVolume() float64 {
	return math.Round(float64(p.ExpiresAt)*float64(p.Attempts)*100) / 100
}

func (p *PriceZoneTemplate) Copy() *PriceZoneTemplate {
	return &PriceZoneTemplate{
		Code:         p.Code,
		Title:        p.Title,
		ExpiresAt:    p.ExpiresAt,
		Country:      p.Country,
		Attributes:   p.Attributes,
		Phone:        p.Phone,
		Score:        p.Score,
		GraceDays:    p.GraceDays,
		Attempts:     p.Attempts,
		ContactEmail: p.ContactEmail,
		Status:       p.Status,
	}
}

func (p *PriceZoneTemplate) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPriceZoneTemplate starts a price zone template in status idle.
func NewPriceZoneTemplate(code string, title string) *PriceZoneTemplate {
	return &PriceZoneTemplate{
		Code:         code,
		Title:        title,
		ExpiresAt:    0,
		Country:      "",
		Attributes:   map[string]string{},
		Phone:        "",
		Score:        0.0,
		GraceDays:    0,
		Attempts:     0,
		ContactEmail: "",
		Status:       PriceZoneTemplateStatusIdle,
	}
}

// PriceZoneTemplateRule is a rule a price zone template must pass. Check returns its problems, or none.
type PriceZoneTemplateRule interface {
	Check(item *PriceZoneTemplate) []string
}

type PriceZoneTemplateCountryLengthRule struct {
	MaxLength int
}

var _ PriceZoneTemplateRule = (*PriceZoneTemplateCountryLengthRule)(nil)

func (p *PriceZoneTemplateCountryLengthRule) Check(item *PriceZoneTemplate) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneTemplateGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneTemplateRule = (*PriceZoneTemplateGraceDaysRangeRule)(nil)

func (p *PriceZoneTemplateGraceDaysRangeRule) Check(item *PriceZoneTemplate) []string {
	value := item.GraceDays
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneTemplateCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneTemplateRule = (*PriceZoneTemplateCodeLengthRule)(nil)

func (p *PriceZoneTemplateCodeLengthRule) Check(item *PriceZoneTemplate) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneTemplateRequiredCodeRule struct {
	Message string
}

var _ PriceZoneTemplateRule = (*PriceZoneTemplateRequiredCodeRule)(nil)

func (p *PriceZoneTemplateRequiredCodeRule) Check(item *PriceZoneTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneTemplateScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneTemplateRule = (*PriceZoneTemplateScoreRangeRule)(nil)

func (p *PriceZoneTemplateScoreRangeRule) Check(item *PriceZoneTemplate) []string {
	value := item.Score
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneTemplateExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneTemplateRule = (*PriceZoneTemplateExpiresAtRangeRule)(nil)

func (p *PriceZoneTemplateExpiresAtRangeRule) Check(item *PriceZoneTemplate) []string {
	value := item.ExpiresAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PriceZoneTemplateValidator runs every rule of a price zone template.
type PriceZoneTemplateValidator struct {
	Rules []PriceZoneTemplateRule
}

func (p *PriceZoneTemplateValidator) Validate(item *PriceZoneTemplate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceZoneTemplateValidator) RequireValid(item *PriceZoneTemplate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneTemplateValidator) ValidateAll(items []*PriceZoneTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneTemplateValidator() *PriceZoneTemplateValidator {
	return &PriceZoneTemplateValidator{
		Rules: []PriceZoneTemplateRule{
			&PriceZoneTemplateCountryLengthRule{MaxLength: 120},
			&PriceZoneTemplateGraceDaysRangeRule{Min: 64, Max: 3600},
			&PriceZoneTemplateCodeLengthRule{MaxLength: 3600},
			&PriceZoneTemplateRequiredCodeRule{Message: "price zone template needs this field"},
			&PriceZoneTemplateScoreRangeRule{Min: 3.5, Max: 2311.8},
			&PriceZoneTemplateExpiresAtRangeRule{Min: 32, Max: 1000},
		},
	}
}

// PriceZoneTemplateStore keeps price zone templates by code.
type PriceZoneTemplateStore interface {
	Find(code string) (*PriceZoneTemplate, bool)
	Save(item *PriceZoneTemplate)
	Remove(code string) bool
	List() []*PriceZoneTemplate
}

// MemoryPriceZoneTemplateStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneTemplateStore struct {
	Items map[string]*PriceZoneTemplate
	Order []string
}

var _ PriceZoneTemplateStore = (*MemoryPriceZoneTemplateStore)(nil)

func (m *MemoryPriceZoneTemplateStore) Find(code string) (*PriceZoneTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneTemplateStore) Save(item *PriceZoneTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneTemplateStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneTemplateStore) List() []*PriceZoneTemplate {
	out := []*PriceZoneTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneTemplateStore() PriceZoneTemplateStore {
	return &MemoryPriceZoneTemplateStore{Items: map[string]*PriceZoneTemplate{}, Order: []string{}}
}

// CachedPriceZoneTemplateStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneTemplateStore struct {
	Inner  PriceZoneTemplateStore
	Cache  *cache.TTLCache[*PriceZoneTemplate]
	Hits   int
	Misses int
}

var _ PriceZoneTemplateStore = (*CachedPriceZoneTemplateStore)(nil)

func (c *CachedPriceZoneTemplateStore) Find(code string) (*PriceZoneTemplate, bool) {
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

func (c *CachedPriceZoneTemplateStore) Save(item *PriceZoneTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneTemplateStore) List() []*PriceZoneTemplate {
	return c.Inner.List()
}

func NewCachedPriceZoneTemplateStore(inner PriceZoneTemplateStore, ttl int, clockValue clock.Clock) PriceZoneTemplateStore {
	return &CachedPriceZoneTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneTemplateQuery selects price zone templates. Empty fields match all.
type PriceZoneTemplateQuery struct {
	Country  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (p *PriceZoneTemplateQuery) Matches(item *PriceZoneTemplate) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.Score < p.MinScore {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneTemplateQuery) Apply(items []*PriceZoneTemplate) []*PriceZoneTemplate {
	matched := collections.Filter(items, func(candidate *PriceZoneTemplate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneTemplates(store PriceZoneTemplateStore, query *PriceZoneTemplateQuery) []*PriceZoneTemplate {
	return query.Apply(store.List())
}

// PriceZoneTemplateAdjuster is one step of the price zone template calculation.
type PriceZoneTemplateAdjuster interface {
	Describe() string
	Adjust(item *PriceZoneTemplate, value float64) float64
}

type PercentPriceZoneTemplateAdjuster struct {
	Percent float64
}

var _ PriceZoneTemplateAdjuster = (*PercentPriceZoneTemplateAdjuster)(nil)

func (p *PercentPriceZoneTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneTemplateAdjuster) Adjust(item *PriceZoneTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPriceZoneTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneTemplateAdjuster = (*TieredPriceZoneTemplateAdjuster)(nil)

func (tpzta *TieredPriceZoneTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzta.Bounds))
}

func (tpzta *TieredPriceZoneTemplateAdjuster) Adjust(item *PriceZoneTemplate, value float64) float64 {
	for index := range len(tpzta.Bounds) {
		if value <= tpzta.Bounds[index] && index < len(tpzta.Rates) {
			return value * tpzta.Rates[index]
		}
	}
	return value
}

type RoundingPriceZoneTemplateAdjuster struct {
	Step float64
}

var _ PriceZoneTemplateAdjuster = (*RoundingPriceZoneTemplateAdjuster)(nil)

func (r *RoundingPriceZoneTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneTemplateAdjuster) Adjust(item *PriceZoneTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PriceZoneTemplateScoreOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneTemplateAdjuster = (*PriceZoneTemplateScoreOffsetAdjuster)(nil)

func (p *PriceZoneTemplateScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", p.Weight)
}

func (p *PriceZoneTemplateScoreOffsetAdjuster) Adjust(item *PriceZoneTemplate, value float64) float64 {
	return value + item.Score*p.Weight
}

// PriceZoneTemplateEngine runs the price zone template steps in order and keeps a trace of each.
type PriceZoneTemplateEngine struct {
	Steps   []PriceZoneTemplateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneTemplateEngine) Compute(item *PriceZoneTemplate) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneTemplateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneTemplateEngine) EvaluateAll(items []*PriceZoneTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceZoneTemplateEngine() *PriceZoneTemplateEngine {
	return &PriceZoneTemplateEngine{
		Steps: []PriceZoneTemplateAdjuster{
			&PercentPriceZoneTemplateAdjuster{Percent: 16.7},
			&TieredPriceZoneTemplateAdjuster{
				Bounds: []float64{4098.0, 5264.0, 7846.0},
				Rates:  []float64{1.13, 0.85, 1.03},
			},
			&RoundingPriceZoneTemplateAdjuster{Step: 5.0},
			&PriceZoneTemplateScoreOffsetAdjuster{Weight: 1.32},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 41260.8,
	}
}

// PriceZoneTemplateReport totals of price zone templates by country.
type PriceZoneTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneTemplateReport) Render() string {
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

func BuildPriceZoneTemplateReport(title string, items []*PriceZoneTemplate, clockValue clock.Clock) *PriceZoneTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &PriceZoneTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceZoneTemplateService moves price zone templates through their life cycle and keeps a journal of what it
// did.
type PriceZoneTemplateService struct {
	Store     PriceZoneTemplateStore
	Validator *PriceZoneTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneTemplateEngine
}

func (p *PriceZoneTemplateService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneTemplateService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone template %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneTemplateStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PriceZoneTemplateService) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone template %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneTemplateStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PriceZoneTemplateService) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone template %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneTemplateService) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewPriceZoneTemplateService(store PriceZoneTemplateStore, clockValue clock.Clock) *PriceZoneTemplateService {
	return &PriceZoneTemplateService{
		Store:     store,
		Validator: DefaultPriceZoneTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneTemplateEngine(),
	}
}

func MergePriceZoneTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PriceZoneTemplateBudgetFit counts how many amounts fit in a budget of 86597.0, in order.
func PriceZoneTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86597.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyPriceZoneTemplate names the band a price zone template score falls in.
func ClassifyPriceZoneTemplate(score float64) string {
	if score < 3.4 {
		return "medium"
	}
	if score < 25.4 {
		return "critical"
	}
	return "watch"
}
