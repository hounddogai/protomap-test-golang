package bundle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldWindowStatus where a payout hold window is in its life cycle.
type PayoutHoldWindowStatus string

const (
	PayoutHoldWindowStatusPlanned    PayoutHoldWindowStatus = "planned"
	PayoutHoldWindowStatusScheduled  PayoutHoldWindowStatus = "scheduled"
	PayoutHoldWindowStatusInProgress PayoutHoldWindowStatus = "in_progress"
	PayoutHoldWindowStatusCompleted  PayoutHoldWindowStatus = "completed"
	PayoutHoldWindowStatusCancelled  PayoutHoldWindowStatus = "cancelled"
)

// PayoutHoldWindow is a payout hold window as the payout hold team keeps it.
type PayoutHoldWindow struct {
	Code     string
	Label    string
	Discount float64
	Region   string
	Channel  string
	StartsAt int
	Cost     float64
	Status   PayoutHoldWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldWindow) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldWindowStatusCancelled:
		return true
	}
	return false
}

func (p *PayoutHoldWindow) CanMoveTo(next PayoutHoldWindowStatus) bool {
	switch p.Status {
	case PayoutHoldWindowStatusPlanned:
		switch next {
		case PayoutHoldWindowStatusCompleted, PayoutHoldWindowStatusCancelled:
			return true
		}
		return false
	case PayoutHoldWindowStatusScheduled:
		switch next {
		case PayoutHoldWindowStatusCompleted:
			return true
		}
		return false
	case PayoutHoldWindowStatusInProgress:
		return next == PayoutHoldWindowStatusCompleted || next == PayoutHoldWindowStatusCancelled
	case PayoutHoldWindowStatusCompleted:
		return next == PayoutHoldWindowStatusCancelled
	}
	return false
}

func (p *PayoutHoldWindow) MoveTo(next PayoutHoldWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldWindow) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PayoutHoldWindow) AdjustedVolume() float64 {
	return math.Round(float64(p.StartsAt)*p.Discount*100) / 100
}

func (p *PayoutHoldWindow) Copy() *PayoutHoldWindow {
	return &PayoutHoldWindow{
		Code:     p.Code,
		Label:    p.Label,
		Discount: p.Discount,
		Region:   p.Region,
		Channel:  p.Channel,
		StartsAt: p.StartsAt,
		Cost:     p.Cost,
		Status:   p.Status,
	}
}

func (p *PayoutHoldWindow) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPayoutHoldWindow starts a payout hold window in status planned.
func NewPayoutHoldWindow(code string, label string) *PayoutHoldWindow {
	return &PayoutHoldWindow{
		Code:     code,
		Label:    label,
		Discount: 0.0,
		Region:   "",
		Channel:  "",
		StartsAt: 0,
		Cost:     0.0,
		Status:   PayoutHoldWindowStatusPlanned,
	}
}

// PayoutHoldWindowRule is a rule a payout hold window must pass. Check returns its problems, or none.
type PayoutHoldWindowRule interface {
	Check(item *PayoutHoldWindow) []string
}

type PayoutHoldWindowDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldWindowRule = (*PayoutHoldWindowDiscountRangeRule)(nil)

