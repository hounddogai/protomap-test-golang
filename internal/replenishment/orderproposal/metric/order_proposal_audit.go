package metric

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalAuditStatus where a order proposal audit is in its life cycle.
type OrderProposalAuditStatus string

const (
	OrderProposalAuditStatusNew     OrderProposalAuditStatus = "new"
	OrderProposalAuditStatusQueued  OrderProposalAuditStatus = "queued"
	OrderProposalAuditStatusRunning OrderProposalAuditStatus = "running"
	OrderProposalAuditStatusDone    OrderProposalAuditStatus = "done"
	OrderProposalAuditStatusFailed  OrderProposalAuditStatus = "failed"
)

// OrderProposalAudit is one order proposal audit, with what the planners need to act on it.
type OrderProposalAudit struct {
	Code       string
	Label      string
	Checksum   string
	Channel    string
	WindowDays int
	Status     OrderProposalAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalAudit) IsTerminal() bool {
	switch o.Status {
	case OrderProposalAuditStatusFailed:
		return true
	}
	return false
}

func (o *OrderProposalAudit) CanMoveTo(next OrderProposalAuditStatus) bool {
	switch o.Status {
	case OrderProposalAuditStatusNew:
		return next == OrderProposalAuditStatusRunning || next == OrderProposalAuditStatusDone
	case OrderProposalAuditStatusQueued:
		switch next {
		case OrderProposalAuditStatusRunning, OrderProposalAuditStatusFailed:
			return true
		}
		return false
	case OrderProposalAuditStatusRunning:
		switch next {
		case OrderProposalAuditStatusDone, OrderProposalAuditStatusFailed:
			return true
		}
		return false
	case OrderProposalAuditStatusDone:
		switch next {
		case OrderProposalAuditStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalAudit) MoveTo(next OrderProposalAuditStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal audit %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalAudit) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "order proposal audit", o.Code)
}

func (o *OrderProposalAudit) MeasuredValue() float64 {
	return float64(o.WindowDays)
}

func (o *OrderProposalAudit) Copy() *OrderProposalAudit {
	return &OrderProposalAudit{
		Code:       o.Code,
		Label:      o.Label,
		Checksum:   o.Checksum,
		Channel:    o.Channel,
		WindowDays: o.WindowDays,
		Status:     o.Status,
	}
}

func (o *OrderProposalAudit) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOrderProposalAudit starts a order proposal audit in status new.
func NewOrderProposalAudit(code string, label string) *OrderProposalAudit {
	return &OrderProposalAudit{
		Code:       code,
		Label:      label,
		Checksum:   "",
		Channel:    "",
		WindowDays: 0,
		Status:     OrderProposalAuditStatusNew,
	}
}

// OrderProposalAuditRule is a rule a order proposal audit must pass. Check returns its problems, or none.
type OrderProposalAuditRule interface {
	Check(item *OrderProposalAudit) []string
}

type OrderProposalAuditRequiredChecksumRule struct {
	Message string
}

var _ OrderProposalAuditRule = (*OrderProposalAuditRequiredChecksumRule)(nil)

func (o *OrderProposalAuditRequiredChecksumRule) Check(item *OrderProposalAudit) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalAuditWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ OrderProposalAuditRule = (*OrderProposalAuditWindowDaysRangeRule)(nil)

func (o *OrderProposalAuditWindowDaysRangeRule) Check(item *OrderProposalAudit) []string {
	value := item.WindowDays
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalAuditAllowedLabelRule struct {
	Allowed []string
}

var _ OrderProposalAuditRule = (*OrderProposalAuditAllowedLabelRule)(nil)

func (o *OrderProposalAuditAllowedLabelRule) Check(item *OrderProposalAudit) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is stale", item.Label)}
	}
	return []string{}
}

type OrderProposalAuditChecksumLengthRule struct {
	MaxLength int
}

var _ OrderProposalAuditRule = (*OrderProposalAuditChecksumLengthRule)(nil)

