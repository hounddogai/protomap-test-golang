// Package quota holds the localization quota records of assortment's localization work, and the rules,
// stores, and calculations around them.
package quota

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

// LocalizationQuotaStatus where a localization quota is in its life cycle.
type LocalizationQuotaStatus string

const (
	LocalizationQuotaStatusIdle     LocalizationQuotaStatus = "idle"
	LocalizationQuotaStatusWarming  LocalizationQuotaStatus = "warming"
	LocalizationQuotaStatusReady    LocalizationQuotaStatus = "ready"
	LocalizationQuotaStatusDraining LocalizationQuotaStatus = "draining"
	LocalizationQuotaStatusStopped  LocalizationQuotaStatus = "stopped"
)

// LocalizationQuota is the record of a localization quota and its current status.
type LocalizationQuota struct {
	Code      string
	Name      string
	Label     string
	Minimum   float64
	GraceDays int
	Quantity  int
	StartsAt  int
	ListPrice float64
	Status    LocalizationQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationQuota) IsTerminal() bool {
	switch l.Status {
	case LocalizationQuotaStatusStopped:
		return true
	}
	return false
}

func (l *LocalizationQuota) CanMoveTo(next LocalizationQuotaStatus) bool {
	switch l.Status {
	case LocalizationQuotaStatusIdle:
		switch next {
		case LocalizationQuotaStatusWarming:
			return true
		}
		return false
	case LocalizationQuotaStatusWarming:
		return next == LocalizationQuotaStatusDraining || next == LocalizationQuotaStatusStopped
	case LocalizationQuotaStatusReady:
		switch next {
		case LocalizationQuotaStatusDraining, LocalizationQuotaStatusStopped:
			return true
		}
		return false
	case LocalizationQuotaStatusDraining:
		return next == LocalizationQuotaStatusStopped
	}
	return false
}

func (l *LocalizationQuota) MoveTo(next LocalizationQuotaStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization quota %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LocalizationQuota) EffectiveExposure() float64 {
	return math.Round(float64(l.Quantity)*l.ListPrice*100) / 100
}

func (l *LocalizationQuota) Copy() *LocalizationQuota {
	return &LocalizationQuota{
		Code:      l.Code,
		Name:      l.Name,
		Label:     l.Label,
		Minimum:   l.Minimum,
		GraceDays: l.GraceDays,
		Quantity:  l.Quantity,
		StartsAt:  l.StartsAt,
		ListPrice: l.ListPrice,
		Status:    l.Status,
	}
}

func (l *LocalizationQuota) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLocalizationQuota starts a localization quota in status idle.
func NewLocalizationQuota(code string, name string) *LocalizationQuota {
	return &LocalizationQuota{
		Code:      code,
		Name:      name,
		Label:     "",
		Minimum:   0.0,
		GraceDays: 0,
		Quantity:  0,
		StartsAt:  0,
		ListPrice: 0.0,
		Status:    LocalizationQuotaStatusIdle,
	}
}

// LocalizationQuotaRule is a rule a localization quota must pass. Check returns its problems, or none.
type LocalizationQuotaRule interface {
	Check(item *LocalizationQuota) []string
}

type LocalizationQuotaStartsAtRangeRule struct {
	Min int
	Max int
}

var _ LocalizationQuotaRule = (*LocalizationQuotaStartsAtRangeRule)(nil)

