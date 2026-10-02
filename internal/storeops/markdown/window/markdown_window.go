// Package window holds the markdown window records of storeops's markdown work, and the rules, stores, and
// calculations around them.
package window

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

// MarkdownWindowStatus where a markdown window is in its life cycle.
type MarkdownWindowStatus string

const (
	MarkdownWindowStatusProposed  MarkdownWindowStatus = "proposed"
	MarkdownWindowStatusApproved  MarkdownWindowStatus = "approved"
	MarkdownWindowStatusRejected  MarkdownWindowStatus = "rejected"
	MarkdownWindowStatusWithdrawn MarkdownWindowStatus = "withdrawn"
)

// MarkdownWindow is a markdown window as the markdown team keeps it.
type MarkdownWindow struct {
	Code        string
	Title       string
	Limit       int
	Maximum     float64
	Attempts    int
	ExternalRef string
	Timezone    string
	Unit        string
	Pinned      bool
	Status      MarkdownWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownWindow) IsTerminal() bool {
	switch m.Status {
	case MarkdownWindowStatusWithdrawn:
		return true
	}
	return false
}

func (m *MarkdownWindow) CanMoveTo(next MarkdownWindowStatus) bool {
	switch m.Status {
	case MarkdownWindowStatusProposed:
		switch next {
		case MarkdownWindowStatusApproved:
			return true
		}
		return false
	case MarkdownWindowStatusApproved:
		return next == MarkdownWindowStatusWithdrawn
	case MarkdownWindowStatusRejected:
		switch next {
		case MarkdownWindowStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownWindow) MoveTo(next MarkdownWindowStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown window %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownWindow) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Title)
}

func (m *MarkdownWindow) NetVolume() float64 {
	return math.Round((float64(m.Attempts)-m.Maximum)*100) / 100
}

func (m *MarkdownWindow) Copy() *MarkdownWindow {
	return &MarkdownWindow{
		Code:        m.Code,
		Title:       m.Title,
		Limit:       m.Limit,
		Maximum:     m.Maximum,
		Attempts:    m.Attempts,
		ExternalRef: m.ExternalRef,
		Timezone:    m.Timezone,
		Unit:        m.Unit,
		Pinned:      m.Pinned,
		Status:      m.Status,
	}
}

func (m *MarkdownWindow) GroupKey() string {
	return text.Normalize(m.Unit)
}

// NewMarkdownWindow starts a markdown window in status proposed.
func NewMarkdownWindow(code string, title string) *MarkdownWindow {
	return &MarkdownWindow{
		Code:        code,
		Title:       title,
		Limit:       0,
		Maximum:     0.0,
		Attempts:    0,
		ExternalRef: "",
		Timezone:    "",
		Unit:        "",
		Pinned:      false,
		Status:      MarkdownWindowStatusProposed,
	}
}

// MarkdownWindowRule is a rule a markdown window must pass. Check returns its problems, or none.
type MarkdownWindowRule interface {
	Check(item *MarkdownWindow) []string
}

type MarkdownWindowLimitRangeRule struct {
	Min int
	Max int
}

var _ MarkdownWindowRule = (*MarkdownWindowLimitRangeRule)(nil)

