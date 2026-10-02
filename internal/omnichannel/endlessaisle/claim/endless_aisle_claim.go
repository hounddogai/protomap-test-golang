// Package claim holds the endless aisle claim records of omnichannel's endless aisle work, and the rules,
// stores, and calculations around them.
package claim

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

// EndlessAisleClaimStatus where a endless aisle claim is in its life cycle.
type EndlessAisleClaimStatus string

const (
	EndlessAisleClaimStatusDraft     EndlessAisleClaimStatus = "draft"
	EndlessAisleClaimStatusPending   EndlessAisleClaimStatus = "pending"
	EndlessAisleClaimStatusActive    EndlessAisleClaimStatus = "active"
	EndlessAisleClaimStatusSuspended EndlessAisleClaimStatus = "suspended"
	EndlessAisleClaimStatusClosed    EndlessAisleClaimStatus = "closed"
)

// EndlessAisleClaim is a endless aisle claim. Its code is unique within a tenant.
type EndlessAisleClaim struct {
	Code         string
	Name         string
	DiscountRate float64
	LeadTimeDays int
	Approved     bool
	BatchSize    int
	Label        string
	Status       EndlessAisleClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleClaim) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleClaimStatusClosed:
		return true
	}
	return false
}

func (e *EndlessAisleClaim) CanMoveTo(next EndlessAisleClaimStatus) bool {
	switch e.Status {
	case EndlessAisleClaimStatusDraft:
		switch next {
		case EndlessAisleClaimStatusActive:
			return true
		}
		return false
	case EndlessAisleClaimStatusPending:
		return next == EndlessAisleClaimStatusSuspended || next == EndlessAisleClaimStatusClosed
	case EndlessAisleClaimStatusActive:
		switch next {
		case EndlessAisleClaimStatusClosed:
			return true
		}
		return false
	case EndlessAisleClaimStatusSuspended:
		switch next {
		case EndlessAisleClaimStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleClaim) MoveTo(next EndlessAisleClaimStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle claim %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleClaim) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Name)
}

func (e *EndlessAisleClaim) WeightedLoad() float64 {
	return math.Round(float64(e.BatchSize)*e.DiscountRate*100) / 100
}

func (e *EndlessAisleClaim) Copy() *EndlessAisleClaim {
	return &EndlessAisleClaim{
		Code:         e.Code,
		Name:         e.Name,
		DiscountRate: e.DiscountRate,
		LeadTimeDays: e.LeadTimeDays,
		Approved:     e.Approved,
		BatchSize:    e.BatchSize,
		Label:        e.Label,
		Status:       e.Status,
	}
}

func (e *EndlessAisleClaim) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleClaim starts a endless aisle claim in status draft.
func NewEndlessAisleClaim(code string, name string) *EndlessAisleClaim {
	return &EndlessAisleClaim{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		LeadTimeDays: 0,
		Approved:     false,
		BatchSize:    0,
		Label:        "",
		Status:       EndlessAisleClaimStatusDraft,
	}
}

// EndlessAisleClaimRule is a rule a endless aisle claim must pass. Check returns its problems, or none.
type EndlessAisleClaimRule interface {
	Check(item *EndlessAisleClaim) []string
}

type EndlessAisleClaimDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleClaimRule = (*EndlessAisleClaimDiscountRateRangeRule)(nil)

