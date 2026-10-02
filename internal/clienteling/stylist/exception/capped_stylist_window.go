package exception

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedStylistWindowStatus where a capped stylist window is in its life cycle.
type CappedStylistWindowStatus string

const (
	CappedStylistWindowStatusRequested CappedStylistWindowStatus = "requested"
	CappedStylistWindowStatusGranted   CappedStylistWindowStatus = "granted"
	CappedStylistWindowStatusRevoked   CappedStylistWindowStatus = "revoked"
	CappedStylistWindowStatusExpired   CappedStylistWindowStatus = "expired"
)

// CappedStylistWindow is a capped stylist window. Its code is unique within a tenant.
type CappedStylistWindow struct {
	Code         string
	Name         string
	OwnerID      string
	Margin       float64
	EndsAt       int
	Visible      bool
	Attributes   map[string]string
	Category     string
	ContactEmail string
	Version      int
	Status       CappedStylistWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedStylistWindow) IsTerminal() bool {
	switch c.Status {
	case CappedStylistWindowStatusExpired:
		return true
	}
	return false
}

func (c *CappedStylistWindow) CanMoveTo(next CappedStylistWindowStatus) bool {
	switch c.Status {
	case CappedStylistWindowStatusRequested:
		switch next {
		case CappedStylistWindowStatusRevoked, CappedStylistWindowStatusExpired:
			return true
		}
		return false
	case CappedStylistWindowStatusGranted:
		return next == CappedStylistWindowStatusRevoked || next == CappedStylistWindowStatusExpired
	case CappedStylistWindowStatusRevoked:
		return next == CappedStylistWindowStatusExpired
	}
	return false
}

func (c *CappedStylistWindow) MoveTo(next CappedStylistWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped stylist window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	c.Version += 1
	return nil
}

func (c *CappedStylistWindow) Label() string {
	return fmt.Sprintf("%v %v", "capped stylist window", c.Code)
}

func (c *CappedStylistWindow) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CappedStylistWindow) EffectiveValue() float64 {
	return math.Round(float64(c.EndsAt)*c.Margin*100) / 100
}

func (c *CappedStylistWindow) Copy() *CappedStylistWindow {
	return &CappedStylistWindow{
		Code:         c.Code,
		Name:         c.Name,
		OwnerID:      c.OwnerID,
		Margin:       c.Margin,
		EndsAt:       c.EndsAt,
		Visible:      c.Visible,
		Attributes:   c.Attributes,
		Category:     c.Category,
		ContactEmail: c.ContactEmail,
		Version:      c.Version,
		Status:       c.Status,
	}
}

func (c *CappedStylistWindow) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCappedStylistWindow starts a capped stylist window in status requested.
func NewCappedStylistWindow(code string, name string) *CappedStylistWindow {
	return &CappedStylistWindow{
		Code:         code,
		Name:         name,
		OwnerID:      "",
		Margin:       0.0,
		EndsAt:       0,
		Visible:      false,
		Attributes:   map[string]string{},
		Category:     "",
		ContactEmail: "",
		Version:      0,
		Status:       CappedStylistWindowStatusRequested,
	}
}

// CappedStylistWindowRule is a rule a capped stylist window must pass. Check returns its problems, or none.
type CappedStylistWindowRule interface {
	Check(item *CappedStylistWindow) []string
}

type CappedStylistWindowVisibleGuardRule struct {
	Limit float64
}

var _ CappedStylistWindowRule = (*CappedStylistWindowVisibleGuardRule)(nil)

func (c *CappedStylistWindowVisibleGuardRule) Check(item *CappedStylistWindow) []string {
	if item.Visible && item.Margin > c.Limit {
		return []string{fmt.Sprintf("margin %v exceeds %v while visible", item.Margin, c.Limit)}
	}
	return []string{}
}

type CappedStylistWindowNameLengthRule struct {
	MaxLength int
}

var _ CappedStylistWindowRule = (*CappedStylistWindowNameLengthRule)(nil)

func (c *CappedStylistWindowNameLengthRule) Check(item *CappedStylistWindow) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedStylistWindowMarginRangeRule struct {
	Min float64
	Max float64
}

