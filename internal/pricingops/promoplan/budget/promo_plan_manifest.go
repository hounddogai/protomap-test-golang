package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanManifestStatus where a promo plan manifest is in its life cycle.
type PromoPlanManifestStatus string

const (
	PromoPlanManifestStatusRequested PromoPlanManifestStatus = "requested"
	PromoPlanManifestStatusGranted   PromoPlanManifestStatus = "granted"
	PromoPlanManifestStatusRevoked   PromoPlanManifestStatus = "revoked"
	PromoPlanManifestStatusExpired   PromoPlanManifestStatus = "expired"
)

// PromoPlanManifest is a promo plan manifest. Its code is unique within a tenant.
type PromoPlanManifest struct {
	Code         string
	Label        string
	UnitPrice    float64
	EndsAt       int
	TaxCode      string
	ReorderPoint int
	Budget       float64
	Ceiling      float64
	StartsAt     int
	Minimum      float64
	Status       PromoPlanManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanManifest) IsTerminal() bool {
	switch p.Status {
	case PromoPlanManifestStatusExpired:
		return true
	}
	return false
}

func (p *PromoPlanManifest) CanMoveTo(next PromoPlanManifestStatus) bool {
	switch p.Status {
	case PromoPlanManifestStatusRequested:
		return next == PromoPlanManifestStatusRevoked || next == PromoPlanManifestStatusExpired
	case PromoPlanManifestStatusGranted:
		return next == PromoPlanManifestStatusRevoked
	case PromoPlanManifestStatusRevoked:
		return next == PromoPlanManifestStatusExpired
	}
	return false
}

func (p *PromoPlanManifest) MoveTo(next PromoPlanManifestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan manifest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanManifest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PromoPlanManifest) WeightedExposure() float64 {
	return math.Round(p.Ceiling*float64(p.ReorderPoint)*100) / 100
}

func (p *PromoPlanManifest) Copy() *PromoPlanManifest {
	return &PromoPlanManifest{
		Code:         p.Code,
		Label:        p.Label,
		UnitPrice:    p.UnitPrice,
		EndsAt:       p.EndsAt,
		TaxCode:      p.TaxCode,
		ReorderPoint: p.ReorderPoint,
		Budget:       p.Budget,
		Ceiling:      p.Ceiling,
		StartsAt:     p.StartsAt,
		Minimum:      p.Minimum,
		Status:       p.Status,
	}
}

func (p *PromoPlanManifest) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPromoPlanManifest starts a promo plan manifest in status requested.
func NewPromoPlanManifest(code string, label string) *PromoPlanManifest {
	return &PromoPlanManifest{
		Code:         code,
		Label:        label,
		UnitPrice:    0.0,
		EndsAt:       0,
		TaxCode:      "",
		ReorderPoint: 0,
		Budget:       0.0,
		Ceiling:      0.0,
		StartsAt:     0,
		Minimum:      0.0,
		Status:       PromoPlanManifestStatusRequested,
	}
}

// PromoPlanManifestRule is a rule a promo plan manifest must pass. Check returns its problems, or none.
type PromoPlanManifestRule interface {
	Check(item *PromoPlanManifest) []string
}

type PromoPlanManifestAllowedCodeRule struct {
	Allowed []string
}

var _ PromoPlanManifestRule = (*PromoPlanManifestAllowedCodeRule)(nil)

func (p *PromoPlanManifestAllowedCodeRule) Check(item *PromoPlanManifest) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type PromoPlanManifestCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanManifestRule = (*PromoPlanManifestCodeLengthRule)(nil)

func (p *PromoPlanManifestCodeLengthRule) Check(item *PromoPlanManifest) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanManifestRequiredCodeRule struct {
	Message string
}

var _ PromoPlanManifestRule = (*PromoPlanManifestRequiredCodeRule)(nil)

