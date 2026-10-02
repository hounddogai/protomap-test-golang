package metric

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

// WishlistDraftStatus where a wishlist draft is in its life cycle.
type WishlistDraftStatus string

const (
	WishlistDraftStatusRequested WishlistDraftStatus = "requested"
	WishlistDraftStatusGranted   WishlistDraftStatus = "granted"
	WishlistDraftStatusRevoked   WishlistDraftStatus = "revoked"
	WishlistDraftStatusExpired   WishlistDraftStatus = "expired"
)

// WishlistDraft is a wishlist draft as the wishlist team keeps it.
type WishlistDraft struct {
	Code     string
	Label    string
	Reviewer string
	Phone    string
	Version  int
	Name     string
	Ceiling  float64
	Status   WishlistDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistDraft) IsTerminal() bool {
	switch w.Status {
	case WishlistDraftStatusExpired:
		return true
	}
	return false
}

func (w *WishlistDraft) CanMoveTo(next WishlistDraftStatus) bool {
	switch w.Status {
	case WishlistDraftStatusRequested:
		switch next {
		case WishlistDraftStatusGranted:
			return true
		}
		return false
	case WishlistDraftStatusGranted:
		return next == WishlistDraftStatusRevoked || next == WishlistDraftStatusExpired
	case WishlistDraftStatusRevoked:
		switch next {
		case WishlistDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistDraft) MoveTo(next WishlistDraftStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist draft %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Version += 1
	return nil
}

func (w *WishlistDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Label)
}

func (w *WishlistDraft) EffectiveExposure() float64 {
	return math.Round((float64(w.Version)+w.Ceiling)*100) / 100
}

func (w *WishlistDraft) Copy() *WishlistDraft {
	return &WishlistDraft{
		Code:     w.Code,
		Label:    w.Label,
		Reviewer: w.Reviewer,
		Phone:    w.Phone,
		Version:  w.Version,
		Name:     w.Name,
		Ceiling:  w.Ceiling,
		Status:   w.Status,
	}
}

func (w *WishlistDraft) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWishlistDraft starts a wishlist draft in status requested.
func NewWishlistDraft(code string, label string) *WishlistDraft {
	return &WishlistDraft{
		Code:     code,
		Label:    label,
		Reviewer: "",
		Phone:    "",
		Version:  0,
		Name:     "",
		Ceiling:  0.0,
		Status:   WishlistDraftStatusRequested,
	}
}

// WishlistDraftRule is a rule a wishlist draft must pass. Check returns its problems, or none.
type WishlistDraftRule interface {
	Check(item *WishlistDraft) []string
}

type WishlistDraftRequiredPhoneRule struct {
	Message string
}

var _ WishlistDraftRule = (*WishlistDraftRequiredPhoneRule)(nil)

func (w *WishlistDraftRequiredPhoneRule) Check(item *WishlistDraft) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistDraftLabelLengthRule struct {
	MaxLength int
}

var _ WishlistDraftRule = (*WishlistDraftLabelLengthRule)(nil)

func (w *WishlistDraftLabelLengthRule) Check(item *WishlistDraft) []string {
	size := len(item.Label)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistDraftCodePrefixRule struct {
	Prefix string
}

var _ WishlistDraftRule = (*WishlistDraftCodePrefixRule)(nil)

func (w *WishlistDraftCodePrefixRule) Check(item *WishlistDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WishlistDraftRequiredCodeRule struct {
	Message string
}

var _ WishlistDraftRule = (*WishlistDraftRequiredCodeRule)(nil)

func (w *WishlistDraftRequiredCodeRule) Check(item *WishlistDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistDraftValidator runs every rule of a wishlist draft.
type WishlistDraftValidator struct {
	Rules []WishlistDraftRule
}

func (w *WishlistDraftValidator) Validate(item *WishlistDraft) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistDraftValidator) RequireValid(item *WishlistDraft) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistDraftValidator) ValidateAll(items []*WishlistDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistDraftValidator() *WishlistDraftValidator {
	return &WishlistDraftValidator{
		Rules: []WishlistDraftRule{
			&WishlistDraftRequiredPhoneRule{Message: "wishlist draft needs a value"},
			&WishlistDraftLabelLengthRule{MaxLength: 32},
			&WishlistDraftCodePrefixRule{Prefix: "OPS"},
			&WishlistDraftRequiredCodeRule{Message: "wishlist draft needs an entry"},
		},
	}
}

// WishlistDraftStore keeps wishlist drafts by code.
type WishlistDraftStore interface {
	Find(code string) (*WishlistDraft, bool)
	Save(item *WishlistDraft)
	Remove(code string) bool
	List() []*WishlistDraft
}

// MemoryWishlistDraftStore keeps records in memory, in the order they were first saved.
type MemoryWishlistDraftStore struct {
	Items map[string]*WishlistDraft
	Order []string
}

var _ WishlistDraftStore = (*MemoryWishlistDraftStore)(nil)

func (m *MemoryWishlistDraftStore) Find(code string) (*WishlistDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistDraftStore) Save(item *WishlistDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistDraftStore) Remove(code string) bool {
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

func (m *MemoryWishlistDraftStore) List() []*WishlistDraft {
	out := []*WishlistDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistDraftStore() WishlistDraftStore {
	return &MemoryWishlistDraftStore{Items: map[string]*WishlistDraft{}, Order: []string{}}
}

// CachedWishlistDraftStore serves reads from a short-lived cache in front of another store.
type CachedWishlistDraftStore struct {
	Inner  WishlistDraftStore
	Cache  *cache.TTLCache[*WishlistDraft]
	Hits   int
	Misses int
}

var _ WishlistDraftStore = (*CachedWishlistDraftStore)(nil)

func (c *CachedWishlistDraftStore) Find(code string) (*WishlistDraft, bool) {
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

func (c *CachedWishlistDraftStore) Save(item *WishlistDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistDraftStore) List() []*WishlistDraft {
	return c.Inner.List()
}

func NewCachedWishlistDraftStore(inner WishlistDraftStore, ttl int, clockValue clock.Clock) WishlistDraftStore {
	return &CachedWishlistDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistDraftQuery selects wishlist drafts. Empty fields match all.
type WishlistDraftQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (w *WishlistDraftQuery) Matches(item *WishlistDraft) bool {
	if w.Label != "" && text.Normalize(item.Label) != text.Normalize(w.Label) {
		return false
	}
	if item.Ceiling < w.MinCeiling {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistDraftQuery) Apply(items []*WishlistDraft) []*WishlistDraft {
	matched := collections.Filter(items, func(candidate *WishlistDraft) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistDrafts(store WishlistDraftStore, query *WishlistDraftQuery) []*WishlistDraft {
	return query.Apply(store.List())
}

// WishlistDraftReport totals of wishlist drafts by label.
type WishlistDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistDraftReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWishlistDraftReport(title string, items []*WishlistDraft, clockValue clock.Clock) *WishlistDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &WishlistDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// WishlistDraftWorkflow moves wishlist drafts through their life cycle and keeps a journal of what it did.
type WishlistDraftWorkflow struct {
	Store     WishlistDraftStore
	Validator *WishlistDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WishlistDraftWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistDraftWorkflow) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist draft %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WishlistDraftWorkflow) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist draft %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WishlistDraftWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWishlistDraftWorkflow(store WishlistDraftStore, clockValue clock.Clock) *WishlistDraftWorkflow {
	return &WishlistDraftWorkflow{
		Store:     store,
		Validator: DefaultWishlistDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeWishlistDraft runs the default retry policy against a probe that succeeds late.
func ProbeWishlistDraft() int {
	policy := retry.DefaultPolicy("wishlist-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WishlistDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeWishlistDraftCode puts a wishlist draft code in its canonical WD- form.
func NormalizeWishlistDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WD-") {
		return clean
	}
	return fmt.Sprintf("WD-%v", strings.ReplaceAll(clean, " ", "-"))
}
