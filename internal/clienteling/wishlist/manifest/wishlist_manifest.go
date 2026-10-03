// Package manifest holds the wishlist manifest records of clienteling's wishlist work, and the rules, stores,
// and calculations around them.
package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistManifestStatus where a wishlist manifest is in its life cycle.
type WishlistManifestStatus string

const (
	WishlistManifestStatusDraft     WishlistManifestStatus = "draft"
	WishlistManifestStatusPending   WishlistManifestStatus = "pending"
	WishlistManifestStatusActive    WishlistManifestStatus = "active"
	WishlistManifestStatusSuspended WishlistManifestStatus = "suspended"
	WishlistManifestStatusClosed    WishlistManifestStatus = "closed"
)

// WishlistManifest is a wishlist manifest. Its code is unique within a tenant.
type WishlistManifest struct {
	Code       string
	Name       string
	ShelfCode  string
	Attributes map[string]string
	Checksum   string
	FloorValue float64
	Aisle      string
	Weight     float64
	Source     string
	EndsAt     int
	Status     WishlistManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistManifest) IsTerminal() bool {
	switch w.Status {
	case WishlistManifestStatusClosed:
		return true
	}
	return false
}

func (w *WishlistManifest) CanMoveTo(next WishlistManifestStatus) bool {
	switch w.Status {
	case WishlistManifestStatusDraft:
		switch next {
		case WishlistManifestStatusActive, WishlistManifestStatusSuspended:
			return true
		}
		return false
	case WishlistManifestStatusPending:
		return next == WishlistManifestStatusSuspended
	case WishlistManifestStatusActive:
		return next == WishlistManifestStatusSuspended || next == WishlistManifestStatusClosed
	case WishlistManifestStatusSuspended:
		return next == WishlistManifestStatusClosed
	}
	return false
}

func (w *WishlistManifest) MoveTo(next WishlistManifestStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist manifest %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistManifest) Label() string {
	return fmt.Sprintf("%v %v", "wishlist manifest", w.Code)
}

