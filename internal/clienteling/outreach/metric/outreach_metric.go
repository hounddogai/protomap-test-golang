// Package metric holds the outreach metric records of clienteling's outreach work, and the rules, stores, and
// calculations around them.
package metric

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

// OutreachMetricStatus where a outreach metric is in its life cycle.
type OutreachMetricStatus string

const (
	OutreachMetricStatusIdle     OutreachMetricStatus = "idle"
	OutreachMetricStatusWarming  OutreachMetricStatus = "warming"
	OutreachMetricStatusReady    OutreachMetricStatus = "ready"
	OutreachMetricStatusDraining OutreachMetricStatus = "draining"
	OutreachMetricStatusStopped  OutreachMetricStatus = "stopped"
)

// OutreachMetric is a outreach metric. Its code is unique within a tenant.
type OutreachMetric struct {
	Code        string
	Label       string
	ExternalRef string
	Aisle       string
	Quantity    int
	Country     string
	Reviewer    string
	Version     int
	StoreID     string
	Pinned      bool
	Source      string
	Status      OutreachMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachMetric) IsTerminal() bool {
	switch o.Status {
	case OutreachMetricStatusStopped:
		return true
	}
	return false
}

func (o *OutreachMetric) CanMoveTo(next OutreachMetricStatus) bool {
	switch o.Status {
	case OutreachMetricStatusIdle:
		return next == OutreachMetricStatusWarming || next == OutreachMetricStatusDraining
	case OutreachMetricStatusWarming:
		switch next {
		case OutreachMetricStatusDraining, OutreachMetricStatusStopped:
			return true
		}
		return false
	case OutreachMetricStatusReady:
		return next == OutreachMetricStatusDraining || next == OutreachMetricStatusStopped
	case OutreachMetricStatusDraining:
		return next == OutreachMetricStatusStopped
	}
	return false
}

func (o *OutreachMetric) MoveTo(next OutreachMetricStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach metric %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Version += 1
	return nil
}

func (o *OutreachMetric) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OutreachMetric) WeightedVolume() float64 {
	return math.Round(float64(o.Version)*float64(o.Quantity)*100) / 100
}

func (o *OutreachMetric) Copy() *OutreachMetric {
	return &OutreachMetric{
		Code:        o.Code,
		Label:       o.Label,
		ExternalRef: o.ExternalRef,
		Aisle:       o.Aisle,
		Quantity:    o.Quantity,
		Country:     o.Country,
		Reviewer:    o.Reviewer,
		Version:     o.Version,
		StoreID:     o.StoreID,
		Pinned:      o.Pinned,
		Source:      o.Source,
		Status:      o.Status,
	}
}

func (o *OutreachMetric) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOutreachMetric starts a outreach metric in status idle.
func NewOutreachMetric(code string, label string) *OutreachMetric {
	return &OutreachMetric{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Aisle:       "",
		Quantity:    0,
		Country:     "",
		Reviewer:    "",
		Version:     0,
		StoreID:     "",
		Pinned:      false,
		Source:      "",
		Status:      OutreachMetricStatusIdle,
	}
}

// OutreachMetricRule is a rule a outreach metric must pass. Check returns its problems, or none.
type OutreachMetricRule interface {
	Check(item *OutreachMetric) []string
}

type OutreachMetricExternalRefLengthRule struct {
	MaxLength int
}

var _ OutreachMetricRule = (*OutreachMetricExternalRefLengthRule)(nil)

func (o *OutreachMetricExternalRefLengthRule) Check(item *OutreachMetric) []string {
	size := len(item.ExternalRef)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachMetricRequiredLabelRule struct {
	Message string
}

var _ OutreachMetricRule = (*OutreachMetricRequiredLabelRule)(nil)

func (o *OutreachMetricRequiredLabelRule) Check(item *OutreachMetric) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachMetricQuantityRangeRule struct {
	Min int
	Max int
}

var _ OutreachMetricRule = (*OutreachMetricQuantityRangeRule)(nil)

func (o *OutreachMetricQuantityRangeRule) Check(item *OutreachMetric) []string {
	value := item.Quantity
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, o.Max))
	}
	return problems
}

// OutreachMetricValidator runs every rule of a outreach metric.
type OutreachMetricValidator struct {
	Rules []OutreachMetricRule
}