func (o *OrderProposalAuditChecksumLengthRule) Check(item *OrderProposalAudit) []string {
	size := len(item.Checksum)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalAuditRequiredCodeRule struct {
	Message string
}

var _ OrderProposalAuditRule = (*OrderProposalAuditRequiredCodeRule)(nil)

func (o *OrderProposalAuditRequiredCodeRule) Check(item *OrderProposalAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalAuditRequiredChannelRule struct {
	Message string
}

var _ OrderProposalAuditRule = (*OrderProposalAuditRequiredChannelRule)(nil)

func (o *OrderProposalAuditRequiredChannelRule) Check(item *OrderProposalAudit) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalAuditValidator runs every rule of a order proposal audit.
type OrderProposalAuditValidator struct {
	Rules []OrderProposalAuditRule
}

func (o *OrderProposalAuditValidator) Validate(item *OrderProposalAudit) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalAuditValidator) RequireValid(item *OrderProposalAudit) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalAuditValidator) ValidateAll(items []*OrderProposalAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalAuditValidator() *OrderProposalAuditValidator {
	return &OrderProposalAuditValidator{
		Rules: []OrderProposalAuditRule{
			&OrderProposalAuditRequiredChecksumRule{Message: "order proposal audit needs an entry"},
			&OrderProposalAuditWindowDaysRangeRule{Min: 32, Max: 86400},
			&OrderProposalAuditAllowedLabelRule{Allowed: []string{"regional", "primary"}},
			&OrderProposalAuditChecksumLengthRule{MaxLength: 80},
			&OrderProposalAuditRequiredCodeRule{Message: "order proposal audit needs a value"},
			&OrderProposalAuditRequiredChannelRule{Message: "order proposal audit needs an entry"},
		},
	}
}

// OrderProposalAuditStore keeps order proposal audits by code.
type OrderProposalAuditStore interface {
	Find(code string) (*OrderProposalAudit, bool)
	Save(item *OrderProposalAudit)
	Remove(code string) bool
	List() []*OrderProposalAudit
}

// MemoryOrderProposalAuditStore keeps records in memory, in the order they were first saved.
type MemoryOrderProposalAuditStore struct {
	Items map[string]*OrderProposalAudit
	Order []string
}

var _ OrderProposalAuditStore = (*MemoryOrderProposalAuditStore)(nil)

func (m *MemoryOrderProposalAuditStore) Find(code string) (*OrderProposalAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOrderProposalAuditStore) Save(item *OrderProposalAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOrderProposalAuditStore) Remove(code string) bool {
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

func (m *MemoryOrderProposalAuditStore) List() []*OrderProposalAudit {
	out := []*OrderProposalAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOrderProposalAuditStore() OrderProposalAuditStore {
	return &MemoryOrderProposalAuditStore{Items: map[string]*OrderProposalAudit{}, Order: []string{}}
}

// CachedOrderProposalAuditStore serves reads from a short-lived cache in front of another store.
type CachedOrderProposalAuditStore struct {
	Inner  OrderProposalAuditStore
	Cache  *cache.TTLCache[*OrderProposalAudit]
	Hits   int
	Misses int
}

var _ OrderProposalAuditStore = (*CachedOrderProposalAuditStore)(nil)

func (c *CachedOrderProposalAuditStore) Find(code string) (*OrderProposalAudit, bool) {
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

func (c *CachedOrderProposalAuditStore) Save(item *OrderProposalAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOrderProposalAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOrderProposalAuditStore) List() []*OrderProposalAudit {
	return c.Inner.List()
}

func NewCachedOrderProposalAuditStore(inner OrderProposalAuditStore, ttl int, clockValue clock.Clock) OrderProposalAuditStore {
	return &CachedOrderProposalAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OrderProposalAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OrderProposalAuditQuery selects order proposal audits. Empty fields match all.
type OrderProposalAuditQuery struct {
	Channel       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (o *OrderProposalAuditQuery) Matches(item *OrderProposalAudit) bool {
	if o.Channel != "" && text.Normalize(item.Channel) != text.Normalize(o.Channel) {
		return false
	}
	if item.WindowDays < o.MinWindowDays {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OrderProposalAuditQuery) Apply(items []*OrderProposalAudit) []*OrderProposalAudit {
	matched := collections.Filter(items, func(candidate *OrderProposalAudit) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOrderProposalAudits(store OrderProposalAuditStore, query *OrderProposalAuditQuery) []*OrderProposalAudit {
	return query.Apply(store.List())
}

// OrderProposalAuditView how screens and exports show a order proposal audit.
type OrderProposalAuditView struct {
	CodeText     string
	Label        string
	ChecksumText string
	Channel      string
	WindowDays   string
	StatusLabel  string
}

func ToOrderProposalAuditView(item *OrderProposalAudit) *OrderProposalAuditView {
	return &OrderProposalAuditView{
		CodeText:     text.Truncate(item.Code, 80),
		Label:        item.Label,
		ChecksumText: text.Truncate(item.Checksum, 40),
		Channel:      text.Truncate(item.Channel, 120),
		WindowDays:   strconv.Itoa(item.WindowDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOrderProposalAuditViews(items []*OrderProposalAudit) []*OrderProposalAuditView {
	views := []*OrderProposalAuditView{}
	for _, item := range items {
		views = append(views, ToOrderProposalAuditView(item))
	}
	return views
}

func SumOrderProposalAuditView(view *OrderProposalAuditView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

func MergeOrderProposalAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyOrderProposalAudit names the band a order proposal audit score falls in.
func ClassifyOrderProposalAudit(score float64) string {
	if score < 29.3 {
		return "medium"
	}
	if score < 48.0 {
		return "high"
	}
	return "watch"
}
