package review

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledPromoPlanCheckpointStatus where a scheduled promo plan checkpoint is in its life cycle.
type ScheduledPromoPlanCheckpointStatus string

const (
	ScheduledPromoPlanCheckpointStatusNew     ScheduledPromoPlanCheckpointStatus = "new"
	ScheduledPromoPlanCheckpointStatusQueued  ScheduledPromoPlanCheckpointStatus = "queued"
	ScheduledPromoPlanCheckpointStatusRunning ScheduledPromoPlanCheckpointStatus = "running"
	ScheduledPromoPlanCheckpointStatusDone    ScheduledPromoPlanCheckpointStatus = "done"
	ScheduledPromoPlanCheckpointStatusFailed  ScheduledPromoPlanCheckpointStatus = "failed"
)

// ScheduledPromoPlanCheckpoint is one scheduled promo plan checkpoint, with what the planners need to act on
// it.
type ScheduledPromoPlanCheckpoint struct {
	Code         string
	Title        string
	ExpiresAt    int
	Phone        string
	Timezone     string
	Reviewer     string
	ContactEmail string
	Segment      string
	Status       ScheduledPromoPlanCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledPromoPlanCheckpoint) IsTerminal() bool {
	switch s.Status {
	case ScheduledPromoPlanCheckpointStatusFailed:
		return true
	}
	return false
}

func (s *ScheduledPromoPlanCheckpoint) CanMoveTo(next ScheduledPromoPlanCheckpointStatus) bool {
	switch s.Status {
	case ScheduledPromoPlanCheckpointStatusNew:
		switch next {
		case ScheduledPromoPlanCheckpointStatusQueued:
			return true
		}
		return false
	case ScheduledPromoPlanCheckpointStatusQueued:
		return next == ScheduledPromoPlanCheckpointStatusFailed
	case ScheduledPromoPlanCheckpointStatusRunning:
		return next == ScheduledPromoPlanCheckpointStatusDone
	case ScheduledPromoPlanCheckpointStatusDone:
		switch next {
		case ScheduledPromoPlanCheckpointStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledPromoPlanCheckpoint) MoveTo(next ScheduledPromoPlanCheckpointStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled promo plan checkpoint %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledPromoPlanCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ScheduledPromoPlanCheckpoint) MeasuredValue() float64 {
	return float64(s.ExpiresAt)
}

func (s *ScheduledPromoPlanCheckpoint) Copy() *ScheduledPromoPlanCheckpoint {
	return &ScheduledPromoPlanCheckpoint{
		Code:         s.Code,
		Title:        s.Title,
		ExpiresAt:    s.ExpiresAt,
		Phone:        s.Phone,
		Timezone:     s.Timezone,
		Reviewer:     s.Reviewer,
		ContactEmail: s.ContactEmail,
		Segment:      s.Segment,
		Status:       s.Status,
	}
}

func (s *ScheduledPromoPlanCheckpoint) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewScheduledPromoPlanCheckpoint starts a scheduled promo plan checkpoint in status new.
func NewScheduledPromoPlanCheckpoint(code string, title string) *ScheduledPromoPlanCheckpoint {
	return &ScheduledPromoPlanCheckpoint{
		Code:         code,
		Title:        title,
		ExpiresAt:    0,
		Phone:        "",
		Timezone:     "",
		Reviewer:     "",
		ContactEmail: "",
		Segment:      "",
		Status:       ScheduledPromoPlanCheckpointStatusNew,
	}
}

// ScheduledPromoPlanCheckpointRule is a rule a scheduled promo plan checkpoint must pass. Check returns its
// problems, or none.
type ScheduledPromoPlanCheckpointRule interface {
	Check(item *ScheduledPromoPlanCheckpoint) []string
}

type ScheduledPromoPlanCheckpointAllowedPhoneRule struct {
	Allowed []string
}

var _ ScheduledPromoPlanCheckpointRule = (*ScheduledPromoPlanCheckpointAllowedPhoneRule)(nil)

func (s *ScheduledPromoPlanCheckpointAllowedPhoneRule) Check(item *ScheduledPromoPlanCheckpoint) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is not allowed", item.Phone)}
	}
	return []string{}
}

type ScheduledPromoPlanCheckpointTimezoneLengthRule struct {
	MaxLength int
}

var _ ScheduledPromoPlanCheckpointRule = (*ScheduledPromoPlanCheckpointTimezoneLengthRule)(nil)

