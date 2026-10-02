package metric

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

// SellerTierSegmentStatus where a seller tier segment is in its life cycle.
type SellerTierSegmentStatus string

const (
	SellerTierSegmentStatusOpen     SellerTierSegmentStatus = "open"
	SellerTierSegmentStatusInReview SellerTierSegmentStatus = "in_review"
	SellerTierSegmentStatusResolved SellerTierSegmentStatus = "resolved"
	SellerTierSegmentStatusReopened SellerTierSegmentStatus = "reopened"
	SellerTierSegmentStatusArchived SellerTierSegmentStatus = "archived"
)

// SellerTierSegment is the record of a seller tier segment and its current status.
type SellerTierSegment struct {
	Code     string
	Name     string
	Version  int
	Title    string
	StartsAt int
	Source   string
	Active   bool
	Unit     string
	Status   SellerTierSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierSegment) IsTerminal() bool {
	switch s.Status {
	case SellerTierSegmentStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierSegment) CanMoveTo(next SellerTierSegmentStatus) bool {
	switch s.Status {
	case SellerTierSegmentStatusOpen:
		return next == SellerTierSegmentStatusInReview || next == SellerTierSegmentStatusResolved
	case SellerTierSegmentStatusInReview:
		return next == SellerTierSegmentStatusArchived
	case SellerTierSegmentStatusResolved:
		switch next {
		case SellerTierSegmentStatusReopened, SellerTierSegmentStatusArchived:
			return true
		}
		return false
	case SellerTierSegmentStatusReopened:
		return next == SellerTierSegmentStatusArchived
	}
	return false
}

func (s *SellerTierSegment) MoveTo(next SellerTierSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *SellerTierSegment) Label() string {
	return fmt.Sprintf("%v %v", "seller tier segment", s.Code)
}

func (s *SellerTierSegment) NetLoad() float64 {
	return math.Round((float64(s.Version)-float64(s.StartsAt))*100) / 100
}

func (s *SellerTierSegment) Copy() *SellerTierSegment {
	return &SellerTierSegment{
		Code:     s.Code,
		Name:     s.Name,
		Version:  s.Version,
		Title:    s.Title,
		StartsAt: s.StartsAt,
		Source:   s.Source,
		Active:   s.Active,
		Unit:     s.Unit,
		Status:   s.Status,
	}
}

func (s *SellerTierSegment) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewSellerTierSegment starts a seller tier segment in status open.
func NewSellerTierSegment(code string, name string) *SellerTierSegment {
	return &SellerTierSegment{
		Code:     code,
		Name:     name,
		Version:  0,
		Title:    "",
		StartsAt: 0,
		Source:   "",
		Active:   false,
		Unit:     "",
		Status:   SellerTierSegmentStatusOpen,
	}
}

// SellerTierSegmentRule is a rule a seller tier segment must pass. Check returns its problems, or none.
type SellerTierSegmentRule interface {
	Check(item *SellerTierSegment) []string
}

type SellerTierSegmentCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierSegmentRule = (*SellerTierSegmentCodeLengthRule)(nil)

func (s *SellerTierSegmentCodeLengthRule) Check(item *SellerTierSegment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierSegmentNameLengthRule struct {
	MaxLength int
}

var _ SellerTierSegmentRule = (*SellerTierSegmentNameLengthRule)(nil)

func (s *SellerTierSegmentNameLengthRule) Check(item *SellerTierSegment) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierSegmentStartsAtRangeRule struct {
	Min int
	Max int
}

var _ SellerTierSegmentRule = (*SellerTierSegmentStartsAtRangeRule)(nil)

func (s *SellerTierSegmentStartsAtRangeRule) Check(item *SellerTierSegment) []string {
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

type SellerTierSegmentActiveGuardRule struct {
	Limit int
}

var _ SellerTierSegmentRule = (*SellerTierSegmentActiveGuardRule)(nil)

func (s *SellerTierSegmentActiveGuardRule) Check(item *SellerTierSegment) []string {
	if item.Active && item.Version > s.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while active", item.Version, s.Limit)}
	}
	return []string{}
}

type SellerTierSegmentTitleLengthRule struct {
	MaxLength int
}

var _ SellerTierSegmentRule = (*SellerTierSegmentTitleLengthRule)(nil)

func (s *SellerTierSegmentTitleLengthRule) Check(item *SellerTierSegment) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierSegmentRequiredCodeRule struct {
	Message string
}

var _ SellerTierSegmentRule = (*SellerTierSegmentRequiredCodeRule)(nil)

func (s *SellerTierSegmentRequiredCodeRule) Check(item *SellerTierSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SellerTierSegmentValidator runs every rule of a seller tier segment.
type SellerTierSegmentValidator struct {
	Rules []SellerTierSegmentRule
}

func (s *SellerTierSegmentValidator) Validate(item *SellerTierSegment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierSegmentValidator) RequireValid(item *SellerTierSegment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierSegmentValidator) ValidateAll(items []*SellerTierSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierSegmentValidator() *SellerTierSegmentValidator {
	return &SellerTierSegmentValidator{
		Rules: []SellerTierSegmentRule{
			&SellerTierSegmentCodeLengthRule{MaxLength: 80},
			&SellerTierSegmentNameLengthRule{MaxLength: 64},
			&SellerTierSegmentStartsAtRangeRule{Min: 32, Max: 86400},
			&SellerTierSegmentActiveGuardRule{Limit: 80},
			&SellerTierSegmentTitleLengthRule{MaxLength: 255},
			&SellerTierSegmentRequiredCodeRule{Message: "seller tier segment needs this field"},
		},
	}
}

// SellerTierSegmentStore keeps seller tier segments by code.
type SellerTierSegmentStore interface {
	Find(code string) (*SellerTierSegment, bool)
	Save(item *SellerTierSegment)
	Remove(code string) bool
	List() []*SellerTierSegment
}

// MemorySellerTierSegmentStore keeps records in memory, in the order they were first saved.
type MemorySellerTierSegmentStore struct {
	Items map[string]*SellerTierSegment
	Order []string
}

var _ SellerTierSegmentStore = (*MemorySellerTierSegmentStore)(nil)

func (m *MemorySellerTierSegmentStore) Find(code string) (*SellerTierSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierSegmentStore) Save(item *SellerTierSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierSegmentStore) Remove(code string) bool {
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

func (m *MemorySellerTierSegmentStore) List() []*SellerTierSegment {
	out := []*SellerTierSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierSegmentStore() SellerTierSegmentStore {
	return &MemorySellerTierSegmentStore{Items: map[string]*SellerTierSegment{}, Order: []string{}}
}

// CachedSellerTierSegmentStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierSegmentStore struct {
	Inner  SellerTierSegmentStore
	Cache  *cache.TTLCache[*SellerTierSegment]
	Hits   int
	Misses int
}

var _ SellerTierSegmentStore = (*CachedSellerTierSegmentStore)(nil)

func (c *CachedSellerTierSegmentStore) Find(code string) (*SellerTierSegment, bool) {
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

func (c *CachedSellerTierSegmentStore) Save(item *SellerTierSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierSegmentStore) List() []*SellerTierSegment {
	return c.Inner.List()
}

func NewCachedSellerTierSegmentStore(inner SellerTierSegmentStore, ttl int, clockValue clock.Clock) SellerTierSegmentStore {
	return &CachedSellerTierSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierSegmentQuery selects seller tier segments. Empty fields match all.
type SellerTierSegmentQuery struct {
	Source      string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *SellerTierSegmentQuery) Matches(item *SellerTierSegment) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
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

func (s *SellerTierSegmentQuery) Apply(items []*SellerTierSegment) []*SellerTierSegment {
	matched := collections.Filter(items, func(candidate *SellerTierSegment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierSegments(store SellerTierSegmentStore, query *SellerTierSegmentQuery) []*SellerTierSegment {
	return query.Apply(store.List())
}

// SellerTierSegmentModifier is one step of the seller tier segment calculation.
type SellerTierSegmentModifier interface {
	Describe() string
	Adjust(item *SellerTierSegment, value float64) float64
}

type PercentSellerTierSegmentAdjuster struct {
	Percent float64
}

var _ SellerTierSegmentModifier = (*PercentSellerTierSegmentAdjuster)(nil)

func (p *PercentSellerTierSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierSegmentAdjuster) Adjust(item *SellerTierSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumSellerTierSegmentAdjuster struct {
	Minimum float64
}

var _ SellerTierSegmentModifier = (*MinimumSellerTierSegmentAdjuster)(nil)

func (m *MinimumSellerTierSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierSegmentAdjuster) Adjust(item *SellerTierSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedSellerTierSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierSegmentModifier = (*FlaggedSellerTierSegmentAdjuster)(nil)

func (f *FlaggedSellerTierSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierSegmentAdjuster) Adjust(item *SellerTierSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SellerTierSegmentEngine runs the seller tier segment steps in order and keeps a trace of each.
type SellerTierSegmentEngine struct {
	Steps   []SellerTierSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierSegmentEngine) Price(item *SellerTierSegment) float64 {
	current := item.NetLoad()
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

func (s *SellerTierSegmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierSegmentEngine) EvaluateAll(items []*SellerTierSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSellerTierSegmentEngine(flagsValue *flags.Registry) *SellerTierSegmentEngine {
	return &SellerTierSegmentEngine{
		Steps: []SellerTierSegmentModifier{
			&PercentSellerTierSegmentAdjuster{Percent: -8.7},
			&MinimumSellerTierSegmentAdjuster{Minimum: 39.9},
			&FlaggedSellerTierSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-segment-strict",
				Percent: 9.3,
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 92065.5,
	}
}

// SellerTierSegmentView how screens and exports show a seller tier segment.
type SellerTierSegmentView struct {
	Code        string
	NameText    string
	Version     string
	TitleText   string
	StartsAt    string
	Source      string
	ActiveText  string
	Unit        string
	StatusLabel string
}

func ToSellerTierSegmentView(item *SellerTierSegment) *SellerTierSegmentView {
	return &SellerTierSegmentView{
		Code:        text.Truncate(item.Code, 120),
		NameText:    item.Name,
		Version:     strconv.Itoa(item.Version),
		TitleText:   item.Title,
		StartsAt:    strconv.Itoa(item.StartsAt),
		Source:      item.Source,
		ActiveText:  fmt.Sprintf("%v", item.Active),
		Unit:        item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierSegmentViews(items []*SellerTierSegment) []*SellerTierSegmentView {
	views := []*SellerTierSegmentView{}
	for _, item := range items {
		views = append(views, ToSellerTierSegmentView(item))
	}
	return views
}

func SumSellerTierSegmentView(view *SellerTierSegmentView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedVersion) + float64(parsedStartsAt), nil
}

// SellerTierSegmentCoordinator moves seller tier segments through their life cycle and keeps a journal of
// what it did.
type SellerTierSegmentCoordinator struct {
	Store     SellerTierSegmentStore
	Validator *SellerTierSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierSegmentEngine
}

func (s *SellerTierSegmentCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierSegmentCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier segment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierSegmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *SellerTierSegmentCoordinator) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier segment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierSegmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *SellerTierSegmentCoordinator) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier segment %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierSegmentCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewSellerTierSegmentCoordinator(store SellerTierSegmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *SellerTierSegmentCoordinator {
	return &SellerTierSegmentCoordinator{
		Store:     store,
		Validator: DefaultSellerTierSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierSegmentEngine(flagsValue),
	}
}

func SellerTierSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeSellerTierSegmentCode puts a seller tier segment code in its canonical STS- form.
func NormalizeSellerTierSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STS-") {
		return clean
	}
	return fmt.Sprintf("STS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SellerTierSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// SellerTierSegmentBudgetFit counts how many amounts fit in a budget of 29859.0, in order.
func SellerTierSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29859.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
