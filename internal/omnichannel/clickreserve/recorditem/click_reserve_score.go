package recorditem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveScoreStatus where a click reserve score is in its life cycle.
type ClickReserveScoreStatus string

const (
	ClickReserveScoreStatusCreated   ClickReserveScoreStatus = "created"
	ClickReserveScoreStatusValidated ClickReserveScoreStatus = "validated"
	ClickReserveScoreStatusPublished ClickReserveScoreStatus = "published"
	ClickReserveScoreStatusRetired   ClickReserveScoreStatus = "retired"
)

// ClickReserveScore is the record of a click reserve score and its current status.
type ClickReserveScore struct {
	Code      string
	Name      string
	Sequence  int
	UpdatedAt int
	Threshold float64
	Ratio     float64
	Locale    string
	Discount  float64
	Status    ClickReserveScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveScore) IsTerminal() bool {
	switch c.Status {
	case ClickReserveScoreStatusRetired:
		return true
	}
	return false
}

func (c *ClickReserveScore) CanMoveTo(next ClickReserveScoreStatus) bool {
	switch c.Status {
	case ClickReserveScoreStatusCreated:
		return next == ClickReserveScoreStatusValidated || next == ClickReserveScoreStatusPublished
	case ClickReserveScoreStatusValidated:
		return next == ClickReserveScoreStatusPublished || next == ClickReserveScoreStatusRetired
	case ClickReserveScoreStatusPublished:
		switch next {
		case ClickReserveScoreStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveScore) MoveTo(next ClickReserveScoreStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve score %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveScore) Label() string {
	return fmt.Sprintf("%v %v", "click reserve score", c.Code)
}

func (c *ClickReserveScore) EffectiveLoad() float64 {
	return math.Round((c.Ratio-float64(c.Sequence))*100) / 100
}

func (c *ClickReserveScore) Copy() *ClickReserveScore {
	return &ClickReserveScore{
		Code:      c.Code,
		Name:      c.Name,
		Sequence:  c.Sequence,
		UpdatedAt: c.UpdatedAt,
		Threshold: c.Threshold,
		Ratio:     c.Ratio,
		Locale:    c.Locale,
		Discount:  c.Discount,
		Status:    c.Status,
	}
}

func (c *ClickReserveScore) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewClickReserveScore starts a click reserve score in status created.
func NewClickReserveScore(code string, name string) *ClickReserveScore {
	return &ClickReserveScore{
		Code:      code,
		Name:      name,
		Sequence:  0,
		UpdatedAt: 0,
		Threshold: 0.0,
		Ratio:     0.0,
		Locale:    "",
		Discount:  0.0,
		Status:    ClickReserveScoreStatusCreated,
	}
}

// ClickReserveScoreRule is a rule a click reserve score must pass. Check returns its problems, or none.
type ClickReserveScoreRule interface {
	Check(item *ClickReserveScore) []string
}

type ClickReserveScoreCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveScoreRule = (*ClickReserveScoreCodeLengthRule)(nil)

func (c *ClickReserveScoreCodeLengthRule) Check(item *ClickReserveScore) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveScoreUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveScoreRule = (*ClickReserveScoreUpdatedAtRangeRule)(nil)

func (c *ClickReserveScoreUpdatedAtRangeRule) Check(item *ClickReserveScore) []string {
	value := item.UpdatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReserveScoreNameLengthRule struct {
	MaxLength int
}

var _ ClickReserveScoreRule = (*ClickReserveScoreNameLengthRule)(nil)

func (c *ClickReserveScoreNameLengthRule) Check(item *ClickReserveScore) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveScoreLocaleLengthRule struct {
	MaxLength int
}

var _ ClickReserveScoreRule = (*ClickReserveScoreLocaleLengthRule)(nil)

func (c *ClickReserveScoreLocaleLengthRule) Check(item *ClickReserveScore) []string {
	size := len(item.Locale)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveScoreRatioRangeRule struct {
	Min float64
	Max float64
}

var _ ClickReserveScoreRule = (*ClickReserveScoreRatioRangeRule)(nil)

func (c *ClickReserveScoreRatioRangeRule) Check(item *ClickReserveScore) []string {
	value := item.Ratio
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, c.Max))
	}
	return problems
}

// ClickReserveScoreValidator runs every rule of a click reserve score.
type ClickReserveScoreValidator struct {
	Rules []ClickReserveScoreRule
}

func (c *ClickReserveScoreValidator) Validate(item *ClickReserveScore) []string {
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

func (c *ClickReserveScoreValidator) RequireValid(item *ClickReserveScore) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveScoreValidator) ValidateAll(items []*ClickReserveScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveScoreValidator() *ClickReserveScoreValidator {
	return &ClickReserveScoreValidator{
		Rules: []ClickReserveScoreRule{
			&ClickReserveScoreCodeLengthRule{MaxLength: 86400},
			&ClickReserveScoreUpdatedAtRangeRule{Min: 64, Max: 120},
			&ClickReserveScoreNameLengthRule{MaxLength: 86400},
			&ClickReserveScoreLocaleLengthRule{MaxLength: 86400},
			&ClickReserveScoreRatioRangeRule{Min: 6.4, Max: 1634.2},
		},
	}
}

// ClickReserveScoreStore keeps click reserve scores by code.
type ClickReserveScoreStore interface {
	Find(code string) (*ClickReserveScore, bool)
	Save(item *ClickReserveScore)
	Remove(code string) bool
	List() []*ClickReserveScore
}

// MemoryClickReserveScoreStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveScoreStore struct {
	Items map[string]*ClickReserveScore
	Order []string
}

var _ ClickReserveScoreStore = (*MemoryClickReserveScoreStore)(nil)

func (m *MemoryClickReserveScoreStore) Find(code string) (*ClickReserveScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveScoreStore) Save(item *ClickReserveScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveScoreStore) Remove(code string) bool {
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

func (m *MemoryClickReserveScoreStore) List() []*ClickReserveScore {
	out := []*ClickReserveScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveScoreStore() ClickReserveScoreStore {
	return &MemoryClickReserveScoreStore{Items: map[string]*ClickReserveScore{}, Order: []string{}}
}

// CachedClickReserveScoreStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveScoreStore struct {
	Inner  ClickReserveScoreStore
	Cache  *cache.TTLCache[*ClickReserveScore]
	Hits   int
	Misses int
}

var _ ClickReserveScoreStore = (*CachedClickReserveScoreStore)(nil)

func (c *CachedClickReserveScoreStore) Find(code string) (*ClickReserveScore, bool) {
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

func (c *CachedClickReserveScoreStore) Save(item *ClickReserveScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveScoreStore) List() []*ClickReserveScore {
	return c.Inner.List()
}

func NewCachedClickReserveScoreStore(inner ClickReserveScoreStore, ttl int, clockValue clock.Clock) ClickReserveScoreStore {
	return &CachedClickReserveScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveScoreQuery selects click reserve scores. Empty fields match all.
type ClickReserveScoreQuery struct {
	Locale       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *ClickReserveScoreQuery) Matches(item *ClickReserveScore) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveScoreQuery) Apply(items []*ClickReserveScore) []*ClickReserveScore {
	matched := collections.Filter(items, func(candidate *ClickReserveScore) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveScores(store ClickReserveScoreStore, query *ClickReserveScoreQuery) []*ClickReserveScore {
	return query.Apply(store.List())
}

// ClickReserveScoreModifier is one step of the click reserve score calculation.
type ClickReserveScoreModifier interface {
	Describe() string
	Adjust(item *ClickReserveScore, value float64) float64
}

type CapClickReserveScoreAdjuster struct {
	Cap float64
}

var _ ClickReserveScoreModifier = (*CapClickReserveScoreAdjuster)(nil)

func (c *CapClickReserveScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveScoreAdjuster) Adjust(item *ClickReserveScore, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumClickReserveScoreAdjuster struct {
	Minimum float64
}

var _ ClickReserveScoreModifier = (*MinimumClickReserveScoreAdjuster)(nil)

func (m *MinimumClickReserveScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveScoreAdjuster) Adjust(item *ClickReserveScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ClickReserveScoreDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ClickReserveScoreModifier = (*ClickReserveScoreDiscountOffsetAdjuster)(nil)

func (c *ClickReserveScoreDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *ClickReserveScoreDiscountOffsetAdjuster) Adjust(item *ClickReserveScore, value float64) float64 {
	return value + item.Discount*c.Weight
}

// ClickReserveScoreEngine runs the click reserve score steps in order and keeps a trace of each.
type ClickReserveScoreEngine struct {
	Steps   []ClickReserveScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveScoreEngine) Compute(item *ClickReserveScore) float64 {
	current := item.EffectiveLoad()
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

func (c *ClickReserveScoreEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveScoreEngine) EvaluateAll(items []*ClickReserveScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClickReserveScoreEngine() *ClickReserveScoreEngine {
	return &ClickReserveScoreEngine{
		Steps: []ClickReserveScoreModifier{
			&CapClickReserveScoreAdjuster{Cap: 38912.0},
			&MinimumClickReserveScoreAdjuster{Minimum: 25.7},
			&ClickReserveScoreDiscountOffsetAdjuster{Weight: 0.75},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 74260.7,
	}
}

// ClickReserveScoreView how screens and exports show a click reserve score.
type ClickReserveScoreView struct {
	CodeText      string
	Name          string
	Sequence      string
	UpdatedAt     string
	ThresholdText string
	Ratio         string
	LocaleText    string
	Discount      string
	StatusLabel   string
}

func ToClickReserveScoreView(item *ClickReserveScore) *ClickReserveScoreView {
	return &ClickReserveScoreView{
		CodeText:      item.Code,
		Name:          item.Name,
		Sequence:      strconv.Itoa(item.Sequence),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		LocaleText:    item.Locale,
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveScoreViews(items []*ClickReserveScore) []*ClickReserveScoreView {
	views := []*ClickReserveScoreView{}
	for _, item := range items {
		views = append(views, ToClickReserveScoreView(item))
	}
	return views
}

func SumClickReserveScoreView(view *ClickReserveScoreView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedSequence) + float64(parsedUpdatedAt) + parsedThreshold, nil
}

// NormalizeClickReserveScoreCode puts a click reserve score code in its canonical CRS- form.
func NormalizeClickReserveScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRS-") {
		return clean
	}
	return fmt.Sprintf("CRS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeClickReserveScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
