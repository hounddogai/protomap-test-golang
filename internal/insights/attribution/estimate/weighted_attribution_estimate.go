// Package estimate holds the weighted attribution estimate records of insights's attribution work, and the
// rules, stores, and calculations around them.
package estimate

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

// WeightedAttributionEstimateStatus where a weighted attribution estimate is in its life cycle.
type WeightedAttributionEstimateStatus string

const (
	WeightedAttributionEstimateStatusProposed  WeightedAttributionEstimateStatus = "proposed"
	WeightedAttributionEstimateStatusApproved  WeightedAttributionEstimateStatus = "approved"
	WeightedAttributionEstimateStatusRejected  WeightedAttributionEstimateStatus = "rejected"
	WeightedAttributionEstimateStatusWithdrawn WeightedAttributionEstimateStatus = "withdrawn"
)

// WeightedAttributionEstimate is a weighted attribution estimate as the attribution team keeps it.
type WeightedAttributionEstimate struct {
	Code        string
	Title       string
	StoreID     string
	Timezone    string
	UnitPrice   float64
	Revision    int
	Description string
	VendorID    string
	Status      WeightedAttributionEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedAttributionEstimate) IsTerminal() bool {
	switch w.Status {
	case WeightedAttributionEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedAttributionEstimate) CanMoveTo(next WeightedAttributionEstimateStatus) bool {
	switch w.Status {
	case WeightedAttributionEstimateStatusProposed:
		return next == WeightedAttributionEstimateStatusApproved || next == WeightedAttributionEstimateStatusWithdrawn
	case WeightedAttributionEstimateStatusApproved:
		switch next {
		case WeightedAttributionEstimateStatusRejected, WeightedAttributionEstimateStatusWithdrawn:
			return true
		}
		return false
	case WeightedAttributionEstimateStatusRejected:
		switch next {
		case WeightedAttributionEstimateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedAttributionEstimate) MoveTo(next WeightedAttributionEstimateStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted attribution estimate %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Revision += 1
	return nil
}

func (w *WeightedAttributionEstimate) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Title)
}

func (w *WeightedAttributionEstimate) WeightedVolume() float64 {
	return math.Round((float64(w.Revision)+w.UnitPrice)*100) / 100
}

func (w *WeightedAttributionEstimate) Copy() *WeightedAttributionEstimate {
	return &WeightedAttributionEstimate{
		Code:        w.Code,
		Title:       w.Title,
		StoreID:     w.StoreID,
		Timezone:    w.Timezone,
		UnitPrice:   w.UnitPrice,
		Revision:    w.Revision,
		Description: w.Description,
		VendorID:    w.VendorID,
		Status:      w.Status,
	}
}

func (w *WeightedAttributionEstimate) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedAttributionEstimate starts a weighted attribution estimate in status proposed.
func NewWeightedAttributionEstimate(code string, title string) *WeightedAttributionEstimate {
	return &WeightedAttributionEstimate{
		Code:        code,
		Title:       title,
		StoreID:     "",
		Timezone:    "",
		UnitPrice:   0.0,
		Revision:    0,
		Description: "",
		VendorID:    "",
		Status:      WeightedAttributionEstimateStatusProposed,
	}
}

// WeightedAttributionEstimateRule is a rule a weighted attribution estimate must pass. Check returns its
// problems, or none.
type WeightedAttributionEstimateRule interface {
	Check(item *WeightedAttributionEstimate) []string
}

type WeightedAttributionEstimateRequiredStoreIDRule struct {
	Message string
}

var _ WeightedAttributionEstimateRule = (*WeightedAttributionEstimateRequiredStoreIDRule)(nil)

func (w *WeightedAttributionEstimateRequiredStoreIDRule) Check(item *WeightedAttributionEstimate) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedAttributionEstimateCodePrefixRule struct {
	Prefix string
}

var _ WeightedAttributionEstimateRule = (*WeightedAttributionEstimateCodePrefixRule)(nil)

func (w *WeightedAttributionEstimateCodePrefixRule) Check(item *WeightedAttributionEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedAttributionEstimateCodeLengthRule struct {
	MaxLength int
}

var _ WeightedAttributionEstimateRule = (*WeightedAttributionEstimateCodeLengthRule)(nil)

func (w *WeightedAttributionEstimateCodeLengthRule) Check(item *WeightedAttributionEstimate) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedAttributionEstimateValidator runs every rule of a weighted attribution estimate.
type WeightedAttributionEstimateValidator struct {
	Rules []WeightedAttributionEstimateRule
}

func (w *WeightedAttributionEstimateValidator) Validate(item *WeightedAttributionEstimate) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedAttributionEstimateValidator) RequireValid(item *WeightedAttributionEstimate) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedAttributionEstimateValidator) ValidateAll(items []*WeightedAttributionEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedAttributionEstimateValidator() *WeightedAttributionEstimateValidator {
	return &WeightedAttributionEstimateValidator{
		Rules: []WeightedAttributionEstimateRule{
			&WeightedAttributionEstimateRequiredStoreIDRule{
				Message: "weighted attribution estimate needs a value",
			},
			&WeightedAttributionEstimateCodePrefixRule{Prefix: "Q"},
			&WeightedAttributionEstimateCodeLengthRule{MaxLength: 255},
		},
	}
}

// WeightedAttributionEstimateStore keeps weighted attribution estimates by code.
type WeightedAttributionEstimateStore interface {
	Find(code string) (*WeightedAttributionEstimate, bool)
	Save(item *WeightedAttributionEstimate)
	Remove(code string) bool
	List() []*WeightedAttributionEstimate
}

// MemoryWeightedAttributionEstimateStore keeps records in memory, in the order they were first saved.
type MemoryWeightedAttributionEstimateStore struct {
	Items map[string]*WeightedAttributionEstimate
	Order []string
}

var _ WeightedAttributionEstimateStore = (*MemoryWeightedAttributionEstimateStore)(nil)

func (m *MemoryWeightedAttributionEstimateStore) Find(code string) (*WeightedAttributionEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedAttributionEstimateStore) Save(item *WeightedAttributionEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedAttributionEstimateStore) Remove(code string) bool {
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

func (m *MemoryWeightedAttributionEstimateStore) List() []*WeightedAttributionEstimate {
	out := []*WeightedAttributionEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedAttributionEstimateStore() WeightedAttributionEstimateStore {
	return &MemoryWeightedAttributionEstimateStore{
		Items: map[string]*WeightedAttributionEstimate{},
		Order: []string{},
	}
}

// CachedWeightedAttributionEstimateStore serves reads from a short-lived cache in front of another store.
type CachedWeightedAttributionEstimateStore struct {
	Inner  WeightedAttributionEstimateStore
	Cache  *cache.TTLCache[*WeightedAttributionEstimate]
	Hits   int
	Misses int
}

var _ WeightedAttributionEstimateStore = (*CachedWeightedAttributionEstimateStore)(nil)

func (c *CachedWeightedAttributionEstimateStore) Find(code string) (*WeightedAttributionEstimate, bool) {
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

func (c *CachedWeightedAttributionEstimateStore) Save(item *WeightedAttributionEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedAttributionEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedAttributionEstimateStore) List() []*WeightedAttributionEstimate {
	return c.Inner.List()
}

func NewCachedWeightedAttributionEstimateStore(inner WeightedAttributionEstimateStore, ttl int, clockValue clock.Clock) WeightedAttributionEstimateStore {
	return &CachedWeightedAttributionEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedAttributionEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedAttributionEstimateQuery selects weighted attribution estimates. Empty fields match all.
type WeightedAttributionEstimateQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (w *WeightedAttributionEstimateQuery) Matches(item *WeightedAttributionEstimate) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.UnitPrice < w.MinUnitPrice {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedAttributionEstimateQuery) Apply(items []*WeightedAttributionEstimate) []*WeightedAttributionEstimate {
	matched := collections.Filter(items, func(candidate *WeightedAttributionEstimate) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedAttributionEstimates(store WeightedAttributionEstimateStore, query *WeightedAttributionEstimateQuery) []*WeightedAttributionEstimate {
	return query.Apply(store.List())
}

// WeightedAttributionEstimateView how screens and exports show a weighted attribution estimate.
type WeightedAttributionEstimateView struct {
	Code         string
	Title        string
	StoreID      string
	TimezoneText string
	UnitPrice    string
	Revision     string
	Description  string
	VendorID     string
	StatusLabel  string
}

func ToWeightedAttributionEstimateView(item *WeightedAttributionEstimate) *WeightedAttributionEstimateView {
	return &WeightedAttributionEstimateView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 120),
		StoreID:      text.Truncate(item.StoreID, 120),
		TimezoneText: item.Timezone,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Revision:     strconv.Itoa(item.Revision),
		Description:  item.Description,
		VendorID:     item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedAttributionEstimateViews(items []*WeightedAttributionEstimate) []*WeightedAttributionEstimateView {
	views := []*WeightedAttributionEstimateView{}
	for _, item := range items {
		views = append(views, ToWeightedAttributionEstimateView(item))
	}
	return views
}

func SumWeightedAttributionEstimateView(view *WeightedAttributionEstimateView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedUnitPrice + float64(parsedRevision), nil
}

// WeightedAttributionEstimateCoordinator moves weighted attribution estimates through their life cycle and
// keeps a journal of what it did.
type WeightedAttributionEstimateCoordinator struct {
	Store     WeightedAttributionEstimateStore
	Validator *WeightedAttributionEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedAttributionEstimateCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedAttributionEstimateCoordinator) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted attribution estimate %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedAttributionEstimateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedAttributionEstimateCoordinator) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted attribution estimate %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedAttributionEstimateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedAttributionEstimateCoordinator) Sweep(cutoff int) int {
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

func NewWeightedAttributionEstimateCoordinator(store WeightedAttributionEstimateStore, clockValue clock.Clock) *WeightedAttributionEstimateCoordinator {
	return &WeightedAttributionEstimateCoordinator{
		Store:     store,
		Validator: DefaultWeightedAttributionEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func WeightedAttributionEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyWeightedAttributionEstimate names the band a weighted attribution estimate score falls in.
func ClassifyWeightedAttributionEstimate(score float64) string {
	if score < 3.3 {
		return "elevated"
	}
	if score < 17.5 {
		return "high"
	}
	if score < 47.2 {
		return "ok"
	}
	return "minimal"
}
