package template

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

// StrictUpliftRuleStatus where a strict uplift rule is in its life cycle.
type StrictUpliftRuleStatus string

const (
	StrictUpliftRuleStatusRequested StrictUpliftRuleStatus = "requested"
	StrictUpliftRuleStatusGranted   StrictUpliftRuleStatus = "granted"
	StrictUpliftRuleStatusRevoked   StrictUpliftRuleStatus = "revoked"
	StrictUpliftRuleStatusExpired   StrictUpliftRuleStatus = "expired"
)

// StrictUpliftRule is the record of a strict uplift rule and its current status.
type StrictUpliftRule struct {
	Code      string
	Name      string
	Locale    string
	ShelfCode string
	Limit     int
	Notes     string
	PackSize  int
	Region    string
	TaxCode   string
	Ceiling   float64
	Status    StrictUpliftRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictUpliftRule) IsTerminal() bool {
	switch s.Status {
	case StrictUpliftRuleStatusExpired:
		return true
	}
	return false
}

func (s *StrictUpliftRule) CanMoveTo(next StrictUpliftRuleStatus) bool {
	switch s.Status {
	case StrictUpliftRuleStatusRequested:
		return next == StrictUpliftRuleStatusGranted
	case StrictUpliftRuleStatusGranted:
		switch next {
		case StrictUpliftRuleStatusExpired:
			return true
		}
		return false
	case StrictUpliftRuleStatusRevoked:
		return next == StrictUpliftRuleStatusExpired
	}
	return false
}

func (s *StrictUpliftRule) MoveTo(next StrictUpliftRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict uplift rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictUpliftRule) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *StrictUpliftRule) WeightedValue() float64 {
	return math.Round((s.Ceiling+float64(s.Limit))*100) / 100
}

func (s *StrictUpliftRule) Copy() *StrictUpliftRule {
	return &StrictUpliftRule{
		Code:      s.Code,
		Name:      s.Name,
		Locale:    s.Locale,
		ShelfCode: s.ShelfCode,
		Limit:     s.Limit,
		Notes:     s.Notes,
		PackSize:  s.PackSize,
		Region:    s.Region,
		TaxCode:   s.TaxCode,
		Ceiling:   s.Ceiling,
		Status:    s.Status,
	}
}

func (s *StrictUpliftRule) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewStrictUpliftRule starts a strict uplift rule in status requested.
func NewStrictUpliftRule(code string, name string) *StrictUpliftRule {
	return &StrictUpliftRule{
		Code:      code,
		Name:      name,
		Locale:    "",
		ShelfCode: "",
		Limit:     0,
		Notes:     "",
		PackSize:  0,
		Region:    "",
		TaxCode:   "",
		Ceiling:   0.0,
		Status:    StrictUpliftRuleStatusRequested,
	}
}

// StrictUpliftRuleRule is a rule a strict uplift rule must pass. Check returns its problems, or none.
type StrictUpliftRuleRule interface {
	Check(item *StrictUpliftRule) []string
}

type StrictUpliftRuleCodePrefixRule struct {
	Prefix string
}

var _ StrictUpliftRuleRule = (*StrictUpliftRuleCodePrefixRule)(nil)

