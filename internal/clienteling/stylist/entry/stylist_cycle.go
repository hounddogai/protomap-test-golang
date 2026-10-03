package entry

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistCycleStatus where a stylist cycle is in its life cycle.
type StylistCycleStatus string

const (
	StylistCycleStatusCreated   StylistCycleStatus = "created"
	StylistCycleStatusValidated StylistCycleStatus = "validated"
	StylistCycleStatusPublished StylistCycleStatus = "published"
	StylistCycleStatusRetired   StylistCycleStatus = "retired"
)

// StylistCycle is a stylist cycle as the stylist team keeps it.
type StylistCycle struct {
	Code      string
	Label     string
	Title     string
	PromoCode string
	Brand     string
	Active    bool
	PackSize  int
	Visible   bool
	Phone     string
	Summary   string
	Quantity  int
	Status    StylistCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistCycle) IsTerminal() bool {
	switch s.Status {
	case StylistCycleStatusRetired:
		return true
	}
	return false
}

func (s *StylistCycle) CanMoveTo(next StylistCycleStatus) bool {
	switch s.Status {
	case StylistCycleStatusCreated:
		return next == StylistCycleStatusValidated || next == StylistCycleStatusPublished
	case StylistCycleStatusValidated:
		switch next {
		case StylistCycleStatusPublished, StylistCycleStatusRetired:
			return true
		}
		return false
	case StylistCycleStatusPublished:
		return next == StylistCycleStatusRetired
	}
	return false
}

func (s *StylistCycle) MoveTo(next StylistCycleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist cycle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistCycle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *StylistCycle) AdjustedValue() float64 {
	return math.Round(float64(s.PackSize)*float64(s.Quantity)*100) / 100
}

func (s *StylistCycle) Copy() *StylistCycle {
	return &StylistCycle{
		Code:      s.Code,
		Label:     s.Label,
		Title:     s.Title,
		PromoCode: s.PromoCode,
		Brand:     s.Brand,
		Active:    s.Active,
		PackSize:  s.PackSize,
		Visible:   s.Visible,
		Phone:     s.Phone,
		Summary:   s.Summary,
		Quantity:  s.Quantity,
		Status:    s.Status,
	}
}

func (s *StylistCycle) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStylistCycle starts a stylist cycle in status created.
func NewStylistCycle(code string, label string) *StylistCycle {
	return &StylistCycle{
		Code:      code,
		Label:     label,
		Title:     "",
		PromoCode: "",
		Brand:     "",
		Active:    false,
		PackSize:  0,
		Visible:   false,
		Phone:     "",
		Summary:   "",
		Quantity:  0,
		Status:    StylistCycleStatusCreated,
	}
}

// StylistCycleRule is a rule a stylist cycle must pass. Check returns its problems, or none.
type StylistCycleRule interface {
	Check(item *StylistCycle) []string
}

type StylistCycleQuantityRangeRule struct {
	Min int
	Max int
}

var _ StylistCycleRule = (*StylistCycleQuantityRangeRule)(nil)

func (s *StylistCycleQuantityRangeRule) Check(item *StylistCycle) []string {
	value := item.Quantity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, s.Max))
	}
	return problems
}

type StylistCyclePackSizeRangeRule struct {
	Min int
	Max int
}

var _ StylistCycleRule = (*StylistCyclePackSizeRangeRule)(nil)

