// Package segment holds the primary funnel segment records of insights's funnel work, and the rules, stores,
// and calculations around them.
package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryFunnelSegmentStatus where a primary funnel segment is in its life cycle.
type PrimaryFunnelSegmentStatus string

const (
	PrimaryFunnelSegmentStatusCreated   PrimaryFunnelSegmentStatus = "created"
	PrimaryFunnelSegmentStatusValidated PrimaryFunnelSegmentStatus = "validated"
	PrimaryFunnelSegmentStatusPublished PrimaryFunnelSegmentStatus = "published"
	PrimaryFunnelSegmentStatusRetired   PrimaryFunnelSegmentStatus = "retired"
)

// PrimaryFunnelSegment is the record of a primary funnel segment and its current status.
type PrimaryFunnelSegment struct {
	Code       string
	Label      string
	Pinned     bool
	Revision   int
	ExpiresAt  int
	Attributes map[string]string
	Region     string
	Tags       []string
	Category   string
	GraceDays  int
	Ratio      float64
	Status     PrimaryFunnelSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryFunnelSegment) IsTerminal() bool {
	switch p.Status {
	case PrimaryFunnelSegmentStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryFunnelSegment) CanMoveTo(next PrimaryFunnelSegmentStatus) bool {
	switch p.Status {
	case PrimaryFunnelSegmentStatusCreated:
		switch next {
		case PrimaryFunnelSegmentStatusPublished, PrimaryFunnelSegmentStatusRetired:
			return true
		}
		return false
	case PrimaryFunnelSegmentStatusValidated:
		return next == PrimaryFunnelSegmentStatusPublished || next == PrimaryFunnelSegmentStatusRetired
	case PrimaryFunnelSegmentStatusPublished:
		return next == PrimaryFunnelSegmentStatusRetired
	}
	return false
}

func (p *PrimaryFunnelSegment) MoveTo(next PrimaryFunnelSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary funnel segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PrimaryFunnelSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary funnel segment", p.Code)
}

func (p *PrimaryFunnelSegment) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PrimaryFunnelSegment) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PrimaryFunnelSegment) ProjectedVolume() float64 {
	return math.Round(float64(p.ExpiresAt)*p.Ratio*100) / 100
}

func (p *PrimaryFunnelSegment) Copy() *PrimaryFunnelSegment {
	return &PrimaryFunnelSegment{
		Code:       p.Code,
		Label:      p.Label,
		Pinned:     p.Pinned,
		Revision:   p.Revision,
		ExpiresAt:  p.ExpiresAt,
		Attributes: p.Attributes,
		Region:     p.Region,
		Tags:       p.Tags,
		Category:   p.Category,
		GraceDays:  p.GraceDays,
		Ratio:      p.Ratio,
		Status:     p.Status,
	}
}

func (p *PrimaryFunnelSegment) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPrimaryFunnelSegment starts a primary funnel segment in status created.
func NewPrimaryFunnelSegment(code string, label string) *PrimaryFunnelSegment {
	return &PrimaryFunnelSegment{
		Code:       code,
		Label:      label,
		Pinned:     false,
		Revision:   0,
		ExpiresAt:  0,
		Attributes: map[string]string{},
		Region:     "",
		Tags:       []string{},
		Category:   "",
		GraceDays:  0,
		Ratio:      0.0,
		Status:     PrimaryFunnelSegmentStatusCreated,
	}
}

// PrimaryFunnelSegmentRule is a rule a primary funnel segment must pass. Check returns its problems, or none.
type PrimaryFunnelSegmentRule interface {
	Check(item *PrimaryFunnelSegment) []string
}

type PrimaryFunnelSegmentCodePrefixRule struct {
	Prefix string
}

var _ PrimaryFunnelSegmentRule = (*PrimaryFunnelSegmentCodePrefixRule)(nil)

