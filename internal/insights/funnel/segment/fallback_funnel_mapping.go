package segment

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

// FallbackFunnelMappingStatus where a fallback funnel mapping is in its life cycle.
type FallbackFunnelMappingStatus string

const (
	FallbackFunnelMappingStatusProposed  FallbackFunnelMappingStatus = "proposed"
	FallbackFunnelMappingStatusApproved  FallbackFunnelMappingStatus = "approved"
	FallbackFunnelMappingStatusRejected  FallbackFunnelMappingStatus = "rejected"
	FallbackFunnelMappingStatusWithdrawn FallbackFunnelMappingStatus = "withdrawn"
)

// FallbackFunnelMapping is a fallback funnel mapping as the funnel team keeps it.
type FallbackFunnelMapping struct {
	Code         string
	Label        string
	Name         string
	DiscountRate float64
	Notes        string
	Region       string
	StoreID      string
	MarginRate   float64
	Description  string
	Status       FallbackFunnelMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackFunnelMapping) IsTerminal() bool {
	switch f.Status {
	case FallbackFunnelMappingStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackFunnelMapping) CanMoveTo(next FallbackFunnelMappingStatus) bool {
	switch f.Status {
	case FallbackFunnelMappingStatusProposed:
		switch next {
		case FallbackFunnelMappingStatusApproved, FallbackFunnelMappingStatusWithdrawn:
			return true
		}
		return false
	case FallbackFunnelMappingStatusApproved:
		return next == FallbackFunnelMappingStatusRejected || next == FallbackFunnelMappingStatusWithdrawn
	case FallbackFunnelMappingStatusRejected:
		return next == FallbackFunnelMappingStatusWithdrawn
	}
	return false
}

func (f *FallbackFunnelMapping) MoveTo(next FallbackFunnelMappingStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback funnel mapping %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackFunnelMapping) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FallbackFunnelMapping) EffectiveExposure() float64 {
	return math.Round((f.MarginRate-f.DiscountRate)*100) / 100
}

func (f *FallbackFunnelMapping) Copy() *FallbackFunnelMapping {
	return &FallbackFunnelMapping{
		Code:         f.Code,
		Label:        f.Label,
		Name:         f.Name,
		DiscountRate: f.DiscountRate,
		Notes:        f.Notes,
		Region:       f.Region,
		StoreID:      f.StoreID,
		MarginRate:   f.MarginRate,
		Description:  f.Description,
		Status:       f.Status,
	}
}

func (f *FallbackFunnelMapping) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFallbackFunnelMapping starts a fallback funnel mapping in status proposed.
func NewFallbackFunnelMapping(code string, label string) *FallbackFunnelMapping {
	return &FallbackFunnelMapping{
		Code:         code,
		Label:        label,
		Name:         "",
		DiscountRate: 0.0,
		Notes:        "",
		Region:       "",
		StoreID:      "",
		MarginRate:   0.0,
		Description:  "",
		Status:       FallbackFunnelMappingStatusProposed,
	}
}

// FallbackFunnelMappingRule is a rule a fallback funnel mapping must pass. Check returns its problems, or
// none.
type FallbackFunnelMappingRule interface {
	Check(item *FallbackFunnelMapping) []string
}

type FallbackFunnelMappingCodePrefixRule struct {
	Prefix string
}

var _ FallbackFunnelMappingRule = (*FallbackFunnelMappingCodePrefixRule)(nil)

