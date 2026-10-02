package template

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictReconciliationMappingStatus where a strict reconciliation mapping is in its life cycle.
type StrictReconciliationMappingStatus string

const (
	StrictReconciliationMappingStatusNew     StrictReconciliationMappingStatus = "new"
	StrictReconciliationMappingStatusQueued  StrictReconciliationMappingStatus = "queued"
	StrictReconciliationMappingStatusRunning StrictReconciliationMappingStatus = "running"
	StrictReconciliationMappingStatusDone    StrictReconciliationMappingStatus = "done"
	StrictReconciliationMappingStatusFailed  StrictReconciliationMappingStatus = "failed"
)

// StrictReconciliationMapping is one strict reconciliation mapping, with what the planners need to act on it.
type StrictReconciliationMapping struct {
	Code      string
	Title     string
	Margin    float64
	Visible   bool
	SKU       string
	Checksum  string
	ListPrice float64
	OwnerID   string
	Status    StrictReconciliationMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictReconciliationMapping) IsTerminal() bool {
	switch s.Status {
	case StrictReconciliationMappingStatusFailed:
		return true
	}
	return false
}

func (s *StrictReconciliationMapping) CanMoveTo(next StrictReconciliationMappingStatus) bool {
	switch s.Status {
	case StrictReconciliationMappingStatusNew:
		switch next {
		case StrictReconciliationMappingStatusQueued, StrictReconciliationMappingStatusFailed:
			return true
		}
		return false
	case StrictReconciliationMappingStatusQueued:
		switch next {
		case StrictReconciliationMappingStatusRunning, StrictReconciliationMappingStatusDone:
			return true
		}
		return false
	case StrictReconciliationMappingStatusRunning:
		switch next {
		case StrictReconciliationMappingStatusDone, StrictReconciliationMappingStatusFailed:
			return true
		}
		return false
	case StrictReconciliationMappingStatusDone:
		return next == StrictReconciliationMappingStatusFailed
	}
	return false
}

func (s *StrictReconciliationMapping) MoveTo(next StrictReconciliationMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict reconciliation mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictReconciliationMapping) Label() string {
	return fmt.Sprintf("%v %v", "strict reconciliation mapping", s.Code)
}

func (s *StrictReconciliationMapping) NetTotal() float64 {
	return math.Round((s.Margin+s.ListPrice)*100) / 100
}

func (s *StrictReconciliationMapping) Copy() *StrictReconciliationMapping {
	return &StrictReconciliationMapping{
		Code:      s.Code,
		Title:     s.Title,
		Margin:    s.Margin,
		Visible:   s.Visible,
		SKU:       s.SKU,
		Checksum:  s.Checksum,
		ListPrice: s.ListPrice,
		OwnerID:   s.OwnerID,
		Status:    s.Status,
	}
}

func (s *StrictReconciliationMapping) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictReconciliationMapping starts a strict reconciliation mapping in status new.
func NewStrictReconciliationMapping(code string, title string) *StrictReconciliationMapping {
	return &StrictReconciliationMapping{
		Code:      code,
		Title:     title,
		Margin:    0.0,
		Visible:   false,
		SKU:       "",
		Checksum:  "",
		ListPrice: 0.0,
		OwnerID:   "",
		Status:    StrictReconciliationMappingStatusNew,
	}
}

// StrictReconciliationMappingRule is a rule a strict reconciliation mapping must pass. Check returns its
// problems, or none.
type StrictReconciliationMappingRule interface {
	Check(item *StrictReconciliationMapping) []string
}

type StrictReconciliationMappingListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ StrictReconciliationMappingRule = (*StrictReconciliationMappingListPriceRangeRule)(nil)

