package markdownwindow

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

// MarkdownProposalStatus where a markdown proposal is in its life cycle.
type MarkdownProposalStatus string

const (
	MarkdownProposalStatusOpen     MarkdownProposalStatus = "open"
	MarkdownProposalStatusInReview MarkdownProposalStatus = "in_review"
	MarkdownProposalStatusResolved MarkdownProposalStatus = "resolved"
	MarkdownProposalStatusReopened MarkdownProposalStatus = "reopened"
	MarkdownProposalStatusArchived MarkdownProposalStatus = "archived"
)

// MarkdownProposal is a markdown proposal as the markdown team keeps it.
type MarkdownProposal struct {
	Code        string
	Label       string
	Summary     string
	Quantity    int
	OwnerID     string
	StartsAt    int
	Active      bool
	Cost        float64
	Description string
	Threshold   float64
	Region      string
	Status      MarkdownProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownProposal) IsTerminal() bool {
	switch m.Status {
	case MarkdownProposalStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownProposal) CanMoveTo(next MarkdownProposalStatus) bool {
	switch m.Status {
	case MarkdownProposalStatusOpen:
		return next == MarkdownProposalStatusInReview || next == MarkdownProposalStatusArchived
	case MarkdownProposalStatusInReview:
		return next == MarkdownProposalStatusResolved || next == MarkdownProposalStatusArchived
	case MarkdownProposalStatusResolved:
		switch next {
		case MarkdownProposalStatusReopened:
			return true
		}
		return false
	case MarkdownProposalStatusReopened:
		switch next {
		case MarkdownProposalStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownProposal) MoveTo(next MarkdownProposalStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown proposal %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.StartsAt = int(time.Now().Unix())
	return nil
}

func (m *MarkdownProposal) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "markdown proposal", m.Code)
}

func (m *MarkdownProposal) EffectiveExposure() float64 {
	return math.Round((float64(m.StartsAt)-m.Threshold)*100) / 100
}

func (m *MarkdownProposal) Copy() *MarkdownProposal {
	return &MarkdownProposal{
		Code:        m.Code,
		Label:       m.Label,
		Summary:     m.Summary,
		Quantity:    m.Quantity,
		OwnerID:     m.OwnerID,
		StartsAt:    m.StartsAt,
		Active:      m.Active,
		Cost:        m.Cost,
		Description: m.Description,
		Threshold:   m.Threshold,
		Region:      m.Region,
		Status:      m.Status,
	}
}

func (m *MarkdownProposal) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewMarkdownProposal starts a markdown proposal in status open.
func NewMarkdownProposal(code string, label string) *MarkdownProposal {
	return &MarkdownProposal{
		Code:        code,
		Label:       label,
		Summary:     "",
		Quantity:    0,
		OwnerID:     "",
		StartsAt:    0,
		Active:      false,
		Cost:        0.0,
		Description: "",
		Threshold:   0.0,
		Region:      "",
		Status:      MarkdownProposalStatusOpen,
	}
}

// MarkdownProposalRule is a rule a markdown proposal must pass. Check returns its problems, or none.
type MarkdownProposalRule interface {
	Check(item *MarkdownProposal) []string
}

type MarkdownProposalQuantityRangeRule struct {
	Min int
	Max int
}

var _ MarkdownProposalRule = (*MarkdownProposalQuantityRangeRule)(nil)

func (m *MarkdownProposalQuantityRangeRule) Check(item *MarkdownProposal) []string {
	value := item.Quantity
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownProposalRequiredCodeRule struct {
	Message string
}

var _ MarkdownProposalRule = (*MarkdownProposalRequiredCodeRule)(nil)

func (m *MarkdownProposalRequiredCodeRule) Check(item *MarkdownProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownProposalThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownProposalRule = (*MarkdownProposalThresholdRangeRule)(nil)

func (m *MarkdownProposalThresholdRangeRule) Check(item *MarkdownProposal) []string {
	value := item.Threshold
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, m.Max))
	}
	return problems
}

// MarkdownProposalValidator runs every rule of a markdown proposal.
type MarkdownProposalValidator struct {
	Rules []MarkdownProposalRule
}

func (m *MarkdownProposalValidator) Validate(item *MarkdownProposal) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownProposalValidator) RequireValid(item *MarkdownProposal) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownProposalValidator) ValidateAll(items []*MarkdownProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownProposalValidator() *MarkdownProposalValidator {
	return &MarkdownProposalValidator{
		Rules: []MarkdownProposalRule{
			&MarkdownProposalQuantityRangeRule{Min: 255, Max: 86400},
			&MarkdownProposalRequiredCodeRule{Message: "markdown proposal needs this field"},
			&MarkdownProposalThresholdRangeRule{Min: 3.4, Max: 938.0},
		},
	}
}

// MarkdownProposalStore keeps markdown proposals by code.
type MarkdownProposalStore interface {
	Find(code string) (*MarkdownProposal, bool)
	Save(item *MarkdownProposal)
	Remove(code string) bool
	List() []*MarkdownProposal
}

// MemoryMarkdownProposalStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownProposalStore struct {
	Items map[string]*MarkdownProposal
	Order []string
}

var _ MarkdownProposalStore = (*MemoryMarkdownProposalStore)(nil)

