package summary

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

// DefaultEndlessAisleMappingStatus where a default endless aisle mapping is in its life cycle.
type DefaultEndlessAisleMappingStatus string

const (
	DefaultEndlessAisleMappingStatusRequested DefaultEndlessAisleMappingStatus = "requested"
	DefaultEndlessAisleMappingStatusGranted   DefaultEndlessAisleMappingStatus = "granted"
	DefaultEndlessAisleMappingStatusRevoked   DefaultEndlessAisleMappingStatus = "revoked"
	DefaultEndlessAisleMappingStatusExpired   DefaultEndlessAisleMappingStatus = "expired"
)

// DefaultEndlessAisleMapping is the record of a default endless aisle mapping and its current status.
type DefaultEndlessAisleMapping struct {
	Code         string
	Name         string
	Maximum      float64
	LeadTimeDays int
	ExternalRef  string
	Title        string
	Amount       float64
	Aisle        string
	Locale       string
	Status       DefaultEndlessAisleMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultEndlessAisleMapping) IsTerminal() bool {
	switch d.Status {
	case DefaultEndlessAisleMappingStatusExpired:
		return true
	}
	return false
}

func (d *DefaultEndlessAisleMapping) CanMoveTo(next DefaultEndlessAisleMappingStatus) bool {
	switch d.Status {
	case DefaultEndlessAisleMappingStatusRequested:
		return next == DefaultEndlessAisleMappingStatusGranted || next == DefaultEndlessAisleMappingStatusRevoked
	case DefaultEndlessAisleMappingStatusGranted:
		return next == DefaultEndlessAisleMappingStatusRevoked || next == DefaultEndlessAisleMappingStatusExpired
	case DefaultEndlessAisleMappingStatusRevoked:
		return next == DefaultEndlessAisleMappingStatusExpired
	}
	return false
}

func (d *DefaultEndlessAisleMapping) MoveTo(next DefaultEndlessAisleMappingStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default endless aisle mapping %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultEndlessAisleMapping) Label() string {
	return fmt.Sprintf("%v %v", "default endless aisle mapping", d.Code)
}

func (d *DefaultEndlessAisleMapping) NetTotal() float64 {
	return math.Round(d.Amount*float64(d.LeadTimeDays)*100) / 100
}

func (d *DefaultEndlessAisleMapping) Copy() *DefaultEndlessAisleMapping {
	return &DefaultEndlessAisleMapping{
		Code:         d.Code,
		Name:         d.Name,
		Maximum:      d.Maximum,
		LeadTimeDays: d.LeadTimeDays,
		ExternalRef:  d.ExternalRef,
		Title:        d.Title,
		Amount:       d.Amount,
		Aisle:        d.Aisle,
		Locale:       d.Locale,
		Status:       d.Status,
	}
}

func (d *DefaultEndlessAisleMapping) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDefaultEndlessAisleMapping starts a default endless aisle mapping in status requested.
func NewDefaultEndlessAisleMapping(code string, name string) *DefaultEndlessAisleMapping {
	return &DefaultEndlessAisleMapping{
		Code:         code,
		Name:         name,
		Maximum:      0.0,
		LeadTimeDays: 0,
		ExternalRef:  "",
		Title:        "",
		Amount:       0.0,
		Aisle:        "",
		Locale:       "",
		Status:       DefaultEndlessAisleMappingStatusRequested,
	}
}

// DefaultEndlessAisleMappingRule is a rule a default endless aisle mapping must pass. Check returns its
// problems, or none.
type DefaultEndlessAisleMappingRule interface {
	Check(item *DefaultEndlessAisleMapping) []string
}

type DefaultEndlessAisleMappingCodePrefixRule struct {
	Prefix string
}

var _ DefaultEndlessAisleMappingRule = (*DefaultEndlessAisleMappingCodePrefixRule)(nil)

