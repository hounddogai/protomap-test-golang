package bundle

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryShipFromStoreCheckpointStatus where a primary ship from store checkpoint is in its life cycle.
type PrimaryShipFromStoreCheckpointStatus string

const (
	PrimaryShipFromStoreCheckpointStatusDraft     PrimaryShipFromStoreCheckpointStatus = "draft"
	PrimaryShipFromStoreCheckpointStatusPending   PrimaryShipFromStoreCheckpointStatus = "pending"
	PrimaryShipFromStoreCheckpointStatusActive    PrimaryShipFromStoreCheckpointStatus = "active"
	PrimaryShipFromStoreCheckpointStatusSuspended PrimaryShipFromStoreCheckpointStatus = "suspended"
	PrimaryShipFromStoreCheckpointStatusClosed    PrimaryShipFromStoreCheckpointStatus = "closed"
)

// PrimaryShipFromStoreCheckpoint is a primary ship from store checkpoint. Its code is unique within a tenant.
type PrimaryShipFromStoreCheckpoint struct {
	Code            string
	Title           string
	GraceDays       int
	ExpiresAt       int
	Channel         string
	Score           float64
	BatchSize       int
	DurationMinutes int
	Status          PrimaryShipFromStoreCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryShipFromStoreCheckpoint) IsTerminal() bool {
	switch p.Status {
	case PrimaryShipFromStoreCheckpointStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryShipFromStoreCheckpoint) CanMoveTo(next PrimaryShipFromStoreCheckpointStatus) bool {
	switch p.Status {
	case PrimaryShipFromStoreCheckpointStatusDraft:
		return next == PrimaryShipFromStoreCheckpointStatusPending
	case PrimaryShipFromStoreCheckpointStatusPending:
		return next == PrimaryShipFromStoreCheckpointStatusClosed
	case PrimaryShipFromStoreCheckpointStatusActive:
		return next == PrimaryShipFromStoreCheckpointStatusClosed
	case PrimaryShipFromStoreCheckpointStatusSuspended:
		return next == PrimaryShipFromStoreCheckpointStatusClosed
	}
	return false
}

func (p *PrimaryShipFromStoreCheckpoint) MoveTo(next PrimaryShipFromStoreCheckpointStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary ship from store checkpoint %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryShipFromStoreCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PrimaryShipFromStoreCheckpoint) AdjustedValue() float64 {
	return math.Round((float64(p.ExpiresAt)-float64(p.DurationMinutes))*100) / 100
}

func (p *PrimaryShipFromStoreCheckpoint) Copy() *PrimaryShipFromStoreCheckpoint {
	return &PrimaryShipFromStoreCheckpoint{
		Code:            p.Code,
		Title:           p.Title,
		GraceDays:       p.GraceDays,
		ExpiresAt:       p.ExpiresAt,
		Channel:         p.Channel,
		Score:           p.Score,
		BatchSize:       p.BatchSize,
		DurationMinutes: p.DurationMinutes,
		Status:          p.Status,
	}
}

func (p *PrimaryShipFromStoreCheckpoint) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPrimaryShipFromStoreCheckpoint starts a primary ship from store checkpoint in status draft.
func NewPrimaryShipFromStoreCheckpoint(code string, title string) *PrimaryShipFromStoreCheckpoint {
	return &PrimaryShipFromStoreCheckpoint{
		Code:            code,
		Title:           title,
		GraceDays:       0,
		ExpiresAt:       0,
		Channel:         "",
		Score:           0.0,
		BatchSize:       0,
		DurationMinutes: 0,
		Status:          PrimaryShipFromStoreCheckpointStatusDraft,
	}
}

// PrimaryShipFromStoreCheckpointRule is a rule a primary ship from store checkpoint must pass. Check returns
// its problems, or none.
type PrimaryShipFromStoreCheckpointRule interface {
	Check(item *PrimaryShipFromStoreCheckpoint) []string
}

type PrimaryShipFromStoreCheckpointAllowedChannelRule struct {
	Allowed []string
}

var _ PrimaryShipFromStoreCheckpointRule = (*PrimaryShipFromStoreCheckpointAllowedChannelRule)(nil)

func (p *PrimaryShipFromStoreCheckpointAllowedChannelRule) Check(item *PrimaryShipFromStoreCheckpoint) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is too long", item.Channel)}
	}
	return []string{}
}