func (s *ScheduledPromoPlanCheckpointTimezoneLengthRule) Check(item *ScheduledPromoPlanCheckpoint) []string {
	size := len(item.Timezone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledPromoPlanCheckpointRequiredTitleRule struct {
	Message string
}

var _ ScheduledPromoPlanCheckpointRule = (*ScheduledPromoPlanCheckpointRequiredTitleRule)(nil)

func (s *ScheduledPromoPlanCheckpointRequiredTitleRule) Check(item *ScheduledPromoPlanCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPromoPlanCheckpointRequiredPhoneRule struct {
	Message string
}

var _ ScheduledPromoPlanCheckpointRule = (*ScheduledPromoPlanCheckpointRequiredPhoneRule)(nil)

func (s *ScheduledPromoPlanCheckpointRequiredPhoneRule) Check(item *ScheduledPromoPlanCheckpoint) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPromoPlanCheckpointRequiredTimezoneRule struct {
	Message string
}

var _ ScheduledPromoPlanCheckpointRule = (*ScheduledPromoPlanCheckpointRequiredTimezoneRule)(nil)

func (s *ScheduledPromoPlanCheckpointRequiredTimezoneRule) Check(item *ScheduledPromoPlanCheckpoint) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPromoPlanCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledPromoPlanCheckpointRule = (*ScheduledPromoPlanCheckpointCodeLengthRule)(nil)

func (s *ScheduledPromoPlanCheckpointCodeLengthRule) Check(item *ScheduledPromoPlanCheckpoint) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledPromoPlanCheckpointValidator runs every rule of a scheduled promo plan checkpoint.
type ScheduledPromoPlanCheckpointValidator struct {
	Rules []ScheduledPromoPlanCheckpointRule
}

func (s *ScheduledPromoPlanCheckpointValidator) Validate(item *ScheduledPromoPlanCheckpoint) []string {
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

func (s *ScheduledPromoPlanCheckpointValidator) RequireValid(item *ScheduledPromoPlanCheckpoint) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledPromoPlanCheckpointValidator) ValidateAll(items []*ScheduledPromoPlanCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledPromoPlanCheckpointValidator() *ScheduledPromoPlanCheckpointValidator {
	return &ScheduledPromoPlanCheckpointValidator{
		Rules: []ScheduledPromoPlanCheckpointRule{
			&ScheduledPromoPlanCheckpointAllowedPhoneRule{Allowed: []string{"default"}},
			&ScheduledPromoPlanCheckpointTimezoneLengthRule{MaxLength: 16},
			&ScheduledPromoPlanCheckpointRequiredTitleRule{
				Message: "scheduled promo plan checkpoint needs this field",
			},
			&ScheduledPromoPlanCheckpointRequiredPhoneRule{
				Message: "scheduled promo plan checkpoint needs an entry",
			},
			&ScheduledPromoPlanCheckpointRequiredTimezoneRule{
				Message: "scheduled promo plan checkpoint needs an entry",
			},
			&ScheduledPromoPlanCheckpointCodeLengthRule{MaxLength: 16},
		},
	}
}

// ScheduledPromoPlanCheckpointStore keeps scheduled promo plan checkpoints by code.
type ScheduledPromoPlanCheckpointStore interface {
	Find(code string) (*ScheduledPromoPlanCheckpoint, bool)
	Save(item *ScheduledPromoPlanCheckpoint)
	Remove(code string) bool
	List() []*ScheduledPromoPlanCheckpoint
}

// MemoryScheduledPromoPlanCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryScheduledPromoPlanCheckpointStore struct {
	Items map[string]*ScheduledPromoPlanCheckpoint
	Order []string
}

var _ ScheduledPromoPlanCheckpointStore = (*MemoryScheduledPromoPlanCheckpointStore)(nil)

func (m *MemoryScheduledPromoPlanCheckpointStore) Find(code string) (*ScheduledPromoPlanCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledPromoPlanCheckpointStore) Save(item *ScheduledPromoPlanCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledPromoPlanCheckpointStore) Remove(code string) bool {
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

func (m *MemoryScheduledPromoPlanCheckpointStore) List() []*ScheduledPromoPlanCheckpoint {
	out := []*ScheduledPromoPlanCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledPromoPlanCheckpointStore() ScheduledPromoPlanCheckpointStore {
	return &MemoryScheduledPromoPlanCheckpointStore{
		Items: map[string]*ScheduledPromoPlanCheckpoint{},
		Order: []string{},
	}
}

// CachedScheduledPromoPlanCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedScheduledPromoPlanCheckpointStore struct {
	Inner  ScheduledPromoPlanCheckpointStore
	Cache  *cache.TTLCache[*ScheduledPromoPlanCheckpoint]
	Hits   int
	Misses int
}

var _ ScheduledPromoPlanCheckpointStore = (*CachedScheduledPromoPlanCheckpointStore)(nil)

func (c *CachedScheduledPromoPlanCheckpointStore) Find(code string) (*ScheduledPromoPlanCheckpoint, bool) {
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

func (c *CachedScheduledPromoPlanCheckpointStore) Save(item *ScheduledPromoPlanCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledPromoPlanCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledPromoPlanCheckpointStore) List() []*ScheduledPromoPlanCheckpoint {
	return c.Inner.List()
}

func NewCachedScheduledPromoPlanCheckpointStore(inner ScheduledPromoPlanCheckpointStore, ttl int, clockValue clock.Clock) ScheduledPromoPlanCheckpointStore {
	return &CachedScheduledPromoPlanCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledPromoPlanCheckpoint](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledPromoPlanCheckpointQuery selects scheduled promo plan checkpoints. Empty fields match all.
type ScheduledPromoPlanCheckpointQuery struct {
	Segment      string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (s *ScheduledPromoPlanCheckpointQuery) Matches(item *ScheduledPromoPlanCheckpoint) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.ExpiresAt < s.MinExpiresAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledPromoPlanCheckpointQuery) Apply(items []*ScheduledPromoPlanCheckpoint) []*ScheduledPromoPlanCheckpoint {
	matched := collections.Filter(items, func(candidate *ScheduledPromoPlanCheckpoint) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledPromoPlanCheckpoints(store ScheduledPromoPlanCheckpointStore, query *ScheduledPromoPlanCheckpointQuery) []*ScheduledPromoPlanCheckpoint {
	return query.Apply(store.List())
}

// ScheduledPromoPlanCheckpointFactor is one step of the scheduled promo plan checkpoint calculation.
type ScheduledPromoPlanCheckpointFactor interface {
	Describe() string
	Adjust(item *ScheduledPromoPlanCheckpoint, value float64) float64
}

type CapScheduledPromoPlanCheckpointAdjuster struct {
	Cap float64
}

var _ ScheduledPromoPlanCheckpointFactor = (*CapScheduledPromoPlanCheckpointAdjuster)(nil)

func (c *CapScheduledPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledPromoPlanCheckpointAdjuster) Adjust(item *ScheduledPromoPlanCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingScheduledPromoPlanCheckpointAdjuster struct {
	Step float64
}

var _ ScheduledPromoPlanCheckpointFactor = (*RoundingScheduledPromoPlanCheckpointAdjuster)(nil)

func (r *RoundingScheduledPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledPromoPlanCheckpointAdjuster) Adjust(item *ScheduledPromoPlanCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumScheduledPromoPlanCheckpointAdjuster struct {
	Minimum float64
}

var _ ScheduledPromoPlanCheckpointFactor = (*MinimumScheduledPromoPlanCheckpointAdjuster)(nil)

func (m *MinimumScheduledPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledPromoPlanCheckpointAdjuster) Adjust(item *ScheduledPromoPlanCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedScheduledPromoPlanCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledPromoPlanCheckpointFactor = (*FlaggedScheduledPromoPlanCheckpointAdjuster)(nil)

func (f *FlaggedScheduledPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledPromoPlanCheckpointAdjuster) Adjust(item *ScheduledPromoPlanCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ScheduledPromoPlanCheckpointExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledPromoPlanCheckpointFactor = (*ScheduledPromoPlanCheckpointExpiresAtOffsetAdjuster)(nil)

func (s *ScheduledPromoPlanCheckpointExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", s.Weight)
}

func (s *ScheduledPromoPlanCheckpointExpiresAtOffsetAdjuster) Adjust(item *ScheduledPromoPlanCheckpoint, value float64) float64 {
	return value + float64(item.ExpiresAt)*s.Weight
}

// ScheduledPromoPlanCheckpointEngine runs the scheduled promo plan checkpoint steps in order and keeps a
// trace of each.
type ScheduledPromoPlanCheckpointEngine struct {
	Steps   []ScheduledPromoPlanCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledPromoPlanCheckpointEngine) Evaluate(item *ScheduledPromoPlanCheckpoint) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledPromoPlanCheckpointEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledPromoPlanCheckpointEngine) EvaluateAll(items []*ScheduledPromoPlanCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScheduledPromoPlanCheckpointEngine(flagsValue *flags.Registry) *ScheduledPromoPlanCheckpointEngine {
	return &ScheduledPromoPlanCheckpointEngine{
		Steps: []ScheduledPromoPlanCheckpointFactor{
			&CapScheduledPromoPlanCheckpointAdjuster{Cap: 11289.0},
			&RoundingScheduledPromoPlanCheckpointAdjuster{Step: 0.5},
			&MinimumScheduledPromoPlanCheckpointAdjuster{Minimum: 46.2},
			&FlaggedScheduledPromoPlanCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-promo-plan-checkpoint-capped",
				Percent: -7.1,
			},
			&ScheduledPromoPlanCheckpointExpiresAtOffsetAdjuster{Weight: 1.69},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 42621.7,
	}
}

// ScheduledPromoPlanCheckpointView how screens and exports show a scheduled promo plan checkpoint.
type ScheduledPromoPlanCheckpointView struct {
	CodeText      string
	Title         string
	ExpiresAtText string
	Phone         string
	Timezone      string
	Reviewer      string
	ContactEmail  string
	SegmentText   string
	StatusLabel   string
}

func ToScheduledPromoPlanCheckpointView(item *ScheduledPromoPlanCheckpoint) *ScheduledPromoPlanCheckpointView {
	return &ScheduledPromoPlanCheckpointView{
		CodeText:      item.Code,
		Title:         item.Title,
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Phone:         item.Phone,
		Timezone:      text.Truncate(item.Timezone, 80),
		Reviewer:      item.Reviewer,
		ContactEmail:  text.Truncate(item.ContactEmail, 64),
		SegmentText:   text.Truncate(item.Segment, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledPromoPlanCheckpointViews(items []*ScheduledPromoPlanCheckpoint) []*ScheduledPromoPlanCheckpointView {
	views := []*ScheduledPromoPlanCheckpointView{}
	for _, item := range items {
		views = append(views, ToScheduledPromoPlanCheckpointView(item))
	}
	return views
}

func SumScheduledPromoPlanCheckpointView(view *ScheduledPromoPlanCheckpointView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedExpiresAt), nil
}

// ScheduledPromoPlanCheckpointReport totals of scheduled promo plan checkpoints by segment.
type ScheduledPromoPlanCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledPromoPlanCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledPromoPlanCheckpointReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"segment", "count", "total", "share"})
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

func BuildScheduledPromoPlanCheckpointReport(title string, items []*ScheduledPromoPlanCheckpoint, clockValue clock.Clock) *ScheduledPromoPlanCheckpointReport {
	groups := collections.GroupBy(items, func(entry *ScheduledPromoPlanCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledPromoPlanCheckpoint) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledPromoPlanCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledPromoPlanCheckpointDesk moves scheduled promo plan checkpoints through their life cycle and keeps
// a journal of what it did.
type ScheduledPromoPlanCheckpointDesk struct {
	Store     ScheduledPromoPlanCheckpointStore
	Validator *ScheduledPromoPlanCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledPromoPlanCheckpointEngine
}

func (s *ScheduledPromoPlanCheckpointDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledPromoPlanCheckpointDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled promo plan checkpoint %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledPromoPlanCheckpointStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ScheduledPromoPlanCheckpointDesk) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled promo plan checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledPromoPlanCheckpointStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ScheduledPromoPlanCheckpointDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled promo plan checkpoint %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledPromoPlanCheckpointDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewScheduledPromoPlanCheckpointDesk(store ScheduledPromoPlanCheckpointStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledPromoPlanCheckpointDesk {
	return &ScheduledPromoPlanCheckpointDesk{
		Store:     store,
		Validator: DefaultScheduledPromoPlanCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledPromoPlanCheckpointEngine(flagsValue),
	}
}

// ClassifyScheduledPromoPlanCheckpoint names the band a scheduled promo plan checkpoint score falls in.
func ClassifyScheduledPromoPlanCheckpoint(score float64) string {
	if score < 19.0 {
		return "low"
	}
	if score < 40.9 {
		return "ok"
	}
	if score < 55.5 {
		return "watch"
	}
	if score < 79.8 {
		return "high"
	}
	return "critical"
}

func ScheduledPromoPlanCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScheduledPromoPlanCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