func (s *StrictUpliftRuleCodePrefixRule) Check(item *StrictUpliftRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictUpliftRuleRequiredNameRule struct {
	Message string
}

var _ StrictUpliftRuleRule = (*StrictUpliftRuleRequiredNameRule)(nil)

func (s *StrictUpliftRuleRequiredNameRule) Check(item *StrictUpliftRule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictUpliftRuleRequiredShelfCodeRule struct {
	Message string
}

var _ StrictUpliftRuleRule = (*StrictUpliftRuleRequiredShelfCodeRule)(nil)

func (s *StrictUpliftRuleRequiredShelfCodeRule) Check(item *StrictUpliftRule) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictUpliftRuleCodeLengthRule struct {
	MaxLength int
}

var _ StrictUpliftRuleRule = (*StrictUpliftRuleCodeLengthRule)(nil)

func (s *StrictUpliftRuleCodeLengthRule) Check(item *StrictUpliftRule) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictUpliftRulePackSizeRangeRule struct {
	Min int
	Max int
}

var _ StrictUpliftRuleRule = (*StrictUpliftRulePackSizeRangeRule)(nil)

func (s *StrictUpliftRulePackSizeRangeRule) Check(item *StrictUpliftRule) []string {
	value := item.PackSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictUpliftRuleAllowedRegionRule struct {
	Allowed []string
}

var _ StrictUpliftRuleRule = (*StrictUpliftRuleAllowedRegionRule)(nil)

func (s *StrictUpliftRuleAllowedRegionRule) Check(item *StrictUpliftRule) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is unknown", item.Region)}
	}
	return []string{}
}

// StrictUpliftRuleValidator runs every rule of a strict uplift rule.
type StrictUpliftRuleValidator struct {
	Rules []StrictUpliftRuleRule
}

func (s *StrictUpliftRuleValidator) Validate(item *StrictUpliftRule) []string {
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

func (s *StrictUpliftRuleValidator) RequireValid(item *StrictUpliftRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictUpliftRuleValidator) ValidateAll(items []*StrictUpliftRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictUpliftRuleValidator() *StrictUpliftRuleValidator {
	return &StrictUpliftRuleValidator{
		Rules: []StrictUpliftRuleRule{
			&StrictUpliftRuleCodePrefixRule{Prefix: "X"},
			&StrictUpliftRuleRequiredNameRule{Message: "strict uplift rule needs this field"},
			&StrictUpliftRuleRequiredShelfCodeRule{Message: "strict uplift rule needs a value"},
			&StrictUpliftRuleCodeLengthRule{MaxLength: 32},
			&StrictUpliftRulePackSizeRangeRule{Min: 64, Max: 120},
			&StrictUpliftRuleAllowedRegionRule{Allowed: []string{"lenient", "global"}},
		},
	}
}

// StrictUpliftRuleStore keeps strict uplift rules by code.
type StrictUpliftRuleStore interface {
	Find(code string) (*StrictUpliftRule, bool)
	Save(item *StrictUpliftRule)
	Remove(code string) bool
	List() []*StrictUpliftRule
}

// MemoryStrictUpliftRuleStore keeps records in memory, in the order they were first saved.
type MemoryStrictUpliftRuleStore struct {
	Items map[string]*StrictUpliftRule
	Order []string
}

var _ StrictUpliftRuleStore = (*MemoryStrictUpliftRuleStore)(nil)

func (m *MemoryStrictUpliftRuleStore) Find(code string) (*StrictUpliftRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictUpliftRuleStore) Save(item *StrictUpliftRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictUpliftRuleStore) Remove(code string) bool {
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

func (m *MemoryStrictUpliftRuleStore) List() []*StrictUpliftRule {
	out := []*StrictUpliftRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictUpliftRuleStore() StrictUpliftRuleStore {
	return &MemoryStrictUpliftRuleStore{Items: map[string]*StrictUpliftRule{}, Order: []string{}}
}

// CachedStrictUpliftRuleStore serves reads from a short-lived cache in front of another store.
type CachedStrictUpliftRuleStore struct {
	Inner  StrictUpliftRuleStore
	Cache  *cache.TTLCache[*StrictUpliftRule]
	Hits   int
	Misses int
}

var _ StrictUpliftRuleStore = (*CachedStrictUpliftRuleStore)(nil)

func (c *CachedStrictUpliftRuleStore) Find(code string) (*StrictUpliftRule, bool) {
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

func (c *CachedStrictUpliftRuleStore) Save(item *StrictUpliftRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictUpliftRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictUpliftRuleStore) List() []*StrictUpliftRule {
	return c.Inner.List()
}

func NewCachedStrictUpliftRuleStore(inner StrictUpliftRuleStore, ttl int, clockValue clock.Clock) StrictUpliftRuleStore {
	return &CachedStrictUpliftRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictUpliftRule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictUpliftRuleQuery selects strict uplift rules. Empty fields match all.
type StrictUpliftRuleQuery struct {
	Locale      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *StrictUpliftRuleQuery) Matches(item *StrictUpliftRule) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictUpliftRuleQuery) Apply(items []*StrictUpliftRule) []*StrictUpliftRule {
	matched := collections.Filter(items, func(candidate *StrictUpliftRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictUpliftRules(store StrictUpliftRuleStore, query *StrictUpliftRuleQuery) []*StrictUpliftRule {
	return query.Apply(store.List())
}

// StrictUpliftRuleFactor is one step of the strict uplift rule calculation.
type StrictUpliftRuleFactor interface {
	Describe() string
	Adjust(item *StrictUpliftRule, value float64) float64
}

type MinimumStrictUpliftRuleAdjuster struct {
	Minimum float64
}

var _ StrictUpliftRuleFactor = (*MinimumStrictUpliftRuleAdjuster)(nil)

func (m *MinimumStrictUpliftRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictUpliftRuleAdjuster) Adjust(item *StrictUpliftRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LocaleStrictUpliftRuleAdjuster struct {
	Factors map[string]float64
}

var _ StrictUpliftRuleFactor = (*LocaleStrictUpliftRuleAdjuster)(nil)

func (l *LocaleStrictUpliftRuleAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleStrictUpliftRuleAdjuster) Adjust(item *StrictUpliftRule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapStrictUpliftRuleAdjuster struct {
	Cap float64
}

var _ StrictUpliftRuleFactor = (*CapStrictUpliftRuleAdjuster)(nil)

func (c *CapStrictUpliftRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictUpliftRuleAdjuster) Adjust(item *StrictUpliftRule, value float64) float64 {
	return min(value, c.Cap)
}

// StrictUpliftRuleEngine runs the strict uplift rule steps in order and keeps a trace of each.
type StrictUpliftRuleEngine struct {
	Steps   []StrictUpliftRuleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictUpliftRuleEngine) Evaluate(item *StrictUpliftRule) float64 {
	current := item.WeightedValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictUpliftRuleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictUpliftRuleEngine) EvaluateAll(items []*StrictUpliftRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictUpliftRuleEngine() *StrictUpliftRuleEngine {
	return &StrictUpliftRuleEngine{
		Steps: []StrictUpliftRuleFactor{
			&MinimumStrictUpliftRuleAdjuster{Minimum: 48.6},
			&LocaleStrictUpliftRuleAdjuster{Factors: map[string]float64{"north": 1.09, "east": 1.32}},
			&CapStrictUpliftRuleAdjuster{Cap: 38714.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 74550.1,
	}
}

// StrictUpliftRuleReport totals of strict uplift rules by locale.
type StrictUpliftRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictUpliftRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictUpliftRuleReport) Render() string {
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

func BuildStrictUpliftRuleReport(title string, items []*StrictUpliftRule, clockValue clock.Clock) *StrictUpliftRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &StrictUpliftRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StrictUpliftRuleService moves strict uplift rules through their life cycle and keeps a journal of what it
// did.
type StrictUpliftRuleService struct {
	Store     StrictUpliftRuleStore
	Validator *StrictUpliftRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictUpliftRuleEngine
}

func (s *StrictUpliftRuleService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictUpliftRuleService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict uplift rule %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictUpliftRuleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *StrictUpliftRuleService) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict uplift rule %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictUpliftRuleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *StrictUpliftRuleService) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict uplift rule %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictUpliftRuleService) Audit(cutoff int) int {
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

func NewStrictUpliftRuleService(store StrictUpliftRuleStore, clockValue clock.Clock) *StrictUpliftRuleService {
	return &StrictUpliftRuleService{
		Store:     store,
		Validator: DefaultStrictUpliftRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictUpliftRuleEngine(),
	}
}

func StrictUpliftRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyStrictUpliftRule names the band a strict uplift rule score falls in.
func ClassifyStrictUpliftRule(score float64) string {
	if score < 26.7 {
		return "low"
	}
	if score < 27.3 {
		return "medium"
	}
	if score < 55.0 {
		return "elevated"
	}
	if score < 64.6 {
		return "watch"
	}
	return "ok"
}
