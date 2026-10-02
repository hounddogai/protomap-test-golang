package exception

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

// HandoffTargetStatus where a handoff target is in its life cycle.
type HandoffTargetStatus string

const (
	HandoffTargetStatusCreated   HandoffTargetStatus = "created"
	HandoffTargetStatusValidated HandoffTargetStatus = "validated"
	HandoffTargetStatusPublished HandoffTargetStatus = "published"
	HandoffTargetStatusRetired   HandoffTargetStatus = "retired"
)

// HandoffTarget is a handoff target as the handoff team keeps it.
type HandoffTarget struct {
	Code         string
	Title        string
	ShelfCode    string
	Capacity     int
	Timezone     string
	ReorderPoint int
	Ratio        float64
	Status       HandoffTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffTarget) IsTerminal() bool {
	switch h.Status {
	case HandoffTargetStatusRetired:
		return true
	}
	return false
}

func (h *HandoffTarget) CanMoveTo(next HandoffTargetStatus) bool {
	switch h.Status {
	case HandoffTargetStatusCreated:
		return next == HandoffTargetStatusValidated
	case HandoffTargetStatusValidated:
		switch next {
		case HandoffTargetStatusPublished, HandoffTargetStatusRetired:
			return true
		}
		return false
	case HandoffTargetStatusPublished:
		switch next {
		case HandoffTargetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffTarget) MoveTo(next HandoffTargetStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff target %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffTarget) Label() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Title)
}

func (h *HandoffTarget) WeightedExposure() float64 {
	return math.Round(float64(h.Capacity)*h.Ratio*100) / 100
}

func (h *HandoffTarget) Copy() *HandoffTarget {
	return &HandoffTarget{
		Code:         h.Code,
		Title:        h.Title,
		ShelfCode:    h.ShelfCode,
		Capacity:     h.Capacity,
		Timezone:     h.Timezone,
		ReorderPoint: h.ReorderPoint,
		Ratio:        h.Ratio,
		Status:       h.Status,
	}
}

func (h *HandoffTarget) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoffTarget starts a handoff target in status created.
func NewHandoffTarget(code string, title string) *HandoffTarget {
	return &HandoffTarget{
		Code:         code,
		Title:        title,
		ShelfCode:    "",
		Capacity:     0,
		Timezone:     "",
		ReorderPoint: 0,
		Ratio:        0.0,
		Status:       HandoffTargetStatusCreated,
	}
}

// HandoffTargetRule is a rule a handoff target must pass. Check returns its problems, or none.
type HandoffTargetRule interface {
	Check(item *HandoffTarget) []string
}

type HandoffTargetCodeLengthRule struct {
	MaxLength int
}

var _ HandoffTargetRule = (*HandoffTargetCodeLengthRule)(nil)

func (h *HandoffTargetCodeLengthRule) Check(item *HandoffTarget) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffTargetShelfCodeLengthRule struct {
	MaxLength int
}

var _ HandoffTargetRule = (*HandoffTargetShelfCodeLengthRule)(nil)

func (h *HandoffTargetShelfCodeLengthRule) Check(item *HandoffTarget) []string {
	size := len(item.ShelfCode)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffTargetAllowedTitleRule struct {
	Allowed []string
}

var _ HandoffTargetRule = (*HandoffTargetAllowedTitleRule)(nil)

func (h *HandoffTargetAllowedTitleRule) Check(item *HandoffTarget) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is expired", item.Title)}
	}
	return []string{}
}

// HandoffTargetValidator runs every rule of a handoff target.
type HandoffTargetValidator struct {
	Rules []HandoffTargetRule
}

