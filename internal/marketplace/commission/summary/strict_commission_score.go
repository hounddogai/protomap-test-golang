package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictCommissionScoreStatus where a strict commission score is in its life cycle.
type StrictCommissionScoreStatus string

const (
	StrictCommissionScoreStatusIdle     StrictCommissionScoreStatus = "idle"
	StrictCommissionScoreStatusWarming  StrictCommissionScoreStatus = "warming"
	StrictCommissionScoreStatusReady    StrictCommissionScoreStatus = "ready"
	StrictCommissionScoreStatusDraining StrictCommissionScoreStatus = "draining"
	StrictCommissionScoreStatusStopped  StrictCommissionScoreStatus = "stopped"
)

// StrictCommissionScore is a strict commission score. Its code is unique within a tenant.
type StrictCommissionScore struct {
	Code       string
	Name       string
	Priority   int
	MarginRate float64
	Attempts   int
	Approved   bool
	Attributes map[string]string
	VendorID   string
	Locale     string
	ShelfCode  string
	Channel    string
	Status     StrictCommissionScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictCommissionScore) IsTerminal() bool {
	switch s.Status {
	case StrictCommissionScoreStatusStopped:
		return true
	}
	return false
}

func (s *StrictCommissionScore) CanMoveTo(next StrictCommissionScoreStatus) bool {
	switch s.Status {
	case StrictCommissionScoreStatusIdle:
		return next == StrictCommissionScoreStatusReady || next == StrictCommissionScoreStatusStopped
	case StrictCommissionScoreStatusWarming:
		switch next {
		case StrictCommissionScoreStatusReady:
			return true
		}
		return false
	case StrictCommissionScoreStatusReady:
		return next == StrictCommissionScoreStatusDraining || next == StrictCommissionScoreStatusStopped
	case StrictCommissionScoreStatusDraining:
		switch next {
		case StrictCommissionScoreStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StrictCommissionScore) MoveTo(next StrictCommissionScoreStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict commission score %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictCommissionScore) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *StrictCommissionScore) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StrictCommissionScore) ProjectedLoad() float64 {
	return math.Round((s.MarginRate-float64(s.Priority))*100) / 100
}

func (s *StrictCommissionScore) Copy() *StrictCommissionScore {
	return &StrictCommissionScore{
		Code:       s.Code,
		Name:       s.Name,
		Priority:   s.Priority,
		MarginRate: s.MarginRate,
		Attempts:   s.Attempts,
		Approved:   s.Approved,
		Attributes: s.Attributes,
		VendorID:   s.VendorID,
		Locale:     s.Locale,
		ShelfCode:  s.ShelfCode,
		Channel:    s.Channel,
		Status:     s.Status,
	}
}

func (s *StrictCommissionScore) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewStrictCommissionScore starts a strict commission score in status idle.
func NewStrictCommissionScore(code string, name string) *StrictCommissionScore {
	return &StrictCommissionScore{
		Code:       code,
		Name:       name,
		Priority:   0,
		MarginRate: 0.0,
		Attempts:   0,
		Approved:   false,
		Attributes: map[string]string{},
		VendorID:   "",
		Locale:     "",
		ShelfCode:  "",
		Channel:    "",
		Status:     StrictCommissionScoreStatusIdle,
	}
}

// StrictCommissionScoreRule is a rule a strict commission score must pass. Check returns its problems, or
// none.
type StrictCommissionScoreRule interface {
	Check(item *StrictCommissionScore) []string
}

type StrictCommissionScoreRequiredCodeRule struct {
	Message string
}

var _ StrictCommissionScoreRule = (*StrictCommissionScoreRequiredCodeRule)(nil)

