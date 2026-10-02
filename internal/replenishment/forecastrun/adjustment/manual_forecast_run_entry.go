package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualForecastRunEntryStatus where a manual forecast run entry is in its life cycle.
type ManualForecastRunEntryStatus string

const (
	ManualForecastRunEntryStatusRequested ManualForecastRunEntryStatus = "requested"
	ManualForecastRunEntryStatusGranted   ManualForecastRunEntryStatus = "granted"
	ManualForecastRunEntryStatusRevoked   ManualForecastRunEntryStatus = "revoked"
	ManualForecastRunEntryStatusExpired   ManualForecastRunEntryStatus = "expired"
)

// ManualForecastRunEntry is a manual forecast run entry as the forecast run team keeps it.
type ManualForecastRunEntry struct {
	Code       string
	Name       string
	WindowDays int
	Capacity   int
	PromoCode  string
	Version    int
	Status     ManualForecastRunEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualForecastRunEntry) IsTerminal() bool {
	switch m.Status {
	case ManualForecastRunEntryStatusExpired:
		return true
	}
	return false
}

func (m *ManualForecastRunEntry) CanMoveTo(next ManualForecastRunEntryStatus) bool {
	switch m.Status {
	case ManualForecastRunEntryStatusRequested:
		return next == ManualForecastRunEntryStatusGranted
	case ManualForecastRunEntryStatusGranted:
		switch next {
		case ManualForecastRunEntryStatusRevoked, ManualForecastRunEntryStatusExpired:
			return true
		}
		return false
	case ManualForecastRunEntryStatusRevoked:
		switch next {
		case ManualForecastRunEntryStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (m *ManualForecastRunEntry) MoveTo(next ManualForecastRunEntryStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual forecast run entry %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Version += 1
	return nil
}

func (m *ManualForecastRunEntry) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Name)
}

func (m *ManualForecastRunEntry) WeightedVolume() float64 {
	return math.Round((float64(m.WindowDays)-float64(m.Version))*100) / 100
}

func (m *ManualForecastRunEntry) Copy() *ManualForecastRunEntry {
	return &ManualForecastRunEntry{
		Code:       m.Code,
		Name:       m.Name,
		WindowDays: m.WindowDays,
		Capacity:   m.Capacity,
		PromoCode:  m.PromoCode,
		Version:    m.Version,
		Status:     m.Status,
	}
}

func (m *ManualForecastRunEntry) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualForecastRunEntry starts a manual forecast run entry in status requested.
func NewManualForecastRunEntry(code string, name string) *ManualForecastRunEntry {
	return &ManualForecastRunEntry{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Capacity:   0,
		PromoCode:  "",
		Version:    0,
		Status:     ManualForecastRunEntryStatusRequested,
	}
}

// ManualForecastRunEntryRule is a rule a manual forecast run entry must pass. Check returns its problems, or
// none.
type ManualForecastRunEntryRule interface {
	Check(item *ManualForecastRunEntry) []string
}

type ManualForecastRunEntryCapacityRangeRule struct {
	Min int
	Max int
}

var _ ManualForecastRunEntryRule = (*ManualForecastRunEntryCapacityRangeRule)(nil)

func (m *ManualForecastRunEntryCapacityRangeRule) Check(item *ManualForecastRunEntry) []string {
	value := item.Capacity
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualForecastRunEntryCodePrefixRule struct {
	Prefix string
}

var _ ManualForecastRunEntryRule = (*ManualForecastRunEntryCodePrefixRule)(nil)

func (m *ManualForecastRunEntryCodePrefixRule) Check(item *ManualForecastRunEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualForecastRunEntryRequiredNameRule struct {
	Message string
}

var _ ManualForecastRunEntryRule = (*ManualForecastRunEntryRequiredNameRule)(nil)

func (m *ManualForecastRunEntryRequiredNameRule) Check(item *ManualForecastRunEntry) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualForecastRunEntryNameLengthRule struct {
	MaxLength int
}

var _ ManualForecastRunEntryRule = (*ManualForecastRunEntryNameLengthRule)(nil)

func (m *ManualForecastRunEntryNameLengthRule) Check(item *ManualForecastRunEntry) []string {
	size := len(item.Name)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualForecastRunEntryPromoCodeLengthRule struct {
	MaxLength int
}

var _ ManualForecastRunEntryRule = (*ManualForecastRunEntryPromoCodeLengthRule)(nil)

func (m *ManualForecastRunEntryPromoCodeLengthRule) Check(item *ManualForecastRunEntry) []string {
	size := len(item.PromoCode)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualForecastRunEntryRequiredPromoCodeRule struct {
	Message string
}

var _ ManualForecastRunEntryRule = (*ManualForecastRunEntryRequiredPromoCodeRule)(nil)

func (m *ManualForecastRunEntryRequiredPromoCodeRule) Check(item *ManualForecastRunEntry) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualForecastRunEntryValidator runs every rule of a manual forecast run entry.
type ManualForecastRunEntryValidator struct {
	Rules []ManualForecastRunEntryRule
}

func (m *ManualForecastRunEntryValidator) Validate(item *ManualForecastRunEntry) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualForecastRunEntryValidator) RequireValid(item *ManualForecastRunEntry) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualForecastRunEntryValidator) ValidateAll(items []*ManualForecastRunEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualForecastRunEntryValidator() *ManualForecastRunEntryValidator {
	return &ManualForecastRunEntryValidator{
		Rules: []ManualForecastRunEntryRule{
			&ManualForecastRunEntryCapacityRangeRule{Min: 80, Max: 1000},
			&ManualForecastRunEntryCodePrefixRule{Prefix: "ACM"},
			&ManualForecastRunEntryRequiredNameRule{Message: "manual forecast run entry needs a value"},
			&ManualForecastRunEntryNameLengthRule{MaxLength: 64},
			&ManualForecastRunEntryPromoCodeLengthRule{MaxLength: 64},
			&ManualForecastRunEntryRequiredPromoCodeRule{Message: "manual forecast run entry needs a value"},
		},
	}
}

// ManualForecastRunEntryStore keeps manual forecast run entries by code.
type ManualForecastRunEntryStore interface {
	Find(code string) (*ManualForecastRunEntry, bool)
	Save(item *ManualForecastRunEntry)
	Remove(code string) bool
	List() []*ManualForecastRunEntry
}

// MemoryManualForecastRunEntryStore keeps records in memory, in the order they were first saved.
type MemoryManualForecastRunEntryStore struct {
	Items map[string]*ManualForecastRunEntry
	Order []string
}

var _ ManualForecastRunEntryStore = (*MemoryManualForecastRunEntryStore)(nil)

func (m *MemoryManualForecastRunEntryStore) Find(code string) (*ManualForecastRunEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualForecastRunEntryStore) Save(item *ManualForecastRunEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualForecastRunEntryStore) Remove(code string) bool {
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

func (m *MemoryManualForecastRunEntryStore) List() []*ManualForecastRunEntry {
	out := []*ManualForecastRunEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualForecastRunEntryStore() ManualForecastRunEntryStore {
	return &MemoryManualForecastRunEntryStore{Items: map[string]*ManualForecastRunEntry{}, Order: []string{}}
}

// CachedManualForecastRunEntryStore serves reads from a short-lived cache in front of another store.
type CachedManualForecastRunEntryStore struct {
	Inner  ManualForecastRunEntryStore
	Cache  *cache.TTLCache[*ManualForecastRunEntry]
	Hits   int
	Misses int
}

var _ ManualForecastRunEntryStore = (*CachedManualForecastRunEntryStore)(nil)

func (c *CachedManualForecastRunEntryStore) Find(code string) (*ManualForecastRunEntry, bool) {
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

func (c *CachedManualForecastRunEntryStore) Save(item *ManualForecastRunEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualForecastRunEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualForecastRunEntryStore) List() []*ManualForecastRunEntry {
	return c.Inner.List()
}

func NewCachedManualForecastRunEntryStore(inner ManualForecastRunEntryStore, ttl int, clockValue clock.Clock) ManualForecastRunEntryStore {
	return &CachedManualForecastRunEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualForecastRunEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualForecastRunEntryQuery selects manual forecast run entries. Empty fields match all.
type ManualForecastRunEntryQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (m *ManualForecastRunEntryQuery) Matches(item *ManualForecastRunEntry) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.Version < m.MinVersion {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualForecastRunEntryQuery) Apply(items []*ManualForecastRunEntry) []*ManualForecastRunEntry {
	matched := collections.Filter(items, func(candidate *ManualForecastRunEntry) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualForecastRunEntries(store ManualForecastRunEntryStore, query *ManualForecastRunEntryQuery) []*ManualForecastRunEntry {
	return query.Apply(store.List())
}

// ManualForecastRunEntryAdjuster is one step of the manual forecast run entry calculation.
type ManualForecastRunEntryAdjuster interface {
	Describe() string
	Adjust(item *ManualForecastRunEntry, value float64) float64
}

type CapManualForecastRunEntryAdjuster struct {
	Cap float64
}

var _ ManualForecastRunEntryAdjuster = (*CapManualForecastRunEntryAdjuster)(nil)

func (c *CapManualForecastRunEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualForecastRunEntryAdjuster) Adjust(item *ManualForecastRunEntry, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedManualForecastRunEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualForecastRunEntryAdjuster = (*FlaggedManualForecastRunEntryAdjuster)(nil)

func (f *FlaggedManualForecastRunEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualForecastRunEntryAdjuster) Adjust(item *ManualForecastRunEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ManualForecastRunEntryWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ ManualForecastRunEntryAdjuster = (*ManualForecastRunEntryWindowDaysOffsetAdjuster)(nil)

func (m *ManualForecastRunEntryWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", m.Weight)
}

func (m *ManualForecastRunEntryWindowDaysOffsetAdjuster) Adjust(item *ManualForecastRunEntry, value float64) float64 {
	return value + float64(item.WindowDays)*m.Weight
}

type RoundingManualForecastRunEntryAdjuster struct {
	Step float64
}

var _ ManualForecastRunEntryAdjuster = (*RoundingManualForecastRunEntryAdjuster)(nil)

func (r *RoundingManualForecastRunEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualForecastRunEntryAdjuster) Adjust(item *ManualForecastRunEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumManualForecastRunEntryAdjuster struct {
	Minimum float64
}

var _ ManualForecastRunEntryAdjuster = (*MinimumManualForecastRunEntryAdjuster)(nil)

func (m *MinimumManualForecastRunEntryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualForecastRunEntryAdjuster) Adjust(item *ManualForecastRunEntry, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameManualForecastRunEntryAdjuster struct {
	Factors map[string]float64
}

var _ ManualForecastRunEntryAdjuster = (*NameManualForecastRunEntryAdjuster)(nil)

func (n *NameManualForecastRunEntryAdjuster) Describe() string {
	return "by name"
}

func (n *NameManualForecastRunEntryAdjuster) Adjust(item *ManualForecastRunEntry, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ManualForecastRunEntryEngine runs the manual forecast run entry steps in order and keeps a trace of each.
type ManualForecastRunEntryEngine struct {
	Steps   []ManualForecastRunEntryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualForecastRunEntryEngine) Compute(item *ManualForecastRunEntry) float64 {
	current := item.WeightedVolume()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualForecastRunEntryEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualForecastRunEntryEngine) EvaluateAll(items []*ManualForecastRunEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualForecastRunEntryEngine(flagsValue *flags.Registry) *ManualForecastRunEntryEngine {
	return &ManualForecastRunEntryEngine{
		Steps: []ManualForecastRunEntryAdjuster{
			&CapManualForecastRunEntryAdjuster{Cap: 11486.0},
			&FlaggedManualForecastRunEntryAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-forecast-run-entry-batched",
				Percent: -9.9,
			},
			&ManualForecastRunEntryWindowDaysOffsetAdjuster{Weight: 0.89},
			&RoundingManualForecastRunEntryAdjuster{Step: 0.5},
			&MinimumManualForecastRunEntryAdjuster{Minimum: 18.3},
			&NameManualForecastRunEntryAdjuster{Factors: map[string]float64{"retail": 0.74}},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 95191.4,
	}
}

// ManualForecastRunEntryService moves manual forecast run entries through their life cycle and keeps a
// journal of what it did.
type ManualForecastRunEntryService struct {
	Store     ManualForecastRunEntryStore
	Validator *ManualForecastRunEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualForecastRunEntryEngine
}

func (m *ManualForecastRunEntryService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualForecastRunEntryService) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual forecast run entry %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualForecastRunEntryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (m *ManualForecastRunEntryService) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual forecast run entry %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualForecastRunEntryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (m *ManualForecastRunEntryService) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual forecast run entry %v not found", code)
	}
	result := m.Engine.Compute(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualForecastRunEntryService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualForecastRunEntryService(store ManualForecastRunEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualForecastRunEntryService {
	return &ManualForecastRunEntryService{
		Store:     store,
		Validator: DefaultManualForecastRunEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualForecastRunEntryEngine(flagsValue),
	}
}

func ManualForecastRunEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizeManualForecastRunEntryCode puts a manual forecast run entry code in its canonical MFRE- form.
func NormalizeManualForecastRunEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MFRE-") {
		return clean
	}
	return fmt.Sprintf("MFRE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeManualForecastRunEntry runs the default retry policy against a probe that succeeds late.
func ProbeManualForecastRunEntry() int {
	policy := retry.DefaultPolicy("manual-forecast-run-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
