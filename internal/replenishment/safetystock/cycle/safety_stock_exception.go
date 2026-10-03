package cycle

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

// SafetyStockExceptionStatus where a safety stock exception is in its life cycle.
type SafetyStockExceptionStatus string

const (
	SafetyStockExceptionStatusPlanned    SafetyStockExceptionStatus = "planned"
	SafetyStockExceptionStatusScheduled  SafetyStockExceptionStatus = "scheduled"
	SafetyStockExceptionStatusInProgress SafetyStockExceptionStatus = "in_progress"
	SafetyStockExceptionStatusCompleted  SafetyStockExceptionStatus = "completed"
	SafetyStockExceptionStatusCancelled  SafetyStockExceptionStatus = "cancelled"
)

// SafetyStockException is a safety stock exception as the safety stock team keeps it.
type SafetyStockException struct {
	Code         string
	Title        string
	FloorValue   float64
	PromoCode    string
	BasketSize   int
	EndsAt       int
	Summary      string
	DiscountRate float64
	LeadTimeDays int
	Status       SafetyStockExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockException) IsTerminal() bool {
	switch s.Status {
	case SafetyStockExceptionStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockException) CanMoveTo(next SafetyStockExceptionStatus) bool {
	switch s.Status {
	case SafetyStockExceptionStatusPlanned:
		switch next {
		case SafetyStockExceptionStatusInProgress:
			return true
		}
		return false
	case SafetyStockExceptionStatusScheduled:
		return next == SafetyStockExceptionStatusInProgress
	case SafetyStockExceptionStatusInProgress:
		switch next {
		case SafetyStockExceptionStatusCancelled:
			return true
		}
		return false
	case SafetyStockExceptionStatusCompleted:
		return next == SafetyStockExceptionStatusCancelled
	}
	return false
}

func (s *SafetyStockException) MoveTo(next SafetyStockExceptionStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock exception %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockException) Label() string {
	return fmt.Sprintf("%v %v", "safety stock exception", s.Code)
}

func (s *SafetyStockException) NetExposure() float64 {
	return math.Round((float64(s.EndsAt)-s.DiscountRate)*100) / 100
}

func (s *SafetyStockException) Copy() *SafetyStockException {
	return &SafetyStockException{
		Code:         s.Code,
		Title:        s.Title,
		FloorValue:   s.FloorValue,
		PromoCode:    s.PromoCode,
		BasketSize:   s.BasketSize,
		EndsAt:       s.EndsAt,
		Summary:      s.Summary,
		DiscountRate: s.DiscountRate,
		LeadTimeDays: s.LeadTimeDays,
		Status:       s.Status,
	}
}

func (s *SafetyStockException) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSafetyStockException starts a safety stock exception in status planned.
func NewSafetyStockException(code string, title string) *SafetyStockException {
	return &SafetyStockException{
		Code:         code,
		Title:        title,
		FloorValue:   0.0,
		PromoCode:    "",
		BasketSize:   0,
		EndsAt:       0,
		Summary:      "",
		DiscountRate: 0.0,
		LeadTimeDays: 0,
		Status:       SafetyStockExceptionStatusPlanned,
	}
}

// SafetyStockExceptionRule is a rule a safety stock exception must pass. Check returns its problems, or none.
type SafetyStockExceptionRule interface {
	Check(item *SafetyStockException) []string
}

type SafetyStockExceptionCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockExceptionRule = (*SafetyStockExceptionCodeLengthRule)(nil)

func (s *SafetyStockExceptionCodeLengthRule) Check(item *SafetyStockException) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockExceptionFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockExceptionRule = (*SafetyStockExceptionFloorValueRangeRule)(nil)

func (s *SafetyStockExceptionFloorValueRangeRule) Check(item *SafetyStockException) []string {
	value := item.FloorValue
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockExceptionCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockExceptionRule = (*SafetyStockExceptionCodePrefixRule)(nil)

func (s *SafetyStockExceptionCodePrefixRule) Check(item *SafetyStockException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SafetyStockExceptionBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockExceptionRule = (*SafetyStockExceptionBasketSizeRangeRule)(nil)

func (s *SafetyStockExceptionBasketSizeRangeRule) Check(item *SafetyStockException) []string {
	value := item.BasketSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SafetyStockExceptionValidator runs every rule of a safety stock exception.
type SafetyStockExceptionValidator struct {
	Rules []SafetyStockExceptionRule
}

func (s *SafetyStockExceptionValidator) Validate(item *SafetyStockException) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockExceptionValidator) RequireValid(item *SafetyStockException) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockExceptionValidator) ValidateAll(items []*SafetyStockException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockExceptionValidator() *SafetyStockExceptionValidator {
	return &SafetyStockExceptionValidator{
		Rules: []SafetyStockExceptionRule{
			&SafetyStockExceptionCodeLengthRule{MaxLength: 120},
			&SafetyStockExceptionFloorValueRangeRule{Min: 5.6, Max: 4633.1},
			&SafetyStockExceptionCodePrefixRule{Prefix: "OPS"},
			&SafetyStockExceptionBasketSizeRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// SafetyStockExceptionStore keeps safety stock exceptions by code.
type SafetyStockExceptionStore interface {
	Find(code string) (*SafetyStockException, bool)
	Save(item *SafetyStockException)
	Remove(code string) bool
	List() []*SafetyStockException
}

// MemorySafetyStockExceptionStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockExceptionStore struct {
	Items map[string]*SafetyStockException
	Order []string
}

var _ SafetyStockExceptionStore = (*MemorySafetyStockExceptionStore)(nil)

func (m *MemorySafetyStockExceptionStore) Find(code string) (*SafetyStockException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockExceptionStore) Save(item *SafetyStockException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockExceptionStore) Remove(code string) bool {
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

func (m *MemorySafetyStockExceptionStore) List() []*SafetyStockException {
	out := []*SafetyStockException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockExceptionStore() SafetyStockExceptionStore {
	return &MemorySafetyStockExceptionStore{Items: map[string]*SafetyStockException{}, Order: []string{}}
}

// CachedSafetyStockExceptionStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockExceptionStore struct {
	Inner  SafetyStockExceptionStore
	Cache  *cache.TTLCache[*SafetyStockException]
	Hits   int
	Misses int
}

var _ SafetyStockExceptionStore = (*CachedSafetyStockExceptionStore)(nil)

func (c *CachedSafetyStockExceptionStore) Find(code string) (*SafetyStockException, bool) {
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

func (c *CachedSafetyStockExceptionStore) Save(item *SafetyStockException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockExceptionStore) List() []*SafetyStockException {
	return c.Inner.List()
}

func NewCachedSafetyStockExceptionStore(inner SafetyStockExceptionStore, ttl int, clockValue clock.Clock) SafetyStockExceptionStore {
	return &CachedSafetyStockExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockExceptionQuery selects safety stock exceptions. Empty fields match all.
type SafetyStockExceptionQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (s *SafetyStockExceptionQuery) Matches(item *SafetyStockException) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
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

func (s *SafetyStockExceptionQuery) Apply(items []*SafetyStockException) []*SafetyStockException {
	matched := collections.Filter(items, func(candidate *SafetyStockException) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockExceptions(store SafetyStockExceptionStore, query *SafetyStockExceptionQuery) []*SafetyStockException {
	return query.Apply(store.List())
}

// SafetyStockExceptionAdjuster is one step of the safety stock exception calculation.
type SafetyStockExceptionAdjuster interface {
	Describe() string
	Adjust(item *SafetyStockException, value float64) float64
}

type PercentSafetyStockExceptionAdjuster struct {
	Percent float64
}

var _ SafetyStockExceptionAdjuster = (*PercentSafetyStockExceptionAdjuster)(nil)

func (p *PercentSafetyStockExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockExceptionAdjuster) Adjust(item *SafetyStockException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedSafetyStockExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockExceptionAdjuster = (*FlaggedSafetyStockExceptionAdjuster)(nil)

func (f *FlaggedSafetyStockExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockExceptionAdjuster) Adjust(item *SafetyStockException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SafetyStockExceptionFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockExceptionAdjuster = (*SafetyStockExceptionFloorValueOffsetAdjuster)(nil)

func (s *SafetyStockExceptionFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", s.Weight)
}

func (s *SafetyStockExceptionFloorValueOffsetAdjuster) Adjust(item *SafetyStockException, value float64) float64 {
	return value + item.FloorValue*s.Weight
}

type CapSafetyStockExceptionAdjuster struct {
	Cap float64
}

var _ SafetyStockExceptionAdjuster = (*CapSafetyStockExceptionAdjuster)(nil)

func (c *CapSafetyStockExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockExceptionAdjuster) Adjust(item *SafetyStockException, value float64) float64 {
	return min(value, c.Cap)
}

// SafetyStockExceptionEngine runs the safety stock exception steps in order and keeps a trace of each.
type SafetyStockExceptionEngine struct {
	Steps   []SafetyStockExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockExceptionEngine) Price(item *SafetyStockException) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockExceptionEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockExceptionEngine) EvaluateAll(items []*SafetyStockException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSafetyStockExceptionEngine(flagsValue *flags.Registry) *SafetyStockExceptionEngine {
	return &SafetyStockExceptionEngine{
		Steps: []SafetyStockExceptionAdjuster{
			&PercentSafetyStockExceptionAdjuster{Percent: 15.1},
			&FlaggedSafetyStockExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-exception-strict",
				Percent: -4.7,
			},
			&SafetyStockExceptionFloorValueOffsetAdjuster{Weight: 1.17},
			&CapSafetyStockExceptionAdjuster{Cap: 24959.0},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 47063.9,
	}
}

// SafetyStockExceptionView how screens and exports show a safety stock exception.
type SafetyStockExceptionView struct {
	Code             string
	TitleText        string
	FloorValue       string
	PromoCode        string
	BasketSize       string
	EndsAtText       string
	Summary          string
	DiscountRate     string
	LeadTimeDaysText string
	StatusLabel      string
}

func ToSafetyStockExceptionView(item *SafetyStockException) *SafetyStockExceptionView {
	return &SafetyStockExceptionView{
		Code:             item.Code,
		TitleText:        item.Title,
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		PromoCode:        item.PromoCode,
		BasketSize:       strconv.Itoa(item.BasketSize),
		EndsAtText:       strconv.Itoa(item.EndsAt),
		Summary:          item.Summary,
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockExceptionViews(items []*SafetyStockException) []*SafetyStockExceptionView {
	views := []*SafetyStockExceptionView{}
	for _, item := range items {
		views = append(views, ToSafetyStockExceptionView(item))
	}
	return views
}

func SumSafetyStockExceptionView(view *SafetyStockExceptionView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedFloorValue + float64(parsedBasketSize) + float64(parsedEndsAt), nil
}

// SafetyStockExceptionReport totals of safety stock exceptions by title.
type SafetyStockExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockExceptionReport) Render() string {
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

func BuildSafetyStockExceptionReport(title string, items []*SafetyStockException, clockValue clock.Clock) *SafetyStockExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &SafetyStockExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockExceptionManager moves safety stock exceptions through their life cycle and keeps a journal of
// what it did.
type SafetyStockExceptionManager struct {
	Store     SafetyStockExceptionStore
	Validator *SafetyStockExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SafetyStockExceptionEngine
}

func (s *SafetyStockExceptionManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockExceptionManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock exception %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockExceptionStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SafetyStockExceptionManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock exception %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockExceptionStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SafetyStockExceptionManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("safety stock exception %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SafetyStockExceptionManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewSafetyStockExceptionManager(store SafetyStockExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *SafetyStockExceptionManager {
	return &SafetyStockExceptionManager{
		Store:     store,
		Validator: DefaultSafetyStockExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSafetyStockExceptionEngine(flagsValue),
	}
}

// ClassifySafetyStockException names the band a safety stock exception score falls in.
func ClassifySafetyStockException(score float64) string {
	if score < 73.0 {
		return "low"
	}
	if score < 77.4 {
		return "high"
	}
	if score < 78.1 {
		return "critical"
	}
	if score < 97.8 {
		return "medium"
	}
	return "elevated"
}

func SafetyStockExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func SafetyStockExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
