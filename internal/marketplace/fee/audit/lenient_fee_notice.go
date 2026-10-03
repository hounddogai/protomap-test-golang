package audit

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientFeeNoticeStatus where a lenient fee notice is in its life cycle.
type LenientFeeNoticeStatus string

const (
	LenientFeeNoticeStatusIdle     LenientFeeNoticeStatus = "idle"
	LenientFeeNoticeStatusWarming  LenientFeeNoticeStatus = "warming"
	LenientFeeNoticeStatusReady    LenientFeeNoticeStatus = "ready"
	LenientFeeNoticeStatusDraining LenientFeeNoticeStatus = "draining"
	LenientFeeNoticeStatusStopped  LenientFeeNoticeStatus = "stopped"
)

// LenientFeeNotice is one lenient fee notice, with what the planners need to act on it.
type LenientFeeNotice struct {
	Code     string
	Name     string
	Checksum string
	Minimum  float64
	Notes    string
	Status   LenientFeeNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientFeeNotice) IsTerminal() bool {
	switch l.Status {
	case LenientFeeNoticeStatusStopped:
		return true
	}
	return false
}

func (l *LenientFeeNotice) CanMoveTo(next LenientFeeNoticeStatus) bool {
	switch l.Status {
	case LenientFeeNoticeStatusIdle:
		switch next {
		case LenientFeeNoticeStatusWarming, LenientFeeNoticeStatusStopped:
			return true
		}
		return false
	case LenientFeeNoticeStatusWarming:
		return next == LenientFeeNoticeStatusReady
	case LenientFeeNoticeStatusReady:
		switch next {
		case LenientFeeNoticeStatusStopped:
			return true
		}
		return false
	case LenientFeeNoticeStatusDraining:
		switch next {
		case LenientFeeNoticeStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (l *LenientFeeNotice) MoveTo(next LenientFeeNoticeStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient fee notice %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientFeeNotice) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LenientFeeNotice) MeasuredValue() float64 {
	return l.Minimum
}

func (l *LenientFeeNotice) Copy() *LenientFeeNotice {
	return &LenientFeeNotice{
		Code:     l.Code,
		Name:     l.Name,
		Checksum: l.Checksum,
		Minimum:  l.Minimum,
		Notes:    l.Notes,
		Status:   l.Status,
	}
}

func (l *LenientFeeNotice) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientFeeNotice starts a lenient fee notice in status idle.
func NewLenientFeeNotice(code string, name string) *LenientFeeNotice {
	return &LenientFeeNotice{
		Code:     code,
		Name:     name,
		Checksum: "",
		Minimum:  0.0,
		Notes:    "",
		Status:   LenientFeeNoticeStatusIdle,
	}
}

// LenientFeeNoticeRule is a rule a lenient fee notice must pass. Check returns its problems, or none.
type LenientFeeNoticeRule interface {
	Check(item *LenientFeeNotice) []string
}

type LenientFeeNoticeRequiredChecksumRule struct {
	Message string
}

var _ LenientFeeNoticeRule = (*LenientFeeNoticeRequiredChecksumRule)(nil)

func (l *LenientFeeNoticeRequiredChecksumRule) Check(item *LenientFeeNotice) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientFeeNoticeNameLengthRule struct {
	MaxLength int
}

var _ LenientFeeNoticeRule = (*LenientFeeNoticeNameLengthRule)(nil)

func (l *LenientFeeNoticeNameLengthRule) Check(item *LenientFeeNotice) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientFeeNoticeAllowedChecksumRule struct {
	Allowed []string
}

var _ LenientFeeNoticeRule = (*LenientFeeNoticeAllowedChecksumRule)(nil)

func (l *LenientFeeNoticeAllowedChecksumRule) Check(item *LenientFeeNotice) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is not allowed", item.Checksum)}
	}
	return []string{}
}

type LenientFeeNoticeRequiredCodeRule struct {
	Message string
}

var _ LenientFeeNoticeRule = (*LenientFeeNoticeRequiredCodeRule)(nil)

