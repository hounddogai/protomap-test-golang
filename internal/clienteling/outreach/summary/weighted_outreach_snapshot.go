package summary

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

// WeightedOutreachSnapshotStatus where a weighted outreach snapshot is in its life cycle.
type WeightedOutreachSnapshotStatus string

const (
	WeightedOutreachSnapshotStatusProposed  WeightedOutreachSnapshotStatus = "proposed"
	WeightedOutreachSnapshotStatusApproved  WeightedOutreachSnapshotStatus = "approved"
	WeightedOutreachSnapshotStatusRejected  WeightedOutreachSnapshotStatus = "rejected"
	WeightedOutreachSnapshotStatusWithdrawn WeightedOutreachSnapshotStatus = "withdrawn"
)

// WeightedOutreachSnapshot is a weighted outreach snapshot as the outreach team keeps it.
type WeightedOutreachSnapshot struct {
	Code      string
	Label     string
	Aisle     string
	PromoCode string
	OwnerID   string
	ListPrice float64
	Tags      []string
	Margin    float64
	Checksum  string
	BatchSize int
	Revision  int
	Status    WeightedOutreachSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedOutreachSnapshot) IsTerminal() bool {
	switch w.Status {
	case WeightedOutreachSnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedOutreachSnapshot) CanMoveTo(next WeightedOutreachSnapshotStatus) bool {
	switch w.Status {
	case WeightedOutreachSnapshotStatusProposed:
		return next == WeightedOutreachSnapshotStatusRejected
	case WeightedOutreachSnapshotStatusApproved:
		switch next {
		case WeightedOutreachSnapshotStatusWithdrawn:
			return true
		}
		return false
	case WeightedOutreachSnapshotStatusRejected:
		return next == WeightedOutreachSnapshotStatusWithdrawn
	}
	return false
}

func (w *WeightedOutreachSnapshot) MoveTo(next WeightedOutreachSnapshotStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted outreach snapshot %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.Revision += 1
	return nil
}

func (w *WeightedOutreachSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WeightedOutreachSnapshot) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WeightedOutreachSnapshot) NetTotal() float64 {
	return math.Round((float64(w.BatchSize)-float64(w.Revision))*100) / 100
}

func (w *WeightedOutreachSnapshot) Copy() *WeightedOutreachSnapshot {
	return &WeightedOutreachSnapshot{
		Code:      w.Code,
		Label:     w.Label,
		Aisle:     w.Aisle,
		PromoCode: w.PromoCode,
		OwnerID:   w.OwnerID,
		ListPrice: w.ListPrice,
		Tags:      w.Tags,
		Margin:    w.Margin,
		Checksum:  w.Checksum,
		BatchSize: w.BatchSize,
		Revision:  w.Revision,
		Status:    w.Status,
	}
}

func (w *WeightedOutreachSnapshot) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWeightedOutreachSnapshot starts a weighted outreach snapshot in status proposed.
func NewWeightedOutreachSnapshot(code string, label string) *WeightedOutreachSnapshot {
	return &WeightedOutreachSnapshot{
		Code:      code,
		Label:     label,
		Aisle:     "",
		PromoCode: "",
		OwnerID:   "",
		ListPrice: 0.0,
		Tags:      []string{},
		Margin:    0.0,
		Checksum:  "",
		BatchSize: 0,
		Revision:  0,
		Status:    WeightedOutreachSnapshotStatusProposed,
	}
}

// WeightedOutreachSnapshotRule is a rule a weighted outreach snapshot must pass. Check returns its problems,
// or none.
type WeightedOutreachSnapshotRule interface {
	Check(item *WeightedOutreachSnapshot) []string
}

type WeightedOutreachSnapshotLabelLengthRule struct {
	MaxLength int
}

var _ WeightedOutreachSnapshotRule = (*WeightedOutreachSnapshotLabelLengthRule)(nil)