func (h *HandoffTargetValidator) Validate(item *HandoffTarget) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffTargetValidator) RequireValid(item *HandoffTarget) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffTargetValidator) ValidateAll(items []*HandoffTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffTargetValidator() *HandoffTargetValidator {
	return &HandoffTargetValidator{
		Rules: []HandoffTargetRule{
			&HandoffTargetCodeLengthRule{MaxLength: 80},
			&HandoffTargetShelfCodeLengthRule{MaxLength: 64},
			&HandoffTargetAllowedTitleRule{Allowed: []string{"seasonal", "strict", "rolling"}},
		},
	}
}

// HandoffTargetStore keeps handoff targets by code.
type HandoffTargetStore interface {
	Find(code string) (*HandoffTarget, bool)
	Save(item *HandoffTarget)
	Remove(code string) bool
	List() []*HandoffTarget
}

// MemoryHandoffTargetStore keeps records in memory, in the order they were first saved.
type MemoryHandoffTargetStore struct {
	Items map[string]*HandoffTarget
	Order []string
}

var _ HandoffTargetStore = (*MemoryHandoffTargetStore)(nil)

func (m *MemoryHandoffTargetStore) Find(code string) (*HandoffTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffTargetStore) Save(item *HandoffTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffTargetStore) Remove(code string) bool {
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

func (m *MemoryHandoffTargetStore) List() []*HandoffTarget {
	out := []*HandoffTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffTargetStore() HandoffTargetStore {
	return &MemoryHandoffTargetStore{Items: map[string]*HandoffTarget{}, Order: []string{}}
}

// CachedHandoffTargetStore serves reads from a short-lived cache in front of another store.
type CachedHandoffTargetStore struct {
	Inner  HandoffTargetStore
	Cache  *cache.TTLCache[*HandoffTarget]
	Hits   int
	Misses int
}

var _ HandoffTargetStore = (*CachedHandoffTargetStore)(nil)

func (c *CachedHandoffTargetStore) Find(code string) (*HandoffTarget, bool) {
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

func (c *CachedHandoffTargetStore) Save(item *HandoffTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffTargetStore) List() []*HandoffTarget {
	return c.Inner.List()
}

func NewCachedHandoffTargetStore(inner HandoffTargetStore, ttl int, clockValue clock.Clock) HandoffTargetStore {
	return &CachedHandoffTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffTargetQuery selects handoff targets. Empty fields match all.
type HandoffTargetQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (h *HandoffTargetQuery) Matches(item *HandoffTarget) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.Ratio < h.MinRatio {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffTargetQuery) Apply(items []*HandoffTarget) []*HandoffTarget {
	matched := collections.Filter(items, func(candidate *HandoffTarget) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffTargets(store HandoffTargetStore, query *HandoffTargetQuery) []*HandoffTarget {
	return query.Apply(store.List())
}

// HandoffTargetView how screens and exports show a handoff target.
type HandoffTargetView struct {
	Code         string
	Title        string
	ShelfCode    string
	Capacity     string
	Timezone     string
	ReorderPoint string
	Ratio        string
	StatusLabel  string
}

func ToHandoffTargetView(item *HandoffTarget) *HandoffTargetView {
	return &HandoffTargetView{
		Code:         text.Truncate(item.Code, 120),
		Title:        item.Title,
		ShelfCode:    item.ShelfCode,
		Capacity:     strconv.Itoa(item.Capacity),
		Timezone:     item.Timezone,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffTargetViews(items []*HandoffTarget) []*HandoffTargetView {
	views := []*HandoffTargetView{}
	for _, item := range items {
		views = append(views, ToHandoffTargetView(item))
	}
	return views
}

func SumHandoffTargetView(view *HandoffTargetView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedReorderPoint) + parsedRatio, nil
}

// HandoffTargetReport totals of handoff targets by title.
type HandoffTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffTargetReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"title", "count", "total", "share"})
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

func BuildHandoffTargetReport(title string, items []*HandoffTarget, clockValue clock.Clock) *HandoffTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &HandoffTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffTargetService moves handoff targets through their life cycle and keeps a journal of what it did.
type HandoffTargetService struct {
	Store     HandoffTargetStore
	Validator *HandoffTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoffTargetService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffTargetService) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff target %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffTargetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (h *HandoffTargetService) Settle(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff target %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffTargetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (h *HandoffTargetService) ReviewStale(cutoff int) int {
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

func NewHandoffTargetService(store HandoffTargetStore, clockValue clock.Clock) *HandoffTargetService {
	return &HandoffTargetService{
		Store:     store,
		Validator: DefaultHandoffTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeHandoffTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeHandoffTargetCode puts a handoff target code in its canonical HT- form.
func NormalizeHandoffTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HT-") {
		return clean
	}
	return fmt.Sprintf("HT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoffTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func HandoffTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