func (p *PromoPlanManifestRequiredCodeRule) Check(item *PromoPlanManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanManifestValidator runs every rule of a promo plan manifest.
type PromoPlanManifestValidator struct {
	Rules []PromoPlanManifestRule
}

func (p *PromoPlanManifestValidator) Validate(item *PromoPlanManifest) []string {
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

func (p *PromoPlanManifestValidator) RequireValid(item *PromoPlanManifest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanManifestValidator) ValidateAll(items []*PromoPlanManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanManifestValidator() *PromoPlanManifestValidator {
	return &PromoPlanManifestValidator{
		Rules: []PromoPlanManifestRule{
			&PromoPlanManifestAllowedCodeRule{Allowed: []string{"fallback"}},
			&PromoPlanManifestCodeLengthRule{MaxLength: 80},
			&PromoPlanManifestRequiredCodeRule{Message: "promo plan manifest needs a value"},
		},
	}
}

// PromoPlanManifestStore keeps promo plan manifests by code.
type PromoPlanManifestStore interface {
	Find(code string) (*PromoPlanManifest, bool)
	Save(item *PromoPlanManifest)
	Remove(code string) bool
	List() []*PromoPlanManifest
}

// MemoryPromoPlanManifestStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanManifestStore struct {
	Items map[string]*PromoPlanManifest
	Order []string
}

var _ PromoPlanManifestStore = (*MemoryPromoPlanManifestStore)(nil)

func (m *MemoryPromoPlanManifestStore) Find(code string) (*PromoPlanManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanManifestStore) Save(item *PromoPlanManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanManifestStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanManifestStore) List() []*PromoPlanManifest {
	out := []*PromoPlanManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanManifestStore() PromoPlanManifestStore {
	return &MemoryPromoPlanManifestStore{Items: map[string]*PromoPlanManifest{}, Order: []string{}}
}

// CachedPromoPlanManifestStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanManifestStore struct {
	Inner  PromoPlanManifestStore
	Cache  *cache.TTLCache[*PromoPlanManifest]
	Hits   int
	Misses int
}

var _ PromoPlanManifestStore = (*CachedPromoPlanManifestStore)(nil)

func (c *CachedPromoPlanManifestStore) Find(code string) (*PromoPlanManifest, bool) {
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

func (c *CachedPromoPlanManifestStore) Save(item *PromoPlanManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanManifestStore) List() []*PromoPlanManifest {
	return c.Inner.List()
}

func NewCachedPromoPlanManifestStore(inner PromoPlanManifestStore, ttl int, clockValue clock.Clock) PromoPlanManifestStore {
	return &CachedPromoPlanManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanManifestQuery selects promo plan manifests. Empty fields match all.
type PromoPlanManifestQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (p *PromoPlanManifestQuery) Matches(item *PromoPlanManifest) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Minimum < p.MinMinimum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanManifestQuery) Apply(items []*PromoPlanManifest) []*PromoPlanManifest {
	matched := collections.Filter(items, func(candidate *PromoPlanManifest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanManifests(store PromoPlanManifestStore, query *PromoPlanManifestQuery) []*PromoPlanManifest {
	return query.Apply(store.List())
}

// PromoPlanManifestFactor is one step of the promo plan manifest calculation.
type PromoPlanManifestFactor interface {
	Describe() string
	Adjust(item *PromoPlanManifest, value float64) float64
}

type MinimumPromoPlanManifestAdjuster struct {
	Minimum float64
}

var _ PromoPlanManifestFactor = (*MinimumPromoPlanManifestAdjuster)(nil)

func (m *MinimumPromoPlanManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanManifestAdjuster) Adjust(item *PromoPlanManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPromoPlanManifestAdjuster struct {
	Percent float64
}

var _ PromoPlanManifestFactor = (*PercentPromoPlanManifestAdjuster)(nil)

func (p *PercentPromoPlanManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanManifestAdjuster) Adjust(item *PromoPlanManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPromoPlanManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanManifestFactor = (*FlaggedPromoPlanManifestAdjuster)(nil)

func (f *FlaggedPromoPlanManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanManifestAdjuster) Adjust(item *PromoPlanManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PromoPlanManifestEngine runs the promo plan manifest steps in order and keeps a trace of each.
type PromoPlanManifestEngine struct {
	Steps   []PromoPlanManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanManifestEngine) Compute(item *PromoPlanManifest) float64 {
	current := item.WeightedExposure()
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

func (p *PromoPlanManifestEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanManifestEngine) EvaluateAll(items []*PromoPlanManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPromoPlanManifestEngine(flagsValue *flags.Registry) *PromoPlanManifestEngine {
	return &PromoPlanManifestEngine{
		Steps: []PromoPlanManifestFactor{
			&MinimumPromoPlanManifestAdjuster{Minimum: 49.6},
			&PercentPromoPlanManifestAdjuster{Percent: 12.5},
			&FlaggedPromoPlanManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "promo-plan-manifest-weighted",
				Percent: 4.3,
			},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 41381.3,
	}
}

// PromoPlanManifestView how screens and exports show a promo plan manifest.
type PromoPlanManifestView struct {
	Code          string
	Label         string
	UnitPriceText string
	EndsAt        string
	TaxCode       string
	ReorderPoint  string
	Budget        string
	Ceiling       string
	StartsAt      string
	Minimum       string
	StatusLabel   string
}

func ToPromoPlanManifestView(item *PromoPlanManifest) *PromoPlanManifestView {
	return &PromoPlanManifestView{
		Code:          item.Code,
		Label:         item.Label,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		EndsAt:        strconv.Itoa(item.EndsAt),
		TaxCode:       item.TaxCode,
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StartsAt:      strconv.Itoa(item.StartsAt),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanManifestViews(items []*PromoPlanManifest) []*PromoPlanManifestView {
	views := []*PromoPlanManifestView{}
	for _, item := range items {
		views = append(views, ToPromoPlanManifestView(item))
	}
	return views
}

func SumPromoPlanManifestView(view *PromoPlanManifestView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedUnitPrice + float64(parsedEndsAt) + float64(parsedReorderPoint), nil
}

// PromoPlanManifestReport totals of promo plan manifests by label.
type PromoPlanManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanManifestReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPromoPlanManifestReport(title string, items []*PromoPlanManifest, clockValue clock.Clock) *PromoPlanManifestReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanManifest) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PromoPlanManifestDesk moves promo plan manifests through their life cycle and keeps a journal of what it
// did.
type PromoPlanManifestDesk struct {
	Store     PromoPlanManifestStore
	Validator *PromoPlanManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PromoPlanManifestEngine
}

func (p *PromoPlanManifestDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanManifestDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan manifest %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanManifestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PromoPlanManifestDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan manifest %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanManifestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PromoPlanManifestDesk) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("promo plan manifest %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PromoPlanManifestDesk) Sweep(cutoff int) int {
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

func NewPromoPlanManifestDesk(store PromoPlanManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *PromoPlanManifestDesk {
	return &PromoPlanManifestDesk{
		Store:     store,
		Validator: DefaultPromoPlanManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPromoPlanManifestEngine(flagsValue),
	}
}

// ProbePromoPlanManifest runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanManifest() int {
	policy := retry.DefaultPolicy("promo-plan-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPromoPlanManifest names the band a promo plan manifest score falls in.
func ClassifyPromoPlanManifest(score float64) string {
	if score < 56.5 {
		return "watch"
	}
	if score < 72.1 {
		return "high"
	}
	if score < 73.4 {
		return "ok"
	}
	if score < 89.7 {
		return "medium"
	}
	return "elevated"
}
