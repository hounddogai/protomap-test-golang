package draft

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalLookbookDraftStatus where a seasonal lookbook draft is in its life cycle.
type SeasonalLookbookDraftStatus string

const (
	SeasonalLookbookDraftStatusDraft     SeasonalLookbookDraftStatus = "draft"
	SeasonalLookbookDraftStatusPending   SeasonalLookbookDraftStatus = "pending"
	SeasonalLookbookDraftStatusActive    SeasonalLookbookDraftStatus = "active"
	SeasonalLookbookDraftStatusSuspended SeasonalLookbookDraftStatus = "suspended"
	SeasonalLookbookDraftStatusClosed    SeasonalLookbookDraftStatus = "closed"
)

// SeasonalLookbookDraft is a seasonal lookbook draft. Its code is unique within a tenant.
type SeasonalLookbookDraft struct {
	Code         string
	Label        string
	CreatedAt    int
	Pinned       bool
	Threshold    float64
	Limit        int
	DiscountRate float64
	Sequence     int
	Status       SeasonalLookbookDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalLookbookDraft) IsTerminal() bool {
	switch s.Status {
	case SeasonalLookbookDraftStatusClosed:
		return true
	}
	return false
}

func (s *SeasonalLookbookDraft) CanMoveTo(next SeasonalLookbookDraftStatus) bool {
	switch s.Status {
	case SeasonalLookbookDraftStatusDraft:
		switch next {
		case SeasonalLookbookDraftStatusPending, SeasonalLookbookDraftStatusActive:
			return true
		}
		return false
	case SeasonalLookbookDraftStatusPending:
		switch next {
		case SeasonalLookbookDraftStatusSuspended:
			return true
		}
		return false
	case SeasonalLookbookDraftStatusActive:
		switch next {
		case SeasonalLookbookDraftStatusClosed:
			return true
		}
		return false
	case SeasonalLookbookDraftStatusSuspended:
		return next == SeasonalLookbookDraftStatusClosed
	}
	return false
}

func (s *SeasonalLookbookDraft) MoveTo(next SeasonalLookbookDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal lookbook draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *SeasonalLookbookDraft) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SeasonalLookbookDraft) WeightedExposure() float64 {
	return math.Round(s.DiscountRate*float64(s.Sequence)*100) / 100
}

func (s *SeasonalLookbookDraft) Copy() *SeasonalLookbookDraft {
	return &SeasonalLookbookDraft{
		Code:         s.Code,
		Label:        s.Label,
		CreatedAt:    s.CreatedAt,
		Pinned:       s.Pinned,
		Threshold:    s.Threshold,
		Limit:        s.Limit,
		DiscountRate: s.DiscountRate,
		Sequence:     s.Sequence,
		Status:       s.Status,
	}
}

func (s *SeasonalLookbookDraft) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalLookbookDraft starts a seasonal lookbook draft in status draft.
func NewSeasonalLookbookDraft(code string, label string) *SeasonalLookbookDraft {
	return &SeasonalLookbookDraft{
		Code:         code,
		Label:        label,
		CreatedAt:    0,
		Pinned:       false,
		Threshold:    0.0,
		Limit:        0,
		DiscountRate: 0.0,
		Sequence:     0,
		Status:       SeasonalLookbookDraftStatusDraft,
	}
}

// SeasonalLookbookDraftRule is a rule a seasonal lookbook draft must pass. Check returns its problems, or
// none.
type SeasonalLookbookDraftRule interface {
	Check(item *SeasonalLookbookDraft) []string
}

type SeasonalLookbookDraftCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ SeasonalLookbookDraftRule = (*SeasonalLookbookDraftCreatedAtRangeRule)(nil)

