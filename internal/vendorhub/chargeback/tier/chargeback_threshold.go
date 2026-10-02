package tier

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

// ChargebackThresholdStatus where a chargeback threshold is in its life cycle.
type ChargebackThresholdStatus string

const (
	ChargebackThresholdStatusNew     ChargebackThresholdStatus = "new"
	ChargebackThresholdStatusQueued  ChargebackThresholdStatus = "queued"
	ChargebackThresholdStatusRunning ChargebackThresholdStatus = "running"
	ChargebackThresholdStatusDone    ChargebackThresholdStatus = "done"
	ChargebackThresholdStatusFailed  ChargebackThresholdStatus = "failed"
)

// ChargebackThreshold is one chargeback threshold, with what the planners need to act on it.
type ChargebackThreshold struct {
	Code      string
	Label     string
	Rate      float64
	ExpiresAt int
	Discount  float64
	Status    ChargebackThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackThreshold) IsTerminal() bool {
	switch c.Status {
	case ChargebackThresholdStatusFailed:
		return true
	}
	return false
}

func (c *ChargebackThreshold) CanMoveTo(next ChargebackThresholdStatus) bool {
	switch c.Status {
	case ChargebackThresholdStatusNew:
		return next == ChargebackThresholdStatusRunning
	case ChargebackThresholdStatusQueued:
		return next == ChargebackThresholdStatusFailed
	case ChargebackThresholdStatusRunning:
		switch next {
		case ChargebackThresholdStatusFailed:
			return true
		}
		return false
	case ChargebackThresholdStatusDone:
		switch next {
		case ChargebackThresholdStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackThreshold) MoveTo(next ChargebackThresholdStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback threshold %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "chargeback threshold", c.Code)
}

func (c *ChargebackThreshold) NetValue() float64 {
	return math.Round(float64(c.ExpiresAt)*c.Rate*100) / 100
}

func (c *ChargebackThreshold) Copy() *ChargebackThreshold {
	return &ChargebackThreshold{
		Code:      c.Code,
		Label:     c.Label,
		Rate:      c.Rate,
		ExpiresAt: c.ExpiresAt,
		Discount:  c.Discount,
		Status:    c.Status,
	}
}

func (c *ChargebackThreshold) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackThreshold starts a chargeback threshold in status new.
func NewChargebackThreshold(code string, label string) *ChargebackThreshold {
	return &ChargebackThreshold{
		Code:      code,
		Label:     label,
		Rate:      0.0,
		ExpiresAt: 0,
		Discount:  0.0,
		Status:    ChargebackThresholdStatusNew,
	}
}

// ChargebackThresholdRule is a rule a chargeback threshold must pass. Check returns its problems, or none.
type ChargebackThresholdRule interface {
	Check(item *ChargebackThreshold) []string
}

type ChargebackThresholdCodePrefixRule struct {
	Prefix string
}

var _ ChargebackThresholdRule = (*ChargebackThresholdCodePrefixRule)(nil)

func (c *ChargebackThresholdCodePrefixRule) Check(item *ChargebackThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackThresholdRequiredCodeRule struct {
	Message string
}

var _ ChargebackThresholdRule = (*ChargebackThresholdRequiredCodeRule)(nil)

func (c *ChargebackThresholdRequiredCodeRule) Check(item *ChargebackThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackThresholdDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackThresholdRule = (*ChargebackThresholdDiscountRangeRule)(nil)

func (c *ChargebackThresholdDiscountRangeRule) Check(item *ChargebackThreshold) []string {
	value := item.Discount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ChargebackThresholdValidator runs every rule of a chargeback threshold.
type ChargebackThresholdValidator struct {
	Rules []ChargebackThresholdRule
}

func (c *ChargebackThresholdValidator) Validate(item *ChargebackThreshold) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackThresholdValidator) RequireValid(item *ChargebackThreshold) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackThresholdValidator) ValidateAll(items []*ChargebackThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackThresholdValidator() *ChargebackThresholdValidator {
	return &ChargebackThresholdValidator{
		Rules: []ChargebackThresholdRule{
			&ChargebackThresholdCodePrefixRule{Prefix: "ACM"},
			&ChargebackThresholdRequiredCodeRule{Message: "chargeback threshold needs a value"},
			&ChargebackThresholdDiscountRangeRule{Min: 3.1, Max: 2939.9},
		},
	}
}

// ChargebackThresholdStore keeps chargeback thresholds by code.
type ChargebackThresholdStore interface {
	Find(code string) (*ChargebackThreshold, bool)
	Save(item *ChargebackThreshold)
	Remove(code string) bool
	List() []*ChargebackThreshold
}

// MemoryChargebackThresholdStore keeps records in memory, in the order they were first saved.
type MemoryChargebackThresholdStore struct {
	Items map[string]*ChargebackThreshold
	Order []string
}

var _ ChargebackThresholdStore = (*MemoryChargebackThresholdStore)(nil)

func (m *MemoryChargebackThresholdStore) Find(code string) (*ChargebackThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackThresholdStore) Save(item *ChargebackThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackThresholdStore) Remove(code string) bool {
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

func (m *MemoryChargebackThresholdStore) List() []*ChargebackThreshold {
	out := []*ChargebackThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackThresholdStore() ChargebackThresholdStore {
	return &MemoryChargebackThresholdStore{Items: map[string]*ChargebackThreshold{}, Order: []string{}}
}

// CachedChargebackThresholdStore serves reads from a short-lived cache in front of another store.
type CachedChargebackThresholdStore struct {
	Inner  ChargebackThresholdStore
	Cache  *cache.TTLCache[*ChargebackThreshold]
	Hits   int
	Misses int
}

var _ ChargebackThresholdStore = (*CachedChargebackThresholdStore)(nil)

func (c *CachedChargebackThresholdStore) Find(code string) (*ChargebackThreshold, bool) {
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

func (c *CachedChargebackThresholdStore) Save(item *ChargebackThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackThresholdStore) List() []*ChargebackThreshold {
	return c.Inner.List()
}

func NewCachedChargebackThresholdStore(inner ChargebackThresholdStore, ttl int, clockValue clock.Clock) ChargebackThresholdStore {
	return &CachedChargebackThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackThreshold](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackThresholdQuery selects chargeback thresholds. Empty fields match all.
type ChargebackThresholdQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *ChargebackThresholdQuery) Matches(item *ChargebackThreshold) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackThresholdQuery) Apply(items []*ChargebackThreshold) []*ChargebackThreshold {
	matched := collections.Filter(items, func(candidate *ChargebackThreshold) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackThresholds(store ChargebackThresholdStore, query *ChargebackThresholdQuery) []*ChargebackThreshold {
	return query.Apply(store.List())
}

// ChargebackThresholdView how screens and exports show a chargeback threshold.
type ChargebackThresholdView struct {
	CodeText     string
	Label        string
	RateText     string
	ExpiresAt    string
	DiscountText string
	StatusLabel  string
}

func ToChargebackThresholdView(item *ChargebackThreshold) *ChargebackThresholdView {
	return &ChargebackThresholdView{
		CodeText:     text.Truncate(item.Code, 64),
		Label:        text.Truncate(item.Label, 120),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackThresholdViews(items []*ChargebackThreshold) []*ChargebackThresholdView {
	views := []*ChargebackThresholdView{}
	for _, item := range items {
		views = append(views, ToChargebackThresholdView(item))
	}
	return views
}

func SumChargebackThresholdView(view *ChargebackThresholdView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedRate + float64(parsedExpiresAt) + parsedDiscount, nil
}

// ChargebackThresholdReport totals of chargeback thresholds by label.
type ChargebackThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackThresholdReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildChargebackThresholdReport(title string, items []*ChargebackThreshold, clockValue clock.Clock) *ChargebackThresholdReport {
	groups := collections.GroupBy(items, func(entry *ChargebackThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChargebackThreshold) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ChargebackThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ChargebackThresholdDesk moves chargeback thresholds through their life cycle and keeps a journal of what it
// did.
type ChargebackThresholdDesk struct {
	Store     ChargebackThresholdStore
	Validator *ChargebackThresholdValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ChargebackThresholdDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackThresholdDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback threshold %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackThresholdStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ChargebackThresholdDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback threshold %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackThresholdStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ChargebackThresholdDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewChargebackThresholdDesk(store ChargebackThresholdStore, clockValue clock.Clock) *ChargebackThresholdDesk {
	return &ChargebackThresholdDesk{
		Store:     store,
		Validator: DefaultChargebackThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyChargebackThreshold names the band a chargeback threshold score falls in.
func ClassifyChargebackThreshold(score float64) string {
	if score < 3.8 {
		return "critical"
	}
	if score < 56.7 {
		return "minimal"
	}
	if score < 68.3 {
		return "high"
	}
	return "watch"
}

func ChargebackThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func MergeChargebackThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
