package draft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackOverrideStatus where a chargeback override is in its life cycle.
type ChargebackOverrideStatus string

const (
	ChargebackOverrideStatusDraft     ChargebackOverrideStatus = "draft"
	ChargebackOverrideStatusPending   ChargebackOverrideStatus = "pending"
	ChargebackOverrideStatusActive    ChargebackOverrideStatus = "active"
	ChargebackOverrideStatusSuspended ChargebackOverrideStatus = "suspended"
	ChargebackOverrideStatusClosed    ChargebackOverrideStatus = "closed"
)

// ChargebackOverride is a chargeback override as the chargeback team keeps it.
type ChargebackOverride struct {
	Code         string
	Label        string
	Visible      bool
	GraceDays    int
	Rate         float64
	Minimum      float64
	Ratio        float64
	ReorderPoint int
	Quantity     int
	Status       ChargebackOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackOverride) IsTerminal() bool {
	switch c.Status {
	case ChargebackOverrideStatusClosed:
		return true
	}
	return false
}

func (c *ChargebackOverride) CanMoveTo(next ChargebackOverrideStatus) bool {
	switch c.Status {
	case ChargebackOverrideStatusDraft:
		switch next {
		case ChargebackOverrideStatusSuspended:
			return true
		}
		return false
	case ChargebackOverrideStatusPending:
		return next == ChargebackOverrideStatusActive || next == ChargebackOverrideStatusClosed
	case ChargebackOverrideStatusActive:
		switch next {
		case ChargebackOverrideStatusClosed:
			return true
		}
		return false
	case ChargebackOverrideStatusSuspended:
		return next == ChargebackOverrideStatusClosed
	}
	return false
}

func (c *ChargebackOverride) MoveTo(next ChargebackOverrideStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback override %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackOverride) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *ChargebackOverride) ProjectedValue() float64 {
	return math.Round((c.Ratio+c.Minimum)*100) / 100
}

func (c *ChargebackOverride) Copy() *ChargebackOverride {
	return &ChargebackOverride{
		Code:         c.Code,
		Label:        c.Label,
		Visible:      c.Visible,
		GraceDays:    c.GraceDays,
		Rate:         c.Rate,
		Minimum:      c.Minimum,
		Ratio:        c.Ratio,
		ReorderPoint: c.ReorderPoint,
		Quantity:     c.Quantity,
		Status:       c.Status,
	}
}

func (c *ChargebackOverride) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackOverride starts a chargeback override in status draft.
func NewChargebackOverride(code string, label string) *ChargebackOverride {
	return &ChargebackOverride{
		Code:         code,
		Label:        label,
		Visible:      false,
		GraceDays:    0,
		Rate:         0.0,
		Minimum:      0.0,
		Ratio:        0.0,
		ReorderPoint: 0,
		Quantity:     0,
		Status:       ChargebackOverrideStatusDraft,
	}
}

// ChargebackOverrideRule is a rule a chargeback override must pass. Check returns its problems, or none.
type ChargebackOverrideRule interface {
	Check(item *ChargebackOverride) []string
}

type ChargebackOverrideLabelLengthRule struct {
	MaxLength int
}

var _ ChargebackOverrideRule = (*ChargebackOverrideLabelLengthRule)(nil)

func (c *ChargebackOverrideLabelLengthRule) Check(item *ChargebackOverride) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackOverrideAllowedCodeRule struct {
	Allowed []string
}

var _ ChargebackOverrideRule = (*ChargebackOverrideAllowedCodeRule)(nil)

func (c *ChargebackOverrideAllowedCodeRule) Check(item *ChargebackOverride) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type ChargebackOverrideRateRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackOverrideRule = (*ChargebackOverrideRateRangeRule)(nil)

func (c *ChargebackOverrideRateRangeRule) Check(item *ChargebackOverride) []string {
	value := item.Rate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, c.Max))
	}
	return problems
}

// ChargebackOverrideValidator runs every rule of a chargeback override.
type ChargebackOverrideValidator struct {
	Rules []ChargebackOverrideRule
}

