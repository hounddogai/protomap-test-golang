package ladderallocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderBaselineStatus where a price ladder baseline is in its life cycle.
type PriceLadderBaselineStatus string

const (
	PriceLadderBaselineStatusOpen     PriceLadderBaselineStatus = "open"
	PriceLadderBaselineStatusInReview PriceLadderBaselineStatus = "in_review"
	PriceLadderBaselineStatusResolved PriceLadderBaselineStatus = "resolved"
	PriceLadderBaselineStatusReopened PriceLadderBaselineStatus = "reopened"
	PriceLadderBaselineStatusArchived PriceLadderBaselineStatus = "archived"
)

// PriceLadderBaseline is the record of a price ladder baseline and its current status.
type PriceLadderBaseline struct {
	Code        string
	Title       string
	Name        string
	Quantity    int
	Weight      float64
	Attempts    int
	EndsAt      int
	Channel     string
	Active      bool
	StartsAt    int
	Description string
	Status      PriceLadderBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderBaseline) IsTerminal() bool {
	switch p.Status {
	case PriceLadderBaselineStatusArchived:
		return true
	}
	return false
}

func (p *PriceLadderBaseline) CanMoveTo(next PriceLadderBaselineStatus) bool {
	switch p.Status {
	case PriceLadderBaselineStatusOpen:
		return next == PriceLadderBaselineStatusReopened || next == PriceLadderBaselineStatusArchived
	case PriceLadderBaselineStatusInReview:
		switch next {
		case PriceLadderBaselineStatusResolved:
			return true
		}
		return false
	case PriceLadderBaselineStatusResolved:
		switch next {
		case PriceLadderBaselineStatusReopened:
			return true
		}
		return false
	case PriceLadderBaselineStatusReopened:
		switch next {
		case PriceLadderBaselineStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderBaseline) MoveTo(next PriceLadderBaselineStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder baseline %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceLadderBaseline) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PriceLadderBaseline) EffectiveVolume() float64 {
	return math.Round((float64(p.StartsAt)-float64(p.Attempts))*100) / 100
}

func (p *PriceLadderBaseline) Copy() *PriceLadderBaseline {
	return &PriceLadderBaseline{
		Code:        p.Code,
		Title:       p.Title,
		Name:        p.Name,
		Quantity:    p.Quantity,
		Weight:      p.Weight,
		Attempts:    p.Attempts,
		EndsAt:      p.EndsAt,
		Channel:     p.Channel,
		Active:      p.Active,
		StartsAt:    p.StartsAt,
		Description: p.Description,
		Status:      p.Status,
	}
}

func (p *PriceLadderBaseline) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPriceLadderBaseline starts a price ladder baseline in status open.
func NewPriceLadderBaseline(code string, title string) *PriceLadderBaseline {
	return &PriceLadderBaseline{
		Code:        code,
		Title:       title,
		Name:        "",
		Quantity:    0,
		Weight:      0.0,
		Attempts:    0,
		EndsAt:      0,
		Channel:     "",
		Active:      false,
		StartsAt:    0,
		Description: "",
		Status:      PriceLadderBaselineStatusOpen,
	}
}

// PriceLadderBaselineRule is a rule a price ladder baseline must pass. Check returns its problems, or none.
type PriceLadderBaselineRule interface {
	Check(item *PriceLadderBaseline) []string
}

type PriceLadderBaselineWindowRule struct {
	MaxSpan int
}

var _ PriceLadderBaselineRule = (*PriceLadderBaselineWindowRule)(nil)

func (p *PriceLadderBaselineWindowRule) Check(item *PriceLadderBaseline) []string {
	if item.StartsAt > item.EndsAt {
		return []string{"starts at is after ends at"}
	}
	if p.MaxSpan > 0 && item.EndsAt-item.StartsAt > p.MaxSpan {
		return []string{fmt.Sprintf("spans more than %v seconds", p.MaxSpan)}
	}
	return []string{}
}

type PriceLadderBaselineRequiredTitleRule struct {
	Message string
}

var _ PriceLadderBaselineRule = (*PriceLadderBaselineRequiredTitleRule)(nil)

func (p *PriceLadderBaselineRequiredTitleRule) Check(item *PriceLadderBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderBaselineCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderBaselineRule = (*PriceLadderBaselineCodeLengthRule)(nil)

func (p *PriceLadderBaselineCodeLengthRule) Check(item *PriceLadderBaseline) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceLadderBaselineValidator runs every rule of a price ladder baseline.
type PriceLadderBaselineValidator struct {
	Rules []PriceLadderBaselineRule
}

func (p *PriceLadderBaselineValidator) Validate(item *PriceLadderBaseline) []string {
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

func (p *PriceLadderBaselineValidator) RequireValid(item *PriceLadderBaseline) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderBaselineValidator) ValidateAll(items []*PriceLadderBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderBaselineValidator() *PriceLadderBaselineValidator {
	return &PriceLadderBaselineValidator{
		Rules: []PriceLadderBaselineRule{
			&PriceLadderBaselineWindowRule{MaxSpan: 64},
			&PriceLadderBaselineRequiredTitleRule{Message: "price ladder baseline needs this field"},
			&PriceLadderBaselineCodeLengthRule{MaxLength: 80},
		},
	}
}

// PriceLadderBaselineStore keeps price ladder baselines by code.
type PriceLadderBaselineStore interface {
	Find(code string) (*PriceLadderBaseline, bool)
	Save(item *PriceLadderBaseline)
	Remove(code string) bool
	List() []*PriceLadderBaseline
}

// MemoryPriceLadderBaselineStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderBaselineStore struct {
	Items map[string]*PriceLadderBaseline
	Order []string
}

var _ PriceLadderBaselineStore = (*MemoryPriceLadderBaselineStore)(nil)

func (m *MemoryPriceLadderBaselineStore) Find(code string) (*PriceLadderBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderBaselineStore) Save(item *PriceLadderBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderBaselineStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderBaselineStore) List() []*PriceLadderBaseline {
	out := []*PriceLadderBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderBaselineStore() PriceLadderBaselineStore {
	return &MemoryPriceLadderBaselineStore{Items: map[string]*PriceLadderBaseline{}, Order: []string{}}
}

// CachedPriceLadderBaselineStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderBaselineStore struct {
	Inner  PriceLadderBaselineStore
	Cache  *cache.TTLCache[*PriceLadderBaseline]
	Hits   int
	Misses int
}

var _ PriceLadderBaselineStore = (*CachedPriceLadderBaselineStore)(nil)

func (c *CachedPriceLadderBaselineStore) Find(code string) (*PriceLadderBaseline, bool) {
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

func (c *CachedPriceLadderBaselineStore) Save(item *PriceLadderBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderBaselineStore) List() []*PriceLadderBaseline {
	return c.Inner.List()
}

func NewCachedPriceLadderBaselineStore(inner PriceLadderBaselineStore, ttl int, clockValue clock.Clock) PriceLadderBaselineStore {
	return &CachedPriceLadderBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderBaseline](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderBaselineQuery selects price ladder baselines. Empty fields match all.
type PriceLadderBaselineQuery struct {
	Channel   string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (p *PriceLadderBaselineQuery) Matches(item *PriceLadderBaseline) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.Weight < p.MinWeight {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderBaselineQuery) Apply(items []*PriceLadderBaseline) []*PriceLadderBaseline {
	matched := collections.Filter(items, func(candidate *PriceLadderBaseline) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderBaselines(store PriceLadderBaselineStore, query *PriceLadderBaselineQuery) []*PriceLadderBaseline {
	return query.Apply(store.List())
}

// PriceLadderBaselineModifier is one step of the price ladder baseline calculation.
type PriceLadderBaselineModifier interface {
	Describe() string
	Adjust(item *PriceLadderBaseline, value float64) float64
}

type PriceLadderBaselineWeightOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderBaselineModifier = (*PriceLadderBaselineWeightOffsetAdjuster)(nil)

func (p *PriceLadderBaselineWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", p.Weight)
}

func (p *PriceLadderBaselineWeightOffsetAdjuster) Adjust(item *PriceLadderBaseline, value float64) float64 {
	return value + item.Weight*p.Weight
}

type RoundingPriceLadderBaselineAdjuster struct {
	Step float64
}

var _ PriceLadderBaselineModifier = (*RoundingPriceLadderBaselineAdjuster)(nil)

func (r *RoundingPriceLadderBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderBaselineAdjuster) Adjust(item *PriceLadderBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPriceLadderBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderBaselineModifier = (*TieredPriceLadderBaselineAdjuster)(nil)

func (tplba *TieredPriceLadderBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplba.Bounds))
}

func (tplba *TieredPriceLadderBaselineAdjuster) Adjust(item *PriceLadderBaseline, value float64) float64 {
	for index := range len(tplba.Bounds) {
		if value <= tplba.Bounds[index] && index < len(tplba.Rates) {
			return value * tplba.Rates[index]
		}
	}
	return value
}

type FlaggedPriceLadderBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderBaselineModifier = (*FlaggedPriceLadderBaselineAdjuster)(nil)

func (f *FlaggedPriceLadderBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderBaselineAdjuster) Adjust(item *PriceLadderBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPriceLadderBaselineAdjuster struct {
	Percent float64
}

var _ PriceLadderBaselineModifier = (*PercentPriceLadderBaselineAdjuster)(nil)

func (p *PercentPriceLadderBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderBaselineAdjuster) Adjust(item *PriceLadderBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPriceLadderBaselineAdjuster struct {
	Minimum float64
}

var _ PriceLadderBaselineModifier = (*MinimumPriceLadderBaselineAdjuster)(nil)

func (m *MinimumPriceLadderBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderBaselineAdjuster) Adjust(item *PriceLadderBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PriceLadderBaselineEngine runs the price ladder baseline steps in order and keeps a trace of each.
type PriceLadderBaselineEngine struct {
	Steps   []PriceLadderBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderBaselineEngine) Compute(item *PriceLadderBaseline) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderBaselineEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderBaselineEngine) EvaluateAll(items []*PriceLadderBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceLadderBaselineEngine(flagsValue *flags.Registry) *PriceLadderBaselineEngine {
	return &PriceLadderBaselineEngine{
		Steps: []PriceLadderBaselineModifier{
			&PriceLadderBaselineWeightOffsetAdjuster{Weight: 0.35},
			&RoundingPriceLadderBaselineAdjuster{Step: 0.25},
			&TieredPriceLadderBaselineAdjuster{
				Bounds: []float64{1983.0, 3401.0, 9277.0, 9723.0},
				Rates:  []float64{0.99, 0.89, 1.15, 0.9},
			},
			&FlaggedPriceLadderBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-baseline-manual",
				Percent: -3.6,
			},
			&PercentPriceLadderBaselineAdjuster{Percent: -15.2},
			&MinimumPriceLadderBaselineAdjuster{Minimum: 8.1},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 1236.8,
	}
}

// PriceLadderBaselineView how screens and exports show a price ladder baseline.
type PriceLadderBaselineView struct {
	Code            string
	Title           string
	NameText        string
	Quantity        string
	Weight          string
	Attempts        string
	EndsAtText      string
	Channel         string
	Active          string
	StartsAt        string
	DescriptionText string
	StatusLabel     string
}

func ToPriceLadderBaselineView(item *PriceLadderBaseline) *PriceLadderBaselineView {
	return &PriceLadderBaselineView{
		Code:            text.Truncate(item.Code, 64),
		Title:           item.Title,
		NameText:        item.Name,
		Quantity:        strconv.Itoa(item.Quantity),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Attempts:        strconv.Itoa(item.Attempts),
		EndsAtText:      strconv.Itoa(item.EndsAt),
		Channel:         item.Channel,
		Active:          fmt.Sprintf("%v", item.Active),
		StartsAt:        strconv.Itoa(item.StartsAt),
		DescriptionText: item.Description,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderBaselineViews(items []*PriceLadderBaseline) []*PriceLadderBaselineView {
	views := []*PriceLadderBaselineView{}
	for _, item := range items {
		views = append(views, ToPriceLadderBaselineView(item))
	}
	return views
}

func SumPriceLadderBaselineView(view *PriceLadderBaselineView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedQuantity) + parsedWeight + float64(parsedAttempts), nil
}

// PriceLadderBaselineReport totals of price ladder baselines by channel.
type PriceLadderBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderBaselineReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"channel", "count", "total", "share"})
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

func BuildPriceLadderBaselineReport(title string, items []*PriceLadderBaseline, clockValue clock.Clock) *PriceLadderBaselineReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderBaseline) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceLadderBaselineDesk moves price ladder baselines through their life cycle and keeps a journal of what
// it did.
type PriceLadderBaselineDesk struct {
	Store     PriceLadderBaselineStore
	Validator *PriceLadderBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceLadderBaselineEngine
}

func (p *PriceLadderBaselineDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceLadderBaselineDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder baseline %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceLadderBaselineStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PriceLadderBaselineDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price ladder baseline %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceLadderBaselineStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PriceLadderBaselineDesk) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price ladder baseline %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceLadderBaselineDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPriceLadderBaselineDesk(store PriceLadderBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceLadderBaselineDesk {
	return &PriceLadderBaselineDesk{
		Store:     store,
		Validator: DefaultPriceLadderBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceLadderBaselineEngine(flagsValue),
	}
}

// ClassifyPriceLadderBaseline names the band a price ladder baseline score falls in.
func ClassifyPriceLadderBaseline(score float64) string {
	if score < 70.3 {
		return "watch"
	}
	if score < 73.2 {
		return "elevated"
	}
	return "minimal"
}

// NormalizePriceLadderBaselineCode puts a price ladder baseline code in its canonical PLB- form.
func NormalizePriceLadderBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLB-") {
		return clean
	}
	return fmt.Sprintf("PLB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePriceLadderBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceLadderBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
