package recorditem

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

// CompetitorQuoteDraftStatus where a competitor quote draft is in its life cycle.
type CompetitorQuoteDraftStatus string

const (
	CompetitorQuoteDraftStatusProposed  CompetitorQuoteDraftStatus = "proposed"
	CompetitorQuoteDraftStatusApproved  CompetitorQuoteDraftStatus = "approved"
	CompetitorQuoteDraftStatusRejected  CompetitorQuoteDraftStatus = "rejected"
	CompetitorQuoteDraftStatusWithdrawn CompetitorQuoteDraftStatus = "withdrawn"
)

// CompetitorQuoteDraft is a competitor quote draft as the competitor quote team keeps it.
type CompetitorQuoteDraft struct {
	Code       string
	Title      string
	Reviewer   string
	GraceDays  int
	Phone      string
	Sequence   int
	MarginRate float64
	Name       string
	Threshold  float64
	Status     CompetitorQuoteDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteDraft) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteDraftStatusWithdrawn:
		return true
	}
	return false
}

func (c *CompetitorQuoteDraft) CanMoveTo(next CompetitorQuoteDraftStatus) bool {
	switch c.Status {
	case CompetitorQuoteDraftStatusProposed:
		switch next {
		case CompetitorQuoteDraftStatusRejected, CompetitorQuoteDraftStatusWithdrawn:
			return true
		}
		return false
	case CompetitorQuoteDraftStatusApproved:
		switch next {
		case CompetitorQuoteDraftStatusRejected:
			return true
		}
		return false
	case CompetitorQuoteDraftStatusRejected:
		return next == CompetitorQuoteDraftStatusWithdrawn
	}
	return false
}

func (c *CompetitorQuoteDraft) MoveTo(next CompetitorQuoteDraftStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote draft %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteDraft) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote draft", c.Code)
}

func (c *CompetitorQuoteDraft) ProjectedValue() float64 {
	return math.Round((c.Threshold-float64(c.Sequence))*100) / 100
}

func (c *CompetitorQuoteDraft) Copy() *CompetitorQuoteDraft {
	return &CompetitorQuoteDraft{
		Code:       c.Code,
		Title:      c.Title,
		Reviewer:   c.Reviewer,
		GraceDays:  c.GraceDays,
		Phone:      c.Phone,
		Sequence:   c.Sequence,
		MarginRate: c.MarginRate,
		Name:       c.Name,
		Threshold:  c.Threshold,
		Status:     c.Status,
	}
}

func (c *CompetitorQuoteDraft) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCompetitorQuoteDraft starts a competitor quote draft in status proposed.
func NewCompetitorQuoteDraft(code string, title string) *CompetitorQuoteDraft {
	return &CompetitorQuoteDraft{
		Code:       code,
		Title:      title,
		Reviewer:   "",
		GraceDays:  0,
		Phone:      "",
		Sequence:   0,
		MarginRate: 0.0,
		Name:       "",
		Threshold:  0.0,
		Status:     CompetitorQuoteDraftStatusProposed,
	}
}

// CompetitorQuoteDraftRule is a rule a competitor quote draft must pass. Check returns its problems, or none.
type CompetitorQuoteDraftRule interface {
	Check(item *CompetitorQuoteDraft) []string
}

type CompetitorQuoteDraftRequiredPhoneRule struct {
	Message string
}

var _ CompetitorQuoteDraftRule = (*CompetitorQuoteDraftRequiredPhoneRule)(nil)

func (c *CompetitorQuoteDraftRequiredPhoneRule) Check(item *CompetitorQuoteDraft) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteDraftRequiredCodeRule struct {
	Message string
}

var _ CompetitorQuoteDraftRule = (*CompetitorQuoteDraftRequiredCodeRule)(nil)

