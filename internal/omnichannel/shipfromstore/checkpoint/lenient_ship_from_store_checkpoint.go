// Package checkpoint holds the lenient ship from store checkpoint records of omnichannel's ship from store
// work, and the rules, stores, and calculations around them.
package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientShipFromStoreCheckpointStatus where a lenient ship from store checkpoint is in its life cycle.
type LenientShipFromStoreCheckpointStatus string

const (
	LenientShipFromStoreCheckpointStatusCreated   LenientShipFromStoreCheckpointStatus = "created"
	LenientShipFromStoreCheckpointStatusValidated LenientShipFromStoreCheckpointStatus = "validated"
	LenientShipFromStoreCheckpointStatusPublished LenientShipFromStoreCheckpointStatus = "published"
	LenientShipFromStoreCheckpointStatusRetired   LenientShipFromStoreCheckpointStatus = "retired"
)

// LenientShipFromStoreCheckpoint is a lenient ship from store checkpoint as the ship from store team keeps
// it.
type LenientShipFromStoreCheckpoint struct {
	Code       string
	Label      string
	Channel    string
	Active     bool
	Summary    string
	FloorValue float64
	Pinned     bool
	ListPrice  float64
	TaxCode    string
	Status     LenientShipFromStoreCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientShipFromStoreCheckpoint) IsTerminal() bool {
	switch l.Status {
	case LenientShipFromStoreCheckpointStatusRetired:
		return true
	}
	return false
}