func (s *StrictReconciliationMappingListPriceRangeRule) Check(item *StrictReconciliationMapping) []string {
	value := item.ListPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictReconciliationMappingCodePrefixRule struct {
	Prefix string
}

var _ StrictReconciliationMappingRule = (*StrictReconciliationMappingCodePrefixRule)(nil)

func (s *StrictReconciliationMappingCodePrefixRule) Check(item *StrictReconciliationMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictReconciliationMappingRequiredChecksumRule struct {
	Message string
}

var _ StrictReconciliationMappingRule = (*StrictReconciliationMappingRequiredChecksumRule)(nil)

func (s *StrictReconciliationMappingRequiredChecksumRule) Check(item *StrictReconciliationMapping) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictReconciliationMappingRequiredTitleRule struct {
	Message string
}

var _ StrictReconciliationMappingRule = (*StrictReconciliationMappingRequiredTitleRule)(nil)

func (s *StrictReconciliationMappingRequiredTitleRule) Check(item *StrictReconciliationMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictReconciliationMappingTitleLengthRule struct {
	MaxLength int
}

var _ StrictReconciliationMappingRule = (*StrictReconciliationMappingTitleLengthRule)(nil)

func (s *StrictReconciliationMappingTitleLengthRule) Check(item *StrictReconciliationMapping) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictReconciliationMappingValidator runs every rule of a strict reconciliation mapping.
type StrictReconciliationMappingValidator struct {
	Rules []StrictReconciliationMappingRule
}

func (s *StrictReconciliationMappingValidator) Validate(item *StrictReconciliationMapping) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictReconciliationMappingValidator) RequireValid(item *StrictReconciliationMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictReconciliationMappingValidator) ValidateAll(items []*StrictReconciliationMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictReconciliationMappingValidator() *StrictReconciliationMappingValidator {
	return &StrictReconciliationMappingValidator{
		Rules: []StrictReconciliationMappingRule{
			&StrictReconciliationMappingListPriceRangeRule{Min: 2.9, Max: 4714.6},
			&StrictReconciliationMappingCodePrefixRule{Prefix: "X"},
			&StrictReconciliationMappingRequiredChecksumRule{
				Message: "strict reconciliation mapping needs this field",
			},
			&StrictReconciliationMappingRequiredTitleRule{
				Message: "strict reconciliation mapping needs an entry",
			},
			&StrictReconciliationMappingTitleLengthRule{MaxLength: 255},
		},
	}
}

// StrictReconciliationMappingStore keeps strict reconciliation mappings by code.
type StrictReconciliationMappingStore interface {
	Find(code string) (*StrictReconciliationMapping, bool)
	Save(item *StrictReconciliationMapping)
	Remove(code string) bool
	List() []*StrictReconciliationMapping
}

// MemoryStrictReconciliationMappingStore keeps records in memory, in the order they were first saved.
type MemoryStrictReconciliationMappingStore struct {
	Items map[string]*StrictReconciliationMapping
	Order []string
}

var _ StrictReconciliationMappingStore = (*MemoryStrictReconciliationMappingStore)(nil)

func (m *MemoryStrictReconciliationMappingStore) Find(code string) (*StrictReconciliationMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictReconciliationMappingStore) Save(item *StrictReconciliationMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictReconciliationMappingStore) Remove(code string) bool {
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

func (m *MemoryStrictReconciliationMappingStore) List() []*StrictReconciliationMapping {
	out := []*StrictReconciliationMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictReconciliationMappingStore() StrictReconciliationMappingStore {
	return &MemoryStrictReconciliationMappingStore{
		Items: map[string]*StrictReconciliationMapping{},
		Order: []string{},
	}
}

// CachedStrictReconciliationMappingStore serves reads from a short-lived cache in front of another store.
type CachedStrictReconciliationMappingStore struct {
	Inner  StrictReconciliationMappingStore
	Cache  *cache.TTLCache[*StrictReconciliationMapping]
	Hits   int
	Misses int
}

var _ StrictReconciliationMappingStore = (*CachedStrictReconciliationMappingStore)(nil)

func (c *CachedStrictReconciliationMappingStore) Find(code string) (*StrictReconciliationMapping, bool) {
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

func (c *CachedStrictReconciliationMappingStore) Save(item *StrictReconciliationMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictReconciliationMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictReconciliationMappingStore) List() []*StrictReconciliationMapping {
	return c.Inner.List()
}

func NewCachedStrictReconciliationMappingStore(inner StrictReconciliationMappingStore, ttl int, clockValue clock.Clock) StrictReconciliationMappingStore {
	return &CachedStrictReconciliationMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictReconciliationMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictReconciliationMappingQuery selects strict reconciliation mappings. Empty fields match all.
type StrictReconciliationMappingQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *StrictReconciliationMappingQuery) Matches(item *StrictReconciliationMapping) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictReconciliationMappingQuery) Apply(items []*StrictReconciliationMapping) []*StrictReconciliationMapping {
	matched := collections.Filter(items, func(candidate *StrictReconciliationMapping) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictReconciliationMappings(store StrictReconciliationMappingStore, query *StrictReconciliationMappingQuery) []*StrictReconciliationMapping {
	return query.Apply(store.List())
}

// StrictReconciliationMappingModifier is one step of the strict reconciliation mapping calculation.
type StrictReconciliationMappingModifier interface {
	Describe() string
	Adjust(item *StrictReconciliationMapping, value float64) float64
}

type TieredStrictReconciliationMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictReconciliationMappingModifier = (*TieredStrictReconciliationMappingAdjuster)(nil)

func (tsrma *TieredStrictReconciliationMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsrma.Bounds))
}

func (tsrma *TieredStrictReconciliationMappingAdjuster) Adjust(item *StrictReconciliationMapping, value float64) float64 {
	for index := range len(tsrma.Bounds) {
		if value <= tsrma.Bounds[index] && index < len(tsrma.Rates) {
			return value * tsrma.Rates[index]
		}
	}
	return value
}

type PercentStrictReconciliationMappingAdjuster struct {
	Percent float64
}

var _ StrictReconciliationMappingModifier = (*PercentStrictReconciliationMappingAdjuster)(nil)

func (p *PercentStrictReconciliationMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictReconciliationMappingAdjuster) Adjust(item *StrictReconciliationMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type StrictReconciliationMappingListPriceOffsetAdjuster struct {
	Weight float64
}

var _ StrictReconciliationMappingModifier = (*StrictReconciliationMappingListPriceOffsetAdjuster)(nil)

func (s *StrictReconciliationMappingListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", s.Weight)
}

func (s *StrictReconciliationMappingListPriceOffsetAdjuster) Adjust(item *StrictReconciliationMapping, value float64) float64 {
	return value + item.ListPrice*s.Weight
}

type FlaggedStrictReconciliationMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictReconciliationMappingModifier = (*FlaggedStrictReconciliationMappingAdjuster)(nil)

func (f *FlaggedStrictReconciliationMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictReconciliationMappingAdjuster) Adjust(item *StrictReconciliationMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StrictReconciliationMappingEngine runs the strict reconciliation mapping steps in order and keeps a trace
// of each.
type StrictReconciliationMappingEngine struct {
	Steps   []StrictReconciliationMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictReconciliationMappingEngine) Evaluate(item *StrictReconciliationMapping) float64 {
	current := item.NetTotal()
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

func (s *StrictReconciliationMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictReconciliationMappingEngine) EvaluateAll(items []*StrictReconciliationMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictReconciliationMappingEngine(flagsValue *flags.Registry) *StrictReconciliationMappingEngine {
	return &StrictReconciliationMappingEngine{
		Steps: []StrictReconciliationMappingModifier{
			&TieredStrictReconciliationMappingAdjuster{
				Bounds: []float64{899.0, 4533.0, 5330.0, 7845.0},
				Rates:  []float64{0.85, 0.82, 0.9, 1.17},
			},
			&PercentStrictReconciliationMappingAdjuster{Percent: 10.5},
			&StrictReconciliationMappingListPriceOffsetAdjuster{Weight: 1.42},
			&FlaggedStrictReconciliationMappingAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-reconciliation-mapping-pending",
				Percent: 5.1,
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 93543.0,
	}
}

// StrictReconciliationMappingView how screens and exports show a strict reconciliation mapping.
type StrictReconciliationMappingView struct {
	CodeText    string
	Title       string
	Margin      string
	Visible     string
	SKU         string
	Checksum    string
	ListPrice   string
	OwnerID     string
	StatusLabel string
}

func ToStrictReconciliationMappingView(item *StrictReconciliationMapping) *StrictReconciliationMappingView {
	return &StrictReconciliationMappingView{
		CodeText:    text.Truncate(item.Code, 64),
		Title:       text.Truncate(item.Title, 40),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Visible:     fmt.Sprintf("%v", item.Visible),
		SKU:         item.SKU,
		Checksum:    item.Checksum,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		OwnerID:     item.OwnerID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToStrictReconciliationMappingViews(items []*StrictReconciliationMapping) []*StrictReconciliationMappingView {
	views := []*StrictReconciliationMappingView{}
	for _, item := range items {
		views = append(views, ToStrictReconciliationMappingView(item))
	}
	return views
}

func SumStrictReconciliationMappingView(view *StrictReconciliationMappingView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedMargin + parsedListPrice, nil
}

// ProbeStrictReconciliationMapping runs the default retry policy against a probe that succeeds late.
func ProbeStrictReconciliationMapping() int {
	policy := retry.DefaultPolicy("strict-reconciliation-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeStrictReconciliationMappingCode puts a strict reconciliation mapping code in its canonical SRM-
// form.
func NormalizeStrictReconciliationMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SRM-") {
		return clean
	}
	return fmt.Sprintf("SRM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// StrictReconciliationMappingBudgetFit counts how many amounts fit in a budget of 48576.0, in order.
func StrictReconciliationMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48576.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StrictReconciliationMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
