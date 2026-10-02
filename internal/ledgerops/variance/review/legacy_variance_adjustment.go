package review

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyVarianceAdjustmentStatus where a legacy variance adjustment is in its life cycle.
type LegacyVarianceAdjustmentStatus string

const (
	LegacyVarianceAdjustmentStatusProposed  LegacyVarianceAdjustmentStatus = "proposed"
	LegacyVarianceAdjustmentStatusApproved  LegacyVarianceAdjustmentStatus = "approved"
	LegacyVarianceAdjustmentStatusRejected  LegacyVarianceAdjustmentStatus = "rejected"
	LegacyVarianceAdjustmentStatusWithdrawn LegacyVarianceAdjustmentStatus = "withdrawn"
)

// LegacyVarianceAdjustment is a legacy variance adjustment as the variance team keeps it.
type LegacyVarianceAdjustment struct {
	Code         string
	Title        string
	ReorderPoint int
	Minimum      float64
	SKU          string
	UnitPrice    float64
	Status       LegacyVarianceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyVarianceAdjustment) IsTerminal() bool {
	switch l.Status {
	case LegacyVarianceAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyVarianceAdjustment) CanMoveTo(next LegacyVarianceAdjustmentStatus) bool {
	switch l.Status {
	case LegacyVarianceAdjustmentStatusProposed:
		return next == LegacyVarianceAdjustmentStatusRejected
	case LegacyVarianceAdjustmentStatusApproved:
		switch next {
		case LegacyVarianceAdjustmentStatusWithdrawn:
			return true
		}
		return false
	case LegacyVarianceAdjustmentStatusRejected:
		return next == LegacyVarianceAdjustmentStatusWithdrawn
	}
	return false
}

func (l *LegacyVarianceAdjustment) MoveTo(next LegacyVarianceAdjustmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy variance adjustment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyVarianceAdjustment) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *LegacyVarianceAdjustment) ProjectedValue() float64 {
	return math.Round((l.Minimum-float64(l.ReorderPoint))*100) / 100
}

func (l *LegacyVarianceAdjustment) Copy() *LegacyVarianceAdjustment {
	return &LegacyVarianceAdjustment{
		Code:         l.Code,
		Title:        l.Title,
		ReorderPoint: l.ReorderPoint,
		Minimum:      l.Minimum,
		SKU:          l.SKU,
		UnitPrice:    l.UnitPrice,
		Status:       l.Status,
	}
}

func (l *LegacyVarianceAdjustment) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyVarianceAdjustment starts a legacy variance adjustment in status proposed.
func NewLegacyVarianceAdjustment(code string, title string) *LegacyVarianceAdjustment {
	return &LegacyVarianceAdjustment{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Minimum:      0.0,
		SKU:          "",
		UnitPrice:    0.0,
		Status:       LegacyVarianceAdjustmentStatusProposed,
	}
}

// LegacyVarianceAdjustmentRule is a rule a legacy variance adjustment must pass. Check returns its problems,
// or none.
type LegacyVarianceAdjustmentRule interface {
	Check(item *LegacyVarianceAdjustment) []string
}

type LegacyVarianceAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ LegacyVarianceAdjustmentRule = (*LegacyVarianceAdjustmentCodeLengthRule)(nil)

func (l *LegacyVarianceAdjustmentCodeLengthRule) Check(item *LegacyVarianceAdjustment) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyVarianceAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ LegacyVarianceAdjustmentRule = (*LegacyVarianceAdjustmentCodePrefixRule)(nil)

