package variance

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

// MarkdownSummaryStatus where a markdown summary is in its life cycle.
type MarkdownSummaryStatus string

const (
	MarkdownSummaryStatusProposed  MarkdownSummaryStatus = "proposed"
	MarkdownSummaryStatusApproved  MarkdownSummaryStatus = "approved"
	MarkdownSummaryStatusRejected  MarkdownSummaryStatus = "rejected"
	MarkdownSummaryStatusWithdrawn MarkdownSummaryStatus = "withdrawn"
)

// MarkdownSummary is a markdown summary. Its code is unique within a tenant.
type MarkdownSummary struct {
	Code       string
	Label      string
	WindowDays int
	Name       string
	CreatedAt  int
	Version    int
	BatchSize  int
	Status     MarkdownSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownSummary) IsTerminal() bool {
	switch m.Status {
	case MarkdownSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (m *MarkdownSummary) CanMoveTo(next MarkdownSummaryStatus) bool {
	switch m.Status {
	case MarkdownSummaryStatusProposed:
		return next == MarkdownSummaryStatusApproved
	case MarkdownSummaryStatusApproved:
		return next == MarkdownSummaryStatusRejected
	case MarkdownSummaryStatusRejected:
		return next == MarkdownSummaryStatusWithdrawn
	}
	return false
}

func (m *MarkdownSummary) MoveTo(next MarkdownSummaryStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown summary %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.CreatedAt = int(time.Now().Unix())
	m.Version += 1
	return nil
}

func (m *MarkdownSummary) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Label)
}

func (m *MarkdownSummary) WeightedLoad() float64 {
	return math.Round((float64(m.Version)-float64(m.CreatedAt))*100) / 100
}

func (m *MarkdownSummary) Copy() *MarkdownSummary {
	return &MarkdownSummary{
		Code:       m.Code,
		Label:      m.Label,
		WindowDays: m.WindowDays,
		Name:       m.Name,
		CreatedAt:  m.CreatedAt,
		Version:    m.Version,
		BatchSize:  m.BatchSize,
		Status:     m.Status,
	}
}

func (m *MarkdownSummary) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewMarkdownSummary starts a markdown summary in status proposed.
func NewMarkdownSummary(code string, label string) *MarkdownSummary {
	return &MarkdownSummary{
		Code:       code,
		Label:      label,
		WindowDays: 0,
		Name:       "",
		CreatedAt:  0,
		Version:    0,
		BatchSize:  0,
		Status:     MarkdownSummaryStatusProposed,
	}
}

// MarkdownSummaryRule is a rule a markdown summary must pass. Check returns its problems, or none.
type MarkdownSummaryRule interface {
	Check(item *MarkdownSummary) []string
}

type MarkdownSummaryVersionRangeRule struct {
	Min int
	Max int
}

var _ MarkdownSummaryRule = (*MarkdownSummaryVersionRangeRule)(nil)

