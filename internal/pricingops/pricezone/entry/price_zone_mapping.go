package entry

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneMappingStatus where a price zone mapping is in its life cycle.
type PriceZoneMappingStatus string

const (
	PriceZoneMappingStatusNew     PriceZoneMappingStatus = "new"
	PriceZoneMappingStatusQueued  PriceZoneMappingStatus = "queued"
	PriceZoneMappingStatusRunning PriceZoneMappingStatus = "running"
	PriceZoneMappingStatusDone    PriceZoneMappingStatus = "done"
	PriceZoneMappingStatusFailed  PriceZoneMappingStatus = "failed"
)

// PriceZoneMapping is one price zone mapping, with what the planners need to act on it.
type PriceZoneMapping struct {
	Code         string
	Title        string
	VendorID     string
	Quantity     int
	Segment      string
	Description  string
	Threshold    float64
	ListPrice    float64
	ContactEmail string
	Discount     float64
	Status       PriceZoneMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneMapping) IsTerminal() bool {
	switch p.Status {
	case PriceZoneMappingStatusFailed:
		return true
	}
	return false
}

func (p *PriceZoneMapping) CanMoveTo(next PriceZoneMappingStatus) bool {
	switch p.Status {
	case PriceZoneMappingStatusNew:
		switch next {
		case PriceZoneMappingStatusQueued, PriceZoneMappingStatusFailed:
			return true
		}
		return false
	case PriceZoneMappingStatusQueued:
		return next == PriceZoneMappingStatusFailed
	case PriceZoneMappingStatusRunning:
		return next == PriceZoneMappingStatusDone
	case PriceZoneMappingStatusDone:
		switch next {
		case PriceZoneMappingStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneMapping) MoveTo(next PriceZoneMappingStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone mapping %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneMapping) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PriceZoneMapping) ProjectedTotal() float64 {
	return math.Round((p.ListPrice-p.Discount)*100) / 100
}

func (p *PriceZoneMapping) Copy() *PriceZoneMapping {
	return &PriceZoneMapping{
		Code:         p.Code,
		Title:        p.Title,
		VendorID:     p.VendorID,
		Quantity:     p.Quantity,
		Segment:      p.Segment,
		Description:  p.Description,
		Threshold:    p.Threshold,
		ListPrice:    p.ListPrice,
		ContactEmail: p.ContactEmail,
		Discount:     p.Discount,
		Status:       p.Status,
	}
}

func (p *PriceZoneMapping) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPriceZoneMapping starts a price zone mapping in status new.
func NewPriceZoneMapping(code string, title string) *PriceZoneMapping {
	return &PriceZoneMapping{
		Code:         code,
		Title:        title,
		VendorID:     "",
		Quantity:     0,
		Segment:      "",
		Description:  "",
		Threshold:    0.0,
		ListPrice:    0.0,
		ContactEmail: "",
		Discount:     0.0,
		Status:       PriceZoneMappingStatusNew,
	}
}

// PriceZoneMappingRule is a rule a price zone mapping must pass. Check returns its problems, or none.
type PriceZoneMappingRule interface {
	Check(item *PriceZoneMapping) []string
}

type PriceZoneMappingVendorIDLengthRule struct {
	MaxLength int
}

var _ PriceZoneMappingRule = (*PriceZoneMappingVendorIDLengthRule)(nil)

func (p *PriceZoneMappingVendorIDLengthRule) Check(item *PriceZoneMapping) []string {
	size := len(item.VendorID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneMappingRequiredVendorIDRule struct {
	Message string
}

var _ PriceZoneMappingRule = (*PriceZoneMappingRequiredVendorIDRule)(nil)

func (p *PriceZoneMappingRequiredVendorIDRule) Check(item *PriceZoneMapping) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneMappingThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneMappingRule = (*PriceZoneMappingThresholdRangeRule)(nil)

func (p *PriceZoneMappingThresholdRangeRule) Check(item *PriceZoneMapping) []string {
	value := item.Threshold
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneMappingCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneMappingRule = (*PriceZoneMappingCodeLengthRule)(nil)

func (p *PriceZoneMappingCodeLengthRule) Check(item *PriceZoneMapping) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneMappingDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneMappingRule = (*PriceZoneMappingDiscountRangeRule)(nil)

func (p *PriceZoneMappingDiscountRangeRule) Check(item *PriceZoneMapping) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneMappingAllowedCodeRule struct {
	Allowed []string
}

var _ PriceZoneMappingRule = (*PriceZoneMappingAllowedCodeRule)(nil)

func (p *PriceZoneMappingAllowedCodeRule) Check(item *PriceZoneMapping) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

// PriceZoneMappingValidator runs every rule of a price zone mapping.
type PriceZoneMappingValidator struct {
	Rules []PriceZoneMappingRule
}

func (p *PriceZoneMappingValidator) Validate(item *PriceZoneMapping) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceZoneMappingValidator) RequireValid(item *PriceZoneMapping) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneMappingValidator) ValidateAll(items []*PriceZoneMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneMappingValidator() *PriceZoneMappingValidator {
	return &PriceZoneMappingValidator{
		Rules: []PriceZoneMappingRule{
			&PriceZoneMappingVendorIDLengthRule{MaxLength: 255},
			&PriceZoneMappingRequiredVendorIDRule{Message: "price zone mapping needs this field"},
			&PriceZoneMappingThresholdRangeRule{Min: 5.9, Max: 2712.3},
			&PriceZoneMappingCodeLengthRule{MaxLength: 1000},
			&PriceZoneMappingDiscountRangeRule{Min: 6.2, Max: 2123.6},
			&PriceZoneMappingAllowedCodeRule{Allowed: []string{"fallback"}},
		},
	}
}

// PriceZoneMappingStore keeps price zone mappings by code.
type PriceZoneMappingStore interface {
	Find(code string) (*PriceZoneMapping, bool)
	Save(item *PriceZoneMapping)
	Remove(code string) bool
	List() []*PriceZoneMapping
}

// MemoryPriceZoneMappingStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneMappingStore struct {
	Items map[string]*PriceZoneMapping
	Order []string
}

var _ PriceZoneMappingStore = (*MemoryPriceZoneMappingStore)(nil)

func (m *MemoryPriceZoneMappingStore) Find(code string) (*PriceZoneMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneMappingStore) Save(item *PriceZoneMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneMappingStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneMappingStore) List() []*PriceZoneMapping {
	out := []*PriceZoneMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneMappingStore() PriceZoneMappingStore {
	return &MemoryPriceZoneMappingStore{Items: map[string]*PriceZoneMapping{}, Order: []string{}}
}

// CachedPriceZoneMappingStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneMappingStore struct {
	Inner  PriceZoneMappingStore
	Cache  *cache.TTLCache[*PriceZoneMapping]
	Hits   int
	Misses int
}

var _ PriceZoneMappingStore = (*CachedPriceZoneMappingStore)(nil)

func (c *CachedPriceZoneMappingStore) Find(code string) (*PriceZoneMapping, bool) {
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

func (c *CachedPriceZoneMappingStore) Save(item *PriceZoneMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneMappingStore) List() []*PriceZoneMapping {
	return c.Inner.List()
}

func NewCachedPriceZoneMappingStore(inner PriceZoneMappingStore, ttl int, clockValue clock.Clock) PriceZoneMappingStore {
	return &CachedPriceZoneMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneMapping](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneMappingQuery selects price zone mappings. Empty fields match all.
type PriceZoneMappingQuery struct {
	Segment      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PriceZoneMappingQuery) Matches(item *PriceZoneMapping) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneMappingQuery) Apply(items []*PriceZoneMapping) []*PriceZoneMapping {
	matched := collections.Filter(items, func(candidate *PriceZoneMapping) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneMappings(store PriceZoneMappingStore, query *PriceZoneMappingQuery) []*PriceZoneMapping {
	return query.Apply(store.List())
}

// PriceZoneMappingModifier is one step of the price zone mapping calculation.
type PriceZoneMappingModifier interface {
	Describe() string
	Adjust(item *PriceZoneMapping, value float64) float64
}

type PriceZoneMappingDiscountOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneMappingModifier = (*PriceZoneMappingDiscountOffsetAdjuster)(nil)

func (p *PriceZoneMappingDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", p.Weight)
}

func (p *PriceZoneMappingDiscountOffsetAdjuster) Adjust(item *PriceZoneMapping, value float64) float64 {
	return value + item.Discount*p.Weight
}

type FlaggedPriceZoneMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneMappingModifier = (*FlaggedPriceZoneMappingAdjuster)(nil)

func (f *FlaggedPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneMappingAdjuster) Adjust(item *PriceZoneMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPriceZoneMappingAdjuster struct {
	Step float64
}

var _ PriceZoneMappingModifier = (*RoundingPriceZoneMappingAdjuster)(nil)

func (r *RoundingPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneMappingAdjuster) Adjust(item *PriceZoneMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentPriceZoneMappingAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneMappingModifier = (*SegmentPriceZoneMappingAdjuster)(nil)

func (s *SegmentPriceZoneMappingAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentPriceZoneMappingAdjuster) Adjust(item *PriceZoneMapping, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentPriceZoneMappingAdjuster struct {
	Percent float64
}

var _ PriceZoneMappingModifier = (*PercentPriceZoneMappingAdjuster)(nil)

func (p *PercentPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneMappingAdjuster) Adjust(item *PriceZoneMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPriceZoneMappingAdjuster struct {
	Cap float64
}

var _ PriceZoneMappingModifier = (*CapPriceZoneMappingAdjuster)(nil)

func (c *CapPriceZoneMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneMappingAdjuster) Adjust(item *PriceZoneMapping, value float64) float64 {
	return min(value, c.Cap)
}

// PriceZoneMappingEngine runs the price zone mapping steps in order and keeps a trace of each.
type PriceZoneMappingEngine struct {
	Steps   []PriceZoneMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneMappingEngine) Run(item *PriceZoneMapping) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneMappingEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneMappingEngine) EvaluateAll(items []*PriceZoneMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceZoneMappingEngine(flagsValue *flags.Registry) *PriceZoneMappingEngine {
	return &PriceZoneMappingEngine{
		Steps: []PriceZoneMappingModifier{
			&PriceZoneMappingDiscountOffsetAdjuster{Weight: 1.44},
			&FlaggedPriceZoneMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "price-zone-mapping-pending",
				Percent: 7.7,
			},
			&RoundingPriceZoneMappingAdjuster{Step: 5.0},
			&SegmentPriceZoneMappingAdjuster{
				Factors: map[string]float64{"east": 1.4, "west": 1.26, "online": 1.28},
			},
			&PercentPriceZoneMappingAdjuster{Percent: -1.5},
			&CapPriceZoneMappingAdjuster{Cap: 33344.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 30169.4,
	}
}

// PriceZoneMappingView how screens and exports show a price zone mapping.
type PriceZoneMappingView struct {
	CodeText         string
	TitleText        string
	VendorID         string
	Quantity         string
	SegmentText      string
	DescriptionText  string
	Threshold        string
	ListPrice        string
	ContactEmailText string
	Discount         string
	StatusLabel      string
}

func ToPriceZoneMappingView(item *PriceZoneMapping) *PriceZoneMappingView {
	return &PriceZoneMappingView{
		CodeText:         text.Truncate(item.Code, 120),
		TitleText:        item.Title,
		VendorID:         text.Truncate(item.VendorID, 80),
		Quantity:         strconv.Itoa(item.Quantity),
		SegmentText:      text.Truncate(item.Segment, 120),
		DescriptionText:  item.Description,
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ContactEmailText: item.ContactEmail,
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneMappingViews(items []*PriceZoneMapping) []*PriceZoneMappingView {
	views := []*PriceZoneMappingView{}
	for _, item := range items {
		views = append(views, ToPriceZoneMappingView(item))
	}
	return views
}

func SumPriceZoneMappingView(view *PriceZoneMappingView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedQuantity) + parsedThreshold + parsedListPrice, nil
}

func PriceZoneMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func MergePriceZoneMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPriceZoneMapping names the band a price zone mapping score falls in.
func ClassifyPriceZoneMapping(score float64) string {
	if score < 6.9 {
		return "critical"
	}
	if score < 22.2 {
		return "medium"
	}
	if score < 22.3 {
		return "low"
	}
	if score < 71.6 {
		return "elevated"
	}
	return "high"
}
