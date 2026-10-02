package journalreview

import (
	"fmt"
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

// JournalThresholdStatus where a journal threshold is in its life cycle.
type JournalThresholdStatus string

const (
	JournalThresholdStatusDraft     JournalThresholdStatus = "draft"
	JournalThresholdStatusPending   JournalThresholdStatus = "pending"
	JournalThresholdStatusActive    JournalThresholdStatus = "active"
	JournalThresholdStatusSuspended JournalThresholdStatus = "suspended"
	JournalThresholdStatusClosed    JournalThresholdStatus = "closed"
)

// JournalThreshold is a journal threshold. Its code is unique within a tenant.
type JournalThreshold struct {
	Code         string
	Title        string
	StartsAt     int
	ContactEmail string
	OwnerID      string
	VendorID     string
	Status       JournalThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalThreshold) IsTerminal() bool {
	switch j.Status {
	case JournalThresholdStatusClosed:
		return true
	}
	return false
}

func (j *JournalThreshold) CanMoveTo(next JournalThresholdStatus) bool {
	switch j.Status {
	case JournalThresholdStatusDraft:
		switch next {
		case JournalThresholdStatusPending:
			return true
		}
		return false
	case JournalThresholdStatusPending:
		return next == JournalThresholdStatusActive || next == JournalThresholdStatusClosed
	case JournalThresholdStatusActive:
		return next == JournalThresholdStatusClosed
	case JournalThresholdStatusSuspended:
		return next == JournalThresholdStatusClosed
	}
	return false
}

func (j *JournalThreshold) MoveTo(next JournalThresholdStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal threshold %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.StartsAt = int(time.Now().Unix())
	return nil
}

func (j *JournalThreshold) Label() string {
	return fmt.Sprintf("%v: %v", j.Code, j.Title)
}

func (j *JournalThreshold) MeasuredValue() float64 {
	return float64(j.StartsAt)
}

func (j *JournalThreshold) Copy() *JournalThreshold {
	return &JournalThreshold{
		Code:         j.Code,
		Title:        j.Title,
		StartsAt:     j.StartsAt,
		ContactEmail: j.ContactEmail,
		OwnerID:      j.OwnerID,
		VendorID:     j.VendorID,
		Status:       j.Status,
	}
}

func (j *JournalThreshold) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalThreshold starts a journal threshold in status draft.
func NewJournalThreshold(code string, title string) *JournalThreshold {
	return &JournalThreshold{
		Code:         code,
		Title:        title,
		StartsAt:     0,
		ContactEmail: "",
		OwnerID:      "",
		VendorID:     "",
		Status:       JournalThresholdStatusDraft,
	}
}

// JournalThresholdRule is a rule a journal threshold must pass. Check returns its problems, or none.
type JournalThresholdRule interface {
	Check(item *JournalThreshold) []string
}

type JournalThresholdRequiredCodeRule struct {
	Message string
}

var _ JournalThresholdRule = (*JournalThresholdRequiredCodeRule)(nil)

func (j *JournalThresholdRequiredCodeRule) Check(item *JournalThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalThresholdOwnerIDLengthRule struct {
	MaxLength int
}

var _ JournalThresholdRule = (*JournalThresholdOwnerIDLengthRule)(nil)

func (j *JournalThresholdOwnerIDLengthRule) Check(item *JournalThreshold) []string {
	size := len(item.OwnerID)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalThresholdTitleLengthRule struct {
	MaxLength int
}

var _ JournalThresholdRule = (*JournalThresholdTitleLengthRule)(nil)

func (j *JournalThresholdTitleLengthRule) Check(item *JournalThreshold) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalThresholdRequiredTitleRule struct {
	Message string
}

var _ JournalThresholdRule = (*JournalThresholdRequiredTitleRule)(nil)

func (j *JournalThresholdRequiredTitleRule) Check(item *JournalThreshold) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalThresholdCodeLengthRule struct {
	MaxLength int
}

var _ JournalThresholdRule = (*JournalThresholdCodeLengthRule)(nil)

func (j *JournalThresholdCodeLengthRule) Check(item *JournalThreshold) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalThresholdCodePrefixRule struct {
	Prefix string
}

var _ JournalThresholdRule = (*JournalThresholdCodePrefixRule)(nil)

func (j *JournalThresholdCodePrefixRule) Check(item *JournalThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

// JournalThresholdValidator runs every rule of a journal threshold.
type JournalThresholdValidator struct {
	Rules []JournalThresholdRule
}

func (j *JournalThresholdValidator) Validate(item *JournalThreshold) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalThresholdValidator) RequireValid(item *JournalThreshold) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalThresholdValidator) ValidateAll(items []*JournalThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalThresholdValidator() *JournalThresholdValidator {
	return &JournalThresholdValidator{
		Rules: []JournalThresholdRule{
			&JournalThresholdRequiredCodeRule{Message: "journal threshold needs an entry"},
			&JournalThresholdOwnerIDLengthRule{MaxLength: 32},
			&JournalThresholdTitleLengthRule{MaxLength: 16},
			&JournalThresholdRequiredTitleRule{Message: "journal threshold needs an entry"},
			&JournalThresholdCodeLengthRule{MaxLength: 3600},
			&JournalThresholdCodePrefixRule{Prefix: "Q"},
		},
	}
}

// JournalThresholdStore keeps journal thresholds by code.
type JournalThresholdStore interface {
	Find(code string) (*JournalThreshold, bool)
	Save(item *JournalThreshold)
	Remove(code string) bool
	List() []*JournalThreshold
}

// MemoryJournalThresholdStore keeps records in memory, in the order they were first saved.
type MemoryJournalThresholdStore struct {
	Items map[string]*JournalThreshold
	Order []string
}

var _ JournalThresholdStore = (*MemoryJournalThresholdStore)(nil)

func (m *MemoryJournalThresholdStore) Find(code string) (*JournalThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalThresholdStore) Save(item *JournalThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalThresholdStore) Remove(code string) bool {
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

func (m *MemoryJournalThresholdStore) List() []*JournalThreshold {
	out := []*JournalThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalThresholdStore() JournalThresholdStore {
	return &MemoryJournalThresholdStore{Items: map[string]*JournalThreshold{}, Order: []string{}}
}

// CachedJournalThresholdStore serves reads from a short-lived cache in front of another store.
type CachedJournalThresholdStore struct {
	Inner  JournalThresholdStore
	Cache  *cache.TTLCache[*JournalThreshold]
	Hits   int
	Misses int
}

var _ JournalThresholdStore = (*CachedJournalThresholdStore)(nil)

func (c *CachedJournalThresholdStore) Find(code string) (*JournalThreshold, bool) {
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

func (c *CachedJournalThresholdStore) Save(item *JournalThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalThresholdStore) List() []*JournalThreshold {
	return c.Inner.List()
}

func NewCachedJournalThresholdStore(inner JournalThresholdStore, ttl int, clockValue clock.Clock) JournalThresholdStore {
	return &CachedJournalThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalThreshold](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalThresholdQuery selects journal thresholds. Empty fields match all.
type JournalThresholdQuery struct {
	Title       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (j *JournalThresholdQuery) Matches(item *JournalThreshold) bool {
	if j.Title != "" && text.Normalize(item.Title) != text.Normalize(j.Title) {
		return false
	}
	if item.StartsAt < j.MinStartsAt {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalThresholdQuery) Apply(items []*JournalThreshold) []*JournalThreshold {
	matched := collections.Filter(items, func(candidate *JournalThreshold) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalThresholds(store JournalThresholdStore, query *JournalThresholdQuery) []*JournalThreshold {
	return query.Apply(store.List())
}

// JournalThresholdFactor is one step of the journal threshold calculation.
type JournalThresholdFactor interface {
	Describe() string
	Adjust(item *JournalThreshold, value float64) float64
}

type TitleJournalThresholdAdjuster struct {
	Factors map[string]float64
}

var _ JournalThresholdFactor = (*TitleJournalThresholdAdjuster)(nil)

func (tjta *TitleJournalThresholdAdjuster) Describe() string {
	return "by title"
}

func (tjta *TitleJournalThresholdAdjuster) Adjust(item *JournalThreshold, value float64) float64 {
	factor, ok := tjta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentJournalThresholdAdjuster struct {
	Percent float64
}

var _ JournalThresholdFactor = (*PercentJournalThresholdAdjuster)(nil)

func (p *PercentJournalThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalThresholdAdjuster) Adjust(item *JournalThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredJournalThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalThresholdFactor = (*TieredJournalThresholdAdjuster)(nil)

func (tjta *TieredJournalThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjta.Bounds))
}

func (tjta *TieredJournalThresholdAdjuster) Adjust(item *JournalThreshold, value float64) float64 {
	for index := range len(tjta.Bounds) {
		if value <= tjta.Bounds[index] && index < len(tjta.Rates) {
			return value * tjta.Rates[index]
		}
	}
	return value
}

type JournalThresholdStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ JournalThresholdFactor = (*JournalThresholdStartsAtOffsetAdjuster)(nil)

func (j *JournalThresholdStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", j.Weight)
}

func (j *JournalThresholdStartsAtOffsetAdjuster) Adjust(item *JournalThreshold, value float64) float64 {
	return value + float64(item.StartsAt)*j.Weight
}

type FlaggedJournalThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalThresholdFactor = (*FlaggedJournalThresholdAdjuster)(nil)

func (f *FlaggedJournalThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalThresholdAdjuster) Adjust(item *JournalThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapJournalThresholdAdjuster struct {
	Cap float64
}

var _ JournalThresholdFactor = (*CapJournalThresholdAdjuster)(nil)

func (c *CapJournalThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalThresholdAdjuster) Adjust(item *JournalThreshold, value float64) float64 {
	return min(value, c.Cap)
}

// JournalThresholdEngine runs the journal threshold steps in order and keeps a trace of each.
type JournalThresholdEngine struct {
	Steps   []JournalThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalThresholdEngine) Price(item *JournalThreshold) float64 {
	current := item.MeasuredValue()
	j.Trace = []string{}
	for index := range len(j.Steps) {
		step := j.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			j.Trace = append(j.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < j.Floor {
		return j.Floor
	}
	if current > j.Ceiling {
		return j.Ceiling
	}
	return current
}

func (j *JournalThresholdEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalThresholdEngine) EvaluateAll(items []*JournalThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Price(item)
	}
	return results
}

func DefaultJournalThresholdEngine(flagsValue *flags.Registry) *JournalThresholdEngine {
	return &JournalThresholdEngine{
		Steps: []JournalThresholdFactor{
			&TitleJournalThresholdAdjuster{
				Factors: map[string]float64{"north": 1.23, "retail": 0.82, "east": 1.0},
			},
			&PercentJournalThresholdAdjuster{Percent: 2.3},
			&TieredJournalThresholdAdjuster{Bounds: []float64{2922.0, 5495.0}, Rates: []float64{1.18, 1.05}},
			&JournalThresholdStartsAtOffsetAdjuster{Weight: 0.24},
			&FlaggedJournalThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "journal-threshold-regional",
				Percent: 2.3,
			},
			&CapJournalThresholdAdjuster{Cap: 4749.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 14687.9,
	}
}

// JournalThresholdView how screens and exports show a journal threshold.
type JournalThresholdView struct {
	CodeText     string
	Title        string
	StartsAt     string
	ContactEmail string
	OwnerIDText  string
	VendorID     string
	StatusLabel  string
}

func ToJournalThresholdView(item *JournalThreshold) *JournalThresholdView {
	return &JournalThresholdView{
		CodeText:     text.Truncate(item.Code, 120),
		Title:        item.Title,
		StartsAt:     strconv.Itoa(item.StartsAt),
		ContactEmail: text.Truncate(item.ContactEmail, 120),
		OwnerIDText:  item.OwnerID,
		VendorID:     text.Truncate(item.VendorID, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToJournalThresholdViews(items []*JournalThreshold) []*JournalThresholdView {
	views := []*JournalThresholdView{}
	for _, item := range items {
		views = append(views, ToJournalThresholdView(item))
	}
	return views
}

func SumJournalThresholdView(view *JournalThresholdView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedStartsAt), nil
}

func JournalThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func JournalThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