func (p *PayoutHoldWindowDiscountRangeRule) Check(item *PayoutHoldWindow) []string {
	value := item.Discount
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldWindowCostRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldWindowRule = (*PayoutHoldWindowCostRangeRule)(nil)

func (p *PayoutHoldWindowCostRangeRule) Check(item *PayoutHoldWindow) []string {
	value := item.Cost
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldWindowRequiredChannelRule struct {
	Message string
}

var _ PayoutHoldWindowRule = (*PayoutHoldWindowRequiredChannelRule)(nil)

func (p *PayoutHoldWindowRequiredChannelRule) Check(item *PayoutHoldWindow) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldWindowCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldWindowRule = (*PayoutHoldWindowCodeLengthRule)(nil)

func (p *PayoutHoldWindowCodeLengthRule) Check(item *PayoutHoldWindow) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldWindowRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldWindowRule = (*PayoutHoldWindowRequiredCodeRule)(nil)

func (p *PayoutHoldWindowRequiredCodeRule) Check(item *PayoutHoldWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldWindowValidator runs every rule of a payout hold window.
type PayoutHoldWindowValidator struct {
	Rules []PayoutHoldWindowRule
}

func (p *PayoutHoldWindowValidator) Validate(item *PayoutHoldWindow) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldWindowValidator) RequireValid(item *PayoutHoldWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldWindowValidator) ValidateAll(items []*PayoutHoldWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldWindowValidator() *PayoutHoldWindowValidator {
	return &PayoutHoldWindowValidator{
		Rules: []PayoutHoldWindowRule{
			&PayoutHoldWindowDiscountRangeRule{Min: 8.2, Max: 4077.5},
			&PayoutHoldWindowCostRangeRule{Min: 5.0, Max: 3153.6},
			&PayoutHoldWindowRequiredChannelRule{Message: "payout hold window needs this field"},
			&PayoutHoldWindowCodeLengthRule{MaxLength: 64},
			&PayoutHoldWindowRequiredCodeRule{Message: "payout hold window needs a value"},
		},
	}
}

// PayoutHoldWindowStore keeps payout hold windows by code.
type PayoutHoldWindowStore interface {
	Find(code string) (*PayoutHoldWindow, bool)
	Save(item *PayoutHoldWindow)
	Remove(code string) bool
	List() []*PayoutHoldWindow
}

// MemoryPayoutHoldWindowStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldWindowStore struct {
	Items map[string]*PayoutHoldWindow
	Order []string
}

var _ PayoutHoldWindowStore = (*MemoryPayoutHoldWindowStore)(nil)

func (m *MemoryPayoutHoldWindowStore) Find(code string) (*PayoutHoldWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldWindowStore) Save(item *PayoutHoldWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldWindowStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldWindowStore) List() []*PayoutHoldWindow {
	out := []*PayoutHoldWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldWindowStore() PayoutHoldWindowStore {
	return &MemoryPayoutHoldWindowStore{Items: map[string]*PayoutHoldWindow{}, Order: []string{}}
}

// CachedPayoutHoldWindowStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldWindowStore struct {
	Inner  PayoutHoldWindowStore
	Cache  *cache.TTLCache[*PayoutHoldWindow]
	Hits   int
	Misses int
}

var _ PayoutHoldWindowStore = (*CachedPayoutHoldWindowStore)(nil)

func (c *CachedPayoutHoldWindowStore) Find(code string) (*PayoutHoldWindow, bool) {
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

func (c *CachedPayoutHoldWindowStore) Save(item *PayoutHoldWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldWindowStore) List() []*PayoutHoldWindow {
	return c.Inner.List()
}

func NewCachedPayoutHoldWindowStore(inner PayoutHoldWindowStore, ttl int, clockValue clock.Clock) PayoutHoldWindowStore {
	return &CachedPayoutHoldWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldWindowQuery selects payout hold windows. Empty fields match all.
type PayoutHoldWindowQuery struct {
	Region   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldWindowQuery) Matches(item *PayoutHoldWindow) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Cost < p.MinCost {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldWindowQuery) Apply(items []*PayoutHoldWindow) []*PayoutHoldWindow {
	matched := collections.Filter(items, func(candidate *PayoutHoldWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldWindows(store PayoutHoldWindowStore, query *PayoutHoldWindowQuery) []*PayoutHoldWindow {
	return query.Apply(store.List())
}

// PayoutHoldWindowFactor is one step of the payout hold window calculation.
type PayoutHoldWindowFactor interface {
	Describe() string
	Adjust(item *PayoutHoldWindow, value float64) float64
}

type RegionPayoutHoldWindowAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldWindowFactor = (*RegionPayoutHoldWindowAdjuster)(nil)

func (r *RegionPayoutHoldWindowAdjuster) Describe() string {
	return "by region"
}

func (r *RegionPayoutHoldWindowAdjuster) Adjust(item *PayoutHoldWindow, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentPayoutHoldWindowAdjuster struct {
	Percent float64
}

var _ PayoutHoldWindowFactor = (*PercentPayoutHoldWindowAdjuster)(nil)

func (p *PercentPayoutHoldWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPayoutHoldWindowAdjuster) Adjust(item *PayoutHoldWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPayoutHoldWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldWindowFactor = (*TieredPayoutHoldWindowAdjuster)(nil)

func (tphwa *TieredPayoutHoldWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphwa.Bounds))
}

func (tphwa *TieredPayoutHoldWindowAdjuster) Adjust(item *PayoutHoldWindow, value float64) float64 {
	for index := range len(tphwa.Bounds) {
		if value <= tphwa.Bounds[index] && index < len(tphwa.Rates) {
			return value * tphwa.Rates[index]
		}
	}
	return value
}

type PayoutHoldWindowStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldWindowFactor = (*PayoutHoldWindowStartsAtOffsetAdjuster)(nil)

func (p *PayoutHoldWindowStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", p.Weight)
}

func (p *PayoutHoldWindowStartsAtOffsetAdjuster) Adjust(item *PayoutHoldWindow, value float64) float64 {
	return value + float64(item.StartsAt)*p.Weight
}

// PayoutHoldWindowEngine runs the payout hold window steps in order and keeps a trace of each.
type PayoutHoldWindowEngine struct {
	Steps   []PayoutHoldWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldWindowEngine) Price(item *PayoutHoldWindow) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldWindowEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldWindowEngine) EvaluateAll(items []*PayoutHoldWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPayoutHoldWindowEngine() *PayoutHoldWindowEngine {
	return &PayoutHoldWindowEngine{
		Steps: []PayoutHoldWindowFactor{
			&RegionPayoutHoldWindowAdjuster{
				Factors: map[string]float64{"south": 1.03, "online": 0.83, "north": 1.11},
			},
			&PercentPayoutHoldWindowAdjuster{Percent: 4.8},
			&TieredPayoutHoldWindowAdjuster{
				Bounds: []float64{984.0, 2068.0, 3902.0, 8928.0},
				Rates:  []float64{1.08, 0.83, 1.0, 0.81},
			},
			&PayoutHoldWindowStartsAtOffsetAdjuster{Weight: 1.74},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 36617.4,
	}
}

// PayoutHoldWindowView how screens and exports show a payout hold window.
type PayoutHoldWindowView struct {
	Code         string
	LabelText    string
	DiscountText string
	Region       string
	Channel      string
	StartsAtText string
	Cost         string
	StatusLabel  string
}

func ToPayoutHoldWindowView(item *PayoutHoldWindow) *PayoutHoldWindowView {
	return &PayoutHoldWindowView{
		Code:         item.Code,
		LabelText:    item.Label,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Region:       item.Region,
		Channel:      text.Truncate(item.Channel, 64),
		StartsAtText: strconv.Itoa(item.StartsAt),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldWindowViews(items []*PayoutHoldWindow) []*PayoutHoldWindowView {
	views := []*PayoutHoldWindowView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldWindowView(item))
	}
	return views
}

func SumPayoutHoldWindowView(view *PayoutHoldWindowView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedDiscount + float64(parsedStartsAt) + parsedCost, nil
}

// PayoutHoldWindowService moves payout hold windows through their life cycle and keeps a journal of what it
// did.
type PayoutHoldWindowService struct {
	Store     PayoutHoldWindowStore
	Validator *PayoutHoldWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PayoutHoldWindowEngine
}

func (p *PayoutHoldWindowService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldWindowService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold window %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldWindowStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PayoutHoldWindowService) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold window %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldWindowStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PayoutHoldWindowService) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("payout hold window %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PayoutHoldWindowService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPayoutHoldWindowService(store PayoutHoldWindowStore, clockValue clock.Clock) *PayoutHoldWindowService {
	return &PayoutHoldWindowService{
		Store:     store,
		Validator: DefaultPayoutHoldWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPayoutHoldWindowEngine(),
	}
}

// ClassifyPayoutHoldWindow names the band a payout hold window score falls in.
func ClassifyPayoutHoldWindow(score float64) string {
	if score < 30.7 {
		return "minimal"
	}
	if score < 43.0 {
		return "high"
	}
	if score < 47.3 {
		return "ok"
	}
	if score < 64.3 {
		return "elevated"
	}
	return "low"
}

// ProbePayoutHoldWindow runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldWindow() int {
	policy := retry.DefaultPolicy("payout-hold-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePayoutHoldWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
