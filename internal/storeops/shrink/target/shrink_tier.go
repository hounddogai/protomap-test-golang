package target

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkTierStatus where a shrink tier is in its life cycle.
type ShrinkTierStatus string

const (
	ShrinkTierStatusIdle     ShrinkTierStatus = "idle"
	ShrinkTierStatusWarming  ShrinkTierStatus = "warming"
	ShrinkTierStatusReady    ShrinkTierStatus = "ready"
	ShrinkTierStatusDraining ShrinkTierStatus = "draining"
	ShrinkTierStatusStopped  ShrinkTierStatus = "stopped"
)

// ShrinkTier is a shrink tier as the shrink team keeps it.
type ShrinkTier struct {
	Code         string
	Label        string
	VendorID     string
	Margin       float64
	Name         string
	Tags         []string
	DiscountRate float64
	Status       ShrinkTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkTier) IsTerminal() bool {
	switch s.Status {
	case ShrinkTierStatusStopped:
		return true
	}
	return false
}

func (s *ShrinkTier) CanMoveTo(next ShrinkTierStatus) bool {
	switch s.Status {
	case ShrinkTierStatusIdle:
		switch next {
		case ShrinkTierStatusWarming, ShrinkTierStatusDraining:
			return true
		}
		return false
	case ShrinkTierStatusWarming:
		return next == ShrinkTierStatusReady || next == ShrinkTierStatusStopped
	case ShrinkTierStatusReady:
		return next == ShrinkTierStatusDraining || next == ShrinkTierStatusStopped
	case ShrinkTierStatusDraining:
		switch next {
		case ShrinkTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkTier) MoveTo(next ShrinkTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "shrink tier", s.Code)
}

func (s *ShrinkTier) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShrinkTier) EffectiveLoad() float64 {
	return math.Round(s.DiscountRate*s.Margin*100) / 100
}

