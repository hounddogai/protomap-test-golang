package variance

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownThresholdStatus where a markdown threshold is in its life cycle.
type MarkdownThresholdStatus string

const (
	MarkdownThresholdStatusProposed  MarkdownThresholdStatus = "proposed"
	MarkdownThresholdStatusApproved  MarkdownThresholdStatus = "approved"
	MarkdownThresholdStatusRejected  MarkdownThresholdStatus = "rejected"
	MarkdownThresholdStatusWithdrawn MarkdownThresholdStatus = "withdrawn"
)

// MarkdownThreshold is the record of a markdown threshold and its current status.
type MarkdownThreshold struct {
	Code       string
	Label      string
	PromoCode  string
	BasketSize int
	Retries    int
	Status     MarkdownThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownThreshold) IsTerminal() bool {
	switch m.Status {
	case MarkdownThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (m *MarkdownThreshold) CanMoveTo(next MarkdownThresholdStatus) bool {
	switch m.Status {
	case MarkdownThresholdStatusProposed:
		switch next {
		case MarkdownThresholdStatusWithdrawn:
			return true
		}
		return false
	case MarkdownThresholdStatusApproved:
		switch next {
		case MarkdownThresholdStatusWithdrawn:
			return true
		}
		return false
	case MarkdownThresholdStatusRejected:
		return next == MarkdownThresholdStatusWithdrawn
	}
	return false
}

func (m *MarkdownThreshold) MoveTo(next MarkdownThresholdStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown threshold %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "markdown threshold", m.Code)
}

func (m *MarkdownThreshold) NetLoad() float64 {
	return math.Round(float64(m.Retries)*float64(m.BasketSize)*100) / 100
}

func (m *MarkdownThreshold) Copy() *MarkdownThreshold {
	return &MarkdownThreshold{
		Code:       m.Code,
		Label:      m.Label,
		PromoCode:  m.PromoCode,
		BasketSize: m.BasketSize,
		Retries:    m.Retries,
		Status:     m.Status,
	}
}

func (m *MarkdownThreshold) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewMarkdownThreshold starts a markdown threshold in status proposed.
func NewMarkdownThreshold(code string, label string) *MarkdownThreshold {
	return &MarkdownThreshold{
		Code:       code,
		Label:      label,
		PromoCode:  "",
		BasketSize: 0,
		Retries:    0,
		Status:     MarkdownThresholdStatusProposed,
	}
}

// MarkdownThresholdRule is a rule a markdown threshold must pass. Check returns its problems, or none.
type MarkdownThresholdRule interface {
	Check(item *MarkdownThreshold) []string
}

type MarkdownThresholdCodePrefixRule struct {
	Prefix string
}

var _ MarkdownThresholdRule = (*MarkdownThresholdCodePrefixRule)(nil)

func (m *MarkdownThresholdCodePrefixRule) Check(item *MarkdownThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownThresholdRequiredCodeRule struct {
	Message string
}

var _ MarkdownThresholdRule = (*MarkdownThresholdRequiredCodeRule)(nil)

func (m *MarkdownThresholdRequiredCodeRule) Check(item *MarkdownThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownThresholdRequiredLabelRule struct {
	Message string
}

var _ MarkdownThresholdRule = (*MarkdownThresholdRequiredLabelRule)(nil)

func (m *MarkdownThresholdRequiredLabelRule) Check(item *MarkdownThreshold) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownThresholdRetriesRangeRule struct {
	Min int
	Max int
}

var _ MarkdownThresholdRule = (*MarkdownThresholdRetriesRangeRule)(nil)

func (m *MarkdownThresholdRetriesRangeRule) Check(item *MarkdownThreshold) []string {
	value := item.Retries
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownThresholdLabelLengthRule struct {
	MaxLength int
}

var _ MarkdownThresholdRule = (*MarkdownThresholdLabelLengthRule)(nil)

func (m *MarkdownThresholdLabelLengthRule) Check(item *MarkdownThreshold) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownThresholdValidator runs every rule of a markdown threshold.
type MarkdownThresholdValidator struct {
	Rules []MarkdownThresholdRule
}

func (m *MarkdownThresholdValidator) Validate(item *MarkdownThreshold) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownThresholdValidator) RequireValid(item *MarkdownThreshold) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownThresholdValidator) ValidateAll(items []*MarkdownThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownThresholdValidator() *MarkdownThresholdValidator {
	return &MarkdownThresholdValidator{
		Rules: []MarkdownThresholdRule{
			&MarkdownThresholdCodePrefixRule{Prefix: "Q"},
			&MarkdownThresholdRequiredCodeRule{Message: "markdown threshold needs this field"},
			&MarkdownThresholdRequiredLabelRule{Message: "markdown threshold needs this field"},
			&MarkdownThresholdRetriesRangeRule{Min: 16, Max: 32},
			&MarkdownThresholdLabelLengthRule{MaxLength: 3600},
		},
	}
}

// MarkdownThresholdStore keeps markdown thresholds by code.
type MarkdownThresholdStore interface {
	Find(code string) (*MarkdownThreshold, bool)
	Save(item *MarkdownThreshold)
	Remove(code string) bool
	List() []*MarkdownThreshold
}

// MemoryMarkdownThresholdStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownThresholdStore struct {
	Items map[string]*MarkdownThreshold
	Order []string
}

var _ MarkdownThresholdStore = (*MemoryMarkdownThresholdStore)(nil)

func (m *MemoryMarkdownThresholdStore) Find(code string) (*MarkdownThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownThresholdStore) Save(item *MarkdownThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownThresholdStore) Remove(code string) bool {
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

func (m *MemoryMarkdownThresholdStore) List() []*MarkdownThreshold {
	out := []*MarkdownThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownThresholdStore() MarkdownThresholdStore {
	return &MemoryMarkdownThresholdStore{Items: map[string]*MarkdownThreshold{}, Order: []string{}}
}

// CachedMarkdownThresholdStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownThresholdStore struct {
	Inner  MarkdownThresholdStore
	Cache  *cache.TTLCache[*MarkdownThreshold]
	Hits   int
	Misses int
}

var _ MarkdownThresholdStore = (*CachedMarkdownThresholdStore)(nil)

func (c *CachedMarkdownThresholdStore) Find(code string) (*MarkdownThreshold, bool) {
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

func (c *CachedMarkdownThresholdStore) Save(item *MarkdownThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownThresholdStore) List() []*MarkdownThreshold {
	return c.Inner.List()
}

func NewCachedMarkdownThresholdStore(inner MarkdownThresholdStore, ttl int, clockValue clock.Clock) MarkdownThresholdStore {
	return &CachedMarkdownThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownThresholdQuery selects markdown thresholds. Empty fields match all.
type MarkdownThresholdQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (m *MarkdownThresholdQuery) Matches(item *MarkdownThreshold) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Retries < m.MinRetries {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownThresholdQuery) Apply(items []*MarkdownThreshold) []*MarkdownThreshold {
	matched := collections.Filter(items, func(candidate *MarkdownThreshold) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownThresholds(store MarkdownThresholdStore, query *MarkdownThresholdQuery) []*MarkdownThreshold {
	return query.Apply(store.List())
}

// MarkdownThresholdStep is one step of the markdown threshold calculation.
type MarkdownThresholdStep interface {
	Describe() string
	Adjust(item *MarkdownThreshold, value float64) float64
}

type TieredMarkdownThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownThresholdStep = (*TieredMarkdownThresholdAdjuster)(nil)

func (tmta *TieredMarkdownThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmta.Bounds))
}

func (tmta *TieredMarkdownThresholdAdjuster) Adjust(item *MarkdownThreshold, value float64) float64 {
	for index := range len(tmta.Bounds) {
		if value <= tmta.Bounds[index] && index < len(tmta.Rates) {
			return value * tmta.Rates[index]
		}
	}
	return value
}

type PercentMarkdownThresholdAdjuster struct {
	Percent float64
}

var _ MarkdownThresholdStep = (*PercentMarkdownThresholdAdjuster)(nil)

func (p *PercentMarkdownThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownThresholdAdjuster) Adjust(item *MarkdownThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelMarkdownThresholdAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownThresholdStep = (*LabelMarkdownThresholdAdjuster)(nil)

func (l *LabelMarkdownThresholdAdjuster) Describe() string {
	return "by label"
}

func (l *LabelMarkdownThresholdAdjuster) Adjust(item *MarkdownThreshold, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumMarkdownThresholdAdjuster struct {
	Minimum float64
}

var _ MarkdownThresholdStep = (*MinimumMarkdownThresholdAdjuster)(nil)

func (m *MinimumMarkdownThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownThresholdAdjuster) Adjust(item *MarkdownThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedMarkdownThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownThresholdStep = (*FlaggedMarkdownThresholdAdjuster)(nil)

func (f *FlaggedMarkdownThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownThresholdAdjuster) Adjust(item *MarkdownThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// MarkdownThresholdEngine runs the markdown threshold steps in order and keeps a trace of each.
type MarkdownThresholdEngine struct {
	Steps   []MarkdownThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownThresholdEngine) Evaluate(item *MarkdownThreshold) float64 {
	current := item.NetLoad()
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

func (m *MarkdownThresholdEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownThresholdEngine) EvaluateAll(items []*MarkdownThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownThresholdEngine(flagsValue *flags.Registry) *MarkdownThresholdEngine {
	return &MarkdownThresholdEngine{
		Steps: []MarkdownThresholdStep{
			&TieredMarkdownThresholdAdjuster{
				Bounds: []float64{33.0, 2507.0, 4802.0},
				Rates:  []float64{0.93, 0.88, 1.04},
			},
			&PercentMarkdownThresholdAdjuster{Percent: 1.5},
			&LabelMarkdownThresholdAdjuster{Factors: map[string]float64{"north": 1.34}},
			&MinimumMarkdownThresholdAdjuster{Minimum: 41.1},
			&FlaggedMarkdownThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "markdown-threshold-manual",
				Percent: -3.1,
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 83914.9,
	}
}

// MarkdownThresholdView how screens and exports show a markdown threshold.
type MarkdownThresholdView struct {
	Code          string
	Label         string
	PromoCodeText string
	BasketSize    string
	Retries       string
	StatusLabel   string
}

func ToMarkdownThresholdView(item *MarkdownThreshold) *MarkdownThresholdView {
	return &MarkdownThresholdView{
		Code:          text.Truncate(item.Code, 80),
		Label:         text.Truncate(item.Label, 64),
		PromoCodeText: item.PromoCode,
		BasketSize:    strconv.Itoa(item.BasketSize),
		Retries:       strconv.Itoa(item.Retries),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownThresholdViews(items []*MarkdownThreshold) []*MarkdownThresholdView {
	views := []*MarkdownThresholdView{}
	for _, item := range items {
		views = append(views, ToMarkdownThresholdView(item))
	}
	return views
}

func SumMarkdownThresholdView(view *MarkdownThresholdView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedRetries), nil
}

// MarkdownThresholdReport totals of markdown thresholds by label.
type MarkdownThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownThresholdReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownThresholdReport(title string, items []*MarkdownThreshold, clockValue clock.Clock) *MarkdownThresholdReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &MarkdownThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// MarkdownThresholdDesk moves markdown thresholds through their life cycle and keeps a journal of what it
// did.
type MarkdownThresholdDesk struct {
	Store     MarkdownThresholdStore
	Validator *MarkdownThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownThresholdEngine
}

func (m *MarkdownThresholdDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownThresholdDesk) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown threshold %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownThresholdStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *MarkdownThresholdDesk) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown threshold %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownThresholdStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *MarkdownThresholdDesk) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown threshold %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownThresholdDesk) Sweep(cutoff int) int {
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

func NewMarkdownThresholdDesk(store MarkdownThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownThresholdDesk {
	return &MarkdownThresholdDesk{
		Store:     store,
		Validator: DefaultMarkdownThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownThresholdEngine(flagsValue),
	}
}

func MarkdownThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MarkdownThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MarkdownThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeMarkdownThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