func (d *DefaultEndlessAisleMappingCodePrefixRule) Check(item *DefaultEndlessAisleMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultEndlessAisleMappingRequiredNameRule struct {
	Message string
}

var _ DefaultEndlessAisleMappingRule = (*DefaultEndlessAisleMappingRequiredNameRule)(nil)

func (d *DefaultEndlessAisleMappingRequiredNameRule) Check(item *DefaultEndlessAisleMapping) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultEndlessAisleMappingAmountRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultEndlessAisleMappingRule = (*DefaultEndlessAisleMappingAmountRangeRule)(nil)

func (d *DefaultEndlessAisleMappingAmountRangeRule) Check(item *DefaultEndlessAisleMapping) []string {
	value := item.Amount
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultEndlessAisleMappingAllowedTitleRule struct {
	Allowed []string
}

var _ DefaultEndlessAisleMappingRule = (*DefaultEndlessAisleMappingAllowedTitleRule)(nil)

func (d *DefaultEndlessAisleMappingAllowedTitleRule) Check(item *DefaultEndlessAisleMapping) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

// DefaultEndlessAisleMappingValidator runs every rule of a default endless aisle mapping.
type DefaultEndlessAisleMappingValidator struct {
	Rules []DefaultEndlessAisleMappingRule
}

func (d *DefaultEndlessAisleMappingValidator) Validate(item *DefaultEndlessAisleMapping) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultEndlessAisleMappingValidator) RequireValid(item *DefaultEndlessAisleMapping) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultEndlessAisleMappingValidator) ValidateAll(items []*DefaultEndlessAisleMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultEndlessAisleMappingValidator() *DefaultEndlessAisleMappingValidator {
	return &DefaultEndlessAisleMappingValidator{
		Rules: []DefaultEndlessAisleMappingRule{
			&DefaultEndlessAisleMappingCodePrefixRule{Prefix: "ACM"},
			&DefaultEndlessAisleMappingRequiredNameRule{
				Message: "default endless aisle mapping needs this field",
			},
			&DefaultEndlessAisleMappingAmountRangeRule{Min: 0.5, Max: 1958.6},
			&DefaultEndlessAisleMappingAllowedTitleRule{Allowed: []string{}},
		},
	}
}

// DefaultEndlessAisleMappingStore keeps default endless aisle mappings by code.
type DefaultEndlessAisleMappingStore interface {
	Find(code string) (*DefaultEndlessAisleMapping, bool)
	Save(item *DefaultEndlessAisleMapping)
	Remove(code string) bool
	List() []*DefaultEndlessAisleMapping
}

// MemoryDefaultEndlessAisleMappingStore keeps records in memory, in the order they were first saved.
type MemoryDefaultEndlessAisleMappingStore struct {
	Items map[string]*DefaultEndlessAisleMapping
	Order []string
}

var _ DefaultEndlessAisleMappingStore = (*MemoryDefaultEndlessAisleMappingStore)(nil)

func (m *MemoryDefaultEndlessAisleMappingStore) Find(code string) (*DefaultEndlessAisleMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultEndlessAisleMappingStore) Save(item *DefaultEndlessAisleMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultEndlessAisleMappingStore) Remove(code string) bool {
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

func (m *MemoryDefaultEndlessAisleMappingStore) List() []*DefaultEndlessAisleMapping {
	out := []*DefaultEndlessAisleMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultEndlessAisleMappingStore() DefaultEndlessAisleMappingStore {
	return &MemoryDefaultEndlessAisleMappingStore{
		Items: map[string]*DefaultEndlessAisleMapping{},
		Order: []string{},
	}
}

// CachedDefaultEndlessAisleMappingStore serves reads from a short-lived cache in front of another store.
type CachedDefaultEndlessAisleMappingStore struct {
	Inner  DefaultEndlessAisleMappingStore
	Cache  *cache.TTLCache[*DefaultEndlessAisleMapping]
	Hits   int
	Misses int
}

var _ DefaultEndlessAisleMappingStore = (*CachedDefaultEndlessAisleMappingStore)(nil)

func (c *CachedDefaultEndlessAisleMappingStore) Find(code string) (*DefaultEndlessAisleMapping, bool) {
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

func (c *CachedDefaultEndlessAisleMappingStore) Save(item *DefaultEndlessAisleMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultEndlessAisleMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultEndlessAisleMappingStore) List() []*DefaultEndlessAisleMapping {
	return c.Inner.List()
}

func NewCachedDefaultEndlessAisleMappingStore(inner DefaultEndlessAisleMappingStore, ttl int, clockValue clock.Clock) DefaultEndlessAisleMappingStore {
	return &CachedDefaultEndlessAisleMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultEndlessAisleMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultEndlessAisleMappingQuery selects default endless aisle mappings. Empty fields match all.
type DefaultEndlessAisleMappingQuery struct {
	Locale          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DefaultEndlessAisleMappingQuery) Matches(item *DefaultEndlessAisleMapping) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultEndlessAisleMappingQuery) Apply(items []*DefaultEndlessAisleMapping) []*DefaultEndlessAisleMapping {
	matched := collections.Filter(items, func(candidate *DefaultEndlessAisleMapping) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultEndlessAisleMappings(store DefaultEndlessAisleMappingStore, query *DefaultEndlessAisleMappingQuery) []*DefaultEndlessAisleMapping {
	return query.Apply(store.List())
}

// DefaultEndlessAisleMappingFactor is one step of the default endless aisle mapping calculation.
type DefaultEndlessAisleMappingFactor interface {
	Describe() string
	Adjust(item *DefaultEndlessAisleMapping, value float64) float64
}

type MinimumDefaultEndlessAisleMappingAdjuster struct {
	Minimum float64
}

var _ DefaultEndlessAisleMappingFactor = (*MinimumDefaultEndlessAisleMappingAdjuster)(nil)

func (m *MinimumDefaultEndlessAisleMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultEndlessAisleMappingAdjuster) Adjust(item *DefaultEndlessAisleMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapDefaultEndlessAisleMappingAdjuster struct {
	Cap float64
}

var _ DefaultEndlessAisleMappingFactor = (*CapDefaultEndlessAisleMappingAdjuster)(nil)

func (c *CapDefaultEndlessAisleMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultEndlessAisleMappingAdjuster) Adjust(item *DefaultEndlessAisleMapping, value float64) float64 {
	return min(value, c.Cap)
}

type DefaultEndlessAisleMappingLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ DefaultEndlessAisleMappingFactor = (*DefaultEndlessAisleMappingLeadTimeDaysOffsetAdjuster)(nil)

func (d *DefaultEndlessAisleMappingLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", d.Weight)
}

func (d *DefaultEndlessAisleMappingLeadTimeDaysOffsetAdjuster) Adjust(item *DefaultEndlessAisleMapping, value float64) float64 {
	return value + float64(item.LeadTimeDays)*d.Weight
}

// DefaultEndlessAisleMappingEngine runs the default endless aisle mapping steps in order and keeps a trace of
// each.
type DefaultEndlessAisleMappingEngine struct {
	Steps   []DefaultEndlessAisleMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultEndlessAisleMappingEngine) Evaluate(item *DefaultEndlessAisleMapping) float64 {
	current := item.NetTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultEndlessAisleMappingEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultEndlessAisleMappingEngine) EvaluateAll(items []*DefaultEndlessAisleMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultEndlessAisleMappingEngine() *DefaultEndlessAisleMappingEngine {
	return &DefaultEndlessAisleMappingEngine{
		Steps: []DefaultEndlessAisleMappingFactor{
			&MinimumDefaultEndlessAisleMappingAdjuster{Minimum: 3.4},
			&CapDefaultEndlessAisleMappingAdjuster{Cap: 45019.0},
			&DefaultEndlessAisleMappingLeadTimeDaysOffsetAdjuster{Weight: 1.23},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 28637.0,
	}
}

// DefaultEndlessAisleMappingView how screens and exports show a default endless aisle mapping.
type DefaultEndlessAisleMappingView struct {
	Code         string
	Name         string
	Maximum      string
	LeadTimeDays string
	ExternalRef  string
	Title        string
	AmountText   string
	Aisle        string
	Locale       string
	StatusLabel  string
}

func ToDefaultEndlessAisleMappingView(item *DefaultEndlessAisleMapping) *DefaultEndlessAisleMappingView {
	return &DefaultEndlessAisleMappingView{
		Code:         item.Code,
		Name:         item.Name,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		ExternalRef:  item.ExternalRef,
		Title:        item.Title,
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Aisle:        item.Aisle,
		Locale:       text.Truncate(item.Locale, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultEndlessAisleMappingViews(items []*DefaultEndlessAisleMapping) []*DefaultEndlessAisleMappingView {
	views := []*DefaultEndlessAisleMappingView{}
	for _, item := range items {
		views = append(views, ToDefaultEndlessAisleMappingView(item))
	}
	return views
}

func SumDefaultEndlessAisleMappingView(view *DefaultEndlessAisleMappingView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedMaximum + float64(parsedLeadTimeDays) + parsedAmount, nil
}

// DefaultEndlessAisleMappingReport totals of default endless aisle mappings by locale.
type DefaultEndlessAisleMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultEndlessAisleMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultEndlessAisleMappingReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"locale", "count", "total", "share"})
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

func BuildDefaultEndlessAisleMappingReport(title string, items []*DefaultEndlessAisleMapping, clockValue clock.Clock) *DefaultEndlessAisleMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &DefaultEndlessAisleMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultEndlessAisleMapping names the band a default endless aisle mapping score falls in.
func ClassifyDefaultEndlessAisleMapping(score float64) string {
	if score < 8.9 {
		return "critical"
	}
	if score < 35.2 {
		return "medium"
	}
	if score < 57.2 {
		return "high"
	}
	if score < 62.2 {
		return "ok"
	}
	return "watch"
}

func DefaultEndlessAisleMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// DefaultEndlessAisleMappingBudgetFit counts how many amounts fit in a budget of 53712.0, in order.
func DefaultEndlessAisleMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 53712.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
