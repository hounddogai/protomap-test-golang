// Package proposal holds the seller tier proposal records of marketplace's seller tier work, and the rules,
// stores, and calculations around them.
package proposal

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierProposalStatus where a seller tier proposal is in its life cycle.
type SellerTierProposalStatus string

const (
	SellerTierProposalStatusIdle     SellerTierProposalStatus = "idle"
	SellerTierProposalStatusWarming  SellerTierProposalStatus = "warming"
	SellerTierProposalStatusReady    SellerTierProposalStatus = "ready"
	SellerTierProposalStatusDraining SellerTierProposalStatus = "draining"
	SellerTierProposalStatusStopped  SellerTierProposalStatus = "stopped"
)

// SellerTierProposal is the record of a seller tier proposal and its current status.
type SellerTierProposal struct {
	Code         string
	Label        string
	Brand        string
	UpdatedAt    int
	WindowDays   int
	Segment      string
	Channel      string
	ReorderPoint int
	Status       SellerTierProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierProposal) IsTerminal() bool {
	switch s.Status {
	case SellerTierProposalStatusStopped:
		return true
	}
	return false
}

func (s *SellerTierProposal) CanMoveTo(next SellerTierProposalStatus) bool {
	switch s.Status {
	case SellerTierProposalStatusIdle:
		switch next {
		case SellerTierProposalStatusReady:
			return true
		}
		return false
	case SellerTierProposalStatusWarming:
		return next == SellerTierProposalStatusStopped
	case SellerTierProposalStatusReady:
		return next == SellerTierProposalStatusDraining || next == SellerTierProposalStatusStopped
	case SellerTierProposalStatusDraining:
		return next == SellerTierProposalStatusStopped
	}
	return false
}

func (s *SellerTierProposal) MoveTo(next SellerTierProposalStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier proposal %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierProposal) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SellerTierProposal) WeightedTotal() float64 {
	return math.Round(float64(s.UpdatedAt)*float64(s.ReorderPoint)*100) / 100
}

