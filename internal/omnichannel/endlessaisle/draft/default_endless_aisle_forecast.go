package draft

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

// DefaultEndlessAisleForecastStatus where a default endless aisle forecast is in its life cycle.
type DefaultEndlessAisleForecastStatus string

const (
	DefaultEndlessAisleForecastStatusIdle     DefaultEndlessAisleForecastStatus = "idle"
	DefaultEndlessAisleForecastStatusWarming  DefaultEndlessAisleForecastStatus = "warming"
	DefaultEndlessAisleForecastStatusReady    DefaultEndlessAisleForecastStatus = "ready"
	DefaultEndlessAisleForecastStatusDraining DefaultEndlessAisleForecastStatus = "draining"
	DefaultEndlessAisleForecastStatusStopped  DefaultEndlessAisleForecastStatus = "stopped"
)

// DefaultEndlessAisleForecast is a default endless aisle forecast as the endless aisle team keeps it.
type DefaultEndlessAisleForecast struct {
	Code         string
	Label        string
	Maximum      float64
	Discount     float64
	StartsAt     int
	Approved     bool
	BasketSize   int
	Limit        int
	PackSize     int
	LeadTimeDays int
	Status       DefaultEndlessAisleForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultEndlessAisleForecast) IsTerminal() bool {
	switch d.Status {
	case DefaultEndlessAisleForecastStatusStopped:
		return true
	}
	return false
}

func (d *DefaultEndlessAisleForecast) CanMoveTo(next DefaultEndlessAisleForecastStatus) bool {
	switch d.Status {
	case DefaultEndlessAisleForecastStatusIdle:
		return next == DefaultEndlessAisleForecastStatusWarming
	case DefaultEndlessAisleForecastStatusWarming:
		return next == DefaultEndlessAisleForecastStatusReady
	case DefaultEndlessAisleForecastStatusReady:
		switch next {
		case DefaultEndlessAisleForecastStatusDraining:
			return true
		}
		return false
	case DefaultEndlessAisleForecastStatusDraining:
		switch next {
		case DefaultEndlessAisleForecastStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultEndlessAisleForecast) MoveTo(next DefaultEndlessAisleForecastStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default endless aisle forecast %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultEndlessAisleForecast) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DefaultEndlessAisleForecast) EffectiveValue() float64 {
	return math.Round((d.Discount+float64(d.BasketSize))*100) / 100
}

func (d *DefaultEndlessAisleForecast) Copy() *DefaultEndlessAisleForecast {
	return &DefaultEndlessAisleForecast{
		Code:         d.Code,
		Label:        d.Label,
		Maximum:      d.Maximum,
		Discount:     d.Discount,
		StartsAt:     d.StartsAt,
		Approved:     d.Approved,
		BasketSize:   d.BasketSize,
		Limit:        d.Limit,
		PackSize:     d.PackSize,
		LeadTimeDays: d.LeadTimeDays,
		Status:       d.Status,
	}
}

func (d *DefaultEndlessAisleForecast) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultEndlessAisleForecast starts a default endless aisle forecast in status idle.
func NewDefaultEndlessAisleForecast(code string, label string) *DefaultEndlessAisleForecast {
	return &DefaultEndlessAisleForecast{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		Discount:     0.0,
		StartsAt:     0,
		Approved:     false,
		BasketSize:   0,
		Limit:        0,
		PackSize:     0,
		LeadTimeDays: 0,
		Status:       DefaultEndlessAisleForecastStatusIdle,
	}
}

// DefaultEndlessAisleForecastRule is a rule a default endless aisle forecast must pass. Check returns its
// problems, or none.
type DefaultEndlessAisleForecastRule interface {
	Check(item *DefaultEndlessAisleForecast) []string
}

type DefaultEndlessAisleForecastApprovedGuardRule struct {
	Limit float64
}

var _ DefaultEndlessAisleForecastRule = (*DefaultEndlessAisleForecastApprovedGuardRule)(nil)

func (d *DefaultEndlessAisleForecastApprovedGuardRule) Check(item *DefaultEndlessAisleForecast) []string {
	if item.Approved && item.Maximum > d.Limit {
		return []string{fmt.Sprintf("maximum %v exceeds %v while approved", item.Maximum, d.Limit)}
	}
	return []string{}
}

type DefaultEndlessAisleForecastRequiredLabelRule struct {
	Message string
}

var _ DefaultEndlessAisleForecastRule = (*DefaultEndlessAisleForecastRequiredLabelRule)(nil)

func (d *DefaultEndlessAisleForecastRequiredLabelRule) Check(item *DefaultEndlessAisleForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultEndlessAisleForecastAllowedLabelRule struct {
	Allowed []string
}

var _ DefaultEndlessAisleForecastRule = (*DefaultEndlessAisleForecastAllowedLabelRule)(nil)

func (d *DefaultEndlessAisleForecastAllowedLabelRule) Check(item *DefaultEndlessAisleForecast) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is duplicated", item.Label)}
	}
	return []string{}
}

type DefaultEndlessAisleForecastBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultEndlessAisleForecastRule = (*DefaultEndlessAisleForecastBasketSizeRangeRule)(nil)

