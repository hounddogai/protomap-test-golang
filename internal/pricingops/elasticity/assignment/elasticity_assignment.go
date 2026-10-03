// Package assignment holds the elasticity assignment records of pricingops's elasticity work, and the rules,
// stores, and calculations around them.
package assignment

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

// ElasticityAssignmentStatus where a elasticity assignment is in its life cycle.
type ElasticityAssignmentStatus string

const (
	ElasticityAssignmentStatusDraft     ElasticityAssignmentStatus = "draft"
	ElasticityAssignmentStatusPending   ElasticityAssignmentStatus = "pending"
	ElasticityAssignmentStatusActive    ElasticityAssignmentStatus = "active"
	ElasticityAssignmentStatusSuspended ElasticityAssignmentStatus = "suspended"
	ElasticityAssignmentStatusClosed    ElasticityAssignmentStatus = "closed"
)

// ElasticityAssignment is a elasticity assignment as the elasticity team keeps it.
type ElasticityAssignment struct {
	Code     string
	Label    string
	VendorID string
	Ratio    float64
	SKU      string
	Status   ElasticityAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityAssignment) IsTerminal() bool {
	switch e.Status {
	case ElasticityAssignmentStatusClosed:
		return true
	}
	return false
}

func (e *ElasticityAssignment) CanMoveTo(next ElasticityAssignmentStatus) bool {
	switch e.Status {
	case ElasticityAssignmentStatusDraft:
		switch next {
		case ElasticityAssignmentStatusActive:
			return true
		}
		return false
	case ElasticityAssignmentStatusPending:
		switch next {
		case ElasticityAssignmentStatusActive, ElasticityAssignmentStatusClosed:
			return true
		}
		return false
	case ElasticityAssignmentStatusActive:
		return next == ElasticityAssignmentStatusSuspended || next == ElasticityAssignmentStatusClosed
	case ElasticityAssignmentStatusSuspended:
		return next == ElasticityAssignmentStatusClosed
	}
	return false
}

func (e *ElasticityAssignment) MoveTo(next ElasticityAssignmentStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity assignment %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", e.Code, e.Label)
}

func (e *ElasticityAssignment) MeasuredValue() float64 {
	return e.Ratio
}

func (e *ElasticityAssignment) Copy() *ElasticityAssignment {
	return &ElasticityAssignment{
		Code:     e.Code,
		Label:    e.Label,
		VendorID: e.VendorID,
		Ratio:    e.Ratio,
		SKU:      e.SKU,
		Status:   e.Status,
	}
}

func (e *ElasticityAssignment) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewElasticityAssignment starts a elasticity assignment in status draft.
func NewElasticityAssignment(code string, label string) *ElasticityAssignment {
	return &ElasticityAssignment{
		Code:     code,
		Label:    label,
		VendorID: "",
		Ratio:    0.0,
		SKU:      "",
		Status:   ElasticityAssignmentStatusDraft,
	}
}

// ElasticityAssignmentRule is a rule a elasticity assignment must pass. Check returns its problems, or none.
type ElasticityAssignmentRule interface {
	Check(item *ElasticityAssignment) []string
}

type ElasticityAssignmentRequiredVendorIDRule struct {
	Message string
}

var _ ElasticityAssignmentRule = (*ElasticityAssignmentRequiredVendorIDRule)(nil)

func (e *ElasticityAssignmentRequiredVendorIDRule) Check(item *ElasticityAssignment) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityAssignmentLabelLengthRule struct {
	MaxLength int
}

var _ ElasticityAssignmentRule = (*ElasticityAssignmentLabelLengthRule)(nil)

func (e *ElasticityAssignmentLabelLengthRule) Check(item *ElasticityAssignment) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityAssignmentRatioRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityAssignmentRule = (*ElasticityAssignmentRatioRangeRule)(nil)

