package rollup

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

// RollingWishlistCheckpointStatus where a rolling wishlist checkpoint is in its life cycle.
type RollingWishlistCheckpointStatus string

const (
	RollingWishlistCheckpointStatusPlanned    RollingWishlistCheckpointStatus = "planned"
	RollingWishlistCheckpointStatusScheduled  RollingWishlistCheckpointStatus = "scheduled"
	RollingWishlistCheckpointStatusInProgress RollingWishlistCheckpointStatus = "in_progress"
	RollingWishlistCheckpointStatusCompleted  RollingWishlistCheckpointStatus = "completed"
	RollingWishlistCheckpointStatusCancelled  RollingWishlistCheckpointStatus = "cancelled"
)

// RollingWishlistCheckpoint is a rolling wishlist checkpoint. Its code is unique within a tenant.
type RollingWishlistCheckpoint struct {
	Code         string
	Label        string
	ShelfCode    string
	ContactEmail string
	Channel      string
	Rate         float64
	Quantity     int
	Capacity     int
	Checksum     string
	Status       RollingWishlistCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingWishlistCheckpoint) IsTerminal() bool {
	switch r.Status {
	case RollingWishlistCheckpointStatusCancelled:
		return true
	}
	return false
}

func (r *RollingWishlistCheckpoint) CanMoveTo(next RollingWishlistCheckpointStatus) bool {
	switch r.Status {
	case RollingWishlistCheckpointStatusPlanned:
		return next == RollingWishlistCheckpointStatusScheduled || next == RollingWishlistCheckpointStatusCancelled
	case RollingWishlistCheckpointStatusScheduled:
		return next == RollingWishlistCheckpointStatusCompleted || next == RollingWishlistCheckpointStatusCancelled
	case RollingWishlistCheckpointStatusInProgress:
		return next == RollingWishlistCheckpointStatusCompleted
	case RollingWishlistCheckpointStatusCompleted:
		switch next {
		case RollingWishlistCheckpointStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RollingWishlistCheckpoint) MoveTo(next RollingWishlistCheckpointStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling wishlist checkpoint %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingWishlistCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rolling wishlist checkpoint", r.Code)
}

func (r *RollingWishlistCheckpoint) ProjectedValue() float64 {
	return math.Round((r.Rate-float64(r.Capacity))*100) / 100
}

func (r *RollingWishlistCheckpoint) Copy() *RollingWishlistCheckpoint {
	return &RollingWishlistCheckpoint{
		Code:         r.Code,
		Label:        r.Label,
		ShelfCode:    r.ShelfCode,
		ContactEmail: r.ContactEmail,
		Channel:      r.Channel,
		Rate:         r.Rate,
		Quantity:     r.Quantity,
		Capacity:     r.Capacity,
		Checksum:     r.Checksum,
		Status:       r.Status,
	}
}

func (r *RollingWishlistCheckpoint) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingWishlistCheckpoint starts a rolling wishlist checkpoint in status planned.
func NewRollingWishlistCheckpoint(code string, label string) *RollingWishlistCheckpoint {
	return &RollingWishlistCheckpoint{
		Code:         code,
		Label:        label,
		ShelfCode:    "",
		ContactEmail: "",
		Channel:      "",
		Rate:         0.0,
		Quantity:     0,
		Capacity:     0,
		Checksum:     "",
		Status:       RollingWishlistCheckpointStatusPlanned,
	}
}

// RollingWishlistCheckpointRule is a rule a rolling wishlist checkpoint must pass. Check returns its
// problems, or none.
type RollingWishlistCheckpointRule interface {
	Check(item *RollingWishlistCheckpoint) []string
}

type RollingWishlistCheckpointRequiredCodeRule struct {
	Message string
}

var _ RollingWishlistCheckpointRule = (*RollingWishlistCheckpointRequiredCodeRule)(nil)

func (r *RollingWishlistCheckpointRequiredCodeRule) Check(item *RollingWishlistCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingWishlistCheckpointRequiredLabelRule struct {
	Message string
}

var _ RollingWishlistCheckpointRule = (*RollingWishlistCheckpointRequiredLabelRule)(nil)

func (r *RollingWishlistCheckpointRequiredLabelRule) Check(item *RollingWishlistCheckpoint) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingWishlistCheckpointRequiredShelfCodeRule struct {
	Message string
}

var _ RollingWishlistCheckpointRule = (*RollingWishlistCheckpointRequiredShelfCodeRule)(nil)

func (r *RollingWishlistCheckpointRequiredShelfCodeRule) Check(item *RollingWishlistCheckpoint) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingWishlistCheckpointQuantityRangeRule struct {
	Min int
	Max int
}

var _ RollingWishlistCheckpointRule = (*RollingWishlistCheckpointQuantityRangeRule)(nil)

func (r *RollingWishlistCheckpointQuantityRangeRule) Check(item *RollingWishlistCheckpoint) []string {
	value := item.Quantity
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, r.Max))
	}
	return problems
}

