package allocation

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

// ListingProposalStatus where a listing proposal is in its life cycle.
type ListingProposalStatus string

const (
	ListingProposalStatusDraft     ListingProposalStatus = "draft"
	ListingProposalStatusPending   ListingProposalStatus = "pending"
	ListingProposalStatusActive    ListingProposalStatus = "active"
	ListingProposalStatusSuspended ListingProposalStatus = "suspended"
	ListingProposalStatusClosed    ListingProposalStatus = "closed"
)

// ListingProposal is a listing proposal as the listing team keeps it.
type ListingProposal struct {
	Code       string
	Name       string
	UnitPrice  float64
	Attributes map[string]string
	BatchSize  int
	Region     string
	Status     ListingProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingProposal) IsTerminal() bool {
	switch l.Status {
	case ListingProposalStatusClosed:
		return true
	}
	return false
}

func (l *ListingProposal) CanMoveTo(next ListingProposalStatus) bool {
	switch l.Status {
	case ListingProposalStatusDraft:
		return next == ListingProposalStatusPending || next == ListingProposalStatusSuspended
	case ListingProposalStatusPending:
		switch next {
		case ListingProposalStatusClosed:
			return true
		}
		return false
	case ListingProposalStatusActive:
		switch next {
		case ListingProposalStatusSuspended, ListingProposalStatusClosed:
			return true
		}
		return false
	case ListingProposalStatusSuspended:
		switch next {
		case ListingProposalStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *ListingProposal) MoveTo(next ListingProposalStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing proposal %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingProposal) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *ListingProposal) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *ListingProposal) AdjustedTotal() float64 {
	return math.Round(float64(l.BatchSize)*l.UnitPrice*100) / 100
}

func (l *ListingProposal) Copy() *ListingProposal {
	return &ListingProposal{
		Code:       l.Code,
		Name:       l.Name,
		UnitPrice:  l.UnitPrice,
		Attributes: l.Attributes,
		BatchSize:  l.BatchSize,
		Region:     l.Region,
		Status:     l.Status,
	}
}

func (l *ListingProposal) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingProposal starts a listing proposal in status draft.
func NewListingProposal(code string, name string) *ListingProposal {
	return &ListingProposal{
		Code:       code,
		Name:       name,
		UnitPrice:  0.0,
		Attributes: map[string]string{},
		BatchSize:  0,
		Region:     "",
		Status:     ListingProposalStatusDraft,
	}
}

// ListingProposalRule is a rule a listing proposal must pass. Check returns its problems, or none.
type ListingProposalRule interface {
	Check(item *ListingProposal) []string
}

type ListingProposalRequiredCodeRule struct {
	Message string
}

var _ ListingProposalRule = (*ListingProposalRequiredCodeRule)(nil)

