package manifest

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeRecordStatus where a dispute record is in its life cycle.
type DisputeRecordStatus string

const (
	DisputeRecordStatusCreated   DisputeRecordStatus = "created"
	DisputeRecordStatusValidated DisputeRecordStatus = "validated"
	DisputeRecordStatusPublished DisputeRecordStatus = "published"
	DisputeRecordStatusRetired   DisputeRecordStatus = "retired"
)

// DisputeRecord is one dispute record, with what the planners need to act on it.
type DisputeRecord struct {
	Code         string
	Name         string
	Active       bool
	StartsAt     int
	Source       string
	ReorderPoint int
	Status       DisputeRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeRecord) IsTerminal() bool {
	switch d.Status {
	case DisputeRecordStatusRetired:
		return true
	}
	return false
}

func (d *DisputeRecord) CanMoveTo(next DisputeRecordStatus) bool {
	switch d.Status {
	case DisputeRecordStatusCreated:
		return next == DisputeRecordStatusValidated
	case DisputeRecordStatusValidated:
		return next == DisputeRecordStatusPublished || next == DisputeRecordStatusRetired
	case DisputeRecordStatusPublished:
		return next == DisputeRecordStatusRetired
	}
	return false
}

func (d *DisputeRecord) MoveTo(next DisputeRecordStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute record %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeRecord) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DisputeRecord) NetVolume() float64 {
	return math.Round(float64(d.ReorderPoint)*float64(d.StartsAt)*100) / 100
}

func (d *DisputeRecord) Copy() *DisputeRecord {
	return &DisputeRecord{
		Code:         d.Code,
		Name:         d.Name,
		Active:       d.Active,
		StartsAt:     d.StartsAt,
		Source:       d.Source,
		ReorderPoint: d.ReorderPoint,
		Status:       d.Status,
	}
}

func (d *DisputeRecord) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDisputeRecord starts a dispute record in status created.
func NewDisputeRecord(code string, name string) *DisputeRecord {
	return &DisputeRecord{
		Code:         code,
		Name:         name,
		Active:       false,
		StartsAt:     0,
		Source:       "",
		ReorderPoint: 0,
		Status:       DisputeRecordStatusCreated,
	}
}

// DisputeRecordAdjuster is one step of the dispute record calculation.
type DisputeRecordAdjuster interface {
	Describe() string
	Adjust(item *DisputeRecord, value float64) float64
}

type SourceDisputeRecordAdjuster struct {
	Factors map[string]float64
}

var _ DisputeRecordAdjuster = (*SourceDisputeRecordAdjuster)(nil)

func (s *SourceDisputeRecordAdjuster) Describe() string {
	return "by source"
}

func (s *SourceDisputeRecordAdjuster) Adjust(item *DisputeRecord, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredDisputeRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeRecordAdjuster = (*TieredDisputeRecordAdjuster)(nil)

func (tdra *TieredDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdra.Bounds))
}

func (tdra *TieredDisputeRecordAdjuster) Adjust(item *DisputeRecord, value float64) float64 {
	for index := range len(tdra.Bounds) {
		if value <= tdra.Bounds[index] && index < len(tdra.Rates) {
			return value * tdra.Rates[index]
		}
	}
	return value
}

type FlaggedDisputeRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeRecordAdjuster = (*FlaggedDisputeRecordAdjuster)(nil)

func (f *FlaggedDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeRecordAdjuster) Adjust(item *DisputeRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDisputeRecordAdjuster struct {
	Step float64
}

var _ DisputeRecordAdjuster = (*RoundingDisputeRecordAdjuster)(nil)

func (r *RoundingDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeRecordAdjuster) Adjust(item *DisputeRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumDisputeRecordAdjuster struct {
	Minimum float64
}

var _ DisputeRecordAdjuster = (*MinimumDisputeRecordAdjuster)(nil)

func (m *MinimumDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDisputeRecordAdjuster) Adjust(item *DisputeRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DisputeRecordEngine runs the dispute record steps in order and keeps a trace of each.
type DisputeRecordEngine struct {
	Steps   []DisputeRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeRecordEngine) Evaluate(item *DisputeRecord) float64 {
	current := item.NetVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DisputeRecordEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeRecordEngine) EvaluateAll(items []*DisputeRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeRecordEngine(flagsValue *flags.Registry) *DisputeRecordEngine {
	return &DisputeRecordEngine{
		Steps: []DisputeRecordAdjuster{
			&SourceDisputeRecordAdjuster{Factors: map[string]float64{"online": 0.86, "east": 1.22}},
			&TieredDisputeRecordAdjuster{
				Bounds: []float64{3089.0, 6349.0, 6429.0, 9742.0},
				Rates:  []float64{0.82, 0.8, 1.04, 0.89},
			},
			&FlaggedDisputeRecordAdjuster{Flags: flagsValue, Flag: "dispute-record-tiered", Percent: -2.5},
			&RoundingDisputeRecordAdjuster{Step: 1.0},
			&MinimumDisputeRecordAdjuster{Minimum: 35.6},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 43975.1,
	}
}

// DisputeRecordBudgetFit counts how many amounts fit in a budget of 3526.0, in order.
func DisputeRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3526.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDisputeRecordCode puts a dispute record code in its canonical DR- form.
func NormalizeDisputeRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DR-") {
		return clean
	}
	return fmt.Sprintf("DR-%v", strings.ReplaceAll(clean, " ", "-"))
}
