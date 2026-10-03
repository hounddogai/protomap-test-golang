package claim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultLocalizationMappingStatus where a default localization mapping is in its life cycle.
type DefaultLocalizationMappingStatus string

const (
	DefaultLocalizationMappingStatusIdle     DefaultLocalizationMappingStatus = "idle"
	DefaultLocalizationMappingStatusWarming  DefaultLocalizationMappingStatus = "warming"
	DefaultLocalizationMappingStatusReady    DefaultLocalizationMappingStatus = "ready"
	DefaultLocalizationMappingStatusDraining DefaultLocalizationMappingStatus = "draining"
	DefaultLocalizationMappingStatusStopped  DefaultLocalizationMappingStatus = "stopped"
)

// DefaultLocalizationMapping is a default localization mapping as the localization team keeps it.
type DefaultLocalizationMapping struct {
	Code         string
	Name         string
	PromoCode    string
	ContactEmail string
	Description  string
	Visible      bool
	Country      string
	MarginRate   float64
	Quantity     int
	BatchSize    int
	Limit        int
	Status       DefaultLocalizationMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultLocalizationMapping) IsTerminal() bool {
	switch d.Status {
	case DefaultLocalizationMappingStatusStopped:
		return true
	}
	return false
}

func (d *DefaultLocalizationMapping) CanMoveTo(next DefaultLocalizationMappingStatus) bool {
	switch d.Status {
	case DefaultLocalizationMappingStatusIdle:
		return next == DefaultLocalizationMappingStatusWarming || next == DefaultLocalizationMappingStatusReady
	case DefaultLocalizationMappingStatusWarming:
		return next == DefaultLocalizationMappingStatusReady || next == DefaultLocalizationMappingStatusStopped
	case DefaultLocalizationMappingStatusReady:
		switch next {
		case DefaultLocalizationMappingStatusDraining:
			return true
		}
		return false
	case DefaultLocalizationMappingStatusDraining:
		switch next {
		case DefaultLocalizationMappingStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultLocalizationMapping) MoveTo(next DefaultLocalizationMappingStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default localization mapping %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultLocalizationMapping) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DefaultLocalizationMapping) ProjectedTotal() float64 {
	return math.Round((float64(d.Quantity)-float64(d.BatchSize))*100) / 100
}

func (d *DefaultLocalizationMapping) Copy() *DefaultLocalizationMapping {
	return &DefaultLocalizationMapping{
		Code:         d.Code,
		Name:         d.Name,
		PromoCode:    d.PromoCode,
		ContactEmail: d.ContactEmail,
		Description:  d.Description,
		Visible:      d.Visible,
		Country:      d.Country,
		MarginRate:   d.MarginRate,
		Quantity:     d.Quantity,
		BatchSize:    d.BatchSize,
		Limit:        d.Limit,
		Status:       d.Status,
	}
}

func (d *DefaultLocalizationMapping) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDefaultLocalizationMapping starts a default localization mapping in status idle.
func NewDefaultLocalizationMapping(code string, name string) *DefaultLocalizationMapping {
	return &DefaultLocalizationMapping{
		Code:         code,
		Name:         name,
		PromoCode:    "",
		ContactEmail: "",
		Description:  "",
		Visible:      false,
		Country:      "",
		MarginRate:   0.0,
		Quantity:     0,
		BatchSize:    0,
		Limit:        0,
		Status:       DefaultLocalizationMappingStatusIdle,
	}
}

// DefaultLocalizationMappingRule is a rule a default localization mapping must pass. Check returns its
// problems, or none.
type DefaultLocalizationMappingRule interface {
	Check(item *DefaultLocalizationMapping) []string
}

type DefaultLocalizationMappingNameLengthRule struct {
	MaxLength int
}

var _ DefaultLocalizationMappingRule = (*DefaultLocalizationMappingNameLengthRule)(nil)

func (d *DefaultLocalizationMappingNameLengthRule) Check(item *DefaultLocalizationMapping) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultLocalizationMappingRequiredCodeRule struct {
	Message string
}

var _ DefaultLocalizationMappingRule = (*DefaultLocalizationMappingRequiredCodeRule)(nil)

func (d *DefaultLocalizationMappingRequiredCodeRule) Check(item *DefaultLocalizationMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultLocalizationMappingBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultLocalizationMappingRule = (*DefaultLocalizationMappingBatchSizeRangeRule)(nil)

func (d *DefaultLocalizationMappingBatchSizeRangeRule) Check(item *DefaultLocalizationMapping) []string {
	value := item.BatchSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultLocalizationMappingCodePrefixRule struct {
	Prefix string
}

var _ DefaultLocalizationMappingRule = (*DefaultLocalizationMappingCodePrefixRule)(nil)

func (d *DefaultLocalizationMappingCodePrefixRule) Check(item *DefaultLocalizationMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultLocalizationMappingValidator runs every rule of a default localization mapping.
type DefaultLocalizationMappingValidator struct {
	Rules []DefaultLocalizationMappingRule
}

func (d *DefaultLocalizationMappingValidator) Validate(item *DefaultLocalizationMapping) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultLocalizationMappingValidator) RequireValid(item *DefaultLocalizationMapping) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultLocalizationMappingValidator) ValidateAll(items []*DefaultLocalizationMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultLocalizationMappingValidator() *DefaultLocalizationMappingValidator {
	return &DefaultLocalizationMappingValidator{
		Rules: []DefaultLocalizationMappingRule{
			&DefaultLocalizationMappingNameLengthRule{MaxLength: 32},
			&DefaultLocalizationMappingRequiredCodeRule{
				Message: "default localization mapping needs this field",
			},
			&DefaultLocalizationMappingBatchSizeRangeRule{Min: 255, Max: 1000},
			&DefaultLocalizationMappingCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// DefaultLocalizationMappingStore keeps default localization mappings by code.
type DefaultLocalizationMappingStore interface {
	Find(code string) (*DefaultLocalizationMapping, bool)
	Save(item *DefaultLocalizationMapping)
	Remove(code string) bool
	List() []*DefaultLocalizationMapping
}

// MemoryDefaultLocalizationMappingStore keeps records in memory, in the order they were first saved.
type MemoryDefaultLocalizationMappingStore struct {
	Items map[string]*DefaultLocalizationMapping
	Order []string
}

var _ DefaultLocalizationMappingStore = (*MemoryDefaultLocalizationMappingStore)(nil)

func (m *MemoryDefaultLocalizationMappingStore) Find(code string) (*DefaultLocalizationMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultLocalizationMappingStore) Save(item *DefaultLocalizationMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultLocalizationMappingStore) Remove(code string) bool {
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

func (m *MemoryDefaultLocalizationMappingStore) List() []*DefaultLocalizationMapping {
	out := []*DefaultLocalizationMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultLocalizationMappingStore() DefaultLocalizationMappingStore {
	return &MemoryDefaultLocalizationMappingStore{
		Items: map[string]*DefaultLocalizationMapping{},
		Order: []string{},
	}
}

// CachedDefaultLocalizationMappingStore serves reads from a short-lived cache in front of another store.
type CachedDefaultLocalizationMappingStore struct {
	Inner  DefaultLocalizationMappingStore
	Cache  *cache.TTLCache[*DefaultLocalizationMapping]
	Hits   int
	Misses int
}

var _ DefaultLocalizationMappingStore = (*CachedDefaultLocalizationMappingStore)(nil)

func (c *CachedDefaultLocalizationMappingStore) Find(code string) (*DefaultLocalizationMapping, bool) {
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

func (c *CachedDefaultLocalizationMappingStore) Save(item *DefaultLocalizationMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultLocalizationMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultLocalizationMappingStore) List() []*DefaultLocalizationMapping {
	return c.Inner.List()
}

func NewCachedDefaultLocalizationMappingStore(inner DefaultLocalizationMappingStore, ttl int, clockValue clock.Clock) DefaultLocalizationMappingStore {
	return &CachedDefaultLocalizationMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultLocalizationMapping](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultLocalizationMappingQuery selects default localization mappings. Empty fields match all.
type DefaultLocalizationMappingQuery struct {
	Country  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (d *DefaultLocalizationMappingQuery) Matches(item *DefaultLocalizationMapping) bool {
	if d.Country != "" && text.Normalize(item.Country) != text.Normalize(d.Country) {
		return false
	}
	if item.Limit < d.MinLimit {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultLocalizationMappingQuery) Apply(items []*DefaultLocalizationMapping) []*DefaultLocalizationMapping {
	matched := collections.Filter(items, func(candidate *DefaultLocalizationMapping) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultLocalizationMappings(store DefaultLocalizationMappingStore, query *DefaultLocalizationMappingQuery) []*DefaultLocalizationMapping {
	return query.Apply(store.List())
}

// DefaultLocalizationMappingStep is one step of the default localization mapping calculation.
type DefaultLocalizationMappingStep interface {
	Describe() string
	Adjust(item *DefaultLocalizationMapping, value float64) float64
}

type MinimumDefaultLocalizationMappingAdjuster struct {
	Minimum float64
}

var _ DefaultLocalizationMappingStep = (*MinimumDefaultLocalizationMappingAdjuster)(nil)

func (m *MinimumDefaultLocalizationMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultLocalizationMappingAdjuster) Adjust(item *DefaultLocalizationMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapDefaultLocalizationMappingAdjuster struct {
	Cap float64
}

var _ DefaultLocalizationMappingStep = (*CapDefaultLocalizationMappingAdjuster)(nil)

func (c *CapDefaultLocalizationMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultLocalizationMappingAdjuster) Adjust(item *DefaultLocalizationMapping, value float64) float64 {
	return min(value, c.Cap)
}

type PercentDefaultLocalizationMappingAdjuster struct {
	Percent float64
}

var _ DefaultLocalizationMappingStep = (*PercentDefaultLocalizationMappingAdjuster)(nil)

func (p *PercentDefaultLocalizationMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultLocalizationMappingAdjuster) Adjust(item *DefaultLocalizationMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DefaultLocalizationMappingEngine runs the default localization mapping steps in order and keeps a trace of
// each.
type DefaultLocalizationMappingEngine struct {
	Steps   []DefaultLocalizationMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultLocalizationMappingEngine) Price(item *DefaultLocalizationMapping) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultLocalizationMappingEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultLocalizationMappingEngine) EvaluateAll(items []*DefaultLocalizationMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultLocalizationMappingEngine() *DefaultLocalizationMappingEngine {
	return &DefaultLocalizationMappingEngine{
		Steps: []DefaultLocalizationMappingStep{
			&MinimumDefaultLocalizationMappingAdjuster{Minimum: 8.1},
			&CapDefaultLocalizationMappingAdjuster{Cap: 17591.0},
			&PercentDefaultLocalizationMappingAdjuster{Percent: -16.8},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 37985.7,
	}
}

// DefaultLocalizationMappingReport totals of default localization mappings by country.
type DefaultLocalizationMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultLocalizationMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultLocalizationMappingReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"country", "count", "total", "share"})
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

func BuildDefaultLocalizationMappingReport(title string, items []*DefaultLocalizationMapping, clockValue clock.Clock) *DefaultLocalizationMappingReport {
	groups := collections.GroupBy(items, func(entry *DefaultLocalizationMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultLocalizationMapping) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultLocalizationMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func DefaultLocalizationMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func DefaultLocalizationMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeDefaultLocalizationMappingCode puts a default localization mapping code in its canonical DLM-
// form.
func NormalizeDefaultLocalizationMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DLM-") {
		return clean
	}
	return fmt.Sprintf("DLM-%v", strings.ReplaceAll(clean, " ", "-"))
}
