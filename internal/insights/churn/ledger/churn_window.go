package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnWindowStatus where a churn window is in its life cycle.
type ChurnWindowStatus string

const (
	ChurnWindowStatusNew     ChurnWindowStatus = "new"
	ChurnWindowStatusQueued  ChurnWindowStatus = "queued"
	ChurnWindowStatusRunning ChurnWindowStatus = "running"
	ChurnWindowStatusDone    ChurnWindowStatus = "done"
	ChurnWindowStatusFailed  ChurnWindowStatus = "failed"
)

// ChurnWindow is one churn window, with what the planners need to act on it.
type ChurnWindow struct {
	Code         string
	Name         string
	Source       string
	Country      string
	Summary      string
	EndsAt       int
	MarginRate   float64
	Limit        int
	ContactEmail string
	Status       ChurnWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnWindow) IsTerminal() bool {
	switch c.Status {
	case ChurnWindowStatusFailed:
		return true
	}
	return false
}

func (c *ChurnWindow) CanMoveTo(next ChurnWindowStatus) bool {
	switch c.Status {
	case ChurnWindowStatusNew:
		switch next {
		case ChurnWindowStatusDone:
			return true
		}
		return false
	case ChurnWindowStatusQueued:
		switch next {
		case ChurnWindowStatusRunning, ChurnWindowStatusFailed:
			return true
		}
		return false
	case ChurnWindowStatusRunning:
		return next == ChurnWindowStatusDone || next == ChurnWindowStatusFailed
	case ChurnWindowStatusDone:
		return next == ChurnWindowStatusFailed
	}
	return false
}

func (c *ChurnWindow) MoveTo(next ChurnWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnWindow) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ChurnWindow) WeightedExposure() float64 {
	return math.Round((float64(c.EndsAt)-float64(c.Limit))*100) / 100
}

func (c *ChurnWindow) Copy() *ChurnWindow {
	return &ChurnWindow{
		Code:         c.Code,
		Name:         c.Name,
		Source:       c.Source,
		Country:      c.Country,
		Summary:      c.Summary,
		EndsAt:       c.EndsAt,
		MarginRate:   c.MarginRate,
		Limit:        c.Limit,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *ChurnWindow) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewChurnWindow starts a churn window in status new.
func NewChurnWindow(code string, name string) *ChurnWindow {
	return &ChurnWindow{
		Code:         code,
		Name:         name,
		Source:       "",
		Country:      "",
		Summary:      "",
		EndsAt:       0,
		MarginRate:   0.0,
		Limit:        0,
		ContactEmail: "",
		Status:       ChurnWindowStatusNew,
	}
}

// ChurnWindowRule is a rule a churn window must pass. Check returns its problems, or none.
type ChurnWindowRule interface {
	Check(item *ChurnWindow) []string
}

type ChurnWindowSourceLengthRule struct {
	MaxLength int
}

var _ ChurnWindowRule = (*ChurnWindowSourceLengthRule)(nil)

func (c *ChurnWindowSourceLengthRule) Check(item *ChurnWindow) []string {
	size := len(item.Source)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnWindowAllowedSourceRule struct {
	Allowed []string
}

var _ ChurnWindowRule = (*ChurnWindowAllowedSourceRule)(nil)

func (c *ChurnWindowAllowedSourceRule) Check(item *ChurnWindow) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is expired", item.Source)}
	}
	return []string{}
}

type ChurnWindowCodeLengthRule struct {
	MaxLength int
}

var _ ChurnWindowRule = (*ChurnWindowCodeLengthRule)(nil)

func (c *ChurnWindowCodeLengthRule) Check(item *ChurnWindow) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnWindowNameLengthRule struct {
	MaxLength int
}

var _ ChurnWindowRule = (*ChurnWindowNameLengthRule)(nil)

func (c *ChurnWindowNameLengthRule) Check(item *ChurnWindow) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnWindowCountryLengthRule struct {
	MaxLength int
}

var _ ChurnWindowRule = (*ChurnWindowCountryLengthRule)(nil)

