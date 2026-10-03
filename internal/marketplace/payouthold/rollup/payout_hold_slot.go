package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldSlotStatus where a payout hold slot is in its life cycle.
type PayoutHoldSlotStatus string

const (
	PayoutHoldSlotStatusPlanned    PayoutHoldSlotStatus = "planned"
	PayoutHoldSlotStatusScheduled  PayoutHoldSlotStatus = "scheduled"
	PayoutHoldSlotStatusInProgress PayoutHoldSlotStatus = "in_progress"
	PayoutHoldSlotStatusCompleted  PayoutHoldSlotStatus = "completed"
	PayoutHoldSlotStatusCancelled  PayoutHoldSlotStatus = "cancelled"
)

// PayoutHoldSlot is one payout hold slot, with what the planners need to act on it.
type PayoutHoldSlot struct {
	Code        string
	Name        string
	Visible     bool
	Budget      float64
	Version     int
	Description string
	FloorValue  float64
	Status      PayoutHoldSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldSlot) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldSlotStatusCancelled:
		return true
	}
	return false
}

func (p *PayoutHoldSlot) CanMoveTo(next PayoutHoldSlotStatus) bool {
	switch p.Status {
	case PayoutHoldSlotStatusPlanned:
		switch next {
		case PayoutHoldSlotStatusCancelled:
			return true
		}
		return false
	case PayoutHoldSlotStatusScheduled:
		switch next {
		case PayoutHoldSlotStatusCompleted:
			return true
		}
		return false
	case PayoutHoldSlotStatusInProgress:
		return next == PayoutHoldSlotStatusCancelled
	case PayoutHoldSlotStatusCompleted:
		return next == PayoutHoldSlotStatusCancelled
	}
	return false
}

func (p *PayoutHoldSlot) MoveTo(next PayoutHoldSlotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold slot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PayoutHoldSlot) Label() string {
	return fmt.Sprintf("%v %v", "payout hold slot", p.Code)
}

func (p *PayoutHoldSlot) NetVolume() float64 {
	return math.Round(float64(p.Version)*p.FloorValue*100) / 100
}

func (p *PayoutHoldSlot) Copy() *PayoutHoldSlot {
	return &PayoutHoldSlot{
		Code:        p.Code,
		Name:        p.Name,
		Visible:     p.Visible,
		Budget:      p.Budget,
		Version:     p.Version,
		Description: p.Description,
		FloorValue:  p.FloorValue,
		Status:      p.Status,
	}
}

func (p *PayoutHoldSlot) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPayoutHoldSlot starts a payout hold slot in status planned.
func NewPayoutHoldSlot(code string, name string) *PayoutHoldSlot {
	return &PayoutHoldSlot{
		Code:        code,
		Name:        name,
		Visible:     false,
		Budget:      0.0,
		Version:     0,
		Description: "",
		FloorValue:  0.0,
		Status:      PayoutHoldSlotStatusPlanned,
	}
}

// PayoutHoldSlotRule is a rule a payout hold slot must pass. Check returns its problems, or none.
type PayoutHoldSlotRule interface {
	Check(item *PayoutHoldSlot) []string
}

type PayoutHoldSlotAllowedCodeRule struct {
	Allowed []string
}

var _ PayoutHoldSlotRule = (*PayoutHoldSlotAllowedCodeRule)(nil)

func (p *PayoutHoldSlotAllowedCodeRule) Check(item *PayoutHoldSlot) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type PayoutHoldSlotVersionRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldSlotRule = (*PayoutHoldSlotVersionRangeRule)(nil)

func (p *PayoutHoldSlotVersionRangeRule) Check(item *PayoutHoldSlot) []string {
	value := item.Version
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldSlotBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldSlotRule = (*PayoutHoldSlotBudgetRangeRule)(nil)

func (p *PayoutHoldSlotBudgetRangeRule) Check(item *PayoutHoldSlot) []string {
	value := item.Budget
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, p.Max))
	}
	return problems
}

// PayoutHoldSlotValidator runs every rule of a payout hold slot.
type PayoutHoldSlotValidator struct {
	Rules []PayoutHoldSlotRule
}

