package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideAssignmentStatus where a curbside assignment is in its life cycle.
type CurbsideAssignmentStatus string

const (
	CurbsideAssignmentStatusPlanned    CurbsideAssignmentStatus = "planned"
	CurbsideAssignmentStatusScheduled  CurbsideAssignmentStatus = "scheduled"
	CurbsideAssignmentStatusInProgress CurbsideAssignmentStatus = "in_progress"
	CurbsideAssignmentStatusCompleted  CurbsideAssignmentStatus = "completed"
	CurbsideAssignmentStatusCancelled  CurbsideAssignmentStatus = "cancelled"
)

// CurbsideAssignment is the record of a curbside assignment and its current status.
type CurbsideAssignment struct {
	Code       string
	Label      string
	ExpiresAt  int
	UnitPrice  float64
	Tags       []string
	Attributes map[string]string
	VendorID   string
	Pinned     bool
	Title      string
	Retries    int
	Checksum   string
	Status     CurbsideAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideAssignment) IsTerminal() bool {
	switch c.Status {
	case CurbsideAssignmentStatusCancelled:
		return true
	}
	return false
}

func (c *CurbsideAssignment) CanMoveTo(next CurbsideAssignmentStatus) bool {
	switch c.Status {
	case CurbsideAssignmentStatusPlanned:
		return next == CurbsideAssignmentStatusCancelled
	case CurbsideAssignmentStatusScheduled:
		switch next {
		case CurbsideAssignmentStatusCancelled:
			return true
		}
		return false
	case CurbsideAssignmentStatusInProgress:
		switch next {
		case CurbsideAssignmentStatusCompleted, CurbsideAssignmentStatusCancelled:
			return true
		}
		return false
	case CurbsideAssignmentStatusCompleted:
		switch next {
		case CurbsideAssignmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideAssignment) MoveTo(next CurbsideAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CurbsideAssignment) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CurbsideAssignment) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CurbsideAssignment) WeightedValue() float64 {
	return math.Round(c.UnitPrice*float64(c.ExpiresAt)*100) / 100
}

func (c *CurbsideAssignment) Copy() *CurbsideAssignment {
	return &CurbsideAssignment{
		Code:       c.Code,
		Label:      c.Label,
		ExpiresAt:  c.ExpiresAt,
		UnitPrice:  c.UnitPrice,
		Tags:       c.Tags,
		Attributes: c.Attributes,
		VendorID:   c.VendorID,
		Pinned:     c.Pinned,
		Title:      c.Title,
		Retries:    c.Retries,
		Checksum:   c.Checksum,
		Status:     c.Status,
	}
}

func (c *CurbsideAssignment) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCurbsideAssignment starts a curbside assignment in status planned.
func NewCurbsideAssignment(code string, label string) *CurbsideAssignment {
	return &CurbsideAssignment{
		Code:       code,
		Label:      label,
		ExpiresAt:  0,
		UnitPrice:  0.0,
		Tags:       []string{},
		Attributes: map[string]string{},
		VendorID:   "",
		Pinned:     false,
		Title:      "",
		Retries:    0,
		Checksum:   "",
		Status:     CurbsideAssignmentStatusPlanned,
	}
}

// CurbsideAssignmentRule is a rule a curbside assignment must pass. Check returns its problems, or none.
type CurbsideAssignmentRule interface {
	Check(item *CurbsideAssignment) []string
}

type CurbsideAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideAssignmentRule = (*CurbsideAssignmentCodeLengthRule)(nil)

