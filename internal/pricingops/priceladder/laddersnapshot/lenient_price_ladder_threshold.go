package laddersnapshot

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

// LenientPriceLadderThresholdStatus where a lenient price ladder threshold is in its life cycle.
type LenientPriceLadderThresholdStatus string

const (
	LenientPriceLadderThresholdStatusProposed  LenientPriceLadderThresholdStatus = "proposed"
	LenientPriceLadderThresholdStatusApproved  LenientPriceLadderThresholdStatus = "approved"
	LenientPriceLadderThresholdStatusRejected  LenientPriceLadderThresholdStatus = "rejected"
	LenientPriceLadderThresholdStatusWithdrawn LenientPriceLadderThresholdStatus = "withdrawn"
)

// LenientPriceLadderThreshold is one lenient price ladder threshold, with what the planners need to act on
// it.
type LenientPriceLadderThreshold struct {
	Code      string
	Name      string
	Version   int
	Notes     string
	ListPrice float64
	Unit      string
	ShelfCode string
	Threshold float64
	Status    LenientPriceLadderThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPriceLadderThreshold) IsTerminal() bool {
	switch l.Status {
	case LenientPriceLadderThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (l *LenientPriceLadderThreshold) CanMoveTo(next LenientPriceLadderThresholdStatus) bool {
	switch l.Status {
	case LenientPriceLadderThresholdStatusProposed:
		return next == LenientPriceLadderThresholdStatusRejected
	case LenientPriceLadderThresholdStatusApproved:
		return next == LenientPriceLadderThresholdStatusWithdrawn
	case LenientPriceLadderThresholdStatusRejected:
		return next == LenientPriceLadderThresholdStatusWithdrawn
	}
	return false
}

func (l *LenientPriceLadderThreshold) MoveTo(next LenientPriceLadderThresholdStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient price ladder threshold %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Version += 1
	return nil
}

func (l *LenientPriceLadderThreshold) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LenientPriceLadderThreshold) EffectiveLoad() float64 {
	return math.Round(float64(l.Version)*l.ListPrice*100) / 100
}

func (l *LenientPriceLadderThreshold) Copy() *LenientPriceLadderThreshold {
	return &LenientPriceLadderThreshold{
		Code:      l.Code,
		Name:      l.Name,
		Version:   l.Version,
		Notes:     l.Notes,
		ListPrice: l.ListPrice,
		Unit:      l.Unit,
		ShelfCode: l.ShelfCode,
		Threshold: l.Threshold,
		Status:    l.Status,
	}
}

func (l *LenientPriceLadderThreshold) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLenientPriceLadderThreshold starts a lenient price ladder threshold in status proposed.
func NewLenientPriceLadderThreshold(code string, name string) *LenientPriceLadderThreshold {
	return &LenientPriceLadderThreshold{
		Code:      code,
		Name:      name,
		Version:   0,
		Notes:     "",
		ListPrice: 0.0,
		Unit:      "",
		ShelfCode: "",
		Threshold: 0.0,
		Status:    LenientPriceLadderThresholdStatusProposed,
	}
}

// LenientPriceLadderThresholdRule is a rule a lenient price ladder threshold must pass. Check returns its
// problems, or none.
type LenientPriceLadderThresholdRule interface {
	Check(item *LenientPriceLadderThreshold) []string
}

type LenientPriceLadderThresholdRequiredUnitRule struct {
	Message string
}

var _ LenientPriceLadderThresholdRule = (*LenientPriceLadderThresholdRequiredUnitRule)(nil)

func (l *LenientPriceLadderThresholdRequiredUnitRule) Check(item *LenientPriceLadderThreshold) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceLadderThresholdNotesLengthRule struct {
	MaxLength int
}

var _ LenientPriceLadderThresholdRule = (*LenientPriceLadderThresholdNotesLengthRule)(nil)

func (l *LenientPriceLadderThresholdNotesLengthRule) Check(item *LenientPriceLadderThreshold) []string {
	size := len(item.Notes)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientPriceLadderThresholdVersionRangeRule struct {
	Min int
	Max int
}

var _ LenientPriceLadderThresholdRule = (*LenientPriceLadderThresholdVersionRangeRule)(nil)

func (l *LenientPriceLadderThresholdVersionRangeRule) Check(item *LenientPriceLadderThreshold) []string {
	value := item.Version
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, l.Max))
	}
	return problems
}

type LenientPriceLadderThresholdRequiredCodeRule struct {
	Message string
}

var _ LenientPriceLadderThresholdRule = (*LenientPriceLadderThresholdRequiredCodeRule)(nil)

func (l *LenientPriceLadderThresholdRequiredCodeRule) Check(item *LenientPriceLadderThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceLadderThresholdThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPriceLadderThresholdRule = (*LenientPriceLadderThresholdThresholdRangeRule)(nil)

func (l *LenientPriceLadderThresholdThresholdRangeRule) Check(item *LenientPriceLadderThreshold) []string {
	value := item.Threshold
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, l.Max))
	}
	return problems
}

