// Package shrinktarget holds the lenient shrink target records of storeops's shrink work, and the rules,
// stores, and calculations around them.
package shrinktarget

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

// LenientShrinkTargetStatus where a lenient shrink target is in its life cycle.
type LenientShrinkTargetStatus string

const (
	LenientShrinkTargetStatusProposed  LenientShrinkTargetStatus = "proposed"
	LenientShrinkTargetStatusApproved  LenientShrinkTargetStatus = "approved"
	LenientShrinkTargetStatusRejected  LenientShrinkTargetStatus = "rejected"
	LenientShrinkTargetStatusWithdrawn LenientShrinkTargetStatus = "withdrawn"
)

// LenientShrinkTarget is a lenient shrink target as the shrink team keeps it.
type LenientShrinkTarget struct {
	Code         string
	Label        string
	StartsAt     int
	Quantity     int
	Retries      int
	Margin       float64
	ContactEmail string
	Source       string
	Status       LenientShrinkTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientShrinkTarget) IsTerminal() bool {
	switch l.Status {
	case LenientShrinkTargetStatusWithdrawn:
		return true
	}
	return false
}

func (l *LenientShrinkTarget) CanMoveTo(next LenientShrinkTargetStatus) bool {
	switch l.Status {
	case LenientShrinkTargetStatusProposed:
		switch next {
		case LenientShrinkTargetStatusRejected, LenientShrinkTargetStatusWithdrawn:
			return true
		}
		return false
	case LenientShrinkTargetStatusApproved:
		switch next {
		case LenientShrinkTargetStatusWithdrawn:
			return true
		}
		return false
	case LenientShrinkTargetStatusRejected:
		switch next {
		case LenientShrinkTargetStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LenientShrinkTarget) MoveTo(next LenientShrinkTargetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient shrink target %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientShrinkTarget) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LenientShrinkTarget) WeightedLoad() float64 {
	return math.Round(float64(l.Retries)*l.Margin*100) / 100
}

func (l *LenientShrinkTarget) Copy() *LenientShrinkTarget {
	return &LenientShrinkTarget{
		Code:         l.Code,
		Label:        l.Label,
		StartsAt:     l.StartsAt,
		Quantity:     l.Quantity,
		Retries:      l.Retries,
		Margin:       l.Margin,
		ContactEmail: l.ContactEmail,
		Source:       l.Source,
		Status:       l.Status,
	}
}

func (l *LenientShrinkTarget) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientShrinkTarget starts a lenient shrink target in status proposed.
func NewLenientShrinkTarget(code string, label string) *LenientShrinkTarget {
	return &LenientShrinkTarget{
		Code:         code,
		Label:        label,
		StartsAt:     0,
		Quantity:     0,
		Retries:      0,
		Margin:       0.0,
		ContactEmail: "",
		Source:       "",
		Status:       LenientShrinkTargetStatusProposed,
	}
}

// LenientShrinkTargetRule is a rule a lenient shrink target must pass. Check returns its problems, or none.
type LenientShrinkTargetRule interface {
	Check(item *LenientShrinkTarget) []string
}

type LenientShrinkTargetSourceLengthRule struct {
	MaxLength int
}

var _ LenientShrinkTargetRule = (*LenientShrinkTargetSourceLengthRule)(nil)

func (l *LenientShrinkTargetSourceLengthRule) Check(item *LenientShrinkTarget) []string {
	size := len(item.Source)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShrinkTargetLabelLengthRule struct {
	MaxLength int
}

var _ LenientShrinkTargetRule = (*LenientShrinkTargetLabelLengthRule)(nil)

func (l *LenientShrinkTargetLabelLengthRule) Check(item *LenientShrinkTarget) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShrinkTargetRetriesRangeRule struct {
	Min int
	Max int
}

var _ LenientShrinkTargetRule = (*LenientShrinkTargetRetriesRangeRule)(nil)

func (l *LenientShrinkTargetRetriesRangeRule) Check(item *LenientShrinkTarget) []string {
	value := item.Retries
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, l.Max))
	}
	return problems
}

type LenientShrinkTargetCodeLengthRule struct {
	MaxLength int
}

var _ LenientShrinkTargetRule = (*LenientShrinkTargetCodeLengthRule)(nil)

func (l *LenientShrinkTargetCodeLengthRule) Check(item *LenientShrinkTarget) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShrinkTargetCodePrefixRule struct {
	Prefix string
}

var _ LenientShrinkTargetRule = (*LenientShrinkTargetCodePrefixRule)(nil)

