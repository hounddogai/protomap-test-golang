package preferencemanifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientPreferenceBaselineStatus where a lenient preference baseline is in its life cycle.
type LenientPreferenceBaselineStatus string

const (
	LenientPreferenceBaselineStatusProposed  LenientPreferenceBaselineStatus = "proposed"
	LenientPreferenceBaselineStatusApproved  LenientPreferenceBaselineStatus = "approved"
	LenientPreferenceBaselineStatusRejected  LenientPreferenceBaselineStatus = "rejected"
	LenientPreferenceBaselineStatusWithdrawn LenientPreferenceBaselineStatus = "withdrawn"
)

// LenientPreferenceBaseline is one lenient preference baseline, with what the planners need to act on it.
type LenientPreferenceBaseline struct {
	Code      string
	Title     string
	OwnerID   string
	VendorID  string
	Ceiling   float64
	Capacity  int
	Rate      float64
	Threshold float64
	Budget    float64
	Amount    float64
	Status    LenientPreferenceBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPreferenceBaseline) IsTerminal() bool {
	switch l.Status {
	case LenientPreferenceBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (l *LenientPreferenceBaseline) CanMoveTo(next LenientPreferenceBaselineStatus) bool {
	switch l.Status {
	case LenientPreferenceBaselineStatusProposed:
		switch next {
		case LenientPreferenceBaselineStatusApproved, LenientPreferenceBaselineStatusWithdrawn:
			return true
		}
		return false
	case LenientPreferenceBaselineStatusApproved:
		return next == LenientPreferenceBaselineStatusRejected
	case LenientPreferenceBaselineStatusRejected:
		switch next {
		case LenientPreferenceBaselineStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LenientPreferenceBaseline) MoveTo(next LenientPreferenceBaselineStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient preference baseline %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientPreferenceBaseline) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LenientPreferenceBaseline) AdjustedExposure() float64 {
	return math.Round(l.Threshold*float64(l.Capacity)*100) / 100
}

func (l *LenientPreferenceBaseline) Copy() *LenientPreferenceBaseline {
	return &LenientPreferenceBaseline{
		Code:      l.Code,
		Title:     l.Title,
		OwnerID:   l.OwnerID,
		VendorID:  l.VendorID,
		Ceiling:   l.Ceiling,
		Capacity:  l.Capacity,
		Rate:      l.Rate,
		Threshold: l.Threshold,
		Budget:    l.Budget,
		Amount:    l.Amount,
		Status:    l.Status,
	}
}

func (l *LenientPreferenceBaseline) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLenientPreferenceBaseline starts a lenient preference baseline in status proposed.
func NewLenientPreferenceBaseline(code string, title string) *LenientPreferenceBaseline {
	return &LenientPreferenceBaseline{
		Code:      code,
		Title:     title,
		OwnerID:   "",
		VendorID:  "",
		Ceiling:   0.0,
		Capacity:  0,
		Rate:      0.0,
		Threshold: 0.0,
		Budget:    0.0,
		Amount:    0.0,
		Status:    LenientPreferenceBaselineStatusProposed,
	}
}

// LenientPreferenceBaselineRule is a rule a lenient preference baseline must pass. Check returns its
// problems, or none.
type LenientPreferenceBaselineRule interface {
	Check(item *LenientPreferenceBaseline) []string
}

type LenientPreferenceBaselineCodePrefixRule struct {
	Prefix string
}

var _ LenientPreferenceBaselineRule = (*LenientPreferenceBaselineCodePrefixRule)(nil)

func (l *LenientPreferenceBaselineCodePrefixRule) Check(item *LenientPreferenceBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientPreferenceBaselineAllowedVendorIDRule struct {
	Allowed []string
}

var _ LenientPreferenceBaselineRule = (*LenientPreferenceBaselineAllowedVendorIDRule)(nil)

func (l *LenientPreferenceBaselineAllowedVendorIDRule) Check(item *LenientPreferenceBaseline) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is duplicated", item.VendorID)}
	}
	return []string{}
}

type LenientPreferenceBaselineRequiredCodeRule struct {
	Message string
}

var _ LenientPreferenceBaselineRule = (*LenientPreferenceBaselineRequiredCodeRule)(nil)

func (l *LenientPreferenceBaselineRequiredCodeRule) Check(item *LenientPreferenceBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientPreferenceBaselineValidator runs every rule of a lenient preference baseline.
type LenientPreferenceBaselineValidator struct {
	Rules []LenientPreferenceBaselineRule
}

func (l *LenientPreferenceBaselineValidator) Validate(item *LenientPreferenceBaseline) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientPreferenceBaselineValidator) RequireValid(item *LenientPreferenceBaseline) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPreferenceBaselineValidator) ValidateAll(items []*LenientPreferenceBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPreferenceBaselineValidator() *LenientPreferenceBaselineValidator {
	return &LenientPreferenceBaselineValidator{
		Rules: []LenientPreferenceBaselineRule{
			&LenientPreferenceBaselineCodePrefixRule{Prefix: "ACM"},
			&LenientPreferenceBaselineAllowedVendorIDRule{Allowed: []string{"weighted", "seasonal"}},
			&LenientPreferenceBaselineRequiredCodeRule{Message: "lenient preference baseline needs a value"},
		},
	}
}

// LenientPreferenceBaselineStore keeps lenient preference baselines by code.
type LenientPreferenceBaselineStore interface {
	Find(code string) (*LenientPreferenceBaseline, bool)
	Save(item *LenientPreferenceBaseline)
	Remove(code string) bool
	List() []*LenientPreferenceBaseline
}

// MemoryLenientPreferenceBaselineStore keeps records in memory, in the order they were first saved.
type MemoryLenientPreferenceBaselineStore struct {
	Items map[string]*LenientPreferenceBaseline
	Order []string
}

var _ LenientPreferenceBaselineStore = (*MemoryLenientPreferenceBaselineStore)(nil)

func (m *MemoryLenientPreferenceBaselineStore) Find(code string) (*LenientPreferenceBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPreferenceBaselineStore) Save(item *LenientPreferenceBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPreferenceBaselineStore) Remove(code string) bool {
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

func (m *MemoryLenientPreferenceBaselineStore) List() []*LenientPreferenceBaseline {
	out := []*LenientPreferenceBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPreferenceBaselineStore() LenientPreferenceBaselineStore {
	return &MemoryLenientPreferenceBaselineStore{
		Items: map[string]*LenientPreferenceBaseline{},
		Order: []string{},
	}
}

// CachedLenientPreferenceBaselineStore serves reads from a short-lived cache in front of another store.
type CachedLenientPreferenceBaselineStore struct {
	Inner  LenientPreferenceBaselineStore
	Cache  *cache.TTLCache[*LenientPreferenceBaseline]
	Hits   int
	Misses int
}

var _ LenientPreferenceBaselineStore = (*CachedLenientPreferenceBaselineStore)(nil)

func (c *CachedLenientPreferenceBaselineStore) Find(code string) (*LenientPreferenceBaseline, bool) {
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

func (c *CachedLenientPreferenceBaselineStore) Save(item *LenientPreferenceBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPreferenceBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPreferenceBaselineStore) List() []*LenientPreferenceBaseline {
	return c.Inner.List()
}

func NewCachedLenientPreferenceBaselineStore(inner LenientPreferenceBaselineStore, ttl int, clockValue clock.Clock) LenientPreferenceBaselineStore {
	return &CachedLenientPreferenceBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPreferenceBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPreferenceBaselineQuery selects lenient preference baselines. Empty fields match all.
type LenientPreferenceBaselineQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (l *LenientPreferenceBaselineQuery) Matches(item *LenientPreferenceBaseline) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Capacity < l.MinCapacity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPreferenceBaselineQuery) Apply(items []*LenientPreferenceBaseline) []*LenientPreferenceBaseline {
	matched := collections.Filter(items, func(candidate *LenientPreferenceBaseline) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPreferenceBaselines(store LenientPreferenceBaselineStore, query *LenientPreferenceBaselineQuery) []*LenientPreferenceBaseline {
	return query.Apply(store.List())
}

// LenientPreferenceBaselineStep is one step of the lenient preference baseline calculation.
type LenientPreferenceBaselineStep interface {
	Describe() string
	Adjust(item *LenientPreferenceBaseline, value float64) float64
}

type LenientPreferenceBaselineCeilingOffsetAdjuster struct {
	Weight float64
}

var _ LenientPreferenceBaselineStep = (*LenientPreferenceBaselineCeilingOffsetAdjuster)(nil)

func (l *LenientPreferenceBaselineCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", l.Weight)
}

func (l *LenientPreferenceBaselineCeilingOffsetAdjuster) Adjust(item *LenientPreferenceBaseline, value float64) float64 {
	return value + item.Ceiling*l.Weight
}

type PercentLenientPreferenceBaselineAdjuster struct {
	Percent float64
}

var _ LenientPreferenceBaselineStep = (*PercentLenientPreferenceBaselineAdjuster)(nil)

func (p *PercentLenientPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientPreferenceBaselineAdjuster) Adjust(item *LenientPreferenceBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredLenientPreferenceBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientPreferenceBaselineStep = (*TieredLenientPreferenceBaselineAdjuster)(nil)

func (tlpba *TieredLenientPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlpba.Bounds))
}

func (tlpba *TieredLenientPreferenceBaselineAdjuster) Adjust(item *LenientPreferenceBaseline, value float64) float64 {
	for index := range len(tlpba.Bounds) {
		if value <= tlpba.Bounds[index] && index < len(tlpba.Rates) {
			return value * tlpba.Rates[index]
		}
	}
	return value
}

type TitleLenientPreferenceBaselineAdjuster struct {
	Factors map[string]float64
}

var _ LenientPreferenceBaselineStep = (*TitleLenientPreferenceBaselineAdjuster)(nil)

func (tlpba *TitleLenientPreferenceBaselineAdjuster) Describe() string {
	return "by title"
}

func (tlpba *TitleLenientPreferenceBaselineAdjuster) Adjust(item *LenientPreferenceBaseline, value float64) float64 {
	factor, ok := tlpba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LenientPreferenceBaselineEngine runs the lenient preference baseline steps in order and keeps a trace of
// each.
type LenientPreferenceBaselineEngine struct {
	Steps   []LenientPreferenceBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPreferenceBaselineEngine) Run(item *LenientPreferenceBaseline) float64 {
	current := item.AdjustedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientPreferenceBaselineEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPreferenceBaselineEngine) EvaluateAll(items []*LenientPreferenceBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientPreferenceBaselineEngine() *LenientPreferenceBaselineEngine {
	return &LenientPreferenceBaselineEngine{
		Steps: []LenientPreferenceBaselineStep{
			&LenientPreferenceBaselineCeilingOffsetAdjuster{Weight: 0.98},
			&PercentLenientPreferenceBaselineAdjuster{Percent: 9.5},
			&TieredLenientPreferenceBaselineAdjuster{
				Bounds: []float64{2129.0, 4910.0, 6981.0},
				Rates:  []float64{0.93, 0.98, 1.12},
			},
			&TitleLenientPreferenceBaselineAdjuster{
				Factors: map[string]float64{"online": 0.77, "west": 1.15, "north": 1.24},
			},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 45784.4,
	}
}

// LenientPreferenceBaselineView how screens and exports show a lenient preference baseline.
type LenientPreferenceBaselineView struct {
	CodeText     string
	TitleText    string
	OwnerID      string
	VendorIDText string
	CeilingText  string
	Capacity     string
	RateText     string
	Threshold    string
	BudgetText   string
	Amount       string
	StatusLabel  string
}

func ToLenientPreferenceBaselineView(item *LenientPreferenceBaseline) *LenientPreferenceBaselineView {
	return &LenientPreferenceBaselineView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		OwnerID:      text.Truncate(item.OwnerID, 40),
		VendorIDText: item.VendorID,
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Capacity:     strconv.Itoa(item.Capacity),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPreferenceBaselineViews(items []*LenientPreferenceBaseline) []*LenientPreferenceBaselineView {
	views := []*LenientPreferenceBaselineView{}
	for _, item := range items {
		views = append(views, ToLenientPreferenceBaselineView(item))
	}
	return views
}

func SumLenientPreferenceBaselineView(view *LenientPreferenceBaselineView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedCeiling + float64(parsedCapacity) + parsedRate, nil
}

// LenientPreferenceBaselineService moves lenient preference baselines through their life cycle and keeps a
// journal of what it did.
type LenientPreferenceBaselineService struct {
	Store     LenientPreferenceBaselineStore
	Validator *LenientPreferenceBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientPreferenceBaselineEngine
}

func (l *LenientPreferenceBaselineService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientPreferenceBaselineService) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient preference baseline %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientPreferenceBaselineStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LenientPreferenceBaselineService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient preference baseline %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientPreferenceBaselineStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LenientPreferenceBaselineService) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient preference baseline %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientPreferenceBaselineService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLenientPreferenceBaselineService(store LenientPreferenceBaselineStore, clockValue clock.Clock) *LenientPreferenceBaselineService {
	return &LenientPreferenceBaselineService{
		Store:     store,
		Validator: DefaultLenientPreferenceBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientPreferenceBaselineEngine(),
	}
}

func LenientPreferenceBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeLenientPreferenceBaselineCode puts a lenient preference baseline code in its canonical LPB- form.
func NormalizeLenientPreferenceBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LPB-") {
		return clean
	}
	return fmt.Sprintf("LPB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// LenientPreferenceBaselineBudgetFit counts how many amounts fit in a budget of 22655.0, in order.
func LenientPreferenceBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22655.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeLenientPreferenceBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
