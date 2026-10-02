package stockallocation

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

// SafetyStockAuditStatus where a safety stock audit is in its life cycle.
type SafetyStockAuditStatus string

const (
	SafetyStockAuditStatusPlanned    SafetyStockAuditStatus = "planned"
	SafetyStockAuditStatusScheduled  SafetyStockAuditStatus = "scheduled"
	SafetyStockAuditStatusInProgress SafetyStockAuditStatus = "in_progress"
	SafetyStockAuditStatusCompleted  SafetyStockAuditStatus = "completed"
	SafetyStockAuditStatusCancelled  SafetyStockAuditStatus = "cancelled"
)

// SafetyStockAudit is one safety stock audit, with what the planners need to act on it.
type SafetyStockAudit struct {
	Code       string
	Title      string
	Minimum    float64
	WindowDays int
	Reviewer   string
	ListPrice  float64
	Capacity   int
	Source     string
	Status     SafetyStockAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockAudit) IsTerminal() bool {
	switch s.Status {
	case SafetyStockAuditStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockAudit) CanMoveTo(next SafetyStockAuditStatus) bool {
	switch s.Status {
	case SafetyStockAuditStatusPlanned:
		switch next {
		case SafetyStockAuditStatusScheduled, SafetyStockAuditStatusCancelled:
			return true
		}
		return false
	case SafetyStockAuditStatusScheduled:
		switch next {
		case SafetyStockAuditStatusInProgress:
			return true
		}
		return false
	case SafetyStockAuditStatusInProgress:
		switch next {
		case SafetyStockAuditStatusCancelled:
			return true
		}
		return false
	case SafetyStockAuditStatusCompleted:
		return next == SafetyStockAuditStatusCancelled
	}
	return false
}

func (s *SafetyStockAudit) MoveTo(next SafetyStockAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockAudit) Label() string {
	return fmt.Sprintf("%v %v", "safety stock audit", s.Code)
}

func (s *SafetyStockAudit) ProjectedTotal() float64 {
	return math.Round((float64(s.Capacity)-s.Minimum)*100) / 100
}

func (s *SafetyStockAudit) Copy() *SafetyStockAudit {
	return &SafetyStockAudit{
		Code:       s.Code,
		Title:      s.Title,
		Minimum:    s.Minimum,
		WindowDays: s.WindowDays,
		Reviewer:   s.Reviewer,
		ListPrice:  s.ListPrice,
		Capacity:   s.Capacity,
		Source:     s.Source,
		Status:     s.Status,
	}
}

func (s *SafetyStockAudit) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewSafetyStockAudit starts a safety stock audit in status planned.
func NewSafetyStockAudit(code string, title string) *SafetyStockAudit {
	return &SafetyStockAudit{
		Code:       code,
		Title:      title,
		Minimum:    0.0,
		WindowDays: 0,
		Reviewer:   "",
		ListPrice:  0.0,
		Capacity:   0,
		Source:     "",
		Status:     SafetyStockAuditStatusPlanned,
	}
}

// SafetyStockAuditRule is a rule a safety stock audit must pass. Check returns its problems, or none.
type SafetyStockAuditRule interface {
	Check(item *SafetyStockAudit) []string
}

type SafetyStockAuditMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockAuditRule = (*SafetyStockAuditMinimumRangeRule)(nil)

func (s *SafetyStockAuditMinimumRangeRule) Check(item *SafetyStockAudit) []string {
	value := item.Minimum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockAuditReviewerLengthRule struct {
	MaxLength int
}

var _ SafetyStockAuditRule = (*SafetyStockAuditReviewerLengthRule)(nil)

func (s *SafetyStockAuditReviewerLengthRule) Check(item *SafetyStockAudit) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockAuditRequiredTitleRule struct {
	Message string
}

var _ SafetyStockAuditRule = (*SafetyStockAuditRequiredTitleRule)(nil)

func (s *SafetyStockAuditRequiredTitleRule) Check(item *SafetyStockAudit) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockAuditRequiredSourceRule struct {
	Message string
}

var _ SafetyStockAuditRule = (*SafetyStockAuditRequiredSourceRule)(nil)

func (s *SafetyStockAuditRequiredSourceRule) Check(item *SafetyStockAudit) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockAuditRequiredCodeRule struct {
	Message string
}

var _ SafetyStockAuditRule = (*SafetyStockAuditRequiredCodeRule)(nil)

func (s *SafetyStockAuditRequiredCodeRule) Check(item *SafetyStockAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockAuditValidator runs every rule of a safety stock audit.
type SafetyStockAuditValidator struct {
	Rules []SafetyStockAuditRule
}

func (s *SafetyStockAuditValidator) Validate(item *SafetyStockAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockAuditValidator) RequireValid(item *SafetyStockAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockAuditValidator) ValidateAll(items []*SafetyStockAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockAuditValidator() *SafetyStockAuditValidator {
	return &SafetyStockAuditValidator{
		Rules: []SafetyStockAuditRule{
			&SafetyStockAuditMinimumRangeRule{Min: 4.0, Max: 4124.9},
			&SafetyStockAuditReviewerLengthRule{MaxLength: 3600},
			&SafetyStockAuditRequiredTitleRule{Message: "safety stock audit needs this field"},
			&SafetyStockAuditRequiredSourceRule{Message: "safety stock audit needs an entry"},
			&SafetyStockAuditRequiredCodeRule{Message: "safety stock audit needs an entry"},
		},
	}
}

// SafetyStockAuditStore keeps safety stock audits by code.
type SafetyStockAuditStore interface {
	Find(code string) (*SafetyStockAudit, bool)
	Save(item *SafetyStockAudit)
	Remove(code string) bool
	List() []*SafetyStockAudit
}

// MemorySafetyStockAuditStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockAuditStore struct {
	Items map[string]*SafetyStockAudit
	Order []string
}

var _ SafetyStockAuditStore = (*MemorySafetyStockAuditStore)(nil)

func (m *MemorySafetyStockAuditStore) Find(code string) (*SafetyStockAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockAuditStore) Save(item *SafetyStockAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockAuditStore) Remove(code string) bool {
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

func (m *MemorySafetyStockAuditStore) List() []*SafetyStockAudit {
	out := []*SafetyStockAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockAuditStore() SafetyStockAuditStore {
	return &MemorySafetyStockAuditStore{Items: map[string]*SafetyStockAudit{}, Order: []string{}}
}

// CachedSafetyStockAuditStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockAuditStore struct {
	Inner  SafetyStockAuditStore
	Cache  *cache.TTLCache[*SafetyStockAudit]
	Hits   int
	Misses int
}

var _ SafetyStockAuditStore = (*CachedSafetyStockAuditStore)(nil)

func (c *CachedSafetyStockAuditStore) Find(code string) (*SafetyStockAudit, bool) {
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

func (c *CachedSafetyStockAuditStore) Save(item *SafetyStockAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockAuditStore) List() []*SafetyStockAudit {
	return c.Inner.List()
}

func NewCachedSafetyStockAuditStore(inner SafetyStockAuditStore, ttl int, clockValue clock.Clock) SafetyStockAuditStore {
	return &CachedSafetyStockAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockAuditQuery selects safety stock audits. Empty fields match all.
type SafetyStockAuditQuery struct {
	Source       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *SafetyStockAuditQuery) Matches(item *SafetyStockAudit) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockAuditQuery) Apply(items []*SafetyStockAudit) []*SafetyStockAudit {
	matched := collections.Filter(items, func(candidate *SafetyStockAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockAudits(store SafetyStockAuditStore, query *SafetyStockAuditQuery) []*SafetyStockAudit {
	return query.Apply(store.List())
}

// SafetyStockAuditStep is one step of the safety stock audit calculation.
type SafetyStockAuditStep interface {
	Describe() string
	Adjust(item *SafetyStockAudit, value float64) float64
}

type PercentSafetyStockAuditAdjuster struct {
	Percent float64
}

var _ SafetyStockAuditStep = (*PercentSafetyStockAuditAdjuster)(nil)

func (p *PercentSafetyStockAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockAuditAdjuster) Adjust(item *SafetyStockAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingSafetyStockAuditAdjuster struct {
	Step float64
}

var _ SafetyStockAuditStep = (*RoundingSafetyStockAuditAdjuster)(nil)

func (r *RoundingSafetyStockAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockAuditAdjuster) Adjust(item *SafetyStockAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapSafetyStockAuditAdjuster struct {
	Cap float64
}

var _ SafetyStockAuditStep = (*CapSafetyStockAuditAdjuster)(nil)

func (c *CapSafetyStockAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockAuditAdjuster) Adjust(item *SafetyStockAudit, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumSafetyStockAuditAdjuster struct {
	Minimum float64
}

var _ SafetyStockAuditStep = (*MinimumSafetyStockAuditAdjuster)(nil)

func (m *MinimumSafetyStockAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockAuditAdjuster) Adjust(item *SafetyStockAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedSafetyStockAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockAuditStep = (*FlaggedSafetyStockAuditAdjuster)(nil)

func (f *FlaggedSafetyStockAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockAuditAdjuster) Adjust(item *SafetyStockAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SafetyStockAuditEngine runs the safety stock audit steps in order and keeps a trace of each.
type SafetyStockAuditEngine struct {
	Steps   []SafetyStockAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockAuditEngine) Run(item *SafetyStockAudit) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockAuditEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockAuditEngine) EvaluateAll(items []*SafetyStockAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSafetyStockAuditEngine(flagsValue *flags.Registry) *SafetyStockAuditEngine {
	return &SafetyStockAuditEngine{
		Steps: []SafetyStockAuditStep{
			&PercentSafetyStockAuditAdjuster{Percent: 15.4},
			&RoundingSafetyStockAuditAdjuster{Step: 0.1},
			&CapSafetyStockAuditAdjuster{Cap: 3868.0},
			&MinimumSafetyStockAuditAdjuster{Minimum: 27.2},
			&FlaggedSafetyStockAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-audit-primary",
				Percent: -6.4,
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 21872.1,
	}
}

// SafetyStockAuditView how screens and exports show a safety stock audit.
type SafetyStockAuditView struct {
	Code          string
	Title         string
	MinimumText   string
	WindowDays    string
	Reviewer      string
	ListPriceText string
	Capacity      string
	SourceText    string
	StatusLabel   string
}

func ToSafetyStockAuditView(item *SafetyStockAudit) *SafetyStockAuditView {
	return &SafetyStockAuditView{
		Code:          text.Truncate(item.Code, 40),
		Title:         item.Title,
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		WindowDays:    strconv.Itoa(item.WindowDays),
		Reviewer:      item.Reviewer,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Capacity:      strconv.Itoa(item.Capacity),
		SourceText:    item.Source,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockAuditViews(items []*SafetyStockAudit) []*SafetyStockAuditView {
	views := []*SafetyStockAuditView{}
	for _, item := range items {
		views = append(views, ToSafetyStockAuditView(item))
	}
	return views
}

func SumSafetyStockAuditView(view *SafetyStockAuditView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedMinimum + float64(parsedWindowDays) + parsedListPrice, nil
}

// SafetyStockAuditManager moves safety stock audits through their life cycle and keeps a journal of what it
// did.
type SafetyStockAuditManager struct {
	Store     SafetyStockAuditStore
	Validator *SafetyStockAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SafetyStockAuditEngine
}

func (s *SafetyStockAuditManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockAuditManager) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockAuditStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SafetyStockAuditManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockAuditStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SafetyStockAuditManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("safety stock audit %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SafetyStockAuditManager) Scan(cutoff int) int {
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

func NewSafetyStockAuditManager(store SafetyStockAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *SafetyStockAuditManager {
	return &SafetyStockAuditManager{
		Store:     store,
		Validator: DefaultSafetyStockAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSafetyStockAuditEngine(flagsValue),
	}
}

func MergeSafetyStockAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SafetyStockAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeSafetyStockAuditCode puts a safety stock audit code in its canonical SSA- form.
func NormalizeSafetyStockAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSA-") {
		return clean
	}
	return fmt.Sprintf("SSA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifySafetyStockAudit names the band a safety stock audit score falls in.
func ClassifySafetyStockAudit(score float64) string {
	if score < 54.7 {
		return "low"
	}
	if score < 75.2 {
		return "medium"
	}
	if score < 77.4 {
		return "high"
	}
	return "elevated"
}
