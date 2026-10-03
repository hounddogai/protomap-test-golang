// Package claim holds the wishlist claim records of clienteling's wishlist work, and the rules, stores, and
// calculations around them.
package claim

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistClaimStatus where a wishlist claim is in its life cycle.
type WishlistClaimStatus string

const (
	WishlistClaimStatusRequested WishlistClaimStatus = "requested"
	WishlistClaimStatusGranted   WishlistClaimStatus = "granted"
	WishlistClaimStatusRevoked   WishlistClaimStatus = "revoked"
	WishlistClaimStatusExpired   WishlistClaimStatus = "expired"
)

// WishlistClaim is the record of a wishlist claim and its current status.
type WishlistClaim struct {
	Code      string
	Label     string
	StartsAt  int
	Name      string
	OwnerID   string
	BatchSize int
	Segment   string
	Category  string
	UpdatedAt int
	Rate      float64
	Threshold float64
	Status    WishlistClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistClaim) IsTerminal() bool {
	switch w.Status {
	case WishlistClaimStatusExpired:
		return true
	}
	return false
}

func (w *WishlistClaim) CanMoveTo(next WishlistClaimStatus) bool {
	switch w.Status {
	case WishlistClaimStatusRequested:
		return next == WishlistClaimStatusGranted || next == WishlistClaimStatusRevoked
	case WishlistClaimStatusGranted:
		switch next {
		case WishlistClaimStatusRevoked, WishlistClaimStatusExpired:
			return true
		}
		return false
	case WishlistClaimStatusRevoked:
		switch next {
		case WishlistClaimStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistClaim) MoveTo(next WishlistClaimStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist claim %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.StartsAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistClaim) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "wishlist claim", w.Code)
}

func (w *WishlistClaim) NetExposure() float64 {
	return math.Round((float64(w.BatchSize)-w.Rate)*100) / 100
}

func (w *WishlistClaim) Copy() *WishlistClaim {
	return &WishlistClaim{
		Code:      w.Code,
		Label:     w.Label,
		StartsAt:  w.StartsAt,
		Name:      w.Name,
		OwnerID:   w.OwnerID,
		BatchSize: w.BatchSize,
		Segment:   w.Segment,
		Category:  w.Category,
		UpdatedAt: w.UpdatedAt,
		Rate:      w.Rate,
		Threshold: w.Threshold,
		Status:    w.Status,
	}
}

func (w *WishlistClaim) GroupKey() string {
	return text.Normalize(w.Segment)
}

// NewWishlistClaim starts a wishlist claim in status requested.
func NewWishlistClaim(code string, label string) *WishlistClaim {
	return &WishlistClaim{
		Code:      code,
		Label:     label,
		StartsAt:  0,
		Name:      "",
		OwnerID:   "",
		BatchSize: 0,
		Segment:   "",
		Category:  "",
		UpdatedAt: 0,
		Rate:      0.0,
		Threshold: 0.0,
		Status:    WishlistClaimStatusRequested,
	}
}

// WishlistClaimRule is a rule a wishlist claim must pass. Check returns its problems, or none.
type WishlistClaimRule interface {
	Check(item *WishlistClaim) []string
}

type WishlistClaimBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ WishlistClaimRule = (*WishlistClaimBatchSizeRangeRule)(nil)

