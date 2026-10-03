package variance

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

// StrictOnboardingNoticeStatus where a strict onboarding notice is in its life cycle.
type StrictOnboardingNoticeStatus string

const (
	StrictOnboardingNoticeStatusIdle     StrictOnboardingNoticeStatus = "idle"
	StrictOnboardingNoticeStatusWarming  StrictOnboardingNoticeStatus = "warming"
	StrictOnboardingNoticeStatusReady    StrictOnboardingNoticeStatus = "ready"
	StrictOnboardingNoticeStatusDraining StrictOnboardingNoticeStatus = "draining"
	StrictOnboardingNoticeStatusStopped  StrictOnboardingNoticeStatus = "stopped"
)

// StrictOnboardingNotice is the record of a strict onboarding notice and its current status.
type StrictOnboardingNotice struct {
	Code         string
	Label        string
	Score        float64
	Description  string
	UpdatedAt    int
	StartsAt     int
	ContactEmail string
	Status       StrictOnboardingNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictOnboardingNotice) IsTerminal() bool {
	switch s.Status {
	case StrictOnboardingNoticeStatusStopped:
		return true
	}
	return false
}

func (s *StrictOnboardingNotice) CanMoveTo(next StrictOnboardingNoticeStatus) bool {
	switch s.Status {
	case StrictOnboardingNoticeStatusIdle:
		return next == StrictOnboardingNoticeStatusDraining
	case StrictOnboardingNoticeStatusWarming:
		return next == StrictOnboardingNoticeStatusReady
	case StrictOnboardingNoticeStatusReady:
		switch next {
		case StrictOnboardingNoticeStatusStopped:
			return true
		}
		return false
	case StrictOnboardingNoticeStatusDraining:
		switch next {
		case StrictOnboardingNoticeStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StrictOnboardingNotice) MoveTo(next StrictOnboardingNoticeStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict onboarding notice %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *StrictOnboardingNotice) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "strict onboarding notice", s.Code)
}

func (s *StrictOnboardingNotice) NetTotal() float64 {
	return math.Round((float64(s.StartsAt)-s.Score)*100) / 100
}

func (s *StrictOnboardingNotice) Copy() *StrictOnboardingNotice {
	return &StrictOnboardingNotice{
		Code:         s.Code,
		Label:        s.Label,
		Score:        s.Score,
		Description:  s.Description,
		UpdatedAt:    s.UpdatedAt,
		StartsAt:     s.StartsAt,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *StrictOnboardingNotice) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStrictOnboardingNotice starts a strict onboarding notice in status idle.
func NewStrictOnboardingNotice(code string, label string) *StrictOnboardingNotice {
	return &StrictOnboardingNotice{
		Code:         code,
		Label:        label,
		Score:        0.0,
		Description:  "",
		UpdatedAt:    0,
		StartsAt:     0,
		ContactEmail: "",
		Status:       StrictOnboardingNoticeStatusIdle,
	}
}

// StrictOnboardingNoticeRule is a rule a strict onboarding notice must pass. Check returns its problems, or
// none.
type StrictOnboardingNoticeRule interface {
	Check(item *StrictOnboardingNotice) []string
}

type StrictOnboardingNoticeDescriptionLengthRule struct {
	MaxLength int
}

var _ StrictOnboardingNoticeRule = (*StrictOnboardingNoticeDescriptionLengthRule)(nil)

func (s *StrictOnboardingNoticeDescriptionLengthRule) Check(item *StrictOnboardingNotice) []string {
	size := len(item.Description)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictOnboardingNoticeCodeLengthRule struct {
	MaxLength int
}

var _ StrictOnboardingNoticeRule = (*StrictOnboardingNoticeCodeLengthRule)(nil)

func (s *StrictOnboardingNoticeCodeLengthRule) Check(item *StrictOnboardingNotice) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictOnboardingNoticeScoreRangeRule struct {
	Min float64
	Max float64
}

var _ StrictOnboardingNoticeRule = (*StrictOnboardingNoticeScoreRangeRule)(nil)

func (s *StrictOnboardingNoticeScoreRangeRule) Check(item *StrictOnboardingNotice) []string {
	value := item.Score
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, s.Max))
	}
	return problems
}

type StrictOnboardingNoticeStartsAtRangeRule struct {
	Min int
	Max int
}

var _ StrictOnboardingNoticeRule = (*StrictOnboardingNoticeStartsAtRangeRule)(nil)