func (m *MemoryMarkdownProposalStore) Find(code string) (*MarkdownProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownProposalStore) Save(item *MarkdownProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownProposalStore) Remove(code string) bool {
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

func (m *MemoryMarkdownProposalStore) List() []*MarkdownProposal {
	out := []*MarkdownProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownProposalStore() MarkdownProposalStore {
	return &MemoryMarkdownProposalStore{Items: map[string]*MarkdownProposal{}, Order: []string{}}
}

// CachedMarkdownProposalStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownProposalStore struct {
	Inner  MarkdownProposalStore
	Cache  *cache.TTLCache[*MarkdownProposal]
	Hits   int
	Misses int
}

var _ MarkdownProposalStore = (*CachedMarkdownProposalStore)(nil)

func (c *CachedMarkdownProposalStore) Find(code string) (*MarkdownProposal, bool) {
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

func (c *CachedMarkdownProposalStore) Save(item *MarkdownProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownProposalStore) List() []*MarkdownProposal {
	return c.Inner.List()
}

func NewCachedMarkdownProposalStore(inner MarkdownProposalStore, ttl int, clockValue clock.Clock) MarkdownProposalStore {
	return &CachedMarkdownProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownProposalQuery selects markdown proposals. Empty fields match all.
type MarkdownProposalQuery struct {
	Region      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (m *MarkdownProposalQuery) Matches(item *MarkdownProposal) bool {
	if m.Region != "" && text.Normalize(item.Region) != text.Normalize(m.Region) {
		return false
	}
	if item.Quantity < m.MinQuantity {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownProposalQuery) Apply(items []*MarkdownProposal) []*MarkdownProposal {
	matched := collections.Filter(items, func(candidate *MarkdownProposal) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownProposals(store MarkdownProposalStore, query *MarkdownProposalQuery) []*MarkdownProposal {
	return query.Apply(store.List())
}

// MarkdownProposalAdjuster is one step of the markdown proposal calculation.
type MarkdownProposalAdjuster interface {
	Describe() string
	Adjust(item *MarkdownProposal, value float64) float64
}

type RoundingMarkdownProposalAdjuster struct {
	Step float64
}

var _ MarkdownProposalAdjuster = (*RoundingMarkdownProposalAdjuster)(nil)

func (r *RoundingMarkdownProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownProposalAdjuster) Adjust(item *MarkdownProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MarkdownProposalStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownProposalAdjuster = (*MarkdownProposalStartsAtOffsetAdjuster)(nil)

func (m *MarkdownProposalStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", m.Weight)
}

func (m *MarkdownProposalStartsAtOffsetAdjuster) Adjust(item *MarkdownProposal, value float64) float64 {
	return value + float64(item.StartsAt)*m.Weight
}

type PercentMarkdownProposalAdjuster struct {
	Percent float64
}

var _ MarkdownProposalAdjuster = (*PercentMarkdownProposalAdjuster)(nil)

func (p *PercentMarkdownProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownProposalAdjuster) Adjust(item *MarkdownProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// MarkdownProposalEngine runs the markdown proposal steps in order and keeps a trace of each.
type MarkdownProposalEngine struct {
	Steps   []MarkdownProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownProposalEngine) Run(item *MarkdownProposal) float64 {
	current := item.EffectiveExposure()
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

func (m *MarkdownProposalEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownProposalEngine) EvaluateAll(items []*MarkdownProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownProposalEngine() *MarkdownProposalEngine {
	return &MarkdownProposalEngine{
		Steps: []MarkdownProposalAdjuster{
			&RoundingMarkdownProposalAdjuster{Step: 0.1},
			&MarkdownProposalStartsAtOffsetAdjuster{Weight: 0.13},
			&PercentMarkdownProposalAdjuster{Percent: 15.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 8533.1,
	}
}

// MarkdownProposalView how screens and exports show a markdown proposal.
type MarkdownProposalView struct {
	CodeText        string
	Label           string
	SummaryText     string
	QuantityText    string
	OwnerIDText     string
	StartsAt        string
	Active          string
	Cost            string
	DescriptionText string
	Threshold       string
	Region          string
	StatusLabel     string
}

func ToMarkdownProposalView(item *MarkdownProposal) *MarkdownProposalView {
	return &MarkdownProposalView{
		CodeText:        text.Truncate(item.Code, 40),
		Label:           item.Label,
		SummaryText:     text.Truncate(item.Summary, 120),
		QuantityText:    strconv.Itoa(item.Quantity),
		OwnerIDText:     item.OwnerID,
		StartsAt:        strconv.Itoa(item.StartsAt),
		Active:          fmt.Sprintf("%v", item.Active),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DescriptionText: text.Truncate(item.Description, 40),
		Threshold:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Region:          item.Region,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownProposalViews(items []*MarkdownProposal) []*MarkdownProposalView {
	views := []*MarkdownProposalView{}
	for _, item := range items {
		views = append(views, ToMarkdownProposalView(item))
	}
	return views
}

func SumMarkdownProposalView(view *MarkdownProposalView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedStartsAt) + parsedCost, nil
}

// MarkdownProposalDesk moves markdown proposals through their life cycle and keeps a journal of what it did.
type MarkdownProposalDesk struct {
	Store     MarkdownProposalStore
	Validator *MarkdownProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownProposalEngine
}

func (m *MarkdownProposalDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownProposalDesk) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown proposal %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownProposalStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (m *MarkdownProposalDesk) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown proposal %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownProposalStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (m *MarkdownProposalDesk) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown proposal %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownProposalDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownProposalDesk(store MarkdownProposalStore, clockValue clock.Clock) *MarkdownProposalDesk {
	return &MarkdownProposalDesk{
		Store:     store,
		Validator: DefaultMarkdownProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownProposalEngine(),
	}
}

func MarkdownProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MarkdownProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeMarkdownProposalCode puts a markdown proposal code in its canonical MP- form.
func NormalizeMarkdownProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MP-") {
		return clean
	}
	return fmt.Sprintf("MP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MarkdownProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
