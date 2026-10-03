// Package agreement holds the tiered shrink agreement records of storeops's shrink work, and the rules,
// stores, and calculations around them.
package agreement

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredShrinkAgreementStatus where a tiered shrink agreement is in its life cycle.
type TieredShrinkAgreementStatus string

const (
	TieredShrinkAgreementStatusCreated   TieredShrinkAgreementStatus = "created"
	TieredShrinkAgreementStatusValidated TieredShrinkAgreementStatus = "validated"
	TieredShrinkAgreementStatusPublished TieredShrinkAgreementStatus = "published"
	TieredShrinkAgreementStatusRetired   TieredShrinkAgreementStatus = "retired"
)

// TieredShrinkAgreement is a tiered shrink agreement as the shrink team keeps it.
type TieredShrinkAgreement struct {
	Code     string
	Name     string
	Locale   string
	Aisle    string
	Quantity int
	Status   TieredShrinkAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tsa *TieredShrinkAgreement) IsTerminal() bool {
	switch tsa.Status {
	case TieredShrinkAgreementStatusRetired:
		return true
	}
	return false
}

func (tsa *TieredShrinkAgreement) CanMoveTo(next TieredShrinkAgreementStatus) bool {
	switch tsa.Status {
	case TieredShrinkAgreementStatusCreated:
		return next == TieredShrinkAgreementStatusPublished
	case TieredShrinkAgreementStatusValidated:
		switch next {
		case TieredShrinkAgreementStatusPublished, TieredShrinkAgreementStatusRetired:
			return true
		}
		return false
	case TieredShrinkAgreementStatusPublished:
		return next == TieredShrinkAgreementStatusRetired
	}
	return false
}

func (tsa *TieredShrinkAgreement) MoveTo(next TieredShrinkAgreementStatus) error {
	if !tsa.CanMoveTo(next) {
		return fmt.Errorf("tiered shrink agreement %v cannot move from %v to %v", tsa.Code, tsa.Status, next)
	}
	tsa.Status = next
	return nil
}

func (tsa *TieredShrinkAgreement) Label() string {
	return fmt.Sprintf("%v [%v]", tsa.Code, tsa.Name)
}

func (tsa *TieredShrinkAgreement) MeasuredValue() float64 {
	return float64(tsa.Quantity)
}

func (tsa *TieredShrinkAgreement) Copy() *TieredShrinkAgreement {
	return &TieredShrinkAgreement{
		Code:     tsa.Code,
		Name:     tsa.Name,
		Locale:   tsa.Locale,
		Aisle:    tsa.Aisle,
		Quantity: tsa.Quantity,
		Status:   tsa.Status,
	}
}

func (tsa *TieredShrinkAgreement) GroupKey() string {
	return text.Normalize(tsa.Locale)
}

// NewTieredShrinkAgreement starts a tiered shrink agreement in status created.
func NewTieredShrinkAgreement(code string, name string) *TieredShrinkAgreement {
	return &TieredShrinkAgreement{
		Code:     code,
		Name:     name,
		Locale:   "",
		Aisle:    "",
		Quantity: 0,
		Status:   TieredShrinkAgreementStatusCreated,
	}
}

// TieredShrinkAgreementRule is a rule a tiered shrink agreement must pass. Check returns its problems, or
// none.
type TieredShrinkAgreementRule interface {
	Check(item *TieredShrinkAgreement) []string
}

type TieredShrinkAgreementAisleLengthRule struct {
	MaxLength int
}

var _ TieredShrinkAgreementRule = (*TieredShrinkAgreementAisleLengthRule)(nil)

func (tsaalr *TieredShrinkAgreementAisleLengthRule) Check(item *TieredShrinkAgreement) []string {
	size := len(item.Aisle)
	if size > tsaalr.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, tsaalr.MaxLength)}
	}
	return []string{}
}

type TieredShrinkAgreementRequiredNameRule struct {
	Message string
}

var _ TieredShrinkAgreementRule = (*TieredShrinkAgreementRequiredNameRule)(nil)

func (tsarnr *TieredShrinkAgreementRequiredNameRule) Check(item *TieredShrinkAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tsarnr.Message}
	}
	return []string{}
}

type TieredShrinkAgreementQuantityRangeRule struct {
	Min int
	Max int
}

var _ TieredShrinkAgreementRule = (*TieredShrinkAgreementQuantityRangeRule)(nil)

func (tsaqrr *TieredShrinkAgreementQuantityRangeRule) Check(item *TieredShrinkAgreement) []string {
	value := item.Quantity
	problems := []string{}
	if value < tsaqrr.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, tsaqrr.Min))
	}
	if value > tsaqrr.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, tsaqrr.Max))
	}
	return problems
}

