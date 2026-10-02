package manifest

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

// PreferenceDraftStatus where a preference draft is in its life cycle.
type PreferenceDraftStatus string

const (
	PreferenceDraftStatusIdle     PreferenceDraftStatus = "idle"
	PreferenceDraftStatusWarming  PreferenceDraftStatus = "warming"
	PreferenceDraftStatusReady    PreferenceDraftStatus = "ready"
	PreferenceDraftStatusDraining PreferenceDraftStatus = "draining"
	PreferenceDraftStatusStopped  PreferenceDraftStatus = "stopped"
)

// PreferenceDraft is a preference draft. Its code is unique within a tenant.
type PreferenceDraft struct {
	Code      string
	Name      string
	Brand     string
	Version   int
	Maximum   float64
	Cost      float64
	Discount  float64
	PromoCode string
	Notes     string
	EndsAt    int
	ListPrice float64
	Status    PreferenceDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceDraft) IsTerminal() bool {
	switch p.Status {
	case PreferenceDraftStatusStopped:
		return true
	}
	return false
}

func (p *PreferenceDraft) CanMoveTo(next PreferenceDraftStatus) bool {
	switch p.Status {
	case PreferenceDraftStatusIdle:
		return next == PreferenceDraftStatusDraining || next == PreferenceDraftStatusStopped
	case PreferenceDraftStatusWarming:
		switch next {
		case PreferenceDraftStatusStopped:
			return true
		}
		return false
	case PreferenceDraftStatusReady:
		switch next {
		case PreferenceDraftStatusDraining, PreferenceDraftStatusStopped:
			return true
		}
		return false
	case PreferenceDraftStatusDraining:
		return next == PreferenceDraftStatusStopped
	}
	return false
}

func (p *PreferenceDraft) MoveTo(next PreferenceDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	p.Version += 1
	return nil
}

func (p *PreferenceDraft) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PreferenceDraft) EffectiveLoad() float64 {
	return math.Round((p.Discount+p.Cost)*100) / 100
}

func (p *PreferenceDraft) Copy() *PreferenceDraft {
	return &PreferenceDraft{
		Code:      p.Code,
		Name:      p.Name,
		Brand:     p.Brand,
		Version:   p.Version,
		Maximum:   p.Maximum,
		Cost:      p.Cost,
		Discount:  p.Discount,
		PromoCode: p.PromoCode,
		Notes:     p.Notes,
		EndsAt:    p.EndsAt,
		ListPrice: p.ListPrice,
		Status:    p.Status,
	}
}

func (p *PreferenceDraft) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPreferenceDraft starts a preference draft in status idle.
func NewPreferenceDraft(code string, name string) *PreferenceDraft {
	return &PreferenceDraft{
		Code:      code,
		Name:      name,
		Brand:     "",
		Version:   0,
		Maximum:   0.0,
		Cost:      0.0,
		Discount:  0.0,
		PromoCode: "",
		Notes:     "",
		EndsAt:    0,
		ListPrice: 0.0,
		Status:    PreferenceDraftStatusIdle,
	}
}

// PreferenceDraftRule is a rule a preference draft must pass. Check returns its problems, or none.
type PreferenceDraftRule interface {
	Check(item *PreferenceDraft) []string
}

type PreferenceDraftDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceDraftRule = (*PreferenceDraftDiscountRangeRule)(nil)

func (p *PreferenceDraftDiscountRangeRule) Check(item *PreferenceDraft) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

type PreferenceDraftCodePrefixRule struct {
	Prefix string
}

var _ PreferenceDraftRule = (*PreferenceDraftCodePrefixRule)(nil)

