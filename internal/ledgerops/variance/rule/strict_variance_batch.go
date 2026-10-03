package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictVarianceBatchStatus where a strict variance batch is in its life cycle.
type StrictVarianceBatchStatus string

const (
	StrictVarianceBatchStatusCreated   StrictVarianceBatchStatus = "created"
	StrictVarianceBatchStatusValidated StrictVarianceBatchStatus = "validated"
	StrictVarianceBatchStatusPublished StrictVarianceBatchStatus = "published"
	StrictVarianceBatchStatusRetired   StrictVarianceBatchStatus = "retired"
)

// StrictVarianceBatch is a strict variance batch as the variance team keeps it.
type StrictVarianceBatch struct {
	Code            string
	Title           string
	UpdatedAt       int
	Segment         string
	DurationMinutes int
	Country         string
	GraceDays       int
	LeadTimeDays    int
	Status          StrictVarianceBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictVarianceBatch) IsTerminal() bool {
	switch s.Status {
	case StrictVarianceBatchStatusRetired:
		return true
	}
	return false
}

func (s *StrictVarianceBatch) CanMoveTo(next StrictVarianceBatchStatus) bool {
	switch s.Status {
	case StrictVarianceBatchStatusCreated:
		return next == StrictVarianceBatchStatusValidated || next == StrictVarianceBatchStatusPublished
	case StrictVarianceBatchStatusValidated:
		return next == StrictVarianceBatchStatusRetired
	case StrictVarianceBatchStatusPublished:
		return next == StrictVarianceBatchStatusRetired
	}
	return false
}

func (s *StrictVarianceBatch) MoveTo(next StrictVarianceBatchStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict variance batch %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *StrictVarianceBatch) Label() string {
	return fmt.Sprintf("%v %v", "strict variance batch", s.Code)
}

func (s *StrictVarianceBatch) NetTotal() float64 {
	return math.Round(float64(s.LeadTimeDays)*float64(s.DurationMinutes)*100) / 100
}

func (s *StrictVarianceBatch) Copy() *StrictVarianceBatch {
	return &StrictVarianceBatch{
		Code:            s.Code,
		Title:           s.Title,
		UpdatedAt:       s.UpdatedAt,
		Segment:         s.Segment,
		DurationMinutes: s.DurationMinutes,
		Country:         s.Country,
		GraceDays:       s.GraceDays,
		LeadTimeDays:    s.LeadTimeDays,
		Status:          s.Status,
	}
}

func (s *StrictVarianceBatch) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewStrictVarianceBatch starts a strict variance batch in status created.
func NewStrictVarianceBatch(code string, title string) *StrictVarianceBatch {
	return &StrictVarianceBatch{
		Code:            code,
		Title:           title,
		UpdatedAt:       0,
		Segment:         "",
		DurationMinutes: 0,
		Country:         "",
		GraceDays:       0,
		LeadTimeDays:    0,
		Status:          StrictVarianceBatchStatusCreated,
	}
}

// StrictVarianceBatchRule is a rule a strict variance batch must pass. Check returns its problems, or none.
type StrictVarianceBatchRule interface {
	Check(item *StrictVarianceBatch) []string
}

type StrictVarianceBatchSegmentLengthRule struct {
	MaxLength int
}

var _ StrictVarianceBatchRule = (*StrictVarianceBatchSegmentLengthRule)(nil)

func (s *StrictVarianceBatchSegmentLengthRule) Check(item *StrictVarianceBatch) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictVarianceBatchDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ StrictVarianceBatchRule = (*StrictVarianceBatchDurationMinutesRangeRule)(nil)

func (s *StrictVarianceBatchDurationMinutesRangeRule) Check(item *StrictVarianceBatch) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

type StrictVarianceBatchCodePrefixRule struct {
	Prefix string
}

var _ StrictVarianceBatchRule = (*StrictVarianceBatchCodePrefixRule)(nil)