func (l *ListingProposalRequiredCodeRule) Check(item *ListingProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingProposalRequiredNameRule struct {
	Message string
}

var _ ListingProposalRule = (*ListingProposalRequiredNameRule)(nil)

func (l *ListingProposalRequiredNameRule) Check(item *ListingProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingProposalCodeLengthRule struct {
	MaxLength int
}

var _ ListingProposalRule = (*ListingProposalCodeLengthRule)(nil)

func (l *ListingProposalCodeLengthRule) Check(item *ListingProposal) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingProposalValidator runs every rule of a listing proposal.
type ListingProposalValidator struct {
	Rules []ListingProposalRule
}

func (l *ListingProposalValidator) Validate(item *ListingProposal) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingProposalValidator) RequireValid(item *ListingProposal) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingProposalValidator) ValidateAll(items []*ListingProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingProposalValidator() *ListingProposalValidator {
	return &ListingProposalValidator{
		Rules: []ListingProposalRule{
			&ListingProposalRequiredCodeRule{Message: "listing proposal needs this field"},
			&ListingProposalRequiredNameRule{Message: "listing proposal needs a value"},
			&ListingProposalCodeLengthRule{MaxLength: 255},
		},
	}
}

// ListingProposalStore keeps listing proposals by code.
type ListingProposalStore interface {
	Find(code string) (*ListingProposal, bool)
	Save(item *ListingProposal)
	Remove(code string) bool
	List() []*ListingProposal
}

// MemoryListingProposalStore keeps records in memory, in the order they were first saved.
type MemoryListingProposalStore struct {
	Items map[string]*ListingProposal
	Order []string
}

var _ ListingProposalStore = (*MemoryListingProposalStore)(nil)

func (m *MemoryListingProposalStore) Find(code string) (*ListingProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingProposalStore) Save(item *ListingProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingProposalStore) Remove(code string) bool {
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

func (m *MemoryListingProposalStore) List() []*ListingProposal {
	out := []*ListingProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingProposalStore() ListingProposalStore {
	return &MemoryListingProposalStore{Items: map[string]*ListingProposal{}, Order: []string{}}
}

// CachedListingProposalStore serves reads from a short-lived cache in front of another store.
type CachedListingProposalStore struct {
	Inner  ListingProposalStore
	Cache  *cache.TTLCache[*ListingProposal]
	Hits   int
	Misses int
}

var _ ListingProposalStore = (*CachedListingProposalStore)(nil)

func (c *CachedListingProposalStore) Find(code string) (*ListingProposal, bool) {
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

func (c *CachedListingProposalStore) Save(item *ListingProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingProposalStore) List() []*ListingProposal {
	return c.Inner.List()
}

func NewCachedListingProposalStore(inner ListingProposalStore, ttl int, clockValue clock.Clock) ListingProposalStore {
	return &CachedListingProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingProposalQuery selects listing proposals. Empty fields match all.
type ListingProposalQuery struct {
	Region       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (l *ListingProposalQuery) Matches(item *ListingProposal) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.UnitPrice < l.MinUnitPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingProposalQuery) Apply(items []*ListingProposal) []*ListingProposal {
	matched := collections.Filter(items, func(candidate *ListingProposal) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingProposals(store ListingProposalStore, query *ListingProposalQuery) []*ListingProposal {
	return query.Apply(store.List())
}

// ListingProposalStep is one step of the listing proposal calculation.
type ListingProposalStep interface {
	Describe() string
	Adjust(item *ListingProposal, value float64) float64
}

type PercentListingProposalAdjuster struct {
	Percent float64
}

var _ ListingProposalStep = (*PercentListingProposalAdjuster)(nil)

func (p *PercentListingProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingProposalAdjuster) Adjust(item *ListingProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ListingProposalUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ ListingProposalStep = (*ListingProposalUnitPriceOffsetAdjuster)(nil)

func (l *ListingProposalUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", l.Weight)
}

func (l *ListingProposalUnitPriceOffsetAdjuster) Adjust(item *ListingProposal, value float64) float64 {
	return value + item.UnitPrice*l.Weight
}

type RoundingListingProposalAdjuster struct {
	Step float64
}

var _ ListingProposalStep = (*RoundingListingProposalAdjuster)(nil)

func (r *RoundingListingProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingProposalAdjuster) Adjust(item *ListingProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ListingProposalEngine runs the listing proposal steps in order and keeps a trace of each.
type ListingProposalEngine struct {
	Steps   []ListingProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingProposalEngine) Price(item *ListingProposal) float64 {
	current := item.AdjustedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingProposalEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingProposalEngine) EvaluateAll(items []*ListingProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultListingProposalEngine() *ListingProposalEngine {
	return &ListingProposalEngine{
		Steps: []ListingProposalStep{
			&PercentListingProposalAdjuster{Percent: 17.6},
			&ListingProposalUnitPriceOffsetAdjuster{Weight: 0.58},
			&RoundingListingProposalAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 45952.4,
	}
}

// ListingProposalView how screens and exports show a listing proposal.
type ListingProposalView struct {
	Code        string
	NameText    string
	UnitPrice   string
	BatchSize   string
	RegionText  string
	StatusLabel string
}

func ToListingProposalView(item *ListingProposal) *ListingProposalView {
	return &ListingProposalView{
		Code:        item.Code,
		NameText:    item.Name,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		RegionText:  item.Region,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToListingProposalViews(items []*ListingProposal) []*ListingProposalView {
	views := []*ListingProposalView{}
	for _, item := range items {
		views = append(views, ToListingProposalView(item))
	}
	return views
}

func SumListingProposalView(view *ListingProposalView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedUnitPrice + float64(parsedBatchSize), nil
}

func ListingProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func MergeListingProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