func (p *PrimaryFunnelSegmentCodePrefixRule) Check(item *PrimaryFunnelSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryFunnelSegmentRegionLengthRule struct {
	MaxLength int
}

var _ PrimaryFunnelSegmentRule = (*PrimaryFunnelSegmentRegionLengthRule)(nil)

func (p *PrimaryFunnelSegmentRegionLengthRule) Check(item *PrimaryFunnelSegment) []string {
	size := len(item.Region)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryFunnelSegmentRevisionRangeRule struct {
	Min int
	Max int
}

var _ PrimaryFunnelSegmentRule = (*PrimaryFunnelSegmentRevisionRangeRule)(nil)

func (p *PrimaryFunnelSegmentRevisionRangeRule) Check(item *PrimaryFunnelSegment) []string {
	value := item.Revision
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryFunnelSegmentAllowedRegionRule struct {
	Allowed []string
}

var _ PrimaryFunnelSegmentRule = (*PrimaryFunnelSegmentAllowedRegionRule)(nil)

func (p *PrimaryFunnelSegmentAllowedRegionRule) Check(item *PrimaryFunnelSegment) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is duplicated", item.Region)}
	}
	return []string{}
}

type PrimaryFunnelSegmentRequiredCodeRule struct {
	Message string
}

var _ PrimaryFunnelSegmentRule = (*PrimaryFunnelSegmentRequiredCodeRule)(nil)

func (p *PrimaryFunnelSegmentRequiredCodeRule) Check(item *PrimaryFunnelSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryFunnelSegmentValidator runs every rule of a primary funnel segment.
type PrimaryFunnelSegmentValidator struct {
	Rules []PrimaryFunnelSegmentRule
}

func (p *PrimaryFunnelSegmentValidator) Validate(item *PrimaryFunnelSegment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryFunnelSegmentValidator) RequireValid(item *PrimaryFunnelSegment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryFunnelSegmentValidator) ValidateAll(items []*PrimaryFunnelSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryFunnelSegmentValidator() *PrimaryFunnelSegmentValidator {
	return &PrimaryFunnelSegmentValidator{
		Rules: []PrimaryFunnelSegmentRule{
			&PrimaryFunnelSegmentCodePrefixRule{Prefix: "X"},
			&PrimaryFunnelSegmentRegionLengthRule{MaxLength: 64},
			&PrimaryFunnelSegmentRevisionRangeRule{Min: 1000, Max: 3600},
			&PrimaryFunnelSegmentAllowedRegionRule{Allowed: []string{"adaptive", "regional"}},
			&PrimaryFunnelSegmentRequiredCodeRule{Message: "primary funnel segment needs a value"},
		},
	}
}

// PrimaryFunnelSegmentStore keeps primary funnel segments by code.
type PrimaryFunnelSegmentStore interface {
	Find(code string) (*PrimaryFunnelSegment, bool)
	Save(item *PrimaryFunnelSegment)
	Remove(code string) bool
	List() []*PrimaryFunnelSegment
}

// MemoryPrimaryFunnelSegmentStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryFunnelSegmentStore struct {
	Items map[string]*PrimaryFunnelSegment
	Order []string
}

var _ PrimaryFunnelSegmentStore = (*MemoryPrimaryFunnelSegmentStore)(nil)

func (m *MemoryPrimaryFunnelSegmentStore) Find(code string) (*PrimaryFunnelSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryFunnelSegmentStore) Save(item *PrimaryFunnelSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryFunnelSegmentStore) Remove(code string) bool {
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

func (m *MemoryPrimaryFunnelSegmentStore) List() []*PrimaryFunnelSegment {
	out := []*PrimaryFunnelSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryFunnelSegmentStore() PrimaryFunnelSegmentStore {
	return &MemoryPrimaryFunnelSegmentStore{Items: map[string]*PrimaryFunnelSegment{}, Order: []string{}}
}

// CachedPrimaryFunnelSegmentStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryFunnelSegmentStore struct {
	Inner  PrimaryFunnelSegmentStore
	Cache  *cache.TTLCache[*PrimaryFunnelSegment]
	Hits   int
	Misses int
}

var _ PrimaryFunnelSegmentStore = (*CachedPrimaryFunnelSegmentStore)(nil)

func (c *CachedPrimaryFunnelSegmentStore) Find(code string) (*PrimaryFunnelSegment, bool) {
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

func (c *CachedPrimaryFunnelSegmentStore) Save(item *PrimaryFunnelSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryFunnelSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryFunnelSegmentStore) List() []*PrimaryFunnelSegment {
	return c.Inner.List()
}

func NewCachedPrimaryFunnelSegmentStore(inner PrimaryFunnelSegmentStore, ttl int, clockValue clock.Clock) PrimaryFunnelSegmentStore {
	return &CachedPrimaryFunnelSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryFunnelSegment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryFunnelSegmentQuery selects primary funnel segments. Empty fields match all.
type PrimaryFunnelSegmentQuery struct {
	Region   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PrimaryFunnelSegmentQuery) Matches(item *PrimaryFunnelSegment) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Ratio < p.MinRatio {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryFunnelSegmentQuery) Apply(items []*PrimaryFunnelSegment) []*PrimaryFunnelSegment {
	matched := collections.Filter(items, func(candidate *PrimaryFunnelSegment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryFunnelSegments(store PrimaryFunnelSegmentStore, query *PrimaryFunnelSegmentQuery) []*PrimaryFunnelSegment {
	return query.Apply(store.List())
}

// PrimaryFunnelSegmentView how screens and exports show a primary funnel segment.
type PrimaryFunnelSegmentView struct {
	CodeText      string
	LabelText     string
	PinnedText    string
	Revision      string
	ExpiresAtText string
	RegionText    string
	CategoryText  string
	GraceDaysText string
	Ratio         string
	StatusLabel   string
}

func ToPrimaryFunnelSegmentView(item *PrimaryFunnelSegment) *PrimaryFunnelSegmentView {
	return &PrimaryFunnelSegmentView{
		CodeText:      item.Code,
		LabelText:     text.Truncate(item.Label, 120),
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		Revision:      strconv.Itoa(item.Revision),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		RegionText:    item.Region,
		CategoryText:  item.Category,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryFunnelSegmentViews(items []*PrimaryFunnelSegment) []*PrimaryFunnelSegmentView {
	views := []*PrimaryFunnelSegmentView{}
	for _, item := range items {
		views = append(views, ToPrimaryFunnelSegmentView(item))
	}
	return views
}

func SumPrimaryFunnelSegmentView(view *PrimaryFunnelSegmentView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedRevision) + float64(parsedExpiresAt) + float64(parsedGraceDays), nil
}

// PrimaryFunnelSegmentCoordinator moves primary funnel segments through their life cycle and keeps a journal
// of what it did.
type PrimaryFunnelSegmentCoordinator struct {
	Store     PrimaryFunnelSegmentStore
	Validator *PrimaryFunnelSegmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PrimaryFunnelSegmentCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryFunnelSegmentCoordinator) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary funnel segment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryFunnelSegmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PrimaryFunnelSegmentCoordinator) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary funnel segment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryFunnelSegmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PrimaryFunnelSegmentCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPrimaryFunnelSegmentCoordinator(store PrimaryFunnelSegmentStore, clockValue clock.Clock) *PrimaryFunnelSegmentCoordinator {
	return &PrimaryFunnelSegmentCoordinator{
		Store:     store,
		Validator: DefaultPrimaryFunnelSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PrimaryFunnelSegmentBudgetFit counts how many amounts fit in a budget of 66758.0, in order.
func PrimaryFunnelSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66758.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryFunnelSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func PrimaryFunnelSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergePrimaryFunnelSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
