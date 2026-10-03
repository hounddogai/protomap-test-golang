package group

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

// JournalEstimateStatus where a journal estimate is in its life cycle.
type JournalEstimateStatus string

const (
	JournalEstimateStatusIdle     JournalEstimateStatus = "idle"
	JournalEstimateStatusWarming  JournalEstimateStatus = "warming"
	JournalEstimateStatusReady    JournalEstimateStatus = "ready"
	JournalEstimateStatusDraining JournalEstimateStatus = "draining"
	JournalEstimateStatusStopped  JournalEstimateStatus = "stopped"
)

// JournalEstimate is a journal estimate as the journal team keeps it.
type JournalEstimate struct {
	Code       string
	Name       string
	MarginRate float64
	ShelfCode  string
	Source     string
	Attributes map[string]string
	Channel    string
	Segment    string
	Weight     float64
	PackSize   int
	Status     JournalEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalEstimate) IsTerminal() bool {
	switch j.Status {
	case JournalEstimateStatusStopped:
		return true
	}
	return false
}

func (j *JournalEstimate) CanMoveTo(next JournalEstimateStatus) bool {
	switch j.Status {
	case JournalEstimateStatusIdle:
		switch next {
		case JournalEstimateStatusWarming:
			return true
		}
		return false
	case JournalEstimateStatusWarming:
		return next == JournalEstimateStatusReady || next == JournalEstimateStatusDraining
	case JournalEstimateStatusReady:
		switch next {
		case JournalEstimateStatusDraining, JournalEstimateStatusStopped:
			return true
		}
		return false
	case JournalEstimateStatusDraining:
		return next == JournalEstimateStatusStopped
	}
	return false
}

func (j *JournalEstimate) MoveTo(next JournalEstimateStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal estimate %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalEstimate) Label() string {
	return fmt.Sprintf("%v %v", "journal estimate", j.Code)
}

