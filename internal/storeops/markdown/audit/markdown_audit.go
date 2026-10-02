// Package audit holds the markdown audit records of storeops's markdown work, and the rules, stores, and
// calculations around them.
package audit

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

// MarkdownAuditStatus where a markdown audit is in its life cycle.
type MarkdownAuditStatus string

const (
	MarkdownAuditStatusPlanned    MarkdownAuditStatus = "planned"
	MarkdownAuditStatusScheduled  MarkdownAuditStatus = "scheduled"
	MarkdownAuditStatusInProgress MarkdownAuditStatus = "in_progress"
	MarkdownAuditStatusCompleted  MarkdownAuditStatus = "completed"
	MarkdownAuditStatusCancelled  MarkdownAuditStatus = "cancelled"
)

// MarkdownAudit is a markdown audit. Its code is unique within a tenant.
type MarkdownAudit struct {
	Code         string
	Name         string
	Locale       string
	Title        string
	Country      string
	Pinned       bool
	Budget       float64
	Cost         float64
	ReorderPoint int
	Label        string
	Status       MarkdownAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownAudit) IsTerminal() bool {
	switch m.Status {
	case MarkdownAuditStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownAudit) CanMoveTo(next MarkdownAuditStatus) bool {
	switch m.Status {
	case MarkdownAuditStatusPlanned:
		switch next {
		case MarkdownAuditStatusCancelled:
			return true
		}
		return false
	case MarkdownAuditStatusScheduled:
		return next == MarkdownAuditStatusInProgress
	case MarkdownAuditStatusInProgress:
		switch next {
		case MarkdownAuditStatusCompleted, MarkdownAuditStatusCancelled:
			return true
		}
		return false
	case MarkdownAuditStatusCompleted:
		switch next {
		case MarkdownAuditStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownAudit) MoveTo(next MarkdownAuditStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown audit %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownAudit) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Name)
}

func (m *MarkdownAudit) WeightedVolume() float64 {
	return math.Round((float64(m.ReorderPoint)+m.Budget)*100) / 100
}

func (m *MarkdownAudit) Copy() *MarkdownAudit {
	return &MarkdownAudit{
		Code:         m.Code,
		Name:         m.Name,
		Locale:       m.Locale,
		Title:        m.Title,
		Country:      m.Country,
		Pinned:       m.Pinned,
		Budget:       m.Budget,
		Cost:         m.Cost,
		ReorderPoint: m.ReorderPoint,
		Label:        m.Label,
		Status:       m.Status,
	}
}

func (m *MarkdownAudit) GroupKey() string {
	return text.Normalize(m.Locale)
}

// NewMarkdownAudit starts a markdown audit in status planned.
func NewMarkdownAudit(code string, name string) *MarkdownAudit {
	return &MarkdownAudit{
		Code:         code,
		Name:         name,
		Locale:       "",
		Title:        "",
		Country:      "",
		Pinned:       false,
		Budget:       0.0,
		Cost:         0.0,
		ReorderPoint: 0,
		Label:        "",
		Status:       MarkdownAuditStatusPlanned,
	}
}

// MarkdownAuditRule is a rule a markdown audit must pass. Check returns its problems, or none.
type MarkdownAuditRule interface {
	Check(item *MarkdownAudit) []string
}

type MarkdownAuditCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownAuditRule = (*MarkdownAuditCodeLengthRule)(nil)

func (m *MarkdownAuditCodeLengthRule) Check(item *MarkdownAudit) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownAuditRequiredNameRule struct {
	Message string
}

var _ MarkdownAuditRule = (*MarkdownAuditRequiredNameRule)(nil)

func (m *MarkdownAuditRequiredNameRule) Check(item *MarkdownAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownAuditCostRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownAuditRule = (*MarkdownAuditCostRangeRule)(nil)

func (m *MarkdownAuditCostRangeRule) Check(item *MarkdownAudit) []string {
	value := item.Cost
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, m.Max))
	}
	return problems
}

