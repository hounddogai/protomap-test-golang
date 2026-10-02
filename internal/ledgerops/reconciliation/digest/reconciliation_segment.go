package digest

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

// ReconciliationSegmentStatus where a reconciliation segment is in its life cycle.
type ReconciliationSegmentStatus string

const (
	ReconciliationSegmentStatusPlanned    ReconciliationSegmentStatus = "planned"
	ReconciliationSegmentStatusScheduled  ReconciliationSegmentStatus = "scheduled"
	ReconciliationSegmentStatusInProgress ReconciliationSegmentStatus = "in_progress"
	ReconciliationSegmentStatusCompleted  ReconciliationSegmentStatus = "completed"
	ReconciliationSegmentStatusCancelled  ReconciliationSegmentStatus = "cancelled"
)

// ReconciliationSegment is a reconciliation segment. Its code is unique within a tenant.
type ReconciliationSegment struct {
	Code       string
	Name       string
	Attributes map[string]string
	PackSize   int
	Checksum   string
	Status     ReconciliationSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationSegment) IsTerminal() bool {
	switch r.Status {
	case ReconciliationSegmentStatusCancelled:
		return true
	}
	return false
}

func (r *ReconciliationSegment) CanMoveTo(next ReconciliationSegmentStatus) bool {
	switch r.Status {
	case ReconciliationSegmentStatusPlanned:
		switch next {
		case ReconciliationSegmentStatusScheduled, ReconciliationSegmentStatusCompleted:
			return true
		}
		return false
	case ReconciliationSegmentStatusScheduled:
		switch next {
		case ReconciliationSegmentStatusInProgress:
			return true
		}
		return false
	case ReconciliationSegmentStatusInProgress:
		switch next {
		case ReconciliationSegmentStatusCompleted:
			return true
		}
		return false
	case ReconciliationSegmentStatusCompleted:
		return next == ReconciliationSegmentStatusCancelled
	}
	return false
}

func (r *ReconciliationSegment) MoveTo(next ReconciliationSegmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation segment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationSegment) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *ReconciliationSegment) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *ReconciliationSegment) MeasuredValue() float64 {
	return float64(r.PackSize)
}

func (r *ReconciliationSegment) Copy() *ReconciliationSegment {
	return &ReconciliationSegment{
		Code:       r.Code,
		Name:       r.Name,
		Attributes: r.Attributes,
		PackSize:   r.PackSize,
		Checksum:   r.Checksum,
		Status:     r.Status,
	}
}

func (r *ReconciliationSegment) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationSegment starts a reconciliation segment in status planned.
func NewReconciliationSegment(code string, name string) *ReconciliationSegment {
	return &ReconciliationSegment{
		Code:       code,
		Name:       name,
		Attributes: map[string]string{},
		PackSize:   0,
		Checksum:   "",
		Status:     ReconciliationSegmentStatusPlanned,
	}
}

// ReconciliationSegmentRule is a rule a reconciliation segment must pass. Check returns its problems, or
// none.
type ReconciliationSegmentRule interface {
	Check(item *ReconciliationSegment) []string
}

type ReconciliationSegmentCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationSegmentRule = (*ReconciliationSegmentCodeLengthRule)(nil)

func (r *ReconciliationSegmentCodeLengthRule) Check(item *ReconciliationSegment) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationSegmentAllowedChecksumRule struct {
	Allowed []string
}

var _ ReconciliationSegmentRule = (*ReconciliationSegmentAllowedChecksumRule)(nil)

func (r *ReconciliationSegmentAllowedChecksumRule) Check(item *ReconciliationSegment) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is expired", item.Checksum)}
	}
	return []string{}
}

type ReconciliationSegmentCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationSegmentRule = (*ReconciliationSegmentCodePrefixRule)(nil)

func (r *ReconciliationSegmentCodePrefixRule) Check(item *ReconciliationSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type ReconciliationSegmentRequiredNameRule struct {
	Message string
}

var _ ReconciliationSegmentRule = (*ReconciliationSegmentRequiredNameRule)(nil)

func (r *ReconciliationSegmentRequiredNameRule) Check(item *ReconciliationSegment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationSegmentRequiredChecksumRule struct {
	Message string
}

var _ ReconciliationSegmentRule = (*ReconciliationSegmentRequiredChecksumRule)(nil)

func (r *ReconciliationSegmentRequiredChecksumRule) Check(item *ReconciliationSegment) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationSegmentNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationSegmentRule = (*ReconciliationSegmentNameLengthRule)(nil)

func (r *ReconciliationSegmentNameLengthRule) Check(item *ReconciliationSegment) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// ReconciliationSegmentValidator runs every rule of a reconciliation segment.
type ReconciliationSegmentValidator struct {
	Rules []ReconciliationSegmentRule
}

func (r *ReconciliationSegmentValidator) Validate(item *ReconciliationSegment) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationSegmentValidator) RequireValid(item *ReconciliationSegment) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationSegmentValidator) ValidateAll(items []*ReconciliationSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationSegmentValidator() *ReconciliationSegmentValidator {
	return &ReconciliationSegmentValidator{
		Rules: []ReconciliationSegmentRule{
			&ReconciliationSegmentCodeLengthRule{MaxLength: 80},
			&ReconciliationSegmentAllowedChecksumRule{Allowed: []string{"global", "lenient", "global"}},
			&ReconciliationSegmentCodePrefixRule{Prefix: "ACM"},
			&ReconciliationSegmentRequiredNameRule{Message: "reconciliation segment needs an entry"},
			&ReconciliationSegmentRequiredChecksumRule{Message: "reconciliation segment needs a value"},
			&ReconciliationSegmentNameLengthRule{MaxLength: 255},
		},
	}
}

// ReconciliationSegmentStore keeps reconciliation segments by code.
type ReconciliationSegmentStore interface {
	Find(code string) (*ReconciliationSegment, bool)
	Save(item *ReconciliationSegment)
	Remove(code string) bool
	List() []*ReconciliationSegment
}

// MemoryReconciliationSegmentStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationSegmentStore struct {
	Items map[string]*ReconciliationSegment
	Order []string
}