func (p *PreferenceDraftCodePrefixRule) Check(item *PreferenceDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PreferenceDraftNameLengthRule struct {
	MaxLength int
}

var _ PreferenceDraftRule = (*PreferenceDraftNameLengthRule)(nil)

func (p *PreferenceDraftNameLengthRule) Check(item *PreferenceDraft) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceDraftCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceDraftRule = (*PreferenceDraftCodeLengthRule)(nil)

func (p *PreferenceDraftCodeLengthRule) Check(item *PreferenceDraft) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceDraftValidator runs every rule of a preference draft.
type PreferenceDraftValidator struct {
	Rules []PreferenceDraftRule
}

func (p *PreferenceDraftValidator) Validate(item *PreferenceDraft) []string {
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

func (p *PreferenceDraftValidator) RequireValid(item *PreferenceDraft) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceDraftValidator) ValidateAll(items []*PreferenceDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceDraftValidator() *PreferenceDraftValidator {
	return &PreferenceDraftValidator{
		Rules: []PreferenceDraftRule{
			&PreferenceDraftDiscountRangeRule{Min: 1.2, Max: 4605.6},
			&PreferenceDraftCodePrefixRule{Prefix: "ACM"},
			&PreferenceDraftNameLengthRule{MaxLength: 80},
			&PreferenceDraftCodeLengthRule{MaxLength: 32},
		},
	}
}

// PreferenceDraftStore keeps preference drafts by code.
type PreferenceDraftStore interface {
	Find(code string) (*PreferenceDraft, bool)
	Save(item *PreferenceDraft)
	Remove(code string) bool
	List() []*PreferenceDraft
}

// MemoryPreferenceDraftStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceDraftStore struct {
	Items map[string]*PreferenceDraft
	Order []string
}

var _ PreferenceDraftStore = (*MemoryPreferenceDraftStore)(nil)

func (m *MemoryPreferenceDraftStore) Find(code string) (*PreferenceDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceDraftStore) Save(item *PreferenceDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceDraftStore) Remove(code string) bool {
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

func (m *MemoryPreferenceDraftStore) List() []*PreferenceDraft {
	out := []*PreferenceDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceDraftStore() PreferenceDraftStore {
	return &MemoryPreferenceDraftStore{Items: map[string]*PreferenceDraft{}, Order: []string{}}
}

// CachedPreferenceDraftStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceDraftStore struct {
	Inner  PreferenceDraftStore
	Cache  *cache.TTLCache[*PreferenceDraft]
	Hits   int
	Misses int
}

var _ PreferenceDraftStore = (*CachedPreferenceDraftStore)(nil)

func (c *CachedPreferenceDraftStore) Find(code string) (*PreferenceDraft, bool) {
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

func (c *CachedPreferenceDraftStore) Save(item *PreferenceDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceDraftStore) List() []*PreferenceDraft {
	return c.Inner.List()
}

func NewCachedPreferenceDraftStore(inner PreferenceDraftStore, ttl int, clockValue clock.Clock) PreferenceDraftStore {
	return &CachedPreferenceDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceDraftQuery selects preference drafts. Empty fields match all.
type PreferenceDraftQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (p *PreferenceDraftQuery) Matches(item *PreferenceDraft) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Maximum < p.MinMaximum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceDraftQuery) Apply(items []*PreferenceDraft) []*PreferenceDraft {
	matched := collections.Filter(items, func(candidate *PreferenceDraft) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceDrafts(store PreferenceDraftStore, query *PreferenceDraftQuery) []*PreferenceDraft {
	return query.Apply(store.List())
}

// PreferenceDraftModifier is one step of the preference draft calculation.
type PreferenceDraftModifier interface {
	Describe() string
	Adjust(item *PreferenceDraft, value float64) float64
}

type RoundingPreferenceDraftAdjuster struct {
	Step float64
}

var _ PreferenceDraftModifier = (*RoundingPreferenceDraftAdjuster)(nil)

func (r *RoundingPreferenceDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceDraftAdjuster) Adjust(item *PreferenceDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PreferenceDraftCostOffsetAdjuster struct {
	Weight float64
}

var _ PreferenceDraftModifier = (*PreferenceDraftCostOffsetAdjuster)(nil)

func (p *PreferenceDraftCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", p.Weight)
}

func (p *PreferenceDraftCostOffsetAdjuster) Adjust(item *PreferenceDraft, value float64) float64 {
	return value + item.Cost*p.Weight
}

type NamePreferenceDraftAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceDraftModifier = (*NamePreferenceDraftAdjuster)(nil)

func (n *NamePreferenceDraftAdjuster) Describe() string {
	return "by name"
}

func (n *NamePreferenceDraftAdjuster) Adjust(item *PreferenceDraft, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPreferenceDraftAdjuster struct {
	Minimum float64
}

var _ PreferenceDraftModifier = (*MinimumPreferenceDraftAdjuster)(nil)

func (m *MinimumPreferenceDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPreferenceDraftAdjuster) Adjust(item *PreferenceDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPreferenceDraftAdjuster struct {
	Cap float64
}

var _ PreferenceDraftModifier = (*CapPreferenceDraftAdjuster)(nil)

func (c *CapPreferenceDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferenceDraftAdjuster) Adjust(item *PreferenceDraft, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPreferenceDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferenceDraftModifier = (*TieredPreferenceDraftAdjuster)(nil)

func (tpda *TieredPreferenceDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpda.Bounds))
}

func (tpda *TieredPreferenceDraftAdjuster) Adjust(item *PreferenceDraft, value float64) float64 {
	for index := range len(tpda.Bounds) {
		if value <= tpda.Bounds[index] && index < len(tpda.Rates) {
			return value * tpda.Rates[index]
		}
	}
	return value
}

// PreferenceDraftEngine runs the preference draft steps in order and keeps a trace of each.
type PreferenceDraftEngine struct {
	Steps   []PreferenceDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceDraftEngine) Run(item *PreferenceDraft) float64 {
	current := item.EffectiveLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PreferenceDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceDraftEngine) EvaluateAll(items []*PreferenceDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPreferenceDraftEngine() *PreferenceDraftEngine {
	return &PreferenceDraftEngine{
		Steps: []PreferenceDraftModifier{
			&RoundingPreferenceDraftAdjuster{Step: 0.25},
			&PreferenceDraftCostOffsetAdjuster{Weight: 1.44},
			&NamePreferenceDraftAdjuster{Factors: map[string]float64{"retail": 0.86, "east": 1.05}},
			&MinimumPreferenceDraftAdjuster{Minimum: 23.0},
			&CapPreferenceDraftAdjuster{Cap: 3672.0},
			&TieredPreferenceDraftAdjuster{Bounds: []float64{4092.0, 9722.0}, Rates: []float64{0.93, 1.02}},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 41535.5,
	}
}

// PreferenceDraftView how screens and exports show a preference draft.
type PreferenceDraftView struct {
	Code          string
	Name          string
	Brand         string
	Version       string
	Maximum       string
	Cost          string
	DiscountText  string
	PromoCode     string
	Notes         string
	EndsAt        string
	ListPriceText string
	StatusLabel   string
}

func ToPreferenceDraftView(item *PreferenceDraft) *PreferenceDraftView {
	return &PreferenceDraftView{
		Code:          item.Code,
		Name:          item.Name,
		Brand:         item.Brand,
		Version:       strconv.Itoa(item.Version),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DiscountText:  strconv.FormatFloat(item.Discount, 'f', 2, 64),
		PromoCode:     item.PromoCode,
		Notes:         text.Truncate(item.Notes, 120),
		EndsAt:        strconv.Itoa(item.EndsAt),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceDraftViews(items []*PreferenceDraft) []*PreferenceDraftView {
	views := []*PreferenceDraftView{}
	for _, item := range items {
		views = append(views, ToPreferenceDraftView(item))
	}
	return views
}

func SumPreferenceDraftView(view *PreferenceDraftView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedVersion) + parsedMaximum + parsedCost, nil
}

// PreferenceDraftReport totals of preference drafts by name.
type PreferenceDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PreferenceDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PreferenceDraftReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPreferenceDraftReport(title string, items []*PreferenceDraft, clockValue clock.Clock) *PreferenceDraftReport {
	groups := collections.GroupBy(items, func(entry *PreferenceDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PreferenceDraft) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PreferenceDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PreferenceDraftWorkflow moves preference drafts through their life cycle and keeps a journal of what it
// did.
type PreferenceDraftWorkflow struct {
	Store     PreferenceDraftStore
	Validator *PreferenceDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PreferenceDraftEngine
}

func (p *PreferenceDraftWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceDraftWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference draft %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceDraftStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PreferenceDraftWorkflow) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference draft %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceDraftStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PreferenceDraftWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("preference draft %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PreferenceDraftWorkflow) Sweep(cutoff int) int {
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

func NewPreferenceDraftWorkflow(store PreferenceDraftStore, clockValue clock.Clock) *PreferenceDraftWorkflow {
	return &PreferenceDraftWorkflow{
		Store:     store,
		Validator: DefaultPreferenceDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPreferenceDraftEngine(),
	}
}

func MergePreferenceDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PreferenceDraftBudgetFit counts how many amounts fit in a budget of 25635.0, in order.
func PreferenceDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25635.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PreferenceDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPreferenceDraft names the band a preference draft score falls in.
func ClassifyPreferenceDraft(score float64) string {
	if score < 1.2 {
		return "high"
	}
	if score < 40.7 {
		return "ok"
	}
	if score < 89.2 {
		return "elevated"
	}
	return "minimal"
}
