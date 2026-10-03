package allocation

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramMappingStatus where a planogram mapping is in its life cycle.
type PlanogramMappingStatus string

const (
	PlanogramMappingStatusIdle     PlanogramMappingStatus = "idle"
	PlanogramMappingStatusWarming  PlanogramMappingStatus = "warming"
	PlanogramMappingStatusReady    PlanogramMappingStatus = "ready"
	PlanogramMappingStatusDraining PlanogramMappingStatus = "draining"
	PlanogramMappingStatusStopped  PlanogramMappingStatus = "stopped"
)

// PlanogramMapping is the record of a planogram mapping and its current status.
type PlanogramMapping struct {
	Code      string
	Title     string
	Ceiling   float64
	CreatedAt int
	VendorID  string
	Status    PlanogramMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramMapping) IsTerminal() bool {
	switch p.Status {
	case PlanogramMappingStatusStopped:
		return true
	}
	return false
}

func (p *PlanogramMapping) CanMoveTo(next PlanogramMappingStatus) bool {
	switch p.Status {
	case PlanogramMappingStatusIdle:
		switch next {
		case PlanogramMappingStatusWarming, PlanogramMappingStatusReady:
			return true
		}
		return false
	case PlanogramMappingStatusWarming:
		switch next {
		case PlanogramMappingStatusReady, PlanogramMappingStatusStopped:
			return true
		}
		return false
	case PlanogramMappingStatusReady:
		return next == PlanogramMappingStatusDraining || next == PlanogramMappingStatusStopped
	case PlanogramMappingStatusDraining:
		switch next {
		case PlanogramMappingStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramMapping) MoveTo(next PlanogramMappingStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram mapping %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramMapping) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PlanogramMapping) WeightedLoad() float64 {
	return math.Round(float64(p.CreatedAt)*p.Ceiling*100) / 100
}

func (p *PlanogramMapping) Copy() *PlanogramMapping {
	return &PlanogramMapping{
		Code:      p.Code,
		Title:     p.Title,
		Ceiling:   p.Ceiling,
		CreatedAt: p.CreatedAt,
		VendorID:  p.VendorID,
		Status:    p.Status,
	}
}

func (p *PlanogramMapping) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPlanogramMapping starts a planogram mapping in status idle.
func NewPlanogramMapping(code string, title string) *PlanogramMapping {
	return &PlanogramMapping{
		Code:      code,
		Title:     title,
		Ceiling:   0.0,
		CreatedAt: 0,
		VendorID:  "",
		Status:    PlanogramMappingStatusIdle,
	}
}

// PlanogramMappingRule is a rule a planogram mapping must pass. Check returns its problems, or none.
type PlanogramMappingRule interface {
	Check(item *PlanogramMapping) []string
}

type PlanogramMappingTitleLengthRule struct {
	MaxLength int
}

var _ PlanogramMappingRule = (*PlanogramMappingTitleLengthRule)(nil)

func (p *PlanogramMappingTitleLengthRule) Check(item *PlanogramMapping) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramMappingRequiredVendorIDRule struct {
	Message string
}

var _ PlanogramMappingRule = (*PlanogramMappingRequiredVendorIDRule)(nil)

func (p *PlanogramMappingRequiredVendorIDRule) Check(item *PlanogramMapping) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramMappingCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramMappingRule = (*PlanogramMappingCeilingRangeRule)(nil)

func (p *PlanogramMappingCeilingRangeRule) Check(item *PlanogramMapping) []string {
	value := item.Ceiling
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramMappingVendorIDLengthRule struct {
	MaxLength int
}

var _ PlanogramMappingRule = (*PlanogramMappingVendorIDLengthRule)(nil)

func (p *PlanogramMappingVendorIDLengthRule) Check(item *PlanogramMapping) []string {
	size := len(item.VendorID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramMappingCodePrefixRule struct {
	Prefix string
}

var _ PlanogramMappingRule = (*PlanogramMappingCodePrefixRule)(nil)

func (p *PlanogramMappingCodePrefixRule) Check(item *PlanogramMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramMappingRequiredTitleRule struct {
	Message string
}

var _ PlanogramMappingRule = (*PlanogramMappingRequiredTitleRule)(nil)

func (p *PlanogramMappingRequiredTitleRule) Check(item *PlanogramMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramMappingValidator runs every rule of a planogram mapping.
type PlanogramMappingValidator struct {
	Rules []PlanogramMappingRule
}

func (p *PlanogramMappingValidator) Validate(item *PlanogramMapping) []string {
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

func (p *PlanogramMappingValidator) RequireValid(item *PlanogramMapping) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramMappingValidator) ValidateAll(items []*PlanogramMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramMappingValidator() *PlanogramMappingValidator {
	return &PlanogramMappingValidator{
		Rules: []PlanogramMappingRule{
			&PlanogramMappingTitleLengthRule{MaxLength: 3600},
			&PlanogramMappingRequiredVendorIDRule{Message: "planogram mapping needs an entry"},
			&PlanogramMappingCeilingRangeRule{Min: 2.9, Max: 4176.0},
			&PlanogramMappingVendorIDLengthRule{MaxLength: 120},
			&PlanogramMappingCodePrefixRule{Prefix: "X"},
			&PlanogramMappingRequiredTitleRule{Message: "planogram mapping needs an entry"},
		},
	}
}

// PlanogramMappingStore keeps planogram mappings by code.
type PlanogramMappingStore interface {
	Find(code string) (*PlanogramMapping, bool)
	Save(item *PlanogramMapping)
	Remove(code string) bool
	List() []*PlanogramMapping
}

// MemoryPlanogramMappingStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramMappingStore struct {
	Items map[string]*PlanogramMapping
	Order []string
}

var _ PlanogramMappingStore = (*MemoryPlanogramMappingStore)(nil)

func (m *MemoryPlanogramMappingStore) Find(code string) (*PlanogramMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramMappingStore) Save(item *PlanogramMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramMappingStore) Remove(code string) bool {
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

func (m *MemoryPlanogramMappingStore) List() []*PlanogramMapping {
	out := []*PlanogramMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramMappingStore() PlanogramMappingStore {
	return &MemoryPlanogramMappingStore{Items: map[string]*PlanogramMapping{}, Order: []string{}}
}

// CachedPlanogramMappingStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramMappingStore struct {
	Inner  PlanogramMappingStore
	Cache  *cache.TTLCache[*PlanogramMapping]
	Hits   int
	Misses int
}

var _ PlanogramMappingStore = (*CachedPlanogramMappingStore)(nil)

func (c *CachedPlanogramMappingStore) Find(code string) (*PlanogramMapping, bool) {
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

func (c *CachedPlanogramMappingStore) Save(item *PlanogramMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramMappingStore) List() []*PlanogramMapping {
	return c.Inner.List()
}

func NewCachedPlanogramMappingStore(inner PlanogramMappingStore, ttl int, clockValue clock.Clock) PlanogramMappingStore {
	return &CachedPlanogramMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramMappingQuery selects planogram mappings. Empty fields match all.
type PlanogramMappingQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (p *PlanogramMappingQuery) Matches(item *PlanogramMapping) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Ceiling < p.MinCeiling {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramMappingQuery) Apply(items []*PlanogramMapping) []*PlanogramMapping {
	matched := collections.Filter(items, func(candidate *PlanogramMapping) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramMappings(store PlanogramMappingStore, query *PlanogramMappingQuery) []*PlanogramMapping {
	return query.Apply(store.List())
}

// PlanogramMappingFactor is one step of the planogram mapping calculation.
type PlanogramMappingFactor interface {
	Describe() string
	Adjust(item *PlanogramMapping, value float64) float64
}

type TitlePlanogramMappingAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramMappingFactor = (*TitlePlanogramMappingAdjuster)(nil)

func (tpma *TitlePlanogramMappingAdjuster) Describe() string {
	return "by title"
}

func (tpma *TitlePlanogramMappingAdjuster) Adjust(item *PlanogramMapping, value float64) float64 {
	factor, ok := tpma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPlanogramMappingAdjuster struct {
	Step float64
}

var _ PlanogramMappingFactor = (*RoundingPlanogramMappingAdjuster)(nil)

func (r *RoundingPlanogramMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramMappingAdjuster) Adjust(item *PlanogramMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPlanogramMappingAdjuster struct {
	Percent float64
}

var _ PlanogramMappingFactor = (*PercentPlanogramMappingAdjuster)(nil)

func (p *PercentPlanogramMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramMappingAdjuster) Adjust(item *PlanogramMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPlanogramMappingAdjuster struct {
	Minimum float64
}

var _ PlanogramMappingFactor = (*MinimumPlanogramMappingAdjuster)(nil)

func (m *MinimumPlanogramMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramMappingAdjuster) Adjust(item *PlanogramMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PlanogramMappingEngine runs the planogram mapping steps in order and keeps a trace of each.
type PlanogramMappingEngine struct {
	Steps   []PlanogramMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramMappingEngine) Price(item *PlanogramMapping) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PlanogramMappingEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramMappingEngine) EvaluateAll(items []*PlanogramMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPlanogramMappingEngine() *PlanogramMappingEngine {
	return &PlanogramMappingEngine{
		Steps: []PlanogramMappingFactor{
			&TitlePlanogramMappingAdjuster{Factors: map[string]float64{"south": 1.17, "online": 1.08}},
			&RoundingPlanogramMappingAdjuster{Step: 0.1},
			&PercentPlanogramMappingAdjuster{Percent: 13.7},
			&MinimumPlanogramMappingAdjuster{Minimum: 46.6},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 88233.3,
	}
}

// PlanogramMappingView how screens and exports show a planogram mapping.
type PlanogramMappingView struct {
	Code        string
	TitleText   string
	Ceiling     string
	CreatedAt   string
	VendorID    string
	StatusLabel string
}

func ToPlanogramMappingView(item *PlanogramMapping) *PlanogramMappingView {
	return &PlanogramMappingView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 40),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		VendorID:    item.VendorID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramMappingViews(items []*PlanogramMapping) []*PlanogramMappingView {
	views := []*PlanogramMappingView{}
	for _, item := range items {
		views = append(views, ToPlanogramMappingView(item))
	}
	return views
}

func SumPlanogramMappingView(view *PlanogramMappingView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedCeiling + float64(parsedCreatedAt), nil
}

// PlanogramMappingBudgetFit counts how many amounts fit in a budget of 77179.0, in order.
func PlanogramMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77179.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PlanogramMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func PlanogramMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
