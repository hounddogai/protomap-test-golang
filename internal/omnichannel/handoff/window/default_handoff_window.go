// Package window holds the default handoff window records of omnichannel's handoff work, and the rules,
// stores, and calculations around them.
package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultHandoffWindowStatus where a default handoff window is in its life cycle.
type DefaultHandoffWindowStatus string

const (
	DefaultHandoffWindowStatusProposed  DefaultHandoffWindowStatus = "proposed"
	DefaultHandoffWindowStatusApproved  DefaultHandoffWindowStatus = "approved"
	DefaultHandoffWindowStatusRejected  DefaultHandoffWindowStatus = "rejected"
	DefaultHandoffWindowStatusWithdrawn DefaultHandoffWindowStatus = "withdrawn"
)

// DefaultHandoffWindow is a default handoff window. Its code is unique within a tenant.
type DefaultHandoffWindow struct {
	Code       string
	Label      string
	Channel    string
	Discount   float64
	Locale     string
	Score      float64
	Revision   int
	BatchSize  int
	Threshold  float64
	Attributes map[string]string
	VendorID   string
	Status     DefaultHandoffWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultHandoffWindow) IsTerminal() bool {
	switch d.Status {
	case DefaultHandoffWindowStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultHandoffWindow) CanMoveTo(next DefaultHandoffWindowStatus) bool {
	switch d.Status {
	case DefaultHandoffWindowStatusProposed:
		switch next {
		case DefaultHandoffWindowStatusWithdrawn:
			return true
		}
		return false
	case DefaultHandoffWindowStatusApproved:
		return next == DefaultHandoffWindowStatusRejected
	case DefaultHandoffWindowStatusRejected:
		return next == DefaultHandoffWindowStatusWithdrawn
	}
	return false
}

func (d *DefaultHandoffWindow) MoveTo(next DefaultHandoffWindowStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default handoff window %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DefaultHandoffWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DefaultHandoffWindow) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DefaultHandoffWindow) NetExposure() float64 {
	return math.Round(d.Discount*float64(d.BatchSize)*100) / 100
}

func (d *DefaultHandoffWindow) Copy() *DefaultHandoffWindow {
	return &DefaultHandoffWindow{
		Code:       d.Code,
		Label:      d.Label,
		Channel:    d.Channel,
		Discount:   d.Discount,
		Locale:     d.Locale,
		Score:      d.Score,
		Revision:   d.Revision,
		BatchSize:  d.BatchSize,
		Threshold:  d.Threshold,
		Attributes: d.Attributes,
		VendorID:   d.VendorID,
		Status:     d.Status,
	}
}

func (d *DefaultHandoffWindow) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultHandoffWindow starts a default handoff window in status proposed.
func NewDefaultHandoffWindow(code string, label string) *DefaultHandoffWindow {
	return &DefaultHandoffWindow{
		Code:       code,
		Label:      label,
		Channel:    "",
		Discount:   0.0,
		Locale:     "",
		Score:      0.0,
		Revision:   0,
		BatchSize:  0,
		Threshold:  0.0,
		Attributes: map[string]string{},
		VendorID:   "",
		Status:     DefaultHandoffWindowStatusProposed,
	}
}

// DefaultHandoffWindowRule is a rule a default handoff window must pass. Check returns its problems, or none.
type DefaultHandoffWindowRule interface {
	Check(item *DefaultHandoffWindow) []string
}

type DefaultHandoffWindowCodePrefixRule struct {
	Prefix string
}

var _ DefaultHandoffWindowRule = (*DefaultHandoffWindowCodePrefixRule)(nil)