func (w *WishlistManifest) Attribute(key string, fallback string) string {
	found, ok := w.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (w *WishlistManifest) AdjustedVolume() float64 {
	return math.Round((float64(w.EndsAt)+w.Weight)*100) / 100
}

func (w *WishlistManifest) Copy() *WishlistManifest {
	return &WishlistManifest{
		Code:       w.Code,
		Name:       w.Name,
		ShelfCode:  w.ShelfCode,
		Attributes: w.Attributes,
		Checksum:   w.Checksum,
		FloorValue: w.FloorValue,
		Aisle:      w.Aisle,
		Weight:     w.Weight,
		Source:     w.Source,
		EndsAt:     w.EndsAt,
		Status:     w.Status,
	}
}

func (w *WishlistManifest) GroupKey() string {
	return text.Normalize(w.Source)
}

// NewWishlistManifest starts a wishlist manifest in status draft.
func NewWishlistManifest(code string, name string) *WishlistManifest {
	return &WishlistManifest{
		Code:       code,
		Name:       name,
		ShelfCode:  "",
		Attributes: map[string]string{},
		Checksum:   "",
		FloorValue: 0.0,
		Aisle:      "",
		Weight:     0.0,
		Source:     "",
		EndsAt:     0,
		Status:     WishlistManifestStatusDraft,
	}
}

// WishlistManifestRule is a rule a wishlist manifest must pass. Check returns its problems, or none.
type WishlistManifestRule interface {
	Check(item *WishlistManifest) []string
}

type WishlistManifestRequiredChecksumRule struct {
	Message string
}

var _ WishlistManifestRule = (*WishlistManifestRequiredChecksumRule)(nil)

func (w *WishlistManifestRequiredChecksumRule) Check(item *WishlistManifest) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistManifestRequiredShelfCodeRule struct {
	Message string
}

var _ WishlistManifestRule = (*WishlistManifestRequiredShelfCodeRule)(nil)

func (w *WishlistManifestRequiredShelfCodeRule) Check(item *WishlistManifest) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistManifestFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistManifestRule = (*WishlistManifestFloorValueRangeRule)(nil)

func (w *WishlistManifestFloorValueRangeRule) Check(item *WishlistManifest) []string {
	value := item.FloorValue
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistManifestRequiredNameRule struct {
	Message string
}

var _ WishlistManifestRule = (*WishlistManifestRequiredNameRule)(nil)

func (w *WishlistManifestRequiredNameRule) Check(item *WishlistManifest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistManifestShelfCodeLengthRule struct {
	MaxLength int
}

var _ WishlistManifestRule = (*WishlistManifestShelfCodeLengthRule)(nil)

func (w *WishlistManifestShelfCodeLengthRule) Check(item *WishlistManifest) []string {
	size := len(item.ShelfCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistManifestCodeLengthRule struct {
	MaxLength int
}

var _ WishlistManifestRule = (*WishlistManifestCodeLengthRule)(nil)

func (w *WishlistManifestCodeLengthRule) Check(item *WishlistManifest) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WishlistManifestValidator runs every rule of a wishlist manifest.
type WishlistManifestValidator struct {
	Rules []WishlistManifestRule
}

func (w *WishlistManifestValidator) Validate(item *WishlistManifest) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WishlistManifestValidator) RequireValid(item *WishlistManifest) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistManifestValidator) ValidateAll(items []*WishlistManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistManifestValidator() *WishlistManifestValidator {
	return &WishlistManifestValidator{
		Rules: []WishlistManifestRule{
			&WishlistManifestRequiredChecksumRule{Message: "wishlist manifest needs an entry"},
			&WishlistManifestRequiredShelfCodeRule{Message: "wishlist manifest needs this field"},
			&WishlistManifestFloorValueRangeRule{Min: 7.0, Max: 1316.8},
			&WishlistManifestRequiredNameRule{Message: "wishlist manifest needs this field"},
			&WishlistManifestShelfCodeLengthRule{MaxLength: 120},
			&WishlistManifestCodeLengthRule{MaxLength: 86400},
		},
	}
}

// WishlistManifestStore keeps wishlist manifests by code.
type WishlistManifestStore interface {
	Find(code string) (*WishlistManifest, bool)
	Save(item *WishlistManifest)
	Remove(code string) bool
	List() []*WishlistManifest
}

// MemoryWishlistManifestStore keeps records in memory, in the order they were first saved.
type MemoryWishlistManifestStore struct {
	Items map[string]*WishlistManifest
	Order []string
}

var _ WishlistManifestStore = (*MemoryWishlistManifestStore)(nil)

func (m *MemoryWishlistManifestStore) Find(code string) (*WishlistManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistManifestStore) Save(item *WishlistManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistManifestStore) Remove(code string) bool {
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

func (m *MemoryWishlistManifestStore) List() []*WishlistManifest {
	out := []*WishlistManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistManifestStore() WishlistManifestStore {
	return &MemoryWishlistManifestStore{Items: map[string]*WishlistManifest{}, Order: []string{}}
}

// CachedWishlistManifestStore serves reads from a short-lived cache in front of another store.
type CachedWishlistManifestStore struct {
	Inner  WishlistManifestStore
	Cache  *cache.TTLCache[*WishlistManifest]
	Hits   int
	Misses int
}

var _ WishlistManifestStore = (*CachedWishlistManifestStore)(nil)

func (c *CachedWishlistManifestStore) Find(code string) (*WishlistManifest, bool) {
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

func (c *CachedWishlistManifestStore) Save(item *WishlistManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistManifestStore) List() []*WishlistManifest {
	return c.Inner.List()
}

func NewCachedWishlistManifestStore(inner WishlistManifestStore, ttl int, clockValue clock.Clock) WishlistManifestStore {
	return &CachedWishlistManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistManifestQuery selects wishlist manifests. Empty fields match all.
type WishlistManifestQuery struct {
	Source    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (w *WishlistManifestQuery) Matches(item *WishlistManifest) bool {
	if w.Source != "" && text.Normalize(item.Source) != text.Normalize(w.Source) {
		return false
	}
	if item.Weight < w.MinWeight {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistManifestQuery) Apply(items []*WishlistManifest) []*WishlistManifest {
	matched := collections.Filter(items, func(candidate *WishlistManifest) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistManifests(store WishlistManifestStore, query *WishlistManifestQuery) []*WishlistManifest {
	return query.Apply(store.List())
}

// WishlistManifestFactor is one step of the wishlist manifest calculation.
type WishlistManifestFactor interface {
	Describe() string
	Adjust(item *WishlistManifest, value float64) float64
}

type PercentWishlistManifestAdjuster struct {
	Percent float64
}

var _ WishlistManifestFactor = (*PercentWishlistManifestAdjuster)(nil)

func (p *PercentWishlistManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistManifestAdjuster) Adjust(item *WishlistManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredWishlistManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistManifestFactor = (*TieredWishlistManifestAdjuster)(nil)

func (twma *TieredWishlistManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twma.Bounds))
}

func (twma *TieredWishlistManifestAdjuster) Adjust(item *WishlistManifest, value float64) float64 {
	for index := range len(twma.Bounds) {
		if value <= twma.Bounds[index] && index < len(twma.Rates) {
			return value * twma.Rates[index]
		}
	}
	return value
}

type WishlistManifestEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ WishlistManifestFactor = (*WishlistManifestEndsAtOffsetAdjuster)(nil)

func (w *WishlistManifestEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", w.Weight)
}

func (w *WishlistManifestEndsAtOffsetAdjuster) Adjust(item *WishlistManifest, value float64) float64 {
	return value + float64(item.EndsAt)*w.Weight
}

type CapWishlistManifestAdjuster struct {
	Cap float64
}

var _ WishlistManifestFactor = (*CapWishlistManifestAdjuster)(nil)

func (c *CapWishlistManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistManifestAdjuster) Adjust(item *WishlistManifest, value float64) float64 {
	return min(value, c.Cap)
}

// WishlistManifestEngine runs the wishlist manifest steps in order and keeps a trace of each.
type WishlistManifestEngine struct {
	Steps   []WishlistManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistManifestEngine) Run(item *WishlistManifest) float64 {
	current := item.AdjustedVolume()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WishlistManifestEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistManifestEngine) EvaluateAll(items []*WishlistManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWishlistManifestEngine() *WishlistManifestEngine {
	return &WishlistManifestEngine{
		Steps: []WishlistManifestFactor{
			&PercentWishlistManifestAdjuster{Percent: -0.6},
			&TieredWishlistManifestAdjuster{Bounds: []float64{1960.0, 2803.0}, Rates: []float64{1.0, 1.04}},
			&WishlistManifestEndsAtOffsetAdjuster{Weight: 0.7},
			&CapWishlistManifestAdjuster{Cap: 44044.0},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 37394.9,
	}
}

// WishlistManifestView how screens and exports show a wishlist manifest.
type WishlistManifestView struct {
	Code        string
	Name        string
	ShelfCode   string
	Checksum    string
	FloorValue  string
	Aisle       string
	Weight      string
	SourceText  string
	EndsAt      string
	StatusLabel string
}

func ToWishlistManifestView(item *WishlistManifest) *WishlistManifestView {
	return &WishlistManifestView{
		Code:        item.Code,
		Name:        item.Name,
		ShelfCode:   item.ShelfCode,
		Checksum:    item.Checksum,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Aisle:       item.Aisle,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		SourceText:  item.Source,
		EndsAt:      strconv.Itoa(item.EndsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistManifestViews(items []*WishlistManifest) []*WishlistManifestView {
	views := []*WishlistManifestView{}
	for _, item := range items {
		views = append(views, ToWishlistManifestView(item))
	}
	return views
}

func SumWishlistManifestView(view *WishlistManifestView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedFloorValue + parsedWeight + float64(parsedEndsAt), nil
}

// WishlistManifestReport totals of wishlist manifests by source.
type WishlistManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistManifestReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"source", "count", "total", "share"})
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

func BuildWishlistManifestReport(title string, items []*WishlistManifest, clockValue clock.Clock) *WishlistManifestReport {
	groups := collections.GroupBy(items, func(entry *WishlistManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WishlistManifest) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &WishlistManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// WishlistManifestService moves wishlist manifests through their life cycle and keeps a journal of what it
// did.
type WishlistManifestService struct {
	Store     WishlistManifestStore
	Validator *WishlistManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WishlistManifestEngine
}

func (w *WishlistManifestService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WishlistManifestService) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist manifest %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WishlistManifestStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (w *WishlistManifestService) Close(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("wishlist manifest %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WishlistManifestStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (w *WishlistManifestService) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("wishlist manifest %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WishlistManifestService) Audit(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewWishlistManifestService(store WishlistManifestStore, clockValue clock.Clock) *WishlistManifestService {
	return &WishlistManifestService{
		Store:     store,
		Validator: DefaultWishlistManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWishlistManifestEngine(),
	}
}

func MergeWishlistManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWishlistManifest runs the default retry policy against a probe that succeeds late.
func ProbeWishlistManifest() int {
	policy := retry.DefaultPolicy("wishlist-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyWishlistManifest names the band a wishlist manifest score falls in.
func ClassifyWishlistManifest(score float64) string {
	if score < 54.2 {
		return "high"
	}
	if score < 72.9 {
		return "minimal"
	}
	if score < 80.4 {
		return "critical"
	}
	if score < 81.9 {
		return "elevated"
	}
	return "medium"
}