var _ CappedStylistWindowRule = (*CappedStylistWindowMarginRangeRule)(nil)

func (c *CappedStylistWindowMarginRangeRule) Check(item *CappedStylistWindow) []string {
	value := item.Margin
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, c.Max))
	}
	return problems
}

// CappedStylistWindowValidator runs every rule of a capped stylist window.
type CappedStylistWindowValidator struct {
	Rules []CappedStylistWindowRule
}

func (c *CappedStylistWindowValidator) Validate(item *CappedStylistWindow) []string {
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

func (c *CappedStylistWindowValidator) RequireValid(item *CappedStylistWindow) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedStylistWindowValidator) ValidateAll(items []*CappedStylistWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedStylistWindowValidator() *CappedStylistWindowValidator {
	return &CappedStylistWindowValidator{
		Rules: []CappedStylistWindowRule{
			&CappedStylistWindowVisibleGuardRule{Limit: 6.7},
			&CappedStylistWindowNameLengthRule{MaxLength: 80},
			&CappedStylistWindowMarginRangeRule{Min: 0.2, Max: 4600.1},
		},
	}
}

// CappedStylistWindowStore keeps capped stylist windows by code.
type CappedStylistWindowStore interface {
	Find(code string) (*CappedStylistWindow, bool)
	Save(item *CappedStylistWindow)
	Remove(code string) bool
	List() []*CappedStylistWindow
}

// MemoryCappedStylistWindowStore keeps records in memory, in the order they were first saved.
type MemoryCappedStylistWindowStore struct {
	Items map[string]*CappedStylistWindow
	Order []string
}

var _ CappedStylistWindowStore = (*MemoryCappedStylistWindowStore)(nil)

func (m *MemoryCappedStylistWindowStore) Find(code string) (*CappedStylistWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedStylistWindowStore) Save(item *CappedStylistWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedStylistWindowStore) Remove(code string) bool {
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

func (m *MemoryCappedStylistWindowStore) List() []*CappedStylistWindow {
	out := []*CappedStylistWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedStylistWindowStore() CappedStylistWindowStore {
	return &MemoryCappedStylistWindowStore{Items: map[string]*CappedStylistWindow{}, Order: []string{}}
}

// CachedCappedStylistWindowStore serves reads from a short-lived cache in front of another store.
type CachedCappedStylistWindowStore struct {
	Inner  CappedStylistWindowStore
	Cache  *cache.TTLCache[*CappedStylistWindow]
	Hits   int
	Misses int
}

var _ CappedStylistWindowStore = (*CachedCappedStylistWindowStore)(nil)

func (c *CachedCappedStylistWindowStore) Find(code string) (*CappedStylistWindow, bool) {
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

func (c *CachedCappedStylistWindowStore) Save(item *CappedStylistWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedStylistWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedStylistWindowStore) List() []*CappedStylistWindow {
	return c.Inner.List()
}

func NewCachedCappedStylistWindowStore(inner CappedStylistWindowStore, ttl int, clockValue clock.Clock) CappedStylistWindowStore {
	return &CachedCappedStylistWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedStylistWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedStylistWindowQuery selects capped stylist windows. Empty fields match all.
type CappedStylistWindowQuery struct {
	Category  string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *CappedStylistWindowQuery) Matches(item *CappedStylistWindow) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedStylistWindowQuery) Apply(items []*CappedStylistWindow) []*CappedStylistWindow {
	matched := collections.Filter(items, func(candidate *CappedStylistWindow) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedStylistWindows(store CappedStylistWindowStore, query *CappedStylistWindowQuery) []*CappedStylistWindow {
	return query.Apply(store.List())
}

// CappedStylistWindowFactor is one step of the capped stylist window calculation.
type CappedStylistWindowFactor interface {
	Describe() string
	Adjust(item *CappedStylistWindow, value float64) float64
}

type CategoryCappedStylistWindowAdjuster struct {
	Factors map[string]float64
}

var _ CappedStylistWindowFactor = (*CategoryCappedStylistWindowAdjuster)(nil)

func (c *CategoryCappedStylistWindowAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryCappedStylistWindowAdjuster) Adjust(item *CappedStylistWindow, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CappedStylistWindowVersionOffsetAdjuster struct {
	Weight float64
}

var _ CappedStylistWindowFactor = (*CappedStylistWindowVersionOffsetAdjuster)(nil)

func (c *CappedStylistWindowVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", c.Weight)
}

func (c *CappedStylistWindowVersionOffsetAdjuster) Adjust(item *CappedStylistWindow, value float64) float64 {
	return value + float64(item.Version)*c.Weight
}

type MinimumCappedStylistWindowAdjuster struct {
	Minimum float64
}

var _ CappedStylistWindowFactor = (*MinimumCappedStylistWindowAdjuster)(nil)

func (m *MinimumCappedStylistWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedStylistWindowAdjuster) Adjust(item *CappedStylistWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCappedStylistWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedStylistWindowFactor = (*FlaggedCappedStylistWindowAdjuster)(nil)

func (f *FlaggedCappedStylistWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedStylistWindowAdjuster) Adjust(item *CappedStylistWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCappedStylistWindowAdjuster struct {
	Cap float64
}

var _ CappedStylistWindowFactor = (*CapCappedStylistWindowAdjuster)(nil)

func (c *CapCappedStylistWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedStylistWindowAdjuster) Adjust(item *CappedStylistWindow, value float64) float64 {
	return min(value, c.Cap)
}

// CappedStylistWindowEngine runs the capped stylist window steps in order and keeps a trace of each.
type CappedStylistWindowEngine struct {
	Steps   []CappedStylistWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedStylistWindowEngine) Run(item *CappedStylistWindow) float64 {
	current := item.EffectiveValue()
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

func (c *CappedStylistWindowEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedStylistWindowEngine) EvaluateAll(items []*CappedStylistWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCappedStylistWindowEngine(flagsValue *flags.Registry) *CappedStylistWindowEngine {
	return &CappedStylistWindowEngine{
		Steps: []CappedStylistWindowFactor{
			&CategoryCappedStylistWindowAdjuster{Factors: map[string]float64{"west": 0.84, "central": 1.0}},
			&CappedStylistWindowVersionOffsetAdjuster{Weight: 0.93},
			&MinimumCappedStylistWindowAdjuster{Minimum: 45.3},
			&FlaggedCappedStylistWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-stylist-window-strict",
				Percent: 2.4,
			},
			&CapCappedStylistWindowAdjuster{Cap: 18250.0},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 24210.4,
	}
}

// CappedStylistWindowReport totals of capped stylist windows by category.
type CappedStylistWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedStylistWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedStylistWindowReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCappedStylistWindowReport(title string, items []*CappedStylistWindow, clockValue clock.Clock) *CappedStylistWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &CappedStylistWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedStylistWindowDesk moves capped stylist windows through their life cycle and keeps a journal of what
// it did.
type CappedStylistWindowDesk struct {
	Store     CappedStylistWindowStore
	Validator *CappedStylistWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedStylistWindowEngine
}

func (c *CappedStylistWindowDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedStylistWindowDesk) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped stylist window %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedStylistWindowStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CappedStylistWindowDesk) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped stylist window %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedStylistWindowStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CappedStylistWindowDesk) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped stylist window %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedStylistWindowDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedStylistWindowDesk(store CappedStylistWindowStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedStylistWindowDesk {
	return &CappedStylistWindowDesk{
		Store:     store,
		Validator: DefaultCappedStylistWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedStylistWindowEngine(flagsValue),
	}
}

// NormalizeCappedStylistWindowCode puts a capped stylist window code in its canonical CSW- form.
func NormalizeCappedStylistWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CSW-") {
		return clean
	}
	return fmt.Sprintf("CSW-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CappedStylistWindowBudgetFit counts how many amounts fit in a budget of 47160.0, in order.
func CappedStylistWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47160.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCappedStylistWindow runs the default retry policy against a probe that succeeds late.
func ProbeCappedStylistWindow() int {
	policy := retry.DefaultPolicy("capped-stylist-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
