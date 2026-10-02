// Package snapshot holds the attribution snapshot records of insights's attribution work, and the rules,
// stores, and calculations around them.
package snapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionSnapshotStatus where a attribution snapshot is in its life cycle.
type AttributionSnapshotStatus string

const (
	AttributionSnapshotStatusDraft     AttributionSnapshotStatus = "draft"
	AttributionSnapshotStatusPending   AttributionSnapshotStatus = "pending"
	AttributionSnapshotStatusActive    AttributionSnapshotStatus = "active"
	AttributionSnapshotStatusSuspended AttributionSnapshotStatus = "suspended"
	AttributionSnapshotStatusClosed    AttributionSnapshotStatus = "closed"
)

// AttributionSnapshot is a attribution snapshot as the attribution team keeps it.
type AttributionSnapshot struct {
	Code      string
	Label     string
	Ratio     float64
	VendorID  string
	Source    string
	Unit      string
	Discount  float64
	CreatedAt int
	Status    AttributionSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionSnapshot) IsTerminal() bool {
	switch a.Status {
	case AttributionSnapshotStatusClosed:
		return true
	}
	return false
}

func (a *AttributionSnapshot) CanMoveTo(next AttributionSnapshotStatus) bool {
	switch a.Status {
	case AttributionSnapshotStatusDraft:
		return next == AttributionSnapshotStatusPending
	case AttributionSnapshotStatusPending:
		switch next {
		case AttributionSnapshotStatusActive, AttributionSnapshotStatusSuspended:
			return true
		}
		return false
	case AttributionSnapshotStatusActive:
		switch next {
		case AttributionSnapshotStatusSuspended, AttributionSnapshotStatusClosed:
			return true
		}
		return false
	case AttributionSnapshotStatusSuspended:
		switch next {
		case AttributionSnapshotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionSnapshot) MoveTo(next AttributionSnapshotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution snapshot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AttributionSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "attribution snapshot", a.Code)
}

func (a *AttributionSnapshot) EffectiveExposure() float64 {
	return math.Round(float64(a.CreatedAt)*a.Discount*100) / 100
}

func (a *AttributionSnapshot) Copy() *AttributionSnapshot {
	return &AttributionSnapshot{
		Code:      a.Code,
		Label:     a.Label,
		Ratio:     a.Ratio,
		VendorID:  a.VendorID,
		Source:    a.Source,
		Unit:      a.Unit,
		Discount:  a.Discount,
		CreatedAt: a.CreatedAt,
		Status:    a.Status,
	}
}

func (a *AttributionSnapshot) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAttributionSnapshot starts a attribution snapshot in status draft.
func NewAttributionSnapshot(code string, label string) *AttributionSnapshot {
	return &AttributionSnapshot{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		VendorID:  "",
		Source:    "",
		Unit:      "",
		Discount:  0.0,
		CreatedAt: 0,
		Status:    AttributionSnapshotStatusDraft,
	}
}

// AttributionSnapshotRule is a rule a attribution snapshot must pass. Check returns its problems, or none.
type AttributionSnapshotRule interface {
	Check(item *AttributionSnapshot) []string
}

type AttributionSnapshotSourceLengthRule struct {
	MaxLength int
}

var _ AttributionSnapshotRule = (*AttributionSnapshotSourceLengthRule)(nil)

func (a *AttributionSnapshotSourceLengthRule) Check(item *AttributionSnapshot) []string {
	size := len(item.Source)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionSnapshotAllowedLabelRule struct {
	Allowed []string
}

var _ AttributionSnapshotRule = (*AttributionSnapshotAllowedLabelRule)(nil)

func (a *AttributionSnapshotAllowedLabelRule) Check(item *AttributionSnapshot) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is duplicated", item.Label)}
	}
	return []string{}
}

type AttributionSnapshotCodePrefixRule struct {
	Prefix string
}

var _ AttributionSnapshotRule = (*AttributionSnapshotCodePrefixRule)(nil)

