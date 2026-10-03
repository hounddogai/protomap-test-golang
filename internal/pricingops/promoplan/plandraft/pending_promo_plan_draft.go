// Package plandraft holds the pending promo plan draft records of pricingops's promo plan work, and the
// rules, stores, and calculations around them.
package plandraft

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

// PendingPromoPlanDraftStatus where a pending promo plan draft is in its life cycle.
type PendingPromoPlanDraftStatus string

const (
	PendingPromoPlanDraftStatusRequested PendingPromoPlanDraftStatus = "requested"
	PendingPromoPlanDraftStatusGranted   PendingPromoPlanDraftStatus = "granted"
	PendingPromoPlanDraftStatusRevoked   PendingPromoPlanDraftStatus = "revoked"
	PendingPromoPlanDraftStatusExpired   PendingPromoPlanDraftStatus = "expired"
)

// PendingPromoPlanDraft is one pending promo plan draft, with what the planners need to act on it.
type PendingPromoPlanDraft struct {
	Code            string
	Name            string
	Country         string
	DurationMinutes int
	Tags            []string
	Region          string
	Brand           string
	Currency        string
	Source          string
	Archived        bool
	Status          PendingPromoPlanDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingPromoPlanDraft) IsTerminal() bool {
	switch p.Status {
	case PendingPromoPlanDraftStatusExpired:
		return true
	}
	return false
}

func (p *PendingPromoPlanDraft) CanMoveTo(next PendingPromoPlanDraftStatus) bool {
	switch p.Status {
	case PendingPromoPlanDraftStatusRequested:
		switch next {
		case PendingPromoPlanDraftStatusExpired:
			return true
		}
		return false
	case PendingPromoPlanDraftStatusGranted:
		return next == PendingPromoPlanDraftStatusExpired
	case PendingPromoPlanDraftStatusRevoked:
		switch next {
		case PendingPromoPlanDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingPromoPlanDraft) MoveTo(next PendingPromoPlanDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending promo plan draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingPromoPlanDraft) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PendingPromoPlanDraft) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PendingPromoPlanDraft) MeasuredValue() float64 {
	return float64(p.DurationMinutes)
}

func (p *PendingPromoPlanDraft) Copy() *PendingPromoPlanDraft {
	return &PendingPromoPlanDraft{
		Code:            p.Code,
		Name:            p.Name,
		Country:         p.Country,
		DurationMinutes: p.DurationMinutes,
		Tags:            p.Tags,
		Region:          p.Region,
		Brand:           p.Brand,
		Currency:        p.Currency,
		Source:          p.Source,
		Archived:        p.Archived,
		Status:          p.Status,
	}
}

func (p *PendingPromoPlanDraft) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPendingPromoPlanDraft starts a pending promo plan draft in status requested.
func NewPendingPromoPlanDraft(code string, name string) *PendingPromoPlanDraft {
	return &PendingPromoPlanDraft{
		Code:            code,
		Name:            name,
		Country:         "",
		DurationMinutes: 0,
		Tags:            []string{},
		Region:          "",
		Brand:           "",
		Currency:        "",
		Source:          "",
		Archived:        false,
		Status:          PendingPromoPlanDraftStatusRequested,
	}
}

// PendingPromoPlanDraftRule is a rule a pending promo plan draft must pass. Check returns its problems, or
// none.
type PendingPromoPlanDraftRule interface {
	Check(item *PendingPromoPlanDraft) []string
}

type PendingPromoPlanDraftDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PendingPromoPlanDraftRule = (*PendingPromoPlanDraftDurationMinutesRangeRule)(nil)

func (p *PendingPromoPlanDraftDurationMinutesRangeRule) Check(item *PendingPromoPlanDraft) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, p.Max))
	}
	return problems
}

type PendingPromoPlanDraftRegionLengthRule struct {
	MaxLength int
}

var _ PendingPromoPlanDraftRule = (*PendingPromoPlanDraftRegionLengthRule)(nil)

