package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultDisputeReservationStatus where a default dispute reservation is in its life cycle.
type DefaultDisputeReservationStatus string

const (
	DefaultDisputeReservationStatusDraft     DefaultDisputeReservationStatus = "draft"
	DefaultDisputeReservationStatusPending   DefaultDisputeReservationStatus = "pending"
	DefaultDisputeReservationStatusActive    DefaultDisputeReservationStatus = "active"
	DefaultDisputeReservationStatusSuspended DefaultDisputeReservationStatus = "suspended"
	DefaultDisputeReservationStatusClosed    DefaultDisputeReservationStatus = "closed"
)

// DefaultDisputeReservation is one default dispute reservation, with what the planners need to act on it.
type DefaultDisputeReservation struct {
	Code      string
	Label     string
	Phone     string
	Attempts  int
	Summary   string
	UpdatedAt int
	Amount    float64
	Priority  int
	Status    DefaultDisputeReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultDisputeReservation) IsTerminal() bool {
	switch d.Status {
	case DefaultDisputeReservationStatusClosed:
		return true
	}
	return false
}

func (d *DefaultDisputeReservation) CanMoveTo(next DefaultDisputeReservationStatus) bool {
	switch d.Status {
	case DefaultDisputeReservationStatusDraft:
		return next == DefaultDisputeReservationStatusPending
	case DefaultDisputeReservationStatusPending:
		return next == DefaultDisputeReservationStatusClosed
	case DefaultDisputeReservationStatusActive:
		switch next {
		case DefaultDisputeReservationStatusSuspended, DefaultDisputeReservationStatusClosed:
			return true
		}
		return false
	case DefaultDisputeReservationStatusSuspended:
		switch next {
		case DefaultDisputeReservationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultDisputeReservation) MoveTo(next DefaultDisputeReservationStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default dispute reservation %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultDisputeReservation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DefaultDisputeReservation) EffectiveValue() float64 {
	return math.Round((float64(d.Priority)-d.Amount)*100) / 100
}

func (d *DefaultDisputeReservation) Copy() *DefaultDisputeReservation {
	return &DefaultDisputeReservation{
		Code:      d.Code,
		Label:     d.Label,
		Phone:     d.Phone,
		Attempts:  d.Attempts,
		Summary:   d.Summary,
		UpdatedAt: d.UpdatedAt,
		Amount:    d.Amount,
		Priority:  d.Priority,
		Status:    d.Status,
	}
}

func (d *DefaultDisputeReservation) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultDisputeReservation starts a default dispute reservation in status draft.
func NewDefaultDisputeReservation(code string, label string) *DefaultDisputeReservation {
	return &DefaultDisputeReservation{
		Code:      code,
		Label:     label,
		Phone:     "",
		Attempts:  0,
		Summary:   "",
		UpdatedAt: 0,
		Amount:    0.0,
		Priority:  0,
		Status:    DefaultDisputeReservationStatusDraft,
	}
}

// DefaultDisputeReservationRule is a rule a default dispute reservation must pass. Check returns its
// problems, or none.
type DefaultDisputeReservationRule interface {
	Check(item *DefaultDisputeReservation) []string
}

type DefaultDisputeReservationCodePrefixRule struct {
	Prefix string
}

var _ DefaultDisputeReservationRule = (*DefaultDisputeReservationCodePrefixRule)(nil)

func (d *DefaultDisputeReservationCodePrefixRule) Check(item *DefaultDisputeReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultDisputeReservationUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ DefaultDisputeReservationRule = (*DefaultDisputeReservationUpdatedAtRangeRule)(nil)

func (d *DefaultDisputeReservationUpdatedAtRangeRule) Check(item *DefaultDisputeReservation) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultDisputeReservationLabelLengthRule struct {
	MaxLength int
}

var _ DefaultDisputeReservationRule = (*DefaultDisputeReservationLabelLengthRule)(nil)

func (d *DefaultDisputeReservationLabelLengthRule) Check(item *DefaultDisputeReservation) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultDisputeReservationPriorityRangeRule struct {
	Min int
	Max int
}

var _ DefaultDisputeReservationRule = (*DefaultDisputeReservationPriorityRangeRule)(nil)

func (d *DefaultDisputeReservationPriorityRangeRule) Check(item *DefaultDisputeReservation) []string {
	value := item.Priority
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultDisputeReservationRequiredCodeRule struct {
	Message string
}

var _ DefaultDisputeReservationRule = (*DefaultDisputeReservationRequiredCodeRule)(nil)

func (d *DefaultDisputeReservationRequiredCodeRule) Check(item *DefaultDisputeReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultDisputeReservationRequiredSummaryRule struct {
	Message string
}

var _ DefaultDisputeReservationRule = (*DefaultDisputeReservationRequiredSummaryRule)(nil)

func (d *DefaultDisputeReservationRequiredSummaryRule) Check(item *DefaultDisputeReservation) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultDisputeReservationValidator runs every rule of a default dispute reservation.
type DefaultDisputeReservationValidator struct {
	Rules []DefaultDisputeReservationRule
}

func (d *DefaultDisputeReservationValidator) Validate(item *DefaultDisputeReservation) []string {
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

func (d *DefaultDisputeReservationValidator) RequireValid(item *DefaultDisputeReservation) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultDisputeReservationValidator) ValidateAll(items []*DefaultDisputeReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultDisputeReservationValidator() *DefaultDisputeReservationValidator {
	return &DefaultDisputeReservationValidator{
		Rules: []DefaultDisputeReservationRule{
			&DefaultDisputeReservationCodePrefixRule{Prefix: "Q"},
			&DefaultDisputeReservationUpdatedAtRangeRule{Min: 255, Max: 255},
			&DefaultDisputeReservationLabelLengthRule{MaxLength: 1000},
			&DefaultDisputeReservationPriorityRangeRule{Min: 64, Max: 80},
			&DefaultDisputeReservationRequiredCodeRule{Message: "default dispute reservation needs an entry"},
			&DefaultDisputeReservationRequiredSummaryRule{Message: "default dispute reservation needs an entry"},
		},
	}
}

// DefaultDisputeReservationStore keeps default dispute reservations by code.
type DefaultDisputeReservationStore interface {
	Find(code string) (*DefaultDisputeReservation, bool)
	Save(item *DefaultDisputeReservation)
	Remove(code string) bool
	List() []*DefaultDisputeReservation
}

// MemoryDefaultDisputeReservationStore keeps records in memory, in the order they were first saved.
type MemoryDefaultDisputeReservationStore struct {
	Items map[string]*DefaultDisputeReservation
	Order []string
}

var _ DefaultDisputeReservationStore = (*MemoryDefaultDisputeReservationStore)(nil)

func (m *MemoryDefaultDisputeReservationStore) Find(code string) (*DefaultDisputeReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultDisputeReservationStore) Save(item *DefaultDisputeReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultDisputeReservationStore) Remove(code string) bool {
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

func (m *MemoryDefaultDisputeReservationStore) List() []*DefaultDisputeReservation {
	out := []*DefaultDisputeReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultDisputeReservationStore() DefaultDisputeReservationStore {
	return &MemoryDefaultDisputeReservationStore{
		Items: map[string]*DefaultDisputeReservation{},
		Order: []string{},
	}
}

// CachedDefaultDisputeReservationStore serves reads from a short-lived cache in front of another store.
type CachedDefaultDisputeReservationStore struct {
	Inner  DefaultDisputeReservationStore
	Cache  *cache.TTLCache[*DefaultDisputeReservation]
	Hits   int
	Misses int
}

var _ DefaultDisputeReservationStore = (*CachedDefaultDisputeReservationStore)(nil)

func (c *CachedDefaultDisputeReservationStore) Find(code string) (*DefaultDisputeReservation, bool) {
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

func (c *CachedDefaultDisputeReservationStore) Save(item *DefaultDisputeReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultDisputeReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultDisputeReservationStore) List() []*DefaultDisputeReservation {
	return c.Inner.List()
}

func NewCachedDefaultDisputeReservationStore(inner DefaultDisputeReservationStore, ttl int, clockValue clock.Clock) DefaultDisputeReservationStore {
	return &CachedDefaultDisputeReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultDisputeReservation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultDisputeReservationQuery selects default dispute reservations. Empty fields match all.
type DefaultDisputeReservationQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (d *DefaultDisputeReservationQuery) Matches(item *DefaultDisputeReservation) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Priority < d.MinPriority {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultDisputeReservationQuery) Apply(items []*DefaultDisputeReservation) []*DefaultDisputeReservation {
	matched := collections.Filter(items, func(candidate *DefaultDisputeReservation) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultDisputeReservations(store DefaultDisputeReservationStore, query *DefaultDisputeReservationQuery) []*DefaultDisputeReservation {
	return query.Apply(store.List())
}

// DefaultDisputeReservationAdjuster is one step of the default dispute reservation calculation.
type DefaultDisputeReservationAdjuster interface {
	Describe() string
	Adjust(item *DefaultDisputeReservation, value float64) float64
}

type LabelDefaultDisputeReservationAdjuster struct {
	Factors map[string]float64
}

var _ DefaultDisputeReservationAdjuster = (*LabelDefaultDisputeReservationAdjuster)(nil)

func (l *LabelDefaultDisputeReservationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDefaultDisputeReservationAdjuster) Adjust(item *DefaultDisputeReservation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDefaultDisputeReservationAdjuster struct {
	Step float64
}

var _ DefaultDisputeReservationAdjuster = (*RoundingDefaultDisputeReservationAdjuster)(nil)

func (r *RoundingDefaultDisputeReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultDisputeReservationAdjuster) Adjust(item *DefaultDisputeReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DefaultDisputeReservationUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ DefaultDisputeReservationAdjuster = (*DefaultDisputeReservationUpdatedAtOffsetAdjuster)(nil)

func (d *DefaultDisputeReservationUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", d.Weight)
}

func (d *DefaultDisputeReservationUpdatedAtOffsetAdjuster) Adjust(item *DefaultDisputeReservation, value float64) float64 {
	return value + float64(item.UpdatedAt)*d.Weight
}

// DefaultDisputeReservationEngine runs the default dispute reservation steps in order and keeps a trace of
// each.
type DefaultDisputeReservationEngine struct {
	Steps   []DefaultDisputeReservationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultDisputeReservationEngine) Price(item *DefaultDisputeReservation) float64 {
	current := item.EffectiveValue()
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

func (d *DefaultDisputeReservationEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultDisputeReservationEngine) EvaluateAll(items []*DefaultDisputeReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultDisputeReservationEngine() *DefaultDisputeReservationEngine {
	return &DefaultDisputeReservationEngine{
		Steps: []DefaultDisputeReservationAdjuster{
			&LabelDefaultDisputeReservationAdjuster{
				Factors: map[string]float64{"retail": 0.86, "central": 1.03, "south": 1.09},
			},
			&RoundingDefaultDisputeReservationAdjuster{Step: 0.5},
			&DefaultDisputeReservationUpdatedAtOffsetAdjuster{Weight: 1.02},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 6566.7,
	}
}

// DefaultDisputeReservationReport totals of default dispute reservations by label.
type DefaultDisputeReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultDisputeReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultDisputeReservationReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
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

func BuildDefaultDisputeReservationReport(title string, items []*DefaultDisputeReservation, clockValue clock.Clock) *DefaultDisputeReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &DefaultDisputeReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultDisputeReservationDesk moves default dispute reservations through their life cycle and keeps a
// journal of what it did.
type DefaultDisputeReservationDesk struct {
	Store     DefaultDisputeReservationStore
	Validator *DefaultDisputeReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultDisputeReservationEngine
}

func (d *DefaultDisputeReservationDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultDisputeReservationDesk) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default dispute reservation %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultDisputeReservationStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DefaultDisputeReservationDesk) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default dispute reservation %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultDisputeReservationStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DefaultDisputeReservationDesk) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default dispute reservation %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultDisputeReservationDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewDefaultDisputeReservationDesk(store DefaultDisputeReservationStore, clockValue clock.Clock) *DefaultDisputeReservationDesk {
	return &DefaultDisputeReservationDesk{
		Store:     store,
		Validator: DefaultDefaultDisputeReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultDisputeReservationEngine(),
	}
}

func DefaultDisputeReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func DefaultDisputeReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeDefaultDisputeReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultDisputeReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
