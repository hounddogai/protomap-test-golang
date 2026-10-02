package tier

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

// PendingPromoPlanWindowStatus where a pending promo plan window is in its life cycle.
type PendingPromoPlanWindowStatus string

const (
	PendingPromoPlanWindowStatusNew     PendingPromoPlanWindowStatus = "new"
	PendingPromoPlanWindowStatusQueued  PendingPromoPlanWindowStatus = "queued"
	PendingPromoPlanWindowStatusRunning PendingPromoPlanWindowStatus = "running"
	PendingPromoPlanWindowStatusDone    PendingPromoPlanWindowStatus = "done"
	PendingPromoPlanWindowStatusFailed  PendingPromoPlanWindowStatus = "failed"
)

// PendingPromoPlanWindow is the record of a pending promo plan window and its current status.
type PendingPromoPlanWindow struct {
	Code      string
	Name      string
	Quantity  int
	SKU       string
	Score     float64
	Attempts  int
	Brand     string
	UnitPrice float64
	Weight    float64
	Status    PendingPromoPlanWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingPromoPlanWindow) IsTerminal() bool {
	switch p.Status {
	case PendingPromoPlanWindowStatusFailed:
		return true
	}
	return false
}

func (p *PendingPromoPlanWindow) CanMoveTo(next PendingPromoPlanWindowStatus) bool {
	switch p.Status {
	case PendingPromoPlanWindowStatusNew:
		return next == PendingPromoPlanWindowStatusQueued
	case PendingPromoPlanWindowStatusQueued:
		return next == PendingPromoPlanWindowStatusRunning
	case PendingPromoPlanWindowStatusRunning:
		return next == PendingPromoPlanWindowStatusDone || next == PendingPromoPlanWindowStatusFailed
	case PendingPromoPlanWindowStatusDone:
		return next == PendingPromoPlanWindowStatusFailed
	}
	return false
}

func (p *PendingPromoPlanWindow) MoveTo(next PendingPromoPlanWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending promo plan window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingPromoPlanWindow) Label() string {
	return fmt.Sprintf("%v %v", "pending promo plan window", p.Code)
}

func (p *PendingPromoPlanWindow) AdjustedLoad() float64 {
	return math.Round((p.UnitPrice+float64(p.Attempts))*100) / 100
}

func (p *PendingPromoPlanWindow) Copy() *PendingPromoPlanWindow {
	return &PendingPromoPlanWindow{
		Code:      p.Code,
		Name:      p.Name,
		Quantity:  p.Quantity,
		SKU:       p.SKU,
		Score:     p.Score,
		Attempts:  p.Attempts,
		Brand:     p.Brand,
		UnitPrice: p.UnitPrice,
		Weight:    p.Weight,
		Status:    p.Status,
	}
}

func (p *PendingPromoPlanWindow) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingPromoPlanWindow starts a pending promo plan window in status new.
func NewPendingPromoPlanWindow(code string, name string) *PendingPromoPlanWindow {
	return &PendingPromoPlanWindow{
		Code:      code,
		Name:      name,
		Quantity:  0,
		SKU:       "",
		Score:     0.0,
		Attempts:  0,
		Brand:     "",
		UnitPrice: 0.0,
		Weight:    0.0,
		Status:    PendingPromoPlanWindowStatusNew,
	}
}

// PendingPromoPlanWindowRule is a rule a pending promo plan window must pass. Check returns its problems, or
// none.
type PendingPromoPlanWindowRule interface {
	Check(item *PendingPromoPlanWindow) []string
}

type PendingPromoPlanWindowUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PendingPromoPlanWindowRule = (*PendingPromoPlanWindowUnitPriceRangeRule)(nil)

func (p *PendingPromoPlanWindowUnitPriceRangeRule) Check(item *PendingPromoPlanWindow) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, p.Max))
	}
	return problems
}

type PendingPromoPlanWindowRequiredCodeRule struct {
	Message string
}

var _ PendingPromoPlanWindowRule = (*PendingPromoPlanWindowRequiredCodeRule)(nil)