// RollingWishlistCheckpointValidator runs every rule of a rolling wishlist checkpoint.
type RollingWishlistCheckpointValidator struct {
	Rules []RollingWishlistCheckpointRule
}

func (r *RollingWishlistCheckpointValidator) Validate(item *RollingWishlistCheckpoint) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingWishlistCheckpointValidator) RequireValid(item *RollingWishlistCheckpoint) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingWishlistCheckpointValidator) ValidateAll(items []*RollingWishlistCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingWishlistCheckpointValidator() *RollingWishlistCheckpointValidator {
	return &RollingWishlistCheckpointValidator{
		Rules: []RollingWishlistCheckpointRule{
			&RollingWishlistCheckpointRequiredCodeRule{Message: "rolling wishlist checkpoint needs this field"},
			&RollingWishlistCheckpointRequiredLabelRule{Message: "rolling wishlist checkpoint needs this field"},
			&RollingWishlistCheckpointRequiredShelfCodeRule{
				Message: "rolling wishlist checkpoint needs this field",
			},
			&RollingWishlistCheckpointQuantityRangeRule{Min: 16, Max: 120},
		},
	}
}

// RollingWishlistCheckpointStore keeps rolling wishlist checkpoints by code.
type RollingWishlistCheckpointStore interface {
	Find(code string) (*RollingWishlistCheckpoint, bool)
	Save(item *RollingWishlistCheckpoint)
	Remove(code string) bool
	List() []*RollingWishlistCheckpoint
}

// MemoryRollingWishlistCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryRollingWishlistCheckpointStore struct {
	Items map[string]*RollingWishlistCheckpoint
	Order []string
}

var _ RollingWishlistCheckpointStore = (*MemoryRollingWishlistCheckpointStore)(nil)

