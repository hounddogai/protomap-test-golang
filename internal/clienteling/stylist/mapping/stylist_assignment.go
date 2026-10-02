package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistAssignmentStatus where a stylist assignment is in its life cycle.
type StylistAssignmentStatus string

const (
	StylistAssignmentStatusPlanned    StylistAssignmentStatus = "planned"
	StylistAssignmentStatusScheduled  StylistAssignmentStatus = "scheduled"
	StylistAssignmentStatusInProgress StylistAssignmentStatus = "in_progress"
	StylistAssignmentStatusCompleted  StylistAssignmentStatus = "completed"
	StylistAssignmentStatusCancelled  StylistAssignmentStatus = "cancelled"
)

// StylistAssignment is one stylist assignment, with what the planners need to act on it.
type StylistAssignment struct {
	Code        string
	Label       string
	Currency    string
	Checksum    string
	BatchSize   int
	Locale      string
	Description string
	Threshold   float64
	Budget      float64
	Status      StylistAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistAssignment) IsTerminal() bool {
	switch s.Status {
	case StylistAssignmentStatusCancelled:
		return true
	}
	return false
}

func (s *StylistAssignment) CanMoveTo(next StylistAssignmentStatus) bool {
	switch s.Status {
	case StylistAssignmentStatusPlanned:
		switch next {
		case StylistAssignmentStatusInProgress:
			return true
		}
		return false
	case StylistAssignmentStatusScheduled:
		return next == StylistAssignmentStatusInProgress || next == StylistAssignmentStatusCompleted
	case StylistAssignmentStatusInProgress:
		return next == StylistAssignmentStatusCancelled
	case StylistAssignmentStatusCompleted:
		switch next {
		case StylistAssignmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *StylistAssignment) MoveTo(next StylistAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "stylist assignment", s.Code)
}

func (s *StylistAssignment) AdjustedExposure() float64 {
	return math.Round(float64(s.BatchSize)*s.Budget*100) / 100
}

func (s *StylistAssignment) Copy() *StylistAssignment {
	return &StylistAssignment{
		Code:        s.Code,
		Label:       s.Label,
		Currency:    s.Currency,
		Checksum:    s.Checksum,
		BatchSize:   s.BatchSize,
		Locale:      s.Locale,
		Description: s.Description,
		Threshold:   s.Threshold,
		Budget:      s.Budget,
		Status:      s.Status,
	}
}

func (s *StylistAssignment) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewStylistAssignment starts a stylist assignment in status planned.
func NewStylistAssignment(code string, label string) *StylistAssignment {
	return &StylistAssignment{
		Code:        code,
		Label:       label,
		Currency:    "",
		Checksum:    "",
		BatchSize:   0,
		Locale:      "",
		Description: "",
		Threshold:   0.0,
		Budget:      0.0,
		Status:      StylistAssignmentStatusPlanned,
	}
}

// StylistAssignmentRule is a rule a stylist assignment must pass. Check returns its problems, or none.
type StylistAssignmentRule interface {
	Check(item *StylistAssignment) []string
}

type StylistAssignmentAllowedDescriptionRule struct {
	Allowed []string
}

var _ StylistAssignmentRule = (*StylistAssignmentAllowedDescriptionRule)(nil)

func (s *StylistAssignmentAllowedDescriptionRule) Check(item *StylistAssignment) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is duplicated", item.Description)}
	}
	return []string{}
}

type StylistAssignmentCurrencyLengthRule struct {
	MaxLength int
}

var _ StylistAssignmentRule = (*StylistAssignmentCurrencyLengthRule)(nil)