func (l *LocalizationQuotaStartsAtRangeRule) Check(item *LocalizationQuota) []string {
	value := item.StartsAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationQuotaRequiredNameRule struct {
	Message string
}

var _ LocalizationQuotaRule = (*LocalizationQuotaRequiredNameRule)(nil)

func (l *LocalizationQuotaRequiredNameRule) Check(item *LocalizationQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationQuotaMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationQuotaRule = (*LocalizationQuotaMinimumRangeRule)(nil)

func (l *LocalizationQuotaMinimumRangeRule) Check(item *LocalizationQuota) []string {
	value := item.Minimum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationQuotaRequiredCodeRule struct {
	Message string
}

var _ LocalizationQuotaRule = (*LocalizationQuotaRequiredCodeRule)(nil)

func (l *LocalizationQuotaRequiredCodeRule) Check(item *LocalizationQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationQuotaLabelLengthRule struct {
	MaxLength int
}

var _ LocalizationQuotaRule = (*LocalizationQuotaLabelLengthRule)(nil)

func (l *LocalizationQuotaLabelLengthRule) Check(item *LocalizationQuota) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationQuotaValidator runs every rule of a localization quota.
type LocalizationQuotaValidator struct {
	Rules []LocalizationQuotaRule
}

func (l *LocalizationQuotaValidator) Validate(item *LocalizationQuota) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationQuotaValidator) RequireValid(item *LocalizationQuota) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationQuotaValidator) ValidateAll(items []*LocalizationQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationQuotaValidator() *LocalizationQuotaValidator {
	return &LocalizationQuotaValidator{
		Rules: []LocalizationQuotaRule{
			&LocalizationQuotaStartsAtRangeRule{Min: 80, Max: 3600},
			&LocalizationQuotaRequiredNameRule{Message: "localization quota needs a value"},
			&LocalizationQuotaMinimumRangeRule{Min: 4.0, Max: 4058.7},
			&LocalizationQuotaRequiredCodeRule{Message: "localization quota needs an entry"},
			&LocalizationQuotaLabelLengthRule{MaxLength: 32},
		},
	}
}

// LocalizationQuotaStore keeps localization quotas by code.
type LocalizationQuotaStore interface {
	Find(code string) (*LocalizationQuota, bool)
	Save(item *LocalizationQuota)
	Remove(code string) bool
	List() []*LocalizationQuota
}

// MemoryLocalizationQuotaStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationQuotaStore struct {
	Items map[string]*LocalizationQuota
	Order []string
}

var _ LocalizationQuotaStore = (*MemoryLocalizationQuotaStore)(nil)

func (m *MemoryLocalizationQuotaStore) Find(code string) (*LocalizationQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationQuotaStore) Save(item *LocalizationQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationQuotaStore) Remove(code string) bool {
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

func (m *MemoryLocalizationQuotaStore) List() []*LocalizationQuota {
	out := []*LocalizationQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationQuotaStore() LocalizationQuotaStore {
	return &MemoryLocalizationQuotaStore{Items: map[string]*LocalizationQuota{}, Order: []string{}}
}

// CachedLocalizationQuotaStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationQuotaStore struct {
	Inner  LocalizationQuotaStore
	Cache  *cache.TTLCache[*LocalizationQuota]
	Hits   int
	Misses int
}

var _ LocalizationQuotaStore = (*CachedLocalizationQuotaStore)(nil)

func (c *CachedLocalizationQuotaStore) Find(code string) (*LocalizationQuota, bool) {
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

func (c *CachedLocalizationQuotaStore) Save(item *LocalizationQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationQuotaStore) List() []*LocalizationQuota {
	return c.Inner.List()
}

func NewCachedLocalizationQuotaStore(inner LocalizationQuotaStore, ttl int, clockValue clock.Clock) LocalizationQuotaStore {
	return &CachedLocalizationQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationQuotaQuery selects localization quotas. Empty fields match all.
type LocalizationQuotaQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (l *LocalizationQuotaQuery) Matches(item *LocalizationQuota) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Minimum < l.MinMinimum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationQuotaQuery) Apply(items []*LocalizationQuota) []*LocalizationQuota {
	matched := collections.Filter(items, func(candidate *LocalizationQuota) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationQuotas(store LocalizationQuotaStore, query *LocalizationQuotaQuery) []*LocalizationQuota {
	return query.Apply(store.List())
}

// LocalizationQuotaModifier is one step of the localization quota calculation.
type LocalizationQuotaModifier interface {
	Describe() string
	Adjust(item *LocalizationQuota, value float64) float64
}

type FlaggedLocalizationQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationQuotaModifier = (*FlaggedLocalizationQuotaAdjuster)(nil)

func (f *FlaggedLocalizationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationQuotaAdjuster) Adjust(item *LocalizationQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLocalizationQuotaAdjuster struct {
	Cap float64
}

var _ LocalizationQuotaModifier = (*CapLocalizationQuotaAdjuster)(nil)

func (c *CapLocalizationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLocalizationQuotaAdjuster) Adjust(item *LocalizationQuota, value float64) float64 {
	return min(value, c.Cap)
}

type PercentLocalizationQuotaAdjuster struct {
	Percent float64
}

var _ LocalizationQuotaModifier = (*PercentLocalizationQuotaAdjuster)(nil)

func (p *PercentLocalizationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationQuotaAdjuster) Adjust(item *LocalizationQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredLocalizationQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationQuotaModifier = (*TieredLocalizationQuotaAdjuster)(nil)

func (tlqa *TieredLocalizationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqa.Bounds))
}

func (tlqa *TieredLocalizationQuotaAdjuster) Adjust(item *LocalizationQuota, value float64) float64 {
	for index := range len(tlqa.Bounds) {
		if value <= tlqa.Bounds[index] && index < len(tlqa.Rates) {
			return value * tlqa.Rates[index]
		}
	}
	return value
}

type MinimumLocalizationQuotaAdjuster struct {
	Minimum float64
}

var _ LocalizationQuotaModifier = (*MinimumLocalizationQuotaAdjuster)(nil)

func (m *MinimumLocalizationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationQuotaAdjuster) Adjust(item *LocalizationQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LocalizationQuotaEngine runs the localization quota steps in order and keeps a trace of each.
type LocalizationQuotaEngine struct {
	Steps   []LocalizationQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationQuotaEngine) Price(item *LocalizationQuota) float64 {
	current := item.EffectiveExposure()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LocalizationQuotaEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationQuotaEngine) EvaluateAll(items []*LocalizationQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLocalizationQuotaEngine(flagsValue *flags.Registry) *LocalizationQuotaEngine {
	return &LocalizationQuotaEngine{
		Steps: []LocalizationQuotaModifier{
			&FlaggedLocalizationQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-quota-rolling",
				Percent: -6.5,
			},
			&CapLocalizationQuotaAdjuster{Cap: 10433.0},
			&PercentLocalizationQuotaAdjuster{Percent: 6.6},
			&TieredLocalizationQuotaAdjuster{
				Bounds: []float64{1287.0, 3727.0, 7156.0, 9564.0},
				Rates:  []float64{0.82, 1.09, 1.11, 0.91},
			},
			&MinimumLocalizationQuotaAdjuster{Minimum: 36.1},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 16230.1,
	}
}

// LocalizationQuotaView how screens and exports show a localization quota.
type LocalizationQuotaView struct {
	Code        string
	Name        string
	Label       string
	MinimumText string
	GraceDays   string
	Quantity    string
	StartsAt    string
	ListPrice   string
	StatusLabel string
}

func ToLocalizationQuotaView(item *LocalizationQuota) *LocalizationQuotaView {
	return &LocalizationQuotaView{
		Code:        item.Code,
		Name:        item.Name,
		Label:       item.Label,
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Quantity:    strconv.Itoa(item.Quantity),
		StartsAt:    strconv.Itoa(item.StartsAt),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationQuotaViews(items []*LocalizationQuota) []*LocalizationQuotaView {
	views := []*LocalizationQuotaView{}
	for _, item := range items {
		views = append(views, ToLocalizationQuotaView(item))
	}
	return views
}

func SumLocalizationQuotaView(view *LocalizationQuotaView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedMinimum + float64(parsedGraceDays) + float64(parsedQuantity), nil
}

// LocalizationQuotaReport totals of localization quotas by name.
type LocalizationQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationQuotaReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationQuotaReport(title string, items []*LocalizationQuota, clockValue clock.Clock) *LocalizationQuotaReport {
	groups := collections.GroupBy(items, func(entry *LocalizationQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LocalizationQuota) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &LocalizationQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeLocalizationQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// LocalizationQuotaBudgetFit counts how many amounts fit in a budget of 32154.0, in order.
func LocalizationQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32154.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
