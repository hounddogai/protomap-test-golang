// Package bundle holds the shrink bundle records of storeops's shrink work, and the rules, stores, and
// calculations around them.
package bundle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkBundleStatus where a shrink bundle is in its life cycle.
type ShrinkBundleStatus string

const (
	ShrinkBundleStatusNew     ShrinkBundleStatus = "new"
	ShrinkBundleStatusQueued  ShrinkBundleStatus = "queued"
	ShrinkBundleStatusRunning ShrinkBundleStatus = "running"
	ShrinkBundleStatusDone    ShrinkBundleStatus = "done"
	ShrinkBundleStatusFailed  ShrinkBundleStatus = "failed"
)

// ShrinkBundle is the record of a shrink bundle and its current status.
type ShrinkBundle struct {
	Code      string
	Title     string
	Threshold float64
	Sequence  int
	StartsAt  int
	Reviewer  string
	Status    ShrinkBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkBundle) IsTerminal() bool {
	switch s.Status {
	case ShrinkBundleStatusFailed:
		return true
	}
	return false
}

func (s *ShrinkBundle) CanMoveTo(next ShrinkBundleStatus) bool {
	switch s.Status {
	case ShrinkBundleStatusNew:
		return next == ShrinkBundleStatusQueued
	case ShrinkBundleStatusQueued:
		switch next {
		case ShrinkBundleStatusDone, ShrinkBundleStatusFailed:
			return true
		}
		return false
	case ShrinkBundleStatusRunning:
		switch next {
		case ShrinkBundleStatusDone:
			return true
		}
		return false
	case ShrinkBundleStatusDone:
		return next == ShrinkBundleStatusFailed
	}
	return false
}

func (s *ShrinkBundle) MoveTo(next ShrinkBundleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink bundle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkBundle) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ShrinkBundle) NetTotal() float64 {
	return math.Round((float64(s.StartsAt)-float64(s.Sequence))*100) / 100
}

func (s *ShrinkBundle) Copy() *ShrinkBundle {
	return &ShrinkBundle{
		Code:      s.Code,
		Title:     s.Title,
		Threshold: s.Threshold,
		Sequence:  s.Sequence,
		StartsAt:  s.StartsAt,
		Reviewer:  s.Reviewer,
		Status:    s.Status,
	}
}

func (s *ShrinkBundle) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShrinkBundle starts a shrink bundle in status new.
func NewShrinkBundle(code string, title string) *ShrinkBundle {
	return &ShrinkBundle{
		Code:      code,
		Title:     title,
		Threshold: 0.0,
		Sequence:  0,
		StartsAt:  0,
		Reviewer:  "",
		Status:    ShrinkBundleStatusNew,
	}
}

// ShrinkBundleRule is a rule a shrink bundle must pass. Check returns its problems, or none.
type ShrinkBundleRule interface {
	Check(item *ShrinkBundle) []string
}

type ShrinkBundleCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkBundleRule = (*ShrinkBundleCodeLengthRule)(nil)

func (s *ShrinkBundleCodeLengthRule) Check(item *ShrinkBundle) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkBundleCodePrefixRule struct {
	Prefix string
}

var _ ShrinkBundleRule = (*ShrinkBundleCodePrefixRule)(nil)

