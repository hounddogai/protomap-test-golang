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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityAdjustmentStatus where a listing quality adjustment is in its life cycle.
type ListingQualityAdjustmentStatus string

const (
	ListingQualityAdjustmentStatusRequested ListingQualityAdjustmentStatus = "requested"
	ListingQualityAdjustmentStatusGranted   ListingQualityAdjustmentStatus = "granted"
	ListingQualityAdjustmentStatusRevoked   ListingQualityAdjustmentStatus = "revoked"
	ListingQualityAdjustmentStatusExpired   ListingQualityAdjustmentStatus = "expired"
)

// ListingQualityAdjustment is a listing quality adjustment as the listing quality team keeps it.
type ListingQualityAdjustment struct {
	Code      string
	Title     string
	Visible   bool
	ShelfCode string
	Active    bool
	Quantity  int
	Status    ListingQualityAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityAdjustment) IsTerminal() bool {
	switch l.Status {
	case ListingQualityAdjustmentStatusExpired:
		return true
	}
	return false
}

func (l *ListingQualityAdjustment) CanMoveTo(next ListingQualityAdjustmentStatus) bool {
	switch l.Status {
	case ListingQualityAdjustmentStatusRequested:
		return next == ListingQualityAdjustmentStatusRevoked
	case ListingQualityAdjustmentStatusGranted:
		return next == ListingQualityAdjustmentStatusRevoked || next == ListingQualityAdjustmentStatusExpired
	case ListingQualityAdjustmentStatusRevoked:
		switch next {
		case ListingQualityAdjustmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityAdjustment) MoveTo(next ListingQualityAdjustmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality adjustment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityAdjustment) Label() string {
	return fmt.Sprintf("%v %v", "listing quality adjustment", l.Code)
}

func (l *ListingQualityAdjustment) MeasuredValue() float64 {
	return float64(l.Quantity)
}

func (l *ListingQualityAdjustment) Copy() *ListingQualityAdjustment {
	return &ListingQualityAdjustment{
		Code:      l.Code,
		Title:     l.Title,
		Visible:   l.Visible,
		ShelfCode: l.ShelfCode,
		Active:    l.Active,
		Quantity:  l.Quantity,
		Status:    l.Status,
	}
}

func (l *ListingQualityAdjustment) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingQualityAdjustment starts a listing quality adjustment in status requested.
func NewListingQualityAdjustment(code string, title string) *ListingQualityAdjustment {
	return &ListingQualityAdjustment{
		Code:      code,
		Title:     title,
		Visible:   false,
		ShelfCode: "",
		Active:    false,
		Quantity:  0,
		Status:    ListingQualityAdjustmentStatusRequested,
	}
}

// ListingQualityAdjustmentRule is a rule a listing quality adjustment must pass. Check returns its problems,
// or none.
type ListingQualityAdjustmentRule interface {
	Check(item *ListingQualityAdjustment) []string
}

type ListingQualityAdjustmentRequiredShelfCodeRule struct {
	Message string
}

var _ ListingQualityAdjustmentRule = (*ListingQualityAdjustmentRequiredShelfCodeRule)(nil)

func (l *ListingQualityAdjustmentRequiredShelfCodeRule) Check(item *ListingQualityAdjustment) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityAdjustmentAllowedCodeRule struct {
	Allowed []string
}

var _ ListingQualityAdjustmentRule = (*ListingQualityAdjustmentAllowedCodeRule)(nil)

func (l *ListingQualityAdjustmentAllowedCodeRule) Check(item *ListingQualityAdjustment) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type ListingQualityAdjustmentVisibleGuardRule struct {
	Limit int
}

var _ ListingQualityAdjustmentRule = (*ListingQualityAdjustmentVisibleGuardRule)(nil)

func (l *ListingQualityAdjustmentVisibleGuardRule) Check(item *ListingQualityAdjustment) []string {
	if item.Visible && item.Quantity > l.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while visible", item.Quantity, l.Limit)}
	}
	return []string{}
}

// ListingQualityAdjustmentValidator runs every rule of a listing quality adjustment.
type ListingQualityAdjustmentValidator struct {
	Rules []ListingQualityAdjustmentRule
}

func (l *ListingQualityAdjustmentValidator) Validate(item *ListingQualityAdjustment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityAdjustmentValidator) RequireValid(item *ListingQualityAdjustment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityAdjustmentValidator) ValidateAll(items []*ListingQualityAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityAdjustmentValidator() *ListingQualityAdjustmentValidator {
	return &ListingQualityAdjustmentValidator{
		Rules: []ListingQualityAdjustmentRule{
			&ListingQualityAdjustmentRequiredShelfCodeRule{
				Message: "listing quality adjustment needs this field",
			},
			&ListingQualityAdjustmentAllowedCodeRule{Allowed: []string{"manual", "primary", "primary"}},
			&ListingQualityAdjustmentVisibleGuardRule{Limit: 1000},
		},
	}
}

// ListingQualityAdjustmentStore keeps listing quality adjustments by code.
type ListingQualityAdjustmentStore interface {
	Find(code string) (*ListingQualityAdjustment, bool)
	Save(item *ListingQualityAdjustment)
	Remove(code string) bool
	List() []*ListingQualityAdjustment
}

// MemoryListingQualityAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityAdjustmentStore struct {
	Items map[string]*ListingQualityAdjustment
	Order []string
}

var _ ListingQualityAdjustmentStore = (*MemoryListingQualityAdjustmentStore)(nil)

func (m *MemoryListingQualityAdjustmentStore) Find(code string) (*ListingQualityAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityAdjustmentStore) Save(item *ListingQualityAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryListingQualityAdjustmentStore) List() []*ListingQualityAdjustment {
	out := []*ListingQualityAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityAdjustmentStore() ListingQualityAdjustmentStore {
	return &MemoryListingQualityAdjustmentStore{
		Items: map[string]*ListingQualityAdjustment{},
		Order: []string{},
	}
}

// CachedListingQualityAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityAdjustmentStore struct {
	Inner  ListingQualityAdjustmentStore
	Cache  *cache.TTLCache[*ListingQualityAdjustment]
	Hits   int
	Misses int
}

var _ ListingQualityAdjustmentStore = (*CachedListingQualityAdjustmentStore)(nil)

func (c *CachedListingQualityAdjustmentStore) Find(code string) (*ListingQualityAdjustment, bool) {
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

func (c *CachedListingQualityAdjustmentStore) Save(item *ListingQualityAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityAdjustmentStore) List() []*ListingQualityAdjustment {
	return c.Inner.List()
}

func NewCachedListingQualityAdjustmentStore(inner ListingQualityAdjustmentStore, ttl int, clockValue clock.Clock) ListingQualityAdjustmentStore {
	return &CachedListingQualityAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityAdjustmentQuery selects listing quality adjustments. Empty fields match all.
type ListingQualityAdjustmentQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (l *ListingQualityAdjustmentQuery) Matches(item *ListingQualityAdjustment) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Quantity < l.MinQuantity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityAdjustmentQuery) Apply(items []*ListingQualityAdjustment) []*ListingQualityAdjustment {
	matched := collections.Filter(items, func(candidate *ListingQualityAdjustment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityAdjustments(store ListingQualityAdjustmentStore, query *ListingQualityAdjustmentQuery) []*ListingQualityAdjustment {
	return query.Apply(store.List())
}

// ListingQualityAdjustmentFactor is one step of the listing quality adjustment calculation.
type ListingQualityAdjustmentFactor interface {
	Describe() string
	Adjust(item *ListingQualityAdjustment, value float64) float64
}

type CapListingQualityAdjustmentAdjuster struct {
	Cap float64
}

var _ ListingQualityAdjustmentFactor = (*CapListingQualityAdjustmentAdjuster)(nil)

func (c *CapListingQualityAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityAdjustmentAdjuster) Adjust(item *ListingQualityAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingListingQualityAdjustmentAdjuster struct {
	Step float64
}

var _ ListingQualityAdjustmentFactor = (*RoundingListingQualityAdjustmentAdjuster)(nil)

func (r *RoundingListingQualityAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityAdjustmentAdjuster) Adjust(item *ListingQualityAdjustment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ListingQualityAdjustmentQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityAdjustmentFactor = (*ListingQualityAdjustmentQuantityOffsetAdjuster)(nil)

func (l *ListingQualityAdjustmentQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", l.Weight)
}

func (l *ListingQualityAdjustmentQuantityOffsetAdjuster) Adjust(item *ListingQualityAdjustment, value float64) float64 {
	return value + float64(item.Quantity)*l.Weight
}

// ListingQualityAdjustmentEngine runs the listing quality adjustment steps in order and keeps a trace of
// each.
type ListingQualityAdjustmentEngine struct {
	Steps   []ListingQualityAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityAdjustmentEngine) Compute(item *ListingQualityAdjustment) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityAdjustmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityAdjustmentEngine) EvaluateAll(items []*ListingQualityAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingQualityAdjustmentEngine() *ListingQualityAdjustmentEngine {
	return &ListingQualityAdjustmentEngine{
		Steps: []ListingQualityAdjustmentFactor{
			&CapListingQualityAdjustmentAdjuster{Cap: 29587.0},
			&RoundingListingQualityAdjustmentAdjuster{Step: 0.1},
			&ListingQualityAdjustmentQuantityOffsetAdjuster{Weight: 0.2},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 67657.9,
	}
}

// ListingQualityAdjustmentView how screens and exports show a listing quality adjustment.
type ListingQualityAdjustmentView struct {
	Code         string
	TitleText    string
	Visible      string
	ShelfCode    string
	Active       string
	QuantityText string
	StatusLabel  string
}

func ToListingQualityAdjustmentView(item *ListingQualityAdjustment) *ListingQualityAdjustmentView {
	return &ListingQualityAdjustmentView{
		Code:         item.Code,
		TitleText:    item.Title,
		Visible:      fmt.Sprintf("%v", item.Visible),
		ShelfCode:    item.ShelfCode,
		Active:       fmt.Sprintf("%v", item.Active),
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityAdjustmentViews(items []*ListingQualityAdjustment) []*ListingQualityAdjustmentView {
	views := []*ListingQualityAdjustmentView{}
	for _, item := range items {
		views = append(views, ToListingQualityAdjustmentView(item))
	}
	return views
}

func SumListingQualityAdjustmentView(view *ListingQualityAdjustmentView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

func ListingQualityAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeListingQualityAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingQualityAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
