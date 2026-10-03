// Package draft holds the scheduled journal draft records of ledgerops's journal work, and the rules, stores,
// and calculations around them.
package draft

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

// ScheduledJournalDraftStatus where a scheduled journal draft is in its life cycle.
type ScheduledJournalDraftStatus string

const (
	ScheduledJournalDraftStatusCreated   ScheduledJournalDraftStatus = "created"
	ScheduledJournalDraftStatusValidated ScheduledJournalDraftStatus = "validated"
	ScheduledJournalDraftStatusPublished ScheduledJournalDraftStatus = "published"
	ScheduledJournalDraftStatusRetired   ScheduledJournalDraftStatus = "retired"
)

// ScheduledJournalDraft is the record of a scheduled journal draft and its current status.
type ScheduledJournalDraft struct {
	Code        string
	Label       string
	Reviewer    string
	Amount      float64
	ExternalRef string
	Retries     int
	Status      ScheduledJournalDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledJournalDraft) IsTerminal() bool {
	switch s.Status {
	case ScheduledJournalDraftStatusRetired:
		return true
	}
	return false
}

func (s *ScheduledJournalDraft) CanMoveTo(next ScheduledJournalDraftStatus) bool {
	switch s.Status {
	case ScheduledJournalDraftStatusCreated:
		switch next {
		case ScheduledJournalDraftStatusValidated, ScheduledJournalDraftStatusRetired:
			return true
		}
		return false
	case ScheduledJournalDraftStatusValidated:
		return next == ScheduledJournalDraftStatusPublished || next == ScheduledJournalDraftStatusRetired
	case ScheduledJournalDraftStatusPublished:
		switch next {
		case ScheduledJournalDraftStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledJournalDraft) MoveTo(next ScheduledJournalDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled journal draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledJournalDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scheduled journal draft", s.Code)
}

func (s *ScheduledJournalDraft) NetTotal() float64 {
	return math.Round(s.Amount*float64(s.Retries)*100) / 100
}

func (s *ScheduledJournalDraft) Copy() *ScheduledJournalDraft {
	return &ScheduledJournalDraft{
		Code:        s.Code,
		Label:       s.Label,
		Reviewer:    s.Reviewer,
		Amount:      s.Amount,
		ExternalRef: s.ExternalRef,
		Retries:     s.Retries,
		Status:      s.Status,
	}
}

func (s *ScheduledJournalDraft) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledJournalDraft starts a scheduled journal draft in status created.
func NewScheduledJournalDraft(code string, label string) *ScheduledJournalDraft {
	return &ScheduledJournalDraft{
		Code:        code,
		Label:       label,
		Reviewer:    "",
		Amount:      0.0,
		ExternalRef: "",
		Retries:     0,
		Status:      ScheduledJournalDraftStatusCreated,
	}
}

// ScheduledJournalDraftRule is a rule a scheduled journal draft must pass. Check returns its problems, or
// none.
type ScheduledJournalDraftRule interface {
	Check(item *ScheduledJournalDraft) []string
}

type ScheduledJournalDraftRequiredExternalRefRule struct {
	Message string
}

var _ ScheduledJournalDraftRule = (*ScheduledJournalDraftRequiredExternalRefRule)(nil)

func (s *ScheduledJournalDraftRequiredExternalRefRule) Check(item *ScheduledJournalDraft) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledJournalDraftCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledJournalDraftRule = (*ScheduledJournalDraftCodeLengthRule)(nil)

func (s *ScheduledJournalDraftCodeLengthRule) Check(item *ScheduledJournalDraft) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledJournalDraftRequiredLabelRule struct {
	Message string
}

var _ ScheduledJournalDraftRule = (*ScheduledJournalDraftRequiredLabelRule)(nil)

func (s *ScheduledJournalDraftRequiredLabelRule) Check(item *ScheduledJournalDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledJournalDraftExternalRefLengthRule struct {
	MaxLength int
}

var _ ScheduledJournalDraftRule = (*ScheduledJournalDraftExternalRefLengthRule)(nil)

func (s *ScheduledJournalDraftExternalRefLengthRule) Check(item *ScheduledJournalDraft) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledJournalDraftReviewerLengthRule struct {
	MaxLength int
}

var _ ScheduledJournalDraftRule = (*ScheduledJournalDraftReviewerLengthRule)(nil)

func (s *ScheduledJournalDraftReviewerLengthRule) Check(item *ScheduledJournalDraft) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledJournalDraftLabelLengthRule struct {
	MaxLength int
}

var _ ScheduledJournalDraftRule = (*ScheduledJournalDraftLabelLengthRule)(nil)

func (s *ScheduledJournalDraftLabelLengthRule) Check(item *ScheduledJournalDraft) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledJournalDraftValidator runs every rule of a scheduled journal draft.
type ScheduledJournalDraftValidator struct {
	Rules []ScheduledJournalDraftRule
}

func (s *ScheduledJournalDraftValidator) Validate(item *ScheduledJournalDraft) []string {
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

func (s *ScheduledJournalDraftValidator) RequireValid(item *ScheduledJournalDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledJournalDraftValidator) ValidateAll(items []*ScheduledJournalDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledJournalDraftValidator() *ScheduledJournalDraftValidator {
	return &ScheduledJournalDraftValidator{
		Rules: []ScheduledJournalDraftRule{
			&ScheduledJournalDraftRequiredExternalRefRule{Message: "scheduled journal draft needs this field"},
			&ScheduledJournalDraftCodeLengthRule{MaxLength: 1000},
			&ScheduledJournalDraftRequiredLabelRule{Message: "scheduled journal draft needs an entry"},
			&ScheduledJournalDraftExternalRefLengthRule{MaxLength: 120},
			&ScheduledJournalDraftReviewerLengthRule{MaxLength: 3600},
			&ScheduledJournalDraftLabelLengthRule{MaxLength: 255},
		},
	}
}

// ScheduledJournalDraftStore keeps scheduled journal drafts by code.
type ScheduledJournalDraftStore interface {
	Find(code string) (*ScheduledJournalDraft, bool)
	Save(item *ScheduledJournalDraft)
	Remove(code string) bool
	List() []*ScheduledJournalDraft
}

// MemoryScheduledJournalDraftStore keeps records in memory, in the order they were first saved.
type MemoryScheduledJournalDraftStore struct {
	Items map[string]*ScheduledJournalDraft
	Order []string
}

var _ ScheduledJournalDraftStore = (*MemoryScheduledJournalDraftStore)(nil)

func (m *MemoryScheduledJournalDraftStore) Find(code string) (*ScheduledJournalDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledJournalDraftStore) Save(item *ScheduledJournalDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledJournalDraftStore) Remove(code string) bool {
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

func (m *MemoryScheduledJournalDraftStore) List() []*ScheduledJournalDraft {
	out := []*ScheduledJournalDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledJournalDraftStore() ScheduledJournalDraftStore {
	return &MemoryScheduledJournalDraftStore{Items: map[string]*ScheduledJournalDraft{}, Order: []string{}}
}

// CachedScheduledJournalDraftStore serves reads from a short-lived cache in front of another store.
type CachedScheduledJournalDraftStore struct {
	Inner  ScheduledJournalDraftStore
	Cache  *cache.TTLCache[*ScheduledJournalDraft]
	Hits   int
	Misses int
}

var _ ScheduledJournalDraftStore = (*CachedScheduledJournalDraftStore)(nil)

func (c *CachedScheduledJournalDraftStore) Find(code string) (*ScheduledJournalDraft, bool) {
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

func (c *CachedScheduledJournalDraftStore) Save(item *ScheduledJournalDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledJournalDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledJournalDraftStore) List() []*ScheduledJournalDraft {
	return c.Inner.List()
}

func NewCachedScheduledJournalDraftStore(inner ScheduledJournalDraftStore, ttl int, clockValue clock.Clock) ScheduledJournalDraftStore {
	return &CachedScheduledJournalDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledJournalDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledJournalDraftQuery selects scheduled journal drafts. Empty fields match all.
type ScheduledJournalDraftQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledJournalDraftQuery) Matches(item *ScheduledJournalDraft) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledJournalDraftQuery) Apply(items []*ScheduledJournalDraft) []*ScheduledJournalDraft {
	matched := collections.Filter(items, func(candidate *ScheduledJournalDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledJournalDrafts(store ScheduledJournalDraftStore, query *ScheduledJournalDraftQuery) []*ScheduledJournalDraft {
	return query.Apply(store.List())
}

// ScheduledJournalDraftModifier is one step of the scheduled journal draft calculation.
type ScheduledJournalDraftModifier interface {
	Describe() string
	Adjust(item *ScheduledJournalDraft, value float64) float64
}

type ScheduledJournalDraftAmountOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledJournalDraftModifier = (*ScheduledJournalDraftAmountOffsetAdjuster)(nil)

func (s *ScheduledJournalDraftAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", s.Weight)
}

func (s *ScheduledJournalDraftAmountOffsetAdjuster) Adjust(item *ScheduledJournalDraft, value float64) float64 {
	return value + item.Amount*s.Weight
}

type LabelScheduledJournalDraftAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledJournalDraftModifier = (*LabelScheduledJournalDraftAdjuster)(nil)

func (l *LabelScheduledJournalDraftAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScheduledJournalDraftAdjuster) Adjust(item *ScheduledJournalDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedScheduledJournalDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledJournalDraftModifier = (*FlaggedScheduledJournalDraftAdjuster)(nil)

func (f *FlaggedScheduledJournalDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledJournalDraftAdjuster) Adjust(item *ScheduledJournalDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentScheduledJournalDraftAdjuster struct {
	Percent float64
}

var _ ScheduledJournalDraftModifier = (*PercentScheduledJournalDraftAdjuster)(nil)

func (p *PercentScheduledJournalDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledJournalDraftAdjuster) Adjust(item *ScheduledJournalDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredScheduledJournalDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledJournalDraftModifier = (*TieredScheduledJournalDraftAdjuster)(nil)

func (tsjda *TieredScheduledJournalDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsjda.Bounds))
}

func (tsjda *TieredScheduledJournalDraftAdjuster) Adjust(item *ScheduledJournalDraft, value float64) float64 {
	for index := range len(tsjda.Bounds) {
		if value <= tsjda.Bounds[index] && index < len(tsjda.Rates) {
			return value * tsjda.Rates[index]
		}
	}
	return value
}

type RoundingScheduledJournalDraftAdjuster struct {
	Step float64
}

var _ ScheduledJournalDraftModifier = (*RoundingScheduledJournalDraftAdjuster)(nil)

func (r *RoundingScheduledJournalDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledJournalDraftAdjuster) Adjust(item *ScheduledJournalDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScheduledJournalDraftEngine runs the scheduled journal draft steps in order and keeps a trace of each.
type ScheduledJournalDraftEngine struct {
	Steps   []ScheduledJournalDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledJournalDraftEngine) Evaluate(item *ScheduledJournalDraft) float64 {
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

func (s *ScheduledJournalDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledJournalDraftEngine) EvaluateAll(items []*ScheduledJournalDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScheduledJournalDraftEngine(flagsValue *flags.Registry) *ScheduledJournalDraftEngine {
	return &ScheduledJournalDraftEngine{
		Steps: []ScheduledJournalDraftModifier{
			&ScheduledJournalDraftAmountOffsetAdjuster{Weight: 0.35},
			&LabelScheduledJournalDraftAdjuster{Factors: map[string]float64{"north": 1.08, "west": 1.02}},
			&FlaggedScheduledJournalDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-journal-draft-strict",
				Percent: 5.6,
			},
			&PercentScheduledJournalDraftAdjuster{Percent: -1.0},
			&TieredScheduledJournalDraftAdjuster{
				Bounds: []float64{6016.0, 8148.0, 9261.0, 9548.0},
				Rates:  []float64{0.83, 1.08, 1.16, 1.01},
			},
			&RoundingScheduledJournalDraftAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 60502.4,
	}
}

// ScheduledJournalDraftView how screens and exports show a scheduled journal draft.
type ScheduledJournalDraftView struct {
	CodeText        string
	Label           string
	ReviewerText    string
	Amount          string
	ExternalRefText string
	Retries         string
	StatusLabel     string
}

func ToScheduledJournalDraftView(item *ScheduledJournalDraft) *ScheduledJournalDraftView {
	return &ScheduledJournalDraftView{
		CodeText:        text.Truncate(item.Code, 120),
		Label:           item.Label,
		ReviewerText:    item.Reviewer,
		Amount:          strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ExternalRefText: item.ExternalRef,
		Retries:         strconv.Itoa(item.Retries),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledJournalDraftViews(items []*ScheduledJournalDraft) []*ScheduledJournalDraftView {
	views := []*ScheduledJournalDraftView{}
	for _, item := range items {
		views = append(views, ToScheduledJournalDraftView(item))
	}
	return views
}

func SumScheduledJournalDraftView(view *ScheduledJournalDraftView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedAmount + float64(parsedRetries), nil
}

// ScheduledJournalDraftCoordinator moves scheduled journal drafts through their life cycle and keeps a
// journal of what it did.
type ScheduledJournalDraftCoordinator struct {
	Store     ScheduledJournalDraftStore
	Validator *ScheduledJournalDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledJournalDraftEngine
}

func (s *ScheduledJournalDraftCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledJournalDraftCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled journal draft %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledJournalDraftStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ScheduledJournalDraftCoordinator) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled journal draft %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledJournalDraftStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ScheduledJournalDraftCoordinator) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled journal draft %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledJournalDraftCoordinator) ReviewStale(cutoff int) int {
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

func NewScheduledJournalDraftCoordinator(store ScheduledJournalDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledJournalDraftCoordinator {
	return &ScheduledJournalDraftCoordinator{
		Store:     store,
		Validator: DefaultScheduledJournalDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledJournalDraftEngine(flagsValue),
	}
}

// NormalizeScheduledJournalDraftCode puts a scheduled journal draft code in its canonical SJD- form.
func NormalizeScheduledJournalDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SJD-") {
		return clean
	}
	return fmt.Sprintf("SJD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScheduledJournalDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func MergeScheduledJournalDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
