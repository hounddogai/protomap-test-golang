package target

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldRuleStatus where a payout hold rule is in its life cycle.
type PayoutHoldRuleStatus string

const (
	PayoutHoldRuleStatusDraft     PayoutHoldRuleStatus = "draft"
	PayoutHoldRuleStatusPending   PayoutHoldRuleStatus = "pending"
	PayoutHoldRuleStatusActive    PayoutHoldRuleStatus = "active"
	PayoutHoldRuleStatusSuspended PayoutHoldRuleStatus = "suspended"
	PayoutHoldRuleStatusClosed    PayoutHoldRuleStatus = "closed"
)

// PayoutHoldRule is the record of a payout hold rule and its current status.
type PayoutHoldRule struct {
	Code        string
	Label       string
	Tags        []string
	Limit       int
	FloorValue  float64
	Margin      float64
	Description string
	Title       string
	Status      PayoutHoldRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldRule) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldRuleStatusClosed:
		return true
	}
	return false
}

func (p *PayoutHoldRule) CanMoveTo(next PayoutHoldRuleStatus) bool {
	switch p.Status {
	case PayoutHoldRuleStatusDraft:
		switch next {
		case PayoutHoldRuleStatusActive:
			return true
		}
		return false
	case PayoutHoldRuleStatusPending:
		switch next {
		case PayoutHoldRuleStatusSuspended, PayoutHoldRuleStatusClosed:
			return true
		}
		return false
	case PayoutHoldRuleStatusActive:
		switch next {
		case PayoutHoldRuleStatusSuspended, PayoutHoldRuleStatusClosed:
			return true
		}
		return false
	case PayoutHoldRuleStatusSuspended:
		switch next {
		case PayoutHoldRuleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldRule) MoveTo(next PayoutHoldRuleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold rule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldRule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PayoutHoldRule) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PayoutHoldRule) AdjustedTotal() float64 {
	return math.Round(p.FloorValue*float64(p.Limit)*100) / 100
}

func (p *PayoutHoldRule) Copy() *PayoutHoldRule {
	return &PayoutHoldRule{
		Code:        p.Code,
		Label:       p.Label,
		Tags:        p.Tags,
		Limit:       p.Limit,
		FloorValue:  p.FloorValue,
		Margin:      p.Margin,
		Description: p.Description,
		Title:       p.Title,
		Status:      p.Status,
	}
}

func (p *PayoutHoldRule) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldRule starts a payout hold rule in status draft.
func NewPayoutHoldRule(code string, label string) *PayoutHoldRule {
	return &PayoutHoldRule{
		Code:        code,
		Label:       label,
		Tags:        []string{},
		Limit:       0,
		FloorValue:  0.0,
		Margin:      0.0,
		Description: "",
		Title:       "",
		Status:      PayoutHoldRuleStatusDraft,
	}
}

// PayoutHoldRuleRule is a rule a payout hold rule must pass. Check returns its problems, or none.
type PayoutHoldRuleRule interface {
	Check(item *PayoutHoldRule) []string
}

type PayoutHoldRuleAllowedCodeRule struct {
	Allowed []string
}

var _ PayoutHoldRuleRule = (*PayoutHoldRuleAllowedCodeRule)(nil)

func (p *PayoutHoldRuleAllowedCodeRule) Check(item *PayoutHoldRule) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type PayoutHoldRuleDescriptionLengthRule struct {
	MaxLength int
}

var _ PayoutHoldRuleRule = (*PayoutHoldRuleDescriptionLengthRule)(nil)

func (p *PayoutHoldRuleDescriptionLengthRule) Check(item *PayoutHoldRule) []string {
	size := len(item.Description)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldRuleCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldRuleRule = (*PayoutHoldRuleCodeLengthRule)(nil)

func (p *PayoutHoldRuleCodeLengthRule) Check(item *PayoutHoldRule) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldRuleTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PayoutHoldRuleRule = (*PayoutHoldRuleTagsLimitRule)(nil)

func (p *PayoutHoldRuleTagsLimitRule) Check(item *PayoutHoldRule) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PayoutHoldRuleRequiredDescriptionRule struct {
	Message string
}

var _ PayoutHoldRuleRule = (*PayoutHoldRuleRequiredDescriptionRule)(nil)

func (p *PayoutHoldRuleRequiredDescriptionRule) Check(item *PayoutHoldRule) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldRuleLimitRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldRuleRule = (*PayoutHoldRuleLimitRangeRule)(nil)

func (p *PayoutHoldRuleLimitRangeRule) Check(item *PayoutHoldRule) []string {
	value := item.Limit
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, p.Max))
	}
	return problems
}

