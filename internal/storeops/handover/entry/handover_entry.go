// Package entry holds the handover entry records of storeops's handover work, and the rules, stores, and
// calculations around them.
package entry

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

// HandoverEntryStatus where a handover entry is in its life cycle.
type HandoverEntryStatus string

const (
	HandoverEntryStatusRequested HandoverEntryStatus = "requested"
	HandoverEntryStatusGranted   HandoverEntryStatus = "granted"
	HandoverEntryStatusRevoked   HandoverEntryStatus = "revoked"
	HandoverEntryStatusExpired   HandoverEntryStatus = "expired"
)

// HandoverEntry is one handover entry, with what the planners need to act on it.
type HandoverEntry struct {
	Code        string
	Label       string
	ExternalRef string
	Ceiling     float64
	CreatedAt   int
	Segment     string
	Score       float64
	SKU         string
	Summary     string
	Quantity    int
	Cost        float64
	Status      HandoverEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverEntry) IsTerminal() bool {
	switch h.Status {
	case HandoverEntryStatusExpired:
		return true
	}
	return false
}

func (h *HandoverEntry) CanMoveTo(next HandoverEntryStatus) bool {
	switch h.Status {
	case HandoverEntryStatusRequested:
		switch next {
		case HandoverEntryStatusGranted, HandoverEntryStatusRevoked:
			return true
		}
		return false
	case HandoverEntryStatusGranted:
		return next == HandoverEntryStatusRevoked
	case HandoverEntryStatusRevoked:
		return next == HandoverEntryStatusExpired
	}
	return false
}

func (h *HandoverEntry) MoveTo(next HandoverEntryStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover entry %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.CreatedAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverEntry) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Label)
}

func (h *HandoverEntry) NetExposure() float64 {
	return math.Round((h.Cost-h.Score)*100) / 100
}

func (h *HandoverEntry) Copy() *HandoverEntry {
	return &HandoverEntry{
		Code:        h.Code,
		Label:       h.Label,
		ExternalRef: h.ExternalRef,
		Ceiling:     h.Ceiling,
		CreatedAt:   h.CreatedAt,
		Segment:     h.Segment,
		Score:       h.Score,
		SKU:         h.SKU,
		Summary:     h.Summary,
		Quantity:    h.Quantity,
		Cost:        h.Cost,
		Status:      h.Status,
	}
}

func (h *HandoverEntry) GroupKey() string {
	return text.Normalize(h.Segment)
}

// NewHandoverEntry starts a handover entry in status requested.
func NewHandoverEntry(code string, label string) *HandoverEntry {
	return &HandoverEntry{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Ceiling:     0.0,
		CreatedAt:   0,
		Segment:     "",
		Score:       0.0,
		SKU:         "",
		Summary:     "",
		Quantity:    0,
		Cost:        0.0,
		Status:      HandoverEntryStatusRequested,
	}
}

// HandoverEntryRule is a rule a handover entry must pass. Check returns its problems, or none.
type HandoverEntryRule interface {
	Check(item *HandoverEntry) []string
}

type HandoverEntryExternalRefLengthRule struct {
	MaxLength int
}

var _ HandoverEntryRule = (*HandoverEntryExternalRefLengthRule)(nil)