func (m *MarkdownWindowLimitRangeRule) Check(item *MarkdownWindow) []string {
	value := item.Limit
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownWindowTimezoneLengthRule struct {
	MaxLength int
}

var _ MarkdownWindowRule = (*MarkdownWindowTimezoneLengthRule)(nil)

func (m *MarkdownWindowTimezoneLengthRule) Check(item *MarkdownWindow) []string {
	size := len(item.Timezone)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownWindowRequiredTimezoneRule struct {
	Message string
}

var _ MarkdownWindowRule = (*MarkdownWindowRequiredTimezoneRule)(nil)

func (m *MarkdownWindowRequiredTimezoneRule) Check(item *MarkdownWindow) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownWindowExternalRefLengthRule struct {
	MaxLength int
}

var _ MarkdownWindowRule = (*MarkdownWindowExternalRefLengthRule)(nil)

func (m *MarkdownWindowExternalRefLengthRule) Check(item *MarkdownWindow) []string {
	size := len(item.ExternalRef)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownWindowValidator runs every rule of a markdown window.
type MarkdownWindowValidator struct {
	Rules []MarkdownWindowRule
}

func (m *MarkdownWindowValidator) Validate(item *MarkdownWindow) []string {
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

func (m *MarkdownWindowValidator) RequireValid(item *MarkdownWindow) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownWindowValidator) ValidateAll(items []*MarkdownWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownWindowValidator() *MarkdownWindowValidator {
	return &MarkdownWindowValidator{
		Rules: []MarkdownWindowRule{
			&MarkdownWindowLimitRangeRule{Min: 64, Max: 64},
			&MarkdownWindowTimezoneLengthRule{MaxLength: 64},
			&MarkdownWindowRequiredTimezoneRule{Message: "markdown window needs a value"},
			&MarkdownWindowExternalRefLengthRule{MaxLength: 120},
		},
	}
}

// MarkdownWindowStore keeps markdown windows by code.
type MarkdownWindowStore interface {
	Find(code string) (*MarkdownWindow, bool)
	Save(item *MarkdownWindow)
	Remove(code string) bool
	List() []*MarkdownWindow
}

// MemoryMarkdownWindowStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownWindowStore struct {
	Items map[string]*MarkdownWindow
	Order []string
}

var _ MarkdownWindowStore = (*MemoryMarkdownWindowStore)(nil)

func (m *MemoryMarkdownWindowStore) Find(code string) (*MarkdownWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownWindowStore) Save(item *MarkdownWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownWindowStore) Remove(code string) bool {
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

func (m *MemoryMarkdownWindowStore) List() []*MarkdownWindow {
	out := []*MarkdownWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownWindowStore() MarkdownWindowStore {
	return &MemoryMarkdownWindowStore{Items: map[string]*MarkdownWindow{}, Order: []string{}}
}

// CachedMarkdownWindowStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownWindowStore struct {
	Inner  MarkdownWindowStore
	Cache  *cache.TTLCache[*MarkdownWindow]
	Hits   int
	Misses int
}

var _ MarkdownWindowStore = (*CachedMarkdownWindowStore)(nil)

func (c *CachedMarkdownWindowStore) Find(code string) (*MarkdownWindow, bool) {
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

func (c *CachedMarkdownWindowStore) Save(item *MarkdownWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownWindowStore) List() []*MarkdownWindow {
	return c.Inner.List()
}

func NewCachedMarkdownWindowStore(inner MarkdownWindowStore, ttl int, clockValue clock.Clock) MarkdownWindowStore {
	return &CachedMarkdownWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownWindowQuery selects markdown windows. Empty fields match all.
type MarkdownWindowQuery struct {
	Unit       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (m *MarkdownWindowQuery) Matches(item *MarkdownWindow) bool {
	if m.Unit != "" && text.Normalize(item.Unit) != text.Normalize(m.Unit) {
		return false
	}
	if item.Maximum < m.MinMaximum {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownWindowQuery) Apply(items []*MarkdownWindow) []*MarkdownWindow {
	matched := collections.Filter(items, func(candidate *MarkdownWindow) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownWindows(store MarkdownWindowStore, query *MarkdownWindowQuery) []*MarkdownWindow {
	return query.Apply(store.List())
}

// MarkdownWindowStep is one step of the markdown window calculation.
type MarkdownWindowStep interface {
	Describe() string
	Adjust(item *MarkdownWindow, value float64) float64
}

type MarkdownWindowAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownWindowStep = (*MarkdownWindowAttemptsOffsetAdjuster)(nil)

func (m *MarkdownWindowAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", m.Weight)
}

func (m *MarkdownWindowAttemptsOffsetAdjuster) Adjust(item *MarkdownWindow, value float64) float64 {
	return value + float64(item.Attempts)*m.Weight
}

type PercentMarkdownWindowAdjuster struct {
	Percent float64
}

var _ MarkdownWindowStep = (*PercentMarkdownWindowAdjuster)(nil)

func (p *PercentMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownWindowAdjuster) Adjust(item *MarkdownWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredMarkdownWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownWindowStep = (*TieredMarkdownWindowAdjuster)(nil)

func (tmwa *TieredMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmwa.Bounds))
}

func (tmwa *TieredMarkdownWindowAdjuster) Adjust(item *MarkdownWindow, value float64) float64 {
	for index := range len(tmwa.Bounds) {
		if value <= tmwa.Bounds[index] && index < len(tmwa.Rates) {
			return value * tmwa.Rates[index]
		}
	}
	return value
}

type UnitMarkdownWindowAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownWindowStep = (*UnitMarkdownWindowAdjuster)(nil)

func (u *UnitMarkdownWindowAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitMarkdownWindowAdjuster) Adjust(item *MarkdownWindow, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapMarkdownWindowAdjuster struct {
	Cap float64
}

var _ MarkdownWindowStep = (*CapMarkdownWindowAdjuster)(nil)

func (c *CapMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownWindowAdjuster) Adjust(item *MarkdownWindow, value float64) float64 {
	return min(value, c.Cap)
}

// MarkdownWindowEngine runs the markdown window steps in order and keeps a trace of each.
type MarkdownWindowEngine struct {
	Steps   []MarkdownWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownWindowEngine) Price(item *MarkdownWindow) float64 {
	current := item.NetVolume()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownWindowEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownWindowEngine) EvaluateAll(items []*MarkdownWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultMarkdownWindowEngine() *MarkdownWindowEngine {
	return &MarkdownWindowEngine{
		Steps: []MarkdownWindowStep{
			&MarkdownWindowAttemptsOffsetAdjuster{Weight: 0.22},
			&PercentMarkdownWindowAdjuster{Percent: 24.7},
			&TieredMarkdownWindowAdjuster{Bounds: []float64{1394.0, 1989.0}, Rates: []float64{0.95, 0.94}},
			&UnitMarkdownWindowAdjuster{Factors: map[string]float64{"west": 1.13}},
			&CapMarkdownWindowAdjuster{Cap: 15412.0},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 16732.1,
	}
}

// MarkdownWindowView how screens and exports show a markdown window.
type MarkdownWindowView struct {
	CodeText    string
	Title       string
	Limit       string
	Maximum     string
	Attempts    string
	ExternalRef string
	Timezone    string
	UnitText    string
	PinnedText  string
	StatusLabel string
}

func ToMarkdownWindowView(item *MarkdownWindow) *MarkdownWindowView {
	return &MarkdownWindowView{
		CodeText:    text.Truncate(item.Code, 64),
		Title:       text.Truncate(item.Title, 64),
		Limit:       strconv.Itoa(item.Limit),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		ExternalRef: text.Truncate(item.ExternalRef, 120),
		Timezone:    item.Timezone,
		UnitText:    item.Unit,
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownWindowViews(items []*MarkdownWindow) []*MarkdownWindowView {
	views := []*MarkdownWindowView{}
	for _, item := range items {
		views = append(views, ToMarkdownWindowView(item))
	}
	return views
}

func SumMarkdownWindowView(view *MarkdownWindowView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedLimit) + parsedMaximum + float64(parsedAttempts), nil
}

// MarkdownWindowService moves markdown windows through their life cycle and keeps a journal of what it did.
type MarkdownWindowService struct {
	Store     MarkdownWindowStore
	Validator *MarkdownWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownWindowEngine
}

func (m *MarkdownWindowService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownWindowService) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown window %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownWindowStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *MarkdownWindowService) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown window %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownWindowStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *MarkdownWindowService) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown window %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownWindowService) Sweep(cutoff int) int {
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

func NewMarkdownWindowService(store MarkdownWindowStore, clockValue clock.Clock) *MarkdownWindowService {
	return &MarkdownWindowService{
		Store:     store,
		Validator: DefaultMarkdownWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownWindowEngine(),
	}
}

func MarkdownWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MarkdownWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeMarkdownWindowCode puts a markdown window code in its canonical MW- form.
func NormalizeMarkdownWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MW-") {
		return clean
	}
	return fmt.Sprintf("MW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeMarkdownWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
