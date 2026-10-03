package group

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

// RangeReviewProposalStatus where a range review proposal is in its life cycle.
type RangeReviewProposalStatus string

const (
	RangeReviewProposalStatusDraft     RangeReviewProposalStatus = "draft"
	RangeReviewProposalStatusPending   RangeReviewProposalStatus = "pending"
	RangeReviewProposalStatusActive    RangeReviewProposalStatus = "active"
	RangeReviewProposalStatusSuspended RangeReviewProposalStatus = "suspended"
	RangeReviewProposalStatusClosed    RangeReviewProposalStatus = "closed"
)

// RangeReviewProposal is a range review proposal. Its code is unique within a tenant.
type RangeReviewProposal struct {
	Code         string
	Label        string
	Active       bool
	SKU          string
	ReorderPoint int
	Weight       float64
	Status       RangeReviewProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewProposal) IsTerminal() bool {
	switch r.Status {
	case RangeReviewProposalStatusClosed:
		return true
	}
	return false
}

func (r *RangeReviewProposal) CanMoveTo(next RangeReviewProposalStatus) bool {
	switch r.Status {
	case RangeReviewProposalStatusDraft:
		return next == RangeReviewProposalStatusClosed
	case RangeReviewProposalStatusPending:
		return next == RangeReviewProposalStatusSuspended || next == RangeReviewProposalStatusClosed
	case RangeReviewProposalStatusActive:
		return next == RangeReviewProposalStatusSuspended
	case RangeReviewProposalStatusSuspended:
		switch next {
		case RangeReviewProposalStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewProposal) MoveTo(next RangeReviewProposalStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review proposal %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewProposal) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "range review proposal", r.Code)
}

func (r *RangeReviewProposal) WeightedTotal() float64 {
	return math.Round((float64(r.ReorderPoint)+r.Weight)*100) / 100
}

func (r *RangeReviewProposal) Copy() *RangeReviewProposal {
	return &RangeReviewProposal{
		Code:         r.Code,
		Label:        r.Label,
		Active:       r.Active,
		SKU:          r.SKU,
		ReorderPoint: r.ReorderPoint,
		Weight:       r.Weight,
		Status:       r.Status,
	}
}

func (r *RangeReviewProposal) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRangeReviewProposal starts a range review proposal in status draft.
func NewRangeReviewProposal(code string, label string) *RangeReviewProposal {
	return &RangeReviewProposal{
		Code:         code,
		Label:        label,
		Active:       false,
		SKU:          "",
		ReorderPoint: 0,
		Weight:       0.0,
		Status:       RangeReviewProposalStatusDraft,
	}
}

// RangeReviewProposalRule is a rule a range review proposal must pass. Check returns its problems, or none.
type RangeReviewProposalRule interface {
	Check(item *RangeReviewProposal) []string
}

type RangeReviewProposalCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewProposalRule = (*RangeReviewProposalCodeLengthRule)(nil)

func (r *RangeReviewProposalCodeLengthRule) Check(item *RangeReviewProposal) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewProposalLabelLengthRule struct {
	MaxLength int
}

var _ RangeReviewProposalRule = (*RangeReviewProposalLabelLengthRule)(nil)

func (r *RangeReviewProposalLabelLengthRule) Check(item *RangeReviewProposal) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewProposalCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewProposalRule = (*RangeReviewProposalCodePrefixRule)(nil)

func (r *RangeReviewProposalCodePrefixRule) Check(item *RangeReviewProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewProposalSKULengthRule struct {
	MaxLength int
}

var _ RangeReviewProposalRule = (*RangeReviewProposalSKULengthRule)(nil)

func (r *RangeReviewProposalSKULengthRule) Check(item *RangeReviewProposal) []string {
	size := len(item.SKU)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewProposalValidator runs every rule of a range review proposal.
type RangeReviewProposalValidator struct {
	Rules []RangeReviewProposalRule
}

func (r *RangeReviewProposalValidator) Validate(item *RangeReviewProposal) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RangeReviewProposalValidator) RequireValid(item *RangeReviewProposal) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewProposalValidator) ValidateAll(items []*RangeReviewProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewProposalValidator() *RangeReviewProposalValidator {
	return &RangeReviewProposalValidator{
		Rules: []RangeReviewProposalRule{
			&RangeReviewProposalCodeLengthRule{MaxLength: 3600},
			&RangeReviewProposalLabelLengthRule{MaxLength: 1000},
			&RangeReviewProposalCodePrefixRule{Prefix: "OPS"},
			&RangeReviewProposalSKULengthRule{MaxLength: 255},
		},
	}
}

// RangeReviewProposalStore keeps range review proposals by code.
type RangeReviewProposalStore interface {
	Find(code string) (*RangeReviewProposal, bool)
	Save(item *RangeReviewProposal)
	Remove(code string) bool
	List() []*RangeReviewProposal
}

// MemoryRangeReviewProposalStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewProposalStore struct {
	Items map[string]*RangeReviewProposal
	Order []string
}

