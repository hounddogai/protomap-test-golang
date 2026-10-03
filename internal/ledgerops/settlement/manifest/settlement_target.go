package manifest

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

// SettlementTargetStatus where a settlement target is in its life cycle.
type SettlementTargetStatus string

const (
	SettlementTargetStatusRequested SettlementTargetStatus = "requested"
	SettlementTargetStatusGranted   SettlementTargetStatus = "granted"
	SettlementTargetStatusRevoked   SettlementTargetStatus = "revoked"
	SettlementTargetStatusExpired   SettlementTargetStatus = "expired"
)

// SettlementTarget is a settlement target as the settlement team keeps it.
type SettlementTarget struct {
	Code         string
	Title        string
	BatchSize    int
	StartsAt     int
	Attributes   map[string]string
	Tags         []string
	LeadTimeDays int
	Aisle        string
	Name         string
	Brand        string
	Status       SettlementTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementTarget) IsTerminal() bool {
	switch s.Status {
	case SettlementTargetStatusExpired:
		return true
	}
	return false
}

func (s *SettlementTarget) CanMoveTo(next SettlementTargetStatus) bool {
	switch s.Status {
	case SettlementTargetStatusRequested:
		switch next {
		case SettlementTargetStatusGranted, SettlementTargetStatusRevoked:
			return true
		}
		return false
	case SettlementTargetStatusGranted:
		return next == SettlementTargetStatusExpired
	case SettlementTargetStatusRevoked:
		switch next {
		case SettlementTargetStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementTarget) MoveTo(next SettlementTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementTarget) Label() string {
	return fmt.Sprintf("%v %v", "settlement target", s.Code)
}

func (s *SettlementTarget) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SettlementTarget) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SettlementTarget) WeightedValue() float64 {
	return math.Round(float64(s.LeadTimeDays)*float64(s.StartsAt)*100) / 100
}

func (s *SettlementTarget) Copy() *SettlementTarget {
	return &SettlementTarget{
		Code:         s.Code,
		Title:        s.Title,
		BatchSize:    s.BatchSize,
		StartsAt:     s.StartsAt,
		Attributes:   s.Attributes,
		Tags:         s.Tags,
		LeadTimeDays: s.LeadTimeDays,
		Aisle:        s.Aisle,
		Name:         s.Name,
		Brand:        s.Brand,
		Status:       s.Status,
	}
}

func (s *SettlementTarget) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSettlementTarget starts a settlement target in status requested.
func NewSettlementTarget(code string, title string) *SettlementTarget {
	return &SettlementTarget{
		Code:         code,
		Title:        title,
		BatchSize:    0,
		StartsAt:     0,
		Attributes:   map[string]string{},
		Tags:         []string{},
		LeadTimeDays: 0,
		Aisle:        "",
		Name:         "",
		Brand:        "",
		Status:       SettlementTargetStatusRequested,
	}
}

// SettlementTargetRule is a rule a settlement target must pass. Check returns its problems, or none.
type SettlementTargetRule interface {
	Check(item *SettlementTarget) []string
}

type SettlementTargetTitleLengthRule struct {
	MaxLength int
}

var _ SettlementTargetRule = (*SettlementTargetTitleLengthRule)(nil)

func (s *SettlementTargetTitleLengthRule) Check(item *SettlementTarget) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementTargetStartsAtRangeRule struct {
	Min int
	Max int
}

var _ SettlementTargetRule = (*SettlementTargetStartsAtRangeRule)(nil)

