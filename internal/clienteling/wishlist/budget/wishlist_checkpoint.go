package budget

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistCheckpointStatus where a wishlist checkpoint is in its life cycle.
type WishlistCheckpointStatus string

const (
	WishlistCheckpointStatusNew     WishlistCheckpointStatus = "new"
	WishlistCheckpointStatusQueued  WishlistCheckpointStatus = "queued"
	WishlistCheckpointStatusRunning WishlistCheckpointStatus = "running"
	WishlistCheckpointStatusDone    WishlistCheckpointStatus = "done"
	WishlistCheckpointStatusFailed  WishlistCheckpointStatus = "failed"
)

// WishlistCheckpoint is a wishlist checkpoint as the wishlist team keeps it.
type WishlistCheckpoint struct {
	Code         string
	Name         string
	Country      string
	Version      int
	Discount     float64
	Quantity     int
	StoreID      string
	LeadTimeDays int
	VendorID     string
	Status       WishlistCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistCheckpoint) IsTerminal() bool {
	switch w.Status {
	case WishlistCheckpointStatusFailed:
		return true
	}
	return false
}

func (w *WishlistCheckpoint) CanMoveTo(next WishlistCheckpointStatus) bool {
	switch w.Status {
	case WishlistCheckpointStatusNew:
		switch next {
		case WishlistCheckpointStatusQueued:
			return true
		}
		return false
	case WishlistCheckpointStatusQueued:
		switch next {
		case WishlistCheckpointStatusDone, WishlistCheckpointStatusFailed:
			return true
		}
		return false
	case WishlistCheckpointStatusRunning:
		switch next {
		case WishlistCheckpointStatusDone, WishlistCheckpointStatusFailed:
			return true
		}
		return false
	case WishlistCheckpointStatusDone:
		switch next {
		case WishlistCheckpointStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistCheckpoint) MoveTo(next WishlistCheckpointStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist checkpoint %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Version += 1
	return nil
}

func (w *WishlistCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Name)
}

func (w *WishlistCheckpoint) NetValue() float64 {
	return math.Round((float64(w.Version)+w.Discount)*100) / 100
}

func (w *WishlistCheckpoint) Copy() *WishlistCheckpoint {
	return &WishlistCheckpoint{
		Code:         w.Code,
		Name:         w.Name,
		Country:      w.Country,
		Version:      w.Version,
		Discount:     w.Discount,
		Quantity:     w.Quantity,
		StoreID:      w.StoreID,
		LeadTimeDays: w.LeadTimeDays,
		VendorID:     w.VendorID,
		Status:       w.Status,
	}
}

func (w *WishlistCheckpoint) GroupKey() string {
	return text.Normalize(w.Country)
}

// NewWishlistCheckpoint starts a wishlist checkpoint in status new.
func NewWishlistCheckpoint(code string, name string) *WishlistCheckpoint {
	return &WishlistCheckpoint{
		Code:         code,
		Name:         name,
		Country:      "",
		Version:      0,
		Discount:     0.0,
		Quantity:     0,
		StoreID:      "",
		LeadTimeDays: 0,
		VendorID:     "",
		Status:       WishlistCheckpointStatusNew,
	}
}

// WishlistCheckpointRule is a rule a wishlist checkpoint must pass. Check returns its problems, or none.
type WishlistCheckpointRule interface {
	Check(item *WishlistCheckpoint) []string
}

type WishlistCheckpointStoreIDLengthRule struct {
	MaxLength int
}

var _ WishlistCheckpointRule = (*WishlistCheckpointStoreIDLengthRule)(nil)

func (w *WishlistCheckpointStoreIDLengthRule) Check(item *WishlistCheckpoint) []string {
	size := len(item.StoreID)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistCheckpointLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ WishlistCheckpointRule = (*WishlistCheckpointLeadTimeDaysRangeRule)(nil)

func (w *WishlistCheckpointLeadTimeDaysRangeRule) Check(item *WishlistCheckpoint) []string {
	value := item.LeadTimeDays
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistCheckpointRequiredCodeRule struct {
	Message string
}

var _ WishlistCheckpointRule = (*WishlistCheckpointRequiredCodeRule)(nil)

func (w *WishlistCheckpointRequiredCodeRule) Check(item *WishlistCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistCheckpointNameLengthRule struct {
	MaxLength int
}

var _ WishlistCheckpointRule = (*WishlistCheckpointNameLengthRule)(nil)

func (w *WishlistCheckpointNameLengthRule) Check(item *WishlistCheckpoint) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ WishlistCheckpointRule = (*WishlistCheckpointCodeLengthRule)(nil)

func (w *WishlistCheckpointCodeLengthRule) Check(item *WishlistCheckpoint) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistCheckpointValidator runs every rule of a wishlist checkpoint.
type WishlistCheckpointValidator struct {
	Rules []WishlistCheckpointRule
}

func (w *WishlistCheckpointValidator) Validate(item *WishlistCheckpoint) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WishlistCheckpointValidator) RequireValid(item *WishlistCheckpoint) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistCheckpointValidator) ValidateAll(items []*WishlistCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistCheckpointValidator() *WishlistCheckpointValidator {
	return &WishlistCheckpointValidator{
		Rules: []WishlistCheckpointRule{
			&WishlistCheckpointStoreIDLengthRule{MaxLength: 1000},
			&WishlistCheckpointLeadTimeDaysRangeRule{Min: 16, Max: 80},
			&WishlistCheckpointRequiredCodeRule{Message: "wishlist checkpoint needs a value"},
			&WishlistCheckpointNameLengthRule{MaxLength: 120},
			&WishlistCheckpointCodeLengthRule{MaxLength: 120},
		},
	}
}

// WishlistCheckpointStore keeps wishlist checkpoints by code.
type WishlistCheckpointStore interface {
	Find(code string) (*WishlistCheckpoint, bool)
	Save(item *WishlistCheckpoint)
	Remove(code string) bool
	List() []*WishlistCheckpoint
}

// MemoryWishlistCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryWishlistCheckpointStore struct {
	Items map[string]*WishlistCheckpoint
	Order []string
}

var _ WishlistCheckpointStore = (*MemoryWishlistCheckpointStore)(nil)

func (m *MemoryWishlistCheckpointStore) Find(code string) (*WishlistCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistCheckpointStore) Save(item *WishlistCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistCheckpointStore) Remove(code string) bool {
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

func (m *MemoryWishlistCheckpointStore) List() []*WishlistCheckpoint {
	out := []*WishlistCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistCheckpointStore() WishlistCheckpointStore {
	return &MemoryWishlistCheckpointStore{Items: map[string]*WishlistCheckpoint{}, Order: []string{}}
}

// CachedWishlistCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedWishlistCheckpointStore struct {
	Inner  WishlistCheckpointStore
	Cache  *cache.TTLCache[*WishlistCheckpoint]
	Hits   int
	Misses int
}

var _ WishlistCheckpointStore = (*CachedWishlistCheckpointStore)(nil)

func (c *CachedWishlistCheckpointStore) Find(code string) (*WishlistCheckpoint, bool) {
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

func (c *CachedWishlistCheckpointStore) Save(item *WishlistCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistCheckpointStore) List() []*WishlistCheckpoint {
	return c.Inner.List()
}

func NewCachedWishlistCheckpointStore(inner WishlistCheckpointStore, ttl int, clockValue clock.Clock) WishlistCheckpointStore {
	return &CachedWishlistCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistCheckpointQuery selects wishlist checkpoints. Empty fields match all.
type WishlistCheckpointQuery struct {
	Country     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (w *WishlistCheckpointQuery) Matches(item *WishlistCheckpoint) bool {
	if w.Country != "" && text.Normalize(item.Country) != text.Normalize(w.Country) {
		return false
	}
	if item.Discount < w.MinDiscount {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistCheckpointQuery) Apply(items []*WishlistCheckpoint) []*WishlistCheckpoint {
	matched := collections.Filter(items, func(candidate *WishlistCheckpoint) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistCheckpoints(store WishlistCheckpointStore, query *WishlistCheckpointQuery) []*WishlistCheckpoint {
	return query.Apply(store.List())
}

// WishlistCheckpointView how screens and exports show a wishlist checkpoint.
type WishlistCheckpointView struct {
	CodeText     string
	Name         string
	Country      string
	VersionText  string
	Discount     string
	QuantityText string
	StoreID      string
	LeadTimeDays string
	VendorID     string
	StatusLabel  string
}

func ToWishlistCheckpointView(item *WishlistCheckpoint) *WishlistCheckpointView {
	return &WishlistCheckpointView{
		CodeText:     item.Code,
		Name:         item.Name,
		Country:      text.Truncate(item.Country, 40),
		VersionText:  strconv.Itoa(item.Version),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		StoreID:      item.StoreID,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		VendorID:     text.Truncate(item.VendorID, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistCheckpointViews(items []*WishlistCheckpoint) []*WishlistCheckpointView {
	views := []*WishlistCheckpointView{}
	for _, item := range items {
		views = append(views, ToWishlistCheckpointView(item))
	}
	return views
}

func SumWishlistCheckpointView(view *WishlistCheckpointView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedVersion) + parsedDiscount + float64(parsedQuantity), nil
}

// WishlistCheckpointService moves wishlist checkpoints through their life cycle and keeps a journal of what
// it did.
type WishlistCheckpointService struct {
	Store     WishlistCheckpointStore
	Validator *WishlistCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WishlistCheckpointService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistCheckpointService) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist checkpoint %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistCheckpointStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (w *WishlistCheckpointService) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistCheckpointStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (w *WishlistCheckpointService) Scan(cutoff int) int {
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

func NewWishlistCheckpointService(store WishlistCheckpointStore, clockValue clock.Clock) *WishlistCheckpointService {
	return &WishlistCheckpointService{
		Store:     store,
		Validator: DefaultWishlistCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func WishlistCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeWishlistCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeWishlistCheckpoint() int {
	policy := retry.DefaultPolicy("wishlist-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWishlistCheckpointCode puts a wishlist checkpoint code in its canonical WC- form.
func NormalizeWishlistCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WC-") {
		return clean
	}
	return fmt.Sprintf("WC-%v", strings.ReplaceAll(clean, " ", "-"))
}