func (l *LegacyVarianceAdjustmentCodePrefixRule) Check(item *LegacyVarianceAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyVarianceAdjustmentRequiredCodeRule struct {
	Message string
}

var _ LegacyVarianceAdjustmentRule = (*LegacyVarianceAdjustmentRequiredCodeRule)(nil)

func (l *LegacyVarianceAdjustmentRequiredCodeRule) Check(item *LegacyVarianceAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyVarianceAdjustmentAllowedCodeRule struct {
	Allowed []string
}

var _ LegacyVarianceAdjustmentRule = (*LegacyVarianceAdjustmentAllowedCodeRule)(nil)

func (l *LegacyVarianceAdjustmentAllowedCodeRule) Check(item *LegacyVarianceAdjustment) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

// LegacyVarianceAdjustmentValidator runs every rule of a legacy variance adjustment.
type LegacyVarianceAdjustmentValidator struct {
	Rules []LegacyVarianceAdjustmentRule
}

func (l *LegacyVarianceAdjustmentValidator) Validate(item *LegacyVarianceAdjustment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyVarianceAdjustmentValidator) RequireValid(item *LegacyVarianceAdjustment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyVarianceAdjustmentValidator) ValidateAll(items []*LegacyVarianceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyVarianceAdjustmentValidator() *LegacyVarianceAdjustmentValidator {
	return &LegacyVarianceAdjustmentValidator{
		Rules: []LegacyVarianceAdjustmentRule{
			&LegacyVarianceAdjustmentCodeLengthRule{MaxLength: 86400},
			&LegacyVarianceAdjustmentCodePrefixRule{Prefix: "X"},
			&LegacyVarianceAdjustmentRequiredCodeRule{Message: "legacy variance adjustment needs this field"},
			&LegacyVarianceAdjustmentAllowedCodeRule{Allowed: []string{"strict", "legacy", "batched"}},
		},
	}
}

// LegacyVarianceAdjustmentStore keeps legacy variance adjustments by code.
type LegacyVarianceAdjustmentStore interface {
	Find(code string) (*LegacyVarianceAdjustment, bool)
	Save(item *LegacyVarianceAdjustment)
	Remove(code string) bool
	List() []*LegacyVarianceAdjustment
}

// MemoryLegacyVarianceAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryLegacyVarianceAdjustmentStore struct {
	Items map[string]*LegacyVarianceAdjustment
	Order []string
}

var _ LegacyVarianceAdjustmentStore = (*MemoryLegacyVarianceAdjustmentStore)(nil)

func (m *MemoryLegacyVarianceAdjustmentStore) Find(code string) (*LegacyVarianceAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyVarianceAdjustmentStore) Save(item *LegacyVarianceAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyVarianceAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryLegacyVarianceAdjustmentStore) List() []*LegacyVarianceAdjustment {
	out := []*LegacyVarianceAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyVarianceAdjustmentStore() LegacyVarianceAdjustmentStore {
	return &MemoryLegacyVarianceAdjustmentStore{
		Items: map[string]*LegacyVarianceAdjustment{},
		Order: []string{},
	}
}

// CachedLegacyVarianceAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedLegacyVarianceAdjustmentStore struct {
	Inner  LegacyVarianceAdjustmentStore
	Cache  *cache.TTLCache[*LegacyVarianceAdjustment]
	Hits   int
	Misses int
}

var _ LegacyVarianceAdjustmentStore = (*CachedLegacyVarianceAdjustmentStore)(nil)

func (c *CachedLegacyVarianceAdjustmentStore) Find(code string) (*LegacyVarianceAdjustment, bool) {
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

func (c *CachedLegacyVarianceAdjustmentStore) Save(item *LegacyVarianceAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyVarianceAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyVarianceAdjustmentStore) List() []*LegacyVarianceAdjustment {
	return c.Inner.List()
}

func NewCachedLegacyVarianceAdjustmentStore(inner LegacyVarianceAdjustmentStore, ttl int, clockValue clock.Clock) LegacyVarianceAdjustmentStore {
	return &CachedLegacyVarianceAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyVarianceAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyVarianceAdjustmentQuery selects legacy variance adjustments. Empty fields match all.
type LegacyVarianceAdjustmentQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (l *LegacyVarianceAdjustmentQuery) Matches(item *LegacyVarianceAdjustment) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.ReorderPoint < l.MinReorderPoint {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyVarianceAdjustmentQuery) Apply(items []*LegacyVarianceAdjustment) []*LegacyVarianceAdjustment {
	matched := collections.Filter(items, func(candidate *LegacyVarianceAdjustment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyVarianceAdjustments(store LegacyVarianceAdjustmentStore, query *LegacyVarianceAdjustmentQuery) []*LegacyVarianceAdjustment {
	return query.Apply(store.List())
}

// LegacyVarianceAdjustmentAdjuster is one step of the legacy variance adjustment calculation.
type LegacyVarianceAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *LegacyVarianceAdjustment, value float64) float64
}

type PercentLegacyVarianceAdjustmentAdjuster struct {
	Percent float64
}

var _ LegacyVarianceAdjustmentAdjuster = (*PercentLegacyVarianceAdjustmentAdjuster)(nil)

func (p *PercentLegacyVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyVarianceAdjustmentAdjuster) Adjust(item *LegacyVarianceAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleLegacyVarianceAdjustmentAdjuster struct {
	Factors map[string]float64
}

var _ LegacyVarianceAdjustmentAdjuster = (*TitleLegacyVarianceAdjustmentAdjuster)(nil)

func (tlvaa *TitleLegacyVarianceAdjustmentAdjuster) Describe() string {
	return "by title"
}

func (tlvaa *TitleLegacyVarianceAdjustmentAdjuster) Adjust(item *LegacyVarianceAdjustment, value float64) float64 {
	factor, ok := tlvaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLegacyVarianceAdjustmentAdjuster struct {
	Minimum float64
}

var _ LegacyVarianceAdjustmentAdjuster = (*MinimumLegacyVarianceAdjustmentAdjuster)(nil)

func (m *MinimumLegacyVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyVarianceAdjustmentAdjuster) Adjust(item *LegacyVarianceAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LegacyVarianceAdjustmentReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ LegacyVarianceAdjustmentAdjuster = (*LegacyVarianceAdjustmentReorderPointOffsetAdjuster)(nil)

func (l *LegacyVarianceAdjustmentReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", l.Weight)
}

func (l *LegacyVarianceAdjustmentReorderPointOffsetAdjuster) Adjust(item *LegacyVarianceAdjustment, value float64) float64 {
	return value + float64(item.ReorderPoint)*l.Weight
}

type FlaggedLegacyVarianceAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyVarianceAdjustmentAdjuster = (*FlaggedLegacyVarianceAdjustmentAdjuster)(nil)

func (f *FlaggedLegacyVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyVarianceAdjustmentAdjuster) Adjust(item *LegacyVarianceAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLegacyVarianceAdjustmentAdjuster struct {
	Cap float64
}

var _ LegacyVarianceAdjustmentAdjuster = (*CapLegacyVarianceAdjustmentAdjuster)(nil)

func (c *CapLegacyVarianceAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyVarianceAdjustmentAdjuster) Adjust(item *LegacyVarianceAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

// LegacyVarianceAdjustmentEngine runs the legacy variance adjustment steps in order and keeps a trace of
// each.
type LegacyVarianceAdjustmentEngine struct {
	Steps   []LegacyVarianceAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyVarianceAdjustmentEngine) Compute(item *LegacyVarianceAdjustment) float64 {
	current := item.ProjectedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyVarianceAdjustmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyVarianceAdjustmentEngine) EvaluateAll(items []*LegacyVarianceAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyVarianceAdjustmentEngine(flagsValue *flags.Registry) *LegacyVarianceAdjustmentEngine {
	return &LegacyVarianceAdjustmentEngine{
		Steps: []LegacyVarianceAdjustmentAdjuster{
			&PercentLegacyVarianceAdjustmentAdjuster{Percent: 18.6},
			&TitleLegacyVarianceAdjustmentAdjuster{Factors: map[string]float64{"south": 0.81, "central": 0.9}},
			&MinimumLegacyVarianceAdjustmentAdjuster{Minimum: 0.5},
			&LegacyVarianceAdjustmentReorderPointOffsetAdjuster{Weight: 1.34},
			&FlaggedLegacyVarianceAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-variance-adjustment-adaptive",
				Percent: -6.9,
			},
			&CapLegacyVarianceAdjustmentAdjuster{Cap: 24197.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 14215.7,
	}
}

// LegacyVarianceAdjustmentView how screens and exports show a legacy variance adjustment.
type LegacyVarianceAdjustmentView struct {
	CodeText     string
	Title        string
	ReorderPoint string
	Minimum      string
	SKU          string
	UnitPrice    string
	StatusLabel  string
}

func ToLegacyVarianceAdjustmentView(item *LegacyVarianceAdjustment) *LegacyVarianceAdjustmentView {
	return &LegacyVarianceAdjustmentView{
		CodeText:     text.Truncate(item.Code, 80),
		Title:        item.Title,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		SKU:          item.SKU,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyVarianceAdjustmentViews(items []*LegacyVarianceAdjustment) []*LegacyVarianceAdjustmentView {
	views := []*LegacyVarianceAdjustmentView{}
	for _, item := range items {
		views = append(views, ToLegacyVarianceAdjustmentView(item))
	}
	return views
}

func SumLegacyVarianceAdjustmentView(view *LegacyVarianceAdjustmentView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedReorderPoint) + parsedMinimum + parsedUnitPrice, nil
}

func MergeLegacyVarianceAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeLegacyVarianceAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeLegacyVarianceAdjustment() int {
	policy := retry.DefaultPolicy("legacy-variance-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyLegacyVarianceAdjustment names the band a legacy variance adjustment score falls in.
func ClassifyLegacyVarianceAdjustment(score float64) string {
	if score < 13.7 {
		return "high"
	}
	if score < 37.0 {
		return "medium"
	}
	return "elevated"
}
