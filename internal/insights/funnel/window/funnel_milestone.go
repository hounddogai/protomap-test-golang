package window

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelMilestoneStatus where a funnel milestone is in its life cycle.
type FunnelMilestoneStatus string

const (
	FunnelMilestoneStatusNew     FunnelMilestoneStatus = "new"
	FunnelMilestoneStatusQueued  FunnelMilestoneStatus = "queued"
	FunnelMilestoneStatusRunning FunnelMilestoneStatus = "running"
	FunnelMilestoneStatusDone    FunnelMilestoneStatus = "done"
	FunnelMilestoneStatusFailed  FunnelMilestoneStatus = "failed"
)

// FunnelMilestone is a funnel milestone as the funnel team keeps it.
type FunnelMilestone struct {
	Code      string
	Title     string
	Quantity  int
	ListPrice float64
	Revision  int
	Status    FunnelMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelMilestone) IsTerminal() bool {
	switch f.Status {
	case FunnelMilestoneStatusFailed:
		return true
	}
	return false
}

func (f *FunnelMilestone) CanMoveTo(next FunnelMilestoneStatus) bool {
	switch f.Status {
	case FunnelMilestoneStatusNew:
		switch next {
		case FunnelMilestoneStatusFailed:
			return true
		}
		return false
	case FunnelMilestoneStatusQueued:
		return next == FunnelMilestoneStatusFailed
	case FunnelMilestoneStatusRunning:
		switch next {
		case FunnelMilestoneStatusDone:
			return true
		}
		return false
	case FunnelMilestoneStatusDone:
		return next == FunnelMilestoneStatusFailed
	}
	return false
}

func (f *FunnelMilestone) MoveTo(next FunnelMilestoneStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel milestone %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FunnelMilestone) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FunnelMilestone) WeightedVolume() float64 {
	return math.Round((f.ListPrice+float64(f.Quantity))*100) / 100
}

func (f *FunnelMilestone) Copy() *FunnelMilestone {
	return &FunnelMilestone{
		Code:      f.Code,
		Title:     f.Title,
		Quantity:  f.Quantity,
		ListPrice: f.ListPrice,
		Revision:  f.Revision,
		Status:    f.Status,
	}
}

func (f *FunnelMilestone) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelMilestone starts a funnel milestone in status new.
func NewFunnelMilestone(code string, title string) *FunnelMilestone {
	return &FunnelMilestone{
		Code:      code,
		Title:     title,
		Quantity:  0,
		ListPrice: 0.0,
		Revision:  0,
		Status:    FunnelMilestoneStatusNew,
	}
}

// FunnelMilestoneRule is a rule a funnel milestone must pass. Check returns its problems, or none.
type FunnelMilestoneRule interface {
	Check(item *FunnelMilestone) []string
}

type FunnelMilestoneAllowedTitleRule struct {
	Allowed []string
}

var _ FunnelMilestoneRule = (*FunnelMilestoneAllowedTitleRule)(nil)

func (f *FunnelMilestoneAllowedTitleRule) Check(item *FunnelMilestone) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is expired", item.Title)}
	}
	return []string{}
}

type FunnelMilestoneRevisionRangeRule struct {
	Min int
	Max int
}

var _ FunnelMilestoneRule = (*FunnelMilestoneRevisionRangeRule)(nil)

