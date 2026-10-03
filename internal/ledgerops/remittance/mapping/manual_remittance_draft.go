package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualRemittanceDraftStatus where a manual remittance draft is in its life cycle.
type ManualRemittanceDraftStatus string

const (
	ManualRemittanceDraftStatusDraft     ManualRemittanceDraftStatus = "draft"
	ManualRemittanceDraftStatusPending   ManualRemittanceDraftStatus = "pending"
	ManualRemittanceDraftStatusActive    ManualRemittanceDraftStatus = "active"
	ManualRemittanceDraftStatusSuspended ManualRemittanceDraftStatus = "suspended"
	ManualRemittanceDraftStatusClosed    ManualRemittanceDraftStatus = "closed"
)

// ManualRemittanceDraft is a manual remittance draft as the remittance team keeps it.
type ManualRemittanceDraft struct {
	Code     string
	Label    string
	Rate     float64
	Ratio    float64
	Budget   float64
	Aisle    string
	PackSize int
	Status   ManualRemittanceDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualRemittanceDraft) IsTerminal() bool {
	switch m.Status {
	case ManualRemittanceDraftStatusClosed:
		return true
	}
	return false
}

func (m *ManualRemittanceDraft) CanMoveTo(next ManualRemittanceDraftStatus) bool {
	switch m.Status {
	case ManualRemittanceDraftStatusDraft:
		return next == ManualRemittanceDraftStatusSuspended
	case ManualRemittanceDraftStatusPending:
		switch next {
		case ManualRemittanceDraftStatusActive, ManualRemittanceDraftStatusSuspended:
			return true
		}
		return false
	case ManualRemittanceDraftStatusActive:
		return next == ManualRemittanceDraftStatusSuspended
	case ManualRemittanceDraftStatusSuspended:
		switch next {
		case ManualRemittanceDraftStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (m *ManualRemittanceDraft) MoveTo(next ManualRemittanceDraftStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual remittance draft %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualRemittanceDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual remittance draft", m.Code)
}

func (m *ManualRemittanceDraft) WeightedTotal() float64 {
	return math.Round(m.Rate*float64(m.PackSize)*100) / 100
}

func (m *ManualRemittanceDraft) Copy() *ManualRemittanceDraft {
	return &ManualRemittanceDraft{
		Code:     m.Code,
		Label:    m.Label,
		Rate:     m.Rate,
		Ratio:    m.Ratio,
		Budget:   m.Budget,
		Aisle:    m.Aisle,
		PackSize: m.PackSize,
		Status:   m.Status,
	}
}

func (m *ManualRemittanceDraft) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualRemittanceDraft starts a manual remittance draft in status draft.
func NewManualRemittanceDraft(code string, label string) *ManualRemittanceDraft {
	return &ManualRemittanceDraft{
		Code:     code,
		Label:    label,
		Rate:     0.0,
		Ratio:    0.0,
		Budget:   0.0,
		Aisle:    "",
		PackSize: 0,
		Status:   ManualRemittanceDraftStatusDraft,
	}
}

// ManualRemittanceDraftRule is a rule a manual remittance draft must pass. Check returns its problems, or
// none.
type ManualRemittanceDraftRule interface {
	Check(item *ManualRemittanceDraft) []string
}

type ManualRemittanceDraftCodeLengthRule struct {
	MaxLength int
}

var _ ManualRemittanceDraftRule = (*ManualRemittanceDraftCodeLengthRule)(nil)

func (m *ManualRemittanceDraftCodeLengthRule) Check(item *ManualRemittanceDraft) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualRemittanceDraftAllowedCodeRule struct {
	Allowed []string
}

var _ ManualRemittanceDraftRule = (*ManualRemittanceDraftAllowedCodeRule)(nil)

func (m *ManualRemittanceDraftAllowedCodeRule) Check(item *ManualRemittanceDraft) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type ManualRemittanceDraftRequiredLabelRule struct {
	Message string
}

var _ ManualRemittanceDraftRule = (*ManualRemittanceDraftRequiredLabelRule)(nil)

func (m *ManualRemittanceDraftRequiredLabelRule) Check(item *ManualRemittanceDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualRemittanceDraftLabelLengthRule struct {
	MaxLength int
}

var _ ManualRemittanceDraftRule = (*ManualRemittanceDraftLabelLengthRule)(nil)

func (m *ManualRemittanceDraftLabelLengthRule) Check(item *ManualRemittanceDraft) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualRemittanceDraftPackSizeRangeRule struct {
	Min int
	Max int
}

var _ ManualRemittanceDraftRule = (*ManualRemittanceDraftPackSizeRangeRule)(nil)

func (m *ManualRemittanceDraftPackSizeRangeRule) Check(item *ManualRemittanceDraft) []string {
	value := item.PackSize
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, m.Max))
	}
	return problems
}

type ManualRemittanceDraftCodePrefixRule struct {
	Prefix string
}

var _ ManualRemittanceDraftRule = (*ManualRemittanceDraftCodePrefixRule)(nil)

func (m *ManualRemittanceDraftCodePrefixRule) Check(item *ManualRemittanceDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

// ManualRemittanceDraftValidator runs every rule of a manual remittance draft.
type ManualRemittanceDraftValidator struct {
	Rules []ManualRemittanceDraftRule
}

func (m *ManualRemittanceDraftValidator) Validate(item *ManualRemittanceDraft) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualRemittanceDraftValidator) RequireValid(item *ManualRemittanceDraft) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualRemittanceDraftValidator) ValidateAll(items []*ManualRemittanceDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualRemittanceDraftValidator() *ManualRemittanceDraftValidator {
	return &ManualRemittanceDraftValidator{
		Rules: []ManualRemittanceDraftRule{
			&ManualRemittanceDraftCodeLengthRule{MaxLength: 255},
			&ManualRemittanceDraftAllowedCodeRule{Allowed: []string{"manual", "default"}},
			&ManualRemittanceDraftRequiredLabelRule{Message: "manual remittance draft needs an entry"},
			&ManualRemittanceDraftLabelLengthRule{MaxLength: 1000},
			&ManualRemittanceDraftPackSizeRangeRule{Min: 32, Max: 64},
			&ManualRemittanceDraftCodePrefixRule{Prefix: "X"},
		},
	}
}

// ManualRemittanceDraftStore keeps manual remittance drafts by code.
type ManualRemittanceDraftStore interface {
	Find(code string) (*ManualRemittanceDraft, bool)
	Save(item *ManualRemittanceDraft)
	Remove(code string) bool
	List() []*ManualRemittanceDraft
}

// MemoryManualRemittanceDraftStore keeps records in memory, in the order they were first saved.
type MemoryManualRemittanceDraftStore struct {
	Items map[string]*ManualRemittanceDraft
	Order []string
}

var _ ManualRemittanceDraftStore = (*MemoryManualRemittanceDraftStore)(nil)

func (m *MemoryManualRemittanceDraftStore) Find(code string) (*ManualRemittanceDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualRemittanceDraftStore) Save(item *ManualRemittanceDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualRemittanceDraftStore) Remove(code string) bool {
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

func (m *MemoryManualRemittanceDraftStore) List() []*ManualRemittanceDraft {
	out := []*ManualRemittanceDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualRemittanceDraftStore() ManualRemittanceDraftStore {
	return &MemoryManualRemittanceDraftStore{Items: map[string]*ManualRemittanceDraft{}, Order: []string{}}
}

// CachedManualRemittanceDraftStore serves reads from a short-lived cache in front of another store.
type CachedManualRemittanceDraftStore struct {
	Inner  ManualRemittanceDraftStore
	Cache  *cache.TTLCache[*ManualRemittanceDraft]
	Hits   int
	Misses int
}

var _ ManualRemittanceDraftStore = (*CachedManualRemittanceDraftStore)(nil)

func (c *CachedManualRemittanceDraftStore) Find(code string) (*ManualRemittanceDraft, bool) {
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

func (c *CachedManualRemittanceDraftStore) Save(item *ManualRemittanceDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualRemittanceDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualRemittanceDraftStore) List() []*ManualRemittanceDraft {
	return c.Inner.List()
}

func NewCachedManualRemittanceDraftStore(inner ManualRemittanceDraftStore, ttl int, clockValue clock.Clock) ManualRemittanceDraftStore {
	return &CachedManualRemittanceDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualRemittanceDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualRemittanceDraftQuery selects manual remittance drafts. Empty fields match all.
type ManualRemittanceDraftQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (m *ManualRemittanceDraftQuery) Matches(item *ManualRemittanceDraft) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Rate < m.MinRate {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualRemittanceDraftQuery) Apply(items []*ManualRemittanceDraft) []*ManualRemittanceDraft {
	matched := collections.Filter(items, func(candidate *ManualRemittanceDraft) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualRemittanceDrafts(store ManualRemittanceDraftStore, query *ManualRemittanceDraftQuery) []*ManualRemittanceDraft {
	return query.Apply(store.List())
}

// ManualRemittanceDraftView how screens and exports show a manual remittance draft.
type ManualRemittanceDraftView struct {
	Code        string
	Label       string
	Rate        string
	Ratio       string
	Budget      string
	Aisle       string
	PackSize    string
	StatusLabel string
}

func ToManualRemittanceDraftView(item *ManualRemittanceDraft) *ManualRemittanceDraftView {
	return &ManualRemittanceDraftView{
		Code:        item.Code,
		Label:       item.Label,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Aisle:       item.Aisle,
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualRemittanceDraftViews(items []*ManualRemittanceDraft) []*ManualRemittanceDraftView {
	views := []*ManualRemittanceDraftView{}
	for _, item := range items {
		views = append(views, ToManualRemittanceDraftView(item))
	}
	return views
}

func SumManualRemittanceDraftView(view *ManualRemittanceDraftView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedRate + parsedRatio + parsedBudget, nil
}

// ManualRemittanceDraftReport totals of manual remittance drafts by label.
type ManualRemittanceDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualRemittanceDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualRemittanceDraftReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualRemittanceDraftReport(title string, items []*ManualRemittanceDraft, clockValue clock.Clock) *ManualRemittanceDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &ManualRemittanceDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualRemittanceDraftBudgetFit counts how many amounts fit in a budget of 12141.0, in order.
func ManualRemittanceDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 12141.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeManualRemittanceDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeManualRemittanceDraft runs the default retry policy against a probe that succeeds late.
func ProbeManualRemittanceDraft() int {
	policy := retry.DefaultPolicy("manual-remittance-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