func (c *ChargebackOverrideValidator) Validate(item *ChargebackOverride) []string {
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

func (c *ChargebackOverrideValidator) RequireValid(item *ChargebackOverride) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackOverrideValidator) ValidateAll(items []*ChargebackOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackOverrideValidator() *ChargebackOverrideValidator {
	return &ChargebackOverrideValidator{
		Rules: []ChargebackOverrideRule{
			&ChargebackOverrideLabelLengthRule{MaxLength: 16},
			&ChargebackOverrideAllowedCodeRule{Allowed: []string{}},
			&ChargebackOverrideRateRangeRule{Min: 2.7, Max: 4063.4},
		},
	}
}

// ChargebackOverrideStore keeps chargeback overrides by code.
type ChargebackOverrideStore interface {
	Find(code string) (*ChargebackOverride, bool)
	Save(item *ChargebackOverride)
	Remove(code string) bool
	List() []*ChargebackOverride
}

// MemoryChargebackOverrideStore keeps records in memory, in the order they were first saved.
type MemoryChargebackOverrideStore struct {
	Items map[string]*ChargebackOverride
	Order []string
}

var _ ChargebackOverrideStore = (*MemoryChargebackOverrideStore)(nil)

func (m *MemoryChargebackOverrideStore) Find(code string) (*ChargebackOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackOverrideStore) Save(item *ChargebackOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackOverrideStore) Remove(code string) bool {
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

func (m *MemoryChargebackOverrideStore) List() []*ChargebackOverride {
	out := []*ChargebackOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackOverrideStore() ChargebackOverrideStore {
	return &MemoryChargebackOverrideStore{Items: map[string]*ChargebackOverride{}, Order: []string{}}
}

// CachedChargebackOverrideStore serves reads from a short-lived cache in front of another store.
type CachedChargebackOverrideStore struct {
	Inner  ChargebackOverrideStore
	Cache  *cache.TTLCache[*ChargebackOverride]
	Hits   int
	Misses int
}

var _ ChargebackOverrideStore = (*CachedChargebackOverrideStore)(nil)

func (c *CachedChargebackOverrideStore) Find(code string) (*ChargebackOverride, bool) {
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

func (c *CachedChargebackOverrideStore) Save(item *ChargebackOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackOverrideStore) List() []*ChargebackOverride {
	return c.Inner.List()
}

func NewCachedChargebackOverrideStore(inner ChargebackOverrideStore, ttl int, clockValue clock.Clock) ChargebackOverrideStore {
	return &CachedChargebackOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackOverrideQuery selects chargeback overrides. Empty fields match all.
type ChargebackOverrideQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (c *ChargebackOverrideQuery) Matches(item *ChargebackOverride) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.ReorderPoint < c.MinReorderPoint {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackOverrideQuery) Apply(items []*ChargebackOverride) []*ChargebackOverride {
	matched := collections.Filter(items, func(candidate *ChargebackOverride) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackOverrides(store ChargebackOverrideStore, query *ChargebackOverrideQuery) []*ChargebackOverride {
	return query.Apply(store.List())
}

// ChargebackOverrideView how screens and exports show a chargeback override.
type ChargebackOverrideView struct {
	Code         string
	LabelText    string
	Visible      string
	GraceDays    string
	Rate         string
	Minimum      string
	RatioText    string
	ReorderPoint string
	QuantityText string
	StatusLabel  string
}

func ToChargebackOverrideView(item *ChargebackOverride) *ChargebackOverrideView {
	return &ChargebackOverrideView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 120),
		Visible:      fmt.Sprintf("%v", item.Visible),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackOverrideViews(items []*ChargebackOverride) []*ChargebackOverrideView {
	views := []*ChargebackOverrideView{}
	for _, item := range items {
		views = append(views, ToChargebackOverrideView(item))
	}
	return views
}

func SumChargebackOverrideView(view *ChargebackOverrideView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedGraceDays) + parsedRate + parsedMinimum, nil
}

// ClassifyChargebackOverride names the band a chargeback override score falls in.
func ClassifyChargebackOverride(score float64) string {
	if score < 57.4 {
		return "minimal"
	}
	if score < 87.4 {
		return "high"
	}
	return "medium"
}

func ChargebackOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
