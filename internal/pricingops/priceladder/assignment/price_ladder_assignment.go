// Package assignment holds the price ladder assignment records of pricingops's price ladder work, and the
// rules, stores, and calculations around them.
package assignment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderAssignmentStatus where a price ladder assignment is in its life cycle.
type PriceLadderAssignmentStatus string

const (
	PriceLadderAssignmentStatusCreated   PriceLadderAssignmentStatus = "created"
	PriceLadderAssignmentStatusValidated PriceLadderAssignmentStatus = "validated"
	PriceLadderAssignmentStatusPublished PriceLadderAssignmentStatus = "published"
	PriceLadderAssignmentStatusRetired   PriceLadderAssignmentStatus = "retired"
)

// PriceLadderAssignment is a price ladder assignment as the price ladder team keeps it.
type PriceLadderAssignment struct {
	Code         string
	Name         string
	GraceDays    int
	Ratio        float64
	ReorderPoint int
	Archived     bool
	Aisle        string
	Margin       float64
	CreatedAt    int
	TaxCode      string
	Status       PriceLadderAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderAssignment) IsTerminal() bool {
	switch p.Status {
	case PriceLadderAssignmentStatusRetired:
		return true
	}
	return false
}

func (p *PriceLadderAssignment) CanMoveTo(next PriceLadderAssignmentStatus) bool {
	switch p.Status {
	case PriceLadderAssignmentStatusCreated:
		return next == PriceLadderAssignmentStatusValidated || next == PriceLadderAssignmentStatusPublished
	case PriceLadderAssignmentStatusValidated:
		return next == PriceLadderAssignmentStatusPublished
	case PriceLadderAssignmentStatusPublished:
		switch next {
		case PriceLadderAssignmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderAssignment) MoveTo(next PriceLadderAssignmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder assignment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderAssignment) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PriceLadderAssignment) AdjustedVolume() float64 {
	return math.Round(p.Margin*float64(p.CreatedAt)*100) / 100
}

func (p *PriceLadderAssignment) Copy() *PriceLadderAssignment {
	return &PriceLadderAssignment{
		Code:         p.Code,
		Name:         p.Name,
		GraceDays:    p.GraceDays,
		Ratio:        p.Ratio,
		ReorderPoint: p.ReorderPoint,
		Archived:     p.Archived,
		Aisle:        p.Aisle,
		Margin:       p.Margin,
		CreatedAt:    p.CreatedAt,
		TaxCode:      p.TaxCode,
		Status:       p.Status,
	}
}

func (p *PriceLadderAssignment) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceLadderAssignment starts a price ladder assignment in status created.
func NewPriceLadderAssignment(code string, name string) *PriceLadderAssignment {
	return &PriceLadderAssignment{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		Ratio:        0.0,
		ReorderPoint: 0,
		Archived:     false,
		Aisle:        "",
		Margin:       0.0,
		CreatedAt:    0,
		TaxCode:      "",
		Status:       PriceLadderAssignmentStatusCreated,
	}
}

// PriceLadderAssignmentRule is a rule a price ladder assignment must pass. Check returns its problems, or
// none.
type PriceLadderAssignmentRule interface {
	Check(item *PriceLadderAssignment) []string
}

type PriceLadderAssignmentReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderAssignmentRule = (*PriceLadderAssignmentReorderPointRangeRule)(nil)

func (p *PriceLadderAssignmentReorderPointRangeRule) Check(item *PriceLadderAssignment) []string {
	value := item.ReorderPoint
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceLadderAssignmentRequiredTaxCodeRule struct {
	Message string
}

var _ PriceLadderAssignmentRule = (*PriceLadderAssignmentRequiredTaxCodeRule)(nil)

func (p *PriceLadderAssignmentRequiredTaxCodeRule) Check(item *PriceLadderAssignment) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderAssignmentCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderAssignmentRule = (*PriceLadderAssignmentCodePrefixRule)(nil)

func (p *PriceLadderAssignmentCodePrefixRule) Check(item *PriceLadderAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceLadderAssignmentArchivedGuardRule struct {
	Limit int
}

var _ PriceLadderAssignmentRule = (*PriceLadderAssignmentArchivedGuardRule)(nil)

func (p *PriceLadderAssignmentArchivedGuardRule) Check(item *PriceLadderAssignment) []string {
	if item.Archived && item.GraceDays > p.Limit {
		return []string{fmt.Sprintf("grace days %v exceeds %v while archived", item.GraceDays, p.Limit)}
	}
	return []string{}
}

// PriceLadderAssignmentValidator runs every rule of a price ladder assignment.
type PriceLadderAssignmentValidator struct {
	Rules []PriceLadderAssignmentRule
}

func (p *PriceLadderAssignmentValidator) Validate(item *PriceLadderAssignment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderAssignmentValidator) RequireValid(item *PriceLadderAssignment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderAssignmentValidator) ValidateAll(items []*PriceLadderAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderAssignmentValidator() *PriceLadderAssignmentValidator {
	return &PriceLadderAssignmentValidator{
		Rules: []PriceLadderAssignmentRule{
			&PriceLadderAssignmentReorderPointRangeRule{Min: 16, Max: 86400},
			&PriceLadderAssignmentRequiredTaxCodeRule{Message: "price ladder assignment needs a value"},
			&PriceLadderAssignmentCodePrefixRule{Prefix: "X"},
			&PriceLadderAssignmentArchivedGuardRule{Limit: 1000},
		},
	}
}

// PriceLadderAssignmentStore keeps price ladder assignments by code.
type PriceLadderAssignmentStore interface {
	Find(code string) (*PriceLadderAssignment, bool)
	Save(item *PriceLadderAssignment)
	Remove(code string) bool
	List() []*PriceLadderAssignment
}

// MemoryPriceLadderAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderAssignmentStore struct {
	Items map[string]*PriceLadderAssignment
	Order []string
}

var _ PriceLadderAssignmentStore = (*MemoryPriceLadderAssignmentStore)(nil)

func (m *MemoryPriceLadderAssignmentStore) Find(code string) (*PriceLadderAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderAssignmentStore) Save(item *PriceLadderAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderAssignmentStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderAssignmentStore) List() []*PriceLadderAssignment {
	out := []*PriceLadderAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderAssignmentStore() PriceLadderAssignmentStore {
	return &MemoryPriceLadderAssignmentStore{Items: map[string]*PriceLadderAssignment{}, Order: []string{}}
}

// CachedPriceLadderAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderAssignmentStore struct {
	Inner  PriceLadderAssignmentStore
	Cache  *cache.TTLCache[*PriceLadderAssignment]
	Hits   int
	Misses int
}

var _ PriceLadderAssignmentStore = (*CachedPriceLadderAssignmentStore)(nil)

func (c *CachedPriceLadderAssignmentStore) Find(code string) (*PriceLadderAssignment, bool) {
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

func (c *CachedPriceLadderAssignmentStore) Save(item *PriceLadderAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderAssignmentStore) List() []*PriceLadderAssignment {
	return c.Inner.List()
}

func NewCachedPriceLadderAssignmentStore(inner PriceLadderAssignmentStore, ttl int, clockValue clock.Clock) PriceLadderAssignmentStore {
	return &CachedPriceLadderAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderAssignmentQuery selects price ladder assignments. Empty fields match all.
type PriceLadderAssignmentQuery struct {
	Name     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PriceLadderAssignmentQuery) Matches(item *PriceLadderAssignment) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Ratio < p.MinRatio {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderAssignmentQuery) Apply(items []*PriceLadderAssignment) []*PriceLadderAssignment {
	matched := collections.Filter(items, func(candidate *PriceLadderAssignment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderAssignments(store PriceLadderAssignmentStore, query *PriceLadderAssignmentQuery) []*PriceLadderAssignment {
	return query.Apply(store.List())
}

// PriceLadderAssignmentStep is one step of the price ladder assignment calculation.
type PriceLadderAssignmentStep interface {
	Describe() string
	Adjust(item *PriceLadderAssignment, value float64) float64
}

type PercentPriceLadderAssignmentAdjuster struct {
	Percent float64
}

var _ PriceLadderAssignmentStep = (*PercentPriceLadderAssignmentAdjuster)(nil)

func (p *PercentPriceLadderAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderAssignmentAdjuster) Adjust(item *PriceLadderAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PriceLadderAssignmentRatioOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderAssignmentStep = (*PriceLadderAssignmentRatioOffsetAdjuster)(nil)

func (p *PriceLadderAssignmentRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", p.Weight)
}

func (p *PriceLadderAssignmentRatioOffsetAdjuster) Adjust(item *PriceLadderAssignment, value float64) float64 {
	return value + item.Ratio*p.Weight
}

type TieredPriceLadderAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderAssignmentStep = (*TieredPriceLadderAssignmentAdjuster)(nil)

func (tplaa *TieredPriceLadderAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplaa.Bounds))
}

func (tplaa *TieredPriceLadderAssignmentAdjuster) Adjust(item *PriceLadderAssignment, value float64) float64 {
	for index := range len(tplaa.Bounds) {
		if value <= tplaa.Bounds[index] && index < len(tplaa.Rates) {
			return value * tplaa.Rates[index]
		}
	}
	return value
}

type FlaggedPriceLadderAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderAssignmentStep = (*FlaggedPriceLadderAssignmentAdjuster)(nil)

func (f *FlaggedPriceLadderAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderAssignmentAdjuster) Adjust(item *PriceLadderAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PriceLadderAssignmentEngine runs the price ladder assignment steps in order and keeps a trace of each.
type PriceLadderAssignmentEngine struct {
	Steps   []PriceLadderAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderAssignmentEngine) Run(item *PriceLadderAssignment) float64 {
	current := item.AdjustedVolume()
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

func (p *PriceLadderAssignmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderAssignmentEngine) EvaluateAll(items []*PriceLadderAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceLadderAssignmentEngine(flagsValue *flags.Registry) *PriceLadderAssignmentEngine {
	return &PriceLadderAssignmentEngine{
		Steps: []PriceLadderAssignmentStep{
			&PercentPriceLadderAssignmentAdjuster{Percent: 21.0},
			&PriceLadderAssignmentRatioOffsetAdjuster{Weight: 1.11},
			&TieredPriceLadderAssignmentAdjuster{Bounds: []float64{4110.0, 5360.0}, Rates: []float64{0.8, 1.19}},
			&FlaggedPriceLadderAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-assignment-default",
				Percent: -6.5,
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 25862.1,
	}
}

// PriceLadderAssignmentView how screens and exports show a price ladder assignment.
type PriceLadderAssignmentView struct {
	Code          string
	Name          string
	GraceDays     string
	Ratio         string
	ReorderPoint  string
	Archived      string
	Aisle         string
	Margin        string
	CreatedAtText string
	TaxCodeText   string
	StatusLabel   string
}

func ToPriceLadderAssignmentView(item *PriceLadderAssignment) *PriceLadderAssignmentView {
	return &PriceLadderAssignmentView{
		Code:          text.Truncate(item.Code, 120),
		Name:          text.Truncate(item.Name, 40),
		GraceDays:     strconv.Itoa(item.GraceDays),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		Archived:      fmt.Sprintf("%v", item.Archived),
		Aisle:         text.Truncate(item.Aisle, 80),
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		TaxCodeText:   item.TaxCode,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderAssignmentViews(items []*PriceLadderAssignment) []*PriceLadderAssignmentView {
	views := []*PriceLadderAssignmentView{}
	for _, item := range items {
		views = append(views, ToPriceLadderAssignmentView(item))
	}
	return views
}

func SumPriceLadderAssignmentView(view *PriceLadderAssignmentView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedGraceDays) + parsedRatio + float64(parsedReorderPoint), nil
}

// PriceLadderAssignmentManager moves price ladder assignments through their life cycle and keeps a journal of
// what it did.
type PriceLadderAssignmentManager struct {
	Store     PriceLadderAssignmentStore
	Validator *PriceLadderAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceLadderAssignmentEngine
}

func (p *PriceLadderAssignmentManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderAssignmentManager) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder assignment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderAssignmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PriceLadderAssignmentManager) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder assignment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderAssignmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PriceLadderAssignmentManager) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price ladder assignment %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceLadderAssignmentManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPriceLadderAssignmentManager(store PriceLadderAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceLadderAssignmentManager {
	return &PriceLadderAssignmentManager{
		Store:     store,
		Validator: DefaultPriceLadderAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceLadderAssignmentEngine(flagsValue),
	}
}

func MergePriceLadderAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceLadderAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbePriceLadderAssignment runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderAssignment() int {
	policy := retry.DefaultPolicy("price-ladder-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePriceLadderAssignmentCode puts a price ladder assignment code in its canonical PLA- form.
func NormalizePriceLadderAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLA-") {
		return clean
	}
	return fmt.Sprintf("PLA-%v", strings.ReplaceAll(clean, " ", "-"))
}
