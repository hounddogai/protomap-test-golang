package quota

import (
	"fmt"
	"maps"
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

// OutreachReservationStatus where a outreach reservation is in its life cycle.
type OutreachReservationStatus string

const (
	OutreachReservationStatusProposed  OutreachReservationStatus = "proposed"
	OutreachReservationStatusApproved  OutreachReservationStatus = "approved"
	OutreachReservationStatusRejected  OutreachReservationStatus = "rejected"
	OutreachReservationStatusWithdrawn OutreachReservationStatus = "withdrawn"
)

// OutreachReservation is a outreach reservation. Its code is unique within a tenant.
type OutreachReservation struct {
	Code     string
	Title    string
	Source   string
	Sequence int
	Locale   string
	Label    string
	Status   OutreachReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachReservation) IsTerminal() bool {
	switch o.Status {
	case OutreachReservationStatusWithdrawn:
		return true
	}
	return false
}

func (o *OutreachReservation) CanMoveTo(next OutreachReservationStatus) bool {
	switch o.Status {
	case OutreachReservationStatusProposed:
		return next == OutreachReservationStatusRejected || next == OutreachReservationStatusWithdrawn
	case OutreachReservationStatusApproved:
		return next == OutreachReservationStatusRejected || next == OutreachReservationStatusWithdrawn
	case OutreachReservationStatusRejected:
		switch next {
		case OutreachReservationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachReservation) MoveTo(next OutreachReservationStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach reservation %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "outreach reservation", o.Code)
}

func (o *OutreachReservation) MeasuredValue() float64 {
	return float64(o.Sequence)
}

func (o *OutreachReservation) Copy() *OutreachReservation {
	return &OutreachReservation{
		Code:     o.Code,
		Title:    o.Title,
		Source:   o.Source,
		Sequence: o.Sequence,
		Locale:   o.Locale,
		Label:    o.Label,
		Status:   o.Status,
	}
}

func (o *OutreachReservation) GroupKey() string {
	return text.Normalize(o.Source)
}

// NewOutreachReservation starts a outreach reservation in status proposed.
func NewOutreachReservation(code string, title string) *OutreachReservation {
	return &OutreachReservation{
		Code:     code,
		Title:    title,
		Source:   "",
		Sequence: 0,
		Locale:   "",
		Label:    "",
		Status:   OutreachReservationStatusProposed,
	}
}

// OutreachReservationRule is a rule a outreach reservation must pass. Check returns its problems, or none.
type OutreachReservationRule interface {
	Check(item *OutreachReservation) []string
}

type OutreachReservationRequiredCodeRule struct {
	Message string
}

var _ OutreachReservationRule = (*OutreachReservationRequiredCodeRule)(nil)

func (o *OutreachReservationRequiredCodeRule) Check(item *OutreachReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachReservationRequiredSourceRule struct {
	Message string
}

var _ OutreachReservationRule = (*OutreachReservationRequiredSourceRule)(nil)

func (o *OutreachReservationRequiredSourceRule) Check(item *OutreachReservation) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachReservationCodePrefixRule struct {
	Prefix string
}

var _ OutreachReservationRule = (*OutreachReservationCodePrefixRule)(nil)

func (o *OutreachReservationCodePrefixRule) Check(item *OutreachReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

// OutreachReservationValidator runs every rule of a outreach reservation.
type OutreachReservationValidator struct {
	Rules []OutreachReservationRule
}

func (o *OutreachReservationValidator) Validate(item *OutreachReservation) []string {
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

func (o *OutreachReservationValidator) RequireValid(item *OutreachReservation) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachReservationValidator) ValidateAll(items []*OutreachReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachReservationValidator() *OutreachReservationValidator {
	return &OutreachReservationValidator{
		Rules: []OutreachReservationRule{
			&OutreachReservationRequiredCodeRule{Message: "outreach reservation needs a value"},
			&OutreachReservationRequiredSourceRule{Message: "outreach reservation needs this field"},
			&OutreachReservationCodePrefixRule{Prefix: "X"},
		},
	}
}

// OutreachReservationStore keeps outreach reservations by code.
type OutreachReservationStore interface {
	Find(code string) (*OutreachReservation, bool)
	Save(item *OutreachReservation)
	Remove(code string) bool
	List() []*OutreachReservation
}

// MemoryOutreachReservationStore keeps records in memory, in the order they were first saved.
type MemoryOutreachReservationStore struct {
	Items map[string]*OutreachReservation
	Order []string
}

var _ OutreachReservationStore = (*MemoryOutreachReservationStore)(nil)

func (m *MemoryOutreachReservationStore) Find(code string) (*OutreachReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachReservationStore) Save(item *OutreachReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachReservationStore) Remove(code string) bool {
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

func (m *MemoryOutreachReservationStore) List() []*OutreachReservation {
	out := []*OutreachReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachReservationStore() OutreachReservationStore {
	return &MemoryOutreachReservationStore{Items: map[string]*OutreachReservation{}, Order: []string{}}
}

// CachedOutreachReservationStore serves reads from a short-lived cache in front of another store.
type CachedOutreachReservationStore struct {
	Inner  OutreachReservationStore
	Cache  *cache.TTLCache[*OutreachReservation]
	Hits   int
	Misses int
}

var _ OutreachReservationStore = (*CachedOutreachReservationStore)(nil)

func (c *CachedOutreachReservationStore) Find(code string) (*OutreachReservation, bool) {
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

func (c *CachedOutreachReservationStore) Save(item *OutreachReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachReservationStore) List() []*OutreachReservation {
	return c.Inner.List()
}

func NewCachedOutreachReservationStore(inner OutreachReservationStore, ttl int, clockValue clock.Clock) OutreachReservationStore {
	return &CachedOutreachReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachReservation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachReservationQuery selects outreach reservations. Empty fields match all.
type OutreachReservationQuery struct {
	Source      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (o *OutreachReservationQuery) Matches(item *OutreachReservation) bool {
	if o.Source != "" && text.Normalize(item.Source) != text.Normalize(o.Source) {
		return false
	}
	if item.Sequence < o.MinSequence {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachReservationQuery) Apply(items []*OutreachReservation) []*OutreachReservation {
	matched := collections.Filter(items, func(candidate *OutreachReservation) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachReservations(store OutreachReservationStore, query *OutreachReservationQuery) []*OutreachReservation {
	return query.Apply(store.List())
}

// OutreachReservationStep is one step of the outreach reservation calculation.
type OutreachReservationStep interface {
	Describe() string
	Adjust(item *OutreachReservation, value float64) float64
}

type OutreachReservationSequenceOffsetAdjuster struct {
	Weight float64
}

var _ OutreachReservationStep = (*OutreachReservationSequenceOffsetAdjuster)(nil)

func (o *OutreachReservationSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", o.Weight)
}

func (o *OutreachReservationSequenceOffsetAdjuster) Adjust(item *OutreachReservation, value float64) float64 {
	return value + float64(item.Sequence)*o.Weight
}

type MinimumOutreachReservationAdjuster struct {
	Minimum float64
}

var _ OutreachReservationStep = (*MinimumOutreachReservationAdjuster)(nil)

func (m *MinimumOutreachReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachReservationAdjuster) Adjust(item *OutreachReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentOutreachReservationAdjuster struct {
	Percent float64
}

var _ OutreachReservationStep = (*PercentOutreachReservationAdjuster)(nil)

func (p *PercentOutreachReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachReservationAdjuster) Adjust(item *OutreachReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedOutreachReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachReservationStep = (*FlaggedOutreachReservationAdjuster)(nil)

func (f *FlaggedOutreachReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachReservationAdjuster) Adjust(item *OutreachReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingOutreachReservationAdjuster struct {
	Step float64
}

var _ OutreachReservationStep = (*RoundingOutreachReservationAdjuster)(nil)

func (r *RoundingOutreachReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachReservationAdjuster) Adjust(item *OutreachReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// OutreachReservationEngine runs the outreach reservation steps in order and keeps a trace of each.
type OutreachReservationEngine struct {
	Steps   []OutreachReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachReservationEngine) Price(item *OutreachReservation) float64 {
	current := item.MeasuredValue()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OutreachReservationEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachReservationEngine) EvaluateAll(items []*OutreachReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOutreachReservationEngine(flagsValue *flags.Registry) *OutreachReservationEngine {
	return &OutreachReservationEngine{
		Steps: []OutreachReservationStep{
			&OutreachReservationSequenceOffsetAdjuster{Weight: 1.89},
			&MinimumOutreachReservationAdjuster{Minimum: 2.3},
			&PercentOutreachReservationAdjuster{Percent: 24.3},
			&FlaggedOutreachReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "outreach-reservation-batched",
				Percent: 1.5,
			},
			&RoundingOutreachReservationAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 86159.6,
	}
}

// OutreachReservationReport totals of outreach reservations by source.
type OutreachReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachReservationReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"source", "count", "total", "share"})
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

func BuildOutreachReservationReport(title string, items []*OutreachReservation, clockValue clock.Clock) *OutreachReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &OutreachReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OutreachReservationBudgetFit counts how many amounts fit in a budget of 85188.0, in order.
func OutreachReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85188.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func OutreachReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
