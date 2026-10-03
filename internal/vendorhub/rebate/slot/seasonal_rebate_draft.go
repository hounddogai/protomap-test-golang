package slot

import (
	"fmt"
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

// SeasonalRebateDraftStatus where a seasonal rebate draft is in its life cycle.
type SeasonalRebateDraftStatus string

const (
	SeasonalRebateDraftStatusRequested SeasonalRebateDraftStatus = "requested"
	SeasonalRebateDraftStatusGranted   SeasonalRebateDraftStatus = "granted"
	SeasonalRebateDraftStatusRevoked   SeasonalRebateDraftStatus = "revoked"
	SeasonalRebateDraftStatusExpired   SeasonalRebateDraftStatus = "expired"
)

// SeasonalRebateDraft is the record of a seasonal rebate draft and its current status.
type SeasonalRebateDraft struct {
	Code       string
	Title      string
	Segment    string
	Phone      string
	BasketSize int
	Notes      string
	ShelfCode  string
	Status     SeasonalRebateDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalRebateDraft) IsTerminal() bool {
	switch s.Status {
	case SeasonalRebateDraftStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalRebateDraft) CanMoveTo(next SeasonalRebateDraftStatus) bool {
	switch s.Status {
	case SeasonalRebateDraftStatusRequested:
		switch next {
		case SeasonalRebateDraftStatusExpired:
			return true
		}
		return false
	case SeasonalRebateDraftStatusGranted:
		switch next {
		case SeasonalRebateDraftStatusRevoked:
			return true
		}
		return false
	case SeasonalRebateDraftStatusRevoked:
		switch next {
		case SeasonalRebateDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalRebateDraft) MoveTo(next SeasonalRebateDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal rebate draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalRebateDraft) Label() string {
	return fmt.Sprintf("%v %v", "seasonal rebate draft", s.Code)
}

func (s *SeasonalRebateDraft) MeasuredValue() float64 {
	return float64(s.BasketSize)
}

func (s *SeasonalRebateDraft) Copy() *SeasonalRebateDraft {
	return &SeasonalRebateDraft{
		Code:       s.Code,
		Title:      s.Title,
		Segment:    s.Segment,
		Phone:      s.Phone,
		BasketSize: s.BasketSize,
		Notes:      s.Notes,
		ShelfCode:  s.ShelfCode,
		Status:     s.Status,
	}
}

func (s *SeasonalRebateDraft) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSeasonalRebateDraft starts a seasonal rebate draft in status requested.
func NewSeasonalRebateDraft(code string, title string) *SeasonalRebateDraft {
	return &SeasonalRebateDraft{
		Code:       code,
		Title:      title,
		Segment:    "",
		Phone:      "",
		BasketSize: 0,
		Notes:      "",
		ShelfCode:  "",
		Status:     SeasonalRebateDraftStatusRequested,
	}
}

// SeasonalRebateDraftRule is a rule a seasonal rebate draft must pass. Check returns its problems, or none.
type SeasonalRebateDraftRule interface {
	Check(item *SeasonalRebateDraft) []string
}

type SeasonalRebateDraftPhoneLengthRule struct {
	MaxLength int
}

var _ SeasonalRebateDraftRule = (*SeasonalRebateDraftPhoneLengthRule)(nil)

func (s *SeasonalRebateDraftPhoneLengthRule) Check(item *SeasonalRebateDraft) []string {
	size := len(item.Phone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalRebateDraftRequiredPhoneRule struct {
	Message string
}

var _ SeasonalRebateDraftRule = (*SeasonalRebateDraftRequiredPhoneRule)(nil)

func (s *SeasonalRebateDraftRequiredPhoneRule) Check(item *SeasonalRebateDraft) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalRebateDraftTitleLengthRule struct {
	MaxLength int
}

var _ SeasonalRebateDraftRule = (*SeasonalRebateDraftTitleLengthRule)(nil)

func (s *SeasonalRebateDraftTitleLengthRule) Check(item *SeasonalRebateDraft) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalRebateDraftAllowedShelfCodeRule struct {
	Allowed []string
}

var _ SeasonalRebateDraftRule = (*SeasonalRebateDraftAllowedShelfCodeRule)(nil)

func (s *SeasonalRebateDraftAllowedShelfCodeRule) Check(item *SeasonalRebateDraft) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is not allowed", item.ShelfCode)}
	}
	return []string{}
}

type SeasonalRebateDraftCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalRebateDraftRule = (*SeasonalRebateDraftCodeLengthRule)(nil)

func (s *SeasonalRebateDraftCodeLengthRule) Check(item *SeasonalRebateDraft) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalRebateDraftSegmentLengthRule struct {
	MaxLength int
}

var _ SeasonalRebateDraftRule = (*SeasonalRebateDraftSegmentLengthRule)(nil)

func (s *SeasonalRebateDraftSegmentLengthRule) Check(item *SeasonalRebateDraft) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalRebateDraftValidator runs every rule of a seasonal rebate draft.
type SeasonalRebateDraftValidator struct {
	Rules []SeasonalRebateDraftRule
}

func (s *SeasonalRebateDraftValidator) Validate(item *SeasonalRebateDraft) []string {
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

func (s *SeasonalRebateDraftValidator) RequireValid(item *SeasonalRebateDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalRebateDraftValidator) ValidateAll(items []*SeasonalRebateDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalRebateDraftValidator() *SeasonalRebateDraftValidator {
	return &SeasonalRebateDraftValidator{
		Rules: []SeasonalRebateDraftRule{
			&SeasonalRebateDraftPhoneLengthRule{MaxLength: 255},
			&SeasonalRebateDraftRequiredPhoneRule{Message: "seasonal rebate draft needs a value"},
			&SeasonalRebateDraftTitleLengthRule{MaxLength: 1000},
			&SeasonalRebateDraftAllowedShelfCodeRule{Allowed: []string{"primary", "adaptive"}},
			&SeasonalRebateDraftCodeLengthRule{MaxLength: 3600},
			&SeasonalRebateDraftSegmentLengthRule{MaxLength: 120},
		},
	}
}

// SeasonalRebateDraftStore keeps seasonal rebate drafts by code.
type SeasonalRebateDraftStore interface {
	Find(code string) (*SeasonalRebateDraft, bool)
	Save(item *SeasonalRebateDraft)
	Remove(code string) bool
	List() []*SeasonalRebateDraft
}

// MemorySeasonalRebateDraftStore keeps records in memory, in the order they were first saved.
type MemorySeasonalRebateDraftStore struct {
	Items map[string]*SeasonalRebateDraft
	Order []string
}

var _ SeasonalRebateDraftStore = (*MemorySeasonalRebateDraftStore)(nil)

func (m *MemorySeasonalRebateDraftStore) Find(code string) (*SeasonalRebateDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalRebateDraftStore) Save(item *SeasonalRebateDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalRebateDraftStore) Remove(code string) bool {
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

func (m *MemorySeasonalRebateDraftStore) List() []*SeasonalRebateDraft {
	out := []*SeasonalRebateDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalRebateDraftStore() SeasonalRebateDraftStore {
	return &MemorySeasonalRebateDraftStore{Items: map[string]*SeasonalRebateDraft{}, Order: []string{}}
}

// CachedSeasonalRebateDraftStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalRebateDraftStore struct {
	Inner  SeasonalRebateDraftStore
	Cache  *cache.TTLCache[*SeasonalRebateDraft]
	Hits   int
	Misses int
}

var _ SeasonalRebateDraftStore = (*CachedSeasonalRebateDraftStore)(nil)

func (c *CachedSeasonalRebateDraftStore) Find(code string) (*SeasonalRebateDraft, bool) {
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

func (c *CachedSeasonalRebateDraftStore) Save(item *SeasonalRebateDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalRebateDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalRebateDraftStore) List() []*SeasonalRebateDraft {
	return c.Inner.List()
}

func NewCachedSeasonalRebateDraftStore(inner SeasonalRebateDraftStore, ttl int, clockValue clock.Clock) SeasonalRebateDraftStore {
	return &CachedSeasonalRebateDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalRebateDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalRebateDraftQuery selects seasonal rebate drafts. Empty fields match all.
type SeasonalRebateDraftQuery struct {
	Segment       string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *SeasonalRebateDraftQuery) Matches(item *SeasonalRebateDraft) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.BasketSize < s.MinBasketSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalRebateDraftQuery) Apply(items []*SeasonalRebateDraft) []*SeasonalRebateDraft {
	matched := collections.Filter(items, func(candidate *SeasonalRebateDraft) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalRebateDrafts(store SeasonalRebateDraftStore, query *SeasonalRebateDraftQuery) []*SeasonalRebateDraft {
	return query.Apply(store.List())
}

// SeasonalRebateDraftFactor is one step of the seasonal rebate draft calculation.
type SeasonalRebateDraftFactor interface {
	Describe() string
	Adjust(item *SeasonalRebateDraft, value float64) float64
}

type SeasonalRebateDraftBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalRebateDraftFactor = (*SeasonalRebateDraftBasketSizeOffsetAdjuster)(nil)

func (s *SeasonalRebateDraftBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", s.Weight)
}

func (s *SeasonalRebateDraftBasketSizeOffsetAdjuster) Adjust(item *SeasonalRebateDraft, value float64) float64 {
	return value + float64(item.BasketSize)*s.Weight
}

type TieredSeasonalRebateDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalRebateDraftFactor = (*TieredSeasonalRebateDraftAdjuster)(nil)

func (tsrda *TieredSeasonalRebateDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsrda.Bounds))
}

func (tsrda *TieredSeasonalRebateDraftAdjuster) Adjust(item *SeasonalRebateDraft, value float64) float64 {
	for index := range len(tsrda.Bounds) {
		if value <= tsrda.Bounds[index] && index < len(tsrda.Rates) {
			return value * tsrda.Rates[index]
		}
	}
	return value
}

type FlaggedSeasonalRebateDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalRebateDraftFactor = (*FlaggedSeasonalRebateDraftAdjuster)(nil)

func (f *FlaggedSeasonalRebateDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalRebateDraftAdjuster) Adjust(item *SeasonalRebateDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSeasonalRebateDraftAdjuster struct {
	Minimum float64
}

var _ SeasonalRebateDraftFactor = (*MinimumSeasonalRebateDraftAdjuster)(nil)

func (m *MinimumSeasonalRebateDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalRebateDraftAdjuster) Adjust(item *SeasonalRebateDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapSeasonalRebateDraftAdjuster struct {
	Cap float64
}

var _ SeasonalRebateDraftFactor = (*CapSeasonalRebateDraftAdjuster)(nil)

func (c *CapSeasonalRebateDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalRebateDraftAdjuster) Adjust(item *SeasonalRebateDraft, value float64) float64 {
	return min(value, c.Cap)
}

type SegmentSeasonalRebateDraftAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalRebateDraftFactor = (*SegmentSeasonalRebateDraftAdjuster)(nil)

func (s *SegmentSeasonalRebateDraftAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentSeasonalRebateDraftAdjuster) Adjust(item *SeasonalRebateDraft, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SeasonalRebateDraftEngine runs the seasonal rebate draft steps in order and keeps a trace of each.
type SeasonalRebateDraftEngine struct {
	Steps   []SeasonalRebateDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalRebateDraftEngine) Run(item *SeasonalRebateDraft) float64 {
	current := item.MeasuredValue()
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

func (s *SeasonalRebateDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalRebateDraftEngine) EvaluateAll(items []*SeasonalRebateDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSeasonalRebateDraftEngine(flagsValue *flags.Registry) *SeasonalRebateDraftEngine {
	return &SeasonalRebateDraftEngine{
		Steps: []SeasonalRebateDraftFactor{
			&SeasonalRebateDraftBasketSizeOffsetAdjuster{Weight: 0.78},
			&TieredSeasonalRebateDraftAdjuster{Bounds: []float64{4823.0, 5662.0}, Rates: []float64{1.03, 1.0}},
			&FlaggedSeasonalRebateDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-rebate-draft-default",
				Percent: -7.1,
			},
			&MinimumSeasonalRebateDraftAdjuster{Minimum: 36.9},
			&CapSeasonalRebateDraftAdjuster{Cap: 12743.0},
			&SegmentSeasonalRebateDraftAdjuster{Factors: map[string]float64{"online": 1.31}},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 92937.1,
	}
}

// SeasonalRebateDraftView how screens and exports show a seasonal rebate draft.
type SeasonalRebateDraftView struct {
	Code        string
	Title       string
	Segment     string
	Phone       string
	BasketSize  string
	Notes       string
	ShelfCode   string
	StatusLabel string
}

func ToSeasonalRebateDraftView(item *SeasonalRebateDraft) *SeasonalRebateDraftView {
	return &SeasonalRebateDraftView{
		Code:        item.Code,
		Title:       item.Title,
		Segment:     text.Truncate(item.Segment, 40),
		Phone:       item.Phone,
		BasketSize:  strconv.Itoa(item.BasketSize),
		Notes:       item.Notes,
		ShelfCode:   item.ShelfCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalRebateDraftViews(items []*SeasonalRebateDraft) []*SeasonalRebateDraftView {
	views := []*SeasonalRebateDraftView{}
	for _, item := range items {
		views = append(views, ToSeasonalRebateDraftView(item))
	}
	return views
}

func SumSeasonalRebateDraftView(view *SeasonalRebateDraftView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedBasketSize), nil
}

// SeasonalRebateDraftWorkflow moves seasonal rebate drafts through their life cycle and keeps a journal of
// what it did.
type SeasonalRebateDraftWorkflow struct {
	Store     SeasonalRebateDraftStore
	Validator *SeasonalRebateDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalRebateDraftEngine
}

func (s *SeasonalRebateDraftWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalRebateDraftWorkflow) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal rebate draft %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalRebateDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalRebateDraftWorkflow) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal rebate draft %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalRebateDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalRebateDraftWorkflow) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal rebate draft %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalRebateDraftWorkflow) Audit(cutoff int) int {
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

func NewSeasonalRebateDraftWorkflow(store SeasonalRebateDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalRebateDraftWorkflow {
	return &SeasonalRebateDraftWorkflow{
		Store:     store,
		Validator: DefaultSeasonalRebateDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalRebateDraftEngine(flagsValue),
	}
}

// SeasonalRebateDraftBudgetFit counts how many amounts fit in a budget of 57052.0, in order.
func SeasonalRebateDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57052.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SeasonalRebateDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func SeasonalRebateDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
