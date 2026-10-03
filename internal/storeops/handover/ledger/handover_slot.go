package ledger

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

// HandoverSlotStatus where a handover slot is in its life cycle.
type HandoverSlotStatus string

const (
	HandoverSlotStatusProposed  HandoverSlotStatus = "proposed"
	HandoverSlotStatusApproved  HandoverSlotStatus = "approved"
	HandoverSlotStatusRejected  HandoverSlotStatus = "rejected"
	HandoverSlotStatusWithdrawn HandoverSlotStatus = "withdrawn"
)

// HandoverSlot is a handover slot. Its code is unique within a tenant.
type HandoverSlot struct {
	Code        string
	Title       string
	Checksum    string
	StoreID     string
	Description string
	Attributes  map[string]string
	Ratio       float64
	Status      HandoverSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverSlot) IsTerminal() bool {
	switch h.Status {
	case HandoverSlotStatusWithdrawn:
		return true
	}
	return false
}

func (h *HandoverSlot) CanMoveTo(next HandoverSlotStatus) bool {
	switch h.Status {
	case HandoverSlotStatusProposed:
		return next == HandoverSlotStatusApproved
	case HandoverSlotStatusApproved:
		switch next {
		case HandoverSlotStatusRejected:
			return true
		}
		return false
	case HandoverSlotStatusRejected:
		return next == HandoverSlotStatusWithdrawn
	}
	return false
}

func (h *HandoverSlot) MoveTo(next HandoverSlotStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover slot %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverSlot) Label() string {
	return fmt.Sprintf("%v %v", "handover slot", h.Code)
}