func (w *WeightedOutreachSnapshotLabelLengthRule) Check(item *WeightedOutreachSnapshot) []string {
	size := len(item.Label)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedOutreachSnapshotRequiredPromoCodeRule struct {
	Message string
}

var _ WeightedOutreachSnapshotRule = (*WeightedOutreachSnapshotRequiredPromoCodeRule)(nil)

func (w *WeightedOutreachSnapshotRequiredPromoCodeRule) Check(item *WeightedOutreachSnapshot) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedOutreachSnapshotListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedOutreachSnapshotRule = (*WeightedOutreachSnapshotListPriceRangeRule)(nil)

func (w *WeightedOutreachSnapshotListPriceRangeRule) Check(item *WeightedOutreachSnapshot) []string {
	value := item.ListPrice
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedOutreachSnapshotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ WeightedOutreachSnapshotRule = (*WeightedOutreachSnapshotTagsLimitRule)(nil)

func (w *WeightedOutreachSnapshotTagsLimitRule) Check(item *WeightedOutreachSnapshot) []string {
	problems := []string{}
	if len(item.Tags) > w.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), w.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(w.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type WeightedOutreachSnapshotPromoCodeLengthRule struct {
	MaxLength int
}

var _ WeightedOutreachSnapshotRule = (*WeightedOutreachSnapshotPromoCodeLengthRule)(nil)

func (w *WeightedOutreachSnapshotPromoCodeLengthRule) Check(item *WeightedOutreachSnapshot) []string {
	size := len(item.PromoCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedOutreachSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ WeightedOutreachSnapshotRule = (*WeightedOutreachSnapshotCodeLengthRule)(nil)

func (w *WeightedOutreachSnapshotCodeLengthRule) Check(item *WeightedOutreachSnapshot) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedOutreachSnapshotValidator runs every rule of a weighted outreach snapshot.
type WeightedOutreachSnapshotValidator struct {
	Rules []WeightedOutreachSnapshotRule
}

func (w *WeightedOutreachSnapshotValidator) Validate(item *WeightedOutreachSnapshot) []string {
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

func (w *WeightedOutreachSnapshotValidator) RequireValid(item *WeightedOutreachSnapshot) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedOutreachSnapshotValidator) ValidateAll(items []*WeightedOutreachSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedOutreachSnapshotValidator() *WeightedOutreachSnapshotValidator {
	return &WeightedOutreachSnapshotValidator{
		Rules: []WeightedOutreachSnapshotRule{
			&WeightedOutreachSnapshotLabelLengthRule{MaxLength: 64},
			&WeightedOutreachSnapshotRequiredPromoCodeRule{
				Message: "weighted outreach snapshot needs this field",
			},
			&WeightedOutreachSnapshotListPriceRangeRule{Min: 2.0, Max: 1518.4},
			&WeightedOutreachSnapshotTagsLimitRule{MaxCount: 86400, Banned: []string{}},
			&WeightedOutreachSnapshotPromoCodeLengthRule{MaxLength: 255},
			&WeightedOutreachSnapshotCodeLengthRule{MaxLength: 3600},
		},
	}
}

// WeightedOutreachSnapshotStore keeps weighted outreach snapshots by code.
type WeightedOutreachSnapshotStore interface {
	Find(code string) (*WeightedOutreachSnapshot, bool)
	Save(item *WeightedOutreachSnapshot)
	Remove(code string) bool
	List() []*WeightedOutreachSnapshot
}

// MemoryWeightedOutreachSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryWeightedOutreachSnapshotStore struct {
	Items map[string]*WeightedOutreachSnapshot
	Order []string
}

var _ WeightedOutreachSnapshotStore = (*MemoryWeightedOutreachSnapshotStore)(nil)

func (m *MemoryWeightedOutreachSnapshotStore) Find(code string) (*WeightedOutreachSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedOutreachSnapshotStore) Save(item *WeightedOutreachSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedOutreachSnapshotStore) Remove(code string) bool {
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

func (m *MemoryWeightedOutreachSnapshotStore) List() []*WeightedOutreachSnapshot {
	out := []*WeightedOutreachSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedOutreachSnapshotStore() WeightedOutreachSnapshotStore {
	return &MemoryWeightedOutreachSnapshotStore{
		Items: map[string]*WeightedOutreachSnapshot{},
		Order: []string{},
	}
}

// CachedWeightedOutreachSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedWeightedOutreachSnapshotStore struct {
	Inner  WeightedOutreachSnapshotStore
	Cache  *cache.TTLCache[*WeightedOutreachSnapshot]
	Hits   int
	Misses int
}

var _ WeightedOutreachSnapshotStore = (*CachedWeightedOutreachSnapshotStore)(nil)

func (c *CachedWeightedOutreachSnapshotStore) Find(code string) (*WeightedOutreachSnapshot, bool) {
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

func (c *CachedWeightedOutreachSnapshotStore) Save(item *WeightedOutreachSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedOutreachSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedOutreachSnapshotStore) List() []*WeightedOutreachSnapshot {
	return c.Inner.List()
}

func NewCachedWeightedOutreachSnapshotStore(inner WeightedOutreachSnapshotStore, ttl int, clockValue clock.Clock) WeightedOutreachSnapshotStore {
	return &CachedWeightedOutreachSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedOutreachSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedOutreachSnapshotQuery selects weighted outreach snapshots. Empty fields match all.
type WeightedOutreachSnapshotQuery struct {
	Label        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (w *WeightedOutreachSnapshotQuery) Matches(item *WeightedOutreachSnapshot) bool {
	if w.Label != "" && text.Normalize(item.Label) != text.Normalize(w.Label) {
		return false
	}
	if item.BatchSize < w.MinBatchSize {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedOutreachSnapshotQuery) Apply(items []*WeightedOutreachSnapshot) []*WeightedOutreachSnapshot {
	matched := collections.Filter(items, func(candidate *WeightedOutreachSnapshot) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedOutreachSnapshots(store WeightedOutreachSnapshotStore, query *WeightedOutreachSnapshotQuery) []*WeightedOutreachSnapshot {
	return query.Apply(store.List())
}

// WeightedOutreachSnapshotModifier is one step of the weighted outreach snapshot calculation.
type WeightedOutreachSnapshotModifier interface {
	Describe() string
	Adjust(item *WeightedOutreachSnapshot, value float64) float64
}

type RoundingWeightedOutreachSnapshotAdjuster struct {
	Step float64
}

var _ WeightedOutreachSnapshotModifier = (*RoundingWeightedOutreachSnapshotAdjuster)(nil)

func (r *RoundingWeightedOutreachSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedOutreachSnapshotAdjuster) Adjust(item *WeightedOutreachSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type WeightedOutreachSnapshotListPriceOffsetAdjuster struct {
	Weight float64
}

var _ WeightedOutreachSnapshotModifier = (*WeightedOutreachSnapshotListPriceOffsetAdjuster)(nil)

func (w *WeightedOutreachSnapshotListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", w.Weight)
}

func (w *WeightedOutreachSnapshotListPriceOffsetAdjuster) Adjust(item *WeightedOutreachSnapshot, value float64) float64 {
	return value + item.ListPrice*w.Weight
}

type CapWeightedOutreachSnapshotAdjuster struct {
	Cap float64
}

var _ WeightedOutreachSnapshotModifier = (*CapWeightedOutreachSnapshotAdjuster)(nil)

func (c *CapWeightedOutreachSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedOutreachSnapshotAdjuster) Adjust(item *WeightedOutreachSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredWeightedOutreachSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedOutreachSnapshotModifier = (*TieredWeightedOutreachSnapshotAdjuster)(nil)

func (twosa *TieredWeightedOutreachSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twosa.Bounds))
}

func (twosa *TieredWeightedOutreachSnapshotAdjuster) Adjust(item *WeightedOutreachSnapshot, value float64) float64 {
	for index := range len(twosa.Bounds) {
		if value <= twosa.Bounds[index] && index < len(twosa.Rates) {
			return value * twosa.Rates[index]
		}
	}
	return value
}

type MinimumWeightedOutreachSnapshotAdjuster struct {
	Minimum float64
}

var _ WeightedOutreachSnapshotModifier = (*MinimumWeightedOutreachSnapshotAdjuster)(nil)

func (m *MinimumWeightedOutreachSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedOutreachSnapshotAdjuster) Adjust(item *WeightedOutreachSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// WeightedOutreachSnapshotEngine runs the weighted outreach snapshot steps in order and keeps a trace of
// each.
type WeightedOutreachSnapshotEngine struct {
	Steps   []WeightedOutreachSnapshotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedOutreachSnapshotEngine) Evaluate(item *WeightedOutreachSnapshot) float64 {
	current := item.NetTotal()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedOutreachSnapshotEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedOutreachSnapshotEngine) EvaluateAll(items []*WeightedOutreachSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedOutreachSnapshotEngine() *WeightedOutreachSnapshotEngine {
	return &WeightedOutreachSnapshotEngine{
		Steps: []WeightedOutreachSnapshotModifier{
			&RoundingWeightedOutreachSnapshotAdjuster{Step: 5.0},
			&WeightedOutreachSnapshotListPriceOffsetAdjuster{Weight: 0.73},
			&CapWeightedOutreachSnapshotAdjuster{Cap: 2537.0},
			&TieredWeightedOutreachSnapshotAdjuster{
				Bounds: []float64{2166.0, 4534.0, 5872.0, 9392.0},
				Rates:  []float64{1.13, 1.18, 0.91, 0.96},
			},
			&MinimumWeightedOutreachSnapshotAdjuster{Minimum: 25.4},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 19807.4,
	}
}

// WeightedOutreachSnapshotView how screens and exports show a weighted outreach snapshot.
type WeightedOutreachSnapshotView struct {
	Code          string
	Label         string
	Aisle         string
	PromoCodeText string
	OwnerID       string
	ListPriceText string
	Margin        string
	Checksum      string
	BatchSize     string
	Revision      string
	StatusLabel   string
}

func ToWeightedOutreachSnapshotView(item *WeightedOutreachSnapshot) *WeightedOutreachSnapshotView {
	return &WeightedOutreachSnapshotView{
		Code:          text.Truncate(item.Code, 120),
		Label:         item.Label,
		Aisle:         item.Aisle,
		PromoCodeText: item.PromoCode,
		OwnerID:       item.OwnerID,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Checksum:      item.Checksum,
		BatchSize:     strconv.Itoa(item.BatchSize),
		Revision:      strconv.Itoa(item.Revision),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedOutreachSnapshotViews(items []*WeightedOutreachSnapshot) []*WeightedOutreachSnapshotView {
	views := []*WeightedOutreachSnapshotView{}
	for _, item := range items {
		views = append(views, ToWeightedOutreachSnapshotView(item))
	}
	return views
}

func SumWeightedOutreachSnapshotView(view *WeightedOutreachSnapshotView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedListPrice + parsedMargin + float64(parsedBatchSize), nil
}

// WeightedOutreachSnapshotCoordinator moves weighted outreach snapshots through their life cycle and keeps a
// journal of what it did.
type WeightedOutreachSnapshotCoordinator struct {
	Store     WeightedOutreachSnapshotStore
	Validator *WeightedOutreachSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedOutreachSnapshotEngine
}

func (w *WeightedOutreachSnapshotCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedOutreachSnapshotCoordinator) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted outreach snapshot %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedOutreachSnapshotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedOutreachSnapshotCoordinator) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted outreach snapshot %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedOutreachSnapshotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedOutreachSnapshotCoordinator) Quote(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted outreach snapshot %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedOutreachSnapshotCoordinator) Sweep(cutoff int) int {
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

func NewWeightedOutreachSnapshotCoordinator(store WeightedOutreachSnapshotStore, clockValue clock.Clock) *WeightedOutreachSnapshotCoordinator {
	return &WeightedOutreachSnapshotCoordinator{
		Store:     store,
		Validator: DefaultWeightedOutreachSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedOutreachSnapshotEngine(),
	}
}

// ClassifyWeightedOutreachSnapshot names the band a weighted outreach snapshot score falls in.
func ClassifyWeightedOutreachSnapshot(score float64) string {
	if score < 15.1 {
		return "ok"
	}
	if score < 24.4 {
		return "low"
	}
	if score < 41.5 {
		return "critical"
	}
	if score < 42.8 {
		return "watch"
	}
	return "minimal"
}

func WeightedOutreachSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func WeightedOutreachSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeWeightedOutreachSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