func (s *ShrinkTier) Copy() *ShrinkTier {
	return &ShrinkTier{
		Code:         s.Code,
		Label:        s.Label,
		VendorID:     s.VendorID,
		Margin:       s.Margin,
		Name:         s.Name,
		Tags:         s.Tags,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *ShrinkTier) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShrinkTier starts a shrink tier in status idle.
func NewShrinkTier(code string, label string) *ShrinkTier {
	return &ShrinkTier{
		Code:         code,
		Label:        label,
		VendorID:     "",
		Margin:       0.0,
		Name:         "",
		Tags:         []string{},
		DiscountRate: 0.0,
		Status:       ShrinkTierStatusIdle,
	}
}

// ShrinkTierRule is a rule a shrink tier must pass. Check returns its problems, or none.
type ShrinkTierRule interface {
	Check(item *ShrinkTier) []string
}

type ShrinkTierCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkTierRule = (*ShrinkTierCodeLengthRule)(nil)

func (s *ShrinkTierCodeLengthRule) Check(item *ShrinkTier) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkTierLabelLengthRule struct {
	MaxLength int
}

var _ ShrinkTierRule = (*ShrinkTierLabelLengthRule)(nil)

func (s *ShrinkTierLabelLengthRule) Check(item *ShrinkTier) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkTierNameLengthRule struct {
	MaxLength int
}

var _ ShrinkTierRule = (*ShrinkTierNameLengthRule)(nil)

func (s *ShrinkTierNameLengthRule) Check(item *ShrinkTier) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkTierValidator runs every rule of a shrink tier.
type ShrinkTierValidator struct {
	Rules []ShrinkTierRule
}

func (s *ShrinkTierValidator) Validate(item *ShrinkTier) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkTierValidator) RequireValid(item *ShrinkTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkTierValidator) ValidateAll(items []*ShrinkTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkTierValidator() *ShrinkTierValidator {
	return &ShrinkTierValidator{
		Rules: []ShrinkTierRule{
			&ShrinkTierCodeLengthRule{MaxLength: 80},
			&ShrinkTierLabelLengthRule{MaxLength: 16},
			&ShrinkTierNameLengthRule{MaxLength: 80},
		},
	}
}

// ShrinkTierStore keeps shrink tiers by code.
type ShrinkTierStore interface {
	Find(code string) (*ShrinkTier, bool)
	Save(item *ShrinkTier)
	Remove(code string) bool
	List() []*ShrinkTier
}

// MemoryShrinkTierStore keeps records in memory, in the order they were first saved.
type MemoryShrinkTierStore struct {
	Items map[string]*ShrinkTier
	Order []string
}

var _ ShrinkTierStore = (*MemoryShrinkTierStore)(nil)

func (m *MemoryShrinkTierStore) Find(code string) (*ShrinkTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkTierStore) Save(item *ShrinkTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkTierStore) Remove(code string) bool {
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

func (m *MemoryShrinkTierStore) List() []*ShrinkTier {
	out := []*ShrinkTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkTierStore() ShrinkTierStore {
	return &MemoryShrinkTierStore{Items: map[string]*ShrinkTier{}, Order: []string{}}
}

// CachedShrinkTierStore serves reads from a short-lived cache in front of another store.
type CachedShrinkTierStore struct {
	Inner  ShrinkTierStore
	Cache  *cache.TTLCache[*ShrinkTier]
	Hits   int
	Misses int
}

var _ ShrinkTierStore = (*CachedShrinkTierStore)(nil)

func (c *CachedShrinkTierStore) Find(code string) (*ShrinkTier, bool) {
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

func (c *CachedShrinkTierStore) Save(item *ShrinkTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkTierStore) List() []*ShrinkTier {
	return c.Inner.List()
}

func NewCachedShrinkTierStore(inner ShrinkTierStore, ttl int, clockValue clock.Clock) ShrinkTierStore {
	return &CachedShrinkTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkTierQuery selects shrink tiers. Empty fields match all.
type ShrinkTierQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (s *ShrinkTierQuery) Matches(item *ShrinkTier) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Margin < s.MinMargin {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkTierQuery) Apply(items []*ShrinkTier) []*ShrinkTier {
	matched := collections.Filter(items, func(candidate *ShrinkTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkTiers(store ShrinkTierStore, query *ShrinkTierQuery) []*ShrinkTier {
	return query.Apply(store.List())
}

// ShrinkTierAdjuster is one step of the shrink tier calculation.
type ShrinkTierAdjuster interface {
	Describe() string
	Adjust(item *ShrinkTier, value float64) float64
}

type MinimumShrinkTierAdjuster struct {
	Minimum float64
}

var _ ShrinkTierAdjuster = (*MinimumShrinkTierAdjuster)(nil)

func (m *MinimumShrinkTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShrinkTierAdjuster) Adjust(item *ShrinkTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapShrinkTierAdjuster struct {
	Cap float64
}

var _ ShrinkTierAdjuster = (*CapShrinkTierAdjuster)(nil)

func (c *CapShrinkTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkTierAdjuster) Adjust(item *ShrinkTier, value float64) float64 {
	return min(value, c.Cap)
}

type TieredShrinkTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkTierAdjuster = (*TieredShrinkTierAdjuster)(nil)

func (tsta *TieredShrinkTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsta.Bounds))
}

func (tsta *TieredShrinkTierAdjuster) Adjust(item *ShrinkTier, value float64) float64 {
	for index := range len(tsta.Bounds) {
		if value <= tsta.Bounds[index] && index < len(tsta.Rates) {
			return value * tsta.Rates[index]
		}
	}
	return value
}

// ShrinkTierEngine runs the shrink tier steps in order and keeps a trace of each.
type ShrinkTierEngine struct {
	Steps   []ShrinkTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkTierEngine) Run(item *ShrinkTier) float64 {
	current := item.EffectiveLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkTierEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkTierEngine) EvaluateAll(items []*ShrinkTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShrinkTierEngine() *ShrinkTierEngine {
	return &ShrinkTierEngine{
		Steps: []ShrinkTierAdjuster{
			&MinimumShrinkTierAdjuster{Minimum: 13.8},
			&CapShrinkTierAdjuster{Cap: 4109.0},
			&TieredShrinkTierAdjuster{
				Bounds: []float64{2913.0, 3613.0, 6128.0, 8664.0},
				Rates:  []float64{0.81, 0.86, 1.04, 0.93},
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 50167.7,
	}
}

// ShrinkTierView how screens and exports show a shrink tier.
type ShrinkTierView struct {
	Code         string
	Label        string
	VendorID     string
	Margin       string
	NameText     string
	DiscountRate string
	StatusLabel  string
}

func ToShrinkTierView(item *ShrinkTier) *ShrinkTierView {
	return &ShrinkTierView{
		Code:         text.Truncate(item.Code, 64),
		Label:        text.Truncate(item.Label, 120),
		VendorID:     text.Truncate(item.VendorID, 64),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		NameText:     item.Name,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkTierViews(items []*ShrinkTier) []*ShrinkTierView {
	views := []*ShrinkTierView{}
	for _, item := range items {
		views = append(views, ToShrinkTierView(item))
	}
	return views
}

func SumShrinkTierView(view *ShrinkTierView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedMargin + parsedDiscountRate, nil
}

// ShrinkTierReport totals of shrink tiers by label.
type ShrinkTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkTierReport) Render() string {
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

func BuildShrinkTierReport(title string, items []*ShrinkTier, clockValue clock.Clock) *ShrinkTierReport {
	groups := collections.GroupBy(items, func(entry *ShrinkTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkTier) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkTierDesk moves shrink tiers through their life cycle and keeps a journal of what it did.
type ShrinkTierDesk struct {
	Store     ShrinkTierStore
	Validator *ShrinkTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkTierEngine
}

func (s *ShrinkTierDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkTierDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink tier %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkTierStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShrinkTierDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink tier %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkTierStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShrinkTierDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink tier %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkTierDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewShrinkTierDesk(store ShrinkTierStore, clockValue clock.Clock) *ShrinkTierDesk {
	return &ShrinkTierDesk{
		Store:     store,
		Validator: DefaultShrinkTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkTierEngine(),
	}
}

// ProbeShrinkTier runs the default retry policy against a probe that succeeds late.
func ProbeShrinkTier() int {
	policy := retry.DefaultPolicy("shrink-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ShrinkTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.01
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