func (m *MarkdownSummaryVersionRangeRule) Check(item *MarkdownSummary) []string {
	value := item.Version
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownSummaryRequiredNameRule struct {
	Message string
}

var _ MarkdownSummaryRule = (*MarkdownSummaryRequiredNameRule)(nil)

func (m *MarkdownSummaryRequiredNameRule) Check(item *MarkdownSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownSummaryRequiredCodeRule struct {
	Message string
}

var _ MarkdownSummaryRule = (*MarkdownSummaryRequiredCodeRule)(nil)

func (m *MarkdownSummaryRequiredCodeRule) Check(item *MarkdownSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownSummaryValidator runs every rule of a markdown summary.
type MarkdownSummaryValidator struct {
	Rules []MarkdownSummaryRule
}

func (m *MarkdownSummaryValidator) Validate(item *MarkdownSummary) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownSummaryValidator) RequireValid(item *MarkdownSummary) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownSummaryValidator) ValidateAll(items []*MarkdownSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownSummaryValidator() *MarkdownSummaryValidator {
	return &MarkdownSummaryValidator{
		Rules: []MarkdownSummaryRule{
			&MarkdownSummaryVersionRangeRule{Min: 120, Max: 1000},
			&MarkdownSummaryRequiredNameRule{Message: "markdown summary needs this field"},
			&MarkdownSummaryRequiredCodeRule{Message: "markdown summary needs an entry"},
		},
	}
}

// MarkdownSummaryStore keeps markdown summaries by code.
type MarkdownSummaryStore interface {
	Find(code string) (*MarkdownSummary, bool)
	Save(item *MarkdownSummary)
	Remove(code string) bool
	List() []*MarkdownSummary
}

// MemoryMarkdownSummaryStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownSummaryStore struct {
	Items map[string]*MarkdownSummary
	Order []string
}

var _ MarkdownSummaryStore = (*MemoryMarkdownSummaryStore)(nil)

func (m *MemoryMarkdownSummaryStore) Find(code string) (*MarkdownSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownSummaryStore) Save(item *MarkdownSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownSummaryStore) Remove(code string) bool {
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

func (m *MemoryMarkdownSummaryStore) List() []*MarkdownSummary {
	out := []*MarkdownSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownSummaryStore() MarkdownSummaryStore {
	return &MemoryMarkdownSummaryStore{Items: map[string]*MarkdownSummary{}, Order: []string{}}
}

// CachedMarkdownSummaryStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownSummaryStore struct {
	Inner  MarkdownSummaryStore
	Cache  *cache.TTLCache[*MarkdownSummary]
	Hits   int
	Misses int
}

var _ MarkdownSummaryStore = (*CachedMarkdownSummaryStore)(nil)

func (c *CachedMarkdownSummaryStore) Find(code string) (*MarkdownSummary, bool) {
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

func (c *CachedMarkdownSummaryStore) Save(item *MarkdownSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownSummaryStore) List() []*MarkdownSummary {
	return c.Inner.List()
}

func NewCachedMarkdownSummaryStore(inner MarkdownSummaryStore, ttl int, clockValue clock.Clock) MarkdownSummaryStore {
	return &CachedMarkdownSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownSummaryQuery selects markdown summaries. Empty fields match all.
type MarkdownSummaryQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (m *MarkdownSummaryQuery) Matches(item *MarkdownSummary) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Version < m.MinVersion {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownSummaryQuery) Apply(items []*MarkdownSummary) []*MarkdownSummary {
	matched := collections.Filter(items, func(candidate *MarkdownSummary) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownSummaries(store MarkdownSummaryStore, query *MarkdownSummaryQuery) []*MarkdownSummary {
	return query.Apply(store.List())
}

// MarkdownSummaryStep is one step of the markdown summary calculation.
type MarkdownSummaryStep interface {
	Describe() string
	Adjust(item *MarkdownSummary, value float64) float64
}

type CapMarkdownSummaryAdjuster struct {
	Cap float64
}

var _ MarkdownSummaryStep = (*CapMarkdownSummaryAdjuster)(nil)

func (c *CapMarkdownSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownSummaryAdjuster) Adjust(item *MarkdownSummary, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingMarkdownSummaryAdjuster struct {
	Step float64
}

var _ MarkdownSummaryStep = (*RoundingMarkdownSummaryAdjuster)(nil)

func (r *RoundingMarkdownSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownSummaryAdjuster) Adjust(item *MarkdownSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentMarkdownSummaryAdjuster struct {
	Percent float64
}

var _ MarkdownSummaryStep = (*PercentMarkdownSummaryAdjuster)(nil)

func (p *PercentMarkdownSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownSummaryAdjuster) Adjust(item *MarkdownSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// MarkdownSummaryEngine runs the markdown summary steps in order and keeps a trace of each.
type MarkdownSummaryEngine struct {
	Steps   []MarkdownSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownSummaryEngine) Price(item *MarkdownSummary) float64 {
	current := item.WeightedLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownSummaryEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownSummaryEngine) EvaluateAll(items []*MarkdownSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultMarkdownSummaryEngine() *MarkdownSummaryEngine {
	return &MarkdownSummaryEngine{
		Steps: []MarkdownSummaryStep{
			&CapMarkdownSummaryAdjuster{Cap: 26459.0},
			&RoundingMarkdownSummaryAdjuster{Step: 0.05},
			&PercentMarkdownSummaryAdjuster{Percent: -13.9},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 48288.9,
	}
}

// MarkdownSummaryView how screens and exports show a markdown summary.
type MarkdownSummaryView struct {
	CodeText       string
	Label          string
	WindowDaysText string
	Name           string
	CreatedAt      string
	Version        string
	BatchSize      string
	StatusLabel    string
}

func ToMarkdownSummaryView(item *MarkdownSummary) *MarkdownSummaryView {
	return &MarkdownSummaryView{
		CodeText:       item.Code,
		Label:          text.Truncate(item.Label, 120),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Name:           item.Name,
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		Version:        strconv.Itoa(item.Version),
		BatchSize:      strconv.Itoa(item.BatchSize),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownSummaryViews(items []*MarkdownSummary) []*MarkdownSummaryView {
	views := []*MarkdownSummaryView{}
	for _, item := range items {
		views = append(views, ToMarkdownSummaryView(item))
	}
	return views
}

func SumMarkdownSummaryView(view *MarkdownSummaryView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedCreatedAt) + float64(parsedVersion), nil
}

// MarkdownSummaryService moves markdown summaries through their life cycle and keeps a journal of what it
// did.
type MarkdownSummaryService struct {
	Store     MarkdownSummaryStore
	Validator *MarkdownSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownSummaryEngine
}

func (m *MarkdownSummaryService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownSummaryService) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown summary %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownSummaryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *MarkdownSummaryService) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown summary %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownSummaryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *MarkdownSummaryService) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown summary %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownSummaryService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewMarkdownSummaryService(store MarkdownSummaryStore, clockValue clock.Clock) *MarkdownSummaryService {
	return &MarkdownSummaryService{
		Store:     store,
		Validator: DefaultMarkdownSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownSummaryEngine(),
	}
}

func MergeMarkdownSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyMarkdownSummary names the band a markdown summary score falls in.
func ClassifyMarkdownSummary(score float64) string {
	if score < 7.2 {
		return "ok"
	}
	if score < 30.3 {
		return "watch"
	}
	return "high"
}

// MarkdownSummaryBudgetFit counts how many amounts fit in a budget of 17606.0, in order.
func MarkdownSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17606.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