var _ ReconciliationSegmentStore = (*MemoryReconciliationSegmentStore)(nil)

func (m *MemoryReconciliationSegmentStore) Find(code string) (*ReconciliationSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationSegmentStore) Save(item *ReconciliationSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationSegmentStore) Remove(code string) bool {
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

func (m *MemoryReconciliationSegmentStore) List() []*ReconciliationSegment {
	out := []*ReconciliationSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationSegmentStore() ReconciliationSegmentStore {
	return &MemoryReconciliationSegmentStore{Items: map[string]*ReconciliationSegment{}, Order: []string{}}
}

// CachedReconciliationSegmentStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationSegmentStore struct {
	Inner  ReconciliationSegmentStore
	Cache  *cache.TTLCache[*ReconciliationSegment]
	Hits   int
	Misses int
}

var _ ReconciliationSegmentStore = (*CachedReconciliationSegmentStore)(nil)

func (c *CachedReconciliationSegmentStore) Find(code string) (*ReconciliationSegment, bool) {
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

func (c *CachedReconciliationSegmentStore) Save(item *ReconciliationSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationSegmentStore) List() []*ReconciliationSegment {
	return c.Inner.List()
}

func NewCachedReconciliationSegmentStore(inner ReconciliationSegmentStore, ttl int, clockValue clock.Clock) ReconciliationSegmentStore {
	return &CachedReconciliationSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationSegmentQuery selects reconciliation segments. Empty fields match all.
type ReconciliationSegmentQuery struct {
	Name        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *ReconciliationSegmentQuery) Matches(item *ReconciliationSegment) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationSegmentQuery) Apply(items []*ReconciliationSegment) []*ReconciliationSegment {
	matched := collections.Filter(items, func(candidate *ReconciliationSegment) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationSegments(store ReconciliationSegmentStore, query *ReconciliationSegmentQuery) []*ReconciliationSegment {
	return query.Apply(store.List())
}

// ReconciliationSegmentModifier is one step of the reconciliation segment calculation.
type ReconciliationSegmentModifier interface {
	Describe() string
	Adjust(item *ReconciliationSegment, value float64) float64
}

type PercentReconciliationSegmentAdjuster struct {
	Percent float64
}

var _ ReconciliationSegmentModifier = (*PercentReconciliationSegmentAdjuster)(nil)

func (p *PercentReconciliationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationSegmentAdjuster) Adjust(item *ReconciliationSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedReconciliationSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationSegmentModifier = (*FlaggedReconciliationSegmentAdjuster)(nil)

func (f *FlaggedReconciliationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationSegmentAdjuster) Adjust(item *ReconciliationSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ReconciliationSegmentPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationSegmentModifier = (*ReconciliationSegmentPackSizeOffsetAdjuster)(nil)

func (r *ReconciliationSegmentPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", r.Weight)
}

func (r *ReconciliationSegmentPackSizeOffsetAdjuster) Adjust(item *ReconciliationSegment, value float64) float64 {
	return value + float64(item.PackSize)*r.Weight
}

type CapReconciliationSegmentAdjuster struct {
	Cap float64
}

var _ ReconciliationSegmentModifier = (*CapReconciliationSegmentAdjuster)(nil)

func (c *CapReconciliationSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationSegmentAdjuster) Adjust(item *ReconciliationSegment, value float64) float64 {
	return min(value, c.Cap)
}

// ReconciliationSegmentEngine runs the reconciliation segment steps in order and keeps a trace of each.
type ReconciliationSegmentEngine struct {
	Steps   []ReconciliationSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationSegmentEngine) Run(item *ReconciliationSegment) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *ReconciliationSegmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationSegmentEngine) EvaluateAll(items []*ReconciliationSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultReconciliationSegmentEngine(flagsValue *flags.Registry) *ReconciliationSegmentEngine {
	return &ReconciliationSegmentEngine{
		Steps: []ReconciliationSegmentModifier{
			&PercentReconciliationSegmentAdjuster{Percent: 10.6},
			&FlaggedReconciliationSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-segment-scheduled",
				Percent: -4.3,
			},
			&ReconciliationSegmentPackSizeOffsetAdjuster{Weight: 0.83},
			&CapReconciliationSegmentAdjuster{Cap: 47214.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 36869.4,
	}
}

// ReconciliationSegmentReport totals of reconciliation segments by name.
type ReconciliationSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationSegmentReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationSegmentReport(title string, items []*ReconciliationSegment, clockValue clock.Clock) *ReconciliationSegmentReport {
	groups := collections.GroupBy(items, func(entry *ReconciliationSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ReconciliationSegment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ReconciliationSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ReconciliationSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ReconciliationSegmentBudgetFit counts how many amounts fit in a budget of 66913.0, in order.
func ReconciliationSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66913.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