func (e *EndlessAisleClaimDiscountRateRangeRule) Check(item *EndlessAisleClaim) []string {
	value := item.DiscountRate
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleClaimApprovedGuardRule struct {
	Limit float64
}

var _ EndlessAisleClaimRule = (*EndlessAisleClaimApprovedGuardRule)(nil)

func (e *EndlessAisleClaimApprovedGuardRule) Check(item *EndlessAisleClaim) []string {
	if item.Approved && item.DiscountRate > e.Limit {
		return []string{fmt.Sprintf("discount rate %v exceeds %v while approved", item.DiscountRate, e.Limit)}
	}
	return []string{}
}

type EndlessAisleClaimBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleClaimRule = (*EndlessAisleClaimBatchSizeRangeRule)(nil)

func (e *EndlessAisleClaimBatchSizeRangeRule) Check(item *EndlessAisleClaim) []string {
	value := item.BatchSize
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleClaimRequiredLabelRule struct {
	Message string
}

var _ EndlessAisleClaimRule = (*EndlessAisleClaimRequiredLabelRule)(nil)

func (e *EndlessAisleClaimRequiredLabelRule) Check(item *EndlessAisleClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleClaimRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleClaimRule = (*EndlessAisleClaimRequiredCodeRule)(nil)

func (e *EndlessAisleClaimRequiredCodeRule) Check(item *EndlessAisleClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleClaimAllowedCodeRule struct {
	Allowed []string
}

var _ EndlessAisleClaimRule = (*EndlessAisleClaimAllowedCodeRule)(nil)

func (e *EndlessAisleClaimAllowedCodeRule) Check(item *EndlessAisleClaim) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

// EndlessAisleClaimValidator runs every rule of a endless aisle claim.
type EndlessAisleClaimValidator struct {
	Rules []EndlessAisleClaimRule
}

func (e *EndlessAisleClaimValidator) Validate(item *EndlessAisleClaim) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAisleClaimValidator) RequireValid(item *EndlessAisleClaim) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleClaimValidator) ValidateAll(items []*EndlessAisleClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleClaimValidator() *EndlessAisleClaimValidator {
	return &EndlessAisleClaimValidator{
		Rules: []EndlessAisleClaimRule{
			&EndlessAisleClaimDiscountRateRangeRule{Min: 6.5, Max: 893.4},
			&EndlessAisleClaimApprovedGuardRule{Limit: 3.1},
			&EndlessAisleClaimBatchSizeRangeRule{Min: 3600, Max: 86400},
			&EndlessAisleClaimRequiredLabelRule{Message: "endless aisle claim needs an entry"},
			&EndlessAisleClaimRequiredCodeRule{Message: "endless aisle claim needs an entry"},
			&EndlessAisleClaimAllowedCodeRule{Allowed: []string{"fallback", "rolling", "adaptive"}},
		},
	}
}

// EndlessAisleClaimStore keeps endless aisle claims by code.
type EndlessAisleClaimStore interface {
	Find(code string) (*EndlessAisleClaim, bool)
	Save(item *EndlessAisleClaim)
	Remove(code string) bool
	List() []*EndlessAisleClaim
}

// MemoryEndlessAisleClaimStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleClaimStore struct {
	Items map[string]*EndlessAisleClaim
	Order []string
}

var _ EndlessAisleClaimStore = (*MemoryEndlessAisleClaimStore)(nil)

func (m *MemoryEndlessAisleClaimStore) Find(code string) (*EndlessAisleClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleClaimStore) Save(item *EndlessAisleClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleClaimStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleClaimStore) List() []*EndlessAisleClaim {
	out := []*EndlessAisleClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleClaimStore() EndlessAisleClaimStore {
	return &MemoryEndlessAisleClaimStore{Items: map[string]*EndlessAisleClaim{}, Order: []string{}}
}

// CachedEndlessAisleClaimStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleClaimStore struct {
	Inner  EndlessAisleClaimStore
	Cache  *cache.TTLCache[*EndlessAisleClaim]
	Hits   int
	Misses int
}

var _ EndlessAisleClaimStore = (*CachedEndlessAisleClaimStore)(nil)

func (c *CachedEndlessAisleClaimStore) Find(code string) (*EndlessAisleClaim, bool) {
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

func (c *CachedEndlessAisleClaimStore) Save(item *EndlessAisleClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleClaimStore) List() []*EndlessAisleClaim {
	return c.Inner.List()
}

func NewCachedEndlessAisleClaimStore(inner EndlessAisleClaimStore, ttl int, clockValue clock.Clock) EndlessAisleClaimStore {
	return &CachedEndlessAisleClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleClaim](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleClaimQuery selects endless aisle claims. Empty fields match all.
type EndlessAisleClaimQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (e *EndlessAisleClaimQuery) Matches(item *EndlessAisleClaim) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.DiscountRate < e.MinDiscountRate {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleClaimQuery) Apply(items []*EndlessAisleClaim) []*EndlessAisleClaim {
	matched := collections.Filter(items, func(candidate *EndlessAisleClaim) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleClaims(store EndlessAisleClaimStore, query *EndlessAisleClaimQuery) []*EndlessAisleClaim {
	return query.Apply(store.List())
}

// EndlessAisleClaimAdjuster is one step of the endless aisle claim calculation.
type EndlessAisleClaimAdjuster interface {
	Describe() string
	Adjust(item *EndlessAisleClaim, value float64) float64
}

type NameEndlessAisleClaimAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleClaimAdjuster = (*NameEndlessAisleClaimAdjuster)(nil)

func (n *NameEndlessAisleClaimAdjuster) Describe() string {
	return "by name"
}

func (n *NameEndlessAisleClaimAdjuster) Adjust(item *EndlessAisleClaim, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingEndlessAisleClaimAdjuster struct {
	Step float64
}

var _ EndlessAisleClaimAdjuster = (*RoundingEndlessAisleClaimAdjuster)(nil)

func (r *RoundingEndlessAisleClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleClaimAdjuster) Adjust(item *EndlessAisleClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedEndlessAisleClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleClaimAdjuster = (*FlaggedEndlessAisleClaimAdjuster)(nil)

func (f *FlaggedEndlessAisleClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleClaimAdjuster) Adjust(item *EndlessAisleClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentEndlessAisleClaimAdjuster struct {
	Percent float64
}

var _ EndlessAisleClaimAdjuster = (*PercentEndlessAisleClaimAdjuster)(nil)

func (p *PercentEndlessAisleClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleClaimAdjuster) Adjust(item *EndlessAisleClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapEndlessAisleClaimAdjuster struct {
	Cap float64
}

var _ EndlessAisleClaimAdjuster = (*CapEndlessAisleClaimAdjuster)(nil)

func (c *CapEndlessAisleClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleClaimAdjuster) Adjust(item *EndlessAisleClaim, value float64) float64 {
	return min(value, c.Cap)
}

type EndlessAisleClaimDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleClaimAdjuster = (*EndlessAisleClaimDiscountRateOffsetAdjuster)(nil)

func (e *EndlessAisleClaimDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", e.Weight)
}

func (e *EndlessAisleClaimDiscountRateOffsetAdjuster) Adjust(item *EndlessAisleClaim, value float64) float64 {
	return value + item.DiscountRate*e.Weight
}

// EndlessAisleClaimEngine runs the endless aisle claim steps in order and keeps a trace of each.
type EndlessAisleClaimEngine struct {
	Steps   []EndlessAisleClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleClaimEngine) Run(item *EndlessAisleClaim) float64 {
	current := item.WeightedLoad()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleClaimEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleClaimEngine) EvaluateAll(items []*EndlessAisleClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultEndlessAisleClaimEngine(flagsValue *flags.Registry) *EndlessAisleClaimEngine {
	return &EndlessAisleClaimEngine{
		Steps: []EndlessAisleClaimAdjuster{
			&NameEndlessAisleClaimAdjuster{
				Factors: map[string]float64{"south": 0.83, "online": 0.94, "east": 1.28},
			},
			&RoundingEndlessAisleClaimAdjuster{Step: 0.1},
			&FlaggedEndlessAisleClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-claim-primary",
				Percent: 0.2,
			},
			&PercentEndlessAisleClaimAdjuster{Percent: -8.6},
			&CapEndlessAisleClaimAdjuster{Cap: 43837.0},
			&EndlessAisleClaimDiscountRateOffsetAdjuster{Weight: 1.72},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 69729.9,
	}
}

// EndlessAisleClaimView how screens and exports show a endless aisle claim.
type EndlessAisleClaimView struct {
	Code             string
	Name             string
	DiscountRateText string
	LeadTimeDays     string
	Approved         string
	BatchSize        string
	LabelText        string
	StatusLabel      string
}

func ToEndlessAisleClaimView(item *EndlessAisleClaim) *EndlessAisleClaimView {
	return &EndlessAisleClaimView{
		Code:             item.Code,
		Name:             text.Truncate(item.Name, 80),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		Approved:         fmt.Sprintf("%v", item.Approved),
		BatchSize:        strconv.Itoa(item.BatchSize),
		LabelText:        item.Label,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleClaimViews(items []*EndlessAisleClaim) []*EndlessAisleClaimView {
	views := []*EndlessAisleClaimView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleClaimView(item))
	}
	return views
}

func SumEndlessAisleClaimView(view *EndlessAisleClaimView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedDiscountRate + float64(parsedLeadTimeDays) + float64(parsedBatchSize), nil
}

func EndlessAisleClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func EndlessAisleClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.39
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func EndlessAisleClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeEndlessAisleClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