type TieredShrinkAgreementRequiredAisleRule struct {
	Message string
}

var _ TieredShrinkAgreementRule = (*TieredShrinkAgreementRequiredAisleRule)(nil)

func (tsarar *TieredShrinkAgreementRequiredAisleRule) Check(item *TieredShrinkAgreement) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{tsarar.Message}
	}
	return []string{}
}

// TieredShrinkAgreementValidator runs every rule of a tiered shrink agreement.
type TieredShrinkAgreementValidator struct {
	Rules []TieredShrinkAgreementRule
}

func (tsav *TieredShrinkAgreementValidator) Validate(item *TieredShrinkAgreement) []string {
	problems := []string{}
	for _, rule := range tsav.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tsav *TieredShrinkAgreementValidator) RequireValid(item *TieredShrinkAgreement) error {
	problems := tsav.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsav *TieredShrinkAgreementValidator) ValidateAll(items []*TieredShrinkAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsav.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredShrinkAgreementValidator() *TieredShrinkAgreementValidator {
	return &TieredShrinkAgreementValidator{
		Rules: []TieredShrinkAgreementRule{
			&TieredShrinkAgreementAisleLengthRule{MaxLength: 80},
			&TieredShrinkAgreementRequiredNameRule{Message: "tiered shrink agreement needs an entry"},
			&TieredShrinkAgreementQuantityRangeRule{Min: 255, Max: 255},
			&TieredShrinkAgreementRequiredAisleRule{Message: "tiered shrink agreement needs a value"},
		},
	}
}

// TieredShrinkAgreementStore keeps tiered shrink agreements by code.
type TieredShrinkAgreementStore interface {
	Find(code string) (*TieredShrinkAgreement, bool)
	Save(item *TieredShrinkAgreement)
	Remove(code string) bool
	List() []*TieredShrinkAgreement
}

// MemoryTieredShrinkAgreementStore keeps records in memory, in the order they were first saved.
type MemoryTieredShrinkAgreementStore struct {
	Items map[string]*TieredShrinkAgreement
	Order []string
}

var _ TieredShrinkAgreementStore = (*MemoryTieredShrinkAgreementStore)(nil)

func (m *MemoryTieredShrinkAgreementStore) Find(code string) (*TieredShrinkAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredShrinkAgreementStore) Save(item *TieredShrinkAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredShrinkAgreementStore) Remove(code string) bool {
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

func (m *MemoryTieredShrinkAgreementStore) List() []*TieredShrinkAgreement {
	out := []*TieredShrinkAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredShrinkAgreementStore() TieredShrinkAgreementStore {
	return &MemoryTieredShrinkAgreementStore{Items: map[string]*TieredShrinkAgreement{}, Order: []string{}}
}

// CachedTieredShrinkAgreementStore serves reads from a short-lived cache in front of another store.
type CachedTieredShrinkAgreementStore struct {
	Inner  TieredShrinkAgreementStore
	Cache  *cache.TTLCache[*TieredShrinkAgreement]
	Hits   int
	Misses int
}

var _ TieredShrinkAgreementStore = (*CachedTieredShrinkAgreementStore)(nil)

func (c *CachedTieredShrinkAgreementStore) Find(code string) (*TieredShrinkAgreement, bool) {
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

func (c *CachedTieredShrinkAgreementStore) Save(item *TieredShrinkAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredShrinkAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredShrinkAgreementStore) List() []*TieredShrinkAgreement {
	return c.Inner.List()
}

func NewCachedTieredShrinkAgreementStore(inner TieredShrinkAgreementStore, ttl int, clockValue clock.Clock) TieredShrinkAgreementStore {
	return &CachedTieredShrinkAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredShrinkAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredShrinkAgreementQuery selects tiered shrink agreements. Empty fields match all.
type TieredShrinkAgreementQuery struct {
	Locale      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (tsaq *TieredShrinkAgreementQuery) Matches(item *TieredShrinkAgreement) bool {
	if tsaq.Locale != "" && text.Normalize(item.Locale) != text.Normalize(tsaq.Locale) {
		return false
	}
	if item.Quantity < tsaq.MinQuantity {
		return false
	}
	if len(tsaq.Statuses) > 0 && !slices.Contains(tsaq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsaq *TieredShrinkAgreementQuery) Apply(items []*TieredShrinkAgreement) []*TieredShrinkAgreement {
	matched := collections.Filter(items, func(candidate *TieredShrinkAgreement) bool { return tsaq.Matches(candidate) })
	if tsaq.Limit > 0 && len(matched) > tsaq.Limit {
		return collections.Take(matched, tsaq.Limit)
	}
	return matched
}

func FindTieredShrinkAgreements(store TieredShrinkAgreementStore, query *TieredShrinkAgreementQuery) []*TieredShrinkAgreement {
	return query.Apply(store.List())
}

// TieredShrinkAgreementFactor is one step of the tiered shrink agreement calculation.
type TieredShrinkAgreementFactor interface {
	Describe() string
	Adjust(item *TieredShrinkAgreement, value float64) float64
}

type LocaleTieredShrinkAgreementAdjuster struct {
	Factors map[string]float64
}

var _ TieredShrinkAgreementFactor = (*LocaleTieredShrinkAgreementAdjuster)(nil)

func (l *LocaleTieredShrinkAgreementAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleTieredShrinkAgreementAdjuster) Adjust(item *TieredShrinkAgreement, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTieredShrinkAgreementAdjuster struct {
	Percent float64
}

var _ TieredShrinkAgreementFactor = (*PercentTieredShrinkAgreementAdjuster)(nil)

func (p *PercentTieredShrinkAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredShrinkAgreementAdjuster) Adjust(item *TieredShrinkAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapTieredShrinkAgreementAdjuster struct {
	Cap float64
}

var _ TieredShrinkAgreementFactor = (*CapTieredShrinkAgreementAdjuster)(nil)

func (c *CapTieredShrinkAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredShrinkAgreementAdjuster) Adjust(item *TieredShrinkAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type TieredShrinkAgreementQuantityOffsetAdjuster struct {
	Weight float64
}

var _ TieredShrinkAgreementFactor = (*TieredShrinkAgreementQuantityOffsetAdjuster)(nil)

func (tsaqoa *TieredShrinkAgreementQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", tsaqoa.Weight)
}

func (tsaqoa *TieredShrinkAgreementQuantityOffsetAdjuster) Adjust(item *TieredShrinkAgreement, value float64) float64 {
	return value + float64(item.Quantity)*tsaqoa.Weight
}

// TieredShrinkAgreementEngine runs the tiered shrink agreement steps in order and keeps a trace of each.
type TieredShrinkAgreementEngine struct {
	Steps   []TieredShrinkAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tsae *TieredShrinkAgreementEngine) Evaluate(item *TieredShrinkAgreement) float64 {
	current := item.MeasuredValue()
	tsae.Trace = []string{}
	for _, step := range tsae.Steps {
		next := step.Adjust(item, current)
		tsae.Trace = append(tsae.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tsae.Floor, tsae.Ceiling)
}

func (tsae *TieredShrinkAgreementEngine) Explain() string {
	return strings.Join(tsae.Trace, "\n")
}

func (tsae *TieredShrinkAgreementEngine) EvaluateAll(items []*TieredShrinkAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tsae.Evaluate(item)
	}
	return results
}

func DefaultTieredShrinkAgreementEngine() *TieredShrinkAgreementEngine {
	return &TieredShrinkAgreementEngine{
		Steps: []TieredShrinkAgreementFactor{
			&LocaleTieredShrinkAgreementAdjuster{Factors: map[string]float64{"online": 1.15}},
			&PercentTieredShrinkAgreementAdjuster{Percent: 20.4},
			&CapTieredShrinkAgreementAdjuster{Cap: 17699.0},
			&TieredShrinkAgreementQuantityOffsetAdjuster{Weight: 0.65},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 54585.0,
	}
}

// TieredShrinkAgreementView how screens and exports show a tiered shrink agreement.
type TieredShrinkAgreementView struct {
	CodeText    string
	Name        string
	LocaleText  string
	Aisle       string
	Quantity    string
	StatusLabel string
}

func ToTieredShrinkAgreementView(item *TieredShrinkAgreement) *TieredShrinkAgreementView {
	return &TieredShrinkAgreementView{
		CodeText:    item.Code,
		Name:        item.Name,
		LocaleText:  item.Locale,
		Aisle:       item.Aisle,
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTieredShrinkAgreementViews(items []*TieredShrinkAgreement) []*TieredShrinkAgreementView {
	views := []*TieredShrinkAgreementView{}
	for _, item := range items {
		views = append(views, ToTieredShrinkAgreementView(item))
	}
	return views
}

func SumTieredShrinkAgreementView(view *TieredShrinkAgreementView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// ProbeTieredShrinkAgreement runs the default retry policy against a probe that succeeds late.
func ProbeTieredShrinkAgreement() int {
	policy := retry.DefaultPolicy("tiered-shrink-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TieredShrinkAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func TieredShrinkAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func TieredShrinkAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.06
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
