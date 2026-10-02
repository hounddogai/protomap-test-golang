package window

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

// DefaultEndlessAisleWindowStatus where a default endless aisle window is in its life cycle.
type DefaultEndlessAisleWindowStatus string

const (
	DefaultEndlessAisleWindowStatusIdle     DefaultEndlessAisleWindowStatus = "idle"
	DefaultEndlessAisleWindowStatusWarming  DefaultEndlessAisleWindowStatus = "warming"
	DefaultEndlessAisleWindowStatusReady    DefaultEndlessAisleWindowStatus = "ready"
	DefaultEndlessAisleWindowStatusDraining DefaultEndlessAisleWindowStatus = "draining"
	DefaultEndlessAisleWindowStatusStopped  DefaultEndlessAisleWindowStatus = "stopped"
)

// DefaultEndlessAisleWindow is a default endless aisle window as the endless aisle team keeps it.
type DefaultEndlessAisleWindow struct {
	Code         string
	Name         string
	Retries      int
	CreatedAt    int
	Pinned       bool
	Budget       float64
	Currency     string
	ReorderPoint int
	BasketSize   int
	Brand        string
	Notes        string
	Status       DefaultEndlessAisleWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultEndlessAisleWindow) IsTerminal() bool {
	switch d.Status {
	case DefaultEndlessAisleWindowStatusStopped:
		return true
	}
	return false
}

func (d *DefaultEndlessAisleWindow) CanMoveTo(next DefaultEndlessAisleWindowStatus) bool {
	switch d.Status {
	case DefaultEndlessAisleWindowStatusIdle:
		switch next {
		case DefaultEndlessAisleWindowStatusStopped:
			return true
		}
		return false
	case DefaultEndlessAisleWindowStatusWarming:
		switch next {
		case DefaultEndlessAisleWindowStatusReady:
			return true
		}
		return false
	case DefaultEndlessAisleWindowStatusReady:
		switch next {
		case DefaultEndlessAisleWindowStatusDraining, DefaultEndlessAisleWindowStatusStopped:
			return true
		}
		return false
	case DefaultEndlessAisleWindowStatusDraining:
		return next == DefaultEndlessAisleWindowStatusStopped
	}
	return false
}

func (d *DefaultEndlessAisleWindow) MoveTo(next DefaultEndlessAisleWindowStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default endless aisle window %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultEndlessAisleWindow) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DefaultEndlessAisleWindow) EffectiveExposure() float64 {
	return math.Round((d.Budget-float64(d.ReorderPoint))*100) / 100
}

func (d *DefaultEndlessAisleWindow) Copy() *DefaultEndlessAisleWindow {
	return &DefaultEndlessAisleWindow{
		Code:         d.Code,
		Name:         d.Name,
		Retries:      d.Retries,
		CreatedAt:    d.CreatedAt,
		Pinned:       d.Pinned,
		Budget:       d.Budget,
		Currency:     d.Currency,
		ReorderPoint: d.ReorderPoint,
		BasketSize:   d.BasketSize,
		Brand:        d.Brand,
		Notes:        d.Notes,
		Status:       d.Status,
	}
}

func (d *DefaultEndlessAisleWindow) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultEndlessAisleWindow starts a default endless aisle window in status idle.
func NewDefaultEndlessAisleWindow(code string, name string) *DefaultEndlessAisleWindow {
	return &DefaultEndlessAisleWindow{
		Code:         code,
		Name:         name,
		Retries:      0,
		CreatedAt:    0,
		Pinned:       false,
		Budget:       0.0,
		Currency:     "",
		ReorderPoint: 0,
		BasketSize:   0,
		Brand:        "",
		Notes:        "",
		Status:       DefaultEndlessAisleWindowStatusIdle,
	}
}

// DefaultEndlessAisleWindowRule is a rule a default endless aisle window must pass. Check returns its
// problems, or none.
type DefaultEndlessAisleWindowRule interface {
	Check(item *DefaultEndlessAisleWindow) []string
}

type DefaultEndlessAisleWindowBrandLengthRule struct {
	MaxLength int
}

