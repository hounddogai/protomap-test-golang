package digest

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

// SellerTierAllocationStatus where a seller tier allocation is in its life cycle.
type SellerTierAllocationStatus string

const (
	SellerTierAllocationStatusNew     SellerTierAllocationStatus = "new"
	SellerTierAllocationStatusQueued  SellerTierAllocationStatus = "queued"
	SellerTierAllocationStatusRunning SellerTierAllocationStatus = "running"
	SellerTierAllocationStatusDone    SellerTierAllocationStatus = "done"
	SellerTierAllocationStatusFailed  SellerTierAllocationStatus = "failed"
)

// SellerTierAllocation is a seller tier allocation as the seller tier team keeps it.
type SellerTierAllocation struct {
	Code         string
	Label        string
	Sequence     int
	DiscountRate float64
	Phone        string
	Revision     int
	Status       SellerTierAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierAllocation) IsTerminal() bool {
	switch s.Status {
	case SellerTierAllocationStatusFailed:
		return true
	}
	return false
}

func (s *SellerTierAllocation) CanMoveTo(next SellerTierAllocationStatus) bool {
	switch s.Status {
	case SellerTierAllocationStatusNew:
		switch next {
		case SellerTierAllocationStatusDone, SellerTierAllocationStatusFailed:
			return true
		}
		return false
	case SellerTierAllocationStatusQueued:
		switch next {
		case SellerTierAllocationStatusRunning:
			return true
		}
		return false
	case SellerTierAllocationStatusRunning:
		switch next {
		case SellerTierAllocationStatusFailed:
			return true
		}
		return false
	case SellerTierAllocationStatusDone:
		return next == SellerTierAllocationStatusFailed
	}
	return false
}

func (s *SellerTierAllocation) MoveTo(next SellerTierAllocationStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier allocation %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *SellerTierAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "seller tier allocation", s.Code)
}

func (s *SellerTierAllocation) NetExposure() float64 {
	return math.Round(s.DiscountRate*float64(s.Sequence)*100) / 100
}

func (s *SellerTierAllocation) Copy() *SellerTierAllocation {
	return &SellerTierAllocation{
		Code:         s.Code,
		Label:        s.Label,
		Sequence:     s.Sequence,
		DiscountRate: s.DiscountRate,
		Phone:        s.Phone,
		Revision:     s.Revision,
		Status:       s.Status,
	}
}

func (s *SellerTierAllocation) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSellerTierAllocation starts a seller tier allocation in status new.
func NewSellerTierAllocation(code string, label string) *SellerTierAllocation {
	return &SellerTierAllocation{
		Code:         code,
		Label:        label,
		Sequence:     0,
		DiscountRate: 0.0,
		Phone:        "",
		Revision:     0,
		Status:       SellerTierAllocationStatusNew,
	}
}

// SellerTierAllocationRule is a rule a seller tier allocation must pass. Check returns its problems, or none.
type SellerTierAllocationRule interface {
	Check(item *SellerTierAllocation) []string
}

type SellerTierAllocationLabelLengthRule struct {
	MaxLength int
}

var _ SellerTierAllocationRule = (*SellerTierAllocationLabelLengthRule)(nil)

func (s *SellerTierAllocationLabelLengthRule) Check(item *SellerTierAllocation) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAllocationCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierAllocationRule = (*SellerTierAllocationCodeLengthRule)(nil)

func (s *SellerTierAllocationCodeLengthRule) Check(item *SellerTierAllocation) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAllocationAllowedCodeRule struct {
	Allowed []string
}

var _ SellerTierAllocationRule = (*SellerTierAllocationAllowedCodeRule)(nil)

func (s *SellerTierAllocationAllowedCodeRule) Check(item *SellerTierAllocation) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type SellerTierAllocationCodePrefixRule struct {
	Prefix string
}

var _ SellerTierAllocationRule = (*SellerTierAllocationCodePrefixRule)(nil)

