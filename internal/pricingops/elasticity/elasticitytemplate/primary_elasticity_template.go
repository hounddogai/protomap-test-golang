// Package elasticitytemplate holds the primary elasticity template records of pricingops's elasticity work,
// and the rules, stores, and calculations around them.
package elasticitytemplate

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

// PrimaryElasticityTemplateStatus where a primary elasticity template is in its life cycle.
type PrimaryElasticityTemplateStatus string

const (
	PrimaryElasticityTemplateStatusIdle     PrimaryElasticityTemplateStatus = "idle"
	PrimaryElasticityTemplateStatusWarming  PrimaryElasticityTemplateStatus = "warming"
	PrimaryElasticityTemplateStatusReady    PrimaryElasticityTemplateStatus = "ready"
	PrimaryElasticityTemplateStatusDraining PrimaryElasticityTemplateStatus = "draining"
	PrimaryElasticityTemplateStatusStopped  PrimaryElasticityTemplateStatus = "stopped"
)

// PrimaryElasticityTemplate is a primary elasticity template as the elasticity team keeps it.
type PrimaryElasticityTemplate struct {
	Code      string
	Label     string
	Pinned    bool
	GraceDays int
	Currency  string
	PackSize  int
	UpdatedAt int
	Locale    string
	Ratio     float64
	UnitPrice float64
	EndsAt    int
	Status    PrimaryElasticityTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryElasticityTemplate) IsTerminal() bool {
	switch p.Status {
	case PrimaryElasticityTemplateStatusStopped:
		return true
	}
	return false
}

func (p *PrimaryElasticityTemplate) CanMoveTo(next PrimaryElasticityTemplateStatus) bool {
	switch p.Status {
	case PrimaryElasticityTemplateStatusIdle:
		return next == PrimaryElasticityTemplateStatusReady
	case PrimaryElasticityTemplateStatusWarming:
		return next == PrimaryElasticityTemplateStatusReady || next == PrimaryElasticityTemplateStatusStopped
	case PrimaryElasticityTemplateStatusReady:
		switch next {
		case PrimaryElasticityTemplateStatusDraining:
			return true
		}
		return false
	case PrimaryElasticityTemplateStatusDraining:
		return next == PrimaryElasticityTemplateStatusStopped
	}
	return false
}

func (p *PrimaryElasticityTemplate) MoveTo(next PrimaryElasticityTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary elasticity template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryElasticityTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PrimaryElasticityTemplate) EffectiveVolume() float64 {
	return math.Round((float64(p.UpdatedAt)+float64(p.GraceDays))*100) / 100
}

func (p *PrimaryElasticityTemplate) Copy() *PrimaryElasticityTemplate {
	return &PrimaryElasticityTemplate{
		Code:      p.Code,
		Label:     p.Label,
		Pinned:    p.Pinned,
		GraceDays: p.GraceDays,
		Currency:  p.Currency,
		PackSize:  p.PackSize,
		UpdatedAt: p.UpdatedAt,
		Locale:    p.Locale,
		Ratio:     p.Ratio,
		UnitPrice: p.UnitPrice,
		EndsAt:    p.EndsAt,
		Status:    p.Status,
	}
}

func (p *PrimaryElasticityTemplate) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPrimaryElasticityTemplate starts a primary elasticity template in status idle.
func NewPrimaryElasticityTemplate(code string, label string) *PrimaryElasticityTemplate {
	return &PrimaryElasticityTemplate{
		Code:      code,
		Label:     label,
		Pinned:    false,
		GraceDays: 0,
		Currency:  "",
		PackSize:  0,
		UpdatedAt: 0,
		Locale:    "",
		Ratio:     0.0,
		UnitPrice: 0.0,
		EndsAt:    0,
		Status:    PrimaryElasticityTemplateStatusIdle,
	}
}

// PrimaryElasticityTemplateStore keeps primary elasticity templates by code.
type PrimaryElasticityTemplateStore interface {
	Find(code string) (*PrimaryElasticityTemplate, bool)
	Save(item *PrimaryElasticityTemplate)
	Remove(code string) bool
	List() []*PrimaryElasticityTemplate
}

// MemoryPrimaryElasticityTemplateStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryElasticityTemplateStore struct {
	Items map[string]*PrimaryElasticityTemplate
	Order []string
}

var _ PrimaryElasticityTemplateStore = (*MemoryPrimaryElasticityTemplateStore)(nil)