func (c *CurbsideAssignmentCodeLengthRule) Check(item *CurbsideAssignment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideAssignmentRequiredVendorIDRule struct {
	Message string
}

var _ CurbsideAssignmentRule = (*CurbsideAssignmentRequiredVendorIDRule)(nil)

func (c *CurbsideAssignmentRequiredVendorIDRule) Check(item *CurbsideAssignment) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideAssignmentUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideAssignmentRule = (*CurbsideAssignmentUnitPriceRangeRule)(nil)

func (c *CurbsideAssignmentUnitPriceRangeRule) Check(item *CurbsideAssignment) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideAssignmentTitleLengthRule struct {
	MaxLength int
}

var _ CurbsideAssignmentRule = (*CurbsideAssignmentTitleLengthRule)(nil)

func (c *CurbsideAssignmentTitleLengthRule) Check(item *CurbsideAssignment) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideAssignmentValidator runs every rule of a curbside assignment.
type CurbsideAssignmentValidator struct {
	Rules []CurbsideAssignmentRule
}

func (c *CurbsideAssignmentValidator) Validate(item *CurbsideAssignment) []string {
	problems := []string{}
	for _, ruleValue := range c.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideAssignmentValidator) RequireValid(item *CurbsideAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideAssignmentValidator) ValidateAll(items []*CurbsideAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideAssignmentValidator() *CurbsideAssignmentValidator {
	return &CurbsideAssignmentValidator{
		Rules: []CurbsideAssignmentRule{
			&CurbsideAssignmentCodeLengthRule{MaxLength: 1000},
			&CurbsideAssignmentRequiredVendorIDRule{Message: "curbside assignment needs an entry"},
			&CurbsideAssignmentUnitPriceRangeRule{Min: 8.9, Max: 4621.8},
			&CurbsideAssignmentTitleLengthRule{MaxLength: 16},
		},
	}
}

// CurbsideAssignmentStore keeps curbside assignments by code.
type CurbsideAssignmentStore interface {
	Find(code string) (*CurbsideAssignment, bool)
	Save(item *CurbsideAssignment)
	Remove(code string) bool
	List() []*CurbsideAssignment
}

// MemoryCurbsideAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideAssignmentStore struct {
	Items map[string]*CurbsideAssignment
	Order []string
}

var _ CurbsideAssignmentStore = (*MemoryCurbsideAssignmentStore)(nil)

func (m *MemoryCurbsideAssignmentStore) Find(code string) (*CurbsideAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideAssignmentStore) Save(item *CurbsideAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideAssignmentStore) Remove(code string) bool {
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

func (m *MemoryCurbsideAssignmentStore) List() []*CurbsideAssignment {
	out := []*CurbsideAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideAssignmentStore() CurbsideAssignmentStore {
	return &MemoryCurbsideAssignmentStore{Items: map[string]*CurbsideAssignment{}, Order: []string{}}
}

// CachedCurbsideAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideAssignmentStore struct {
	Inner  CurbsideAssignmentStore
	Cache  *cache.TTLCache[*CurbsideAssignment]
	Hits   int
	Misses int
}

var _ CurbsideAssignmentStore = (*CachedCurbsideAssignmentStore)(nil)

func (c *CachedCurbsideAssignmentStore) Find(code string) (*CurbsideAssignment, bool) {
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

func (c *CachedCurbsideAssignmentStore) Save(item *CurbsideAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideAssignmentStore) List() []*CurbsideAssignment {
	return c.Inner.List()
}

func NewCachedCurbsideAssignmentStore(inner CurbsideAssignmentStore, ttl int, clockValue clock.Clock) CurbsideAssignmentStore {
	return &CachedCurbsideAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideAssignment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideAssignmentQuery selects curbside assignments. Empty fields match all.
type CurbsideAssignmentQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (c *CurbsideAssignmentQuery) Matches(item *CurbsideAssignment) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Retries < c.MinRetries {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideAssignmentQuery) Apply(items []*CurbsideAssignment) []*CurbsideAssignment {
	matched := collections.Filter(items, func(candidate *CurbsideAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideAssignments(store CurbsideAssignmentStore, query *CurbsideAssignmentQuery) []*CurbsideAssignment {
	return query.Apply(store.List())
}

// CurbsideAssignmentAdjuster is one step of the curbside assignment calculation.
type CurbsideAssignmentAdjuster interface {
	Describe() string
	Adjust(item *CurbsideAssignment, value float64) float64
}

type TieredCurbsideAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideAssignmentAdjuster = (*TieredCurbsideAssignmentAdjuster)(nil)

func (tcaa *TieredCurbsideAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredCurbsideAssignmentAdjuster) Adjust(item *CurbsideAssignment, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

type MinimumCurbsideAssignmentAdjuster struct {
	Minimum float64
}

var _ CurbsideAssignmentAdjuster = (*MinimumCurbsideAssignmentAdjuster)(nil)

func (m *MinimumCurbsideAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideAssignmentAdjuster) Adjust(item *CurbsideAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CurbsideAssignmentRetriesOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideAssignmentAdjuster = (*CurbsideAssignmentRetriesOffsetAdjuster)(nil)

func (c *CurbsideAssignmentRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", c.Weight)
}

func (c *CurbsideAssignmentRetriesOffsetAdjuster) Adjust(item *CurbsideAssignment, value float64) float64 {
	return value + float64(item.Retries)*c.Weight
}

type FlaggedCurbsideAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideAssignmentAdjuster = (*FlaggedCurbsideAssignmentAdjuster)(nil)

func (f *FlaggedCurbsideAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideAssignmentAdjuster) Adjust(item *CurbsideAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CurbsideAssignmentEngine runs the curbside assignment steps in order and keeps a trace of each.
type CurbsideAssignmentEngine struct {
	Steps   []CurbsideAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideAssignmentEngine) Evaluate(item *CurbsideAssignment) float64 {
	current := item.WeightedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideAssignmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideAssignmentEngine) EvaluateAll(items []*CurbsideAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCurbsideAssignmentEngine(flagsValue *flags.Registry) *CurbsideAssignmentEngine {
	return &CurbsideAssignmentEngine{
		Steps: []CurbsideAssignmentAdjuster{
			&TieredCurbsideAssignmentAdjuster{
				Bounds: []float64{1369.0, 2224.0, 7583.0, 9932.0},
				Rates:  []float64{0.8, 1.12, 1.11, 0.99},
			},
			&MinimumCurbsideAssignmentAdjuster{Minimum: 30.2},
			&CurbsideAssignmentRetriesOffsetAdjuster{Weight: 0.85},
			&FlaggedCurbsideAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "curbside-assignment-regional",
				Percent: 6.3,
			},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 39942.6,
	}
}

// CurbsideAssignmentView how screens and exports show a curbside assignment.
type CurbsideAssignmentView struct {
	Code          string
	LabelText     string
	ExpiresAt     string
	UnitPriceText string
	VendorIDText  string
	Pinned        string
	Title         string
	Retries       string
	ChecksumText  string
	StatusLabel   string
}

func ToCurbsideAssignmentView(item *CurbsideAssignment) *CurbsideAssignmentView {
	return &CurbsideAssignmentView{
		Code:          item.Code,
		LabelText:     item.Label,
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		VendorIDText:  item.VendorID,
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		Title:         item.Title,
		Retries:       strconv.Itoa(item.Retries),
		ChecksumText:  item.Checksum,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideAssignmentViews(items []*CurbsideAssignment) []*CurbsideAssignmentView {
	views := []*CurbsideAssignmentView{}
	for _, item := range items {
		views = append(views, ToCurbsideAssignmentView(item))
	}
	return views
}

func SumCurbsideAssignmentView(view *CurbsideAssignmentView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedExpiresAt) + parsedUnitPrice + float64(parsedRetries), nil
}

// CurbsideAssignmentBudgetFit counts how many amounts fit in a budget of 48886.0, in order.
func CurbsideAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48886.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCurbsideAssignmentCode puts a curbside assignment code in its canonical CA- form.
func NormalizeCurbsideAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CurbsideAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