func (j *JournalEstimate) Attribute(key string, fallback string) string {
	found, ok := j.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (j *JournalEstimate) EffectiveExposure() float64 {
	return math.Round((j.Weight+float64(j.PackSize))*100) / 100
}

func (j *JournalEstimate) Copy() *JournalEstimate {
	return &JournalEstimate{
		Code:       j.Code,
		Name:       j.Name,
		MarginRate: j.MarginRate,
		ShelfCode:  j.ShelfCode,
		Source:     j.Source,
		Attributes: j.Attributes,
		Channel:    j.Channel,
		Segment:    j.Segment,
		Weight:     j.Weight,
		PackSize:   j.PackSize,
		Status:     j.Status,
	}
}

func (j *JournalEstimate) GroupKey() string {
	return text.Normalize(j.Source)
}

// NewJournalEstimate starts a journal estimate in status idle.
func NewJournalEstimate(code string, name string) *JournalEstimate {
	return &JournalEstimate{
		Code:       code,
		Name:       name,
		MarginRate: 0.0,
		ShelfCode:  "",
		Source:     "",
		Attributes: map[string]string{},
		Channel:    "",
		Segment:    "",
		Weight:     0.0,
		PackSize:   0,
		Status:     JournalEstimateStatusIdle,
	}
}

// JournalEstimateRule is a rule a journal estimate must pass. Check returns its problems, or none.
type JournalEstimateRule interface {
	Check(item *JournalEstimate) []string
}

type JournalEstimateCodeLengthRule struct {
	MaxLength int
}

var _ JournalEstimateRule = (*JournalEstimateCodeLengthRule)(nil)

func (j *JournalEstimateCodeLengthRule) Check(item *JournalEstimate) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalEstimateCodePrefixRule struct {
	Prefix string
}

var _ JournalEstimateRule = (*JournalEstimateCodePrefixRule)(nil)

func (j *JournalEstimateCodePrefixRule) Check(item *JournalEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalEstimatePackSizeRangeRule struct {
	Min int
	Max int
}

var _ JournalEstimateRule = (*JournalEstimatePackSizeRangeRule)(nil)

func (j *JournalEstimatePackSizeRangeRule) Check(item *JournalEstimate) []string {
	value := item.PackSize
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalEstimateRequiredNameRule struct {
	Message string
}

var _ JournalEstimateRule = (*JournalEstimateRequiredNameRule)(nil)

func (j *JournalEstimateRequiredNameRule) Check(item *JournalEstimate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalEstimateValidator runs every rule of a journal estimate.
type JournalEstimateValidator struct {
	Rules []JournalEstimateRule
}

func (j *JournalEstimateValidator) Validate(item *JournalEstimate) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalEstimateValidator) RequireValid(item *JournalEstimate) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalEstimateValidator) ValidateAll(items []*JournalEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalEstimateValidator() *JournalEstimateValidator {
	return &JournalEstimateValidator{
		Rules: []JournalEstimateRule{
			&JournalEstimateCodeLengthRule{MaxLength: 3600},
			&JournalEstimateCodePrefixRule{Prefix: "X"},
			&JournalEstimatePackSizeRangeRule{Min: 16, Max: 255},
			&JournalEstimateRequiredNameRule{Message: "journal estimate needs this field"},
		},
	}
}

// JournalEstimateStore keeps journal estimates by code.
type JournalEstimateStore interface {
	Find(code string) (*JournalEstimate, bool)
	Save(item *JournalEstimate)
	Remove(code string) bool
	List() []*JournalEstimate
}

// MemoryJournalEstimateStore keeps records in memory, in the order they were first saved.
type MemoryJournalEstimateStore struct {
	Items map[string]*JournalEstimate
	Order []string
}

var _ JournalEstimateStore = (*MemoryJournalEstimateStore)(nil)

func (m *MemoryJournalEstimateStore) Find(code string) (*JournalEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalEstimateStore) Save(item *JournalEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalEstimateStore) Remove(code string) bool {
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

func (m *MemoryJournalEstimateStore) List() []*JournalEstimate {
	out := []*JournalEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalEstimateStore() JournalEstimateStore {
	return &MemoryJournalEstimateStore{Items: map[string]*JournalEstimate{}, Order: []string{}}
}

// CachedJournalEstimateStore serves reads from a short-lived cache in front of another store.
type CachedJournalEstimateStore struct {
	Inner  JournalEstimateStore
	Cache  *cache.TTLCache[*JournalEstimate]
	Hits   int
	Misses int
}

var _ JournalEstimateStore = (*CachedJournalEstimateStore)(nil)

func (c *CachedJournalEstimateStore) Find(code string) (*JournalEstimate, bool) {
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

func (c *CachedJournalEstimateStore) Save(item *JournalEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalEstimateStore) List() []*JournalEstimate {
	return c.Inner.List()
}

func NewCachedJournalEstimateStore(inner JournalEstimateStore, ttl int, clockValue clock.Clock) JournalEstimateStore {
	return &CachedJournalEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalEstimateQuery selects journal estimates. Empty fields match all.
type JournalEstimateQuery struct {
	Source      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (j *JournalEstimateQuery) Matches(item *JournalEstimate) bool {
	if j.Source != "" && text.Normalize(item.Source) != text.Normalize(j.Source) {
		return false
	}
	if item.PackSize < j.MinPackSize {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalEstimateQuery) Apply(items []*JournalEstimate) []*JournalEstimate {
	matched := collections.Filter(items, func(candidate *JournalEstimate) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalEstimates(store JournalEstimateStore, query *JournalEstimateQuery) []*JournalEstimate {
	return query.Apply(store.List())
}

// JournalEstimateView how screens and exports show a journal estimate.
type JournalEstimateView struct {
	CodeText    string
	NameText    string
	MarginRate  string
	ShelfCode   string
	Source      string
	ChannelText string
	SegmentText string
	WeightText  string
	PackSize    string
	StatusLabel string
}

func ToJournalEstimateView(item *JournalEstimate) *JournalEstimateView {
	return &JournalEstimateView{
		CodeText:    item.Code,
		NameText:    item.Name,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ShelfCode:   text.Truncate(item.ShelfCode, 40),
		Source:      item.Source,
		ChannelText: item.Channel,
		SegmentText: text.Truncate(item.Segment, 80),
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToJournalEstimateViews(items []*JournalEstimate) []*JournalEstimateView {
	views := []*JournalEstimateView{}
	for _, item := range items {
		views = append(views, ToJournalEstimateView(item))
	}
	return views
}

func SumJournalEstimateView(view *JournalEstimateView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedMarginRate + parsedWeight + float64(parsedPackSize), nil
}

func JournalEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeJournalEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