func (m *MemoryRollingWishlistCheckpointStore) Find(code string) (*RollingWishlistCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingWishlistCheckpointStore) Save(item *RollingWishlistCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingWishlistCheckpointStore) Remove(code string) bool {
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

func (m *MemoryRollingWishlistCheckpointStore) List() []*RollingWishlistCheckpoint {
	out := []*RollingWishlistCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingWishlistCheckpointStore() RollingWishlistCheckpointStore {
	return &MemoryRollingWishlistCheckpointStore{
		Items: map[string]*RollingWishlistCheckpoint{},
		Order: []string{},
	}
}

// CachedRollingWishlistCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedRollingWishlistCheckpointStore struct {
	Inner  RollingWishlistCheckpointStore
	Cache  *cache.TTLCache[*RollingWishlistCheckpoint]
	Hits   int
	Misses int
}

var _ RollingWishlistCheckpointStore = (*CachedRollingWishlistCheckpointStore)(nil)

func (c *CachedRollingWishlistCheckpointStore) Find(code string) (*RollingWishlistCheckpoint, bool) {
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

func (c *CachedRollingWishlistCheckpointStore) Save(item *RollingWishlistCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingWishlistCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingWishlistCheckpointStore) List() []*RollingWishlistCheckpoint {
	return c.Inner.List()
}

func NewCachedRollingWishlistCheckpointStore(inner RollingWishlistCheckpointStore, ttl int, clockValue clock.Clock) RollingWishlistCheckpointStore {
	return &CachedRollingWishlistCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingWishlistCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingWishlistCheckpointQuery selects rolling wishlist checkpoints. Empty fields match all.
type RollingWishlistCheckpointQuery struct {
	Channel     string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (r *RollingWishlistCheckpointQuery) Matches(item *RollingWishlistCheckpoint) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Quantity < r.MinQuantity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingWishlistCheckpointQuery) Apply(items []*RollingWishlistCheckpoint) []*RollingWishlistCheckpoint {
	matched := collections.Filter(items, func(candidate *RollingWishlistCheckpoint) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingWishlistCheckpoints(store RollingWishlistCheckpointStore, query *RollingWishlistCheckpointQuery) []*RollingWishlistCheckpoint {
	return query.Apply(store.List())
}

// RollingWishlistCheckpointStep is one step of the rolling wishlist checkpoint calculation.
type RollingWishlistCheckpointStep interface {
	Describe() string
	Adjust(item *RollingWishlistCheckpoint, value float64) float64
}

type TieredRollingWishlistCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingWishlistCheckpointStep = (*TieredRollingWishlistCheckpointAdjuster)(nil)

func (trwca *TieredRollingWishlistCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trwca.Bounds))
}

func (trwca *TieredRollingWishlistCheckpointAdjuster) Adjust(item *RollingWishlistCheckpoint, value float64) float64 {
	for index := range len(trwca.Bounds) {
		if value <= trwca.Bounds[index] && index < len(trwca.Rates) {
			return value * trwca.Rates[index]
		}
	}
	return value
}

type MinimumRollingWishlistCheckpointAdjuster struct {
	Minimum float64
}

var _ RollingWishlistCheckpointStep = (*MinimumRollingWishlistCheckpointAdjuster)(nil)

func (m *MinimumRollingWishlistCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingWishlistCheckpointAdjuster) Adjust(item *RollingWishlistCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RollingWishlistCheckpointRateOffsetAdjuster struct {
	Weight float64
}

var _ RollingWishlistCheckpointStep = (*RollingWishlistCheckpointRateOffsetAdjuster)(nil)

func (r *RollingWishlistCheckpointRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", r.Weight)
}

func (r *RollingWishlistCheckpointRateOffsetAdjuster) Adjust(item *RollingWishlistCheckpoint, value float64) float64 {
	return value + item.Rate*r.Weight
}

// RollingWishlistCheckpointEngine runs the rolling wishlist checkpoint steps in order and keeps a trace of
// each.
type RollingWishlistCheckpointEngine struct {
	Steps   []RollingWishlistCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingWishlistCheckpointEngine) Price(item *RollingWishlistCheckpoint) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingWishlistCheckpointEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingWishlistCheckpointEngine) EvaluateAll(items []*RollingWishlistCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingWishlistCheckpointEngine() *RollingWishlistCheckpointEngine {
	return &RollingWishlistCheckpointEngine{
		Steps: []RollingWishlistCheckpointStep{
			&TieredRollingWishlistCheckpointAdjuster{
				Bounds: []float64{485.0, 3627.0, 4549.0, 9266.0},
				Rates:  []float64{0.94, 0.94, 0.84, 1.14},
			},
			&MinimumRollingWishlistCheckpointAdjuster{Minimum: 3.9},
			&RollingWishlistCheckpointRateOffsetAdjuster{Weight: 0.57},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 34951.1,
	}
}

// RollingWishlistCheckpointView how screens and exports show a rolling wishlist checkpoint.
type RollingWishlistCheckpointView struct {
	Code         string
	Label        string
	ShelfCode    string
	ContactEmail string
	ChannelText  string
	RateText     string
	Quantity     string
	CapacityText string
	Checksum     string
	StatusLabel  string
}

func ToRollingWishlistCheckpointView(item *RollingWishlistCheckpoint) *RollingWishlistCheckpointView {
	return &RollingWishlistCheckpointView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 120),
		ShelfCode:    item.ShelfCode,
		ContactEmail: item.ContactEmail,
		ChannelText:  item.Channel,
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Quantity:     strconv.Itoa(item.Quantity),
		CapacityText: strconv.Itoa(item.Capacity),
		Checksum:     text.Truncate(item.Checksum, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingWishlistCheckpointViews(items []*RollingWishlistCheckpoint) []*RollingWishlistCheckpointView {
	views := []*RollingWishlistCheckpointView{}
	for _, item := range items {
		views = append(views, ToRollingWishlistCheckpointView(item))
	}
	return views
}

func SumRollingWishlistCheckpointView(view *RollingWishlistCheckpointView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedRate + float64(parsedQuantity) + float64(parsedCapacity), nil
}

// ClassifyRollingWishlistCheckpoint names the band a rolling wishlist checkpoint score falls in.
func ClassifyRollingWishlistCheckpoint(score float64) string {
	if score < 14.8 {
		return "low"
	}
	if score < 45.4 {
		return "medium"
	}
	if score < 76.1 {
		return "elevated"
	}
	return "minimal"
}

// ProbeRollingWishlistCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeRollingWishlistCheckpoint() int {
	policy := retry.DefaultPolicy("rolling-wishlist-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeRollingWishlistCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRollingWishlistCheckpointCode puts a rolling wishlist checkpoint code in its canonical RWC- form.
func NormalizeRollingWishlistCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RWC-") {
		return clean
	}
	return fmt.Sprintf("RWC-%v", strings.ReplaceAll(clean, " ", "-"))
}
