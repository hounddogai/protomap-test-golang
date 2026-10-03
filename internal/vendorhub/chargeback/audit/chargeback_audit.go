// Package audit holds the chargeback audit records of vendorhub's chargeback work, and the rules, stores, and
// calculations around them.
package audit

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

// ChargebackAuditStatus where a chargeback audit is in its life cycle.
type ChargebackAuditStatus string

const (
	ChargebackAuditStatusCreated   ChargebackAuditStatus = "created"
	ChargebackAuditStatusValidated ChargebackAuditStatus = "validated"
	ChargebackAuditStatusPublished ChargebackAuditStatus = "published"
	ChargebackAuditStatusRetired   ChargebackAuditStatus = "retired"
)

// ChargebackAudit is a chargeback audit. Its code is unique within a tenant.
type ChargebackAudit struct {
	Code         string
	Label        string
	Maximum      float64
	ContactEmail string
	Source       string
	GraceDays    int
	FloorValue   float64
	EndsAt       int
	Name         string
	Channel      string
	Status       ChargebackAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackAudit) IsTerminal() bool {
	switch c.Status {
	case ChargebackAuditStatusRetired:
		return true
	}
	return false
}

func (c *ChargebackAudit) CanMoveTo(next ChargebackAuditStatus) bool {
	switch c.Status {
	case ChargebackAuditStatusCreated:
		switch next {
		case ChargebackAuditStatusRetired:
			return true
		}
		return false
	case ChargebackAuditStatusValidated:
		return next == ChargebackAuditStatusPublished || next == ChargebackAuditStatusRetired
	case ChargebackAuditStatusPublished:
		switch next {
		case ChargebackAuditStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackAudit) MoveTo(next ChargebackAuditStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback audit %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackAudit) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ChargebackAudit) NetExposure() float64 {
	return math.Round((c.Maximum+c.FloorValue)*100) / 100
}

func (c *ChargebackAudit) Copy() *ChargebackAudit {
	return &ChargebackAudit{
		Code:         c.Code,
		Label:        c.Label,
		Maximum:      c.Maximum,
		ContactEmail: c.ContactEmail,
		Source:       c.Source,
		GraceDays:    c.GraceDays,
		FloorValue:   c.FloorValue,
		EndsAt:       c.EndsAt,
		Name:         c.Name,
		Channel:      c.Channel,
		Status:       c.Status,
	}
}

func (c *ChargebackAudit) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewChargebackAudit starts a chargeback audit in status created.
func NewChargebackAudit(code string, label string) *ChargebackAudit {
	return &ChargebackAudit{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		ContactEmail: "",
		Source:       "",
		GraceDays:    0,
		FloorValue:   0.0,
		EndsAt:       0,
		Name:         "",
		Channel:      "",
		Status:       ChargebackAuditStatusCreated,
	}
}

// ChargebackAuditStore keeps chargeback audits by code.
type ChargebackAuditStore interface {
	Find(code string) (*ChargebackAudit, bool)
	Save(item *ChargebackAudit)
	Remove(code string) bool
	List() []*ChargebackAudit
}

// MemoryChargebackAuditStore keeps records in memory, in the order they were first saved.
type MemoryChargebackAuditStore struct {
	Items map[string]*ChargebackAudit
	Order []string
}

var _ ChargebackAuditStore = (*MemoryChargebackAuditStore)(nil)

func (m *MemoryChargebackAuditStore) Find(code string) (*ChargebackAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackAuditStore) Save(item *ChargebackAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackAuditStore) Remove(code string) bool {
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

func (m *MemoryChargebackAuditStore) List() []*ChargebackAudit {
	out := []*ChargebackAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackAuditStore() ChargebackAuditStore {
	return &MemoryChargebackAuditStore{Items: map[string]*ChargebackAudit{}, Order: []string{}}
}

// CachedChargebackAuditStore serves reads from a short-lived cache in front of another store.
type CachedChargebackAuditStore struct {
	Inner  ChargebackAuditStore
	Cache  *cache.TTLCache[*ChargebackAudit]
	Hits   int
	Misses int
}

var _ ChargebackAuditStore = (*CachedChargebackAuditStore)(nil)

func (c *CachedChargebackAuditStore) Find(code string) (*ChargebackAudit, bool) {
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

func (c *CachedChargebackAuditStore) Save(item *ChargebackAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackAuditStore) List() []*ChargebackAudit {
	return c.Inner.List()
}

func NewCachedChargebackAuditStore(inner ChargebackAuditStore, ttl int, clockValue clock.Clock) ChargebackAuditStore {
	return &CachedChargebackAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackAuditQuery selects chargeback audits. Empty fields match all.
type ChargebackAuditQuery struct {
	Source       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *ChargebackAuditQuery) Matches(item *ChargebackAudit) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackAuditQuery) Apply(items []*ChargebackAudit) []*ChargebackAudit {
	matched := collections.Filter(items, func(candidate *ChargebackAudit) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackAudits(store ChargebackAuditStore, query *ChargebackAuditQuery) []*ChargebackAudit {
	return query.Apply(store.List())
}

// ChargebackAuditStep is one step of the chargeback audit calculation.
type ChargebackAuditStep interface {
	Describe() string
	Adjust(item *ChargebackAudit, value float64) float64
}

type FlaggedChargebackAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackAuditStep = (*FlaggedChargebackAuditAdjuster)(nil)

func (f *FlaggedChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackAuditAdjuster) Adjust(item *ChargebackAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChargebackAuditFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackAuditStep = (*ChargebackAuditFloorValueOffsetAdjuster)(nil)

func (c *ChargebackAuditFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", c.Weight)
}

func (c *ChargebackAuditFloorValueOffsetAdjuster) Adjust(item *ChargebackAudit, value float64) float64 {
	return value + item.FloorValue*c.Weight
}

type PercentChargebackAuditAdjuster struct {
	Percent float64
}

var _ ChargebackAuditStep = (*PercentChargebackAuditAdjuster)(nil)

func (p *PercentChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackAuditAdjuster) Adjust(item *ChargebackAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredChargebackAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackAuditStep = (*TieredChargebackAuditAdjuster)(nil)

func (tcaa *TieredChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredChargebackAuditAdjuster) Adjust(item *ChargebackAudit, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

type RoundingChargebackAuditAdjuster struct {
	Step float64
}

var _ ChargebackAuditStep = (*RoundingChargebackAuditAdjuster)(nil)

func (r *RoundingChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackAuditAdjuster) Adjust(item *ChargebackAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapChargebackAuditAdjuster struct {
	Cap float64
}

var _ ChargebackAuditStep = (*CapChargebackAuditAdjuster)(nil)

func (c *CapChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackAuditAdjuster) Adjust(item *ChargebackAudit, value float64) float64 {
	return min(value, c.Cap)
}

// ChargebackAuditEngine runs the chargeback audit steps in order and keeps a trace of each.
type ChargebackAuditEngine struct {
	Steps   []ChargebackAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackAuditEngine) Evaluate(item *ChargebackAudit) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ChargebackAuditEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackAuditEngine) EvaluateAll(items []*ChargebackAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChargebackAuditEngine(flagsValue *flags.Registry) *ChargebackAuditEngine {
	return &ChargebackAuditEngine{
		Steps: []ChargebackAuditStep{
			&FlaggedChargebackAuditAdjuster{Flags: flagsValue, Flag: "chargeback-audit-manual", Percent: 7.0},
			&ChargebackAuditFloorValueOffsetAdjuster{Weight: 0.2},
			&PercentChargebackAuditAdjuster{Percent: 2.2},
			&TieredChargebackAuditAdjuster{
				Bounds: []float64{1334.0, 3263.0, 9854.0},
				Rates:  []float64{1.01, 0.84, 1.02},
			},
			&RoundingChargebackAuditAdjuster{Step: 5.0},
			&CapChargebackAuditAdjuster{Cap: 12195.0},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 10270.9,
	}
}

// ChargebackAuditView how screens and exports show a chargeback audit.
type ChargebackAuditView struct {
	CodeText     string
	Label        string
	Maximum      string
	ContactEmail string
	Source       string
	GraceDays    string
	FloorValue   string
	EndsAtText   string
	NameText     string
	Channel      string
	StatusLabel  string
}

func ToChargebackAuditView(item *ChargebackAudit) *ChargebackAuditView {
	return &ChargebackAuditView{
		CodeText:     item.Code,
		Label:        item.Label,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		Source:       item.Source,
		GraceDays:    strconv.Itoa(item.GraceDays),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		NameText:     text.Truncate(item.Name, 120),
		Channel:      item.Channel,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackAuditViews(items []*ChargebackAudit) []*ChargebackAuditView {
	views := []*ChargebackAuditView{}
	for _, item := range items {
		views = append(views, ToChargebackAuditView(item))
	}
	return views
}

func SumChargebackAuditView(view *ChargebackAuditView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedMaximum + float64(parsedGraceDays) + parsedFloorValue, nil
}

// ClassifyChargebackAudit names the band a chargeback audit score falls in.
func ClassifyChargebackAudit(score float64) string {
	if score < 5.8 {
		return "medium"
	}
	if score < 10.6 {
		return "minimal"
	}
	if score < 28.8 {
		return "watch"
	}
	if score < 78.3 {
		return "high"
	}
	return "critical"
}

// NormalizeChargebackAuditCode puts a chargeback audit code in its canonical CA- form.
func NormalizeChargebackAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeChargebackAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ChargebackAuditBudgetFit counts how many amounts fit in a budget of 40121.0, in order.
func ChargebackAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40121.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
