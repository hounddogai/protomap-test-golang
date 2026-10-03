package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalWindowStatus where a journal window is in its life cycle.
type JournalWindowStatus string

const (
	JournalWindowStatusCreated   JournalWindowStatus = "created"
	JournalWindowStatusValidated JournalWindowStatus = "validated"
	JournalWindowStatusPublished JournalWindowStatus = "published"
	JournalWindowStatusRetired   JournalWindowStatus = "retired"
)

// JournalWindow is a journal window. Its code is unique within a tenant.
type JournalWindow struct {
	Code         string
	Name         string
	EndsAt       int
	PromoCode    string
	Unit         string
	LeadTimeDays int
	ListPrice    float64
	UnitPrice    float64
	Score        float64
	ExpiresAt    int
	GraceDays    int
	Status       JournalWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalWindow) IsTerminal() bool {
	switch j.Status {
	case JournalWindowStatusRetired:
		return true
	}
	return false
}

func (j *JournalWindow) CanMoveTo(next JournalWindowStatus) bool {
	switch j.Status {
	case JournalWindowStatusCreated:
		switch next {
		case JournalWindowStatusPublished:
			return true
		}
		return false
	case JournalWindowStatusValidated:
		switch next {
		case JournalWindowStatusPublished, JournalWindowStatusRetired:
			return true
		}
		return false
	case JournalWindowStatusPublished:
		switch next {
		case JournalWindowStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (j *JournalWindow) MoveTo(next JournalWindowStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal window %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.EndsAt = int(time.Now().Unix())
	return nil
}

func (j *JournalWindow) Label() string {
	return fmt.Sprintf("%v %v", "journal window", j.Code)
}

func (j *JournalWindow) ProjectedValue() float64 {
	return math.Round(j.Score*float64(j.ExpiresAt)*100) / 100
}

func (j *JournalWindow) Copy() *JournalWindow {
	return &JournalWindow{
		Code:         j.Code,
		Name:         j.Name,
		EndsAt:       j.EndsAt,
		PromoCode:    j.PromoCode,
		Unit:         j.Unit,
		LeadTimeDays: j.LeadTimeDays,
		ListPrice:    j.ListPrice,
		UnitPrice:    j.UnitPrice,
		Score:        j.Score,
		ExpiresAt:    j.ExpiresAt,
		GraceDays:    j.GraceDays,
		Status:       j.Status,
	}
}

func (j *JournalWindow) GroupKey() string {
	return text.Normalize(j.Unit)
}

// NewJournalWindow starts a journal window in status created.
func NewJournalWindow(code string, name string) *JournalWindow {
	return &JournalWindow{
		Code:         code,
		Name:         name,
		EndsAt:       0,
		PromoCode:    "",
		Unit:         "",
		LeadTimeDays: 0,
		ListPrice:    0.0,
		UnitPrice:    0.0,
		Score:        0.0,
		ExpiresAt:    0,
		GraceDays:    0,
		Status:       JournalWindowStatusCreated,
	}
}

// JournalWindowRule is a rule a journal window must pass. Check returns its problems, or none.
type JournalWindowRule interface {
	Check(item *JournalWindow) []string
}

type JournalWindowCodePrefixRule struct {
	Prefix string
}

var _ JournalWindowRule = (*JournalWindowCodePrefixRule)(nil)

func (j *JournalWindowCodePrefixRule) Check(item *JournalWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalWindowRequiredUnitRule struct {
	Message string
}

var _ JournalWindowRule = (*JournalWindowRequiredUnitRule)(nil)

func (j *JournalWindowRequiredUnitRule) Check(item *JournalWindow) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalWindowNameLengthRule struct {
	MaxLength int
}

var _ JournalWindowRule = (*JournalWindowNameLengthRule)(nil)

func (j *JournalWindowNameLengthRule) Check(item *JournalWindow) []string {
	size := len(item.Name)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalWindowListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ JournalWindowRule = (*JournalWindowListPriceRangeRule)(nil)

func (j *JournalWindowListPriceRangeRule) Check(item *JournalWindow) []string {
	value := item.ListPrice
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalWindowAllowedPromoCodeRule struct {
	Allowed []string
}

var _ JournalWindowRule = (*JournalWindowAllowedPromoCodeRule)(nil)

func (j *JournalWindowAllowedPromoCodeRule) Check(item *JournalWindow) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is blocked", item.PromoCode)}
	}
	return []string{}
}

// JournalWindowValidator runs every rule of a journal window.
type JournalWindowValidator struct {
	Rules []JournalWindowRule
}

func (j *JournalWindowValidator) Validate(item *JournalWindow) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalWindowValidator) RequireValid(item *JournalWindow) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalWindowValidator) ValidateAll(items []*JournalWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalWindowValidator() *JournalWindowValidator {
	return &JournalWindowValidator{
		Rules: []JournalWindowRule{
			&JournalWindowCodePrefixRule{Prefix: "Q"},
			&JournalWindowRequiredUnitRule{Message: "journal window needs a value"},
			&JournalWindowNameLengthRule{MaxLength: 32},
			&JournalWindowListPriceRangeRule{Min: 9.7, Max: 3565.9},
			&JournalWindowAllowedPromoCodeRule{Allowed: []string{"rolling", "capped"}},
		},
	}
}

// JournalWindowStore keeps journal windows by code.
type JournalWindowStore interface {
	Find(code string) (*JournalWindow, bool)
	Save(item *JournalWindow)
	Remove(code string) bool
	List() []*JournalWindow
}

// MemoryJournalWindowStore keeps records in memory, in the order they were first saved.
type MemoryJournalWindowStore struct {
	Items map[string]*JournalWindow
	Order []string
}

var _ JournalWindowStore = (*MemoryJournalWindowStore)(nil)

func (m *MemoryJournalWindowStore) Find(code string) (*JournalWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalWindowStore) Save(item *JournalWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalWindowStore) Remove(code string) bool {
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

func (m *MemoryJournalWindowStore) List() []*JournalWindow {
	out := []*JournalWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalWindowStore() JournalWindowStore {
	return &MemoryJournalWindowStore{Items: map[string]*JournalWindow{}, Order: []string{}}
}

// CachedJournalWindowStore serves reads from a short-lived cache in front of another store.
type CachedJournalWindowStore struct {
	Inner  JournalWindowStore
	Cache  *cache.TTLCache[*JournalWindow]
	Hits   int
	Misses int
}

var _ JournalWindowStore = (*CachedJournalWindowStore)(nil)

func (c *CachedJournalWindowStore) Find(code string) (*JournalWindow, bool) {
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

func (c *CachedJournalWindowStore) Save(item *JournalWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalWindowStore) List() []*JournalWindow {
	return c.Inner.List()
}

func NewCachedJournalWindowStore(inner JournalWindowStore, ttl int, clockValue clock.Clock) JournalWindowStore {
	return &CachedJournalWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalWindow](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalWindowQuery selects journal windows. Empty fields match all.
type JournalWindowQuery struct {
	Unit         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (j *JournalWindowQuery) Matches(item *JournalWindow) bool {
	if j.Unit != "" && text.Normalize(item.Unit) != text.Normalize(j.Unit) {
		return false
	}
	if item.UnitPrice < j.MinUnitPrice {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalWindowQuery) Apply(items []*JournalWindow) []*JournalWindow {
	matched := collections.Filter(items, func(candidate *JournalWindow) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalWindows(store JournalWindowStore, query *JournalWindowQuery) []*JournalWindow {
	return query.Apply(store.List())
}

// JournalWindowAdjuster is one step of the journal window calculation.
type JournalWindowAdjuster interface {
	Describe() string
	Adjust(item *JournalWindow, value float64) float64
}

type FlaggedJournalWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalWindowAdjuster = (*FlaggedJournalWindowAdjuster)(nil)

func (f *FlaggedJournalWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalWindowAdjuster) Adjust(item *JournalWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type JournalWindowScoreOffsetAdjuster struct {
	Weight float64
}

var _ JournalWindowAdjuster = (*JournalWindowScoreOffsetAdjuster)(nil)

func (j *JournalWindowScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", j.Weight)
}

func (j *JournalWindowScoreOffsetAdjuster) Adjust(item *JournalWindow, value float64) float64 {
	return value + item.Score*j.Weight
}

type UnitJournalWindowAdjuster struct {
	Factors map[string]float64
}

var _ JournalWindowAdjuster = (*UnitJournalWindowAdjuster)(nil)

func (u *UnitJournalWindowAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitJournalWindowAdjuster) Adjust(item *JournalWindow, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumJournalWindowAdjuster struct {
	Minimum float64
}

var _ JournalWindowAdjuster = (*MinimumJournalWindowAdjuster)(nil)

func (m *MinimumJournalWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalWindowAdjuster) Adjust(item *JournalWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentJournalWindowAdjuster struct {
	Percent float64
}

var _ JournalWindowAdjuster = (*PercentJournalWindowAdjuster)(nil)

func (p *PercentJournalWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalWindowAdjuster) Adjust(item *JournalWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// JournalWindowEngine runs the journal window steps in order and keeps a trace of each.
type JournalWindowEngine struct {
	Steps   []JournalWindowAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalWindowEngine) Evaluate(item *JournalWindow) float64 {
	current := item.ProjectedValue()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalWindowEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalWindowEngine) EvaluateAll(items []*JournalWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Evaluate(item)
	}
	return results
}

func DefaultJournalWindowEngine(flagsValue *flags.Registry) *JournalWindowEngine {
	return &JournalWindowEngine{
		Steps: []JournalWindowAdjuster{
			&FlaggedJournalWindowAdjuster{Flags: flagsValue, Flag: "journal-window-lenient", Percent: 0.2},
			&JournalWindowScoreOffsetAdjuster{Weight: 1.33},
			&UnitJournalWindowAdjuster{Factors: map[string]float64{"central": 1.2}},
			&MinimumJournalWindowAdjuster{Minimum: 6.0},
			&PercentJournalWindowAdjuster{Percent: -7.7},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 83579.0,
	}
}

func JournalWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// JournalWindowBudgetFit counts how many amounts fit in a budget of 25175.0, in order.
func JournalWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25175.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeJournalWindowCode puts a journal window code in its canonical JW- form.
func NormalizeJournalWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JW-") {
		return clean
	}
	return fmt.Sprintf("JW-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyJournalWindow names the band a journal window score falls in.
func ClassifyJournalWindow(score float64) string {
	if score < 55.4 {
		return "ok"
	}
	if score < 56.7 {
		return "low"
	}
	return "medium"
}