// PayoutHoldRuleValidator runs every rule of a payout hold rule.
type PayoutHoldRuleValidator struct {
	Rules []PayoutHoldRuleRule
}

func (p *PayoutHoldRuleValidator) Validate(item *PayoutHoldRule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldRuleValidator) RequireValid(item *PayoutHoldRule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldRuleValidator) ValidateAll(items []*PayoutHoldRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldRuleValidator() *PayoutHoldRuleValidator {
	return &PayoutHoldRuleValidator{
		Rules: []PayoutHoldRuleRule{
			&PayoutHoldRuleAllowedCodeRule{Allowed: []string{}},
			&PayoutHoldRuleDescriptionLengthRule{MaxLength: 255},
			&PayoutHoldRuleCodeLengthRule{MaxLength: 16},
			&PayoutHoldRuleTagsLimitRule{MaxCount: 3600, Banned: []string{}},
			&PayoutHoldRuleRequiredDescriptionRule{Message: "payout hold rule needs a value"},
			&PayoutHoldRuleLimitRangeRule{Min: 80, Max: 120},
		},
	}
}

// PayoutHoldRuleStore keeps payout hold rules by code.
type PayoutHoldRuleStore interface {
	Find(code string) (*PayoutHoldRule, bool)
	Save(item *PayoutHoldRule)
	Remove(code string) bool
	List() []*PayoutHoldRule
}

// MemoryPayoutHoldRuleStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldRuleStore struct {
	Items map[string]*PayoutHoldRule
	Order []string
}

var _ PayoutHoldRuleStore = (*MemoryPayoutHoldRuleStore)(nil)

func (m *MemoryPayoutHoldRuleStore) Find(code string) (*PayoutHoldRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldRuleStore) Save(item *PayoutHoldRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldRuleStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldRuleStore) List() []*PayoutHoldRule {
	out := []*PayoutHoldRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldRuleStore() PayoutHoldRuleStore {
	return &MemoryPayoutHoldRuleStore{Items: map[string]*PayoutHoldRule{}, Order: []string{}}
}

// CachedPayoutHoldRuleStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldRuleStore struct {
	Inner  PayoutHoldRuleStore
	Cache  *cache.TTLCache[*PayoutHoldRule]
	Hits   int
	Misses int
}

var _ PayoutHoldRuleStore = (*CachedPayoutHoldRuleStore)(nil)

