// Package agreement holds the handover agreement records of storeops's handover work, and the rules, stores,
// and calculations around them.
package agreement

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

// HandoverAgreementStatus where a handover agreement is in its life cycle.
type HandoverAgreementStatus string

const (
	HandoverAgreementStatusDraft     HandoverAgreementStatus = "draft"
	HandoverAgreementStatusPending   HandoverAgreementStatus = "pending"
	HandoverAgreementStatusActive    HandoverAgreementStatus = "active"
	HandoverAgreementStatusSuspended HandoverAgreementStatus = "suspended"
	HandoverAgreementStatusClosed    HandoverAgreementStatus = "closed"
)

// HandoverAgreement is one handover agreement, with what the planners need to act on it.
type HandoverAgreement struct {
	Code      string
	Name      string
	Threshold float64
	Rate      float64
	ShelfCode string
	PackSize  int
	Archived  bool
	Weight    float64
	Pinned    bool
	Status    HandoverAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverAgreement) IsTerminal() bool {
	switch h.Status {
	case HandoverAgreementStatusClosed:
		return true
	}
	return false
}

func (h *HandoverAgreement) CanMoveTo(next HandoverAgreementStatus) bool {
	switch h.Status {
	case HandoverAgreementStatusDraft:
		switch next {
		case HandoverAgreementStatusActive:
			return true
		}
		return false
	case HandoverAgreementStatusPending:
		return next == HandoverAgreementStatusActive
	case HandoverAgreementStatusActive:
		return next == HandoverAgreementStatusSuspended || next == HandoverAgreementStatusClosed
	case HandoverAgreementStatusSuspended:
		switch next {
		case HandoverAgreementStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverAgreement) MoveTo(next HandoverAgreementStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover agreement %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverAgreement) Label() string {
	return fmt.Sprintf("%v %v", "handover agreement", h.Code)
}

func (h *HandoverAgreement) NetLoad() float64 {
	return math.Round(h.Threshold*h.Weight*100) / 100
}

func (h *HandoverAgreement) Copy() *HandoverAgreement {
	return &HandoverAgreement{
		Code:      h.Code,
		Name:      h.Name,
		Threshold: h.Threshold,
		Rate:      h.Rate,
		ShelfCode: h.ShelfCode,
		PackSize:  h.PackSize,
		Archived:  h.Archived,
		Weight:    h.Weight,
		Pinned:    h.Pinned,
		Status:    h.Status,
	}
}

func (h *HandoverAgreement) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoverAgreement starts a handover agreement in status draft.
func NewHandoverAgreement(code string, name string) *HandoverAgreement {
	return &HandoverAgreement{
		Code:      code,
		Name:      name,
		Threshold: 0.0,
		Rate:      0.0,
		ShelfCode: "",
		PackSize:  0,
		Archived:  false,
		Weight:    0.0,
		Pinned:    false,
		Status:    HandoverAgreementStatusDraft,
	}
}

// HandoverAgreementRule is a rule a handover agreement must pass. Check returns its problems, or none.
type HandoverAgreementRule interface {
	Check(item *HandoverAgreement) []string
}

type HandoverAgreementRateRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverAgreementRule = (*HandoverAgreementRateRangeRule)(nil)

func (h *HandoverAgreementRateRangeRule) Check(item *HandoverAgreement) []string {
	value := item.Rate
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverAgreementWeightRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverAgreementRule = (*HandoverAgreementWeightRangeRule)(nil)

func (h *HandoverAgreementWeightRangeRule) Check(item *HandoverAgreement) []string {
	value := item.Weight
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverAgreementRequiredNameRule struct {
	Message string
}

var _ HandoverAgreementRule = (*HandoverAgreementRequiredNameRule)(nil)

func (h *HandoverAgreementRequiredNameRule) Check(item *HandoverAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoverAgreementValidator runs every rule of a handover agreement.
type HandoverAgreementValidator struct {
	Rules []HandoverAgreementRule
}

func (h *HandoverAgreementValidator) Validate(item *HandoverAgreement) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverAgreementValidator) RequireValid(item *HandoverAgreement) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverAgreementValidator) ValidateAll(items []*HandoverAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverAgreementValidator() *HandoverAgreementValidator {
	return &HandoverAgreementValidator{
		Rules: []HandoverAgreementRule{
			&HandoverAgreementRateRangeRule{Min: 4.6, Max: 2766.8},
			&HandoverAgreementWeightRangeRule{Min: 4.8, Max: 2952.1},
			&HandoverAgreementRequiredNameRule{Message: "handover agreement needs a value"},
		},
	}
}

// HandoverAgreementStore keeps handover agreements by code.
type HandoverAgreementStore interface {
	Find(code string) (*HandoverAgreement, bool)
	Save(item *HandoverAgreement)
	Remove(code string) bool
	List() []*HandoverAgreement
}

// MemoryHandoverAgreementStore keeps records in memory, in the order they were first saved.
type MemoryHandoverAgreementStore struct {
	Items map[string]*HandoverAgreement
	Order []string
}

var _ HandoverAgreementStore = (*MemoryHandoverAgreementStore)(nil)

func (m *MemoryHandoverAgreementStore) Find(code string) (*HandoverAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverAgreementStore) Save(item *HandoverAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverAgreementStore) Remove(code string) bool {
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

func (m *MemoryHandoverAgreementStore) List() []*HandoverAgreement {
	out := []*HandoverAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverAgreementStore() HandoverAgreementStore {
	return &MemoryHandoverAgreementStore{Items: map[string]*HandoverAgreement{}, Order: []string{}}
}

// CachedHandoverAgreementStore serves reads from a short-lived cache in front of another store.
type CachedHandoverAgreementStore struct {
	Inner  HandoverAgreementStore
	Cache  *cache.TTLCache[*HandoverAgreement]
	Hits   int
	Misses int
}

var _ HandoverAgreementStore = (*CachedHandoverAgreementStore)(nil)

func (c *CachedHandoverAgreementStore) Find(code string) (*HandoverAgreement, bool) {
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

func (c *CachedHandoverAgreementStore) Save(item *HandoverAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverAgreementStore) List() []*HandoverAgreement {
	return c.Inner.List()
}

func NewCachedHandoverAgreementStore(inner HandoverAgreementStore, ttl int, clockValue clock.Clock) HandoverAgreementStore {
	return &CachedHandoverAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverAgreementQuery selects handover agreements. Empty fields match all.
type HandoverAgreementQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (h *HandoverAgreementQuery) Matches(item *HandoverAgreement) bool {
	if h.Name != "" && text.Normalize(item.Name) != text.Normalize(h.Name) {
		return false
	}
	if item.Weight < h.MinWeight {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverAgreementQuery) Apply(items []*HandoverAgreement) []*HandoverAgreement {
	matched := collections.Filter(items, func(candidate *HandoverAgreement) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverAgreements(store HandoverAgreementStore, query *HandoverAgreementQuery) []*HandoverAgreement {
	return query.Apply(store.List())
}

// HandoverAgreementView how screens and exports show a handover agreement.
type HandoverAgreementView struct {
	Code         string
	NameText     string
	Threshold    string
	Rate         string
	ShelfCode    string
	PackSizeText string
	Archived     string
	Weight       string
	Pinned       string
	StatusLabel  string
}

func ToHandoverAgreementView(item *HandoverAgreement) *HandoverAgreementView {
	return &HandoverAgreementView{
		Code:         item.Code,
		NameText:     text.Truncate(item.Name, 40),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ShelfCode:    text.Truncate(item.ShelfCode, 80),
		PackSizeText: strconv.Itoa(item.PackSize),
		Archived:     fmt.Sprintf("%v", item.Archived),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverAgreementViews(items []*HandoverAgreement) []*HandoverAgreementView {
	views := []*HandoverAgreementView{}
	for _, item := range items {
		views = append(views, ToHandoverAgreementView(item))
	}
	return views
}

func SumHandoverAgreementView(view *HandoverAgreementView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedThreshold + parsedRate + float64(parsedPackSize), nil
}

// HandoverAgreementReport totals of handover agreements by name.
type HandoverAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverAgreementReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoverAgreementReport(title string, items []*HandoverAgreement, clockValue clock.Clock) *HandoverAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &HandoverAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// HandoverAgreementCoordinator moves handover agreements through their life cycle and keeps a journal of what
// it did.
type HandoverAgreementCoordinator struct {
	Store     HandoverAgreementStore
	Validator *HandoverAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoverAgreementCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverAgreementCoordinator) Advance(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover agreement %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverAgreementStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (h *HandoverAgreementCoordinator) Complete(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover agreement %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverAgreementStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (h *HandoverAgreementCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoverAgreementCoordinator(store HandoverAgreementStore, clockValue clock.Clock) *HandoverAgreementCoordinator {
	return &HandoverAgreementCoordinator{
		Store:     store,
		Validator: DefaultHandoverAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeHandoverAgreement runs the default retry policy against a probe that succeeds late.
func ProbeHandoverAgreement() int {
	policy := retry.DefaultPolicy("handover-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeHandoverAgreementCode puts a handover agreement code in its canonical HA- form.
func NormalizeHandoverAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HA-") {
		return clean
	}
	return fmt.Sprintf("HA-%v", strings.ReplaceAll(clean, " ", "-"))
}