func (p *PendingPromoPlanDraftRegionLengthRule) Check(item *PendingPromoPlanDraft) []string {
	size := len(item.Region)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingPromoPlanDraftRequiredNameRule struct {
	Message string
}

var _ PendingPromoPlanDraftRule = (*PendingPromoPlanDraftRequiredNameRule)(nil)

func (p *PendingPromoPlanDraftRequiredNameRule) Check(item *PendingPromoPlanDraft) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingPromoPlanDraftCountryLengthRule struct {
	MaxLength int
}

var _ PendingPromoPlanDraftRule = (*PendingPromoPlanDraftCountryLengthRule)(nil)

func (p *PendingPromoPlanDraftCountryLengthRule) Check(item *PendingPromoPlanDraft) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingPromoPlanDraftCodePrefixRule struct {
	Prefix string
}

var _ PendingPromoPlanDraftRule = (*PendingPromoPlanDraftCodePrefixRule)(nil)

func (p *PendingPromoPlanDraftCodePrefixRule) Check(item *PendingPromoPlanDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingPromoPlanDraftNameLengthRule struct {
	MaxLength int
}

var _ PendingPromoPlanDraftRule = (*PendingPromoPlanDraftNameLengthRule)(nil)

func (p *PendingPromoPlanDraftNameLengthRule) Check(item *PendingPromoPlanDraft) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingPromoPlanDraftValidator runs every rule of a pending promo plan draft.
type PendingPromoPlanDraftValidator struct {
	Rules []PendingPromoPlanDraftRule
}

func (p *PendingPromoPlanDraftValidator) Validate(item *PendingPromoPlanDraft) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingPromoPlanDraftValidator) RequireValid(item *PendingPromoPlanDraft) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingPromoPlanDraftValidator) ValidateAll(items []*PendingPromoPlanDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingPromoPlanDraftValidator() *PendingPromoPlanDraftValidator {
	return &PendingPromoPlanDraftValidator{
		Rules: []PendingPromoPlanDraftRule{
			&PendingPromoPlanDraftDurationMinutesRangeRule{Min: 16, Max: 64},
			&PendingPromoPlanDraftRegionLengthRule{MaxLength: 255},
			&PendingPromoPlanDraftRequiredNameRule{Message: "pending promo plan draft needs this field"},
			&PendingPromoPlanDraftCountryLengthRule{MaxLength: 64},
			&PendingPromoPlanDraftCodePrefixRule{Prefix: "ACM"},
			&PendingPromoPlanDraftNameLengthRule{MaxLength: 32},
		},
	}
}

// PendingPromoPlanDraftStore keeps pending promo plan drafts by code.
type PendingPromoPlanDraftStore interface {
	Find(code string) (*PendingPromoPlanDraft, bool)
	Save(item *PendingPromoPlanDraft)
	Remove(code string) bool
	List() []*PendingPromoPlanDraft
}

// MemoryPendingPromoPlanDraftStore keeps records in memory, in the order they were first saved.
type MemoryPendingPromoPlanDraftStore struct {
	Items map[string]*PendingPromoPlanDraft
	Order []string
}

var _ PendingPromoPlanDraftStore = (*MemoryPendingPromoPlanDraftStore)(nil)

func (m *MemoryPendingPromoPlanDraftStore) Find(code string) (*PendingPromoPlanDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingPromoPlanDraftStore) Save(item *PendingPromoPlanDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingPromoPlanDraftStore) Remove(code string) bool {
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

func (m *MemoryPendingPromoPlanDraftStore) List() []*PendingPromoPlanDraft {
	out := []*PendingPromoPlanDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingPromoPlanDraftStore() PendingPromoPlanDraftStore {
	return &MemoryPendingPromoPlanDraftStore{Items: map[string]*PendingPromoPlanDraft{}, Order: []string{}}
}

// CachedPendingPromoPlanDraftStore serves reads from a short-lived cache in front of another store.
type CachedPendingPromoPlanDraftStore struct {
	Inner  PendingPromoPlanDraftStore
	Cache  *cache.TTLCache[*PendingPromoPlanDraft]
	Hits   int
	Misses int
}

var _ PendingPromoPlanDraftStore = (*CachedPendingPromoPlanDraftStore)(nil)

func (c *CachedPendingPromoPlanDraftStore) Find(code string) (*PendingPromoPlanDraft, bool) {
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

func (c *CachedPendingPromoPlanDraftStore) Save(item *PendingPromoPlanDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingPromoPlanDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingPromoPlanDraftStore) List() []*PendingPromoPlanDraft {
	return c.Inner.List()
}

func NewCachedPendingPromoPlanDraftStore(inner PendingPromoPlanDraftStore, ttl int, clockValue clock.Clock) PendingPromoPlanDraftStore {
	return &CachedPendingPromoPlanDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingPromoPlanDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingPromoPlanDraftQuery selects pending promo plan drafts. Empty fields match all.
type PendingPromoPlanDraftQuery struct {
	Country            string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (p *PendingPromoPlanDraftQuery) Matches(item *PendingPromoPlanDraft) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.DurationMinutes < p.MinDurationMinutes {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingPromoPlanDraftQuery) Apply(items []*PendingPromoPlanDraft) []*PendingPromoPlanDraft {
	matched := collections.Filter(items, func(candidate *PendingPromoPlanDraft) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingPromoPlanDrafts(store PendingPromoPlanDraftStore, query *PendingPromoPlanDraftQuery) []*PendingPromoPlanDraft {
	return query.Apply(store.List())
}

// PendingPromoPlanDraftFactor is one step of the pending promo plan draft calculation.
type PendingPromoPlanDraftFactor interface {
	Describe() string
	Adjust(item *PendingPromoPlanDraft, value float64) float64
}

type PendingPromoPlanDraftDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ PendingPromoPlanDraftFactor = (*PendingPromoPlanDraftDurationMinutesOffsetAdjuster)(nil)

func (p *PendingPromoPlanDraftDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", p.Weight)
}

func (p *PendingPromoPlanDraftDurationMinutesOffsetAdjuster) Adjust(item *PendingPromoPlanDraft, value float64) float64 {
	return value + float64(item.DurationMinutes)*p.Weight
}

type CapPendingPromoPlanDraftAdjuster struct {
	Cap float64
}

var _ PendingPromoPlanDraftFactor = (*CapPendingPromoPlanDraftAdjuster)(nil)

func (c *CapPendingPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingPromoPlanDraftAdjuster) Adjust(item *PendingPromoPlanDraft, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPendingPromoPlanDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingPromoPlanDraftFactor = (*TieredPendingPromoPlanDraftAdjuster)(nil)

func (tpppda *TieredPendingPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpppda.Bounds))
}

func (tpppda *TieredPendingPromoPlanDraftAdjuster) Adjust(item *PendingPromoPlanDraft, value float64) float64 {
	for index := range len(tpppda.Bounds) {
		if value <= tpppda.Bounds[index] && index < len(tpppda.Rates) {
			return value * tpppda.Rates[index]
		}
	}
	return value
}

type PercentPendingPromoPlanDraftAdjuster struct {
	Percent float64
}

var _ PendingPromoPlanDraftFactor = (*PercentPendingPromoPlanDraftAdjuster)(nil)

func (p *PercentPendingPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingPromoPlanDraftAdjuster) Adjust(item *PendingPromoPlanDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPendingPromoPlanDraftAdjuster struct {
	Step float64
}

var _ PendingPromoPlanDraftFactor = (*RoundingPendingPromoPlanDraftAdjuster)(nil)

func (r *RoundingPendingPromoPlanDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingPromoPlanDraftAdjuster) Adjust(item *PendingPromoPlanDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CountryPendingPromoPlanDraftAdjuster struct {
	Factors map[string]float64
}

var _ PendingPromoPlanDraftFactor = (*CountryPendingPromoPlanDraftAdjuster)(nil)

func (c *CountryPendingPromoPlanDraftAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPendingPromoPlanDraftAdjuster) Adjust(item *PendingPromoPlanDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PendingPromoPlanDraftEngine runs the pending promo plan draft steps in order and keeps a trace of each.
type PendingPromoPlanDraftEngine struct {
	Steps   []PendingPromoPlanDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingPromoPlanDraftEngine) Evaluate(item *PendingPromoPlanDraft) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingPromoPlanDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingPromoPlanDraftEngine) EvaluateAll(items []*PendingPromoPlanDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingPromoPlanDraftEngine() *PendingPromoPlanDraftEngine {
	return &PendingPromoPlanDraftEngine{
		Steps: []PendingPromoPlanDraftFactor{
			&PendingPromoPlanDraftDurationMinutesOffsetAdjuster{Weight: 1.84},
			&CapPendingPromoPlanDraftAdjuster{Cap: 5922.0},
			&TieredPendingPromoPlanDraftAdjuster{
				Bounds: []float64{588.0, 1097.0, 9156.0, 9863.0},
				Rates:  []float64{0.97, 1.19, 0.88, 0.94},
			},
			&PercentPendingPromoPlanDraftAdjuster{Percent: -13.6},
			&RoundingPendingPromoPlanDraftAdjuster{Step: 0.05},
			&CountryPendingPromoPlanDraftAdjuster{Factors: map[string]float64{"south": 1.13, "west": 0.9}},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 27894.8,
	}
}

// PendingPromoPlanDraftReport totals of pending promo plan drafts by country.
type PendingPromoPlanDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingPromoPlanDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingPromoPlanDraftReport) Render() string {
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

func BuildPendingPromoPlanDraftReport(title string, items []*PendingPromoPlanDraft, clockValue clock.Clock) *PendingPromoPlanDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PendingPromoPlanDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingPromoPlanDraftDesk moves pending promo plan drafts through their life cycle and keeps a journal of
// what it did.
type PendingPromoPlanDraftDesk struct {
	Store     PendingPromoPlanDraftStore
	Validator *PendingPromoPlanDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingPromoPlanDraftEngine
}

func (p *PendingPromoPlanDraftDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingPromoPlanDraftDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending promo plan draft %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingPromoPlanDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PendingPromoPlanDraftDesk) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending promo plan draft %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingPromoPlanDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PendingPromoPlanDraftDesk) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending promo plan draft %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingPromoPlanDraftDesk) ReviewStale(cutoff int) int {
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

func NewPendingPromoPlanDraftDesk(store PendingPromoPlanDraftStore, clockValue clock.Clock) *PendingPromoPlanDraftDesk {
	return &PendingPromoPlanDraftDesk{
		Store:     store,
		Validator: DefaultPendingPromoPlanDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingPromoPlanDraftEngine(),
	}
}

// PendingPromoPlanDraftBudgetFit counts how many amounts fit in a budget of 95355.0, in order.
func PendingPromoPlanDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95355.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingPromoPlanDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
