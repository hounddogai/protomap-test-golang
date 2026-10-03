package basketadjustment

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalBasketRollupStatus where a global basket rollup is in its life cycle.
type GlobalBasketRollupStatus string

const (
	GlobalBasketRollupStatusNew     GlobalBasketRollupStatus = "new"
	GlobalBasketRollupStatusQueued  GlobalBasketRollupStatus = "queued"
	GlobalBasketRollupStatusRunning GlobalBasketRollupStatus = "running"
	GlobalBasketRollupStatusDone    GlobalBasketRollupStatus = "done"
	GlobalBasketRollupStatusFailed  GlobalBasketRollupStatus = "failed"
)

// GlobalBasketRollup is a global basket rollup. Its code is unique within a tenant.
type GlobalBasketRollup struct {
	Code      string
	Name      string
	Ceiling   float64
	ShelfCode string
	Tags      []string
	Brand     string
	Status    GlobalBasketRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalBasketRollup) IsTerminal() bool {
	switch g.Status {
	case GlobalBasketRollupStatusFailed:
		return true
	}
	return false
}

func (g *GlobalBasketRollup) CanMoveTo(next GlobalBasketRollupStatus) bool {
	switch g.Status {
	case GlobalBasketRollupStatusNew:
		return next == GlobalBasketRollupStatusDone
	case GlobalBasketRollupStatusQueued:
		return next == GlobalBasketRollupStatusRunning || next == GlobalBasketRollupStatusFailed
	case GlobalBasketRollupStatusRunning:
		return next == GlobalBasketRollupStatusDone
	case GlobalBasketRollupStatusDone:
		return next == GlobalBasketRollupStatusFailed
	}
	return false
}

func (g *GlobalBasketRollup) MoveTo(next GlobalBasketRollupStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global basket rollup %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalBasketRollup) Label() string {
	return fmt.Sprintf("%v (%v)", g.Code, g.Name)
}

func (g *GlobalBasketRollup) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalBasketRollup) MeasuredValue() float64 {
	return g.Ceiling
}

func (g *GlobalBasketRollup) Copy() *GlobalBasketRollup {
	return &GlobalBasketRollup{
		Code:      g.Code,
		Name:      g.Name,
		Ceiling:   g.Ceiling,
		ShelfCode: g.ShelfCode,
		Tags:      g.Tags,
		Brand:     g.Brand,
		Status:    g.Status,
	}
}

func (g *GlobalBasketRollup) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalBasketRollup starts a global basket rollup in status new.
func NewGlobalBasketRollup(code string, name string) *GlobalBasketRollup {
	return &GlobalBasketRollup{
		Code:      code,
		Name:      name,
		Ceiling:   0.0,
		ShelfCode: "",
		Tags:      []string{},
		Brand:     "",
		Status:    GlobalBasketRollupStatusNew,
	}
}

// GlobalBasketRollupRule is a rule a global basket rollup must pass. Check returns its problems, or none.
type GlobalBasketRollupRule interface {
	Check(item *GlobalBasketRollup) []string
}

type GlobalBasketRollupRequiredNameRule struct {
	Message string
}

var _ GlobalBasketRollupRule = (*GlobalBasketRollupRequiredNameRule)(nil)

func (g *GlobalBasketRollupRequiredNameRule) Check(item *GlobalBasketRollup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalBasketRollupCodeLengthRule struct {
	MaxLength int
}

var _ GlobalBasketRollupRule = (*GlobalBasketRollupCodeLengthRule)(nil)

func (g *GlobalBasketRollupCodeLengthRule) Check(item *GlobalBasketRollup) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalBasketRollupBrandLengthRule struct {
	MaxLength int
}

var _ GlobalBasketRollupRule = (*GlobalBasketRollupBrandLengthRule)(nil)

func (g *GlobalBasketRollupBrandLengthRule) Check(item *GlobalBasketRollup) []string {
	size := len(item.Brand)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalBasketRollupAllowedNameRule struct {
	Allowed []string
}

var _ GlobalBasketRollupRule = (*GlobalBasketRollupAllowedNameRule)(nil)

func (g *GlobalBasketRollupAllowedNameRule) Check(item *GlobalBasketRollup) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

type GlobalBasketRollupRequiredShelfCodeRule struct {
	Message string
}

var _ GlobalBasketRollupRule = (*GlobalBasketRollupRequiredShelfCodeRule)(nil)

func (g *GlobalBasketRollupRequiredShelfCodeRule) Check(item *GlobalBasketRollup) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalBasketRollupCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalBasketRollupRule = (*GlobalBasketRollupCeilingRangeRule)(nil)

func (g *GlobalBasketRollupCeilingRangeRule) Check(item *GlobalBasketRollup) []string {
	value := item.Ceiling
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, g.Max))
	}
	return problems
}