func (m *MemoryPrimaryElasticityTemplateStore) Find(code string) (*PrimaryElasticityTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryElasticityTemplateStore) Save(item *PrimaryElasticityTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryElasticityTemplateStore) Remove(code string) bool {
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

func (m *MemoryPrimaryElasticityTemplateStore) List() []*PrimaryElasticityTemplate {
	out := []*PrimaryElasticityTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryElasticityTemplateStore() PrimaryElasticityTemplateStore {
	return &MemoryPrimaryElasticityTemplateStore{
		Items: map[string]*PrimaryElasticityTemplate{},
		Order: []string{},
	}
}

// CachedPrimaryElasticityTemplateStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryElasticityTemplateStore struct {
	Inner  PrimaryElasticityTemplateStore
	Cache  *cache.TTLCache[*PrimaryElasticityTemplate]
	Hits   int
	Misses int
}

var _ PrimaryElasticityTemplateStore = (*CachedPrimaryElasticityTemplateStore)(nil)

func (c *CachedPrimaryElasticityTemplateStore) Find(code string) (*PrimaryElasticityTemplate, bool) {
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

func (c *CachedPrimaryElasticityTemplateStore) Save(item *PrimaryElasticityTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryElasticityTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryElasticityTemplateStore) List() []*PrimaryElasticityTemplate {
	return c.Inner.List()
}

func NewCachedPrimaryElasticityTemplateStore(inner PrimaryElasticityTemplateStore, ttl int, clockValue clock.Clock) PrimaryElasticityTemplateStore {
	return &CachedPrimaryElasticityTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryElasticityTemplate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryElasticityTemplateQuery selects primary elasticity templates. Empty fields match all.
type PrimaryElasticityTemplateQuery struct {
	Locale   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PrimaryElasticityTemplateQuery) Matches(item *PrimaryElasticityTemplate) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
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

func (p *PrimaryElasticityTemplateQuery) Apply(items []*PrimaryElasticityTemplate) []*PrimaryElasticityTemplate {
	matched := collections.Filter(items, func(candidate *PrimaryElasticityTemplate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryElasticityTemplates(store PrimaryElasticityTemplateStore, query *PrimaryElasticityTemplateQuery) []*PrimaryElasticityTemplate {
	return query.Apply(store.List())
}

// PrimaryElasticityTemplateModifier is one step of the primary elasticity template calculation.
type PrimaryElasticityTemplateModifier interface {
	Describe() string
	Adjust(item *PrimaryElasticityTemplate, value float64) float64
}

type RoundingPrimaryElasticityTemplateAdjuster struct {
	Step float64
}

var _ PrimaryElasticityTemplateModifier = (*RoundingPrimaryElasticityTemplateAdjuster)(nil)

func (r *RoundingPrimaryElasticityTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryElasticityTemplateAdjuster) Adjust(item *PrimaryElasticityTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPrimaryElasticityTemplateAdjuster struct {
	Percent float64
}

var _ PrimaryElasticityTemplateModifier = (*PercentPrimaryElasticityTemplateAdjuster)(nil)

func (p *PercentPrimaryElasticityTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryElasticityTemplateAdjuster) Adjust(item *PrimaryElasticityTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPrimaryElasticityTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryElasticityTemplateModifier = (*FlaggedPrimaryElasticityTemplateAdjuster)(nil)

func (f *FlaggedPrimaryElasticityTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryElasticityTemplateAdjuster) Adjust(item *PrimaryElasticityTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPrimaryElasticityTemplateAdjuster struct {
	Cap float64
}

var _ PrimaryElasticityTemplateModifier = (*CapPrimaryElasticityTemplateAdjuster)(nil)

func (c *CapPrimaryElasticityTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryElasticityTemplateAdjuster) Adjust(item *PrimaryElasticityTemplate, value float64) float64 {
	return min(value, c.Cap)
}

// PrimaryElasticityTemplateEngine runs the primary elasticity template steps in order and keeps a trace of
// each.
type PrimaryElasticityTemplateEngine struct {
	Steps   []PrimaryElasticityTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryElasticityTemplateEngine) Price(item *PrimaryElasticityTemplate) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryElasticityTemplateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryElasticityTemplateEngine) EvaluateAll(items []*PrimaryElasticityTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryElasticityTemplateEngine(flagsValue *flags.Registry) *PrimaryElasticityTemplateEngine {
	return &PrimaryElasticityTemplateEngine{
		Steps: []PrimaryElasticityTemplateModifier{
			&RoundingPrimaryElasticityTemplateAdjuster{Step: 0.5},
			&PercentPrimaryElasticityTemplateAdjuster{Percent: 21.8},
			&FlaggedPrimaryElasticityTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-elasticity-template-tiered",
				Percent: 9.3,
			},
			&CapPrimaryElasticityTemplateAdjuster{Cap: 42754.0},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 63278.7,
	}
}

// PrimaryElasticityTemplateView how screens and exports show a primary elasticity template.
type PrimaryElasticityTemplateView struct {
	CodeText    string
	LabelText   string
	Pinned      string
	GraceDays   string
	Currency    string
	PackSize    string
	UpdatedAt   string
	LocaleText  string
	Ratio       string
	UnitPrice   string
	EndsAt      string
	StatusLabel string
}

func ToPrimaryElasticityTemplateView(item *PrimaryElasticityTemplate) *PrimaryElasticityTemplateView {
	return &PrimaryElasticityTemplateView{
		CodeText:    item.Code,
		LabelText:   text.Truncate(item.Label, 40),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Currency:    text.Truncate(item.Currency, 80),
		PackSize:    strconv.Itoa(item.PackSize),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		LocaleText:  text.Truncate(item.Locale, 40),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		EndsAt:      strconv.Itoa(item.EndsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryElasticityTemplateViews(items []*PrimaryElasticityTemplate) []*PrimaryElasticityTemplateView {
	views := []*PrimaryElasticityTemplateView{}
	for _, item := range items {
		views = append(views, ToPrimaryElasticityTemplateView(item))
	}
	return views
}

func SumPrimaryElasticityTemplateView(view *PrimaryElasticityTemplateView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedPackSize) + float64(parsedUpdatedAt), nil
}

// PrimaryElasticityTemplateReport totals of primary elasticity templates by locale.
type PrimaryElasticityTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryElasticityTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryElasticityTemplateReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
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

func BuildPrimaryElasticityTemplateReport(title string, items []*PrimaryElasticityTemplate, clockValue clock.Clock) *PrimaryElasticityTemplateReport {
	groups := collections.GroupBy(items, func(entry *PrimaryElasticityTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryElasticityTemplate) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryElasticityTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryElasticityTemplateBudgetFit counts how many amounts fit in a budget of 30483.0, in order.
func PrimaryElasticityTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30483.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryElasticityTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePrimaryElasticityTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryElasticityTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