func (h *HandoverEntryExternalRefLengthRule) Check(item *HandoverEntry) []string {
	size := len(item.ExternalRef)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverEntryLabelLengthRule struct {
	MaxLength int
}

var _ HandoverEntryRule = (*HandoverEntryLabelLengthRule)(nil)

func (h *HandoverEntryLabelLengthRule) Check(item *HandoverEntry) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverEntryQuantityRangeRule struct {
	Min int
	Max int
}

var _ HandoverEntryRule = (*HandoverEntryQuantityRangeRule)(nil)

func (h *HandoverEntryQuantityRangeRule) Check(item *HandoverEntry) []string {
	value := item.Quantity
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

// HandoverEntryValidator runs every rule of a handover entry.
type HandoverEntryValidator struct {
	Rules []HandoverEntryRule
}

func (h *HandoverEntryValidator) Validate(item *HandoverEntry) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoverEntryValidator) RequireValid(item *HandoverEntry) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverEntryValidator) ValidateAll(items []*HandoverEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverEntryValidator() *HandoverEntryValidator {
	return &HandoverEntryValidator{
		Rules: []HandoverEntryRule{
			&HandoverEntryExternalRefLengthRule{MaxLength: 16},
			&HandoverEntryLabelLengthRule{MaxLength: 32},
			&HandoverEntryQuantityRangeRule{Min: 80, Max: 1000},
		},
	}
}

// HandoverEntryStore keeps handover entries by code.
type HandoverEntryStore interface {
	Find(code string) (*HandoverEntry, bool)
	Save(item *HandoverEntry)
	Remove(code string) bool
	List() []*HandoverEntry
}

// MemoryHandoverEntryStore keeps records in memory, in the order they were first saved.
type MemoryHandoverEntryStore struct {
	Items map[string]*HandoverEntry
	Order []string
}

var _ HandoverEntryStore = (*MemoryHandoverEntryStore)(nil)

func (m *MemoryHandoverEntryStore) Find(code string) (*HandoverEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverEntryStore) Save(item *HandoverEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverEntryStore) Remove(code string) bool {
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

func (m *MemoryHandoverEntryStore) List() []*HandoverEntry {
	out := []*HandoverEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverEntryStore() HandoverEntryStore {
	return &MemoryHandoverEntryStore{Items: map[string]*HandoverEntry{}, Order: []string{}}
}

// CachedHandoverEntryStore serves reads from a short-lived cache in front of another store.
type CachedHandoverEntryStore struct {
	Inner  HandoverEntryStore
	Cache  *cache.TTLCache[*HandoverEntry]
	Hits   int
	Misses int
}

var _ HandoverEntryStore = (*CachedHandoverEntryStore)(nil)

func (c *CachedHandoverEntryStore) Find(code string) (*HandoverEntry, bool) {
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

func (c *CachedHandoverEntryStore) Save(item *HandoverEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverEntryStore) List() []*HandoverEntry {
	return c.Inner.List()
}

func NewCachedHandoverEntryStore(inner HandoverEntryStore, ttl int, clockValue clock.Clock) HandoverEntryStore {
	return &CachedHandoverEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverEntry](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverEntryQuery selects handover entries. Empty fields match all.
type HandoverEntryQuery struct {
	Segment  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (h *HandoverEntryQuery) Matches(item *HandoverEntry) bool {
	if h.Segment != "" && text.Normalize(item.Segment) != text.Normalize(h.Segment) {
		return false
	}
	if item.Score < h.MinScore {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverEntryQuery) Apply(items []*HandoverEntry) []*HandoverEntry {
	matched := collections.Filter(items, func(candidate *HandoverEntry) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverEntries(store HandoverEntryStore, query *HandoverEntryQuery) []*HandoverEntry {
	return query.Apply(store.List())
}

// HandoverEntryView how screens and exports show a handover entry.
type HandoverEntryView struct {
	Code          string
	Label         string
	ExternalRef   string
	Ceiling       string
	CreatedAtText string
	Segment       string
	Score         string
	SKUText       string
	SummaryText   string
	QuantityText  string
	Cost          string
	StatusLabel   string
}

func ToHandoverEntryView(item *HandoverEntry) *HandoverEntryView {
	return &HandoverEntryView{
		Code:          item.Code,
		Label:         item.Label,
		ExternalRef:   item.ExternalRef,
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Segment:       item.Segment,
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		SKUText:       text.Truncate(item.SKU, 64),
		SummaryText:   item.Summary,
		QuantityText:  strconv.Itoa(item.Quantity),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverEntryViews(items []*HandoverEntry) []*HandoverEntryView {
	views := []*HandoverEntryView{}
	for _, item := range items {
		views = append(views, ToHandoverEntryView(item))
	}
	return views
}

func SumHandoverEntryView(view *HandoverEntryView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedCeiling + float64(parsedCreatedAt) + parsedScore, nil
}

// HandoverEntryReport totals of handover entries by segment.
type HandoverEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverEntryReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"segment", "count", "total", "share"})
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

func BuildHandoverEntryReport(title string, items []*HandoverEntry, clockValue clock.Clock) *HandoverEntryReport {
	groups := collections.GroupBy(items, func(entryValue *HandoverEntry) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *HandoverEntry) float64 { return entryValue.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoverEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverEntryService moves handover entries through their life cycle and keeps a journal of what it did.
type HandoverEntryService struct {
	Store     HandoverEntryStore
	Validator *HandoverEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoverEntryService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverEntryService) Open(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover entry %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverEntryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (h *HandoverEntryService) Complete(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover entry %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverEntryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (h *HandoverEntryService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewHandoverEntryService(store HandoverEntryStore, clockValue clock.Clock) *HandoverEntryService {
	return &HandoverEntryService{
		Store:     store,
		Validator: DefaultHandoverEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeHandoverEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoverEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func HandoverEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