func (s *StylistAssignmentCurrencyLengthRule) Check(item *StylistAssignment) []string {
	size := len(item.Currency)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistAssignmentChecksumLengthRule struct {
	MaxLength int
}

var _ StylistAssignmentRule = (*StylistAssignmentChecksumLengthRule)(nil)

func (s *StylistAssignmentChecksumLengthRule) Check(item *StylistAssignment) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistAssignmentBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ StylistAssignmentRule = (*StylistAssignmentBudgetRangeRule)(nil)

func (s *StylistAssignmentBudgetRangeRule) Check(item *StylistAssignment) []string {
	value := item.Budget
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistAssignmentCodePrefixRule struct {
	Prefix string
}

var _ StylistAssignmentRule = (*StylistAssignmentCodePrefixRule)(nil)

func (s *StylistAssignmentCodePrefixRule) Check(item *StylistAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// StylistAssignmentValidator runs every rule of a stylist assignment.
type StylistAssignmentValidator struct {
	Rules []StylistAssignmentRule
}

func (s *StylistAssignmentValidator) Validate(item *StylistAssignment) []string {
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

func (s *StylistAssignmentValidator) RequireValid(item *StylistAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistAssignmentValidator) ValidateAll(items []*StylistAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistAssignmentValidator() *StylistAssignmentValidator {
	return &StylistAssignmentValidator{
		Rules: []StylistAssignmentRule{
			&StylistAssignmentAllowedDescriptionRule{Allowed: []string{"strict", "fallback"}},
			&StylistAssignmentCurrencyLengthRule{MaxLength: 16},
			&StylistAssignmentChecksumLengthRule{MaxLength: 80},
			&StylistAssignmentBudgetRangeRule{Min: 5.1, Max: 4985.5},
			&StylistAssignmentCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// StylistAssignmentStore keeps stylist assignments by code.
type StylistAssignmentStore interface {
	Find(code string) (*StylistAssignment, bool)
	Save(item *StylistAssignment)
	Remove(code string) bool
	List() []*StylistAssignment
}

// MemoryStylistAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryStylistAssignmentStore struct {
	Items map[string]*StylistAssignment
	Order []string
}

var _ StylistAssignmentStore = (*MemoryStylistAssignmentStore)(nil)

func (m *MemoryStylistAssignmentStore) Find(code string) (*StylistAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistAssignmentStore) Save(item *StylistAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistAssignmentStore) Remove(code string) bool {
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

func (m *MemoryStylistAssignmentStore) List() []*StylistAssignment {
	out := []*StylistAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistAssignmentStore() StylistAssignmentStore {
	return &MemoryStylistAssignmentStore{Items: map[string]*StylistAssignment{}, Order: []string{}}
}

// CachedStylistAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedStylistAssignmentStore struct {
	Inner  StylistAssignmentStore
	Cache  *cache.TTLCache[*StylistAssignment]
	Hits   int
	Misses int
}

var _ StylistAssignmentStore = (*CachedStylistAssignmentStore)(nil)

func (c *CachedStylistAssignmentStore) Find(code string) (*StylistAssignment, bool) {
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

func (c *CachedStylistAssignmentStore) Save(item *StylistAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistAssignmentStore) List() []*StylistAssignment {
	return c.Inner.List()
}

func NewCachedStylistAssignmentStore(inner StylistAssignmentStore, ttl int, clockValue clock.Clock) StylistAssignmentStore {
	return &CachedStylistAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistAssignmentQuery selects stylist assignments. Empty fields match all.
type StylistAssignmentQuery struct {
	Locale    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *StylistAssignmentQuery) Matches(item *StylistAssignment) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistAssignmentQuery) Apply(items []*StylistAssignment) []*StylistAssignment {
	matched := collections.Filter(items, func(candidate *StylistAssignment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistAssignments(store StylistAssignmentStore, query *StylistAssignmentQuery) []*StylistAssignment {
	return query.Apply(store.List())
}

// StylistAssignmentAdjuster is one step of the stylist assignment calculation.
type StylistAssignmentAdjuster interface {
	Describe() string
	Adjust(item *StylistAssignment, value float64) float64
}

type StylistAssignmentBudgetOffsetAdjuster struct {
	Weight float64
}

var _ StylistAssignmentAdjuster = (*StylistAssignmentBudgetOffsetAdjuster)(nil)

func (s *StylistAssignmentBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", s.Weight)
}

func (s *StylistAssignmentBudgetOffsetAdjuster) Adjust(item *StylistAssignment, value float64) float64 {
	return value + item.Budget*s.Weight
}

type CapStylistAssignmentAdjuster struct {
	Cap float64
}

var _ StylistAssignmentAdjuster = (*CapStylistAssignmentAdjuster)(nil)

func (c *CapStylistAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistAssignmentAdjuster) Adjust(item *StylistAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentStylistAssignmentAdjuster struct {
	Percent float64
}

var _ StylistAssignmentAdjuster = (*PercentStylistAssignmentAdjuster)(nil)

func (p *PercentStylistAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistAssignmentAdjuster) Adjust(item *StylistAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocaleStylistAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ StylistAssignmentAdjuster = (*LocaleStylistAssignmentAdjuster)(nil)

func (l *LocaleStylistAssignmentAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleStylistAssignmentAdjuster) Adjust(item *StylistAssignment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingStylistAssignmentAdjuster struct {
	Step float64
}

var _ StylistAssignmentAdjuster = (*RoundingStylistAssignmentAdjuster)(nil)

func (r *RoundingStylistAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistAssignmentAdjuster) Adjust(item *StylistAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// StylistAssignmentEngine runs the stylist assignment steps in order and keeps a trace of each.
type StylistAssignmentEngine struct {
	Steps   []StylistAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistAssignmentEngine) Price(item *StylistAssignment) float64 {
	current := item.AdjustedExposure()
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

func (s *StylistAssignmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistAssignmentEngine) EvaluateAll(items []*StylistAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStylistAssignmentEngine() *StylistAssignmentEngine {
	return &StylistAssignmentEngine{
		Steps: []StylistAssignmentAdjuster{
			&StylistAssignmentBudgetOffsetAdjuster{Weight: 1.62},
			&CapStylistAssignmentAdjuster{Cap: 24998.0},
			&PercentStylistAssignmentAdjuster{Percent: 9.5},
			&LocaleStylistAssignmentAdjuster{Factors: map[string]float64{"north": 1.04, "online": 1.14}},
			&RoundingStylistAssignmentAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 90424.8,
	}
}

// StylistAssignmentView how screens and exports show a stylist assignment.
type StylistAssignmentView struct {
	Code          string
	LabelText     string
	CurrencyText  string
	ChecksumText  string
	BatchSizeText string
	Locale        string
	Description   string
	ThresholdText string
	Budget        string
	StatusLabel   string
}

func ToStylistAssignmentView(item *StylistAssignment) *StylistAssignmentView {
	return &StylistAssignmentView{
		Code:          item.Code,
		LabelText:     item.Label,
		CurrencyText:  item.Currency,
		ChecksumText:  item.Checksum,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Locale:        item.Locale,
		Description:   text.Truncate(item.Description, 120),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToStylistAssignmentViews(items []*StylistAssignment) []*StylistAssignmentView {
	views := []*StylistAssignmentView{}
	for _, item := range items {
		views = append(views, ToStylistAssignmentView(item))
	}
	return views
}

func SumStylistAssignmentView(view *StylistAssignmentView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedBatchSize) + parsedThreshold + parsedBudget, nil
}

// StylistAssignmentReport totals of stylist assignments by locale.
type StylistAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistAssignmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildStylistAssignmentReport(title string, items []*StylistAssignment, clockValue clock.Clock) *StylistAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &StylistAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StylistAssignmentDesk moves stylist assignments through their life cycle and keeps a journal of what it
// did.
type StylistAssignmentDesk struct {
	Store     StylistAssignmentStore
	Validator *StylistAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistAssignmentEngine
}

func (s *StylistAssignmentDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistAssignmentDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist assignment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistAssignmentStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *StylistAssignmentDesk) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist assignment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistAssignmentStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *StylistAssignmentDesk) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist assignment %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistAssignmentDesk) Audit(cutoff int) int {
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

func NewStylistAssignmentDesk(store StylistAssignmentStore, clockValue clock.Clock) *StylistAssignmentDesk {
	return &StylistAssignmentDesk{
		Store:     store,
		Validator: DefaultStylistAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistAssignmentEngine(),
	}
}

// ClassifyStylistAssignment names the band a stylist assignment score falls in.
func ClassifyStylistAssignment(score float64) string {
	if score < 15.4 {
		return "medium"
	}
	if score < 51.9 {
		return "ok"
	}
	if score < 71.0 {
		return "watch"
	}
	if score < 90.9 {
		return "low"
	}
	return "elevated"
}

func MergeStylistAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// StylistAssignmentBudgetFit counts how many amounts fit in a budget of 92291.0, in order.
func StylistAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92291.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeStylistAssignmentCode puts a stylist assignment code in its canonical SA- form.
func NormalizeStylistAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SA-") {
		return clean
	}
	return fmt.Sprintf("SA-%v", strings.ReplaceAll(clean, " ", "-"))
}
