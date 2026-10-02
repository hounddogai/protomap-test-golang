package agreement

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteMappingStatus where a competitor quote mapping is in its life cycle.
type CompetitorQuoteMappingStatus string

const (
	CompetitorQuoteMappingStatusProposed  CompetitorQuoteMappingStatus = "proposed"
	CompetitorQuoteMappingStatusApproved  CompetitorQuoteMappingStatus = "approved"
	CompetitorQuoteMappingStatusRejected  CompetitorQuoteMappingStatus = "rejected"
	CompetitorQuoteMappingStatusWithdrawn CompetitorQuoteMappingStatus = "withdrawn"
)

// CompetitorQuoteMapping is a competitor quote mapping as the competitor quote team keeps it.
type CompetitorQuoteMapping struct {
	Code      string
	Title     string
	Budget    float64
	Minimum   float64
	CreatedAt int
	Cost      float64
	Locale    string
	Status    CompetitorQuoteMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteMapping) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteMappingStatusWithdrawn:
		return true
	}
	return false
}

func (c *CompetitorQuoteMapping) CanMoveTo(next CompetitorQuoteMappingStatus) bool {
	switch c.Status {
	case CompetitorQuoteMappingStatusProposed:
		return next == CompetitorQuoteMappingStatusApproved
	case CompetitorQuoteMappingStatusApproved:
		switch next {
		case CompetitorQuoteMappingStatusRejected, CompetitorQuoteMappingStatusWithdrawn:
			return true
		}
		return false
	case CompetitorQuoteMappingStatusRejected:
		switch next {
		case CompetitorQuoteMappingStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteMapping) MoveTo(next CompetitorQuoteMappingStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote mapping %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteMapping) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CompetitorQuoteMapping) EffectiveVolume() float64 {
	return math.Round((c.Budget+c.Cost)*100) / 100
}

func (c *CompetitorQuoteMapping) Copy() *CompetitorQuoteMapping {
	return &CompetitorQuoteMapping{
		Code:      c.Code,
		Title:     c.Title,
		Budget:    c.Budget,
		Minimum:   c.Minimum,
		CreatedAt: c.CreatedAt,
		Cost:      c.Cost,
		Locale:    c.Locale,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteMapping) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCompetitorQuoteMapping starts a competitor quote mapping in status proposed.
func NewCompetitorQuoteMapping(code string, title string) *CompetitorQuoteMapping {
	return &CompetitorQuoteMapping{
		Code:      code,
		Title:     title,
		Budget:    0.0,
		Minimum:   0.0,
		CreatedAt: 0,
		Cost:      0.0,
		Locale:    "",
		Status:    CompetitorQuoteMappingStatusProposed,
	}
}

// CompetitorQuoteMappingRule is a rule a competitor quote mapping must pass. Check returns its problems, or
// none.
type CompetitorQuoteMappingRule interface {
	Check(item *CompetitorQuoteMapping) []string
}

type CompetitorQuoteMappingRequiredLocaleRule struct {
	Message string
}

var _ CompetitorQuoteMappingRule = (*CompetitorQuoteMappingRequiredLocaleRule)(nil)

func (c *CompetitorQuoteMappingRequiredLocaleRule) Check(item *CompetitorQuoteMapping) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteMappingTitleLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteMappingRule = (*CompetitorQuoteMappingTitleLengthRule)(nil)

func (c *CompetitorQuoteMappingTitleLengthRule) Check(item *CompetitorQuoteMapping) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteMappingMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteMappingRule = (*CompetitorQuoteMappingMinimumRangeRule)(nil)

func (c *CompetitorQuoteMappingMinimumRangeRule) Check(item *CompetitorQuoteMapping) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuoteMappingRequiredTitleRule struct {
	Message string
}

var _ CompetitorQuoteMappingRule = (*CompetitorQuoteMappingRequiredTitleRule)(nil)

func (c *CompetitorQuoteMappingRequiredTitleRule) Check(item *CompetitorQuoteMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteMappingCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteMappingRule = (*CompetitorQuoteMappingCodeLengthRule)(nil)

func (c *CompetitorQuoteMappingCodeLengthRule) Check(item *CompetitorQuoteMapping) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CompetitorQuoteMappingValidator runs every rule of a competitor quote mapping.
type CompetitorQuoteMappingValidator struct {
	Rules []CompetitorQuoteMappingRule
}

func (c *CompetitorQuoteMappingValidator) Validate(item *CompetitorQuoteMapping) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteMappingValidator) RequireValid(item *CompetitorQuoteMapping) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteMappingValidator) ValidateAll(items []*CompetitorQuoteMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteMappingValidator() *CompetitorQuoteMappingValidator {
	return &CompetitorQuoteMappingValidator{
		Rules: []CompetitorQuoteMappingRule{
			&CompetitorQuoteMappingRequiredLocaleRule{Message: "competitor quote mapping needs an entry"},
			&CompetitorQuoteMappingTitleLengthRule{MaxLength: 1000},
			&CompetitorQuoteMappingMinimumRangeRule{Min: 7.4, Max: 4511.8},
			&CompetitorQuoteMappingRequiredTitleRule{Message: "competitor quote mapping needs this field"},
			&CompetitorQuoteMappingCodeLengthRule{MaxLength: 1000},
		},
	}
}

// CompetitorQuoteMappingStore keeps competitor quote mappings by code.
type CompetitorQuoteMappingStore interface {
	Find(code string) (*CompetitorQuoteMapping, bool)
	Save(item *CompetitorQuoteMapping)
	Remove(code string) bool
	List() []*CompetitorQuoteMapping
}

// MemoryCompetitorQuoteMappingStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteMappingStore struct {
	Items map[string]*CompetitorQuoteMapping
	Order []string
}

var _ CompetitorQuoteMappingStore = (*MemoryCompetitorQuoteMappingStore)(nil)

func (m *MemoryCompetitorQuoteMappingStore) Find(code string) (*CompetitorQuoteMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteMappingStore) Save(item *CompetitorQuoteMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteMappingStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteMappingStore) List() []*CompetitorQuoteMapping {
	out := []*CompetitorQuoteMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteMappingStore() CompetitorQuoteMappingStore {
	return &MemoryCompetitorQuoteMappingStore{Items: map[string]*CompetitorQuoteMapping{}, Order: []string{}}
}

// CachedCompetitorQuoteMappingStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteMappingStore struct {
	Inner  CompetitorQuoteMappingStore
	Cache  *cache.TTLCache[*CompetitorQuoteMapping]
	Hits   int
	Misses int
}

var _ CompetitorQuoteMappingStore = (*CachedCompetitorQuoteMappingStore)(nil)

func (c *CachedCompetitorQuoteMappingStore) Find(code string) (*CompetitorQuoteMapping, bool) {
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

func (c *CachedCompetitorQuoteMappingStore) Save(item *CompetitorQuoteMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteMappingStore) List() []*CompetitorQuoteMapping {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteMappingStore(inner CompetitorQuoteMappingStore, ttl int, clockValue clock.Clock) CompetitorQuoteMappingStore {
	return &CachedCompetitorQuoteMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteMappingQuery selects competitor quote mappings. Empty fields match all.
type CompetitorQuoteMappingQuery struct {
	Locale     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CompetitorQuoteMappingQuery) Matches(item *CompetitorQuoteMapping) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteMappingQuery) Apply(items []*CompetitorQuoteMapping) []*CompetitorQuoteMapping {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteMapping) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteMappings(store CompetitorQuoteMappingStore, query *CompetitorQuoteMappingQuery) []*CompetitorQuoteMapping {
	return query.Apply(store.List())
}

// CompetitorQuoteMappingFactor is one step of the competitor quote mapping calculation.
type CompetitorQuoteMappingFactor interface {
	Describe() string
	Adjust(item *CompetitorQuoteMapping, value float64) float64
}

type CapCompetitorQuoteMappingAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteMappingFactor = (*CapCompetitorQuoteMappingAdjuster)(nil)

func (c *CapCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteMappingAdjuster) Adjust(item *CompetitorQuoteMapping, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCompetitorQuoteMappingAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteMappingFactor = (*PercentCompetitorQuoteMappingAdjuster)(nil)

func (p *PercentCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteMappingAdjuster) Adjust(item *CompetitorQuoteMapping, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCompetitorQuoteMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteMappingFactor = (*TieredCompetitorQuoteMappingAdjuster)(nil)

func (tcqma *TieredCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqma.Bounds))
}

func (tcqma *TieredCompetitorQuoteMappingAdjuster) Adjust(item *CompetitorQuoteMapping, value float64) float64 {
	for index := range len(tcqma.Bounds) {
		if value <= tcqma.Bounds[index] && index < len(tcqma.Rates) {
			return value * tcqma.Rates[index]
		}
	}
	return value
}

// CompetitorQuoteMappingEngine runs the competitor quote mapping steps in order and keeps a trace of each.
type CompetitorQuoteMappingEngine struct {
	Steps   []CompetitorQuoteMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteMappingEngine) Evaluate(item *CompetitorQuoteMapping) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteMappingEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteMappingEngine) EvaluateAll(items []*CompetitorQuoteMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCompetitorQuoteMappingEngine() *CompetitorQuoteMappingEngine {
	return &CompetitorQuoteMappingEngine{
		Steps: []CompetitorQuoteMappingFactor{
			&CapCompetitorQuoteMappingAdjuster{Cap: 25141.0},
			&PercentCompetitorQuoteMappingAdjuster{Percent: -13.0},
			&TieredCompetitorQuoteMappingAdjuster{
				Bounds: []float64{2139.0, 3516.0, 5390.0},
				Rates:  []float64{1.14, 1.02, 0.98},
			},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 32929.4,
	}
}

// CompetitorQuoteMappingView how screens and exports show a competitor quote mapping.
type CompetitorQuoteMappingView struct {
	Code        string
	Title       string
	BudgetText  string
	Minimum     string
	CreatedAt   string
	Cost        string
	Locale      string
	StatusLabel string
}

func ToCompetitorQuoteMappingView(item *CompetitorQuoteMapping) *CompetitorQuoteMappingView {
	return &CompetitorQuoteMappingView{
		Code:        text.Truncate(item.Code, 80),
		Title:       text.Truncate(item.Title, 80),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Locale:      item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteMappingViews(items []*CompetitorQuoteMapping) []*CompetitorQuoteMappingView {
	views := []*CompetitorQuoteMappingView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteMappingView(item))
	}
	return views
}

func SumCompetitorQuoteMappingView(view *CompetitorQuoteMappingView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedBudget + parsedMinimum + float64(parsedCreatedAt), nil
}

// ClassifyCompetitorQuoteMapping names the band a competitor quote mapping score falls in.
func ClassifyCompetitorQuoteMapping(score float64) string {
	if score < 45.6 {
		return "ok"
	}
	if score < 61.8 {
		return "high"
	}
	return "watch"
}

func CompetitorQuoteMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeCompetitorQuoteMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