func (s *SeasonalLookbookDraftCreatedAtRangeRule) Check(item *SeasonalLookbookDraft) []string {
	value := item.CreatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalLookbookDraftLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalLookbookDraftRule = (*SeasonalLookbookDraftLabelLengthRule)(nil)

func (s *SeasonalLookbookDraftLabelLengthRule) Check(item *SeasonalLookbookDraft) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalLookbookDraftRequiredLabelRule struct {
	Message string
}

var _ SeasonalLookbookDraftRule = (*SeasonalLookbookDraftRequiredLabelRule)(nil)

func (s *SeasonalLookbookDraftRequiredLabelRule) Check(item *SeasonalLookbookDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SeasonalLookbookDraftValidator runs every rule of a seasonal lookbook draft.
type SeasonalLookbookDraftValidator struct {
	Rules []SeasonalLookbookDraftRule
}

func (s *SeasonalLookbookDraftValidator) Validate(item *SeasonalLookbookDraft) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalLookbookDraftValidator) RequireValid(item *SeasonalLookbookDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalLookbookDraftValidator) ValidateAll(items []*SeasonalLookbookDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalLookbookDraftValidator() *SeasonalLookbookDraftValidator {
	return &SeasonalLookbookDraftValidator{
		Rules: []SeasonalLookbookDraftRule{
			&SeasonalLookbookDraftCreatedAtRangeRule{Min: 80, Max: 86400},
			&SeasonalLookbookDraftLabelLengthRule{MaxLength: 120},
			&SeasonalLookbookDraftRequiredLabelRule{Message: "seasonal lookbook draft needs a value"},
		},
	}
}

// SeasonalLookbookDraftStore keeps seasonal lookbook drafts by code.
type SeasonalLookbookDraftStore interface {
	Find(code string) (*SeasonalLookbookDraft, bool)
	Save(item *SeasonalLookbookDraft)
	Remove(code string) bool
	List() []*SeasonalLookbookDraft
}

// MemorySeasonalLookbookDraftStore keeps records in memory, in the order they were first saved.
type MemorySeasonalLookbookDraftStore struct {
	Items map[string]*SeasonalLookbookDraft
	Order []string
}

var _ SeasonalLookbookDraftStore = (*MemorySeasonalLookbookDraftStore)(nil)

func (m *MemorySeasonalLookbookDraftStore) Find(code string) (*SeasonalLookbookDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalLookbookDraftStore) Save(item *SeasonalLookbookDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalLookbookDraftStore) Remove(code string) bool {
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

func (m *MemorySeasonalLookbookDraftStore) List() []*SeasonalLookbookDraft {
	out := []*SeasonalLookbookDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalLookbookDraftStore() SeasonalLookbookDraftStore {
	return &MemorySeasonalLookbookDraftStore{Items: map[string]*SeasonalLookbookDraft{}, Order: []string{}}
}

// CachedSeasonalLookbookDraftStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalLookbookDraftStore struct {
	Inner  SeasonalLookbookDraftStore
	Cache  *cache.TTLCache[*SeasonalLookbookDraft]
	Hits   int
	Misses int
}

var _ SeasonalLookbookDraftStore = (*CachedSeasonalLookbookDraftStore)(nil)

func (c *CachedSeasonalLookbookDraftStore) Find(code string) (*SeasonalLookbookDraft, bool) {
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

func (c *CachedSeasonalLookbookDraftStore) Save(item *SeasonalLookbookDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalLookbookDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalLookbookDraftStore) List() []*SeasonalLookbookDraft {
	return c.Inner.List()
}

func NewCachedSeasonalLookbookDraftStore(inner SeasonalLookbookDraftStore, ttl int, clockValue clock.Clock) SeasonalLookbookDraftStore {
	return &CachedSeasonalLookbookDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalLookbookDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalLookbookDraftQuery selects seasonal lookbook drafts. Empty fields match all.
type SeasonalLookbookDraftQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (s *SeasonalLookbookDraftQuery) Matches(item *SeasonalLookbookDraft) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.CreatedAt < s.MinCreatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalLookbookDraftQuery) Apply(items []*SeasonalLookbookDraft) []*SeasonalLookbookDraft {
	matched := collections.Filter(items, func(candidate *SeasonalLookbookDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalLookbookDrafts(store SeasonalLookbookDraftStore, query *SeasonalLookbookDraftQuery) []*SeasonalLookbookDraft {
	return query.Apply(store.List())
}

// SeasonalLookbookDraftAdjuster is one step of the seasonal lookbook draft calculation.
type SeasonalLookbookDraftAdjuster interface {
	Describe() string
	Adjust(item *SeasonalLookbookDraft, value float64) float64
}

type RoundingSeasonalLookbookDraftAdjuster struct {
	Step float64
}

var _ SeasonalLookbookDraftAdjuster = (*RoundingSeasonalLookbookDraftAdjuster)(nil)

func (r *RoundingSeasonalLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalLookbookDraftAdjuster) Adjust(item *SeasonalLookbookDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentSeasonalLookbookDraftAdjuster struct {
	Percent float64
}

var _ SeasonalLookbookDraftAdjuster = (*PercentSeasonalLookbookDraftAdjuster)(nil)

func (p *PercentSeasonalLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalLookbookDraftAdjuster) Adjust(item *SeasonalLookbookDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSeasonalLookbookDraftAdjuster struct {
	Cap float64
}

var _ SeasonalLookbookDraftAdjuster = (*CapSeasonalLookbookDraftAdjuster)(nil)

func (c *CapSeasonalLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalLookbookDraftAdjuster) Adjust(item *SeasonalLookbookDraft, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumSeasonalLookbookDraftAdjuster struct {
	Minimum float64
}

var _ SeasonalLookbookDraftAdjuster = (*MinimumSeasonalLookbookDraftAdjuster)(nil)

func (m *MinimumSeasonalLookbookDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalLookbookDraftAdjuster) Adjust(item *SeasonalLookbookDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SeasonalLookbookDraftEngine runs the seasonal lookbook draft steps in order and keeps a trace of each.
type SeasonalLookbookDraftEngine struct {
	Steps   []SeasonalLookbookDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalLookbookDraftEngine) Evaluate(item *SeasonalLookbookDraft) float64 {
	current := item.WeightedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalLookbookDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalLookbookDraftEngine) EvaluateAll(items []*SeasonalLookbookDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSeasonalLookbookDraftEngine() *SeasonalLookbookDraftEngine {
	return &SeasonalLookbookDraftEngine{
		Steps: []SeasonalLookbookDraftAdjuster{
			&RoundingSeasonalLookbookDraftAdjuster{Step: 0.25},
			&PercentSeasonalLookbookDraftAdjuster{Percent: 5.3},
			&CapSeasonalLookbookDraftAdjuster{Cap: 20218.0},
			&MinimumSeasonalLookbookDraftAdjuster{Minimum: 10.5},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 21997.9,
	}
}

// SeasonalLookbookDraftView how screens and exports show a seasonal lookbook draft.
type SeasonalLookbookDraftView struct {
	Code          string
	LabelText     string
	CreatedAtText string
	Pinned        string
	Threshold     string
	Limit         string
	DiscountRate  string
	SequenceText  string
	StatusLabel   string
}

func ToSeasonalLookbookDraftView(item *SeasonalLookbookDraft) *SeasonalLookbookDraftView {
	return &SeasonalLookbookDraftView{
		Code:          item.Code,
		LabelText:     item.Label,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Limit:         strconv.Itoa(item.Limit),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		SequenceText:  strconv.Itoa(item.Sequence),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalLookbookDraftViews(items []*SeasonalLookbookDraft) []*SeasonalLookbookDraftView {
	views := []*SeasonalLookbookDraftView{}
	for _, item := range items {
		views = append(views, ToSeasonalLookbookDraftView(item))
	}
	return views
}

func SumSeasonalLookbookDraftView(view *SeasonalLookbookDraftView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedCreatedAt) + parsedThreshold + float64(parsedLimit), nil
}

// SeasonalLookbookDraftManager moves seasonal lookbook drafts through their life cycle and keeps a journal of
// what it did.
type SeasonalLookbookDraftManager struct {
	Store     SeasonalLookbookDraftStore
	Validator *SeasonalLookbookDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalLookbookDraftEngine
}

func (s *SeasonalLookbookDraftManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalLookbookDraftManager) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal lookbook draft %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalLookbookDraftStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *SeasonalLookbookDraftManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal lookbook draft %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalLookbookDraftStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *SeasonalLookbookDraftManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal lookbook draft %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalLookbookDraftManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewSeasonalLookbookDraftManager(store SeasonalLookbookDraftStore, clockValue clock.Clock) *SeasonalLookbookDraftManager {
	return &SeasonalLookbookDraftManager{
		Store:     store,
		Validator: DefaultSeasonalLookbookDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalLookbookDraftEngine(),
	}
}

func MergeSeasonalLookbookDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SeasonalLookbookDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SeasonalLookbookDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
