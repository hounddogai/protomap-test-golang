package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingQuotaStatus where a delisting quota is in its life cycle.
type DelistingQuotaStatus string

const (
	DelistingQuotaStatusPlanned    DelistingQuotaStatus = "planned"
	DelistingQuotaStatusScheduled  DelistingQuotaStatus = "scheduled"
	DelistingQuotaStatusInProgress DelistingQuotaStatus = "in_progress"
	DelistingQuotaStatusCompleted  DelistingQuotaStatus = "completed"
	DelistingQuotaStatusCancelled  DelistingQuotaStatus = "cancelled"
)

// DelistingQuota is one delisting quota, with what the planners need to act on it.
type DelistingQuota struct {
	Code      string
	Title     string
	Segment   string
	Weight    float64
	Revision  int
	Priority  int
	ListPrice float64
	Sequence  int
	Cost      float64
	Status    DelistingQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingQuota) IsTerminal() bool {
	switch d.Status {
	case DelistingQuotaStatusCancelled:
		return true
	}
	return false
}

func (d *DelistingQuota) CanMoveTo(next DelistingQuotaStatus) bool {
	switch d.Status {
	case DelistingQuotaStatusPlanned:
		return next == DelistingQuotaStatusInProgress || next == DelistingQuotaStatusCompleted
	case DelistingQuotaStatusScheduled:
		return next == DelistingQuotaStatusInProgress || next == DelistingQuotaStatusCancelled
	case DelistingQuotaStatusInProgress:
		switch next {
		case DelistingQuotaStatusCompleted, DelistingQuotaStatusCancelled:
			return true
		}
		return false
	case DelistingQuotaStatusCompleted:
		return next == DelistingQuotaStatusCancelled
	}
	return false
}

func (d *DelistingQuota) MoveTo(next DelistingQuotaStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting quota %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DelistingQuota) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DelistingQuota) ProjectedTotal() float64 {
	return math.Round((d.Cost+d.ListPrice)*100) / 100
}

func (d *DelistingQuota) Copy() *DelistingQuota {
	return &DelistingQuota{
		Code:      d.Code,
		Title:     d.Title,
		Segment:   d.Segment,
		Weight:    d.Weight,
		Revision:  d.Revision,
		Priority:  d.Priority,
		ListPrice: d.ListPrice,
		Sequence:  d.Sequence,
		Cost:      d.Cost,
		Status:    d.Status,
	}
}

func (d *DelistingQuota) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDelistingQuota starts a delisting quota in status planned.
func NewDelistingQuota(code string, title string) *DelistingQuota {
	return &DelistingQuota{
		Code:      code,
		Title:     title,
		Segment:   "",
		Weight:    0.0,
		Revision:  0,
		Priority:  0,
		ListPrice: 0.0,
		Sequence:  0,
		Cost:      0.0,
		Status:    DelistingQuotaStatusPlanned,
	}
}

// DelistingQuotaRule is a rule a delisting quota must pass. Check returns its problems, or none.
type DelistingQuotaRule interface {
	Check(item *DelistingQuota) []string
}

type DelistingQuotaRequiredSegmentRule struct {
	Message string
}

var _ DelistingQuotaRule = (*DelistingQuotaRequiredSegmentRule)(nil)

func (d *DelistingQuotaRequiredSegmentRule) Check(item *DelistingQuota) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingQuotaAllowedTitleRule struct {
	Allowed []string
}

var _ DelistingQuotaRule = (*DelistingQuotaAllowedTitleRule)(nil)

func (d *DelistingQuotaAllowedTitleRule) Check(item *DelistingQuota) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is above maximum", item.Title)}
	}
	return []string{}
}

type DelistingQuotaRequiredCodeRule struct {
	Message string
}

var _ DelistingQuotaRule = (*DelistingQuotaRequiredCodeRule)(nil)