func (f *FunnelMilestoneRevisionRangeRule) Check(item *FunnelMilestone) []string {
	value := item.Revision
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelMilestoneListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FunnelMilestoneRule = (*FunnelMilestoneListPriceRangeRule)(nil)

func (f *FunnelMilestoneListPriceRangeRule) Check(item *FunnelMilestone) []string {
	value := item.ListPrice
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelMilestoneQuantityRangeRule struct {
	Min int
	Max int
}

var _ FunnelMilestoneRule = (*FunnelMilestoneQuantityRangeRule)(nil)

func (f *FunnelMilestoneQuantityRangeRule) Check(item *FunnelMilestone) []string {
	value := item.Quantity
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FunnelMilestoneValidator runs every rule of a funnel milestone.
type FunnelMilestoneValidator struct {
	Rules []FunnelMilestoneRule
}

func (f *FunnelMilestoneValidator) Validate(item *FunnelMilestone) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelMilestoneValidator) RequireValid(item *FunnelMilestone) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelMilestoneValidator) ValidateAll(items []*FunnelMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelMilestoneValidator() *FunnelMilestoneValidator {
	return &FunnelMilestoneValidator{
		Rules: []FunnelMilestoneRule{
			&FunnelMilestoneAllowedTitleRule{Allowed: []string{"scheduled", "seasonal"}},
			&FunnelMilestoneRevisionRangeRule{Min: 32, Max: 80},
			&FunnelMilestoneListPriceRangeRule{Min: 4.2, Max: 1129.7},
			&FunnelMilestoneQuantityRangeRule{Min: 64, Max: 1000},
		},
	}
}

// FunnelMilestoneStore keeps funnel milestones by code.
type FunnelMilestoneStore interface {
	Find(code string) (*FunnelMilestone, bool)
	Save(item *FunnelMilestone)
	Remove(code string) bool
	List() []*FunnelMilestone
}

// MemoryFunnelMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryFunnelMilestoneStore struct {
	Items map[string]*FunnelMilestone
	Order []string
}

var _ FunnelMilestoneStore = (*MemoryFunnelMilestoneStore)(nil)

func (m *MemoryFunnelMilestoneStore) Find(code string) (*FunnelMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelMilestoneStore) Save(item *FunnelMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelMilestoneStore) Remove(code string) bool {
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

func (m *MemoryFunnelMilestoneStore) List() []*FunnelMilestone {
	out := []*FunnelMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelMilestoneStore() FunnelMilestoneStore {
	return &MemoryFunnelMilestoneStore{Items: map[string]*FunnelMilestone{}, Order: []string{}}
}

// CachedFunnelMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedFunnelMilestoneStore struct {
	Inner  FunnelMilestoneStore
	Cache  *cache.TTLCache[*FunnelMilestone]
	Hits   int
	Misses int
}

var _ FunnelMilestoneStore = (*CachedFunnelMilestoneStore)(nil)

func (c *CachedFunnelMilestoneStore) Find(code string) (*FunnelMilestone, bool) {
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

func (c *CachedFunnelMilestoneStore) Save(item *FunnelMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelMilestoneStore) List() []*FunnelMilestone {
	return c.Inner.List()
}

func NewCachedFunnelMilestoneStore(inner FunnelMilestoneStore, ttl int, clockValue clock.Clock) FunnelMilestoneStore {
	return &CachedFunnelMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelMilestone](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelMilestoneQuery selects funnel milestones. Empty fields match all.
type FunnelMilestoneQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (f *FunnelMilestoneQuery) Matches(item *FunnelMilestone) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Quantity < f.MinQuantity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelMilestoneQuery) Apply(items []*FunnelMilestone) []*FunnelMilestone {
	matched := collections.Filter(items, func(candidate *FunnelMilestone) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelMilestones(store FunnelMilestoneStore, query *FunnelMilestoneQuery) []*FunnelMilestone {
	return query.Apply(store.List())
}

// FunnelMilestoneModifier is one step of the funnel milestone calculation.
type FunnelMilestoneModifier interface {
	Describe() string
	Adjust(item *FunnelMilestone, value float64) float64
}

type TieredFunnelMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelMilestoneModifier = (*TieredFunnelMilestoneAdjuster)(nil)

func (tfma *TieredFunnelMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfma.Bounds))
}

func (tfma *TieredFunnelMilestoneAdjuster) Adjust(item *FunnelMilestone, value float64) float64 {
	for index := range len(tfma.Bounds) {
		if value <= tfma.Bounds[index] && index < len(tfma.Rates) {
			return value * tfma.Rates[index]
		}
	}
	return value
}

type FlaggedFunnelMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FunnelMilestoneModifier = (*FlaggedFunnelMilestoneAdjuster)(nil)

func (f *FlaggedFunnelMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFunnelMilestoneAdjuster) Adjust(item *FunnelMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentFunnelMilestoneAdjuster struct {
	Percent float64
}

var _ FunnelMilestoneModifier = (*PercentFunnelMilestoneAdjuster)(nil)

func (p *PercentFunnelMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelMilestoneAdjuster) Adjust(item *FunnelMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FunnelMilestoneEngine runs the funnel milestone steps in order and keeps a trace of each.
type FunnelMilestoneEngine struct {
	Steps   []FunnelMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelMilestoneEngine) Compute(item *FunnelMilestone) float64 {
	current := item.WeightedVolume()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FunnelMilestoneEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelMilestoneEngine) EvaluateAll(items []*FunnelMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFunnelMilestoneEngine(flagsValue *flags.Registry) *FunnelMilestoneEngine {
	return &FunnelMilestoneEngine{
		Steps: []FunnelMilestoneModifier{
			&TieredFunnelMilestoneAdjuster{
				Bounds: []float64{7217.0, 7522.0, 7585.0},
				Rates:  []float64{0.8, 0.9, 0.92},
			},
			&FlaggedFunnelMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "funnel-milestone-scheduled",
				Percent: -5.9,
			},
			&PercentFunnelMilestoneAdjuster{Percent: -19.9},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 7476.1,
	}
}

// FunnelMilestoneView how screens and exports show a funnel milestone.
type FunnelMilestoneView struct {
	Code         string
	Title        string
	QuantityText string
	ListPrice    string
	Revision     string
	StatusLabel  string
}

func ToFunnelMilestoneView(item *FunnelMilestone) *FunnelMilestoneView {
	return &FunnelMilestoneView{
		Code:         item.Code,
		Title:        item.Title,
		QuantityText: strconv.Itoa(item.Quantity),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelMilestoneViews(items []*FunnelMilestone) []*FunnelMilestoneView {
	views := []*FunnelMilestoneView{}
	for _, item := range items {
		views = append(views, ToFunnelMilestoneView(item))
	}
	return views
}

func SumFunnelMilestoneView(view *FunnelMilestoneView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedQuantity) + parsedListPrice + float64(parsedRevision), nil
}

// FunnelMilestoneService moves funnel milestones through their life cycle and keeps a journal of what it did.
type FunnelMilestoneService struct {
	Store     FunnelMilestoneStore
	Validator *FunnelMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FunnelMilestoneEngine
}

func (f *FunnelMilestoneService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelMilestoneService) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel milestone %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelMilestoneStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FunnelMilestoneService) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel milestone %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelMilestoneStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FunnelMilestoneService) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("funnel milestone %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FunnelMilestoneService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFunnelMilestoneService(store FunnelMilestoneStore, clockValue clock.Clock, flagsValue *flags.Registry) *FunnelMilestoneService {
	return &FunnelMilestoneService{
		Store:     store,
		Validator: DefaultFunnelMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFunnelMilestoneEngine(flagsValue),
	}
}

func FunnelMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FunnelMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func FunnelMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyFunnelMilestone names the band a funnel milestone score falls in.
func ClassifyFunnelMilestone(score float64) string {
	if score < 15.6 {
		return "medium"
	}
	if score < 41.1 {
		return "watch"
	}
	return "elevated"
}