var _ DefaultEndlessAisleWindowRule = (*DefaultEndlessAisleWindowBrandLengthRule)(nil)

func (d *DefaultEndlessAisleWindowBrandLengthRule) Check(item *DefaultEndlessAisleWindow) []string {
	size := len(item.Brand)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultEndlessAisleWindowNameLengthRule struct {
	MaxLength int
}

var _ DefaultEndlessAisleWindowRule = (*DefaultEndlessAisleWindowNameLengthRule)(nil)

func (d *DefaultEndlessAisleWindowNameLengthRule) Check(item *DefaultEndlessAisleWindow) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultEndlessAisleWindowRequiredNameRule struct {
	Message string
}

var _ DefaultEndlessAisleWindowRule = (*DefaultEndlessAisleWindowRequiredNameRule)(nil)

func (d *DefaultEndlessAisleWindowRequiredNameRule) Check(item *DefaultEndlessAisleWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultEndlessAisleWindowValidator runs every rule of a default endless aisle window.
type DefaultEndlessAisleWindowValidator struct {
	Rules []DefaultEndlessAisleWindowRule
}

func (d *DefaultEndlessAisleWindowValidator) Validate(item *DefaultEndlessAisleWindow) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultEndlessAisleWindowValidator) RequireValid(item *DefaultEndlessAisleWindow) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultEndlessAisleWindowValidator) ValidateAll(items []*DefaultEndlessAisleWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultEndlessAisleWindowValidator() *DefaultEndlessAisleWindowValidator {
	return &DefaultEndlessAisleWindowValidator{
		Rules: []DefaultEndlessAisleWindowRule{
			&DefaultEndlessAisleWindowBrandLengthRule{MaxLength: 86400},
			&DefaultEndlessAisleWindowNameLengthRule{MaxLength: 120},
			&DefaultEndlessAisleWindowRequiredNameRule{Message: "default endless aisle window needs this field"},
		},
	}
}

// DefaultEndlessAisleWindowStore keeps default endless aisle windows by code.
type DefaultEndlessAisleWindowStore interface {
	Find(code string) (*DefaultEndlessAisleWindow, bool)
	Save(item *DefaultEndlessAisleWindow)
	Remove(code string) bool
	List() []*DefaultEndlessAisleWindow
}

// MemoryDefaultEndlessAisleWindowStore keeps records in memory, in the order they were first saved.
type MemoryDefaultEndlessAisleWindowStore struct {
	Items map[string]*DefaultEndlessAisleWindow
	Order []string
}

var _ DefaultEndlessAisleWindowStore = (*MemoryDefaultEndlessAisleWindowStore)(nil)

func (m *MemoryDefaultEndlessAisleWindowStore) Find(code string) (*DefaultEndlessAisleWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultEndlessAisleWindowStore) Save(item *DefaultEndlessAisleWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultEndlessAisleWindowStore) Remove(code string) bool {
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

func (m *MemoryDefaultEndlessAisleWindowStore) List() []*DefaultEndlessAisleWindow {
	out := []*DefaultEndlessAisleWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultEndlessAisleWindowStore() DefaultEndlessAisleWindowStore {
	return &MemoryDefaultEndlessAisleWindowStore{
		Items: map[string]*DefaultEndlessAisleWindow{},
		Order: []string{},
	}
}

// CachedDefaultEndlessAisleWindowStore serves reads from a short-lived cache in front of another store.
type CachedDefaultEndlessAisleWindowStore struct {
	Inner  DefaultEndlessAisleWindowStore
	Cache  *cache.TTLCache[*DefaultEndlessAisleWindow]
	Hits   int
	Misses int
}

var _ DefaultEndlessAisleWindowStore = (*CachedDefaultEndlessAisleWindowStore)(nil)

func (c *CachedDefaultEndlessAisleWindowStore) Find(code string) (*DefaultEndlessAisleWindow, bool) {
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

func (c *CachedDefaultEndlessAisleWindowStore) Save(item *DefaultEndlessAisleWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultEndlessAisleWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultEndlessAisleWindowStore) List() []*DefaultEndlessAisleWindow {
	return c.Inner.List()
}

func NewCachedDefaultEndlessAisleWindowStore(inner DefaultEndlessAisleWindowStore, ttl int, clockValue clock.Clock) DefaultEndlessAisleWindowStore {
	return &CachedDefaultEndlessAisleWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultEndlessAisleWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultEndlessAisleWindowQuery selects default endless aisle windows. Empty fields match all.
type DefaultEndlessAisleWindowQuery struct {
	Name          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (d *DefaultEndlessAisleWindowQuery) Matches(item *DefaultEndlessAisleWindow) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.BasketSize < d.MinBasketSize {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultEndlessAisleWindowQuery) Apply(items []*DefaultEndlessAisleWindow) []*DefaultEndlessAisleWindow {
	matched := collections.Filter(items, func(candidate *DefaultEndlessAisleWindow) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultEndlessAisleWindows(store DefaultEndlessAisleWindowStore, query *DefaultEndlessAisleWindowQuery) []*DefaultEndlessAisleWindow {
	return query.Apply(store.List())
}

// DefaultEndlessAisleWindowModifier is one step of the default endless aisle window calculation.
type DefaultEndlessAisleWindowModifier interface {
	Describe() string
	Adjust(item *DefaultEndlessAisleWindow, value float64) float64
}

type TieredDefaultEndlessAisleWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultEndlessAisleWindowModifier = (*TieredDefaultEndlessAisleWindowAdjuster)(nil)

func (tdeawa *TieredDefaultEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdeawa.Bounds))
}

func (tdeawa *TieredDefaultEndlessAisleWindowAdjuster) Adjust(item *DefaultEndlessAisleWindow, value float64) float64 {
	for index := range len(tdeawa.Bounds) {
		if value <= tdeawa.Bounds[index] && index < len(tdeawa.Rates) {
			return value * tdeawa.Rates[index]
		}
	}
	return value
}

type PercentDefaultEndlessAisleWindowAdjuster struct {
	Percent float64
}

var _ DefaultEndlessAisleWindowModifier = (*PercentDefaultEndlessAisleWindowAdjuster)(nil)

func (p *PercentDefaultEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultEndlessAisleWindowAdjuster) Adjust(item *DefaultEndlessAisleWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingDefaultEndlessAisleWindowAdjuster struct {
	Step float64
}

var _ DefaultEndlessAisleWindowModifier = (*RoundingDefaultEndlessAisleWindowAdjuster)(nil)

func (r *RoundingDefaultEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultEndlessAisleWindowAdjuster) Adjust(item *DefaultEndlessAisleWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapDefaultEndlessAisleWindowAdjuster struct {
	Cap float64
}

var _ DefaultEndlessAisleWindowModifier = (*CapDefaultEndlessAisleWindowAdjuster)(nil)

func (c *CapDefaultEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultEndlessAisleWindowAdjuster) Adjust(item *DefaultEndlessAisleWindow, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDefaultEndlessAisleWindowAdjuster struct {
	Minimum float64
}

var _ DefaultEndlessAisleWindowModifier = (*MinimumDefaultEndlessAisleWindowAdjuster)(nil)

func (m *MinimumDefaultEndlessAisleWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultEndlessAisleWindowAdjuster) Adjust(item *DefaultEndlessAisleWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DefaultEndlessAisleWindowEngine runs the default endless aisle window steps in order and keeps a trace of
// each.
type DefaultEndlessAisleWindowEngine struct {
	Steps   []DefaultEndlessAisleWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultEndlessAisleWindowEngine) Evaluate(item *DefaultEndlessAisleWindow) float64 {
	current := item.EffectiveExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultEndlessAisleWindowEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultEndlessAisleWindowEngine) EvaluateAll(items []*DefaultEndlessAisleWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultEndlessAisleWindowEngine() *DefaultEndlessAisleWindowEngine {
	return &DefaultEndlessAisleWindowEngine{
		Steps: []DefaultEndlessAisleWindowModifier{
			&TieredDefaultEndlessAisleWindowAdjuster{
				Bounds: []float64{998.0, 7957.0},
				Rates:  []float64{1.07, 0.83},
			},
			&PercentDefaultEndlessAisleWindowAdjuster{Percent: -24.9},
			&RoundingDefaultEndlessAisleWindowAdjuster{Step: 0.25},
			&CapDefaultEndlessAisleWindowAdjuster{Cap: 25913.0},
			&MinimumDefaultEndlessAisleWindowAdjuster{Minimum: 42.8},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 99611.4,
	}
}

// DefaultEndlessAisleWindowView how screens and exports show a default endless aisle window.
type DefaultEndlessAisleWindowView struct {
	Code             string
	Name             string
	Retries          string
	CreatedAtText    string
	Pinned           string
	BudgetText       string
	Currency         string
	ReorderPointText string
	BasketSize       string
	Brand            string
	Notes            string
	StatusLabel      string
}

func ToDefaultEndlessAisleWindowView(item *DefaultEndlessAisleWindow) *DefaultEndlessAisleWindowView {
	return &DefaultEndlessAisleWindowView{
		Code:             item.Code,
		Name:             item.Name,
		Retries:          strconv.Itoa(item.Retries),
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		BudgetText:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Currency:         item.Currency,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		BasketSize:       strconv.Itoa(item.BasketSize),
		Brand:            item.Brand,
		Notes:            text.Truncate(item.Notes, 40),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultEndlessAisleWindowViews(items []*DefaultEndlessAisleWindow) []*DefaultEndlessAisleWindowView {
	views := []*DefaultEndlessAisleWindowView{}
	for _, item := range items {
		views = append(views, ToDefaultEndlessAisleWindowView(item))
	}
	return views
}

func SumDefaultEndlessAisleWindowView(view *DefaultEndlessAisleWindowView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedRetries) + float64(parsedCreatedAt) + parsedBudget, nil
}

// DefaultEndlessAisleWindowReport totals of default endless aisle windows by name.
type DefaultEndlessAisleWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultEndlessAisleWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultEndlessAisleWindowReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultEndlessAisleWindowReport(title string, items []*DefaultEndlessAisleWindow, clockValue clock.Clock) *DefaultEndlessAisleWindowReport {
	groups := collections.GroupBy(items, func(entry *DefaultEndlessAisleWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultEndlessAisleWindow) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultEndlessAisleWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultEndlessAisleWindowManager moves default endless aisle windows through their life cycle and keeps a
// journal of what it did.
type DefaultEndlessAisleWindowManager struct {
	Store     DefaultEndlessAisleWindowStore
	Validator *DefaultEndlessAisleWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultEndlessAisleWindowEngine
}

func (d *DefaultEndlessAisleWindowManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultEndlessAisleWindowManager) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default endless aisle window %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultEndlessAisleWindowStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DefaultEndlessAisleWindowManager) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default endless aisle window %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultEndlessAisleWindowStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DefaultEndlessAisleWindowManager) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default endless aisle window %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultEndlessAisleWindowManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultEndlessAisleWindowManager(store DefaultEndlessAisleWindowStore, clockValue clock.Clock) *DefaultEndlessAisleWindowManager {
	return &DefaultEndlessAisleWindowManager{
		Store:     store,
		Validator: DefaultDefaultEndlessAisleWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultEndlessAisleWindowEngine(),
	}
}

// ClassifyDefaultEndlessAisleWindow names the band a default endless aisle window score falls in.
func ClassifyDefaultEndlessAisleWindow(score float64) string {
	if score < 32.1 {
		return "minimal"
	}
	if score < 39.9 {
		return "ok"
	}
	return "medium"
}

func MergeDefaultEndlessAisleWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// DefaultEndlessAisleWindowBudgetFit counts how many amounts fit in a budget of 60861.0, in order.
func DefaultEndlessAisleWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60861.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