func (l *LenientShrinkTargetCodePrefixRule) Check(item *LenientShrinkTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientShrinkTargetRequiredContactEmailRule struct {
	Message string
}

var _ LenientShrinkTargetRule = (*LenientShrinkTargetRequiredContactEmailRule)(nil)

func (l *LenientShrinkTargetRequiredContactEmailRule) Check(item *LenientShrinkTarget) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientShrinkTargetValidator runs every rule of a lenient shrink target.
type LenientShrinkTargetValidator struct {
	Rules []LenientShrinkTargetRule
}

func (l *LenientShrinkTargetValidator) Validate(item *LenientShrinkTarget) []string {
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

func (l *LenientShrinkTargetValidator) RequireValid(item *LenientShrinkTarget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientShrinkTargetValidator) ValidateAll(items []*LenientShrinkTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientShrinkTargetValidator() *LenientShrinkTargetValidator {
	return &LenientShrinkTargetValidator{
		Rules: []LenientShrinkTargetRule{
			&LenientShrinkTargetSourceLengthRule{MaxLength: 16},
			&LenientShrinkTargetLabelLengthRule{MaxLength: 16},
			&LenientShrinkTargetRetriesRangeRule{Min: 120, Max: 86400},
			&LenientShrinkTargetCodeLengthRule{MaxLength: 32},
			&LenientShrinkTargetCodePrefixRule{Prefix: "X"},
			&LenientShrinkTargetRequiredContactEmailRule{Message: "lenient shrink target needs this field"},
		},
	}
}

// LenientShrinkTargetStore keeps lenient shrink targets by code.
type LenientShrinkTargetStore interface {
	Find(code string) (*LenientShrinkTarget, bool)
	Save(item *LenientShrinkTarget)
	Remove(code string) bool
	List() []*LenientShrinkTarget
}

// MemoryLenientShrinkTargetStore keeps records in memory, in the order they were first saved.
type MemoryLenientShrinkTargetStore struct {
	Items map[string]*LenientShrinkTarget
	Order []string
}

var _ LenientShrinkTargetStore = (*MemoryLenientShrinkTargetStore)(nil)

func (m *MemoryLenientShrinkTargetStore) Find(code string) (*LenientShrinkTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientShrinkTargetStore) Save(item *LenientShrinkTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientShrinkTargetStore) Remove(code string) bool {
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

func (m *MemoryLenientShrinkTargetStore) List() []*LenientShrinkTarget {
	out := []*LenientShrinkTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientShrinkTargetStore() LenientShrinkTargetStore {
	return &MemoryLenientShrinkTargetStore{Items: map[string]*LenientShrinkTarget{}, Order: []string{}}
}

// CachedLenientShrinkTargetStore serves reads from a short-lived cache in front of another store.
type CachedLenientShrinkTargetStore struct {
	Inner  LenientShrinkTargetStore
	Cache  *cache.TTLCache[*LenientShrinkTarget]
	Hits   int
	Misses int
}

var _ LenientShrinkTargetStore = (*CachedLenientShrinkTargetStore)(nil)

func (c *CachedLenientShrinkTargetStore) Find(code string) (*LenientShrinkTarget, bool) {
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

func (c *CachedLenientShrinkTargetStore) Save(item *LenientShrinkTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientShrinkTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientShrinkTargetStore) List() []*LenientShrinkTarget {
	return c.Inner.List()
}

func NewCachedLenientShrinkTargetStore(inner LenientShrinkTargetStore, ttl int, clockValue clock.Clock) LenientShrinkTargetStore {
	return &CachedLenientShrinkTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientShrinkTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientShrinkTargetQuery selects lenient shrink targets. Empty fields match all.
type LenientShrinkTargetQuery struct {
	Source     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (l *LenientShrinkTargetQuery) Matches(item *LenientShrinkTarget) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.Retries < l.MinRetries {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientShrinkTargetQuery) Apply(items []*LenientShrinkTarget) []*LenientShrinkTarget {
	matched := collections.Filter(items, func(candidate *LenientShrinkTarget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientShrinkTargets(store LenientShrinkTargetStore, query *LenientShrinkTargetQuery) []*LenientShrinkTarget {
	return query.Apply(store.List())
}

// LenientShrinkTargetFactor is one step of the lenient shrink target calculation.
type LenientShrinkTargetFactor interface {
	Describe() string
	Adjust(item *LenientShrinkTarget, value float64) float64
}

type RoundingLenientShrinkTargetAdjuster struct {
	Step float64
}

var _ LenientShrinkTargetFactor = (*RoundingLenientShrinkTargetAdjuster)(nil)

func (r *RoundingLenientShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientShrinkTargetAdjuster) Adjust(item *LenientShrinkTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredLenientShrinkTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientShrinkTargetFactor = (*TieredLenientShrinkTargetAdjuster)(nil)

func (tlsta *TieredLenientShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlsta.Bounds))
}

func (tlsta *TieredLenientShrinkTargetAdjuster) Adjust(item *LenientShrinkTarget, value float64) float64 {
	for index := range len(tlsta.Bounds) {
		if value <= tlsta.Bounds[index] && index < len(tlsta.Rates) {
			return value * tlsta.Rates[index]
		}
	}
	return value
}

type LenientShrinkTargetMarginOffsetAdjuster struct {
	Weight float64
}

var _ LenientShrinkTargetFactor = (*LenientShrinkTargetMarginOffsetAdjuster)(nil)

func (l *LenientShrinkTargetMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", l.Weight)
}

func (l *LenientShrinkTargetMarginOffsetAdjuster) Adjust(item *LenientShrinkTarget, value float64) float64 {
	return value + item.Margin*l.Weight
}

type CapLenientShrinkTargetAdjuster struct {
	Cap float64
}

var _ LenientShrinkTargetFactor = (*CapLenientShrinkTargetAdjuster)(nil)

func (c *CapLenientShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientShrinkTargetAdjuster) Adjust(item *LenientShrinkTarget, value float64) float64 {
	return min(value, c.Cap)
}

type SourceLenientShrinkTargetAdjuster struct {
	Factors map[string]float64
}

var _ LenientShrinkTargetFactor = (*SourceLenientShrinkTargetAdjuster)(nil)

func (s *SourceLenientShrinkTargetAdjuster) Describe() string {
	return "by source"
}

func (s *SourceLenientShrinkTargetAdjuster) Adjust(item *LenientShrinkTarget, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLenientShrinkTargetAdjuster struct {
	Minimum float64
}

var _ LenientShrinkTargetFactor = (*MinimumLenientShrinkTargetAdjuster)(nil)

func (m *MinimumLenientShrinkTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientShrinkTargetAdjuster) Adjust(item *LenientShrinkTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LenientShrinkTargetEngine runs the lenient shrink target steps in order and keeps a trace of each.
type LenientShrinkTargetEngine struct {
	Steps   []LenientShrinkTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientShrinkTargetEngine) Run(item *LenientShrinkTarget) float64 {
	current := item.WeightedLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientShrinkTargetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientShrinkTargetEngine) EvaluateAll(items []*LenientShrinkTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientShrinkTargetEngine() *LenientShrinkTargetEngine {
	return &LenientShrinkTargetEngine{
		Steps: []LenientShrinkTargetFactor{
			&RoundingLenientShrinkTargetAdjuster{Step: 0.1},
			&TieredLenientShrinkTargetAdjuster{
				Bounds: []float64{573.0, 2100.0, 3258.0},
				Rates:  []float64{1.01, 1.09, 1.11},
			},
			&LenientShrinkTargetMarginOffsetAdjuster{Weight: 1.82},
			&CapLenientShrinkTargetAdjuster{Cap: 15275.0},
			&SourceLenientShrinkTargetAdjuster{Factors: map[string]float64{"south": 1.09, "east": 1.21}},
			&MinimumLenientShrinkTargetAdjuster{Minimum: 48.2},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 73864.1,
	}
}

// LenientShrinkTargetView how screens and exports show a lenient shrink target.
type LenientShrinkTargetView struct {
	Code             string
	LabelText        string
	StartsAt         string
	Quantity         string
	Retries          string
	Margin           string
	ContactEmailText string
	SourceText       string
	StatusLabel      string
}

func ToLenientShrinkTargetView(item *LenientShrinkTarget) *LenientShrinkTargetView {
	return &LenientShrinkTargetView{
		Code:             item.Code,
		LabelText:        text.Truncate(item.Label, 40),
		StartsAt:         strconv.Itoa(item.StartsAt),
		Quantity:         strconv.Itoa(item.Quantity),
		Retries:          strconv.Itoa(item.Retries),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ContactEmailText: item.ContactEmail,
		SourceText:       text.Truncate(item.Source, 40),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLenientShrinkTargetViews(items []*LenientShrinkTarget) []*LenientShrinkTargetView {
	views := []*LenientShrinkTargetView{}
	for _, item := range items {
		views = append(views, ToLenientShrinkTargetView(item))
	}
	return views
}

func SumLenientShrinkTargetView(view *LenientShrinkTargetView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedQuantity) + float64(parsedRetries), nil
}

// LenientShrinkTargetReport totals of lenient shrink targets by source.
type LenientShrinkTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientShrinkTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientShrinkTargetReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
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

func BuildLenientShrinkTargetReport(title string, items []*LenientShrinkTarget, clockValue clock.Clock) *LenientShrinkTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &LenientShrinkTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientShrinkTargetCoordinator moves lenient shrink targets through their life cycle and keeps a journal of
// what it did.
type LenientShrinkTargetCoordinator struct {
	Store     LenientShrinkTargetStore
	Validator *LenientShrinkTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientShrinkTargetEngine
}

func (l *LenientShrinkTargetCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientShrinkTargetCoordinator) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient shrink target %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientShrinkTargetStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LenientShrinkTargetCoordinator) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient shrink target %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientShrinkTargetStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LenientShrinkTargetCoordinator) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient shrink target %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientShrinkTargetCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientShrinkTargetCoordinator(store LenientShrinkTargetStore, clockValue clock.Clock) *LenientShrinkTargetCoordinator {
	return &LenientShrinkTargetCoordinator{
		Store:     store,
		Validator: DefaultLenientShrinkTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientShrinkTargetEngine(),
	}
}

func LenientShrinkTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// LenientShrinkTargetBudgetFit counts how many amounts fit in a budget of 2987.0, in order.
func LenientShrinkTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2987.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