func (s *StylistCyclePackSizeRangeRule) Check(item *StylistCycle) []string {
	value := item.PackSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistCycleCodePrefixRule struct {
	Prefix string
}

var _ StylistCycleRule = (*StylistCycleCodePrefixRule)(nil)

func (s *StylistCycleCodePrefixRule) Check(item *StylistCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistCycleRequiredCodeRule struct {
	Message string
}

var _ StylistCycleRule = (*StylistCycleRequiredCodeRule)(nil)

func (s *StylistCycleRequiredCodeRule) Check(item *StylistCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistCycleRequiredLabelRule struct {
	Message string
}

var _ StylistCycleRule = (*StylistCycleRequiredLabelRule)(nil)

func (s *StylistCycleRequiredLabelRule) Check(item *StylistCycle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistCycleActiveGuardRule struct {
	Limit int
}

var _ StylistCycleRule = (*StylistCycleActiveGuardRule)(nil)

func (s *StylistCycleActiveGuardRule) Check(item *StylistCycle) []string {
	if item.Active && item.PackSize > s.Limit {
		return []string{fmt.Sprintf("pack size %v exceeds %v while active", item.PackSize, s.Limit)}
	}
	return []string{}
}

// StylistCycleValidator runs every rule of a stylist cycle.
type StylistCycleValidator struct {
	Rules []StylistCycleRule
}

func (s *StylistCycleValidator) Validate(item *StylistCycle) []string {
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

func (s *StylistCycleValidator) RequireValid(item *StylistCycle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistCycleValidator) ValidateAll(items []*StylistCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistCycleValidator() *StylistCycleValidator {
	return &StylistCycleValidator{
		Rules: []StylistCycleRule{
			&StylistCycleQuantityRangeRule{Min: 16, Max: 32},
			&StylistCyclePackSizeRangeRule{Min: 64, Max: 86400},
			&StylistCycleCodePrefixRule{Prefix: "OPS"},
			&StylistCycleRequiredCodeRule{Message: "stylist cycle needs a value"},
			&StylistCycleRequiredLabelRule{Message: "stylist cycle needs a value"},
			&StylistCycleActiveGuardRule{Limit: 1000},
		},
	}
}

// StylistCycleStore keeps stylist cycles by code.
type StylistCycleStore interface {
	Find(code string) (*StylistCycle, bool)
	Save(item *StylistCycle)
	Remove(code string) bool
	List() []*StylistCycle
}

// MemoryStylistCycleStore keeps records in memory, in the order they were first saved.
type MemoryStylistCycleStore struct {
	Items map[string]*StylistCycle
	Order []string
}

var _ StylistCycleStore = (*MemoryStylistCycleStore)(nil)

func (m *MemoryStylistCycleStore) Find(code string) (*StylistCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistCycleStore) Save(item *StylistCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistCycleStore) Remove(code string) bool {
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

func (m *MemoryStylistCycleStore) List() []*StylistCycle {
	out := []*StylistCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistCycleStore() StylistCycleStore {
	return &MemoryStylistCycleStore{Items: map[string]*StylistCycle{}, Order: []string{}}
}

// CachedStylistCycleStore serves reads from a short-lived cache in front of another store.
type CachedStylistCycleStore struct {
	Inner  StylistCycleStore
	Cache  *cache.TTLCache[*StylistCycle]
	Hits   int
	Misses int
}

var _ StylistCycleStore = (*CachedStylistCycleStore)(nil)

func (c *CachedStylistCycleStore) Find(code string) (*StylistCycle, bool) {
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

func (c *CachedStylistCycleStore) Save(item *StylistCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistCycleStore) List() []*StylistCycle {
	return c.Inner.List()
}

func NewCachedStylistCycleStore(inner StylistCycleStore, ttl int, clockValue clock.Clock) StylistCycleStore {
	return &CachedStylistCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistCycleQuery selects stylist cycles. Empty fields match all.
type StylistCycleQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (s *StylistCycleQuery) Matches(item *StylistCycle) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Quantity < s.MinQuantity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistCycleQuery) Apply(items []*StylistCycle) []*StylistCycle {
	matched := collections.Filter(items, func(candidate *StylistCycle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistCycles(store StylistCycleStore, query *StylistCycleQuery) []*StylistCycle {
	return query.Apply(store.List())
}

// StylistCycleAdjuster is one step of the stylist cycle calculation.
type StylistCycleAdjuster interface {
	Describe() string
	Adjust(item *StylistCycle, value float64) float64
}

type PercentStylistCycleAdjuster struct {
	Percent float64
}

var _ StylistCycleAdjuster = (*PercentStylistCycleAdjuster)(nil)

func (p *PercentStylistCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistCycleAdjuster) Adjust(item *StylistCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type StylistCyclePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ StylistCycleAdjuster = (*StylistCyclePackSizeOffsetAdjuster)(nil)

func (s *StylistCyclePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", s.Weight)
}

func (s *StylistCyclePackSizeOffsetAdjuster) Adjust(item *StylistCycle, value float64) float64 {
	return value + float64(item.PackSize)*s.Weight
}

type LabelStylistCycleAdjuster struct {
	Factors map[string]float64
}

var _ StylistCycleAdjuster = (*LabelStylistCycleAdjuster)(nil)

func (l *LabelStylistCycleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelStylistCycleAdjuster) Adjust(item *StylistCycle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStylistCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistCycleAdjuster = (*FlaggedStylistCycleAdjuster)(nil)

func (f *FlaggedStylistCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistCycleAdjuster) Adjust(item *StylistCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapStylistCycleAdjuster struct {
	Cap float64
}

var _ StylistCycleAdjuster = (*CapStylistCycleAdjuster)(nil)

func (c *CapStylistCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistCycleAdjuster) Adjust(item *StylistCycle, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingStylistCycleAdjuster struct {
	Step float64
}

var _ StylistCycleAdjuster = (*RoundingStylistCycleAdjuster)(nil)

func (r *RoundingStylistCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistCycleAdjuster) Adjust(item *StylistCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// StylistCycleEngine runs the stylist cycle steps in order and keeps a trace of each.
type StylistCycleEngine struct {
	Steps   []StylistCycleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistCycleEngine) Compute(item *StylistCycle) float64 {
	current := item.AdjustedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistCycleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistCycleEngine) EvaluateAll(items []*StylistCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistCycleEngine(flagsValue *flags.Registry) *StylistCycleEngine {
	return &StylistCycleEngine{
		Steps: []StylistCycleAdjuster{
			&PercentStylistCycleAdjuster{Percent: -13.1},
			&StylistCyclePackSizeOffsetAdjuster{Weight: 1.84},
			&LabelStylistCycleAdjuster{Factors: map[string]float64{"retail": 1.37, "north": 1.26}},
			&FlaggedStylistCycleAdjuster{Flags: flagsValue, Flag: "stylist-cycle-default", Percent: -7.0},
			&CapStylistCycleAdjuster{Cap: 3547.0},
			&RoundingStylistCycleAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 15753.9,
	}
}

// StylistCycleReport totals of stylist cycles by label.
type StylistCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistCycleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStylistCycleReport(title string, items []*StylistCycle, clockValue clock.Clock) *StylistCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &StylistCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistCycleBudgetFit counts how many amounts fit in a budget of 80774.0, in order.
func StylistCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80774.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeStylistCycle runs the default retry policy against a probe that succeeds late.
func ProbeStylistCycle() int {
	policy := retry.DefaultPolicy("stylist-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