func (s *SellerTierProposal) Copy() *SellerTierProposal {
	return &SellerTierProposal{
		Code:         s.Code,
		Label:        s.Label,
		Brand:        s.Brand,
		UpdatedAt:    s.UpdatedAt,
		WindowDays:   s.WindowDays,
		Segment:      s.Segment,
		Channel:      s.Channel,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *SellerTierProposal) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSellerTierProposal starts a seller tier proposal in status idle.
func NewSellerTierProposal(code string, label string) *SellerTierProposal {
	return &SellerTierProposal{
		Code:         code,
		Label:        label,
		Brand:        "",
		UpdatedAt:    0,
		WindowDays:   0,
		Segment:      "",
		Channel:      "",
		ReorderPoint: 0,
		Status:       SellerTierProposalStatusIdle,
	}
}

// SellerTierProposalRule is a rule a seller tier proposal must pass. Check returns its problems, or none.
type SellerTierProposalRule interface {
	Check(item *SellerTierProposal) []string
}

type SellerTierProposalRequiredSegmentRule struct {
	Message string
}

var _ SellerTierProposalRule = (*SellerTierProposalRequiredSegmentRule)(nil)

func (s *SellerTierProposalRequiredSegmentRule) Check(item *SellerTierProposal) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierProposalBrandLengthRule struct {
	MaxLength int
}

var _ SellerTierProposalRule = (*SellerTierProposalBrandLengthRule)(nil)

func (s *SellerTierProposalBrandLengthRule) Check(item *SellerTierProposal) []string {
	size := len(item.Brand)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierProposalUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ SellerTierProposalRule = (*SellerTierProposalUpdatedAtRangeRule)(nil)

func (s *SellerTierProposalUpdatedAtRangeRule) Check(item *SellerTierProposal) []string {
	value := item.UpdatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierProposalSegmentLengthRule struct {
	MaxLength int
}

var _ SellerTierProposalRule = (*SellerTierProposalSegmentLengthRule)(nil)

func (s *SellerTierProposalSegmentLengthRule) Check(item *SellerTierProposal) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierProposalAllowedBrandRule struct {
	Allowed []string
}

var _ SellerTierProposalRule = (*SellerTierProposalAllowedBrandRule)(nil)

func (s *SellerTierProposalAllowedBrandRule) Check(item *SellerTierProposal) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is not allowed", item.Brand)}
	}
	return []string{}
}

// SellerTierProposalValidator runs every rule of a seller tier proposal.
type SellerTierProposalValidator struct {
	Rules []SellerTierProposalRule
}

func (s *SellerTierProposalValidator) Validate(item *SellerTierProposal) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SellerTierProposalValidator) RequireValid(item *SellerTierProposal) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierProposalValidator) ValidateAll(items []*SellerTierProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierProposalValidator() *SellerTierProposalValidator {
	return &SellerTierProposalValidator{
		Rules: []SellerTierProposalRule{
			&SellerTierProposalRequiredSegmentRule{Message: "seller tier proposal needs an entry"},
			&SellerTierProposalBrandLengthRule{MaxLength: 120},
			&SellerTierProposalUpdatedAtRangeRule{Min: 1000, Max: 3600},
			&SellerTierProposalSegmentLengthRule{MaxLength: 32},
			&SellerTierProposalAllowedBrandRule{Allowed: []string{"capped"}},
		},
	}
}

// SellerTierProposalStore keeps seller tier proposals by code.
type SellerTierProposalStore interface {
	Find(code string) (*SellerTierProposal, bool)
	Save(item *SellerTierProposal)
	Remove(code string) bool
	List() []*SellerTierProposal
}

// MemorySellerTierProposalStore keeps records in memory, in the order they were first saved.
type MemorySellerTierProposalStore struct {
	Items map[string]*SellerTierProposal
	Order []string
}

var _ SellerTierProposalStore = (*MemorySellerTierProposalStore)(nil)

func (m *MemorySellerTierProposalStore) Find(code string) (*SellerTierProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierProposalStore) Save(item *SellerTierProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierProposalStore) Remove(code string) bool {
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

func (m *MemorySellerTierProposalStore) List() []*SellerTierProposal {
	out := []*SellerTierProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierProposalStore() SellerTierProposalStore {
	return &MemorySellerTierProposalStore{Items: map[string]*SellerTierProposal{}, Order: []string{}}
}

// CachedSellerTierProposalStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierProposalStore struct {
	Inner  SellerTierProposalStore
	Cache  *cache.TTLCache[*SellerTierProposal]
	Hits   int
	Misses int
}

var _ SellerTierProposalStore = (*CachedSellerTierProposalStore)(nil)

func (c *CachedSellerTierProposalStore) Find(code string) (*SellerTierProposal, bool) {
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

func (c *CachedSellerTierProposalStore) Save(item *SellerTierProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierProposalStore) List() []*SellerTierProposal {
	return c.Inner.List()
}

func NewCachedSellerTierProposalStore(inner SellerTierProposalStore, ttl int, clockValue clock.Clock) SellerTierProposalStore {
	return &CachedSellerTierProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierProposal](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierProposalQuery selects seller tier proposals. Empty fields match all.
type SellerTierProposalQuery struct {
	Segment         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *SellerTierProposalQuery) Matches(item *SellerTierProposal) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierProposalQuery) Apply(items []*SellerTierProposal) []*SellerTierProposal {
	matched := collections.Filter(items, func(candidate *SellerTierProposal) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierProposals(store SellerTierProposalStore, query *SellerTierProposalQuery) []*SellerTierProposal {
	return query.Apply(store.List())
}

// SellerTierProposalFactor is one step of the seller tier proposal calculation.
type SellerTierProposalFactor interface {
	Describe() string
	Adjust(item *SellerTierProposal, value float64) float64
}

type PercentSellerTierProposalAdjuster struct {
	Percent float64
}

var _ SellerTierProposalFactor = (*PercentSellerTierProposalAdjuster)(nil)

func (p *PercentSellerTierProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierProposalAdjuster) Adjust(item *SellerTierProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SellerTierProposalReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierProposalFactor = (*SellerTierProposalReorderPointOffsetAdjuster)(nil)

func (s *SellerTierProposalReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", s.Weight)
}

func (s *SellerTierProposalReorderPointOffsetAdjuster) Adjust(item *SellerTierProposal, value float64) float64 {
	return value + float64(item.ReorderPoint)*s.Weight
}

type FlaggedSellerTierProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierProposalFactor = (*FlaggedSellerTierProposalAdjuster)(nil)

func (f *FlaggedSellerTierProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierProposalAdjuster) Adjust(item *SellerTierProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSellerTierProposalAdjuster struct {
	Cap float64
}

var _ SellerTierProposalFactor = (*CapSellerTierProposalAdjuster)(nil)

func (c *CapSellerTierProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierProposalAdjuster) Adjust(item *SellerTierProposal, value float64) float64 {
	return min(value, c.Cap)
}

// SellerTierProposalEngine runs the seller tier proposal steps in order and keeps a trace of each.
type SellerTierProposalEngine struct {
	Steps   []SellerTierProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierProposalEngine) Compute(item *SellerTierProposal) float64 {
	current := item.WeightedTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SellerTierProposalEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierProposalEngine) EvaluateAll(items []*SellerTierProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierProposalEngine(flagsValue *flags.Registry) *SellerTierProposalEngine {
	return &SellerTierProposalEngine{
		Steps: []SellerTierProposalFactor{
			&PercentSellerTierProposalAdjuster{Percent: 2.7},
			&SellerTierProposalReorderPointOffsetAdjuster{Weight: 0.54},
			&FlaggedSellerTierProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-proposal-weighted",
				Percent: -6.4,
			},
			&CapSellerTierProposalAdjuster{Cap: 13909.0},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 84002.6,
	}
}

// SellerTierProposalView how screens and exports show a seller tier proposal.
type SellerTierProposalView struct {
	Code          string
	Label         string
	BrandText     string
	UpdatedAtText string
	WindowDays    string
	SegmentText   string
	Channel       string
	ReorderPoint  string
	StatusLabel   string
}

func ToSellerTierProposalView(item *SellerTierProposal) *SellerTierProposalView {
	return &SellerTierProposalView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 120),
		BrandText:     text.Truncate(item.Brand, 40),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		WindowDays:    strconv.Itoa(item.WindowDays),
		SegmentText:   item.Segment,
		Channel:       item.Channel,
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierProposalViews(items []*SellerTierProposal) []*SellerTierProposalView {
	views := []*SellerTierProposalView{}
	for _, item := range items {
		views = append(views, ToSellerTierProposalView(item))
	}
	return views
}

func SumSellerTierProposalView(view *SellerTierProposalView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedWindowDays) + float64(parsedReorderPoint), nil
}

func SellerTierProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func SellerTierProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
