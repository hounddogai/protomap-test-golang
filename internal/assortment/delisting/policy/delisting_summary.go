package policy

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingSummaryStatus where a delisting summary is in its life cycle.
type DelistingSummaryStatus string

const (
	DelistingSummaryStatusProposed  DelistingSummaryStatus = "proposed"
	DelistingSummaryStatusApproved  DelistingSummaryStatus = "approved"
	DelistingSummaryStatusRejected  DelistingSummaryStatus = "rejected"
	DelistingSummaryStatusWithdrawn DelistingSummaryStatus = "withdrawn"
)

// DelistingSummary is a delisting summary as the delisting team keeps it.
type DelistingSummary struct {
	Code         string
	Title        string
	Label        string
	VendorID     string
	ReorderPoint int
	Channel      string
	Cost         float64
	Sequence     int
	Status       DelistingSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingSummary) IsTerminal() bool {
	switch d.Status {
	case DelistingSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (d *DelistingSummary) CanMoveTo(next DelistingSummaryStatus) bool {
	switch d.Status {
	case DelistingSummaryStatusProposed:
		switch next {
		case DelistingSummaryStatusApproved, DelistingSummaryStatusRejected:
			return true
		}
		return false
	case DelistingSummaryStatusApproved:
		switch next {
		case DelistingSummaryStatusRejected, DelistingSummaryStatusWithdrawn:
			return true
		}
		return false
	case DelistingSummaryStatusRejected:
		switch next {
		case DelistingSummaryStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingSummary) MoveTo(next DelistingSummaryStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting summary %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting summary", d.Code)
}

func (d *DelistingSummary) EffectiveLoad() float64 {
	return math.Round((float64(d.ReorderPoint)+float64(d.Sequence))*100) / 100
}

func (d *DelistingSummary) Copy() *DelistingSummary {
	return &DelistingSummary{
		Code:         d.Code,
		Title:        d.Title,
		Label:        d.Label,
		VendorID:     d.VendorID,
		ReorderPoint: d.ReorderPoint,
		Channel:      d.Channel,
		Cost:         d.Cost,
		Sequence:     d.Sequence,
		Status:       d.Status,
	}
}

func (d *DelistingSummary) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDelistingSummary starts a delisting summary in status proposed.
func NewDelistingSummary(code string, title string) *DelistingSummary {
	return &DelistingSummary{
		Code:         code,
		Title:        title,
		Label:        "",
		VendorID:     "",
		ReorderPoint: 0,
		Channel:      "",
		Cost:         0.0,
		Sequence:     0,
		Status:       DelistingSummaryStatusProposed,
	}
}

// DelistingSummaryRule is a rule a delisting summary must pass. Check returns its problems, or none.
type DelistingSummaryRule interface {
	Check(item *DelistingSummary) []string
}

type DelistingSummaryRequiredCodeRule struct {
	Message string
}

var _ DelistingSummaryRule = (*DelistingSummaryRequiredCodeRule)(nil)

func (d *DelistingSummaryRequiredCodeRule) Check(item *DelistingSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingSummaryAllowedTitleRule struct {
	Allowed []string
}

var _ DelistingSummaryRule = (*DelistingSummaryAllowedTitleRule)(nil)

func (d *DelistingSummaryAllowedTitleRule) Check(item *DelistingSummary) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type DelistingSummaryRequiredLabelRule struct {
	Message string
}

var _ DelistingSummaryRule = (*DelistingSummaryRequiredLabelRule)(nil)

func (d *DelistingSummaryRequiredLabelRule) Check(item *DelistingSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingSummaryRequiredVendorIDRule struct {
	Message string
}

var _ DelistingSummaryRule = (*DelistingSummaryRequiredVendorIDRule)(nil)

func (d *DelistingSummaryRequiredVendorIDRule) Check(item *DelistingSummary) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingSummaryCodePrefixRule struct {
	Prefix string
}

var _ DelistingSummaryRule = (*DelistingSummaryCodePrefixRule)(nil)

func (d *DelistingSummaryCodePrefixRule) Check(item *DelistingSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DelistingSummaryLabelLengthRule struct {
	MaxLength int
}

var _ DelistingSummaryRule = (*DelistingSummaryLabelLengthRule)(nil)

func (d *DelistingSummaryLabelLengthRule) Check(item *DelistingSummary) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingSummaryValidator runs every rule of a delisting summary.
type DelistingSummaryValidator struct {
	Rules []DelistingSummaryRule
}

func (d *DelistingSummaryValidator) Validate(item *DelistingSummary) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingSummaryValidator) RequireValid(item *DelistingSummary) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingSummaryValidator) ValidateAll(items []*DelistingSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingSummaryValidator() *DelistingSummaryValidator {
	return &DelistingSummaryValidator{
		Rules: []DelistingSummaryRule{
			&DelistingSummaryRequiredCodeRule{Message: "delisting summary needs an entry"},
			&DelistingSummaryAllowedTitleRule{Allowed: []string{}},
			&DelistingSummaryRequiredLabelRule{Message: "delisting summary needs an entry"},
			&DelistingSummaryRequiredVendorIDRule{Message: "delisting summary needs this field"},
			&DelistingSummaryCodePrefixRule{Prefix: "ACM"},
			&DelistingSummaryLabelLengthRule{MaxLength: 80},
		},
	}
}

// DelistingSummaryStore keeps delisting summaries by code.
type DelistingSummaryStore interface {
	Find(code string) (*DelistingSummary, bool)
	Save(item *DelistingSummary)
	Remove(code string) bool
	List() []*DelistingSummary
}

// MemoryDelistingSummaryStore keeps records in memory, in the order they were first saved.
type MemoryDelistingSummaryStore struct {
	Items map[string]*DelistingSummary
	Order []string
}

var _ DelistingSummaryStore = (*MemoryDelistingSummaryStore)(nil)

func (m *MemoryDelistingSummaryStore) Find(code string) (*DelistingSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingSummaryStore) Save(item *DelistingSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingSummaryStore) Remove(code string) bool {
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

func (m *MemoryDelistingSummaryStore) List() []*DelistingSummary {
	out := []*DelistingSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingSummaryStore() DelistingSummaryStore {
	return &MemoryDelistingSummaryStore{Items: map[string]*DelistingSummary{}, Order: []string{}}
}

// CachedDelistingSummaryStore serves reads from a short-lived cache in front of another store.
type CachedDelistingSummaryStore struct {
	Inner  DelistingSummaryStore
	Cache  *cache.TTLCache[*DelistingSummary]
	Hits   int
	Misses int
}

var _ DelistingSummaryStore = (*CachedDelistingSummaryStore)(nil)

func (c *CachedDelistingSummaryStore) Find(code string) (*DelistingSummary, bool) {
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

func (c *CachedDelistingSummaryStore) Save(item *DelistingSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingSummaryStore) List() []*DelistingSummary {
	return c.Inner.List()
}

func NewCachedDelistingSummaryStore(inner DelistingSummaryStore, ttl int, clockValue clock.Clock) DelistingSummaryStore {
	return &CachedDelistingSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingSummaryQuery selects delisting summaries. Empty fields match all.
type DelistingSummaryQuery struct {
	Channel         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (d *DelistingSummaryQuery) Matches(item *DelistingSummary) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.ReorderPoint < d.MinReorderPoint {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingSummaryQuery) Apply(items []*DelistingSummary) []*DelistingSummary {
	matched := collections.Filter(items, func(candidate *DelistingSummary) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingSummaries(store DelistingSummaryStore, query *DelistingSummaryQuery) []*DelistingSummary {
	return query.Apply(store.List())
}

// DelistingSummaryView how screens and exports show a delisting summary.
type DelistingSummaryView struct {
	Code         string
	Title        string
	LabelText    string
	VendorID     string
	ReorderPoint string
	Channel      string
	CostText     string
	SequenceText string
	StatusLabel  string
}

func ToDelistingSummaryView(item *DelistingSummary) *DelistingSummaryView {
	return &DelistingSummaryView{
		Code:         item.Code,
		Title:        item.Title,
		LabelText:    item.Label,
		VendorID:     text.Truncate(item.VendorID, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Channel:      item.Channel,
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		SequenceText: strconv.Itoa(item.Sequence),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingSummaryViews(items []*DelistingSummary) []*DelistingSummaryView {
	views := []*DelistingSummaryView{}
	for _, item := range items {
		views = append(views, ToDelistingSummaryView(item))
	}
	return views
}

func SumDelistingSummaryView(view *DelistingSummaryView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedReorderPoint) + parsedCost + float64(parsedSequence), nil
}

// DelistingSummaryDesk moves delisting summaries through their life cycle and keeps a journal of what it did.
type DelistingSummaryDesk struct {
	Store     DelistingSummaryStore
	Validator *DelistingSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DelistingSummaryDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingSummaryDesk) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting summary %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingSummaryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DelistingSummaryDesk) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting summary %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingSummaryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DelistingSummaryDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDelistingSummaryDesk(store DelistingSummaryStore, clockValue clock.Clock) *DelistingSummaryDesk {
	return &DelistingSummaryDesk{
		Store:     store,
		Validator: DefaultDelistingSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyDelistingSummary names the band a delisting summary score falls in.
func ClassifyDelistingSummary(score float64) string {
	if score < 6.2 {
		return "low"
	}
	if score < 41.9 {
		return "ok"
	}
	return "elevated"
}

// NormalizeDelistingSummaryCode puts a delisting summary code in its canonical DS- form.
func NormalizeDelistingSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DS-") {
		return clean
	}
	return fmt.Sprintf("DS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDelistingSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