func (a *AttributionSnapshotCodePrefixRule) Check(item *AttributionSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AttributionSnapshotRequiredCodeRule struct {
	Message string
}

var _ AttributionSnapshotRule = (*AttributionSnapshotRequiredCodeRule)(nil)

func (a *AttributionSnapshotRequiredCodeRule) Check(item *AttributionSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionSnapshotVendorIDLengthRule struct {
	MaxLength int
}

var _ AttributionSnapshotRule = (*AttributionSnapshotVendorIDLengthRule)(nil)

func (a *AttributionSnapshotVendorIDLengthRule) Check(item *AttributionSnapshot) []string {
	size := len(item.VendorID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionSnapshotDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ AttributionSnapshotRule = (*AttributionSnapshotDiscountRangeRule)(nil)

func (a *AttributionSnapshotDiscountRangeRule) Check(item *AttributionSnapshot) []string {
	value := item.Discount
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, a.Max))
	}
	return problems
}

// AttributionSnapshotValidator runs every rule of a attribution snapshot.
type AttributionSnapshotValidator struct {
	Rules []AttributionSnapshotRule
}

func (a *AttributionSnapshotValidator) Validate(item *AttributionSnapshot) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionSnapshotValidator) RequireValid(item *AttributionSnapshot) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionSnapshotValidator) ValidateAll(items []*AttributionSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionSnapshotValidator() *AttributionSnapshotValidator {
	return &AttributionSnapshotValidator{
		Rules: []AttributionSnapshotRule{
			&AttributionSnapshotSourceLengthRule{MaxLength: 64},
			&AttributionSnapshotAllowedLabelRule{Allowed: []string{}},
			&AttributionSnapshotCodePrefixRule{Prefix: "ACM"},
			&AttributionSnapshotRequiredCodeRule{Message: "attribution snapshot needs a value"},
			&AttributionSnapshotVendorIDLengthRule{MaxLength: 64},
			&AttributionSnapshotDiscountRangeRule{Min: 8.7, Max: 3751.3},
		},
	}
}

// AttributionSnapshotStore keeps attribution snapshots by code.
type AttributionSnapshotStore interface {
	Find(code string) (*AttributionSnapshot, bool)
	Save(item *AttributionSnapshot)
	Remove(code string) bool
	List() []*AttributionSnapshot
}

// MemoryAttributionSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryAttributionSnapshotStore struct {
	Items map[string]*AttributionSnapshot
	Order []string
}

var _ AttributionSnapshotStore = (*MemoryAttributionSnapshotStore)(nil)

func (m *MemoryAttributionSnapshotStore) Find(code string) (*AttributionSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionSnapshotStore) Save(item *AttributionSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionSnapshotStore) Remove(code string) bool {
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

func (m *MemoryAttributionSnapshotStore) List() []*AttributionSnapshot {
	out := []*AttributionSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionSnapshotStore() AttributionSnapshotStore {
	return &MemoryAttributionSnapshotStore{Items: map[string]*AttributionSnapshot{}, Order: []string{}}
}

// CachedAttributionSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedAttributionSnapshotStore struct {
	Inner  AttributionSnapshotStore
	Cache  *cache.TTLCache[*AttributionSnapshot]
	Hits   int
	Misses int
}

var _ AttributionSnapshotStore = (*CachedAttributionSnapshotStore)(nil)

func (c *CachedAttributionSnapshotStore) Find(code string) (*AttributionSnapshot, bool) {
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

func (c *CachedAttributionSnapshotStore) Save(item *AttributionSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionSnapshotStore) List() []*AttributionSnapshot {
	return c.Inner.List()
}

func NewCachedAttributionSnapshotStore(inner AttributionSnapshotStore, ttl int, clockValue clock.Clock) AttributionSnapshotStore {
	return &CachedAttributionSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionSnapshot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionSnapshotQuery selects attribution snapshots. Empty fields match all.
type AttributionSnapshotQuery struct {
	Source      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (a *AttributionSnapshotQuery) Matches(item *AttributionSnapshot) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.Discount < a.MinDiscount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionSnapshotQuery) Apply(items []*AttributionSnapshot) []*AttributionSnapshot {
	matched := collections.Filter(items, func(candidate *AttributionSnapshot) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionSnapshots(store AttributionSnapshotStore, query *AttributionSnapshotQuery) []*AttributionSnapshot {
	return query.Apply(store.List())
}

// AttributionSnapshotView how screens and exports show a attribution snapshot.
type AttributionSnapshotView struct {
	Code        string
	LabelText   string
	RatioText   string
	VendorID    string
	Source      string
	Unit        string
	Discount    string
	CreatedAt   string
	StatusLabel string
}

func ToAttributionSnapshotView(item *AttributionSnapshot) *AttributionSnapshotView {
	return &AttributionSnapshotView{
		Code:        text.Truncate(item.Code, 80),
		LabelText:   item.Label,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		VendorID:    text.Truncate(item.VendorID, 80),
		Source:      text.Truncate(item.Source, 120),
		Unit:        item.Unit,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionSnapshotViews(items []*AttributionSnapshot) []*AttributionSnapshotView {
	views := []*AttributionSnapshotView{}
	for _, item := range items {
		views = append(views, ToAttributionSnapshotView(item))
	}
	return views
}

func SumAttributionSnapshotView(view *AttributionSnapshotView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedRatio + parsedDiscount + float64(parsedCreatedAt), nil
}

func AttributionSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeAttributionSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeAttributionSnapshot() int {
	policy := retry.DefaultPolicy("attribution-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// AttributionSnapshotBudgetFit counts how many amounts fit in a budget of 65416.0, in order.
func AttributionSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65416.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