var _ RangeReviewProposalStore = (*MemoryRangeReviewProposalStore)(nil)

func (m *MemoryRangeReviewProposalStore) Find(code string) (*RangeReviewProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewProposalStore) Save(item *RangeReviewProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewProposalStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewProposalStore) List() []*RangeReviewProposal {
	out := []*RangeReviewProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewProposalStore() RangeReviewProposalStore {
	return &MemoryRangeReviewProposalStore{Items: map[string]*RangeReviewProposal{}, Order: []string{}}
}

// CachedRangeReviewProposalStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewProposalStore struct {
	Inner  RangeReviewProposalStore
	Cache  *cache.TTLCache[*RangeReviewProposal]
	Hits   int
	Misses int
}

var _ RangeReviewProposalStore = (*CachedRangeReviewProposalStore)(nil)

func (c *CachedRangeReviewProposalStore) Find(code string) (*RangeReviewProposal, bool) {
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

func (c *CachedRangeReviewProposalStore) Save(item *RangeReviewProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewProposalStore) List() []*RangeReviewProposal {
	return c.Inner.List()
}

func NewCachedRangeReviewProposalStore(inner RangeReviewProposalStore, ttl int, clockValue clock.Clock) RangeReviewProposalStore {
	return &CachedRangeReviewProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewProposalQuery selects range review proposals. Empty fields match all.
type RangeReviewProposalQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (r *RangeReviewProposalQuery) Matches(item *RangeReviewProposal) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Weight < r.MinWeight {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewProposalQuery) Apply(items []*RangeReviewProposal) []*RangeReviewProposal {
	matched := collections.Filter(items, func(candidate *RangeReviewProposal) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewProposals(store RangeReviewProposalStore, query *RangeReviewProposalQuery) []*RangeReviewProposal {
	return query.Apply(store.List())
}

// RangeReviewProposalView how screens and exports show a range review proposal.
type RangeReviewProposalView struct {
	Code         string
	Label        string
	Active       string
	SKUText      string
	ReorderPoint string
	Weight       string
	StatusLabel  string
}

func ToRangeReviewProposalView(item *RangeReviewProposal) *RangeReviewProposalView {
	return &RangeReviewProposalView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 120),
		Active:       fmt.Sprintf("%v", item.Active),
		SKUText:      item.SKU,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewProposalViews(items []*RangeReviewProposal) []*RangeReviewProposalView {
	views := []*RangeReviewProposalView{}
	for _, item := range items {
		views = append(views, ToRangeReviewProposalView(item))
	}
	return views
}

func SumRangeReviewProposalView(view *RangeReviewProposalView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedReorderPoint) + parsedWeight, nil
}

// RangeReviewProposalReport totals of range review proposals by label.
type RangeReviewProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewProposalReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewProposalReport(title string, items []*RangeReviewProposal, clockValue clock.Clock) *RangeReviewProposalReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &RangeReviewProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewProposalService moves range review proposals through their life cycle and keeps a journal of
// what it did.
type RangeReviewProposalService struct {
	Store     RangeReviewProposalStore
	Validator *RangeReviewProposalValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewProposalService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewProposalService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review proposal %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewProposalStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RangeReviewProposalService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review proposal %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewProposalStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RangeReviewProposalService) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRangeReviewProposalService(store RangeReviewProposalStore, clockValue clock.Clock) *RangeReviewProposalService {
	return &RangeReviewProposalService{
		Store:     store,
		Validator: DefaultRangeReviewProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRangeReviewProposal names the band a range review proposal score falls in.
func ClassifyRangeReviewProposal(score float64) string {
	if score < 6.9 {
		return "critical"
	}
	if score < 32.3 {
		return "minimal"
	}
	if score < 43.6 {
		return "high"
	}
	if score < 63.5 {
		return "elevated"
	}
	return "watch"
}

func MergeRangeReviewProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RangeReviewProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeRangeReviewProposalCode puts a range review proposal code in its canonical RRP- form.
func NormalizeRangeReviewProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRP-") {
		return clean
	}
	return fmt.Sprintf("RRP-%v", strings.ReplaceAll(clean, " ", "-"))
}