func (d *DelistingQuotaRequiredCodeRule) Check(item *DelistingQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingQuotaCodeLengthRule struct {
	MaxLength int
}

var _ DelistingQuotaRule = (*DelistingQuotaCodeLengthRule)(nil)

func (d *DelistingQuotaCodeLengthRule) Check(item *DelistingQuota) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingQuotaSegmentLengthRule struct {
	MaxLength int
}

var _ DelistingQuotaRule = (*DelistingQuotaSegmentLengthRule)(nil)

func (d *DelistingQuotaSegmentLengthRule) Check(item *DelistingQuota) []string {
	size := len(item.Segment)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingQuotaValidator runs every rule of a delisting quota.
type DelistingQuotaValidator struct {
	Rules []DelistingQuotaRule
}

func (d *DelistingQuotaValidator) Validate(item *DelistingQuota) []string {
	problems := []string{}
	for _, ruleValue := range d.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (d *DelistingQuotaValidator) RequireValid(item *DelistingQuota) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingQuotaValidator) ValidateAll(items []*DelistingQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingQuotaValidator() *DelistingQuotaValidator {
	return &DelistingQuotaValidator{
		Rules: []DelistingQuotaRule{
			&DelistingQuotaRequiredSegmentRule{Message: "delisting quota needs an entry"},
			&DelistingQuotaAllowedTitleRule{Allowed: []string{"tiered", "global", "weighted"}},
			&DelistingQuotaRequiredCodeRule{Message: "delisting quota needs an entry"},
			&DelistingQuotaCodeLengthRule{MaxLength: 64},
			&DelistingQuotaSegmentLengthRule{MaxLength: 120},
		},
	}
}

// DelistingQuotaStore keeps delisting quotas by code.
type DelistingQuotaStore interface {
	Find(code string) (*DelistingQuota, bool)
	Save(item *DelistingQuota)
	Remove(code string) bool
	List() []*DelistingQuota
}

// MemoryDelistingQuotaStore keeps records in memory, in the order they were first saved.
type MemoryDelistingQuotaStore struct {
	Items map[string]*DelistingQuota
	Order []string
}

var _ DelistingQuotaStore = (*MemoryDelistingQuotaStore)(nil)

func (m *MemoryDelistingQuotaStore) Find(code string) (*DelistingQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingQuotaStore) Save(item *DelistingQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingQuotaStore) Remove(code string) bool {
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

func (m *MemoryDelistingQuotaStore) List() []*DelistingQuota {
	out := []*DelistingQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingQuotaStore() DelistingQuotaStore {
	return &MemoryDelistingQuotaStore{Items: map[string]*DelistingQuota{}, Order: []string{}}
}

// CachedDelistingQuotaStore serves reads from a short-lived cache in front of another store.
type CachedDelistingQuotaStore struct {
	Inner  DelistingQuotaStore
	Cache  *cache.TTLCache[*DelistingQuota]
	Hits   int
	Misses int
}

var _ DelistingQuotaStore = (*CachedDelistingQuotaStore)(nil)

func (c *CachedDelistingQuotaStore) Find(code string) (*DelistingQuota, bool) {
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

func (c *CachedDelistingQuotaStore) Save(item *DelistingQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingQuotaStore) List() []*DelistingQuota {
	return c.Inner.List()
}

func NewCachedDelistingQuotaStore(inner DelistingQuotaStore, ttl int, clockValue clock.Clock) DelistingQuotaStore {
	return &CachedDelistingQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingQuotaQuery selects delisting quotas. Empty fields match all.
type DelistingQuotaQuery struct {
	Segment  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (d *DelistingQuotaQuery) Matches(item *DelistingQuota) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Cost < d.MinCost {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingQuotaQuery) Apply(items []*DelistingQuota) []*DelistingQuota {
	matched := collections.Filter(items, func(candidate *DelistingQuota) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingQuotas(store DelistingQuotaStore, query *DelistingQuotaQuery) []*DelistingQuota {
	return query.Apply(store.List())
}

// DelistingQuotaStep is one step of the delisting quota calculation.
type DelistingQuotaStep interface {
	Describe() string
	Adjust(item *DelistingQuota, value float64) float64
}

type SegmentDelistingQuotaAdjuster struct {
	Factors map[string]float64
}

var _ DelistingQuotaStep = (*SegmentDelistingQuotaAdjuster)(nil)

func (s *SegmentDelistingQuotaAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDelistingQuotaAdjuster) Adjust(item *DelistingQuota, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDelistingQuotaAdjuster struct {
	Step float64
}

var _ DelistingQuotaStep = (*RoundingDelistingQuotaAdjuster)(nil)

func (r *RoundingDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingQuotaAdjuster) Adjust(item *DelistingQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDelistingQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingQuotaStep = (*FlaggedDelistingQuotaAdjuster)(nil)

func (f *FlaggedDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingQuotaAdjuster) Adjust(item *DelistingQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDelistingQuotaAdjuster struct {
	Percent float64
}

var _ DelistingQuotaStep = (*PercentDelistingQuotaAdjuster)(nil)

func (p *PercentDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingQuotaAdjuster) Adjust(item *DelistingQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDelistingQuotaAdjuster struct {
	Minimum float64
}

var _ DelistingQuotaStep = (*MinimumDelistingQuotaAdjuster)(nil)

func (m *MinimumDelistingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingQuotaAdjuster) Adjust(item *DelistingQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DelistingQuotaEngine runs the delisting quota steps in order and keeps a trace of each.
type DelistingQuotaEngine struct {
	Steps   []DelistingQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingQuotaEngine) Evaluate(item *DelistingQuota) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DelistingQuotaEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingQuotaEngine) EvaluateAll(items []*DelistingQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingQuotaEngine(flagsValue *flags.Registry) *DelistingQuotaEngine {
	return &DelistingQuotaEngine{
		Steps: []DelistingQuotaStep{
			&SegmentDelistingQuotaAdjuster{Factors: map[string]float64{"north": 1.23, "south": 1.07}},
			&RoundingDelistingQuotaAdjuster{Step: 5.0},
			&FlaggedDelistingQuotaAdjuster{Flags: flagsValue, Flag: "delisting-quota-lenient", Percent: 9.2},
			&PercentDelistingQuotaAdjuster{Percent: 11.7},
			&MinimumDelistingQuotaAdjuster{Minimum: 37.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 72909.7,
	}
}

// DelistingQuotaReport totals of delisting quotas by segment.
type DelistingQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingQuotaReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"segment", "count", "total", "share"})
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

func BuildDelistingQuotaReport(title string, items []*DelistingQuota, clockValue clock.Clock) *DelistingQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &DelistingQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingQuotaService moves delisting quotas through their life cycle and keeps a journal of what it did.
type DelistingQuotaService struct {
	Store     DelistingQuotaStore
	Validator *DelistingQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingQuotaEngine
}

func (d *DelistingQuotaService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingQuotaService) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting quota %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingQuotaStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DelistingQuotaService) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting quota %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingQuotaStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DelistingQuotaService) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting quota %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingQuotaService) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDelistingQuotaService(store DelistingQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingQuotaService {
	return &DelistingQuotaService{
		Store:     store,
		Validator: DefaultDelistingQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingQuotaEngine(flagsValue),
	}
}

func DelistingQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ClassifyDelistingQuota names the band a delisting quota score falls in.
func ClassifyDelistingQuota(score float64) string {
	if score < 11.6 {
		return "ok"
	}
	if score < 59.6 {
		return "high"
	}
	if score < 83.4 {
		return "watch"
	}
	return "minimal"
}