func (s *ShrinkBundleCodePrefixRule) Check(item *ShrinkBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkBundleReviewerLengthRule struct {
	MaxLength int
}

var _ ShrinkBundleRule = (*ShrinkBundleReviewerLengthRule)(nil)

func (s *ShrinkBundleReviewerLengthRule) Check(item *ShrinkBundle) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkBundleRequiredTitleRule struct {
	Message string
}

var _ ShrinkBundleRule = (*ShrinkBundleRequiredTitleRule)(nil)

func (s *ShrinkBundleRequiredTitleRule) Check(item *ShrinkBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShrinkBundleValidator runs every rule of a shrink bundle.
type ShrinkBundleValidator struct {
	Rules []ShrinkBundleRule
}

func (s *ShrinkBundleValidator) Validate(item *ShrinkBundle) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkBundleValidator) RequireValid(item *ShrinkBundle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkBundleValidator) ValidateAll(items []*ShrinkBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkBundleValidator() *ShrinkBundleValidator {
	return &ShrinkBundleValidator{
		Rules: []ShrinkBundleRule{
			&ShrinkBundleCodeLengthRule{MaxLength: 255},
			&ShrinkBundleCodePrefixRule{Prefix: "ACM"},
			&ShrinkBundleReviewerLengthRule{MaxLength: 120},
			&ShrinkBundleRequiredTitleRule{Message: "shrink bundle needs an entry"},
		},
	}
}

// ShrinkBundleStore keeps shrink bundles by code.
type ShrinkBundleStore interface {
	Find(code string) (*ShrinkBundle, bool)
	Save(item *ShrinkBundle)
	Remove(code string) bool
	List() []*ShrinkBundle
}

// MemoryShrinkBundleStore keeps records in memory, in the order they were first saved.
type MemoryShrinkBundleStore struct {
	Items map[string]*ShrinkBundle
	Order []string
}

var _ ShrinkBundleStore = (*MemoryShrinkBundleStore)(nil)

func (m *MemoryShrinkBundleStore) Find(code string) (*ShrinkBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkBundleStore) Save(item *ShrinkBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkBundleStore) Remove(code string) bool {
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

func (m *MemoryShrinkBundleStore) List() []*ShrinkBundle {
	out := []*ShrinkBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkBundleStore() ShrinkBundleStore {
	return &MemoryShrinkBundleStore{Items: map[string]*ShrinkBundle{}, Order: []string{}}
}

// CachedShrinkBundleStore serves reads from a short-lived cache in front of another store.
type CachedShrinkBundleStore struct {
	Inner  ShrinkBundleStore
	Cache  *cache.TTLCache[*ShrinkBundle]
	Hits   int
	Misses int
}

var _ ShrinkBundleStore = (*CachedShrinkBundleStore)(nil)

func (c *CachedShrinkBundleStore) Find(code string) (*ShrinkBundle, bool) {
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

func (c *CachedShrinkBundleStore) Save(item *ShrinkBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkBundleStore) List() []*ShrinkBundle {
	return c.Inner.List()
}

func NewCachedShrinkBundleStore(inner ShrinkBundleStore, ttl int, clockValue clock.Clock) ShrinkBundleStore {
	return &CachedShrinkBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkBundleQuery selects shrink bundles. Empty fields match all.
type ShrinkBundleQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (s *ShrinkBundleQuery) Matches(item *ShrinkBundle) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Threshold < s.MinThreshold {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkBundleQuery) Apply(items []*ShrinkBundle) []*ShrinkBundle {
	matched := collections.Filter(items, func(candidate *ShrinkBundle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkBundles(store ShrinkBundleStore, query *ShrinkBundleQuery) []*ShrinkBundle {
	return query.Apply(store.List())
}

// ShrinkBundleModifier is one step of the shrink bundle calculation.
type ShrinkBundleModifier interface {
	Describe() string
	Adjust(item *ShrinkBundle, value float64) float64
}

type PercentShrinkBundleAdjuster struct {
	Percent float64
}

var _ ShrinkBundleModifier = (*PercentShrinkBundleAdjuster)(nil)

func (p *PercentShrinkBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkBundleAdjuster) Adjust(item *ShrinkBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedShrinkBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShrinkBundleModifier = (*FlaggedShrinkBundleAdjuster)(nil)

func (f *FlaggedShrinkBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShrinkBundleAdjuster) Adjust(item *ShrinkBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredShrinkBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkBundleModifier = (*TieredShrinkBundleAdjuster)(nil)

func (tsba *TieredShrinkBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsba.Bounds))
}

func (tsba *TieredShrinkBundleAdjuster) Adjust(item *ShrinkBundle, value float64) float64 {
	for index := range len(tsba.Bounds) {
		if value <= tsba.Bounds[index] && index < len(tsba.Rates) {
			return value * tsba.Rates[index]
		}
	}
	return value
}

type TitleShrinkBundleAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkBundleModifier = (*TitleShrinkBundleAdjuster)(nil)

func (tsba *TitleShrinkBundleAdjuster) Describe() string {
	return "by title"
}

func (tsba *TitleShrinkBundleAdjuster) Adjust(item *ShrinkBundle, value float64) float64 {
	factor, ok := tsba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShrinkBundleEngine runs the shrink bundle steps in order and keeps a trace of each.
type ShrinkBundleEngine struct {
	Steps   []ShrinkBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkBundleEngine) Evaluate(item *ShrinkBundle) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkBundleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkBundleEngine) EvaluateAll(items []*ShrinkBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShrinkBundleEngine(flagsValue *flags.Registry) *ShrinkBundleEngine {
	return &ShrinkBundleEngine{
		Steps: []ShrinkBundleModifier{
			&PercentShrinkBundleAdjuster{Percent: -21.1},
			&FlaggedShrinkBundleAdjuster{Flags: flagsValue, Flag: "shrink-bundle-scheduled", Percent: 6.2},
			&TieredShrinkBundleAdjuster{
				Bounds: []float64{4874.0, 6867.0, 8683.0},
				Rates:  []float64{1.02, 1.06, 1.15},
			},
			&TitleShrinkBundleAdjuster{Factors: map[string]float64{"retail": 1.37, "north": 1.38}},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 39425.2,
	}
}

// ShrinkBundleView how screens and exports show a shrink bundle.
type ShrinkBundleView struct {
	CodeText    string
	Title       string
	Threshold   string
	Sequence    string
	StartsAt    string
	Reviewer    string
	StatusLabel string
}

func ToShrinkBundleView(item *ShrinkBundle) *ShrinkBundleView {
	return &ShrinkBundleView{
		CodeText:    text.Truncate(item.Code, 120),
		Title:       item.Title,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Sequence:    strconv.Itoa(item.Sequence),
		StartsAt:    strconv.Itoa(item.StartsAt),
		Reviewer:    item.Reviewer,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkBundleViews(items []*ShrinkBundle) []*ShrinkBundleView {
	views := []*ShrinkBundleView{}
	for _, item := range items {
		views = append(views, ToShrinkBundleView(item))
	}
	return views
}

func SumShrinkBundleView(view *ShrinkBundleView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedThreshold + float64(parsedSequence) + float64(parsedStartsAt), nil
}

// ShrinkBundleReport totals of shrink bundles by title.
type ShrinkBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkBundleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildShrinkBundleReport(title string, items []*ShrinkBundle, clockValue clock.Clock) *ShrinkBundleReport {
	groups := collections.GroupBy(items, func(entry *ShrinkBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkBundle) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkBundleService moves shrink bundles through their life cycle and keeps a journal of what it did.
type ShrinkBundleService struct {
	Store     ShrinkBundleStore
	Validator *ShrinkBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkBundleEngine
}

func (s *ShrinkBundleService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkBundleService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink bundle %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkBundleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ShrinkBundleService) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink bundle %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkBundleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ShrinkBundleService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink bundle %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkBundleService) ReviewStale(cutoff int) int {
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

func NewShrinkBundleService(store ShrinkBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShrinkBundleService {
	return &ShrinkBundleService{
		Store:     store,
		Validator: DefaultShrinkBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkBundleEngine(flagsValue),
	}
}

// ProbeShrinkBundle runs the default retry policy against a probe that succeeds late.
func ProbeShrinkBundle() int {
	policy := retry.DefaultPolicy("shrink-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeShrinkBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShrinkBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func ShrinkBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