func (c *CachedPayoutHoldRuleStore) Find(code string) (*PayoutHoldRule, bool) {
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

func (c *CachedPayoutHoldRuleStore) Save(item *PayoutHoldRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldRuleStore) List() []*PayoutHoldRule {
	return c.Inner.List()
}

func NewCachedPayoutHoldRuleStore(inner PayoutHoldRuleStore, ttl int, clockValue clock.Clock) PayoutHoldRuleStore {
	return &CachedPayoutHoldRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldRuleQuery selects payout hold rules. Empty fields match all.
type PayoutHoldRuleQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PayoutHoldRuleQuery) Matches(item *PayoutHoldRule) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Margin < p.MinMargin {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldRuleQuery) Apply(items []*PayoutHoldRule) []*PayoutHoldRule {
	matched := collections.Filter(items, func(candidate *PayoutHoldRule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldRules(store PayoutHoldRuleStore, query *PayoutHoldRuleQuery) []*PayoutHoldRule {
	return query.Apply(store.List())
}

// PayoutHoldRuleStep is one step of the payout hold rule calculation.
type PayoutHoldRuleStep interface {
	Describe() string
	Adjust(item *PayoutHoldRule, value float64) float64
}

type MinimumPayoutHoldRuleAdjuster struct {
	Minimum float64
}

var _ PayoutHoldRuleStep = (*MinimumPayoutHoldRuleAdjuster)(nil)

func (m *MinimumPayoutHoldRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldRuleAdjuster) Adjust(item *PayoutHoldRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelPayoutHoldRuleAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldRuleStep = (*LabelPayoutHoldRuleAdjuster)(nil)

func (l *LabelPayoutHoldRuleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPayoutHoldRuleAdjuster) Adjust(item *PayoutHoldRule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPayoutHoldRuleAdjuster struct {
	Step float64
}

var _ PayoutHoldRuleStep = (*RoundingPayoutHoldRuleAdjuster)(nil)

func (r *RoundingPayoutHoldRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldRuleAdjuster) Adjust(item *PayoutHoldRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPayoutHoldRuleAdjuster struct {
	Cap float64
}

var _ PayoutHoldRuleStep = (*CapPayoutHoldRuleAdjuster)(nil)

func (c *CapPayoutHoldRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPayoutHoldRuleAdjuster) Adjust(item *PayoutHoldRule, value float64) float64 {
	return min(value, c.Cap)
}

// PayoutHoldRuleEngine runs the payout hold rule steps in order and keeps a trace of each.
type PayoutHoldRuleEngine struct {
	Steps   []PayoutHoldRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldRuleEngine) Run(item *PayoutHoldRule) float64 {
	current := item.AdjustedTotal()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PayoutHoldRuleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldRuleEngine) EvaluateAll(items []*PayoutHoldRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPayoutHoldRuleEngine() *PayoutHoldRuleEngine {
	return &PayoutHoldRuleEngine{
		Steps: []PayoutHoldRuleStep{
			&MinimumPayoutHoldRuleAdjuster{Minimum: 19.9},
			&LabelPayoutHoldRuleAdjuster{Factors: map[string]float64{"west": 1.06}},
			&RoundingPayoutHoldRuleAdjuster{Step: 1.0},
			&CapPayoutHoldRuleAdjuster{Cap: 35390.0},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 48694.7,
	}
}

// PayoutHoldRuleView how screens and exports show a payout hold rule.
type PayoutHoldRuleView struct {
	Code        string
	Label       string
	Limit       string
	FloorValue  string
	Margin      string
	Description string
	Title       string
	StatusLabel string
}

func ToPayoutHoldRuleView(item *PayoutHoldRule) *PayoutHoldRuleView {
	return &PayoutHoldRuleView{
		Code:        item.Code,
		Label:       item.Label,
		Limit:       strconv.Itoa(item.Limit),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Description: text.Truncate(item.Description, 120),
		Title:       item.Title,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldRuleViews(items []*PayoutHoldRule) []*PayoutHoldRuleView {
	views := []*PayoutHoldRuleView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldRuleView(item))
	}
	return views
}

func SumPayoutHoldRuleView(view *PayoutHoldRuleView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedLimit) + parsedFloorValue + parsedMargin, nil
}

// PayoutHoldRuleService moves payout hold rules through their life cycle and keeps a journal of what it did.
type PayoutHoldRuleService struct {
	Store     PayoutHoldRuleStore
	Validator *PayoutHoldRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PayoutHoldRuleEngine
}

func (p *PayoutHoldRuleService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldRuleService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold rule %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldRuleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PayoutHoldRuleService) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold rule %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldRuleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PayoutHoldRuleService) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("payout hold rule %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PayoutHoldRuleService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPayoutHoldRuleService(store PayoutHoldRuleStore, clockValue clock.Clock) *PayoutHoldRuleService {
	return &PayoutHoldRuleService{
		Store:     store,
		Validator: DefaultPayoutHoldRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPayoutHoldRuleEngine(),
	}
}

// ClassifyPayoutHoldRule names the band a payout hold rule score falls in.
func ClassifyPayoutHoldRule(score float64) string {
	if score < 47.1 {
		return "minimal"
	}
	if score < 49.9 {
		return "critical"
	}
	if score < 51.4 {
		return "low"
	}
	if score < 97.2 {
		return "medium"
	}
	return "elevated"
}

func MergePayoutHoldRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizePayoutHoldRuleCode puts a payout hold rule code in its canonical PHR- form.
func NormalizePayoutHoldRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHR-") {
		return clean
	}
	return fmt.Sprintf("PHR-%v", strings.ReplaceAll(clean, " ", "-"))
}