func (o *OutreachMetricValidator) Validate(item *OutreachMetric) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachMetricValidator) RequireValid(item *OutreachMetric) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachMetricValidator) ValidateAll(items []*OutreachMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachMetricValidator() *OutreachMetricValidator {
	return &OutreachMetricValidator{
		Rules: []OutreachMetricRule{
			&OutreachMetricExternalRefLengthRule{MaxLength: 64},
			&OutreachMetricRequiredLabelRule{Message: "outreach metric needs a value"},
			&OutreachMetricQuantityRangeRule{Min: 32, Max: 120},
		},
	}
}

// OutreachMetricStore keeps outreach metrics by code.
type OutreachMetricStore interface {
	Find(code string) (*OutreachMetric, bool)
	Save(item *OutreachMetric)
	Remove(code string) bool
	List() []*OutreachMetric
}

// MemoryOutreachMetricStore keeps records in memory, in the order they were first saved.
type MemoryOutreachMetricStore struct {
	Items map[string]*OutreachMetric
	Order []string
}

var _ OutreachMetricStore = (*MemoryOutreachMetricStore)(nil)

func (m *MemoryOutreachMetricStore) Find(code string) (*OutreachMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachMetricStore) Save(item *OutreachMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachMetricStore) Remove(code string) bool {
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

func (m *MemoryOutreachMetricStore) List() []*OutreachMetric {
	out := []*OutreachMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachMetricStore() OutreachMetricStore {
	return &MemoryOutreachMetricStore{Items: map[string]*OutreachMetric{}, Order: []string{}}
}

// CachedOutreachMetricStore serves reads from a short-lived cache in front of another store.
type CachedOutreachMetricStore struct {
	Inner  OutreachMetricStore
	Cache  *cache.TTLCache[*OutreachMetric]
	Hits   int
	Misses int
}

var _ OutreachMetricStore = (*CachedOutreachMetricStore)(nil)

func (c *CachedOutreachMetricStore) Find(code string) (*OutreachMetric, bool) {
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

func (c *CachedOutreachMetricStore) Save(item *OutreachMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachMetricStore) List() []*OutreachMetric {
	return c.Inner.List()
}

func NewCachedOutreachMetricStore(inner OutreachMetricStore, ttl int, clockValue clock.Clock) OutreachMetricStore {
	return &CachedOutreachMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachMetric](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachMetricQuery selects outreach metrics. Empty fields match all.
type OutreachMetricQuery struct {
	Country     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (o *OutreachMetricQuery) Matches(item *OutreachMetric) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.Quantity < o.MinQuantity {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachMetricQuery) Apply(items []*OutreachMetric) []*OutreachMetric {
	matched := collections.Filter(items, func(candidate *OutreachMetric) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachMetrics(store OutreachMetricStore, query *OutreachMetricQuery) []*OutreachMetric {
	return query.Apply(store.List())
}

// OutreachMetricView how screens and exports show a outreach metric.
type OutreachMetricView struct {
	CodeText    string
	LabelText   string
	ExternalRef string
	AisleText   string
	Quantity    string
	Country     string
	Reviewer    string
	Version     string
	StoreID     string
	Pinned      string
	Source      string
	StatusLabel string
}

func ToOutreachMetricView(item *OutreachMetric) *OutreachMetricView {
	return &OutreachMetricView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		ExternalRef: text.Truncate(item.ExternalRef, 40),
		AisleText:   item.Aisle,
		Quantity:    strconv.Itoa(item.Quantity),
		Country:     item.Country,
		Reviewer:    item.Reviewer,
		Version:     strconv.Itoa(item.Version),
		StoreID:     item.StoreID,
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Source:      item.Source,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachMetricViews(items []*OutreachMetric) []*OutreachMetricView {
	views := []*OutreachMetricView{}
	for _, item := range items {
		views = append(views, ToOutreachMetricView(item))
	}
	return views
}

func SumOutreachMetricView(view *OutreachMetricView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedVersion), nil
}

// OutreachMetricReport totals of outreach metrics by country.
type OutreachMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachMetricReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachMetricReport(title string, items []*OutreachMetric, clockValue clock.Clock) *OutreachMetricReport {
	groups := collections.GroupBy(items, func(entry *OutreachMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachMetric) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeOutreachMetricCode puts a outreach metric code in its canonical OM- form.
func NormalizeOutreachMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OM-") {
		return clean
	}
	return fmt.Sprintf("OM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// OutreachMetricBudgetFit counts how many amounts fit in a budget of 11227.0, in order.
func OutreachMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11227.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OutreachMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ClassifyOutreachMetric names the band a outreach metric score falls in.
func ClassifyOutreachMetric(score float64) string {
	if score < 7.4 {
		return "ok"
	}
	if score < 24.5 {
		return "medium"
	}
	if score < 79.4 {
		return "critical"
	}
	if score < 95.7 {
		return "elevated"
	}
	return "watch"
}
