// Package rule holds the markdown rule records of storeops's markdown work, and the rules, stores, and
// calculations around them.
package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownRuleStatus where a markdown rule is in its life cycle.
type MarkdownRuleStatus string

const (
	MarkdownRuleStatusProposed  MarkdownRuleStatus = "proposed"
	MarkdownRuleStatusApproved  MarkdownRuleStatus = "approved"
	MarkdownRuleStatusRejected  MarkdownRuleStatus = "rejected"
	MarkdownRuleStatusWithdrawn MarkdownRuleStatus = "withdrawn"
)

// MarkdownRule is one markdown rule, with what the planners need to act on it.
type MarkdownRule struct {
	Code        string
	Label       string
	ExpiresAt   int
	PromoCode   string
	SKU         string
	StoreID     string
	Description string
	Approved    bool
	Notes       string
	FloorValue  float64
	Status      MarkdownRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownRule) IsTerminal() bool {
	switch m.Status {
	case MarkdownRuleStatusWithdrawn:
		return true
	}
	return false
}

func (m *MarkdownRule) CanMoveTo(next MarkdownRuleStatus) bool {
	switch m.Status {
	case MarkdownRuleStatusProposed:
		return next == MarkdownRuleStatusApproved || next == MarkdownRuleStatusWithdrawn
	case MarkdownRuleStatusApproved:
		return next == MarkdownRuleStatusRejected || next == MarkdownRuleStatusWithdrawn
	case MarkdownRuleStatusRejected:
		switch next {
		case MarkdownRuleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownRule) MoveTo(next MarkdownRuleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown rule %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *MarkdownRule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Label)
}

func (m *MarkdownRule) WeightedExposure() float64 {
	return math.Round((float64(m.ExpiresAt)+m.FloorValue)*100) / 100
}

func (m *MarkdownRule) Copy() *MarkdownRule {
	return &MarkdownRule{
		Code:        m.Code,
		Label:       m.Label,
		ExpiresAt:   m.ExpiresAt,
		PromoCode:   m.PromoCode,
		SKU:         m.SKU,
		StoreID:     m.StoreID,
		Description: m.Description,
		Approved:    m.Approved,
		Notes:       m.Notes,
		FloorValue:  m.FloorValue,
		Status:      m.Status,
	}
}

func (m *MarkdownRule) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewMarkdownRule starts a markdown rule in status proposed.
func NewMarkdownRule(code string, label string) *MarkdownRule {
	return &MarkdownRule{
		Code:        code,
		Label:       label,
		ExpiresAt:   0,
		PromoCode:   "",
		SKU:         "",
		StoreID:     "",
		Description: "",
		Approved:    false,
		Notes:       "",
		FloorValue:  0.0,
		Status:      MarkdownRuleStatusProposed,
	}
}

// MarkdownRuleRule is a rule a markdown rule must pass. Check returns its problems, or none.
type MarkdownRuleRule interface {
	Check(item *MarkdownRule) []string
}

type MarkdownRuleLabelLengthRule struct {
	MaxLength int
}

var _ MarkdownRuleRule = (*MarkdownRuleLabelLengthRule)(nil)

func (m *MarkdownRuleLabelLengthRule) Check(item *MarkdownRule) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownRuleRequiredLabelRule struct {
	Message string
}

var _ MarkdownRuleRule = (*MarkdownRuleRequiredLabelRule)(nil)

func (m *MarkdownRuleRequiredLabelRule) Check(item *MarkdownRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownRuleRequiredPromoCodeRule struct {
	Message string
}

var _ MarkdownRuleRule = (*MarkdownRuleRequiredPromoCodeRule)(nil)

func (m *MarkdownRuleRequiredPromoCodeRule) Check(item *MarkdownRule) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownRuleValidator runs every rule of a markdown rule.
type MarkdownRuleValidator struct {
	Rules []MarkdownRuleRule
}

func (m *MarkdownRuleValidator) Validate(item *MarkdownRule) []string {
	problems := []string{}
	for _, ruleValue := range m.Rules {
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

func (m *MarkdownRuleValidator) RequireValid(item *MarkdownRule) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownRuleValidator) ValidateAll(items []*MarkdownRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownRuleValidator() *MarkdownRuleValidator {
	return &MarkdownRuleValidator{
		Rules: []MarkdownRuleRule{
			&MarkdownRuleLabelLengthRule{MaxLength: 32},
			&MarkdownRuleRequiredLabelRule{Message: "markdown rule needs an entry"},
			&MarkdownRuleRequiredPromoCodeRule{Message: "markdown rule needs a value"},
		},
	}
}

// MarkdownRuleStore keeps markdown rules by code.
type MarkdownRuleStore interface {
	Find(code string) (*MarkdownRule, bool)
	Save(item *MarkdownRule)
	Remove(code string) bool
	List() []*MarkdownRule
}

// MemoryMarkdownRuleStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownRuleStore struct {
	Items map[string]*MarkdownRule
	Order []string
}

var _ MarkdownRuleStore = (*MemoryMarkdownRuleStore)(nil)

func (m *MemoryMarkdownRuleStore) Find(code string) (*MarkdownRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownRuleStore) Save(item *MarkdownRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownRuleStore) Remove(code string) bool {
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

func (m *MemoryMarkdownRuleStore) List() []*MarkdownRule {
	out := []*MarkdownRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownRuleStore() MarkdownRuleStore {
	return &MemoryMarkdownRuleStore{Items: map[string]*MarkdownRule{}, Order: []string{}}
}

// CachedMarkdownRuleStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownRuleStore struct {
	Inner  MarkdownRuleStore
	Cache  *cache.TTLCache[*MarkdownRule]
	Hits   int
	Misses int
}

var _ MarkdownRuleStore = (*CachedMarkdownRuleStore)(nil)

func (c *CachedMarkdownRuleStore) Find(code string) (*MarkdownRule, bool) {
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

func (c *CachedMarkdownRuleStore) Save(item *MarkdownRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownRuleStore) List() []*MarkdownRule {
	return c.Inner.List()
}

func NewCachedMarkdownRuleStore(inner MarkdownRuleStore, ttl int, clockValue clock.Clock) MarkdownRuleStore {
	return &CachedMarkdownRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownRuleQuery selects markdown rules. Empty fields match all.
type MarkdownRuleQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (m *MarkdownRuleQuery) Matches(item *MarkdownRule) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.ExpiresAt < m.MinExpiresAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownRuleQuery) Apply(items []*MarkdownRule) []*MarkdownRule {
	matched := collections.Filter(items, func(candidate *MarkdownRule) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownRules(store MarkdownRuleStore, query *MarkdownRuleQuery) []*MarkdownRule {
	return query.Apply(store.List())
}

// MarkdownRuleAdjuster is one step of the markdown rule calculation.
type MarkdownRuleAdjuster interface {
	Describe() string
	Adjust(item *MarkdownRule, value float64) float64
}

type CapMarkdownRuleAdjuster struct {
	Cap float64
}

var _ MarkdownRuleAdjuster = (*CapMarkdownRuleAdjuster)(nil)

func (c *CapMarkdownRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownRuleAdjuster) Adjust(item *MarkdownRule, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedMarkdownRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownRuleAdjuster = (*FlaggedMarkdownRuleAdjuster)(nil)

func (f *FlaggedMarkdownRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownRuleAdjuster) Adjust(item *MarkdownRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumMarkdownRuleAdjuster struct {
	Minimum float64
}

var _ MarkdownRuleAdjuster = (*MinimumMarkdownRuleAdjuster)(nil)

func (m *MinimumMarkdownRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownRuleAdjuster) Adjust(item *MarkdownRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredMarkdownRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownRuleAdjuster = (*TieredMarkdownRuleAdjuster)(nil)

func (tmra *TieredMarkdownRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmra.Bounds))
}

func (tmra *TieredMarkdownRuleAdjuster) Adjust(item *MarkdownRule, value float64) float64 {
	for index := range len(tmra.Bounds) {
		if value <= tmra.Bounds[index] && index < len(tmra.Rates) {
			return value * tmra.Rates[index]
		}
	}
	return value
}

type LabelMarkdownRuleAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownRuleAdjuster = (*LabelMarkdownRuleAdjuster)(nil)

func (l *LabelMarkdownRuleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelMarkdownRuleAdjuster) Adjust(item *MarkdownRule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// MarkdownRuleEngine runs the markdown rule steps in order and keeps a trace of each.
type MarkdownRuleEngine struct {
	Steps   []MarkdownRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownRuleEngine) Evaluate(item *MarkdownRule) float64 {
	current := item.WeightedExposure()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *MarkdownRuleEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownRuleEngine) EvaluateAll(items []*MarkdownRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownRuleEngine(flagsValue *flags.Registry) *MarkdownRuleEngine {
	return &MarkdownRuleEngine{
		Steps: []MarkdownRuleAdjuster{
			&CapMarkdownRuleAdjuster{Cap: 24800.0},
			&FlaggedMarkdownRuleAdjuster{Flags: flagsValue, Flag: "markdown-rule-default", Percent: 9.8},
			&MinimumMarkdownRuleAdjuster{Minimum: 23.7},
			&TieredMarkdownRuleAdjuster{
				Bounds: []float64{2203.0, 2545.0, 7642.0},
				Rates:  []float64{0.82, 1.01, 1.02},
			},
			&LabelMarkdownRuleAdjuster{Factors: map[string]float64{"west": 0.74, "online": 1.14}},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 30829.0,
	}
}

// MarkdownRuleView how screens and exports show a markdown rule.
type MarkdownRuleView struct {
	CodeText       string
	Label          string
	ExpiresAt      string
	PromoCodeText  string
	SKUText        string
	StoreIDText    string
	Description    string
	ApprovedText   string
	NotesText      string
	FloorValueText string
	StatusLabel    string
}

func ToMarkdownRuleView(item *MarkdownRule) *MarkdownRuleView {
	return &MarkdownRuleView{
		CodeText:       text.Truncate(item.Code, 64),
		Label:          text.Truncate(item.Label, 80),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		PromoCodeText:  text.Truncate(item.PromoCode, 64),
		SKUText:        text.Truncate(item.SKU, 64),
		StoreIDText:    item.StoreID,
		Description:    text.Truncate(item.Description, 80),
		ApprovedText:   fmt.Sprintf("%v", item.Approved),
		NotesText:      item.Notes,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownRuleViews(items []*MarkdownRule) []*MarkdownRuleView {
	views := []*MarkdownRuleView{}
	for _, item := range items {
		views = append(views, ToMarkdownRuleView(item))
	}
	return views
}

func SumMarkdownRuleView(view *MarkdownRuleView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedExpiresAt) + parsedFloorValue, nil
}

// MarkdownRuleBudgetFit counts how many amounts fit in a budget of 44644.0, in order.
func MarkdownRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44644.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeMarkdownRuleCode puts a markdown rule code in its canonical MR- form.
func NormalizeMarkdownRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MR-") {
		return clean
	}
	return fmt.Sprintf("MR-%v", strings.ReplaceAll(clean, " ", "-"))
}