func (l *LenientShipFromStoreCheckpoint) CanMoveTo(next LenientShipFromStoreCheckpointStatus) bool {
	switch l.Status {
	case LenientShipFromStoreCheckpointStatusCreated:
		return next == LenientShipFromStoreCheckpointStatusRetired
	case LenientShipFromStoreCheckpointStatusValidated:
		switch next {
		case LenientShipFromStoreCheckpointStatusRetired:
			return true
		}
		return false
	case LenientShipFromStoreCheckpointStatusPublished:
		switch next {
		case LenientShipFromStoreCheckpointStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LenientShipFromStoreCheckpoint) MoveTo(next LenientShipFromStoreCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient ship from store checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientShipFromStoreCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LenientShipFromStoreCheckpoint) AdjustedLoad() float64 {
	return math.Round((l.FloorValue-l.ListPrice)*100) / 100
}

func (l *LenientShipFromStoreCheckpoint) Copy() *LenientShipFromStoreCheckpoint {
	return &LenientShipFromStoreCheckpoint{
		Code:       l.Code,
		Label:      l.Label,
		Channel:    l.Channel,
		Active:     l.Active,
		Summary:    l.Summary,
		FloorValue: l.FloorValue,
		Pinned:     l.Pinned,
		ListPrice:  l.ListPrice,
		TaxCode:    l.TaxCode,
		Status:     l.Status,
	}
}

func (l *LenientShipFromStoreCheckpoint) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLenientShipFromStoreCheckpoint starts a lenient ship from store checkpoint in status created.
func NewLenientShipFromStoreCheckpoint(code string, label string) *LenientShipFromStoreCheckpoint {
	return &LenientShipFromStoreCheckpoint{
		Code:       code,
		Label:      label,
		Channel:    "",
		Active:     false,
		Summary:    "",
		FloorValue: 0.0,
		Pinned:     false,
		ListPrice:  0.0,
		TaxCode:    "",
		Status:     LenientShipFromStoreCheckpointStatusCreated,
	}
}

// LenientShipFromStoreCheckpointRule is a rule a lenient ship from store checkpoint must pass. Check returns
// its problems, or none.
type LenientShipFromStoreCheckpointRule interface {
	Check(item *LenientShipFromStoreCheckpoint) []string
}

type LenientShipFromStoreCheckpointRequiredChannelRule struct {
	Message string
}

var _ LenientShipFromStoreCheckpointRule = (*LenientShipFromStoreCheckpointRequiredChannelRule)(nil)

func (l *LenientShipFromStoreCheckpointRequiredChannelRule) Check(item *LenientShipFromStoreCheckpoint) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientShipFromStoreCheckpointCodePrefixRule struct {
	Prefix string
}

var _ LenientShipFromStoreCheckpointRule = (*LenientShipFromStoreCheckpointCodePrefixRule)(nil)

func (l *LenientShipFromStoreCheckpointCodePrefixRule) Check(item *LenientShipFromStoreCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LenientShipFromStoreCheckpointLabelLengthRule struct {
	MaxLength int
}

var _ LenientShipFromStoreCheckpointRule = (*LenientShipFromStoreCheckpointLabelLengthRule)(nil)

func (l *LenientShipFromStoreCheckpointLabelLengthRule) Check(item *LenientShipFromStoreCheckpoint) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShipFromStoreCheckpointRequiredSummaryRule struct {
	Message string
}

var _ LenientShipFromStoreCheckpointRule = (*LenientShipFromStoreCheckpointRequiredSummaryRule)(nil)

func (l *LenientShipFromStoreCheckpointRequiredSummaryRule) Check(item *LenientShipFromStoreCheckpoint) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientShipFromStoreCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ LenientShipFromStoreCheckpointRule = (*LenientShipFromStoreCheckpointCodeLengthRule)(nil)

func (l *LenientShipFromStoreCheckpointCodeLengthRule) Check(item *LenientShipFromStoreCheckpoint) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShipFromStoreCheckpointFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ LenientShipFromStoreCheckpointRule = (*LenientShipFromStoreCheckpointFloorValueRangeRule)(nil)

func (l *LenientShipFromStoreCheckpointFloorValueRangeRule) Check(item *LenientShipFromStoreCheckpoint) []string {
	value := item.FloorValue
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientShipFromStoreCheckpointValidator runs every rule of a lenient ship from store checkpoint.
type LenientShipFromStoreCheckpointValidator struct {
	Rules []LenientShipFromStoreCheckpointRule
}

func (l *LenientShipFromStoreCheckpointValidator) Validate(item *LenientShipFromStoreCheckpoint) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientShipFromStoreCheckpointValidator) RequireValid(item *LenientShipFromStoreCheckpoint) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientShipFromStoreCheckpointValidator) ValidateAll(items []*LenientShipFromStoreCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientShipFromStoreCheckpointValidator() *LenientShipFromStoreCheckpointValidator {
	return &LenientShipFromStoreCheckpointValidator{
		Rules: []LenientShipFromStoreCheckpointRule{
			&LenientShipFromStoreCheckpointRequiredChannelRule{
				Message: "lenient ship from store checkpoint needs an entry",
			},
			&LenientShipFromStoreCheckpointCodePrefixRule{Prefix: "REF"},
			&LenientShipFromStoreCheckpointLabelLengthRule{MaxLength: 86400},
			&LenientShipFromStoreCheckpointRequiredSummaryRule{
				Message: "lenient ship from store checkpoint needs an entry",
			},
			&LenientShipFromStoreCheckpointCodeLengthRule{MaxLength: 32},
			&LenientShipFromStoreCheckpointFloorValueRangeRule{Min: 6.3, Max: 2608.4},
		},
	}
}

// LenientShipFromStoreCheckpointStore keeps lenient ship from store checkpoints by code.
type LenientShipFromStoreCheckpointStore interface {
	Find(code string) (*LenientShipFromStoreCheckpoint, bool)
	Save(item *LenientShipFromStoreCheckpoint)
	Remove(code string) bool
	List() []*LenientShipFromStoreCheckpoint
}

// MemoryLenientShipFromStoreCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryLenientShipFromStoreCheckpointStore struct {
	Items map[string]*LenientShipFromStoreCheckpoint
	Order []string
}

var _ LenientShipFromStoreCheckpointStore = (*MemoryLenientShipFromStoreCheckpointStore)(nil)

func (m *MemoryLenientShipFromStoreCheckpointStore) Find(code string) (*LenientShipFromStoreCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientShipFromStoreCheckpointStore) Save(item *LenientShipFromStoreCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientShipFromStoreCheckpointStore) Remove(code string) bool {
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

func (m *MemoryLenientShipFromStoreCheckpointStore) List() []*LenientShipFromStoreCheckpoint {
	out := []*LenientShipFromStoreCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientShipFromStoreCheckpointStore() LenientShipFromStoreCheckpointStore {
	return &MemoryLenientShipFromStoreCheckpointStore{
		Items: map[string]*LenientShipFromStoreCheckpoint{},
		Order: []string{},
	}
}

// CachedLenientShipFromStoreCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedLenientShipFromStoreCheckpointStore struct {
	Inner  LenientShipFromStoreCheckpointStore
	Cache  *cache.TTLCache[*LenientShipFromStoreCheckpoint]
	Hits   int
	Misses int
}

var _ LenientShipFromStoreCheckpointStore = (*CachedLenientShipFromStoreCheckpointStore)(nil)

func (c *CachedLenientShipFromStoreCheckpointStore) Find(code string) (*LenientShipFromStoreCheckpoint, bool) {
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

func (c *CachedLenientShipFromStoreCheckpointStore) Save(item *LenientShipFromStoreCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientShipFromStoreCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientShipFromStoreCheckpointStore) List() []*LenientShipFromStoreCheckpoint {
	return c.Inner.List()
}

func NewCachedLenientShipFromStoreCheckpointStore(inner LenientShipFromStoreCheckpointStore, ttl int, clockValue clock.Clock) LenientShipFromStoreCheckpointStore {
	return &CachedLenientShipFromStoreCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientShipFromStoreCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientShipFromStoreCheckpointQuery selects lenient ship from store checkpoints. Empty fields match all.
type LenientShipFromStoreCheckpointQuery struct {
	Channel      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *LenientShipFromStoreCheckpointQuery) Matches(item *LenientShipFromStoreCheckpoint) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientShipFromStoreCheckpointQuery) Apply(items []*LenientShipFromStoreCheckpoint) []*LenientShipFromStoreCheckpoint {
	matched := collections.Filter(items, func(candidate *LenientShipFromStoreCheckpoint) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientShipFromStoreCheckpoints(store LenientShipFromStoreCheckpointStore, query *LenientShipFromStoreCheckpointQuery) []*LenientShipFromStoreCheckpoint {
	return query.Apply(store.List())
}

// LenientShipFromStoreCheckpointView how screens and exports show a lenient ship from store checkpoint.
type LenientShipFromStoreCheckpointView struct {
	Code        string
	LabelText   string
	Channel     string
	Active      string
	Summary     string
	FloorValue  string
	Pinned      string
	ListPrice   string
	TaxCode     string
	StatusLabel string
}

func ToLenientShipFromStoreCheckpointView(item *LenientShipFromStoreCheckpoint) *LenientShipFromStoreCheckpointView {
	return &LenientShipFromStoreCheckpointView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 64),
		Channel:     item.Channel,
		Active:      fmt.Sprintf("%v", item.Active),
		Summary:     text.Truncate(item.Summary, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		TaxCode:     item.TaxCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientShipFromStoreCheckpointViews(items []*LenientShipFromStoreCheckpoint) []*LenientShipFromStoreCheckpointView {
	views := []*LenientShipFromStoreCheckpointView{}
	for _, item := range items {
		views = append(views, ToLenientShipFromStoreCheckpointView(item))
	}
	return views
}

func SumLenientShipFromStoreCheckpointView(view *LenientShipFromStoreCheckpointView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedFloorValue + parsedListPrice, nil
}

// LenientShipFromStoreCheckpointWorkflow moves lenient ship from store checkpoints through their life cycle
// and keeps a journal of what it did.
type LenientShipFromStoreCheckpointWorkflow struct {
	Store     LenientShipFromStoreCheckpointStore
	Validator *LenientShipFromStoreCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientShipFromStoreCheckpointWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientShipFromStoreCheckpointWorkflow) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient ship from store checkpoint %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientShipFromStoreCheckpointStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LenientShipFromStoreCheckpointWorkflow) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient ship from store checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientShipFromStoreCheckpointStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LenientShipFromStoreCheckpointWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientShipFromStoreCheckpointWorkflow(store LenientShipFromStoreCheckpointStore, clockValue clock.Clock) *LenientShipFromStoreCheckpointWorkflow {
	return &LenientShipFromStoreCheckpointWorkflow{
		Store:     store,
		Validator: DefaultLenientShipFromStoreCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func LenientShipFromStoreCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeLenientShipFromStoreCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeLenientShipFromStoreCheckpoint() int {
	policy := retry.DefaultPolicy("lenient-ship-from-store-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LenientShipFromStoreCheckpointBudgetFit counts how many amounts fit in a budget of 20662.0, in order.
func LenientShipFromStoreCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20662.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