func (s *StrictOnboardingNoticeStartsAtRangeRule) Check(item *StrictOnboardingNotice) []string {
	value := item.StartsAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// StrictOnboardingNoticeValidator runs every rule of a strict onboarding notice.
type StrictOnboardingNoticeValidator struct {
	Rules []StrictOnboardingNoticeRule
}

func (s *StrictOnboardingNoticeValidator) Validate(item *StrictOnboardingNotice) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictOnboardingNoticeValidator) RequireValid(item *StrictOnboardingNotice) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictOnboardingNoticeValidator) ValidateAll(items []*StrictOnboardingNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictOnboardingNoticeValidator() *StrictOnboardingNoticeValidator {
	return &StrictOnboardingNoticeValidator{
		Rules: []StrictOnboardingNoticeRule{
			&StrictOnboardingNoticeDescriptionLengthRule{MaxLength: 1000},
			&StrictOnboardingNoticeCodeLengthRule{MaxLength: 80},
			&StrictOnboardingNoticeScoreRangeRule{Min: 1.2, Max: 543.9},
			&StrictOnboardingNoticeStartsAtRangeRule{Min: 16, Max: 120},
		},
	}
}

// StrictOnboardingNoticeStore keeps strict onboarding notices by code.
type StrictOnboardingNoticeStore interface {
	Find(code string) (*StrictOnboardingNotice, bool)
	Save(item *StrictOnboardingNotice)
	Remove(code string) bool
	List() []*StrictOnboardingNotice
}

// MemoryStrictOnboardingNoticeStore keeps records in memory, in the order they were first saved.
type MemoryStrictOnboardingNoticeStore struct {
	Items map[string]*StrictOnboardingNotice
	Order []string
}

var _ StrictOnboardingNoticeStore = (*MemoryStrictOnboardingNoticeStore)(nil)

func (m *MemoryStrictOnboardingNoticeStore) Find(code string) (*StrictOnboardingNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictOnboardingNoticeStore) Save(item *StrictOnboardingNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictOnboardingNoticeStore) Remove(code string) bool {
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

func (m *MemoryStrictOnboardingNoticeStore) List() []*StrictOnboardingNotice {
	out := []*StrictOnboardingNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictOnboardingNoticeStore() StrictOnboardingNoticeStore {
	return &MemoryStrictOnboardingNoticeStore{Items: map[string]*StrictOnboardingNotice{}, Order: []string{}}
}

// CachedStrictOnboardingNoticeStore serves reads from a short-lived cache in front of another store.
type CachedStrictOnboardingNoticeStore struct {
	Inner  StrictOnboardingNoticeStore
	Cache  *cache.TTLCache[*StrictOnboardingNotice]
	Hits   int
	Misses int
}

var _ StrictOnboardingNoticeStore = (*CachedStrictOnboardingNoticeStore)(nil)

func (c *CachedStrictOnboardingNoticeStore) Find(code string) (*StrictOnboardingNotice, bool) {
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

func (c *CachedStrictOnboardingNoticeStore) Save(item *StrictOnboardingNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictOnboardingNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictOnboardingNoticeStore) List() []*StrictOnboardingNotice {
	return c.Inner.List()
}

func NewCachedStrictOnboardingNoticeStore(inner StrictOnboardingNoticeStore, ttl int, clockValue clock.Clock) StrictOnboardingNoticeStore {
	return &CachedStrictOnboardingNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictOnboardingNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictOnboardingNoticeQuery selects strict onboarding notices. Empty fields match all.
type StrictOnboardingNoticeQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *StrictOnboardingNoticeQuery) Matches(item *StrictOnboardingNotice) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictOnboardingNoticeQuery) Apply(items []*StrictOnboardingNotice) []*StrictOnboardingNotice {
	matched := collections.Filter(items, func(candidate *StrictOnboardingNotice) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictOnboardingNotices(store StrictOnboardingNoticeStore, query *StrictOnboardingNoticeQuery) []*StrictOnboardingNotice {
	return query.Apply(store.List())
}

// StrictOnboardingNoticeModifier is one step of the strict onboarding notice calculation.
type StrictOnboardingNoticeModifier interface {
	Describe() string
	Adjust(item *StrictOnboardingNotice, value float64) float64
}

type PercentStrictOnboardingNoticeAdjuster struct {
	Percent float64
}

var _ StrictOnboardingNoticeModifier = (*PercentStrictOnboardingNoticeAdjuster)(nil)

func (p *PercentStrictOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictOnboardingNoticeAdjuster) Adjust(item *StrictOnboardingNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingStrictOnboardingNoticeAdjuster struct {
	Step float64
}

var _ StrictOnboardingNoticeModifier = (*RoundingStrictOnboardingNoticeAdjuster)(nil)

func (r *RoundingStrictOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictOnboardingNoticeAdjuster) Adjust(item *StrictOnboardingNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelStrictOnboardingNoticeAdjuster struct {
	Factors map[string]float64
}

var _ StrictOnboardingNoticeModifier = (*LabelStrictOnboardingNoticeAdjuster)(nil)

func (l *LabelStrictOnboardingNoticeAdjuster) Describe() string {
	return "by label"
}

func (l *LabelStrictOnboardingNoticeAdjuster) Adjust(item *StrictOnboardingNotice, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredStrictOnboardingNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictOnboardingNoticeModifier = (*TieredStrictOnboardingNoticeAdjuster)(nil)

func (tsona *TieredStrictOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsona.Bounds))
}

func (tsona *TieredStrictOnboardingNoticeAdjuster) Adjust(item *StrictOnboardingNotice, value float64) float64 {
	for index := range len(tsona.Bounds) {
		if value <= tsona.Bounds[index] && index < len(tsona.Rates) {
			return value * tsona.Rates[index]
		}
	}
	return value
}

type CapStrictOnboardingNoticeAdjuster struct {
	Cap float64
}

var _ StrictOnboardingNoticeModifier = (*CapStrictOnboardingNoticeAdjuster)(nil)

func (c *CapStrictOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictOnboardingNoticeAdjuster) Adjust(item *StrictOnboardingNotice, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedStrictOnboardingNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictOnboardingNoticeModifier = (*FlaggedStrictOnboardingNoticeAdjuster)(nil)

func (f *FlaggedStrictOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictOnboardingNoticeAdjuster) Adjust(item *StrictOnboardingNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StrictOnboardingNoticeEngine runs the strict onboarding notice steps in order and keeps a trace of each.
type StrictOnboardingNoticeEngine struct {
	Steps   []StrictOnboardingNoticeModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictOnboardingNoticeEngine) Compute(item *StrictOnboardingNotice) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictOnboardingNoticeEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictOnboardingNoticeEngine) EvaluateAll(items []*StrictOnboardingNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictOnboardingNoticeEngine(flagsValue *flags.Registry) *StrictOnboardingNoticeEngine {
	return &StrictOnboardingNoticeEngine{
		Steps: []StrictOnboardingNoticeModifier{
			&PercentStrictOnboardingNoticeAdjuster{Percent: -19.6},
			&RoundingStrictOnboardingNoticeAdjuster{Step: 0.5},
			&LabelStrictOnboardingNoticeAdjuster{Factors: map[string]float64{"west": 1.25, "retail": 1.12}},
			&TieredStrictOnboardingNoticeAdjuster{
				Bounds: []float64{3409.0, 3732.0, 4295.0, 9519.0},
				Rates:  []float64{0.84, 0.82, 0.8, 1.02},
			},
			&CapStrictOnboardingNoticeAdjuster{Cap: 37687.0},
			&FlaggedStrictOnboardingNoticeAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-onboarding-notice-legacy",
				Percent: -1.6,
			},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 72258.8,
	}
}

// StrictOnboardingNoticeView how screens and exports show a strict onboarding notice.
type StrictOnboardingNoticeView struct {
	Code             string
	Label            string
	ScoreText        string
	Description      string
	UpdatedAt        string
	StartsAt         string
	ContactEmailText string
	StatusLabel      string
}

func ToStrictOnboardingNoticeView(item *StrictOnboardingNotice) *StrictOnboardingNoticeView {
	return &StrictOnboardingNoticeView{
		Code:             item.Code,
		Label:            item.Label,
		ScoreText:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		Description:      text.Truncate(item.Description, 40),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		StartsAt:         strconv.Itoa(item.StartsAt),
		ContactEmailText: item.ContactEmail,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToStrictOnboardingNoticeViews(items []*StrictOnboardingNotice) []*StrictOnboardingNoticeView {
	views := []*StrictOnboardingNoticeView{}
	for _, item := range items {
		views = append(views, ToStrictOnboardingNoticeView(item))
	}
	return views
}

func SumStrictOnboardingNoticeView(view *StrictOnboardingNoticeView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedScore + float64(parsedUpdatedAt) + float64(parsedStartsAt), nil
}

func StrictOnboardingNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeStrictOnboardingNoticeCode puts a strict onboarding notice code in its canonical SON- form.
func NormalizeStrictOnboardingNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SON-") {
		return clean
	}
	return fmt.Sprintf("SON-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StrictOnboardingNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// StrictOnboardingNoticeBudgetFit counts how many amounts fit in a budget of 2473.0, in order.
func StrictOnboardingNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2473.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