func (h *HandoverSlot) Attribute(key string, fallback string) string {
	found, ok := h.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (h *HandoverSlot) MeasuredValue() float64 {
	return h.Ratio
}

func (h *HandoverSlot) Copy() *HandoverSlot {
	return &HandoverSlot{
		Code:        h.Code,
		Title:       h.Title,
		Checksum:    h.Checksum,
		StoreID:     h.StoreID,
		Description: h.Description,
		Attributes:  h.Attributes,
		Ratio:       h.Ratio,
		Status:      h.Status,
	}
}

func (h *HandoverSlot) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoverSlot starts a handover slot in status proposed.
func NewHandoverSlot(code string, title string) *HandoverSlot {
	return &HandoverSlot{
		Code:        code,
		Title:       title,
		Checksum:    "",
		StoreID:     "",
		Description: "",
		Attributes:  map[string]string{},
		Ratio:       0.0,
		Status:      HandoverSlotStatusProposed,
	}
}

// HandoverSlotRule is a rule a handover slot must pass. Check returns its problems, or none.
type HandoverSlotRule interface {
	Check(item *HandoverSlot) []string
}

type HandoverSlotRequiredCodeRule struct {
	Message string
}

var _ HandoverSlotRule = (*HandoverSlotRequiredCodeRule)(nil)

func (h *HandoverSlotRequiredCodeRule) Check(item *HandoverSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverSlotRequiredStoreIDRule struct {
	Message string
}

var _ HandoverSlotRule = (*HandoverSlotRequiredStoreIDRule)(nil)

func (h *HandoverSlotRequiredStoreIDRule) Check(item *HandoverSlot) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverSlotTitleLengthRule struct {
	MaxLength int
}

var _ HandoverSlotRule = (*HandoverSlotTitleLengthRule)(nil)

func (h *HandoverSlotTitleLengthRule) Check(item *HandoverSlot) []string {
	size := len(item.Title)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverSlotCodePrefixRule struct {
	Prefix string
}

var _ HandoverSlotRule = (*HandoverSlotCodePrefixRule)(nil)

func (h *HandoverSlotCodePrefixRule) Check(item *HandoverSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoverSlotStoreIDLengthRule struct {
	MaxLength int
}

var _ HandoverSlotRule = (*HandoverSlotStoreIDLengthRule)(nil)

func (h *HandoverSlotStoreIDLengthRule) Check(item *HandoverSlot) []string {
	size := len(item.StoreID)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverSlotAllowedChecksumRule struct {
	Allowed []string
}

var _ HandoverSlotRule = (*HandoverSlotAllowedChecksumRule)(nil)

func (h *HandoverSlotAllowedChecksumRule) Check(item *HandoverSlot) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is out of range", item.Checksum)}
	}
	return []string{}
}

// HandoverSlotValidator runs every rule of a handover slot.
type HandoverSlotValidator struct {
	Rules []HandoverSlotRule
}

func (h *HandoverSlotValidator) Validate(item *HandoverSlot) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverSlotValidator) RequireValid(item *HandoverSlot) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverSlotValidator) ValidateAll(items []*HandoverSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverSlotValidator() *HandoverSlotValidator {
	return &HandoverSlotValidator{
		Rules: []HandoverSlotRule{
			&HandoverSlotRequiredCodeRule{Message: "handover slot needs an entry"},
			&HandoverSlotRequiredStoreIDRule{Message: "handover slot needs this field"},
			&HandoverSlotTitleLengthRule{MaxLength: 1000},
			&HandoverSlotCodePrefixRule{Prefix: "REF"},
			&HandoverSlotStoreIDLengthRule{MaxLength: 64},
			&HandoverSlotAllowedChecksumRule{Allowed: []string{"regional"}},
		},
	}
}

// HandoverSlotStore keeps handover slots by code.
type HandoverSlotStore interface {
	Find(code string) (*HandoverSlot, bool)
	Save(item *HandoverSlot)
	Remove(code string) bool
	List() []*HandoverSlot
}

// MemoryHandoverSlotStore keeps records in memory, in the order they were first saved.
type MemoryHandoverSlotStore struct {
	Items map[string]*HandoverSlot
	Order []string
}

var _ HandoverSlotStore = (*MemoryHandoverSlotStore)(nil)

func (m *MemoryHandoverSlotStore) Find(code string) (*HandoverSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverSlotStore) Save(item *HandoverSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverSlotStore) Remove(code string) bool {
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

func (m *MemoryHandoverSlotStore) List() []*HandoverSlot {
	out := []*HandoverSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverSlotStore() HandoverSlotStore {
	return &MemoryHandoverSlotStore{Items: map[string]*HandoverSlot{}, Order: []string{}}
}

// CachedHandoverSlotStore serves reads from a short-lived cache in front of another store.
type CachedHandoverSlotStore struct {
	Inner  HandoverSlotStore
	Cache  *cache.TTLCache[*HandoverSlot]
	Hits   int
	Misses int
}

var _ HandoverSlotStore = (*CachedHandoverSlotStore)(nil)

func (c *CachedHandoverSlotStore) Find(code string) (*HandoverSlot, bool) {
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

func (c *CachedHandoverSlotStore) Save(item *HandoverSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverSlotStore) List() []*HandoverSlot {
	return c.Inner.List()
}

func NewCachedHandoverSlotStore(inner HandoverSlotStore, ttl int, clockValue clock.Clock) HandoverSlotStore {
	return &CachedHandoverSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverSlotQuery selects handover slots. Empty fields match all.
type HandoverSlotQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (h *HandoverSlotQuery) Matches(item *HandoverSlot) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.Ratio < h.MinRatio {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverSlotQuery) Apply(items []*HandoverSlot) []*HandoverSlot {
	matched := collections.Filter(items, func(candidate *HandoverSlot) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverSlots(store HandoverSlotStore, query *HandoverSlotQuery) []*HandoverSlot {
	return query.Apply(store.List())
}

// HandoverSlotModifier is one step of the handover slot calculation.
type HandoverSlotModifier interface {
	Describe() string
	Adjust(item *HandoverSlot, value float64) float64
}

type RoundingHandoverSlotAdjuster struct {
	Step float64
}

var _ HandoverSlotModifier = (*RoundingHandoverSlotAdjuster)(nil)

func (r *RoundingHandoverSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverSlotAdjuster) Adjust(item *HandoverSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentHandoverSlotAdjuster struct {
	Percent float64
}

var _ HandoverSlotModifier = (*PercentHandoverSlotAdjuster)(nil)

func (p *PercentHandoverSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverSlotAdjuster) Adjust(item *HandoverSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleHandoverSlotAdjuster struct {
	Factors map[string]float64
}

var _ HandoverSlotModifier = (*TitleHandoverSlotAdjuster)(nil)

func (thsa *TitleHandoverSlotAdjuster) Describe() string {
	return "by title"
}

func (thsa *TitleHandoverSlotAdjuster) Adjust(item *HandoverSlot, value float64) float64 {
	factor, ok := thsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// HandoverSlotEngine runs the handover slot steps in order and keeps a trace of each.
type HandoverSlotEngine struct {
	Steps   []HandoverSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverSlotEngine) Compute(item *HandoverSlot) float64 {
	current := item.MeasuredValue()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverSlotEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverSlotEngine) EvaluateAll(items []*HandoverSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoverSlotEngine() *HandoverSlotEngine {
	return &HandoverSlotEngine{
		Steps: []HandoverSlotModifier{
			&RoundingHandoverSlotAdjuster{Step: 1.0},
			&PercentHandoverSlotAdjuster{Percent: -23.9},
			&TitleHandoverSlotAdjuster{
				Factors: map[string]float64{"retail": 1.33, "east": 0.72, "online": 1.01},
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 97311.3,
	}
}

// HandoverSlotView how screens and exports show a handover slot.
type HandoverSlotView struct {
	Code         string
	TitleText    string
	ChecksumText string
	StoreIDText  string
	Description  string
	Ratio        string
	StatusLabel  string
}

func ToHandoverSlotView(item *HandoverSlot) *HandoverSlotView {
	return &HandoverSlotView{
		Code:         item.Code,
		TitleText:    text.Truncate(item.Title, 64),
		ChecksumText: item.Checksum,
		StoreIDText:  text.Truncate(item.StoreID, 40),
		Description:  text.Truncate(item.Description, 40),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverSlotViews(items []*HandoverSlot) []*HandoverSlotView {
	views := []*HandoverSlotView{}
	for _, item := range items {
		views = append(views, ToHandoverSlotView(item))
	}
	return views
}

func SumHandoverSlotView(view *HandoverSlotView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedRatio, nil
}

// HandoverSlotManager moves handover slots through their life cycle and keeps a journal of what it did.
type HandoverSlotManager struct {
	Store     HandoverSlotStore
	Validator *HandoverSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverSlotEngine
}

func (h *HandoverSlotManager) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverSlotManager) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover slot %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverSlotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (h *HandoverSlotManager) Finish(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover slot %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverSlotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (h *HandoverSlotManager) Quote(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover slot %v not found", code)
	}
	result := h.Engine.Compute(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverSlotManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoverSlotManager(store HandoverSlotStore, clockValue clock.Clock) *HandoverSlotManager {
	return &HandoverSlotManager{
		Store:     store,
		Validator: DefaultHandoverSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverSlotEngine(),
	}
}

// NormalizeHandoverSlotCode puts a handover slot code in its canonical HS- form.
func NormalizeHandoverSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HS-") {
		return clean
	}
	return fmt.Sprintf("HS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeHandoverSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoverSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