func (s *SellerTierAllocationCodePrefixRule) Check(item *SellerTierAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SellerTierAllocationSequenceRangeRule struct {
	Min int
	Max int
}

var _ SellerTierAllocationRule = (*SellerTierAllocationSequenceRangeRule)(nil)

func (s *SellerTierAllocationSequenceRangeRule) Check(item *SellerTierAllocation) []string {
	value := item.Sequence
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SellerTierAllocationValidator runs every rule of a seller tier allocation.
type SellerTierAllocationValidator struct {
	Rules []SellerTierAllocationRule
}

func (s *SellerTierAllocationValidator) Validate(item *SellerTierAllocation) []string {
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

func (s *SellerTierAllocationValidator) RequireValid(item *SellerTierAllocation) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierAllocationValidator) ValidateAll(items []*SellerTierAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierAllocationValidator() *SellerTierAllocationValidator {
	return &SellerTierAllocationValidator{
		Rules: []SellerTierAllocationRule{
			&SellerTierAllocationLabelLengthRule{MaxLength: 64},
			&SellerTierAllocationCodeLengthRule{MaxLength: 3600},
			&SellerTierAllocationAllowedCodeRule{Allowed: []string{"manual"}},
			&SellerTierAllocationCodePrefixRule{Prefix: "Q"},
			&SellerTierAllocationSequenceRangeRule{Min: 1000, Max: 3600},
		},
	}
}

// SellerTierAllocationStore keeps seller tier allocations by code.
type SellerTierAllocationStore interface {
	Find(code string) (*SellerTierAllocation, bool)
	Save(item *SellerTierAllocation)
	Remove(code string) bool
	List() []*SellerTierAllocation
}

// MemorySellerTierAllocationStore keeps records in memory, in the order they were first saved.
type MemorySellerTierAllocationStore struct {
	Items map[string]*SellerTierAllocation
	Order []string
}

var _ SellerTierAllocationStore = (*MemorySellerTierAllocationStore)(nil)

func (m *MemorySellerTierAllocationStore) Find(code string) (*SellerTierAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierAllocationStore) Save(item *SellerTierAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierAllocationStore) Remove(code string) bool {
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

func (m *MemorySellerTierAllocationStore) List() []*SellerTierAllocation {
	out := []*SellerTierAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierAllocationStore() SellerTierAllocationStore {
	return &MemorySellerTierAllocationStore{Items: map[string]*SellerTierAllocation{}, Order: []string{}}
}

// CachedSellerTierAllocationStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierAllocationStore struct {
	Inner  SellerTierAllocationStore
	Cache  *cache.TTLCache[*SellerTierAllocation]
	Hits   int
	Misses int
}

var _ SellerTierAllocationStore = (*CachedSellerTierAllocationStore)(nil)

func (c *CachedSellerTierAllocationStore) Find(code string) (*SellerTierAllocation, bool) {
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

func (c *CachedSellerTierAllocationStore) Save(item *SellerTierAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierAllocationStore) List() []*SellerTierAllocation {
	return c.Inner.List()
}

func NewCachedSellerTierAllocationStore(inner SellerTierAllocationStore, ttl int, clockValue clock.Clock) SellerTierAllocationStore {
	return &CachedSellerTierAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierAllocationQuery selects seller tier allocations. Empty fields match all.
type SellerTierAllocationQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (s *SellerTierAllocationQuery) Matches(item *SellerTierAllocation) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Revision < s.MinRevision {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierAllocationQuery) Apply(items []*SellerTierAllocation) []*SellerTierAllocation {
	matched := collections.Filter(items, func(candidate *SellerTierAllocation) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierAllocations(store SellerTierAllocationStore, query *SellerTierAllocationQuery) []*SellerTierAllocation {
	return query.Apply(store.List())
}

// SellerTierAllocationAdjuster is one step of the seller tier allocation calculation.
type SellerTierAllocationAdjuster interface {
	Describe() string
	Adjust(item *SellerTierAllocation, value float64) float64
}

type SellerTierAllocationDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierAllocationAdjuster = (*SellerTierAllocationDiscountRateOffsetAdjuster)(nil)

func (s *SellerTierAllocationDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", s.Weight)
}

func (s *SellerTierAllocationDiscountRateOffsetAdjuster) Adjust(item *SellerTierAllocation, value float64) float64 {
	return value + item.DiscountRate*s.Weight
}

type LabelSellerTierAllocationAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierAllocationAdjuster = (*LabelSellerTierAllocationAdjuster)(nil)

func (l *LabelSellerTierAllocationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSellerTierAllocationAdjuster) Adjust(item *SellerTierAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedSellerTierAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierAllocationAdjuster = (*FlaggedSellerTierAllocationAdjuster)(nil)

func (f *FlaggedSellerTierAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierAllocationAdjuster) Adjust(item *SellerTierAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSellerTierAllocationAdjuster struct {
	Cap float64
}

var _ SellerTierAllocationAdjuster = (*CapSellerTierAllocationAdjuster)(nil)

func (c *CapSellerTierAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierAllocationAdjuster) Adjust(item *SellerTierAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type PercentSellerTierAllocationAdjuster struct {
	Percent float64
}

var _ SellerTierAllocationAdjuster = (*PercentSellerTierAllocationAdjuster)(nil)

func (p *PercentSellerTierAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierAllocationAdjuster) Adjust(item *SellerTierAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SellerTierAllocationEngine runs the seller tier allocation steps in order and keeps a trace of each.
type SellerTierAllocationEngine struct {
	Steps   []SellerTierAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierAllocationEngine) Run(item *SellerTierAllocation) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierAllocationEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierAllocationEngine) EvaluateAll(items []*SellerTierAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSellerTierAllocationEngine(flagsValue *flags.Registry) *SellerTierAllocationEngine {
	return &SellerTierAllocationEngine{
		Steps: []SellerTierAllocationAdjuster{
			&SellerTierAllocationDiscountRateOffsetAdjuster{Weight: 1.32},
			&LabelSellerTierAllocationAdjuster{Factors: map[string]float64{"east": 1.18, "west": 1.19}},
			&FlaggedSellerTierAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-allocation-global",
				Percent: -0.7,
			},
			&CapSellerTierAllocationAdjuster{Cap: 4110.0},
			&PercentSellerTierAllocationAdjuster{Percent: 5.8},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 16380.5,
	}
}

// SellerTierAllocationView how screens and exports show a seller tier allocation.
type SellerTierAllocationView struct {
	Code         string
	Label        string
	Sequence     string
	DiscountRate string
	PhoneText    string
	RevisionText string
	StatusLabel  string
}

func ToSellerTierAllocationView(item *SellerTierAllocation) *SellerTierAllocationView {
	return &SellerTierAllocationView{
		Code:         text.Truncate(item.Code, 40),
		Label:        item.Label,
		Sequence:     strconv.Itoa(item.Sequence),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		PhoneText:    item.Phone,
		RevisionText: strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierAllocationViews(items []*SellerTierAllocation) []*SellerTierAllocationView {
	views := []*SellerTierAllocationView{}
	for _, item := range items {
		views = append(views, ToSellerTierAllocationView(item))
	}
	return views
}

func SumSellerTierAllocationView(view *SellerTierAllocationView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedSequence) + parsedDiscountRate + float64(parsedRevision), nil
}

// NormalizeSellerTierAllocationCode puts a seller tier allocation code in its canonical STA- form.
func NormalizeSellerTierAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STA-") {
		return clean
	}
	return fmt.Sprintf("STA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SellerTierAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