func (d *DefaultHandoffWindowCodePrefixRule) Check(item *DefaultHandoffWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultHandoffWindowLabelLengthRule struct {
	MaxLength int
}

var _ DefaultHandoffWindowRule = (*DefaultHandoffWindowLabelLengthRule)(nil)

func (d *DefaultHandoffWindowLabelLengthRule) Check(item *DefaultHandoffWindow) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultHandoffWindowRevisionRangeRule struct {
	Min int
	Max int
}

var _ DefaultHandoffWindowRule = (*DefaultHandoffWindowRevisionRangeRule)(nil)

func (d *DefaultHandoffWindowRevisionRangeRule) Check(item *DefaultHandoffWindow) []string {
	value := item.Revision
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultHandoffWindowBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultHandoffWindowRule = (*DefaultHandoffWindowBatchSizeRangeRule)(nil)

func (d *DefaultHandoffWindowBatchSizeRangeRule) Check(item *DefaultHandoffWindow) []string {
	value := item.BatchSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultHandoffWindowChannelLengthRule struct {
	MaxLength int
}

var _ DefaultHandoffWindowRule = (*DefaultHandoffWindowChannelLengthRule)(nil)

func (d *DefaultHandoffWindowChannelLengthRule) Check(item *DefaultHandoffWindow) []string {
	size := len(item.Channel)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultHandoffWindowDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultHandoffWindowRule = (*DefaultHandoffWindowDiscountRangeRule)(nil)

func (d *DefaultHandoffWindowDiscountRangeRule) Check(item *DefaultHandoffWindow) []string {
	value := item.Discount
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DefaultHandoffWindowValidator runs every rule of a default handoff window.
type DefaultHandoffWindowValidator struct {
	Rules []DefaultHandoffWindowRule
}

func (d *DefaultHandoffWindowValidator) Validate(item *DefaultHandoffWindow) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultHandoffWindowValidator) RequireValid(item *DefaultHandoffWindow) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultHandoffWindowValidator) ValidateAll(items []*DefaultHandoffWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultHandoffWindowValidator() *DefaultHandoffWindowValidator {
	return &DefaultHandoffWindowValidator{
		Rules: []DefaultHandoffWindowRule{
			&DefaultHandoffWindowCodePrefixRule{Prefix: "X"},
			&DefaultHandoffWindowLabelLengthRule{MaxLength: 16},
			&DefaultHandoffWindowRevisionRangeRule{Min: 32, Max: 86400},
			&DefaultHandoffWindowBatchSizeRangeRule{Min: 64, Max: 120},
			&DefaultHandoffWindowChannelLengthRule{MaxLength: 32},
			&DefaultHandoffWindowDiscountRangeRule{Min: 0.4, Max: 1719.4},
		},
	}
}

// DefaultHandoffWindowStore keeps default handoff windows by code.
type DefaultHandoffWindowStore interface {
	Find(code string) (*DefaultHandoffWindow, bool)
	Save(item *DefaultHandoffWindow)
	Remove(code string) bool
	List() []*DefaultHandoffWindow
}

// MemoryDefaultHandoffWindowStore keeps records in memory, in the order they were first saved.
type MemoryDefaultHandoffWindowStore struct {
	Items map[string]*DefaultHandoffWindow
	Order []string
}

var _ DefaultHandoffWindowStore = (*MemoryDefaultHandoffWindowStore)(nil)

func (m *MemoryDefaultHandoffWindowStore) Find(code string) (*DefaultHandoffWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultHandoffWindowStore) Save(item *DefaultHandoffWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultHandoffWindowStore) Remove(code string) bool {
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

func (m *MemoryDefaultHandoffWindowStore) List() []*DefaultHandoffWindow {
	out := []*DefaultHandoffWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultHandoffWindowStore() DefaultHandoffWindowStore {
	return &MemoryDefaultHandoffWindowStore{Items: map[string]*DefaultHandoffWindow{}, Order: []string{}}
}

// CachedDefaultHandoffWindowStore serves reads from a short-lived cache in front of another store.
type CachedDefaultHandoffWindowStore struct {
	Inner  DefaultHandoffWindowStore
	Cache  *cache.TTLCache[*DefaultHandoffWindow]
	Hits   int
	Misses int
}

var _ DefaultHandoffWindowStore = (*CachedDefaultHandoffWindowStore)(nil)

func (c *CachedDefaultHandoffWindowStore) Find(code string) (*DefaultHandoffWindow, bool) {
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

func (c *CachedDefaultHandoffWindowStore) Save(item *DefaultHandoffWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultHandoffWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultHandoffWindowStore) List() []*DefaultHandoffWindow {
	return c.Inner.List()
}

func NewCachedDefaultHandoffWindowStore(inner DefaultHandoffWindowStore, ttl int, clockValue clock.Clock) DefaultHandoffWindowStore {
	return &CachedDefaultHandoffWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultHandoffWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultHandoffWindowQuery selects default handoff windows. Empty fields match all.
type DefaultHandoffWindowQuery struct {
	Channel      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (d *DefaultHandoffWindowQuery) Matches(item *DefaultHandoffWindow) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.Threshold < d.MinThreshold {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultHandoffWindowQuery) Apply(items []*DefaultHandoffWindow) []*DefaultHandoffWindow {
	matched := collections.Filter(items, func(candidate *DefaultHandoffWindow) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultHandoffWindows(store DefaultHandoffWindowStore, query *DefaultHandoffWindowQuery) []*DefaultHandoffWindow {
	return query.Apply(store.List())
}

// DefaultHandoffWindowFactor is one step of the default handoff window calculation.
type DefaultHandoffWindowFactor interface {
	Describe() string
	Adjust(item *DefaultHandoffWindow, value float64) float64
}

type DefaultHandoffWindowDiscountOffsetAdjuster struct {
	Weight float64
}

var _ DefaultHandoffWindowFactor = (*DefaultHandoffWindowDiscountOffsetAdjuster)(nil)

func (d *DefaultHandoffWindowDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", d.Weight)
}

func (d *DefaultHandoffWindowDiscountOffsetAdjuster) Adjust(item *DefaultHandoffWindow, value float64) float64 {
	return value + item.Discount*d.Weight
}

type MinimumDefaultHandoffWindowAdjuster struct {
	Minimum float64
}

var _ DefaultHandoffWindowFactor = (*MinimumDefaultHandoffWindowAdjuster)(nil)

func (m *MinimumDefaultHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultHandoffWindowAdjuster) Adjust(item *DefaultHandoffWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDefaultHandoffWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultHandoffWindowFactor = (*TieredDefaultHandoffWindowAdjuster)(nil)

func (tdhwa *TieredDefaultHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdhwa.Bounds))
}

func (tdhwa *TieredDefaultHandoffWindowAdjuster) Adjust(item *DefaultHandoffWindow, value float64) float64 {
	for index := range len(tdhwa.Bounds) {
		if value <= tdhwa.Bounds[index] && index < len(tdhwa.Rates) {
			return value * tdhwa.Rates[index]
		}
	}
	return value
}

type ChannelDefaultHandoffWindowAdjuster struct {
	Factors map[string]float64
}

var _ DefaultHandoffWindowFactor = (*ChannelDefaultHandoffWindowAdjuster)(nil)

func (c *ChannelDefaultHandoffWindowAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelDefaultHandoffWindowAdjuster) Adjust(item *DefaultHandoffWindow, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapDefaultHandoffWindowAdjuster struct {
	Cap float64
}

var _ DefaultHandoffWindowFactor = (*CapDefaultHandoffWindowAdjuster)(nil)

func (c *CapDefaultHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultHandoffWindowAdjuster) Adjust(item *DefaultHandoffWindow, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDefaultHandoffWindowAdjuster struct {
	Step float64
}

var _ DefaultHandoffWindowFactor = (*RoundingDefaultHandoffWindowAdjuster)(nil)

func (r *RoundingDefaultHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultHandoffWindowAdjuster) Adjust(item *DefaultHandoffWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DefaultHandoffWindowEngine runs the default handoff window steps in order and keeps a trace of each.
type DefaultHandoffWindowEngine struct {
	Steps   []DefaultHandoffWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultHandoffWindowEngine) Price(item *DefaultHandoffWindow) float64 {
	current := item.NetExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultHandoffWindowEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultHandoffWindowEngine) EvaluateAll(items []*DefaultHandoffWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultHandoffWindowEngine() *DefaultHandoffWindowEngine {
	return &DefaultHandoffWindowEngine{
		Steps: []DefaultHandoffWindowFactor{
			&DefaultHandoffWindowDiscountOffsetAdjuster{Weight: 1.01},
			&MinimumDefaultHandoffWindowAdjuster{Minimum: 35.9},
			&TieredDefaultHandoffWindowAdjuster{
				Bounds: []float64{563.0, 7196.0, 8167.0},
				Rates:  []float64{0.92, 0.84, 0.89},
			},
			&ChannelDefaultHandoffWindowAdjuster{
				Factors: map[string]float64{"retail": 1.18, "west": 1.28, "online": 0.76},
			},
			&CapDefaultHandoffWindowAdjuster{Cap: 26634.0},
			&RoundingDefaultHandoffWindowAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 38931.7,
	}
}

// DefaultHandoffWindowReport totals of default handoff windows by channel.
type DefaultHandoffWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultHandoffWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultHandoffWindowReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultHandoffWindowReport(title string, items []*DefaultHandoffWindow, clockValue clock.Clock) *DefaultHandoffWindowReport {
	groups := collections.GroupBy(items, func(entry *DefaultHandoffWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultHandoffWindow) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultHandoffWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultHandoffWindow names the band a default handoff window score falls in.
func ClassifyDefaultHandoffWindow(score float64) string {
	if score < 14.6 {
		return "elevated"
	}
	if score < 51.9 {
		return "minimal"
	}
	if score < 82.6 {
		return "high"
	}
	if score < 96.5 {
		return "watch"
	}
	return "ok"
}

// NormalizeDefaultHandoffWindowCode puts a default handoff window code in its canonical DHW- form.
func NormalizeDefaultHandoffWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DHW-") {
		return clean
	}
	return fmt.Sprintf("DHW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultHandoffWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// DefaultHandoffWindowBudgetFit counts how many amounts fit in a budget of 12311.0, in order.
func DefaultHandoffWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 12311.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