func (w *WishlistClaimBatchSizeRangeRule) Check(item *WishlistClaim) []string {
	value := item.BatchSize
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistClaimStartsAtRangeRule struct {
	Min int
	Max int
}

var _ WishlistClaimRule = (*WishlistClaimStartsAtRangeRule)(nil)

func (w *WishlistClaimStartsAtRangeRule) Check(item *WishlistClaim) []string {
	value := item.StartsAt
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistClaimRequiredOwnerIDRule struct {
	Message string
}

var _ WishlistClaimRule = (*WishlistClaimRequiredOwnerIDRule)(nil)

func (w *WishlistClaimRequiredOwnerIDRule) Check(item *WishlistClaim) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistClaimValidator runs every rule of a wishlist claim.
type WishlistClaimValidator struct {
	Rules []WishlistClaimRule
}

func (w *WishlistClaimValidator) Validate(item *WishlistClaim) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistClaimValidator) RequireValid(item *WishlistClaim) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistClaimValidator) ValidateAll(items []*WishlistClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistClaimValidator() *WishlistClaimValidator {
	return &WishlistClaimValidator{
		Rules: []WishlistClaimRule{
			&WishlistClaimBatchSizeRangeRule{Min: 32, Max: 3600},
			&WishlistClaimStartsAtRangeRule{Min: 80, Max: 3600},
			&WishlistClaimRequiredOwnerIDRule{Message: "wishlist claim needs this field"},
		},
	}
}

// WishlistClaimStore keeps wishlist claims by code.
type WishlistClaimStore interface {
	Find(code string) (*WishlistClaim, bool)
	Save(item *WishlistClaim)
	Remove(code string) bool
	List() []*WishlistClaim
}

// MemoryWishlistClaimStore keeps records in memory, in the order they were first saved.
type MemoryWishlistClaimStore struct {
	Items map[string]*WishlistClaim
	Order []string
}

var _ WishlistClaimStore = (*MemoryWishlistClaimStore)(nil)

func (m *MemoryWishlistClaimStore) Find(code string) (*WishlistClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistClaimStore) Save(item *WishlistClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistClaimStore) Remove(code string) bool {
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

func (m *MemoryWishlistClaimStore) List() []*WishlistClaim {
	out := []*WishlistClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistClaimStore() WishlistClaimStore {
	return &MemoryWishlistClaimStore{Items: map[string]*WishlistClaim{}, Order: []string{}}
}

// CachedWishlistClaimStore serves reads from a short-lived cache in front of another store.
type CachedWishlistClaimStore struct {
	Inner  WishlistClaimStore
	Cache  *cache.TTLCache[*WishlistClaim]
	Hits   int
	Misses int
}

var _ WishlistClaimStore = (*CachedWishlistClaimStore)(nil)

func (c *CachedWishlistClaimStore) Find(code string) (*WishlistClaim, bool) {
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

func (c *CachedWishlistClaimStore) Save(item *WishlistClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistClaimStore) List() []*WishlistClaim {
	return c.Inner.List()
}

func NewCachedWishlistClaimStore(inner WishlistClaimStore, ttl int, clockValue clock.Clock) WishlistClaimStore {
	return &CachedWishlistClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistClaimQuery selects wishlist claims. Empty fields match all.
type WishlistClaimQuery struct {
	Segment     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (w *WishlistClaimQuery) Matches(item *WishlistClaim) bool {
	if w.Segment != "" && text.Normalize(item.Segment) != text.Normalize(w.Segment) {
		return false
	}
	if item.StartsAt < w.MinStartsAt {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistClaimQuery) Apply(items []*WishlistClaim) []*WishlistClaim {
	matched := collections.Filter(items, func(candidate *WishlistClaim) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistClaims(store WishlistClaimStore, query *WishlistClaimQuery) []*WishlistClaim {
	return query.Apply(store.List())
}

// WishlistClaimView how screens and exports show a wishlist claim.
type WishlistClaimView struct {
	CodeText    string
	Label       string
	StartsAt    string
	Name        string
	OwnerID     string
	BatchSize   string
	Segment     string
	Category    string
	UpdatedAt   string
	Rate        string
	Threshold   string
	StatusLabel string
}

func ToWishlistClaimView(item *WishlistClaim) *WishlistClaimView {
	return &WishlistClaimView{
		CodeText:    item.Code,
		Label:       item.Label,
		StartsAt:    strconv.Itoa(item.StartsAt),
		Name:        text.Truncate(item.Name, 40),
		OwnerID:     item.OwnerID,
		BatchSize:   strconv.Itoa(item.BatchSize),
		Segment:     text.Truncate(item.Segment, 40),
		Category:    text.Truncate(item.Category, 80),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistClaimViews(items []*WishlistClaim) []*WishlistClaimView {
	views := []*WishlistClaimView{}
	for _, item := range items {
		views = append(views, ToWishlistClaimView(item))
	}
	return views
}

func SumWishlistClaimView(view *WishlistClaimView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedBatchSize) + float64(parsedUpdatedAt), nil
}

// WishlistClaimManager moves wishlist claims through their life cycle and keeps a journal of what it did.
type WishlistClaimManager struct {
	Store     WishlistClaimStore
	Validator *WishlistClaimValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WishlistClaimManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistClaimManager) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist claim %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistClaimStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WishlistClaimManager) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist claim %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistClaimStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WishlistClaimManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewWishlistClaimManager(store WishlistClaimStore, clockValue clock.Clock) *WishlistClaimManager {
	return &WishlistClaimManager{
		Store:     store,
		Validator: DefaultWishlistClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// WishlistClaimBudgetFit counts how many amounts fit in a budget of 62631.0, in order.
func WishlistClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62631.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeWishlistClaimCode puts a wishlist claim code in its canonical WC- form.
func NormalizeWishlistClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WC-") {
		return clean
	}
	return fmt.Sprintf("WC-%v", strings.ReplaceAll(clean, " ", "-"))
}