func (d *DefaultEndlessAisleForecastBasketSizeRangeRule) Check(item *DefaultEndlessAisleForecast) []string {
	value := item.BasketSize
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DefaultEndlessAisleForecastValidator runs every rule of a default endless aisle forecast.
type DefaultEndlessAisleForecastValidator struct {
	Rules []DefaultEndlessAisleForecastRule
}

func (d *DefaultEndlessAisleForecastValidator) Validate(item *DefaultEndlessAisleForecast) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultEndlessAisleForecastValidator) RequireValid(item *DefaultEndlessAisleForecast) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultEndlessAisleForecastValidator) ValidateAll(items []*DefaultEndlessAisleForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultEndlessAisleForecastValidator() *DefaultEndlessAisleForecastValidator {
	return &DefaultEndlessAisleForecastValidator{
		Rules: []DefaultEndlessAisleForecastRule{
			&DefaultEndlessAisleForecastApprovedGuardRule{Limit: 4.1},
			&DefaultEndlessAisleForecastRequiredLabelRule{
				Message: "default endless aisle forecast needs an entry",
			},
			&DefaultEndlessAisleForecastAllowedLabelRule{Allowed: []string{}},
			&DefaultEndlessAisleForecastBasketSizeRangeRule{Min: 80, Max: 1000},
		},
	}
}

// DefaultEndlessAisleForecastStore keeps default endless aisle forecasts by code.
type DefaultEndlessAisleForecastStore interface {
	Find(code string) (*DefaultEndlessAisleForecast, bool)
	Save(item *DefaultEndlessAisleForecast)
	Remove(code string) bool
	List() []*DefaultEndlessAisleForecast
}

// MemoryDefaultEndlessAisleForecastStore keeps records in memory, in the order they were first saved.
type MemoryDefaultEndlessAisleForecastStore struct {
	Items map[string]*DefaultEndlessAisleForecast
	Order []string
}

var _ DefaultEndlessAisleForecastStore = (*MemoryDefaultEndlessAisleForecastStore)(nil)

func (m *MemoryDefaultEndlessAisleForecastStore) Find(code string) (*DefaultEndlessAisleForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultEndlessAisleForecastStore) Save(item *DefaultEndlessAisleForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultEndlessAisleForecastStore) Remove(code string) bool {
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

func (m *MemoryDefaultEndlessAisleForecastStore) List() []*DefaultEndlessAisleForecast {
	out := []*DefaultEndlessAisleForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultEndlessAisleForecastStore() DefaultEndlessAisleForecastStore {
	return &MemoryDefaultEndlessAisleForecastStore{
		Items: map[string]*DefaultEndlessAisleForecast{},
		Order: []string{},
	}
}

// CachedDefaultEndlessAisleForecastStore serves reads from a short-lived cache in front of another store.
type CachedDefaultEndlessAisleForecastStore struct {
	Inner  DefaultEndlessAisleForecastStore
	Cache  *cache.TTLCache[*DefaultEndlessAisleForecast]
	Hits   int
	Misses int
}

var _ DefaultEndlessAisleForecastStore = (*CachedDefaultEndlessAisleForecastStore)(nil)

func (c *CachedDefaultEndlessAisleForecastStore) Find(code string) (*DefaultEndlessAisleForecast, bool) {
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

func (c *CachedDefaultEndlessAisleForecastStore) Save(item *DefaultEndlessAisleForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultEndlessAisleForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultEndlessAisleForecastStore) List() []*DefaultEndlessAisleForecast {
	return c.Inner.List()
}

func NewCachedDefaultEndlessAisleForecastStore(inner DefaultEndlessAisleForecastStore, ttl int, clockValue clock.Clock) DefaultEndlessAisleForecastStore {
	return &CachedDefaultEndlessAisleForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultEndlessAisleForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultEndlessAisleForecastQuery selects default endless aisle forecasts. Empty fields match all.
type DefaultEndlessAisleForecastQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DefaultEndlessAisleForecastQuery) Matches(item *DefaultEndlessAisleForecast) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultEndlessAisleForecastQuery) Apply(items []*DefaultEndlessAisleForecast) []*DefaultEndlessAisleForecast {
	matched := collections.Filter(items, func(candidate *DefaultEndlessAisleForecast) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultEndlessAisleForecasts(store DefaultEndlessAisleForecastStore, query *DefaultEndlessAisleForecastQuery) []*DefaultEndlessAisleForecast {
	return query.Apply(store.List())
}

// DefaultEndlessAisleForecastView how screens and exports show a default endless aisle forecast.
type DefaultEndlessAisleForecastView struct {
	Code         string
	LabelText    string
	Maximum      string
	Discount     string
	StartsAt     string
	ApprovedText string
	BasketSize   string
	Limit        string
	PackSize     string
	LeadTimeDays string
	StatusLabel  string
}

func ToDefaultEndlessAisleForecastView(item *DefaultEndlessAisleForecast) *DefaultEndlessAisleForecastView {
	return &DefaultEndlessAisleForecastView{
		Code:         item.Code,
		LabelText:    item.Label,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StartsAt:     strconv.Itoa(item.StartsAt),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Limit:        strconv.Itoa(item.Limit),
		PackSize:     strconv.Itoa(item.PackSize),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultEndlessAisleForecastViews(items []*DefaultEndlessAisleForecast) []*DefaultEndlessAisleForecastView {
	views := []*DefaultEndlessAisleForecastView{}
	for _, item := range items {
		views = append(views, ToDefaultEndlessAisleForecastView(item))
	}
	return views
}

func SumDefaultEndlessAisleForecastView(view *DefaultEndlessAisleForecastView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedMaximum + parsedDiscount + float64(parsedStartsAt), nil
}

func DefaultEndlessAisleForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ProbeDefaultEndlessAisleForecast runs the default retry policy against a probe that succeeds late.
func ProbeDefaultEndlessAisleForecast() int {
	policy := retry.DefaultPolicy("default-endless-aisle-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeDefaultEndlessAisleForecastLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultEndlessAisleForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