func (p *PendingPromoPlanWindowRequiredCodeRule) Check(item *PendingPromoPlanWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingPromoPlanWindowAllowedCodeRule struct {
	Allowed []string
}

var _ PendingPromoPlanWindowRule = (*PendingPromoPlanWindowAllowedCodeRule)(nil)

func (p *PendingPromoPlanWindowAllowedCodeRule) Check(item *PendingPromoPlanWindow) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type PendingPromoPlanWindowSKULengthRule struct {
	MaxLength int
}

var _ PendingPromoPlanWindowRule = (*PendingPromoPlanWindowSKULengthRule)(nil)

func (p *PendingPromoPlanWindowSKULengthRule) Check(item *PendingPromoPlanWindow) []string {
	size := len(item.SKU)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingPromoPlanWindowScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PendingPromoPlanWindowRule = (*PendingPromoPlanWindowScoreRangeRule)(nil)

func (p *PendingPromoPlanWindowScoreRangeRule) Check(item *PendingPromoPlanWindow) []string {
	value := item.Score
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingPromoPlanWindowRequiredBrandRule struct {
	Message string
}

var _ PendingPromoPlanWindowRule = (*PendingPromoPlanWindowRequiredBrandRule)(nil)

func (p *PendingPromoPlanWindowRequiredBrandRule) Check(item *PendingPromoPlanWindow) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingPromoPlanWindowValidator runs every rule of a pending promo plan window.
type PendingPromoPlanWindowValidator struct {
	Rules []PendingPromoPlanWindowRule
}

func (p *PendingPromoPlanWindowValidator) Validate(item *PendingPromoPlanWindow) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingPromoPlanWindowValidator) RequireValid(item *PendingPromoPlanWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingPromoPlanWindowValidator) ValidateAll(items []*PendingPromoPlanWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingPromoPlanWindowValidator() *PendingPromoPlanWindowValidator {
	return &PendingPromoPlanWindowValidator{
		Rules: []PendingPromoPlanWindowRule{
			&PendingPromoPlanWindowUnitPriceRangeRule{Min: 1.5, Max: 4887.5},
			&PendingPromoPlanWindowRequiredCodeRule{Message: "pending promo plan window needs an entry"},
			&PendingPromoPlanWindowAllowedCodeRule{Allowed: []string{"manual"}},
			&PendingPromoPlanWindowSKULengthRule{MaxLength: 3600},
			&PendingPromoPlanWindowScoreRangeRule{Min: 4.3, Max: 2066.4},
			&PendingPromoPlanWindowRequiredBrandRule{Message: "pending promo plan window needs a value"},
		},
	}
}

// PendingPromoPlanWindowStore keeps pending promo plan windows by code.
type PendingPromoPlanWindowStore interface {
	Find(code string) (*PendingPromoPlanWindow, bool)
	Save(item *PendingPromoPlanWindow)
	Remove(code string) bool
	List() []*PendingPromoPlanWindow
}

// MemoryPendingPromoPlanWindowStore keeps records in memory, in the order they were first saved.
type MemoryPendingPromoPlanWindowStore struct {
	Items map[string]*PendingPromoPlanWindow
	Order []string
}

var _ PendingPromoPlanWindowStore = (*MemoryPendingPromoPlanWindowStore)(nil)

func (m *MemoryPendingPromoPlanWindowStore) Find(code string) (*PendingPromoPlanWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingPromoPlanWindowStore) Save(item *PendingPromoPlanWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingPromoPlanWindowStore) Remove(code string) bool {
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

func (m *MemoryPendingPromoPlanWindowStore) List() []*PendingPromoPlanWindow {
	out := []*PendingPromoPlanWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingPromoPlanWindowStore() PendingPromoPlanWindowStore {
	return &MemoryPendingPromoPlanWindowStore{Items: map[string]*PendingPromoPlanWindow{}, Order: []string{}}
}

// CachedPendingPromoPlanWindowStore serves reads from a short-lived cache in front of another store.
type CachedPendingPromoPlanWindowStore struct {
	Inner  PendingPromoPlanWindowStore
	Cache  *cache.TTLCache[*PendingPromoPlanWindow]
	Hits   int
	Misses int
}

var _ PendingPromoPlanWindowStore = (*CachedPendingPromoPlanWindowStore)(nil)

func (c *CachedPendingPromoPlanWindowStore) Find(code string) (*PendingPromoPlanWindow, bool) {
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

func (c *CachedPendingPromoPlanWindowStore) Save(item *PendingPromoPlanWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingPromoPlanWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingPromoPlanWindowStore) List() []*PendingPromoPlanWindow {
	return c.Inner.List()
}

func NewCachedPendingPromoPlanWindowStore(inner PendingPromoPlanWindowStore, ttl int, clockValue clock.Clock) PendingPromoPlanWindowStore {
	return &CachedPendingPromoPlanWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingPromoPlanWindow](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingPromoPlanWindowQuery selects pending promo plan windows. Empty fields match all.
type PendingPromoPlanWindowQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (p *PendingPromoPlanWindowQuery) Matches(item *PendingPromoPlanWindow) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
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

func (p *PendingPromoPlanWindowQuery) Apply(items []*PendingPromoPlanWindow) []*PendingPromoPlanWindow {
	matched := collections.Filter(items, func(candidate *PendingPromoPlanWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingPromoPlanWindows(store PendingPromoPlanWindowStore, query *PendingPromoPlanWindowQuery) []*PendingPromoPlanWindow {
	return query.Apply(store.List())
}

// PendingPromoPlanWindowStep is one step of the pending promo plan window calculation.
type PendingPromoPlanWindowStep interface {
	Describe() string
	Adjust(item *PendingPromoPlanWindow, value float64) float64
}

type MinimumPendingPromoPlanWindowAdjuster struct {
	Minimum float64
}

var _ PendingPromoPlanWindowStep = (*MinimumPendingPromoPlanWindowAdjuster)(nil)

func (m *MinimumPendingPromoPlanWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingPromoPlanWindowAdjuster) Adjust(item *PendingPromoPlanWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PendingPromoPlanWindowUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ PendingPromoPlanWindowStep = (*PendingPromoPlanWindowUnitPriceOffsetAdjuster)(nil)

func (p *PendingPromoPlanWindowUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", p.Weight)
}

func (p *PendingPromoPlanWindowUnitPriceOffsetAdjuster) Adjust(item *PendingPromoPlanWindow, value float64) float64 {
	return value + item.UnitPrice*p.Weight
}

type TieredPendingPromoPlanWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingPromoPlanWindowStep = (*TieredPendingPromoPlanWindowAdjuster)(nil)

func (tpppwa *TieredPendingPromoPlanWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpppwa.Bounds))
}

func (tpppwa *TieredPendingPromoPlanWindowAdjuster) Adjust(item *PendingPromoPlanWindow, value float64) float64 {
	for index := range len(tpppwa.Bounds) {
		if value <= tpppwa.Bounds[index] && index < len(tpppwa.Rates) {
			return value * tpppwa.Rates[index]
		}
	}
	return value
}

type CapPendingPromoPlanWindowAdjuster struct {
	Cap float64
}

var _ PendingPromoPlanWindowStep = (*CapPendingPromoPlanWindowAdjuster)(nil)

func (c *CapPendingPromoPlanWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingPromoPlanWindowAdjuster) Adjust(item *PendingPromoPlanWindow, value float64) float64 {
	return min(value, c.Cap)
}

type PercentPendingPromoPlanWindowAdjuster struct {
	Percent float64
}

var _ PendingPromoPlanWindowStep = (*PercentPendingPromoPlanWindowAdjuster)(nil)

func (p *PercentPendingPromoPlanWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingPromoPlanWindowAdjuster) Adjust(item *PendingPromoPlanWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PendingPromoPlanWindowEngine runs the pending promo plan window steps in order and keeps a trace of each.
type PendingPromoPlanWindowEngine struct {
	Steps   []PendingPromoPlanWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingPromoPlanWindowEngine) Run(item *PendingPromoPlanWindow) float64 {
	current := item.AdjustedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingPromoPlanWindowEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingPromoPlanWindowEngine) EvaluateAll(items []*PendingPromoPlanWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPendingPromoPlanWindowEngine() *PendingPromoPlanWindowEngine {
	return &PendingPromoPlanWindowEngine{
		Steps: []PendingPromoPlanWindowStep{
			&MinimumPendingPromoPlanWindowAdjuster{Minimum: 10.0},
			&PendingPromoPlanWindowUnitPriceOffsetAdjuster{Weight: 1.21},
			&TieredPendingPromoPlanWindowAdjuster{
				Bounds: []float64{390.0, 1329.0, 3939.0, 8274.0},
				Rates:  []float64{0.97, 1.06, 0.81, 1.17},
			},
			&CapPendingPromoPlanWindowAdjuster{Cap: 34140.0},
			&PercentPendingPromoPlanWindowAdjuster{Percent: -4.5},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 33151.1,
	}
}

// PendingPromoPlanWindowView how screens and exports show a pending promo plan window.
type PendingPromoPlanWindowView struct {
	CodeText    string
	NameText    string
	Quantity    string
	SKU         string
	Score       string
	Attempts    string
	Brand       string
	UnitPrice   string
	WeightText  string
	StatusLabel string
}

func ToPendingPromoPlanWindowView(item *PendingPromoPlanWindow) *PendingPromoPlanWindowView {
	return &PendingPromoPlanWindowView{
		CodeText:    item.Code,
		NameText:    text.Truncate(item.Name, 120),
		Quantity:    strconv.Itoa(item.Quantity),
		SKU:         item.SKU,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		Brand:       item.Brand,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingPromoPlanWindowViews(items []*PendingPromoPlanWindow) []*PendingPromoPlanWindowView {
	views := []*PendingPromoPlanWindowView{}
	for _, item := range items {
		views = append(views, ToPendingPromoPlanWindowView(item))
	}
	return views
}

func SumPendingPromoPlanWindowView(view *PendingPromoPlanWindowView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedQuantity) + parsedScore + float64(parsedAttempts), nil
}

// PendingPromoPlanWindowService moves pending promo plan windows through their life cycle and keeps a journal
// of what it did.
type PendingPromoPlanWindowService struct {
	Store     PendingPromoPlanWindowStore
	Validator *PendingPromoPlanWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingPromoPlanWindowEngine
}

func (p *PendingPromoPlanWindowService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingPromoPlanWindowService) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending promo plan window %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingPromoPlanWindowStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PendingPromoPlanWindowService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending promo plan window %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingPromoPlanWindowStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PendingPromoPlanWindowService) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending promo plan window %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingPromoPlanWindowService) Scan(cutoff int) int {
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

func NewPendingPromoPlanWindowService(store PendingPromoPlanWindowStore, clockValue clock.Clock) *PendingPromoPlanWindowService {
	return &PendingPromoPlanWindowService{
		Store:     store,
		Validator: DefaultPendingPromoPlanWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingPromoPlanWindowEngine(),
	}
}

func PendingPromoPlanWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PendingPromoPlanWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