func (s *StrictCommissionScoreRequiredCodeRule) Check(item *StrictCommissionScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictCommissionScoreNameLengthRule struct {
	MaxLength int
}

var _ StrictCommissionScoreRule = (*StrictCommissionScoreNameLengthRule)(nil)

func (s *StrictCommissionScoreNameLengthRule) Check(item *StrictCommissionScore) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictCommissionScoreVendorIDLengthRule struct {
	MaxLength int
}

var _ StrictCommissionScoreRule = (*StrictCommissionScoreVendorIDLengthRule)(nil)

func (s *StrictCommissionScoreVendorIDLengthRule) Check(item *StrictCommissionScore) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictCommissionScoreValidator runs every rule of a strict commission score.
type StrictCommissionScoreValidator struct {
	Rules []StrictCommissionScoreRule
}

func (s *StrictCommissionScoreValidator) Validate(item *StrictCommissionScore) []string {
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

func (s *StrictCommissionScoreValidator) RequireValid(item *StrictCommissionScore) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictCommissionScoreValidator) ValidateAll(items []*StrictCommissionScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictCommissionScoreValidator() *StrictCommissionScoreValidator {
	return &StrictCommissionScoreValidator{
		Rules: []StrictCommissionScoreRule{
			&StrictCommissionScoreRequiredCodeRule{Message: "strict commission score needs this field"},
			&StrictCommissionScoreNameLengthRule{MaxLength: 255},
			&StrictCommissionScoreVendorIDLengthRule{MaxLength: 1000},
		},
	}
}

// StrictCommissionScoreStore keeps strict commission scores by code.
type StrictCommissionScoreStore interface {
	Find(code string) (*StrictCommissionScore, bool)
	Save(item *StrictCommissionScore)
	Remove(code string) bool
	List() []*StrictCommissionScore
}

// MemoryStrictCommissionScoreStore keeps records in memory, in the order they were first saved.
type MemoryStrictCommissionScoreStore struct {
	Items map[string]*StrictCommissionScore
	Order []string
}

var _ StrictCommissionScoreStore = (*MemoryStrictCommissionScoreStore)(nil)

func (m *MemoryStrictCommissionScoreStore) Find(code string) (*StrictCommissionScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictCommissionScoreStore) Save(item *StrictCommissionScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictCommissionScoreStore) Remove(code string) bool {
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

func (m *MemoryStrictCommissionScoreStore) List() []*StrictCommissionScore {
	out := []*StrictCommissionScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictCommissionScoreStore() StrictCommissionScoreStore {
	return &MemoryStrictCommissionScoreStore{Items: map[string]*StrictCommissionScore{}, Order: []string{}}
}

// CachedStrictCommissionScoreStore serves reads from a short-lived cache in front of another store.
type CachedStrictCommissionScoreStore struct {
	Inner  StrictCommissionScoreStore
	Cache  *cache.TTLCache[*StrictCommissionScore]
	Hits   int
	Misses int
}

var _ StrictCommissionScoreStore = (*CachedStrictCommissionScoreStore)(nil)

func (c *CachedStrictCommissionScoreStore) Find(code string) (*StrictCommissionScore, bool) {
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

func (c *CachedStrictCommissionScoreStore) Save(item *StrictCommissionScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictCommissionScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictCommissionScoreStore) List() []*StrictCommissionScore {
	return c.Inner.List()
}

func NewCachedStrictCommissionScoreStore(inner StrictCommissionScoreStore, ttl int, clockValue clock.Clock) StrictCommissionScoreStore {
	return &CachedStrictCommissionScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictCommissionScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictCommissionScoreQuery selects strict commission scores. Empty fields match all.
type StrictCommissionScoreQuery struct {
	Locale      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *StrictCommissionScoreQuery) Matches(item *StrictCommissionScore) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictCommissionScoreQuery) Apply(items []*StrictCommissionScore) []*StrictCommissionScore {
	matched := collections.Filter(items, func(candidate *StrictCommissionScore) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictCommissionScores(store StrictCommissionScoreStore, query *StrictCommissionScoreQuery) []*StrictCommissionScore {
	return query.Apply(store.List())
}

// StrictCommissionScoreFactor is one step of the strict commission score calculation.
type StrictCommissionScoreFactor interface {
	Describe() string
	Adjust(item *StrictCommissionScore, value float64) float64
}

type StrictCommissionScorePriorityOffsetAdjuster struct {
	Weight float64
}

var _ StrictCommissionScoreFactor = (*StrictCommissionScorePriorityOffsetAdjuster)(nil)

func (s *StrictCommissionScorePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", s.Weight)
}

func (s *StrictCommissionScorePriorityOffsetAdjuster) Adjust(item *StrictCommissionScore, value float64) float64 {
	return value + float64(item.Priority)*s.Weight
}

type PercentStrictCommissionScoreAdjuster struct {
	Percent float64
}

var _ StrictCommissionScoreFactor = (*PercentStrictCommissionScoreAdjuster)(nil)

func (p *PercentStrictCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictCommissionScoreAdjuster) Adjust(item *StrictCommissionScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocaleStrictCommissionScoreAdjuster struct {
	Factors map[string]float64
}

var _ StrictCommissionScoreFactor = (*LocaleStrictCommissionScoreAdjuster)(nil)

func (l *LocaleStrictCommissionScoreAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleStrictCommissionScoreAdjuster) Adjust(item *StrictCommissionScore, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingStrictCommissionScoreAdjuster struct {
	Step float64
}

var _ StrictCommissionScoreFactor = (*RoundingStrictCommissionScoreAdjuster)(nil)

func (r *RoundingStrictCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictCommissionScoreAdjuster) Adjust(item *StrictCommissionScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedStrictCommissionScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictCommissionScoreFactor = (*FlaggedStrictCommissionScoreAdjuster)(nil)

func (f *FlaggedStrictCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictCommissionScoreAdjuster) Adjust(item *StrictCommissionScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumStrictCommissionScoreAdjuster struct {
	Minimum float64
}

var _ StrictCommissionScoreFactor = (*MinimumStrictCommissionScoreAdjuster)(nil)

func (m *MinimumStrictCommissionScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictCommissionScoreAdjuster) Adjust(item *StrictCommissionScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// StrictCommissionScoreEngine runs the strict commission score steps in order and keeps a trace of each.
type StrictCommissionScoreEngine struct {
	Steps   []StrictCommissionScoreFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictCommissionScoreEngine) Price(item *StrictCommissionScore) float64 {
	current := item.ProjectedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictCommissionScoreEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictCommissionScoreEngine) EvaluateAll(items []*StrictCommissionScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStrictCommissionScoreEngine(flagsValue *flags.Registry) *StrictCommissionScoreEngine {
	return &StrictCommissionScoreEngine{
		Steps: []StrictCommissionScoreFactor{
			&StrictCommissionScorePriorityOffsetAdjuster{Weight: 0.7},
			&PercentStrictCommissionScoreAdjuster{Percent: 9.8},
			&LocaleStrictCommissionScoreAdjuster{Factors: map[string]float64{"north": 0.81}},
			&RoundingStrictCommissionScoreAdjuster{Step: 0.25},
			&FlaggedStrictCommissionScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-commission-score-capped",
				Percent: -1.7,
			},
			&MinimumStrictCommissionScoreAdjuster{Minimum: 49.5},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 65675.2,
	}
}

// StrictCommissionScoreView how screens and exports show a strict commission score.
type StrictCommissionScoreView struct {
	CodeText     string
	Name         string
	PriorityText string
	MarginRate   string
	Attempts     string
	Approved     string
	VendorID     string
	LocaleText   string
	ShelfCode    string
	ChannelText  string
	StatusLabel  string
}

func ToStrictCommissionScoreView(item *StrictCommissionScore) *StrictCommissionScoreView {
	return &StrictCommissionScoreView{
		CodeText:     item.Code,
		Name:         item.Name,
		PriorityText: strconv.Itoa(item.Priority),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		Approved:     fmt.Sprintf("%v", item.Approved),
		VendorID:     text.Truncate(item.VendorID, 120),
		LocaleText:   text.Truncate(item.Locale, 40),
		ShelfCode:    item.ShelfCode,
		ChannelText:  item.Channel,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictCommissionScoreViews(items []*StrictCommissionScore) []*StrictCommissionScoreView {
	views := []*StrictCommissionScoreView{}
	for _, item := range items {
		views = append(views, ToStrictCommissionScoreView(item))
	}
	return views
}

func SumStrictCommissionScoreView(view *StrictCommissionScoreView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedPriority) + parsedMarginRate + float64(parsedAttempts), nil
}

func StrictCommissionScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeStrictCommissionScore runs the default retry policy against a probe that succeeds late.
func ProbeStrictCommissionScore() int {
	policy := retry.DefaultPolicy("strict-commission-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeStrictCommissionScoreCode puts a strict commission score code in its canonical SCS- form.
func NormalizeStrictCommissionScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCS-") {
		return clean
	}
	return fmt.Sprintf("SCS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StrictCommissionScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.28
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