func (f *FallbackFunnelMappingCodePrefixRule) Check(item *FallbackFunnelMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackFunnelMappingNameLengthRule struct {
	MaxLength int
}

var _ FallbackFunnelMappingRule = (*FallbackFunnelMappingNameLengthRule)(nil)

func (f *FallbackFunnelMappingNameLengthRule) Check(item *FallbackFunnelMapping) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackFunnelMappingDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackFunnelMappingRule = (*FallbackFunnelMappingDiscountRateRangeRule)(nil)

func (f *FallbackFunnelMappingDiscountRateRangeRule) Check(item *FallbackFunnelMapping) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackFunnelMappingAllowedNameRule struct {
	Allowed []string
}

var _ FallbackFunnelMappingRule = (*FallbackFunnelMappingAllowedNameRule)(nil)

func (f *FallbackFunnelMappingAllowedNameRule) Check(item *FallbackFunnelMapping) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type FallbackFunnelMappingRequiredNotesRule struct {
	Message string
}

var _ FallbackFunnelMappingRule = (*FallbackFunnelMappingRequiredNotesRule)(nil)

func (f *FallbackFunnelMappingRequiredNotesRule) Check(item *FallbackFunnelMapping) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackFunnelMappingCodeLengthRule struct {
	MaxLength int
}

var _ FallbackFunnelMappingRule = (*FallbackFunnelMappingCodeLengthRule)(nil)

func (f *FallbackFunnelMappingCodeLengthRule) Check(item *FallbackFunnelMapping) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackFunnelMappingValidator runs every rule of a fallback funnel mapping.
type FallbackFunnelMappingValidator struct {
	Rules []FallbackFunnelMappingRule
}

func (f *FallbackFunnelMappingValidator) Validate(item *FallbackFunnelMapping) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackFunnelMappingValidator) RequireValid(item *FallbackFunnelMapping) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackFunnelMappingValidator) ValidateAll(items []*FallbackFunnelMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackFunnelMappingValidator() *FallbackFunnelMappingValidator {
	return &FallbackFunnelMappingValidator{
		Rules: []FallbackFunnelMappingRule{
			&FallbackFunnelMappingCodePrefixRule{Prefix: "REF"},
			&FallbackFunnelMappingNameLengthRule{MaxLength: 120},
			&FallbackFunnelMappingDiscountRateRangeRule{Min: 9.6, Max: 1603.5},
			&FallbackFunnelMappingAllowedNameRule{Allowed: []string{"strict"}},
			&FallbackFunnelMappingRequiredNotesRule{Message: "fallback funnel mapping needs a value"},
			&FallbackFunnelMappingCodeLengthRule{MaxLength: 16},
		},
	}
}

// FallbackFunnelMappingStore keeps fallback funnel mappings by code.
type FallbackFunnelMappingStore interface {
	Find(code string) (*FallbackFunnelMapping, bool)
	Save(item *FallbackFunnelMapping)
	Remove(code string) bool
	List() []*FallbackFunnelMapping
}

// MemoryFallbackFunnelMappingStore keeps records in memory, in the order they were first saved.
type MemoryFallbackFunnelMappingStore struct {
	Items map[string]*FallbackFunnelMapping
	Order []string
}

var _ FallbackFunnelMappingStore = (*MemoryFallbackFunnelMappingStore)(nil)

func (m *MemoryFallbackFunnelMappingStore) Find(code string) (*FallbackFunnelMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackFunnelMappingStore) Save(item *FallbackFunnelMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackFunnelMappingStore) Remove(code string) bool {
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

func (m *MemoryFallbackFunnelMappingStore) List() []*FallbackFunnelMapping {
	out := []*FallbackFunnelMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackFunnelMappingStore() FallbackFunnelMappingStore {
	return &MemoryFallbackFunnelMappingStore{Items: map[string]*FallbackFunnelMapping{}, Order: []string{}}
}

// CachedFallbackFunnelMappingStore serves reads from a short-lived cache in front of another store.
type CachedFallbackFunnelMappingStore struct {
	Inner  FallbackFunnelMappingStore
	Cache  *cache.TTLCache[*FallbackFunnelMapping]
	Hits   int
	Misses int
}

var _ FallbackFunnelMappingStore = (*CachedFallbackFunnelMappingStore)(nil)

func (c *CachedFallbackFunnelMappingStore) Find(code string) (*FallbackFunnelMapping, bool) {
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

func (c *CachedFallbackFunnelMappingStore) Save(item *FallbackFunnelMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackFunnelMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackFunnelMappingStore) List() []*FallbackFunnelMapping {
	return c.Inner.List()
}

func NewCachedFallbackFunnelMappingStore(inner FallbackFunnelMappingStore, ttl int, clockValue clock.Clock) FallbackFunnelMappingStore {
	return &CachedFallbackFunnelMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackFunnelMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackFunnelMappingQuery selects fallback funnel mappings. Empty fields match all.
type FallbackFunnelMappingQuery struct {
	Region          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *FallbackFunnelMappingQuery) Matches(item *FallbackFunnelMapping) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.DiscountRate < f.MinDiscountRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackFunnelMappingQuery) Apply(items []*FallbackFunnelMapping) []*FallbackFunnelMapping {
	matched := collections.Filter(items, func(candidate *FallbackFunnelMapping) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackFunnelMappings(store FallbackFunnelMappingStore, query *FallbackFunnelMappingQuery) []*FallbackFunnelMapping {
	return query.Apply(store.List())
}

// FallbackFunnelMappingFactor is one step of the fallback funnel mapping calculation.
type FallbackFunnelMappingFactor interface {
	Describe() string
	Adjust(item *FallbackFunnelMapping, value float64) float64
}

type CapFallbackFunnelMappingAdjuster struct {
	Cap float64
}

var _ FallbackFunnelMappingFactor = (*CapFallbackFunnelMappingAdjuster)(nil)

func (c *CapFallbackFunnelMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackFunnelMappingAdjuster) Adjust(item *FallbackFunnelMapping, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumFallbackFunnelMappingAdjuster struct {
	Minimum float64
}

var _ FallbackFunnelMappingFactor = (*MinimumFallbackFunnelMappingAdjuster)(nil)

func (m *MinimumFallbackFunnelMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackFunnelMappingAdjuster) Adjust(item *FallbackFunnelMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentFallbackFunnelMappingAdjuster struct {
	Percent float64
}

var _ FallbackFunnelMappingFactor = (*PercentFallbackFunnelMappingAdjuster)(nil)

func (p *PercentFallbackFunnelMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackFunnelMappingAdjuster) Adjust(item *FallbackFunnelMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredFallbackFunnelMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackFunnelMappingFactor = (*TieredFallbackFunnelMappingAdjuster)(nil)

func (tffma *TieredFallbackFunnelMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tffma.Bounds))
}

func (tffma *TieredFallbackFunnelMappingAdjuster) Adjust(item *FallbackFunnelMapping, value float64) float64 {
	for index := range len(tffma.Bounds) {
		if value <= tffma.Bounds[index] && index < len(tffma.Rates) {
			return value * tffma.Rates[index]
		}
	}
	return value
}

// FallbackFunnelMappingEngine runs the fallback funnel mapping steps in order and keeps a trace of each.
type FallbackFunnelMappingEngine struct {
	Steps   []FallbackFunnelMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackFunnelMappingEngine) Price(item *FallbackFunnelMapping) float64 {
	current := item.EffectiveExposure()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackFunnelMappingEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackFunnelMappingEngine) EvaluateAll(items []*FallbackFunnelMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackFunnelMappingEngine() *FallbackFunnelMappingEngine {
	return &FallbackFunnelMappingEngine{
		Steps: []FallbackFunnelMappingFactor{
			&CapFallbackFunnelMappingAdjuster{Cap: 6285.0},
			&MinimumFallbackFunnelMappingAdjuster{Minimum: 21.0},
			&PercentFallbackFunnelMappingAdjuster{Percent: 19.8},
			&TieredFallbackFunnelMappingAdjuster{
				Bounds: []float64{6109.0, 7019.0, 7557.0},
				Rates:  []float64{1.12, 0.93, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 12849.5,
	}
}

// FallbackFunnelMappingView how screens and exports show a fallback funnel mapping.
type FallbackFunnelMappingView struct {
	Code           string
	Label          string
	Name           string
	DiscountRate   string
	Notes          string
	Region         string
	StoreID        string
	MarginRateText string
	Description    string
	StatusLabel    string
}

func ToFallbackFunnelMappingView(item *FallbackFunnelMapping) *FallbackFunnelMappingView {
	return &FallbackFunnelMappingView{
		Code:           text.Truncate(item.Code, 64),
		Label:          item.Label,
		Name:           item.Name,
		DiscountRate:   strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Notes:          text.Truncate(item.Notes, 40),
		Region:         item.Region,
		StoreID:        item.StoreID,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Description:    item.Description,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackFunnelMappingViews(items []*FallbackFunnelMapping) []*FallbackFunnelMappingView {
	views := []*FallbackFunnelMappingView{}
	for _, item := range items {
		views = append(views, ToFallbackFunnelMappingView(item))
	}
	return views
}

func SumFallbackFunnelMappingView(view *FallbackFunnelMappingView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedDiscountRate + parsedMarginRate, nil
}

func FallbackFunnelMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func FallbackFunnelMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeFallbackFunnelMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFallbackFunnelMappingCode puts a fallback funnel mapping code in its canonical FFM- form.
func NormalizeFallbackFunnelMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FFM-") {
		return clean
	}
	return fmt.Sprintf("FFM-%v", strings.ReplaceAll(clean, " ", "-"))
}