func (s *SettlementTargetStartsAtRangeRule) Check(item *SettlementTarget) []string {
	value := item.StartsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementTargetRequiredTitleRule struct {
	Message string
}

var _ SettlementTargetRule = (*SettlementTargetRequiredTitleRule)(nil)

func (s *SettlementTargetRequiredTitleRule) Check(item *SettlementTarget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementTargetLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ SettlementTargetRule = (*SettlementTargetLeadTimeDaysRangeRule)(nil)

func (s *SettlementTargetLeadTimeDaysRangeRule) Check(item *SettlementTarget) []string {
	value := item.LeadTimeDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementTargetRequiredAisleRule struct {
	Message string
}

var _ SettlementTargetRule = (*SettlementTargetRequiredAisleRule)(nil)

func (s *SettlementTargetRequiredAisleRule) Check(item *SettlementTarget) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementTargetCodeLengthRule struct {
	MaxLength int
}

var _ SettlementTargetRule = (*SettlementTargetCodeLengthRule)(nil)

func (s *SettlementTargetCodeLengthRule) Check(item *SettlementTarget) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SettlementTargetValidator runs every rule of a settlement target.
type SettlementTargetValidator struct {
	Rules []SettlementTargetRule
}

func (s *SettlementTargetValidator) Validate(item *SettlementTarget) []string {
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

func (s *SettlementTargetValidator) RequireValid(item *SettlementTarget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementTargetValidator) ValidateAll(items []*SettlementTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementTargetValidator() *SettlementTargetValidator {
	return &SettlementTargetValidator{
		Rules: []SettlementTargetRule{
			&SettlementTargetTitleLengthRule{MaxLength: 32},
			&SettlementTargetStartsAtRangeRule{Min: 16, Max: 3600},
			&SettlementTargetRequiredTitleRule{Message: "settlement target needs an entry"},
			&SettlementTargetLeadTimeDaysRangeRule{Min: 64, Max: 86400},
			&SettlementTargetRequiredAisleRule{Message: "settlement target needs an entry"},
			&SettlementTargetCodeLengthRule{MaxLength: 80},
		},
	}
}

// SettlementTargetStore keeps settlement targets by code.
type SettlementTargetStore interface {
	Find(code string) (*SettlementTarget, bool)
	Save(item *SettlementTarget)
	Remove(code string) bool
	List() []*SettlementTarget
}

// MemorySettlementTargetStore keeps records in memory, in the order they were first saved.
type MemorySettlementTargetStore struct {
	Items map[string]*SettlementTarget
	Order []string
}

var _ SettlementTargetStore = (*MemorySettlementTargetStore)(nil)

func (m *MemorySettlementTargetStore) Find(code string) (*SettlementTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementTargetStore) Save(item *SettlementTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementTargetStore) Remove(code string) bool {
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

func (m *MemorySettlementTargetStore) List() []*SettlementTarget {
	out := []*SettlementTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementTargetStore() SettlementTargetStore {
	return &MemorySettlementTargetStore{Items: map[string]*SettlementTarget{}, Order: []string{}}
}

// CachedSettlementTargetStore serves reads from a short-lived cache in front of another store.
type CachedSettlementTargetStore struct {
	Inner  SettlementTargetStore
	Cache  *cache.TTLCache[*SettlementTarget]
	Hits   int
	Misses int
}

var _ SettlementTargetStore = (*CachedSettlementTargetStore)(nil)

func (c *CachedSettlementTargetStore) Find(code string) (*SettlementTarget, bool) {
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

func (c *CachedSettlementTargetStore) Save(item *SettlementTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementTargetStore) List() []*SettlementTarget {
	return c.Inner.List()
}

func NewCachedSettlementTargetStore(inner SettlementTargetStore, ttl int, clockValue clock.Clock) SettlementTargetStore {
	return &CachedSettlementTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementTargetQuery selects settlement targets. Empty fields match all.
type SettlementTargetQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *SettlementTargetQuery) Matches(item *SettlementTarget) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementTargetQuery) Apply(items []*SettlementTarget) []*SettlementTarget {
	matched := collections.Filter(items, func(candidate *SettlementTarget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementTargets(store SettlementTargetStore, query *SettlementTargetQuery) []*SettlementTarget {
	return query.Apply(store.List())
}

// SettlementTargetStep is one step of the settlement target calculation.
type SettlementTargetStep interface {
	Describe() string
	Adjust(item *SettlementTarget, value float64) float64
}

type FlaggedSettlementTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementTargetStep = (*FlaggedSettlementTargetAdjuster)(nil)

func (f *FlaggedSettlementTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementTargetAdjuster) Adjust(item *SettlementTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSettlementTargetAdjuster struct {
	Minimum float64
}

var _ SettlementTargetStep = (*MinimumSettlementTargetAdjuster)(nil)

func (m *MinimumSettlementTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementTargetAdjuster) Adjust(item *SettlementTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSettlementTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementTargetStep = (*TieredSettlementTargetAdjuster)(nil)

func (tsta *TieredSettlementTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsta.Bounds))
}

func (tsta *TieredSettlementTargetAdjuster) Adjust(item *SettlementTarget, value float64) float64 {
	for index := range len(tsta.Bounds) {
		if value <= tsta.Bounds[index] && index < len(tsta.Rates) {
			return value * tsta.Rates[index]
		}
	}
	return value
}

// SettlementTargetEngine runs the settlement target steps in order and keeps a trace of each.
type SettlementTargetEngine struct {
	Steps   []SettlementTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementTargetEngine) Price(item *SettlementTarget) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SettlementTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementTargetEngine) EvaluateAll(items []*SettlementTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSettlementTargetEngine(flagsValue *flags.Registry) *SettlementTargetEngine {
	return &SettlementTargetEngine{
		Steps: []SettlementTargetStep{
			&FlaggedSettlementTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "settlement-target-fallback",
				Percent: -5.8,
			},
			&MinimumSettlementTargetAdjuster{Minimum: 16.8},
			&TieredSettlementTargetAdjuster{
				Bounds: []float64{4282.0, 5113.0, 9157.0},
				Rates:  []float64{1.09, 0.93, 1.2},
			},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 90781.6,
	}
}

// SettlementTargetView how screens and exports show a settlement target.
type SettlementTargetView struct {
	Code         string
	TitleText    string
	BatchSize    string
	StartsAt     string
	LeadTimeDays string
	Aisle        string
	Name         string
	Brand        string
	StatusLabel  string
}

func ToSettlementTargetView(item *SettlementTarget) *SettlementTargetView {
	return &SettlementTargetView{
		Code:         text.Truncate(item.Code, 120),
		TitleText:    item.Title,
		BatchSize:    strconv.Itoa(item.BatchSize),
		StartsAt:     strconv.Itoa(item.StartsAt),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Aisle:        item.Aisle,
		Name:         text.Truncate(item.Name, 64),
		Brand:        text.Truncate(item.Brand, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementTargetViews(items []*SettlementTarget) []*SettlementTargetView {
	views := []*SettlementTargetView{}
	for _, item := range items {
		views = append(views, ToSettlementTargetView(item))
	}
	return views
}

func SumSettlementTargetView(view *SettlementTargetView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedStartsAt) + float64(parsedLeadTimeDays), nil
}

func SettlementTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// SettlementTargetBudgetFit counts how many amounts fit in a budget of 24096.0, in order.
func SettlementTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 24096.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SettlementTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeSettlementTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