func (l *LenientFeeNoticeRequiredCodeRule) Check(item *LenientFeeNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientFeeNoticeMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ LenientFeeNoticeRule = (*LenientFeeNoticeMinimumRangeRule)(nil)

func (l *LenientFeeNoticeMinimumRangeRule) Check(item *LenientFeeNotice) []string {
	value := item.Minimum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientFeeNoticeValidator runs every rule of a lenient fee notice.
type LenientFeeNoticeValidator struct {
	Rules []LenientFeeNoticeRule
}

func (l *LenientFeeNoticeValidator) Validate(item *LenientFeeNotice) []string {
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

func (l *LenientFeeNoticeValidator) RequireValid(item *LenientFeeNotice) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientFeeNoticeValidator) ValidateAll(items []*LenientFeeNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientFeeNoticeValidator() *LenientFeeNoticeValidator {
	return &LenientFeeNoticeValidator{
		Rules: []LenientFeeNoticeRule{
			&LenientFeeNoticeRequiredChecksumRule{Message: "lenient fee notice needs an entry"},
			&LenientFeeNoticeNameLengthRule{MaxLength: 64},
			&LenientFeeNoticeAllowedChecksumRule{Allowed: []string{"legacy", "strict"}},
			&LenientFeeNoticeRequiredCodeRule{Message: "lenient fee notice needs an entry"},
			&LenientFeeNoticeMinimumRangeRule{Min: 4.8, Max: 1794.4},
		},
	}
}

// LenientFeeNoticeStore keeps lenient fee notices by code.
type LenientFeeNoticeStore interface {
	Find(code string) (*LenientFeeNotice, bool)
	Save(item *LenientFeeNotice)
	Remove(code string) bool
	List() []*LenientFeeNotice
}

// MemoryLenientFeeNoticeStore keeps records in memory, in the order they were first saved.
type MemoryLenientFeeNoticeStore struct {
	Items map[string]*LenientFeeNotice
	Order []string
}

var _ LenientFeeNoticeStore = (*MemoryLenientFeeNoticeStore)(nil)

func (m *MemoryLenientFeeNoticeStore) Find(code string) (*LenientFeeNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientFeeNoticeStore) Save(item *LenientFeeNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientFeeNoticeStore) Remove(code string) bool {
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

func (m *MemoryLenientFeeNoticeStore) List() []*LenientFeeNotice {
	out := []*LenientFeeNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientFeeNoticeStore() LenientFeeNoticeStore {
	return &MemoryLenientFeeNoticeStore{Items: map[string]*LenientFeeNotice{}, Order: []string{}}
}

// CachedLenientFeeNoticeStore serves reads from a short-lived cache in front of another store.
type CachedLenientFeeNoticeStore struct {
	Inner  LenientFeeNoticeStore
	Cache  *cache.TTLCache[*LenientFeeNotice]
	Hits   int
	Misses int
}

var _ LenientFeeNoticeStore = (*CachedLenientFeeNoticeStore)(nil)

func (c *CachedLenientFeeNoticeStore) Find(code string) (*LenientFeeNotice, bool) {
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

func (c *CachedLenientFeeNoticeStore) Save(item *LenientFeeNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientFeeNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientFeeNoticeStore) List() []*LenientFeeNotice {
	return c.Inner.List()
}

func NewCachedLenientFeeNoticeStore(inner LenientFeeNoticeStore, ttl int, clockValue clock.Clock) LenientFeeNoticeStore {
	return &CachedLenientFeeNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientFeeNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientFeeNoticeQuery selects lenient fee notices. Empty fields match all.
type LenientFeeNoticeQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (l *LenientFeeNoticeQuery) Matches(item *LenientFeeNotice) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Minimum < l.MinMinimum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientFeeNoticeQuery) Apply(items []*LenientFeeNotice) []*LenientFeeNotice {
	matched := collections.Filter(items, func(candidate *LenientFeeNotice) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientFeeNotices(store LenientFeeNoticeStore, query *LenientFeeNoticeQuery) []*LenientFeeNotice {
	return query.Apply(store.List())
}

// LenientFeeNoticeStep is one step of the lenient fee notice calculation.
type LenientFeeNoticeStep interface {
	Describe() string
	Adjust(item *LenientFeeNotice, value float64) float64
}

type TieredLenientFeeNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientFeeNoticeStep = (*TieredLenientFeeNoticeAdjuster)(nil)

func (tlfna *TieredLenientFeeNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlfna.Bounds))
}

func (tlfna *TieredLenientFeeNoticeAdjuster) Adjust(item *LenientFeeNotice, value float64) float64 {
	for index := range len(tlfna.Bounds) {
		if value <= tlfna.Bounds[index] && index < len(tlfna.Rates) {
			return value * tlfna.Rates[index]
		}
	}
	return value
}

type RoundingLenientFeeNoticeAdjuster struct {
	Step float64
}

var _ LenientFeeNoticeStep = (*RoundingLenientFeeNoticeAdjuster)(nil)

func (r *RoundingLenientFeeNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientFeeNoticeAdjuster) Adjust(item *LenientFeeNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLenientFeeNoticeAdjuster struct {
	Minimum float64
}

var _ LenientFeeNoticeStep = (*MinimumLenientFeeNoticeAdjuster)(nil)

func (m *MinimumLenientFeeNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientFeeNoticeAdjuster) Adjust(item *LenientFeeNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LenientFeeNoticeEngine runs the lenient fee notice steps in order and keeps a trace of each.
type LenientFeeNoticeEngine struct {
	Steps   []LenientFeeNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientFeeNoticeEngine) Run(item *LenientFeeNotice) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientFeeNoticeEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientFeeNoticeEngine) EvaluateAll(items []*LenientFeeNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientFeeNoticeEngine() *LenientFeeNoticeEngine {
	return &LenientFeeNoticeEngine{
		Steps: []LenientFeeNoticeStep{
			&TieredLenientFeeNoticeAdjuster{Bounds: []float64{5516.0, 8822.0}, Rates: []float64{1.15, 0.96}},
			&RoundingLenientFeeNoticeAdjuster{Step: 0.25},
			&MinimumLenientFeeNoticeAdjuster{Minimum: 45.1},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 68595.1,
	}
}

// ClassifyLenientFeeNotice names the band a lenient fee notice score falls in.
func ClassifyLenientFeeNotice(score float64) string {
	if score < 29.3 {
		return "low"
	}
	if score < 44.5 {
		return "high"
	}
	if score < 49.3 {
		return "minimal"
	}
	return "medium"
}

func MergeLenientFeeNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientFeeNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeLenientFeeNoticeCode puts a lenient fee notice code in its canonical LFN- form.
func NormalizeLenientFeeNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LFN-") {
		return clean
	}
	return fmt.Sprintf("LFN-%v", strings.ReplaceAll(clean, " ", "-"))
}