type LenientPriceLadderThresholdRequiredNameRule struct {
	Message string
}

var _ LenientPriceLadderThresholdRule = (*LenientPriceLadderThresholdRequiredNameRule)(nil)

func (l *LenientPriceLadderThresholdRequiredNameRule) Check(item *LenientPriceLadderThreshold) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientPriceLadderThresholdValidator runs every rule of a lenient price ladder threshold.
type LenientPriceLadderThresholdValidator struct {
	Rules []LenientPriceLadderThresholdRule
}

func (l *LenientPriceLadderThresholdValidator) Validate(item *LenientPriceLadderThreshold) []string {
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

func (l *LenientPriceLadderThresholdValidator) RequireValid(item *LenientPriceLadderThreshold) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPriceLadderThresholdValidator) ValidateAll(items []*LenientPriceLadderThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPriceLadderThresholdValidator() *LenientPriceLadderThresholdValidator {
	return &LenientPriceLadderThresholdValidator{
		Rules: []LenientPriceLadderThresholdRule{
			&LenientPriceLadderThresholdRequiredUnitRule{
				Message: "lenient price ladder threshold needs an entry",
			},
			&LenientPriceLadderThresholdNotesLengthRule{MaxLength: 32},
			&LenientPriceLadderThresholdVersionRangeRule{Min: 120, Max: 3600},
			&LenientPriceLadderThresholdRequiredCodeRule{
				Message: "lenient price ladder threshold needs an entry",
			},
			&LenientPriceLadderThresholdThresholdRangeRule{Min: 6.7, Max: 849.8},
			&LenientPriceLadderThresholdRequiredNameRule{
				Message: "lenient price ladder threshold needs a value",
			},
		},
	}
}

// LenientPriceLadderThresholdStore keeps lenient price ladder thresholds by code.
type LenientPriceLadderThresholdStore interface {
	Find(code string) (*LenientPriceLadderThreshold, bool)
	Save(item *LenientPriceLadderThreshold)
	Remove(code string) bool
	List() []*LenientPriceLadderThreshold
}

// MemoryLenientPriceLadderThresholdStore keeps records in memory, in the order they were first saved.
type MemoryLenientPriceLadderThresholdStore struct {
	Items map[string]*LenientPriceLadderThreshold
	Order []string
}

var _ LenientPriceLadderThresholdStore = (*MemoryLenientPriceLadderThresholdStore)(nil)

func (m *MemoryLenientPriceLadderThresholdStore) Find(code string) (*LenientPriceLadderThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPriceLadderThresholdStore) Save(item *LenientPriceLadderThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPriceLadderThresholdStore) Remove(code string) bool {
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

func (m *MemoryLenientPriceLadderThresholdStore) List() []*LenientPriceLadderThreshold {
	out := []*LenientPriceLadderThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPriceLadderThresholdStore() LenientPriceLadderThresholdStore {
	return &MemoryLenientPriceLadderThresholdStore{
		Items: map[string]*LenientPriceLadderThreshold{},
		Order: []string{},
	}
}

// CachedLenientPriceLadderThresholdStore serves reads from a short-lived cache in front of another store.
type CachedLenientPriceLadderThresholdStore struct {
	Inner  LenientPriceLadderThresholdStore
	Cache  *cache.TTLCache[*LenientPriceLadderThreshold]
	Hits   int
	Misses int
}

var _ LenientPriceLadderThresholdStore = (*CachedLenientPriceLadderThresholdStore)(nil)

func (c *CachedLenientPriceLadderThresholdStore) Find(code string) (*LenientPriceLadderThreshold, bool) {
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

func (c *CachedLenientPriceLadderThresholdStore) Save(item *LenientPriceLadderThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPriceLadderThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPriceLadderThresholdStore) List() []*LenientPriceLadderThreshold {
	return c.Inner.List()
}

func NewCachedLenientPriceLadderThresholdStore(inner LenientPriceLadderThresholdStore, ttl int, clockValue clock.Clock) LenientPriceLadderThresholdStore {
	return &CachedLenientPriceLadderThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPriceLadderThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPriceLadderThresholdQuery selects lenient price ladder thresholds. Empty fields match all.
type LenientPriceLadderThresholdQuery struct {
	Unit         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *LenientPriceLadderThresholdQuery) Matches(item *LenientPriceLadderThreshold) bool {
	if l.Unit != "" && text.Normalize(item.Unit) != text.Normalize(l.Unit) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPriceLadderThresholdQuery) Apply(items []*LenientPriceLadderThreshold) []*LenientPriceLadderThreshold {
	matched := collections.Filter(items, func(candidate *LenientPriceLadderThreshold) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPriceLadderThresholds(store LenientPriceLadderThresholdStore, query *LenientPriceLadderThresholdQuery) []*LenientPriceLadderThreshold {
	return query.Apply(store.List())
}

// LenientPriceLadderThresholdModifier is one step of the lenient price ladder threshold calculation.
type LenientPriceLadderThresholdModifier interface {
	Describe() string
	Adjust(item *LenientPriceLadderThreshold, value float64) float64
}

type LenientPriceLadderThresholdThresholdOffsetAdjuster struct {
	Weight float64
}

var _ LenientPriceLadderThresholdModifier = (*LenientPriceLadderThresholdThresholdOffsetAdjuster)(nil)

func (l *LenientPriceLadderThresholdThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", l.Weight)
}

func (l *LenientPriceLadderThresholdThresholdOffsetAdjuster) Adjust(item *LenientPriceLadderThreshold, value float64) float64 {
	return value + item.Threshold*l.Weight
}

type PercentLenientPriceLadderThresholdAdjuster struct {
	Percent float64
}

var _ LenientPriceLadderThresholdModifier = (*PercentLenientPriceLadderThresholdAdjuster)(nil)

func (p *PercentLenientPriceLadderThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientPriceLadderThresholdAdjuster) Adjust(item *LenientPriceLadderThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type UnitLenientPriceLadderThresholdAdjuster struct {
	Factors map[string]float64
}

var _ LenientPriceLadderThresholdModifier = (*UnitLenientPriceLadderThresholdAdjuster)(nil)

func (u *UnitLenientPriceLadderThresholdAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitLenientPriceLadderThresholdAdjuster) Adjust(item *LenientPriceLadderThreshold, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingLenientPriceLadderThresholdAdjuster struct {
	Step float64
}

var _ LenientPriceLadderThresholdModifier = (*RoundingLenientPriceLadderThresholdAdjuster)(nil)

func (r *RoundingLenientPriceLadderThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientPriceLadderThresholdAdjuster) Adjust(item *LenientPriceLadderThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LenientPriceLadderThresholdEngine runs the lenient price ladder threshold steps in order and keeps a trace
// of each.
type LenientPriceLadderThresholdEngine struct {
	Steps   []LenientPriceLadderThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPriceLadderThresholdEngine) Price(item *LenientPriceLadderThreshold) float64 {
	current := item.EffectiveLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientPriceLadderThresholdEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPriceLadderThresholdEngine) EvaluateAll(items []*LenientPriceLadderThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientPriceLadderThresholdEngine() *LenientPriceLadderThresholdEngine {
	return &LenientPriceLadderThresholdEngine{
		Steps: []LenientPriceLadderThresholdModifier{
			&LenientPriceLadderThresholdThresholdOffsetAdjuster{Weight: 0.02},
			&PercentLenientPriceLadderThresholdAdjuster{Percent: 7.6},
			&UnitLenientPriceLadderThresholdAdjuster{Factors: map[string]float64{"west": 0.78}},
			&RoundingLenientPriceLadderThresholdAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 92718.6,
	}
}

// LenientPriceLadderThresholdView how screens and exports show a lenient price ladder threshold.
type LenientPriceLadderThresholdView struct {
	Code          string
	Name          string
	VersionText   string
	NotesText     string
	ListPriceText string
	Unit          string
	ShelfCode     string
	Threshold     string
	StatusLabel   string
}

func ToLenientPriceLadderThresholdView(item *LenientPriceLadderThreshold) *LenientPriceLadderThresholdView {
	return &LenientPriceLadderThresholdView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 64),
		VersionText:   strconv.Itoa(item.Version),
		NotesText:     item.Notes,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Unit:          text.Truncate(item.Unit, 120),
		ShelfCode:     item.ShelfCode,
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPriceLadderThresholdViews(items []*LenientPriceLadderThreshold) []*LenientPriceLadderThresholdView {
	views := []*LenientPriceLadderThresholdView{}
	for _, item := range items {
		views = append(views, ToLenientPriceLadderThresholdView(item))
	}
	return views
}

func SumLenientPriceLadderThresholdView(view *LenientPriceLadderThresholdView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedVersion) + parsedListPrice + parsedThreshold, nil
}

// NormalizeLenientPriceLadderThresholdCode puts a lenient price ladder threshold code in its canonical LPLT-
// form.
func NormalizeLenientPriceLadderThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LPLT-") {
		return clean
	}
	return fmt.Sprintf("LPLT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyLenientPriceLadderThreshold names the band a lenient price ladder threshold score falls in.
func ClassifyLenientPriceLadderThreshold(score float64) string {
	if score < 66.2 {
		return "critical"
	}
	if score < 92.5 {
		return "elevated"
	}
	return "low"
}