func (e *ElasticityAssignmentRatioRangeRule) Check(item *ElasticityAssignment) []string {
	value := item.Ratio
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityAssignmentVendorIDLengthRule struct {
	MaxLength int
}

var _ ElasticityAssignmentRule = (*ElasticityAssignmentVendorIDLengthRule)(nil)

func (e *ElasticityAssignmentVendorIDLengthRule) Check(item *ElasticityAssignment) []string {
	size := len(item.VendorID)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityAssignmentValidator runs every rule of a elasticity assignment.
type ElasticityAssignmentValidator struct {
	Rules []ElasticityAssignmentRule
}

func (e *ElasticityAssignmentValidator) Validate(item *ElasticityAssignment) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *ElasticityAssignmentValidator) RequireValid(item *ElasticityAssignment) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityAssignmentValidator) ValidateAll(items []*ElasticityAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityAssignmentValidator() *ElasticityAssignmentValidator {
	return &ElasticityAssignmentValidator{
		Rules: []ElasticityAssignmentRule{
			&ElasticityAssignmentRequiredVendorIDRule{Message: "elasticity assignment needs an entry"},
			&ElasticityAssignmentLabelLengthRule{MaxLength: 64},
			&ElasticityAssignmentRatioRangeRule{Min: 2.6, Max: 1175.6},
			&ElasticityAssignmentVendorIDLengthRule{MaxLength: 1000},
		},
	}
}

// ElasticityAssignmentStore keeps elasticity assignments by code.
type ElasticityAssignmentStore interface {
	Find(code string) (*ElasticityAssignment, bool)
	Save(item *ElasticityAssignment)
	Remove(code string) bool
	List() []*ElasticityAssignment
}

// MemoryElasticityAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryElasticityAssignmentStore struct {
	Items map[string]*ElasticityAssignment
	Order []string
}

var _ ElasticityAssignmentStore = (*MemoryElasticityAssignmentStore)(nil)

func (m *MemoryElasticityAssignmentStore) Find(code string) (*ElasticityAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityAssignmentStore) Save(item *ElasticityAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityAssignmentStore) Remove(code string) bool {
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

func (m *MemoryElasticityAssignmentStore) List() []*ElasticityAssignment {
	out := []*ElasticityAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityAssignmentStore() ElasticityAssignmentStore {
	return &MemoryElasticityAssignmentStore{Items: map[string]*ElasticityAssignment{}, Order: []string{}}
}

// CachedElasticityAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedElasticityAssignmentStore struct {
	Inner  ElasticityAssignmentStore
	Cache  *cache.TTLCache[*ElasticityAssignment]
	Hits   int
	Misses int
}

var _ ElasticityAssignmentStore = (*CachedElasticityAssignmentStore)(nil)

func (c *CachedElasticityAssignmentStore) Find(code string) (*ElasticityAssignment, bool) {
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

func (c *CachedElasticityAssignmentStore) Save(item *ElasticityAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityAssignmentStore) List() []*ElasticityAssignment {
	return c.Inner.List()
}

func NewCachedElasticityAssignmentStore(inner ElasticityAssignmentStore, ttl int, clockValue clock.Clock) ElasticityAssignmentStore {
	return &CachedElasticityAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityAssignmentQuery selects elasticity assignments. Empty fields match all.
type ElasticityAssignmentQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (e *ElasticityAssignmentQuery) Matches(item *ElasticityAssignment) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.Ratio < e.MinRatio {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityAssignmentQuery) Apply(items []*ElasticityAssignment) []*ElasticityAssignment {
	matched := collections.Filter(items, func(candidate *ElasticityAssignment) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityAssignments(store ElasticityAssignmentStore, query *ElasticityAssignmentQuery) []*ElasticityAssignment {
	return query.Apply(store.List())
}

// ElasticityAssignmentView how screens and exports show a elasticity assignment.
type ElasticityAssignmentView struct {
	Code        string
	Label       string
	VendorID    string
	Ratio       string
	SKU         string
	StatusLabel string
}

func ToElasticityAssignmentView(item *ElasticityAssignment) *ElasticityAssignmentView {
	return &ElasticityAssignmentView{
		Code:        item.Code,
		Label:       item.Label,
		VendorID:    text.Truncate(item.VendorID, 40),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SKU:         text.Truncate(item.SKU, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityAssignmentViews(items []*ElasticityAssignment) []*ElasticityAssignmentView {
	views := []*ElasticityAssignmentView{}
	for _, item := range items {
		views = append(views, ToElasticityAssignmentView(item))
	}
	return views
}

func SumElasticityAssignmentView(view *ElasticityAssignmentView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedRatio, nil
}

// ElasticityAssignmentReport totals of elasticity assignments by label.
type ElasticityAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityAssignmentReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityAssignmentReport(title string, items []*ElasticityAssignment, clockValue clock.Clock) *ElasticityAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ElasticityAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ElasticityAssignmentBudgetFit counts how many amounts fit in a budget of 85646.0, in order.
func ElasticityAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85646.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeElasticityAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ElasticityAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