type PrimaryShipFromStoreCheckpointRequiredTitleRule struct {
	Message string
}

var _ PrimaryShipFromStoreCheckpointRule = (*PrimaryShipFromStoreCheckpointRequiredTitleRule)(nil)

func (p *PrimaryShipFromStoreCheckpointRequiredTitleRule) Check(item *PrimaryShipFromStoreCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryShipFromStoreCheckpointExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PrimaryShipFromStoreCheckpointRule = (*PrimaryShipFromStoreCheckpointExpiresAtRangeRule)(nil)

func (p *PrimaryShipFromStoreCheckpointExpiresAtRangeRule) Check(item *PrimaryShipFromStoreCheckpoint) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryShipFromStoreCheckpointScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryShipFromStoreCheckpointRule = (*PrimaryShipFromStoreCheckpointScoreRangeRule)(nil)

func (p *PrimaryShipFromStoreCheckpointScoreRangeRule) Check(item *PrimaryShipFromStoreCheckpoint) []string {
	value := item.Score
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryShipFromStoreCheckpointBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ PrimaryShipFromStoreCheckpointRule = (*PrimaryShipFromStoreCheckpointBatchSizeRangeRule)(nil)

func (p *PrimaryShipFromStoreCheckpointBatchSizeRangeRule) Check(item *PrimaryShipFromStoreCheckpoint) []string {
	value := item.BatchSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryShipFromStoreCheckpointRequiredCodeRule struct {
	Message string
}

var _ PrimaryShipFromStoreCheckpointRule = (*PrimaryShipFromStoreCheckpointRequiredCodeRule)(nil)

func (p *PrimaryShipFromStoreCheckpointRequiredCodeRule) Check(item *PrimaryShipFromStoreCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryShipFromStoreCheckpointValidator runs every rule of a primary ship from store checkpoint.
type PrimaryShipFromStoreCheckpointValidator struct {
	Rules []PrimaryShipFromStoreCheckpointRule
}

func (p *PrimaryShipFromStoreCheckpointValidator) Validate(item *PrimaryShipFromStoreCheckpoint) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryShipFromStoreCheckpointValidator) RequireValid(item *PrimaryShipFromStoreCheckpoint) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryShipFromStoreCheckpointValidator) ValidateAll(items []*PrimaryShipFromStoreCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryShipFromStoreCheckpointValidator() *PrimaryShipFromStoreCheckpointValidator {
	return &PrimaryShipFromStoreCheckpointValidator{
		Rules: []PrimaryShipFromStoreCheckpointRule{
			&PrimaryShipFromStoreCheckpointAllowedChannelRule{Allowed: []string{"global", "legacy"}},
			&PrimaryShipFromStoreCheckpointRequiredTitleRule{
				Message: "primary ship from store checkpoint needs this field",
			},
			&PrimaryShipFromStoreCheckpointExpiresAtRangeRule{Min: 64, Max: 1000},
			&PrimaryShipFromStoreCheckpointScoreRangeRule{Min: 0.3, Max: 563.7},
			&PrimaryShipFromStoreCheckpointBatchSizeRangeRule{Min: 120, Max: 1000},
			&PrimaryShipFromStoreCheckpointRequiredCodeRule{
				Message: "primary ship from store checkpoint needs this field",
			},
		},
	}
}

// PrimaryShipFromStoreCheckpointFactor is one step of the primary ship from store checkpoint calculation.
type PrimaryShipFromStoreCheckpointFactor interface {
	Describe() string
	Adjust(item *PrimaryShipFromStoreCheckpoint, value float64) float64
}

type ChannelPrimaryShipFromStoreCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryShipFromStoreCheckpointFactor = (*ChannelPrimaryShipFromStoreCheckpointAdjuster)(nil)

func (c *ChannelPrimaryShipFromStoreCheckpointAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelPrimaryShipFromStoreCheckpointAdjuster) Adjust(item *PrimaryShipFromStoreCheckpoint, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPrimaryShipFromStoreCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryShipFromStoreCheckpointFactor = (*FlaggedPrimaryShipFromStoreCheckpointAdjuster)(nil)

func (f *FlaggedPrimaryShipFromStoreCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryShipFromStoreCheckpointAdjuster) Adjust(item *PrimaryShipFromStoreCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPrimaryShipFromStoreCheckpointAdjuster struct {
	Cap float64
}

var _ PrimaryShipFromStoreCheckpointFactor = (*CapPrimaryShipFromStoreCheckpointAdjuster)(nil)

func (c *CapPrimaryShipFromStoreCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryShipFromStoreCheckpointAdjuster) Adjust(item *PrimaryShipFromStoreCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

// PrimaryShipFromStoreCheckpointEngine runs the primary ship from store checkpoint steps in order and keeps a
// trace of each.
type PrimaryShipFromStoreCheckpointEngine struct {
	Steps   []PrimaryShipFromStoreCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryShipFromStoreCheckpointEngine) Evaluate(item *PrimaryShipFromStoreCheckpoint) float64 {
	current := item.AdjustedValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryShipFromStoreCheckpointEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryShipFromStoreCheckpointEngine) EvaluateAll(items []*PrimaryShipFromStoreCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryShipFromStoreCheckpointEngine(flagsValue *flags.Registry) *PrimaryShipFromStoreCheckpointEngine {
	return &PrimaryShipFromStoreCheckpointEngine{
		Steps: []PrimaryShipFromStoreCheckpointFactor{
			&ChannelPrimaryShipFromStoreCheckpointAdjuster{
				Factors: map[string]float64{"north": 0.77, "east": 0.88, "west": 0.72},
			},
			&FlaggedPrimaryShipFromStoreCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-ship-from-store-checkpoint-legacy",
				Percent: 9.1,
			},
			&CapPrimaryShipFromStoreCheckpointAdjuster{Cap: 47803.0},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 22551.0,
	}
}

// PrimaryShipFromStoreCheckpointView how screens and exports show a primary ship from store checkpoint.
type PrimaryShipFromStoreCheckpointView struct {
	Code            string
	Title           string
	GraceDays       string
	ExpiresAt       string
	Channel         string
	ScoreText       string
	BatchSize       string
	DurationMinutes string
	StatusLabel     string
}

func ToPrimaryShipFromStoreCheckpointView(item *PrimaryShipFromStoreCheckpoint) *PrimaryShipFromStoreCheckpointView {
	return &PrimaryShipFromStoreCheckpointView{
		Code:            item.Code,
		Title:           item.Title,
		GraceDays:       strconv.Itoa(item.GraceDays),
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		Channel:         text.Truncate(item.Channel, 40),
		ScoreText:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		BatchSize:       strconv.Itoa(item.BatchSize),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryShipFromStoreCheckpointViews(items []*PrimaryShipFromStoreCheckpoint) []*PrimaryShipFromStoreCheckpointView {
	views := []*PrimaryShipFromStoreCheckpointView{}
	for _, item := range items {
		views = append(views, ToPrimaryShipFromStoreCheckpointView(item))
	}
	return views
}

func SumPrimaryShipFromStoreCheckpointView(view *PrimaryShipFromStoreCheckpointView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedExpiresAt) + parsedScore, nil
}

// PrimaryShipFromStoreCheckpointReport totals of primary ship from store checkpoints by channel.
type PrimaryShipFromStoreCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryShipFromStoreCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryShipFromStoreCheckpointReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryShipFromStoreCheckpointReport(title string, items []*PrimaryShipFromStoreCheckpoint, clockValue clock.Clock) *PrimaryShipFromStoreCheckpointReport {
	groups := collections.GroupBy(items, func(entry *PrimaryShipFromStoreCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryShipFromStoreCheckpoint) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryShipFromStoreCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyPrimaryShipFromStoreCheckpoint names the band a primary ship from store checkpoint score falls in.
func ClassifyPrimaryShipFromStoreCheckpoint(score float64) string {
	if score < 43.0 {
		return "elevated"
	}
	if score < 67.1 {
		return "ok"
	}
	if score < 86.6 {
		return "high"
	}
	return "critical"
}

func PrimaryShipFromStoreCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