// GlobalBasketRollupValidator runs every rule of a global basket rollup.
type GlobalBasketRollupValidator struct {
	Rules []GlobalBasketRollupRule
}

func (g *GlobalBasketRollupValidator) Validate(item *GlobalBasketRollup) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalBasketRollupValidator) RequireValid(item *GlobalBasketRollup) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalBasketRollupValidator) ValidateAll(items []*GlobalBasketRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalBasketRollupValidator() *GlobalBasketRollupValidator {
	return &GlobalBasketRollupValidator{
		Rules: []GlobalBasketRollupRule{
			&GlobalBasketRollupRequiredNameRule{Message: "global basket rollup needs a value"},
			&GlobalBasketRollupCodeLengthRule{MaxLength: 120},
			&GlobalBasketRollupBrandLengthRule{MaxLength: 32},
			&GlobalBasketRollupAllowedNameRule{Allowed: []string{"lenient", "tiered"}},
			&GlobalBasketRollupRequiredShelfCodeRule{Message: "global basket rollup needs an entry"},
			&GlobalBasketRollupCeilingRangeRule{Min: 0.6, Max: 1056.8},
		},
	}
}

// GlobalBasketRollupStore keeps global basket rollups by code.
type GlobalBasketRollupStore interface {
	Find(code string) (*GlobalBasketRollup, bool)
	Save(item *GlobalBasketRollup)
	Remove(code string) bool
	List() []*GlobalBasketRollup
}

// MemoryGlobalBasketRollupStore keeps records in memory, in the order they were first saved.
type MemoryGlobalBasketRollupStore struct {
	Items map[string]*GlobalBasketRollup
	Order []string
}

var _ GlobalBasketRollupStore = (*MemoryGlobalBasketRollupStore)(nil)

func (m *MemoryGlobalBasketRollupStore) Find(code string) (*GlobalBasketRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalBasketRollupStore) Save(item *GlobalBasketRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalBasketRollupStore) Remove(code string) bool {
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

func (m *MemoryGlobalBasketRollupStore) List() []*GlobalBasketRollup {
	out := []*GlobalBasketRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalBasketRollupStore() GlobalBasketRollupStore {
	return &MemoryGlobalBasketRollupStore{Items: map[string]*GlobalBasketRollup{}, Order: []string{}}
}

// CachedGlobalBasketRollupStore serves reads from a short-lived cache in front of another store.
type CachedGlobalBasketRollupStore struct {
	Inner  GlobalBasketRollupStore
	Cache  *cache.TTLCache[*GlobalBasketRollup]
	Hits   int
	Misses int
}

var _ GlobalBasketRollupStore = (*CachedGlobalBasketRollupStore)(nil)

func (c *CachedGlobalBasketRollupStore) Find(code string) (*GlobalBasketRollup, bool) {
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

func (c *CachedGlobalBasketRollupStore) Save(item *GlobalBasketRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalBasketRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalBasketRollupStore) List() []*GlobalBasketRollup {
	return c.Inner.List()
}

func NewCachedGlobalBasketRollupStore(inner GlobalBasketRollupStore, ttl int, clockValue clock.Clock) GlobalBasketRollupStore {
	return &CachedGlobalBasketRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalBasketRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalBasketRollupQuery selects global basket rollups. Empty fields match all.
type GlobalBasketRollupQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (g *GlobalBasketRollupQuery) Matches(item *GlobalBasketRollup) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Ceiling < g.MinCeiling {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalBasketRollupQuery) Apply(items []*GlobalBasketRollup) []*GlobalBasketRollup {
	matched := collections.Filter(items, func(candidate *GlobalBasketRollup) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalBasketRollups(store GlobalBasketRollupStore, query *GlobalBasketRollupQuery) []*GlobalBasketRollup {
	return query.Apply(store.List())
}

// GlobalBasketRollupAdjuster is one step of the global basket rollup calculation.
type GlobalBasketRollupAdjuster interface {
	Describe() string
	Adjust(item *GlobalBasketRollup, value float64) float64
}

type TieredGlobalBasketRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalBasketRollupAdjuster = (*TieredGlobalBasketRollupAdjuster)(nil)

func (tgbra *TieredGlobalBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgbra.Bounds))
}

func (tgbra *TieredGlobalBasketRollupAdjuster) Adjust(item *GlobalBasketRollup, value float64) float64 {
	for index := range len(tgbra.Bounds) {
		if value <= tgbra.Bounds[index] && index < len(tgbra.Rates) {
			return value * tgbra.Rates[index]
		}
	}
	return value
}

type PercentGlobalBasketRollupAdjuster struct {
	Percent float64
}

var _ GlobalBasketRollupAdjuster = (*PercentGlobalBasketRollupAdjuster)(nil)

func (p *PercentGlobalBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalBasketRollupAdjuster) Adjust(item *GlobalBasketRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type GlobalBasketRollupCeilingOffsetAdjuster struct {
	Weight float64
}

var _ GlobalBasketRollupAdjuster = (*GlobalBasketRollupCeilingOffsetAdjuster)(nil)

func (g *GlobalBasketRollupCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", g.Weight)
}

func (g *GlobalBasketRollupCeilingOffsetAdjuster) Adjust(item *GlobalBasketRollup, value float64) float64 {
	return value + item.Ceiling*g.Weight
}

type FlaggedGlobalBasketRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalBasketRollupAdjuster = (*FlaggedGlobalBasketRollupAdjuster)(nil)

func (f *FlaggedGlobalBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalBasketRollupAdjuster) Adjust(item *GlobalBasketRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapGlobalBasketRollupAdjuster struct {
	Cap float64
}

var _ GlobalBasketRollupAdjuster = (*CapGlobalBasketRollupAdjuster)(nil)

func (c *CapGlobalBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalBasketRollupAdjuster) Adjust(item *GlobalBasketRollup, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumGlobalBasketRollupAdjuster struct {
	Minimum float64
}

var _ GlobalBasketRollupAdjuster = (*MinimumGlobalBasketRollupAdjuster)(nil)

func (m *MinimumGlobalBasketRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalBasketRollupAdjuster) Adjust(item *GlobalBasketRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// GlobalBasketRollupEngine runs the global basket rollup steps in order and keeps a trace of each.
type GlobalBasketRollupEngine struct {
	Steps   []GlobalBasketRollupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalBasketRollupEngine) Price(item *GlobalBasketRollup) float64 {
	current := item.MeasuredValue()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalBasketRollupEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalBasketRollupEngine) EvaluateAll(items []*GlobalBasketRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Price(item)
	}
	return results
}

func DefaultGlobalBasketRollupEngine(flagsValue *flags.Registry) *GlobalBasketRollupEngine {
	return &GlobalBasketRollupEngine{
		Steps: []GlobalBasketRollupAdjuster{
			&TieredGlobalBasketRollupAdjuster{
				Bounds: []float64{3983.0, 4506.0, 8733.0, 8944.0},
				Rates:  []float64{0.82, 0.98, 1.17, 0.89},
			},
			&PercentGlobalBasketRollupAdjuster{Percent: -15.5},
			&GlobalBasketRollupCeilingOffsetAdjuster{Weight: 1.95},
			&FlaggedGlobalBasketRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "global-basket-rollup-regional",
				Percent: 3.7,
			},
			&CapGlobalBasketRollupAdjuster{Cap: 18559.0},
			&MinimumGlobalBasketRollupAdjuster{Minimum: 12.6},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 13428.1,
	}
}

// GlobalBasketRollupView how screens and exports show a global basket rollup.
type GlobalBasketRollupView struct {
	CodeText      string
	NameText      string
	Ceiling       string
	ShelfCodeText string
	Brand         string
	StatusLabel   string
}

func ToGlobalBasketRollupView(item *GlobalBasketRollup) *GlobalBasketRollupView {
	return &GlobalBasketRollupView{
		CodeText:      text.Truncate(item.Code, 80),
		NameText:      item.Name,
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ShelfCodeText: item.ShelfCode,
		Brand:         text.Truncate(item.Brand, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalBasketRollupViews(items []*GlobalBasketRollup) []*GlobalBasketRollupView {
	views := []*GlobalBasketRollupView{}
	for _, item := range items {
		views = append(views, ToGlobalBasketRollupView(item))
	}
	return views
}

func SumGlobalBasketRollupView(view *GlobalBasketRollupView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCeiling, nil
}

func GlobalBasketRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyGlobalBasketRollup names the band a global basket rollup score falls in.
func ClassifyGlobalBasketRollup(score float64) string {
	if score < 31.4 {
		return "medium"
	}
	if score < 42.4 {
		return "critical"
	}
	return "ok"
}
