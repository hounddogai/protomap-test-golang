package preference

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

// CompetitorQuoteAgreementStatus where a competitor quote agreement is in its life cycle.
type CompetitorQuoteAgreementStatus string

const (
	CompetitorQuoteAgreementStatusCreated   CompetitorQuoteAgreementStatus = "created"
	CompetitorQuoteAgreementStatusValidated CompetitorQuoteAgreementStatus = "validated"
	CompetitorQuoteAgreementStatusPublished CompetitorQuoteAgreementStatus = "published"
	CompetitorQuoteAgreementStatusRetired   CompetitorQuoteAgreementStatus = "retired"
)

// CompetitorQuoteAgreement is a competitor quote agreement. Its code is unique within a tenant.
type CompetitorQuoteAgreement struct {
	Code      string
	Name      string
	CreatedAt int
	Visible   bool
	Title     string
	Status    CompetitorQuoteAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteAgreement) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteAgreementStatusRetired:
		return true
	}
	return false
}

func (c *CompetitorQuoteAgreement) CanMoveTo(next CompetitorQuoteAgreementStatus) bool {
	switch c.Status {
	case CompetitorQuoteAgreementStatusCreated:
		return next == CompetitorQuoteAgreementStatusValidated || next == CompetitorQuoteAgreementStatusRetired
	case CompetitorQuoteAgreementStatusValidated:
		return next == CompetitorQuoteAgreementStatusRetired
	case CompetitorQuoteAgreementStatusPublished:
		switch next {
		case CompetitorQuoteAgreementStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteAgreement) MoveTo(next CompetitorQuoteAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteAgreement) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote agreement", c.Code)
}

func (c *CompetitorQuoteAgreement) MeasuredValue() float64 {
	return float64(c.CreatedAt)
}

func (c *CompetitorQuoteAgreement) Copy() *CompetitorQuoteAgreement {
	return &CompetitorQuoteAgreement{
		Code:      c.Code,
		Name:      c.Name,
		CreatedAt: c.CreatedAt,
		Visible:   c.Visible,
		Title:     c.Title,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteAgreement) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCompetitorQuoteAgreement starts a competitor quote agreement in status created.
func NewCompetitorQuoteAgreement(code string, name string) *CompetitorQuoteAgreement {
	return &CompetitorQuoteAgreement{
		Code:      code,
		Name:      name,
		CreatedAt: 0,
		Visible:   false,
		Title:     "",
		Status:    CompetitorQuoteAgreementStatusCreated,
	}
}

// CompetitorQuoteAgreementStore keeps competitor quote agreements by code.
type CompetitorQuoteAgreementStore interface {
	Find(code string) (*CompetitorQuoteAgreement, bool)
	Save(item *CompetitorQuoteAgreement)
	Remove(code string) bool
	List() []*CompetitorQuoteAgreement
}

// MemoryCompetitorQuoteAgreementStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteAgreementStore struct {
	Items map[string]*CompetitorQuoteAgreement
	Order []string
}

var _ CompetitorQuoteAgreementStore = (*MemoryCompetitorQuoteAgreementStore)(nil)

func (m *MemoryCompetitorQuoteAgreementStore) Find(code string) (*CompetitorQuoteAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteAgreementStore) Save(item *CompetitorQuoteAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteAgreementStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteAgreementStore) List() []*CompetitorQuoteAgreement {
	out := []*CompetitorQuoteAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteAgreementStore() CompetitorQuoteAgreementStore {
	return &MemoryCompetitorQuoteAgreementStore{
		Items: map[string]*CompetitorQuoteAgreement{},
		Order: []string{},
	}
}

// CachedCompetitorQuoteAgreementStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteAgreementStore struct {
	Inner  CompetitorQuoteAgreementStore
	Cache  *cache.TTLCache[*CompetitorQuoteAgreement]
	Hits   int
	Misses int
}

var _ CompetitorQuoteAgreementStore = (*CachedCompetitorQuoteAgreementStore)(nil)

func (c *CachedCompetitorQuoteAgreementStore) Find(code string) (*CompetitorQuoteAgreement, bool) {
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

func (c *CachedCompetitorQuoteAgreementStore) Save(item *CompetitorQuoteAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteAgreementStore) List() []*CompetitorQuoteAgreement {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteAgreementStore(inner CompetitorQuoteAgreementStore, ttl int, clockValue clock.Clock) CompetitorQuoteAgreementStore {
	return &CachedCompetitorQuoteAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteAgreementQuery selects competitor quote agreements. Empty fields match all.
type CompetitorQuoteAgreementQuery struct {
	Name         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *CompetitorQuoteAgreementQuery) Matches(item *CompetitorQuoteAgreement) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteAgreementQuery) Apply(items []*CompetitorQuoteAgreement) []*CompetitorQuoteAgreement {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteAgreements(store CompetitorQuoteAgreementStore, query *CompetitorQuoteAgreementQuery) []*CompetitorQuoteAgreement {
	return query.Apply(store.List())
}

// CompetitorQuoteAgreementModifier is one step of the competitor quote agreement calculation.
type CompetitorQuoteAgreementModifier interface {
	Describe() string
	Adjust(item *CompetitorQuoteAgreement, value float64) float64
}

type FlaggedCompetitorQuoteAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteAgreementModifier = (*FlaggedCompetitorQuoteAgreementAdjuster)(nil)

func (f *FlaggedCompetitorQuoteAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteAgreementAdjuster) Adjust(item *CompetitorQuoteAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCompetitorQuoteAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteAgreementModifier = (*TieredCompetitorQuoteAgreementAdjuster)(nil)

func (tcqaa *TieredCompetitorQuoteAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqaa.Bounds))
}

func (tcqaa *TieredCompetitorQuoteAgreementAdjuster) Adjust(item *CompetitorQuoteAgreement, value float64) float64 {
	for index := range len(tcqaa.Bounds) {
		if value <= tcqaa.Bounds[index] && index < len(tcqaa.Rates) {
			return value * tcqaa.Rates[index]
		}
	}
	return value
}

type NameCompetitorQuoteAgreementAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteAgreementModifier = (*NameCompetitorQuoteAgreementAdjuster)(nil)

func (n *NameCompetitorQuoteAgreementAdjuster) Describe() string {
	return "by name"
}

func (n *NameCompetitorQuoteAgreementAdjuster) Adjust(item *CompetitorQuoteAgreement, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CompetitorQuoteAgreementCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteAgreementModifier = (*CompetitorQuoteAgreementCreatedAtOffsetAdjuster)(nil)

func (c *CompetitorQuoteAgreementCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", c.Weight)
}

func (c *CompetitorQuoteAgreementCreatedAtOffsetAdjuster) Adjust(item *CompetitorQuoteAgreement, value float64) float64 {
	return value + float64(item.CreatedAt)*c.Weight
}

// CompetitorQuoteAgreementEngine runs the competitor quote agreement steps in order and keeps a trace of
// each.
type CompetitorQuoteAgreementEngine struct {
	Steps   []CompetitorQuoteAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteAgreementEngine) Compute(item *CompetitorQuoteAgreement) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteAgreementEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteAgreementEngine) EvaluateAll(items []*CompetitorQuoteAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCompetitorQuoteAgreementEngine(flagsValue *flags.Registry) *CompetitorQuoteAgreementEngine {
	return &CompetitorQuoteAgreementEngine{
		Steps: []CompetitorQuoteAgreementModifier{
			&FlaggedCompetitorQuoteAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-agreement-adaptive",
				Percent: 1.3,
			},
			&TieredCompetitorQuoteAgreementAdjuster{
				Bounds: []float64{1839.0, 3668.0},
				Rates:  []float64{1.17, 1.13},
			},
			&NameCompetitorQuoteAgreementAdjuster{Factors: map[string]float64{"south": 0.82, "online": 1.1}},
			&CompetitorQuoteAgreementCreatedAtOffsetAdjuster{Weight: 1.18},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 7593.9,
	}
}

// CompetitorQuoteAgreementView how screens and exports show a competitor quote agreement.
type CompetitorQuoteAgreementView struct {
	Code        string
	Name        string
	CreatedAt   string
	Visible     string
	Title       string
	StatusLabel string
}

func ToCompetitorQuoteAgreementView(item *CompetitorQuoteAgreement) *CompetitorQuoteAgreementView {
	return &CompetitorQuoteAgreementView{
		Code:        item.Code,
		Name:        item.Name,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Title:       text.Truncate(item.Title, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteAgreementViews(items []*CompetitorQuoteAgreement) []*CompetitorQuoteAgreementView {
	views := []*CompetitorQuoteAgreementView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteAgreementView(item))
	}
	return views
}

func SumCompetitorQuoteAgreementView(view *CompetitorQuoteAgreementView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedCreatedAt), nil
}

// CompetitorQuoteAgreementReport totals of competitor quote agreements by name.
type CompetitorQuoteAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteAgreementReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCompetitorQuoteAgreementReport(title string, items []*CompetitorQuoteAgreement, clockValue clock.Clock) *CompetitorQuoteAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &CompetitorQuoteAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeCompetitorQuoteAgreement runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteAgreement() int {
	policy := retry.DefaultPolicy("competitor-quote-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeCompetitorQuoteAgreementCode puts a competitor quote agreement code in its canonical CQA- form.
func NormalizeCompetitorQuoteAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQA-") {
		return clean
	}
	return fmt.Sprintf("CQA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CompetitorQuoteAgreementBudgetFit counts how many amounts fit in a budget of 18488.0, in order.
func CompetitorQuoteAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18488.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