func (s *StrictVarianceBatchCodePrefixRule) Check(item *StrictVarianceBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictVarianceBatchAllowedTitleRule struct {
	Allowed []string
}

var _ StrictVarianceBatchRule = (*StrictVarianceBatchAllowedTitleRule)(nil)

func (s *StrictVarianceBatchAllowedTitleRule) Check(item *StrictVarianceBatch) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

type StrictVarianceBatchRequiredCodeRule struct {
	Message string
}

var _ StrictVarianceBatchRule = (*StrictVarianceBatchRequiredCodeRule)(nil)

func (s *StrictVarianceBatchRequiredCodeRule) Check(item *StrictVarianceBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictVarianceBatchCodeLengthRule struct {
	MaxLength int
}

var _ StrictVarianceBatchRule = (*StrictVarianceBatchCodeLengthRule)(nil)

func (s *StrictVarianceBatchCodeLengthRule) Check(item *StrictVarianceBatch) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictVarianceBatchValidator runs every rule of a strict variance batch.
type StrictVarianceBatchValidator struct {
	Rules []StrictVarianceBatchRule
}

func (s *StrictVarianceBatchValidator) Validate(item *StrictVarianceBatch) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (s *StrictVarianceBatchValidator) RequireValid(item *StrictVarianceBatch) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictVarianceBatchValidator) ValidateAll(items []*StrictVarianceBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictVarianceBatchValidator() *StrictVarianceBatchValidator {
	return &StrictVarianceBatchValidator{
		Rules: []StrictVarianceBatchRule{
			&StrictVarianceBatchSegmentLengthRule{MaxLength: 255},
			&StrictVarianceBatchDurationMinutesRangeRule{Min: 64, Max: 120},
			&StrictVarianceBatchCodePrefixRule{Prefix: "REF"},
			&StrictVarianceBatchAllowedTitleRule{Allowed: []string{}},
			&StrictVarianceBatchRequiredCodeRule{Message: "strict variance batch needs this field"},
			&StrictVarianceBatchCodeLengthRule{MaxLength: 3600},
		},
	}
}

// StrictVarianceBatchStore keeps strict variance batches by code.
type StrictVarianceBatchStore interface {
	Find(code string) (*StrictVarianceBatch, bool)
	Save(item *StrictVarianceBatch)
	Remove(code string) bool
	List() []*StrictVarianceBatch
}

// MemoryStrictVarianceBatchStore keeps records in memory, in the order they were first saved.
type MemoryStrictVarianceBatchStore struct {
	Items map[string]*StrictVarianceBatch
	Order []string
}

var _ StrictVarianceBatchStore = (*MemoryStrictVarianceBatchStore)(nil)

func (m *MemoryStrictVarianceBatchStore) Find(code string) (*StrictVarianceBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictVarianceBatchStore) Save(item *StrictVarianceBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictVarianceBatchStore) Remove(code string) bool {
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

func (m *MemoryStrictVarianceBatchStore) List() []*StrictVarianceBatch {
	out := []*StrictVarianceBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictVarianceBatchStore() StrictVarianceBatchStore {
	return &MemoryStrictVarianceBatchStore{Items: map[string]*StrictVarianceBatch{}, Order: []string{}}
}

// CachedStrictVarianceBatchStore serves reads from a short-lived cache in front of another store.
type CachedStrictVarianceBatchStore struct {
	Inner  StrictVarianceBatchStore
	Cache  *cache.TTLCache[*StrictVarianceBatch]
	Hits   int
	Misses int
}

var _ StrictVarianceBatchStore = (*CachedStrictVarianceBatchStore)(nil)

func (c *CachedStrictVarianceBatchStore) Find(code string) (*StrictVarianceBatch, bool) {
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

func (c *CachedStrictVarianceBatchStore) Save(item *StrictVarianceBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictVarianceBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictVarianceBatchStore) List() []*StrictVarianceBatch {
	return c.Inner.List()
}

func NewCachedStrictVarianceBatchStore(inner StrictVarianceBatchStore, ttl int, clockValue clock.Clock) StrictVarianceBatchStore {
	return &CachedStrictVarianceBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictVarianceBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictVarianceBatchQuery selects strict variance batches. Empty fields match all.
type StrictVarianceBatchQuery struct {
	Segment      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (s *StrictVarianceBatchQuery) Matches(item *StrictVarianceBatch) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.GraceDays < s.MinGraceDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictVarianceBatchQuery) Apply(items []*StrictVarianceBatch) []*StrictVarianceBatch {
	matched := collections.Filter(items, func(candidate *StrictVarianceBatch) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictVarianceBatches(store StrictVarianceBatchStore, query *StrictVarianceBatchQuery) []*StrictVarianceBatch {
	return query.Apply(store.List())
}

// StrictVarianceBatchView how screens and exports show a strict variance batch.
type StrictVarianceBatchView struct {
	CodeText        string
	Title           string
	UpdatedAt       string
	SegmentText     string
	DurationMinutes string
	CountryText     string
	GraceDays       string
	LeadTimeDays    string
	StatusLabel     string
}

func ToStrictVarianceBatchView(item *StrictVarianceBatch) *StrictVarianceBatchView {
	return &StrictVarianceBatchView{
		CodeText:        item.Code,
		Title:           item.Title,
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		SegmentText:     item.Segment,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		CountryText:     item.Country,
		GraceDays:       strconv.Itoa(item.GraceDays),
		LeadTimeDays:    strconv.Itoa(item.LeadTimeDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToStrictVarianceBatchViews(items []*StrictVarianceBatch) []*StrictVarianceBatchView {
	views := []*StrictVarianceBatchView{}
	for _, item := range items {
		views = append(views, ToStrictVarianceBatchView(item))
	}
	return views
}

func SumStrictVarianceBatchView(view *StrictVarianceBatchView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedDurationMinutes) + float64(parsedGraceDays), nil
}

// StrictVarianceBatchReport totals of strict variance batches by segment.
type StrictVarianceBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictVarianceBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictVarianceBatchReport) Render() string {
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

func BuildStrictVarianceBatchReport(title string, items []*StrictVarianceBatch, clockValue clock.Clock) *StrictVarianceBatchReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &StrictVarianceBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictVarianceBatchDesk moves strict variance batches through their life cycle and keeps a journal of what
// it did.
type StrictVarianceBatchDesk struct {
	Store     StrictVarianceBatchStore
	Validator *StrictVarianceBatchValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StrictVarianceBatchDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictVarianceBatchDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict variance batch %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictVarianceBatchStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *StrictVarianceBatchDesk) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict variance batch %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictVarianceBatchStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *StrictVarianceBatchDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewStrictVarianceBatchDesk(store StrictVarianceBatchStore, clockValue clock.Clock) *StrictVarianceBatchDesk {
	return &StrictVarianceBatchDesk{
		Store:     store,
		Validator: DefaultStrictVarianceBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeStrictVarianceBatchCode puts a strict variance batch code in its canonical SVB- form.
func NormalizeStrictVarianceBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SVB-") {
		return clean
	}
	return fmt.Sprintf("SVB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StrictVarianceBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func StrictVarianceBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// StrictVarianceBatchBudgetFit counts how many amounts fit in a budget of 43057.0, in order.
func StrictVarianceBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43057.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