func (p *PayoutHoldSlotValidator) Validate(item *PayoutHoldSlot) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PayoutHoldSlotValidator) RequireValid(item *PayoutHoldSlot) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldSlotValidator) ValidateAll(items []*PayoutHoldSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldSlotValidator() *PayoutHoldSlotValidator {
	return &PayoutHoldSlotValidator{
		Rules: []PayoutHoldSlotRule{
			&PayoutHoldSlotAllowedCodeRule{Allowed: []string{"weighted", "strict", "weighted"}},
			&PayoutHoldSlotVersionRangeRule{Min: 80, Max: 3600},
			&PayoutHoldSlotBudgetRangeRule{Min: 0.2, Max: 1200.6},
		},
	}
}

// PayoutHoldSlotStore keeps payout hold slots by code.
type PayoutHoldSlotStore interface {
	Find(code string) (*PayoutHoldSlot, bool)
	Save(item *PayoutHoldSlot)
	Remove(code string) bool
	List() []*PayoutHoldSlot
}

// MemoryPayoutHoldSlotStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldSlotStore struct {
	Items map[string]*PayoutHoldSlot
	Order []string
}

var _ PayoutHoldSlotStore = (*MemoryPayoutHoldSlotStore)(nil)

func (m *MemoryPayoutHoldSlotStore) Find(code string) (*PayoutHoldSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldSlotStore) Save(item *PayoutHoldSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldSlotStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldSlotStore) List() []*PayoutHoldSlot {
	out := []*PayoutHoldSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldSlotStore() PayoutHoldSlotStore {
	return &MemoryPayoutHoldSlotStore{Items: map[string]*PayoutHoldSlot{}, Order: []string{}}
}

// CachedPayoutHoldSlotStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldSlotStore struct {
	Inner  PayoutHoldSlotStore
	Cache  *cache.TTLCache[*PayoutHoldSlot]
	Hits   int
	Misses int
}

var _ PayoutHoldSlotStore = (*CachedPayoutHoldSlotStore)(nil)

func (c *CachedPayoutHoldSlotStore) Find(code string) (*PayoutHoldSlot, bool) {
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

func (c *CachedPayoutHoldSlotStore) Save(item *PayoutHoldSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldSlotStore) List() []*PayoutHoldSlot {
	return c.Inner.List()
}

func NewCachedPayoutHoldSlotStore(inner PayoutHoldSlotStore, ttl int, clockValue clock.Clock) PayoutHoldSlotStore {
	return &CachedPayoutHoldSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldSlotQuery selects payout hold slots. Empty fields match all.
type PayoutHoldSlotQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (p *PayoutHoldSlotQuery) Matches(item *PayoutHoldSlot) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.FloorValue < p.MinFloorValue {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldSlotQuery) Apply(items []*PayoutHoldSlot) []*PayoutHoldSlot {
	matched := collections.Filter(items, func(candidate *PayoutHoldSlot) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldSlots(store PayoutHoldSlotStore, query *PayoutHoldSlotQuery) []*PayoutHoldSlot {
	return query.Apply(store.List())
}

// PayoutHoldSlotView how screens and exports show a payout hold slot.
type PayoutHoldSlotView struct {
	Code        string
	Name        string
	Visible     string
	Budget      string
	VersionText string
	Description string
	FloorValue  string
	StatusLabel string
}

func ToPayoutHoldSlotView(item *PayoutHoldSlot) *PayoutHoldSlotView {
	return &PayoutHoldSlotView{
		Code:        item.Code,
		Name:        item.Name,
		Visible:     fmt.Sprintf("%v", item.Visible),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		VersionText: strconv.Itoa(item.Version),
		Description: text.Truncate(item.Description, 40),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldSlotViews(items []*PayoutHoldSlot) []*PayoutHoldSlotView {
	views := []*PayoutHoldSlotView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldSlotView(item))
	}
	return views
}

func SumPayoutHoldSlotView(view *PayoutHoldSlotView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedBudget + float64(parsedVersion) + parsedFloorValue, nil
}

// PayoutHoldSlotReport totals of payout hold slots by name.
type PayoutHoldSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldSlotReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPayoutHoldSlotReport(title string, items []*PayoutHoldSlot, clockValue clock.Clock) *PayoutHoldSlotReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldSlot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldSlot) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PayoutHoldSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbePayoutHoldSlot runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldSlot() int {
	policy := retry.DefaultPolicy("payout-hold-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePayoutHoldSlotCode puts a payout hold slot code in its canonical PHS- form.
func NormalizePayoutHoldSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHS-") {
		return clean
	}
	return fmt.Sprintf("PHS-%v", strings.ReplaceAll(clean, " ", "-"))
}