func (c *ChurnWindowCountryLengthRule) Check(item *ChurnWindow) []string {
	size := len(item.Country)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChurnWindowValidator runs every rule of a churn window.
type ChurnWindowValidator struct {
	Rules []ChurnWindowRule
}

func (c *ChurnWindowValidator) Validate(item *ChurnWindow) []string {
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

func (c *ChurnWindowValidator) RequireValid(item *ChurnWindow) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnWindowValidator) ValidateAll(items []*ChurnWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnWindowValidator() *ChurnWindowValidator {
	return &ChurnWindowValidator{
		Rules: []ChurnWindowRule{
			&ChurnWindowSourceLengthRule{MaxLength: 64},
			&ChurnWindowAllowedSourceRule{Allowed: []string{}},
			&ChurnWindowCodeLengthRule{MaxLength: 3600},
			&ChurnWindowNameLengthRule{MaxLength: 255},
			&ChurnWindowCountryLengthRule{MaxLength: 120},
		},
	}
}

// ChurnWindowStore keeps churn windows by code.
type ChurnWindowStore interface {
	Find(code string) (*ChurnWindow, bool)
	Save(item *ChurnWindow)
	Remove(code string) bool
	List() []*ChurnWindow
}

// MemoryChurnWindowStore keeps records in memory, in the order they were first saved.
type MemoryChurnWindowStore struct {
	Items map[string]*ChurnWindow
	Order []string
}

var _ ChurnWindowStore = (*MemoryChurnWindowStore)(nil)

func (m *MemoryChurnWindowStore) Find(code string) (*ChurnWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnWindowStore) Save(item *ChurnWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnWindowStore) Remove(code string) bool {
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

func (m *MemoryChurnWindowStore) List() []*ChurnWindow {
	out := []*ChurnWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnWindowStore() ChurnWindowStore {
	return &MemoryChurnWindowStore{Items: map[string]*ChurnWindow{}, Order: []string{}}
}

// CachedChurnWindowStore serves reads from a short-lived cache in front of another store.
type CachedChurnWindowStore struct {
	Inner  ChurnWindowStore
	Cache  *cache.TTLCache[*ChurnWindow]
	Hits   int
	Misses int
}

var _ ChurnWindowStore = (*CachedChurnWindowStore)(nil)

func (c *CachedChurnWindowStore) Find(code string) (*ChurnWindow, bool) {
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

func (c *CachedChurnWindowStore) Save(item *ChurnWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnWindowStore) List() []*ChurnWindow {
	return c.Inner.List()
}

func NewCachedChurnWindowStore(inner ChurnWindowStore, ttl int, clockValue clock.Clock) ChurnWindowStore {
	return &CachedChurnWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnWindowQuery selects churn windows. Empty fields match all.
type ChurnWindowQuery struct {
	Source   string
	MinLimit int
	Statuses []string
	Limit    int
}

func (c *ChurnWindowQuery) Matches(item *ChurnWindow) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.Limit < c.MinLimit {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnWindowQuery) Apply(items []*ChurnWindow) []*ChurnWindow {
	matched := collections.Filter(items, func(candidate *ChurnWindow) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnWindows(store ChurnWindowStore, query *ChurnWindowQuery) []*ChurnWindow {
	return query.Apply(store.List())
}

// ChurnWindowModifier is one step of the churn window calculation.
type ChurnWindowModifier interface {
	Describe() string
	Adjust(item *ChurnWindow, value float64) float64
}

type CapChurnWindowAdjuster struct {
	Cap float64
}

var _ ChurnWindowModifier = (*CapChurnWindowAdjuster)(nil)

func (c *CapChurnWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnWindowAdjuster) Adjust(item *ChurnWindow, value float64) float64 {
	return min(value, c.Cap)
}

type TieredChurnWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnWindowModifier = (*TieredChurnWindowAdjuster)(nil)

func (tcwa *TieredChurnWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcwa.Bounds))
}

func (tcwa *TieredChurnWindowAdjuster) Adjust(item *ChurnWindow, value float64) float64 {
	for index := range len(tcwa.Bounds) {
		if value <= tcwa.Bounds[index] && index < len(tcwa.Rates) {
			return value * tcwa.Rates[index]
		}
	}
	return value
}

type RoundingChurnWindowAdjuster struct {
	Step float64
}

var _ ChurnWindowModifier = (*RoundingChurnWindowAdjuster)(nil)

func (r *RoundingChurnWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnWindowAdjuster) Adjust(item *ChurnWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SourceChurnWindowAdjuster struct {
	Factors map[string]float64
}

var _ ChurnWindowModifier = (*SourceChurnWindowAdjuster)(nil)

func (s *SourceChurnWindowAdjuster) Describe() string {
	return "by source"
}

func (s *SourceChurnWindowAdjuster) Adjust(item *ChurnWindow, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ChurnWindowEngine runs the churn window steps in order and keeps a trace of each.
type ChurnWindowEngine struct {
	Steps   []ChurnWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnWindowEngine) Price(item *ChurnWindow) float64 {
	current := item.WeightedExposure()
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

func (c *ChurnWindowEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnWindowEngine) EvaluateAll(items []*ChurnWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChurnWindowEngine() *ChurnWindowEngine {
	return &ChurnWindowEngine{
		Steps: []ChurnWindowModifier{
			&CapChurnWindowAdjuster{Cap: 39105.0},
			&TieredChurnWindowAdjuster{
				Bounds: []float64{3894.0, 6603.0, 8045.0, 9511.0},
				Rates:  []float64{1.12, 0.98, 0.94, 0.87},
			},
			&RoundingChurnWindowAdjuster{Step: 1.0},
			&SourceChurnWindowAdjuster{Factors: map[string]float64{"east": 1.12, "west": 0.77, "north": 0.76}},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 81819.8,
	}
}

// ChurnWindowView how screens and exports show a churn window.
type ChurnWindowView struct {
	Code         string
	Name         string
	Source       string
	CountryText  string
	Summary      string
	EndsAt       string
	MarginRate   string
	Limit        string
	ContactEmail string
	StatusLabel  string
}

func ToChurnWindowView(item *ChurnWindow) *ChurnWindowView {
	return &ChurnWindowView{
		Code:         item.Code,
		Name:         item.Name,
		Source:       item.Source,
		CountryText:  item.Country,
		Summary:      item.Summary,
		EndsAt:       strconv.Itoa(item.EndsAt),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Limit:        strconv.Itoa(item.Limit),
		ContactEmail: text.Truncate(item.ContactEmail, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChurnWindowViews(items []*ChurnWindow) []*ChurnWindowView {
	views := []*ChurnWindowView{}
	for _, item := range items {
		views = append(views, ToChurnWindowView(item))
	}
	return views
}

func SumChurnWindowView(view *ChurnWindowView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedEndsAt) + parsedMarginRate + float64(parsedLimit), nil
}

// ChurnWindowReport totals of churn windows by source.
type ChurnWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnWindowReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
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

func BuildChurnWindowReport(title string, items []*ChurnWindow, clockValue clock.Clock) *ChurnWindowReport {
	groups := collections.GroupBy(items, func(entry *ChurnWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnWindow) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnWindowDesk moves churn windows through their life cycle and keeps a journal of what it did.
type ChurnWindowDesk struct {
	Store     ChurnWindowStore
	Validator *ChurnWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnWindowEngine
}

func (c *ChurnWindowDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnWindowDesk) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn window %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnWindowStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ChurnWindowDesk) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn window %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnWindowStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ChurnWindowDesk) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn window %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnWindowDesk) Audit(cutoff int) int {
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

func NewChurnWindowDesk(store ChurnWindowStore, clockValue clock.Clock) *ChurnWindowDesk {
	return &ChurnWindowDesk{
		Store:     store,
		Validator: DefaultChurnWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnWindowEngine(),
	}
}

// ClassifyChurnWindow names the band a churn window score falls in.
func ClassifyChurnWindow(score float64) string {
	if score < 15.7 {
		return "critical"
	}
	if score < 15.9 {
		return "medium"
	}
	if score < 24.2 {
		return "high"
	}
	if score < 53.9 {
		return "minimal"
	}
	return "ok"
}

// NormalizeChurnWindowCode puts a churn window code in its canonical CW- form.
func NormalizeChurnWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CW-") {
		return clean
	}
	return fmt.Sprintf("CW-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ChurnWindowBudgetFit counts how many amounts fit in a budget of 16563.0, in order.
func ChurnWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16563.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
