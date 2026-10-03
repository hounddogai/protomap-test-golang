package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachAllocationStatus where a outreach allocation is in its life cycle.
type OutreachAllocationStatus string

const (
	OutreachAllocationStatusOpen     OutreachAllocationStatus = "open"
	OutreachAllocationStatusInReview OutreachAllocationStatus = "in_review"
	OutreachAllocationStatusResolved OutreachAllocationStatus = "resolved"
	OutreachAllocationStatusReopened OutreachAllocationStatus = "reopened"
	OutreachAllocationStatusArchived OutreachAllocationStatus = "archived"
)

// OutreachAllocation is a outreach allocation. Its code is unique within a tenant.
type OutreachAllocation struct {
	Code       string
	Label      string
	TaxCode    string
	Margin     float64
	Attributes map[string]string
	Rate       float64
	ListPrice  float64
	Status     OutreachAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachAllocation) IsTerminal() bool {
	switch o.Status {
	case OutreachAllocationStatusArchived:
		return true
	}
	return false
}

func (o *OutreachAllocation) CanMoveTo(next OutreachAllocationStatus) bool {
	switch o.Status {
	case OutreachAllocationStatusOpen:
		switch next {
		case OutreachAllocationStatusReopened:
			return true
		}
		return false
	case OutreachAllocationStatusInReview:
		switch next {
		case OutreachAllocationStatusResolved, OutreachAllocationStatusArchived:
			return true
		}
		return false
	case OutreachAllocationStatusResolved:
		return next == OutreachAllocationStatusArchived
	case OutreachAllocationStatusReopened:
		switch next {
		case OutreachAllocationStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachAllocation) MoveTo(next OutreachAllocationStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach allocation %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "outreach allocation", o.Code)
}

func (o *OutreachAllocation) Attribute(key string, fallback string) string {
	found, ok := o.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (o *OutreachAllocation) AdjustedVolume() float64 {
	return math.Round((o.ListPrice-o.Margin)*100) / 100
}

func (o *OutreachAllocation) Copy() *OutreachAllocation {
	return &OutreachAllocation{
		Code:       o.Code,
		Label:      o.Label,
		TaxCode:    o.TaxCode,
		Margin:     o.Margin,
		Attributes: o.Attributes,
		Rate:       o.Rate,
		ListPrice:  o.ListPrice,
		Status:     o.Status,
	}
}

func (o *OutreachAllocation) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOutreachAllocation starts a outreach allocation in status open.
func NewOutreachAllocation(code string, label string) *OutreachAllocation {
	return &OutreachAllocation{
		Code:       code,
		Label:      label,
		TaxCode:    "",
		Margin:     0.0,
		Attributes: map[string]string{},
		Rate:       0.0,
		ListPrice:  0.0,
		Status:     OutreachAllocationStatusOpen,
	}
}

// OutreachAllocationRule is a rule a outreach allocation must pass. Check returns its problems, or none.
type OutreachAllocationRule interface {
	Check(item *OutreachAllocation) []string
}

type OutreachAllocationListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachAllocationRule = (*OutreachAllocationListPriceRangeRule)(nil)

func (o *OutreachAllocationListPriceRangeRule) Check(item *OutreachAllocation) []string {
	value := item.ListPrice
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachAllocationRequiredLabelRule struct {
	Message string
}

var _ OutreachAllocationRule = (*OutreachAllocationRequiredLabelRule)(nil)

func (o *OutreachAllocationRequiredLabelRule) Check(item *OutreachAllocation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachAllocationRateRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachAllocationRule = (*OutreachAllocationRateRangeRule)(nil)

func (o *OutreachAllocationRateRangeRule) Check(item *OutreachAllocation) []string {
	value := item.Rate
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachAllocationLabelLengthRule struct {
	MaxLength int
}

var _ OutreachAllocationRule = (*OutreachAllocationLabelLengthRule)(nil)

func (o *OutreachAllocationLabelLengthRule) Check(item *OutreachAllocation) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachAllocationCodePrefixRule struct {
	Prefix string
}

var _ OutreachAllocationRule = (*OutreachAllocationCodePrefixRule)(nil)

func (o *OutreachAllocationCodePrefixRule) Check(item *OutreachAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

// OutreachAllocationValidator runs every rule of a outreach allocation.
type OutreachAllocationValidator struct {
	Rules []OutreachAllocationRule
}

func (o *OutreachAllocationValidator) Validate(item *OutreachAllocation) []string {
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

func (o *OutreachAllocationValidator) RequireValid(item *OutreachAllocation) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachAllocationValidator) ValidateAll(items []*OutreachAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachAllocationValidator() *OutreachAllocationValidator {
	return &OutreachAllocationValidator{
		Rules: []OutreachAllocationRule{
			&OutreachAllocationListPriceRangeRule{Min: 7.1, Max: 4907.7},
			&OutreachAllocationRequiredLabelRule{Message: "outreach allocation needs an entry"},
			&OutreachAllocationRateRangeRule{Min: 0.6, Max: 3882.9},
			&OutreachAllocationLabelLengthRule{MaxLength: 80},
			&OutreachAllocationCodePrefixRule{Prefix: "Q"},
		},
	}
}

// OutreachAllocationStore keeps outreach allocations by code.
type OutreachAllocationStore interface {
	Find(code string) (*OutreachAllocation, bool)
	Save(item *OutreachAllocation)
	Remove(code string) bool
	List() []*OutreachAllocation
}

// MemoryOutreachAllocationStore keeps records in memory, in the order they were first saved.
type MemoryOutreachAllocationStore struct {
	Items map[string]*OutreachAllocation
	Order []string
}

var _ OutreachAllocationStore = (*MemoryOutreachAllocationStore)(nil)

func (m *MemoryOutreachAllocationStore) Find(code string) (*OutreachAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachAllocationStore) Save(item *OutreachAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachAllocationStore) Remove(code string) bool {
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

func (m *MemoryOutreachAllocationStore) List() []*OutreachAllocation {
	out := []*OutreachAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachAllocationStore() OutreachAllocationStore {
	return &MemoryOutreachAllocationStore{Items: map[string]*OutreachAllocation{}, Order: []string{}}
}

// CachedOutreachAllocationStore serves reads from a short-lived cache in front of another store.
type CachedOutreachAllocationStore struct {
	Inner  OutreachAllocationStore
	Cache  *cache.TTLCache[*OutreachAllocation]
	Hits   int
	Misses int
}

var _ OutreachAllocationStore = (*CachedOutreachAllocationStore)(nil)

func (c *CachedOutreachAllocationStore) Find(code string) (*OutreachAllocation, bool) {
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

func (c *CachedOutreachAllocationStore) Save(item *OutreachAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachAllocationStore) List() []*OutreachAllocation {
	return c.Inner.List()
}

func NewCachedOutreachAllocationStore(inner OutreachAllocationStore, ttl int, clockValue clock.Clock) OutreachAllocationStore {
	return &CachedOutreachAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachAllocationQuery selects outreach allocations. Empty fields match all.
type OutreachAllocationQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (o *OutreachAllocationQuery) Matches(item *OutreachAllocation) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Rate < o.MinRate {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachAllocationQuery) Apply(items []*OutreachAllocation) []*OutreachAllocation {
	matched := collections.Filter(items, func(candidate *OutreachAllocation) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachAllocations(store OutreachAllocationStore, query *OutreachAllocationQuery) []*OutreachAllocation {
	return query.Apply(store.List())
}

// OutreachAllocationFactor is one step of the outreach allocation calculation.
type OutreachAllocationFactor interface {
	Describe() string
	Adjust(item *OutreachAllocation, value float64) float64
}

type LabelOutreachAllocationAdjuster struct {
	Factors map[string]float64
}

var _ OutreachAllocationFactor = (*LabelOutreachAllocationAdjuster)(nil)

func (l *LabelOutreachAllocationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelOutreachAllocationAdjuster) Adjust(item *OutreachAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type OutreachAllocationRateOffsetAdjuster struct {
	Weight float64
}

var _ OutreachAllocationFactor = (*OutreachAllocationRateOffsetAdjuster)(nil)

func (o *OutreachAllocationRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", o.Weight)
}

func (o *OutreachAllocationRateOffsetAdjuster) Adjust(item *OutreachAllocation, value float64) float64 {
	return value + item.Rate*o.Weight
}

type FlaggedOutreachAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachAllocationFactor = (*FlaggedOutreachAllocationAdjuster)(nil)

func (f *FlaggedOutreachAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachAllocationAdjuster) Adjust(item *OutreachAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OutreachAllocationEngine runs the outreach allocation steps in order and keeps a trace of each.
type OutreachAllocationEngine struct {
	Steps   []OutreachAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachAllocationEngine) Run(item *OutreachAllocation) float64 {
	current := item.AdjustedVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachAllocationEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachAllocationEngine) EvaluateAll(items []*OutreachAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOutreachAllocationEngine(flagsValue *flags.Registry) *OutreachAllocationEngine {
	return &OutreachAllocationEngine{
		Steps: []OutreachAllocationFactor{
			&LabelOutreachAllocationAdjuster{Factors: map[string]float64{"central": 1.3, "online": 0.81}},
			&OutreachAllocationRateOffsetAdjuster{Weight: 1.12},
			&FlaggedOutreachAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "outreach-allocation-weighted",
				Percent: 2.4,
			},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 61142.2,
	}
}

// OutreachAllocationView how screens and exports show a outreach allocation.
type OutreachAllocationView struct {
	Code        string
	Label       string
	TaxCodeText string
	MarginText  string
	RateText    string
	ListPrice   string
	StatusLabel string
}

func ToOutreachAllocationView(item *OutreachAllocation) *OutreachAllocationView {
	return &OutreachAllocationView{
		Code:        item.Code,
		Label:       item.Label,
		TaxCodeText: text.Truncate(item.TaxCode, 40),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachAllocationViews(items []*OutreachAllocation) []*OutreachAllocationView {
	views := []*OutreachAllocationView{}
	for _, item := range items {
		views = append(views, ToOutreachAllocationView(item))
	}
	return views
}

func SumOutreachAllocationView(view *OutreachAllocationView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedMargin + parsedRate + parsedListPrice, nil
}

// OutreachAllocationReport totals of outreach allocations by label.
type OutreachAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachAllocationReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"label", "count", "total", "share"})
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

func BuildOutreachAllocationReport(title string, items []*OutreachAllocation, clockValue clock.Clock) *OutreachAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &OutreachAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OutreachAllocationDesk moves outreach allocations through their life cycle and keeps a journal of what it
// did.
type OutreachAllocationDesk struct {
	Store     OutreachAllocationStore
	Validator *OutreachAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachAllocationEngine
}

func (o *OutreachAllocationDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachAllocationDesk) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach allocation %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachAllocationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (o *OutreachAllocationDesk) Retire(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach allocation %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachAllocationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (o *OutreachAllocationDesk) Evaluate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach allocation %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachAllocationDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachAllocationDesk(store OutreachAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *OutreachAllocationDesk {
	return &OutreachAllocationDesk{
		Store:     store,
		Validator: DefaultOutreachAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachAllocationEngine(flagsValue),
	}
}

// OutreachAllocationBudgetFit counts how many amounts fit in a budget of 40366.0, in order.
func OutreachAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40366.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeOutreachAllocation runs the default retry policy against a probe that succeeds late.
func ProbeOutreachAllocation() int {
	policy := retry.DefaultPolicy("outreach-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