// MarkdownAuditValidator runs every rule of a markdown audit.
type MarkdownAuditValidator struct {
	Rules []MarkdownAuditRule
}

func (m *MarkdownAuditValidator) Validate(item *MarkdownAudit) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownAuditValidator) RequireValid(item *MarkdownAudit) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownAuditValidator) ValidateAll(items []*MarkdownAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownAuditValidator() *MarkdownAuditValidator {
	return &MarkdownAuditValidator{
		Rules: []MarkdownAuditRule{
			&MarkdownAuditCodeLengthRule{MaxLength: 32},
			&MarkdownAuditRequiredNameRule{Message: "markdown audit needs this field"},
			&MarkdownAuditCostRangeRule{Min: 7.5, Max: 520.3},
		},
	}
}

// MarkdownAuditStore keeps markdown audits by code.
type MarkdownAuditStore interface {
	Find(code string) (*MarkdownAudit, bool)
	Save(item *MarkdownAudit)
	Remove(code string) bool
	List() []*MarkdownAudit
}

// MemoryMarkdownAuditStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownAuditStore struct {
	Items map[string]*MarkdownAudit
	Order []string
}

var _ MarkdownAuditStore = (*MemoryMarkdownAuditStore)(nil)

func (m *MemoryMarkdownAuditStore) Find(code string) (*MarkdownAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownAuditStore) Save(item *MarkdownAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownAuditStore) Remove(code string) bool {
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

func (m *MemoryMarkdownAuditStore) List() []*MarkdownAudit {
	out := []*MarkdownAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownAuditStore() MarkdownAuditStore {
	return &MemoryMarkdownAuditStore{Items: map[string]*MarkdownAudit{}, Order: []string{}}
}

// CachedMarkdownAuditStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownAuditStore struct {
	Inner  MarkdownAuditStore
	Cache  *cache.TTLCache[*MarkdownAudit]
	Hits   int
	Misses int
}

var _ MarkdownAuditStore = (*CachedMarkdownAuditStore)(nil)

func (c *CachedMarkdownAuditStore) Find(code string) (*MarkdownAudit, bool) {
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

func (c *CachedMarkdownAuditStore) Save(item *MarkdownAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownAuditStore) List() []*MarkdownAudit {
	return c.Inner.List()
}

func NewCachedMarkdownAuditStore(inner MarkdownAuditStore, ttl int, clockValue clock.Clock) MarkdownAuditStore {
	return &CachedMarkdownAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownAuditQuery selects markdown audits. Empty fields match all.
type MarkdownAuditQuery struct {
	Locale          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (m *MarkdownAuditQuery) Matches(item *MarkdownAudit) bool {
	if m.Locale != "" && text.Normalize(item.Locale) != text.Normalize(m.Locale) {
		return false
	}
	if item.ReorderPoint < m.MinReorderPoint {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownAuditQuery) Apply(items []*MarkdownAudit) []*MarkdownAudit {
	matched := collections.Filter(items, func(candidate *MarkdownAudit) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownAudits(store MarkdownAuditStore, query *MarkdownAuditQuery) []*MarkdownAudit {
	return query.Apply(store.List())
}

// MarkdownAuditStep is one step of the markdown audit calculation.
type MarkdownAuditStep interface {
	Describe() string
	Adjust(item *MarkdownAudit, value float64) float64
}

type MarkdownAuditBudgetOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownAuditStep = (*MarkdownAuditBudgetOffsetAdjuster)(nil)

func (m *MarkdownAuditBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", m.Weight)
}

func (m *MarkdownAuditBudgetOffsetAdjuster) Adjust(item *MarkdownAudit, value float64) float64 {
	return value + item.Budget*m.Weight
}

type PercentMarkdownAuditAdjuster struct {
	Percent float64
}

var _ MarkdownAuditStep = (*PercentMarkdownAuditAdjuster)(nil)

func (p *PercentMarkdownAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownAuditAdjuster) Adjust(item *MarkdownAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumMarkdownAuditAdjuster struct {
	Minimum float64
}

var _ MarkdownAuditStep = (*MinimumMarkdownAuditAdjuster)(nil)

func (m *MinimumMarkdownAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownAuditAdjuster) Adjust(item *MarkdownAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredMarkdownAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownAuditStep = (*TieredMarkdownAuditAdjuster)(nil)

func (tmaa *TieredMarkdownAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmaa.Bounds))
}

func (tmaa *TieredMarkdownAuditAdjuster) Adjust(item *MarkdownAudit, value float64) float64 {
	for index := range len(tmaa.Bounds) {
		if value <= tmaa.Bounds[index] && index < len(tmaa.Rates) {
			return value * tmaa.Rates[index]
		}
	}
	return value
}

// MarkdownAuditEngine runs the markdown audit steps in order and keeps a trace of each.
type MarkdownAuditEngine struct {
	Steps   []MarkdownAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownAuditEngine) Evaluate(item *MarkdownAudit) float64 {
	current := item.WeightedVolume()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownAuditEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownAuditEngine) EvaluateAll(items []*MarkdownAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownAuditEngine() *MarkdownAuditEngine {
	return &MarkdownAuditEngine{
		Steps: []MarkdownAuditStep{
			&MarkdownAuditBudgetOffsetAdjuster{Weight: 0.43},
			&PercentMarkdownAuditAdjuster{Percent: -1.2},
			&MinimumMarkdownAuditAdjuster{Minimum: 37.4},
			&TieredMarkdownAuditAdjuster{
				Bounds: []float64{374.0, 3273.0, 6325.0},
				Rates:  []float64{0.82, 0.85, 1.17},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 87607.8,
	}
}

// MarkdownAuditView how screens and exports show a markdown audit.
type MarkdownAuditView struct {
	Code         string
	NameText     string
	LocaleText   string
	Title        string
	Country      string
	Pinned       string
	Budget       string
	Cost         string
	ReorderPoint string
	Label        string
	StatusLabel  string
}

func ToMarkdownAuditView(item *MarkdownAudit) *MarkdownAuditView {
	return &MarkdownAuditView{
		Code:         item.Code,
		NameText:     text.Truncate(item.Name, 80),
		LocaleText:   item.Locale,
		Title:        item.Title,
		Country:      item.Country,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Label:        text.Truncate(item.Label, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownAuditViews(items []*MarkdownAudit) []*MarkdownAuditView {
	views := []*MarkdownAuditView{}
	for _, item := range items {
		views = append(views, ToMarkdownAuditView(item))
	}
	return views
}

func SumMarkdownAuditView(view *MarkdownAuditView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedBudget + parsedCost + float64(parsedReorderPoint), nil
}

// MarkdownAuditWorkflow moves markdown audits through their life cycle and keeps a journal of what it did.
type MarkdownAuditWorkflow struct {
	Store     MarkdownAuditStore
	Validator *MarkdownAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownAuditEngine
}

func (m *MarkdownAuditWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownAuditWorkflow) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown audit %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownAuditStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *MarkdownAuditWorkflow) Retire(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown audit %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownAuditStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *MarkdownAuditWorkflow) Score(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown audit %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownAuditWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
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

func NewMarkdownAuditWorkflow(store MarkdownAuditStore, clockValue clock.Clock) *MarkdownAuditWorkflow {
	return &MarkdownAuditWorkflow{
		Store:     store,
		Validator: DefaultMarkdownAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownAuditEngine(),
	}
}

func MarkdownAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyMarkdownAudit names the band a markdown audit score falls in.
func ClassifyMarkdownAudit(score float64) string {
	if score < 6.8 {
		return "ok"
	}
	if score < 61.9 {
		return "minimal"
	}
	if score < 88.1 {
		return "watch"
	}
	return "low"
}

func MergeMarkdownAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