func (c *CompetitorQuoteDraftRequiredCodeRule) Check(item *CompetitorQuoteDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteDraftGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteDraftRule = (*CompetitorQuoteDraftGraceDaysRangeRule)(nil)

func (c *CompetitorQuoteDraftGraceDaysRangeRule) Check(item *CompetitorQuoteDraft) []string {
	value := item.GraceDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuoteDraftTitleLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteDraftRule = (*CompetitorQuoteDraftTitleLengthRule)(nil)

func (c *CompetitorQuoteDraftTitleLengthRule) Check(item *CompetitorQuoteDraft) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteDraftPhoneLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteDraftRule = (*CompetitorQuoteDraftPhoneLengthRule)(nil)

func (c *CompetitorQuoteDraftPhoneLengthRule) Check(item *CompetitorQuoteDraft) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CompetitorQuoteDraftValidator runs every rule of a competitor quote draft.
type CompetitorQuoteDraftValidator struct {
	Rules []CompetitorQuoteDraftRule
}

func (c *CompetitorQuoteDraftValidator) Validate(item *CompetitorQuoteDraft) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteDraftValidator) RequireValid(item *CompetitorQuoteDraft) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteDraftValidator) ValidateAll(items []*CompetitorQuoteDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteDraftValidator() *CompetitorQuoteDraftValidator {
	return &CompetitorQuoteDraftValidator{
		Rules: []CompetitorQuoteDraftRule{
			&CompetitorQuoteDraftRequiredPhoneRule{Message: "competitor quote draft needs an entry"},
			&CompetitorQuoteDraftRequiredCodeRule{Message: "competitor quote draft needs an entry"},
			&CompetitorQuoteDraftGraceDaysRangeRule{Min: 16, Max: 3600},
			&CompetitorQuoteDraftTitleLengthRule{MaxLength: 120},
			&CompetitorQuoteDraftPhoneLengthRule{MaxLength: 16},
		},
	}
}

// CompetitorQuoteDraftStore keeps competitor quote drafts by code.
type CompetitorQuoteDraftStore interface {
	Find(code string) (*CompetitorQuoteDraft, bool)
	Save(item *CompetitorQuoteDraft)
	Remove(code string) bool
	List() []*CompetitorQuoteDraft
}

// MemoryCompetitorQuoteDraftStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteDraftStore struct {
	Items map[string]*CompetitorQuoteDraft
	Order []string
}

var _ CompetitorQuoteDraftStore = (*MemoryCompetitorQuoteDraftStore)(nil)

func (m *MemoryCompetitorQuoteDraftStore) Find(code string) (*CompetitorQuoteDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteDraftStore) Save(item *CompetitorQuoteDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteDraftStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteDraftStore) List() []*CompetitorQuoteDraft {
	out := []*CompetitorQuoteDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteDraftStore() CompetitorQuoteDraftStore {
	return &MemoryCompetitorQuoteDraftStore{Items: map[string]*CompetitorQuoteDraft{}, Order: []string{}}
}

// CachedCompetitorQuoteDraftStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteDraftStore struct {
	Inner  CompetitorQuoteDraftStore
	Cache  *cache.TTLCache[*CompetitorQuoteDraft]
	Hits   int
	Misses int
}

var _ CompetitorQuoteDraftStore = (*CachedCompetitorQuoteDraftStore)(nil)

func (c *CachedCompetitorQuoteDraftStore) Find(code string) (*CompetitorQuoteDraft, bool) {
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

func (c *CachedCompetitorQuoteDraftStore) Save(item *CompetitorQuoteDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteDraftStore) List() []*CompetitorQuoteDraft {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteDraftStore(inner CompetitorQuoteDraftStore, ttl int, clockValue clock.Clock) CompetitorQuoteDraftStore {
	return &CachedCompetitorQuoteDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteDraftQuery selects competitor quote drafts. Empty fields match all.
type CompetitorQuoteDraftQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteDraftQuery) Matches(item *CompetitorQuoteDraft) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteDraftQuery) Apply(items []*CompetitorQuoteDraft) []*CompetitorQuoteDraft {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteDraft) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteDrafts(store CompetitorQuoteDraftStore, query *CompetitorQuoteDraftQuery) []*CompetitorQuoteDraft {
	return query.Apply(store.List())
}

// CompetitorQuoteDraftStep is one step of the competitor quote draft calculation.
type CompetitorQuoteDraftStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteDraft, value float64) float64
}

type CapCompetitorQuoteDraftAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteDraftStep = (*CapCompetitorQuoteDraftAdjuster)(nil)

func (c *CapCompetitorQuoteDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteDraftAdjuster) Adjust(item *CompetitorQuoteDraft, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCompetitorQuoteDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteDraftStep = (*FlaggedCompetitorQuoteDraftAdjuster)(nil)

func (f *FlaggedCompetitorQuoteDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteDraftAdjuster) Adjust(item *CompetitorQuoteDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleCompetitorQuoteDraftAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteDraftStep = (*TitleCompetitorQuoteDraftAdjuster)(nil)

func (tcqda *TitleCompetitorQuoteDraftAdjuster) Describe() string {
	return "by title"
}

func (tcqda *TitleCompetitorQuoteDraftAdjuster) Adjust(item *CompetitorQuoteDraft, value float64) float64 {
	factor, ok := tcqda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CompetitorQuoteDraftEngine runs the competitor quote draft steps in order and keeps a trace of each.
type CompetitorQuoteDraftEngine struct {
	Steps   []CompetitorQuoteDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteDraftEngine) Run(item *CompetitorQuoteDraft) float64 {
	current := item.ProjectedValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteDraftEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteDraftEngine) EvaluateAll(items []*CompetitorQuoteDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteDraftEngine(flagsValue *flags.Registry) *CompetitorQuoteDraftEngine {
	return &CompetitorQuoteDraftEngine{
		Steps: []CompetitorQuoteDraftStep{
			&CapCompetitorQuoteDraftAdjuster{Cap: 14607.0},
			&FlaggedCompetitorQuoteDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-draft-seasonal",
				Percent: 2.3,
			},
			&TitleCompetitorQuoteDraftAdjuster{
				Factors: map[string]float64{"north": 1.23, "south": 0.86, "east": 1.25},
			},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 83950.8,
	}
}

// CompetitorQuoteDraftView how screens and exports show a competitor quote draft.
type CompetitorQuoteDraftView struct {
	Code           string
	TitleText      string
	ReviewerText   string
	GraceDays      string
	Phone          string
	Sequence       string
	MarginRateText string
	Name           string
	Threshold      string
	StatusLabel    string
}

func ToCompetitorQuoteDraftView(item *CompetitorQuoteDraft) *CompetitorQuoteDraftView {
	return &CompetitorQuoteDraftView{
		Code:           item.Code,
		TitleText:      text.Truncate(item.Title, 40),
		ReviewerText:   item.Reviewer,
		GraceDays:      strconv.Itoa(item.GraceDays),
		Phone:          text.Truncate(item.Phone, 40),
		Sequence:       strconv.Itoa(item.Sequence),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Name:           text.Truncate(item.Name, 64),
		Threshold:      strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteDraftViews(items []*CompetitorQuoteDraft) []*CompetitorQuoteDraftView {
	views := []*CompetitorQuoteDraftView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteDraftView(item))
	}
	return views
}

func SumCompetitorQuoteDraftView(view *CompetitorQuoteDraftView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedSequence) + parsedMarginRate, nil
}

// CompetitorQuoteDraftDesk moves competitor quote drafts through their life cycle and keeps a journal of what
// it did.
type CompetitorQuoteDraftDesk struct {
	Store     CompetitorQuoteDraftStore
	Validator *CompetitorQuoteDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteDraftEngine
}

func (c *CompetitorQuoteDraftDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteDraftDesk) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote draft %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteDraftStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CompetitorQuoteDraftDesk) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote draft %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteDraftStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteDraftDesk) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote draft %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteDraftDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCompetitorQuoteDraftDesk(store CompetitorQuoteDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuoteDraftDesk {
	return &CompetitorQuoteDraftDesk{
		Store:     store,
		Validator: DefaultCompetitorQuoteDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteDraftEngine(flagsValue),
	}
}

func CompetitorQuoteDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func CompetitorQuoteDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CompetitorQuoteDraftBudgetFit counts how many amounts fit in a budget of 89448.0, in order.
func CompetitorQuoteDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89448.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
