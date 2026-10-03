package group

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryEndlessAisleMappingStatus where a primary endless aisle mapping is in its life cycle.
type PrimaryEndlessAisleMappingStatus string

const (
	PrimaryEndlessAisleMappingStatusNew     PrimaryEndlessAisleMappingStatus = "new"
	PrimaryEndlessAisleMappingStatusQueued  PrimaryEndlessAisleMappingStatus = "queued"
	PrimaryEndlessAisleMappingStatusRunning PrimaryEndlessAisleMappingStatus = "running"
	PrimaryEndlessAisleMappingStatusDone    PrimaryEndlessAisleMappingStatus = "done"
	PrimaryEndlessAisleMappingStatusFailed  PrimaryEndlessAisleMappingStatus = "failed"
)

// PrimaryEndlessAisleMapping is the record of a primary endless aisle mapping and its current status.
type PrimaryEndlessAisleMapping struct {
	Code      string
	Name      string
	Label     string
	Timezone  string
	Maximum   float64
	BatchSize int
	Amount    float64
	Discount  float64
	ExpiresAt int
	Status    PrimaryEndlessAisleMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryEndlessAisleMapping) IsTerminal() bool {
	switch p.Status {
	case PrimaryEndlessAisleMappingStatusFailed:
		return true
	}
	return false
}

func (p *PrimaryEndlessAisleMapping) CanMoveTo(next PrimaryEndlessAisleMappingStatus) bool {
	switch p.Status {
	case PrimaryEndlessAisleMappingStatusNew:
		switch next {
		case PrimaryEndlessAisleMappingStatusQueued:
			return true
		}
		return false
	case PrimaryEndlessAisleMappingStatusQueued:
		switch next {
		case PrimaryEndlessAisleMappingStatusRunning, PrimaryEndlessAisleMappingStatusDone:
			return true
		}
		return false
	case PrimaryEndlessAisleMappingStatusRunning:
		return next == PrimaryEndlessAisleMappingStatusDone
	case PrimaryEndlessAisleMappingStatusDone:
		return next == PrimaryEndlessAisleMappingStatusFailed
	}
	return false
}

func (p *PrimaryEndlessAisleMapping) MoveTo(next PrimaryEndlessAisleMappingStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary endless aisle mapping %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryEndlessAisleMapping) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PrimaryEndlessAisleMapping) WeightedLoad() float64 {
	return math.Round((float64(p.BatchSize)-float64(p.ExpiresAt))*100) / 100
}

func (p *PrimaryEndlessAisleMapping) Copy() *PrimaryEndlessAisleMapping {
	return &PrimaryEndlessAisleMapping{
		Code:      p.Code,
		Name:      p.Name,
		Label:     p.Label,
		Timezone:  p.Timezone,
		Maximum:   p.Maximum,
		BatchSize: p.BatchSize,
		Amount:    p.Amount,
		Discount:  p.Discount,
		ExpiresAt: p.ExpiresAt,
		Status:    p.Status,
	}
}

func (p *PrimaryEndlessAisleMapping) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryEndlessAisleMapping starts a primary endless aisle mapping in status new.
func NewPrimaryEndlessAisleMapping(code string, name string) *PrimaryEndlessAisleMapping {
	return &PrimaryEndlessAisleMapping{
		Code:      code,
		Name:      name,
		Label:     "",
		Timezone:  "",
		Maximum:   0.0,
		BatchSize: 0,
		Amount:    0.0,
		Discount:  0.0,
		ExpiresAt: 0,
		Status:    PrimaryEndlessAisleMappingStatusNew,
	}
}

// PrimaryEndlessAisleMappingView how screens and exports show a primary endless aisle mapping.
type PrimaryEndlessAisleMappingView struct {
	CodeText     string
	Name         string
	Label        string
	TimezoneText string
	MaximumText  string
	BatchSize    string
	Amount       string
	DiscountText string
	ExpiresAt    string
	StatusLabel  string
}

func ToPrimaryEndlessAisleMappingView(item *PrimaryEndlessAisleMapping) *PrimaryEndlessAisleMappingView {
	return &PrimaryEndlessAisleMappingView{
		CodeText:     text.Truncate(item.Code, 80),
		Name:         text.Truncate(item.Name, 80),
		Label:        item.Label,
		TimezoneText: text.Truncate(item.Timezone, 80),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryEndlessAisleMappingViews(items []*PrimaryEndlessAisleMapping) []*PrimaryEndlessAisleMappingView {
	views := []*PrimaryEndlessAisleMappingView{}
	for _, item := range items {
		views = append(views, ToPrimaryEndlessAisleMappingView(item))
	}
	return views
}

func SumPrimaryEndlessAisleMappingView(view *PrimaryEndlessAisleMappingView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedMaximum + float64(parsedBatchSize) + parsedAmount, nil
}

func PrimaryEndlessAisleMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PrimaryEndlessAisleMappingBudgetFit counts how many amounts fit in a budget of 62508.0, in order.
func PrimaryEndlessAisleMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62508.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryEndlessAisleMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbePrimaryEndlessAisleMapping runs the default retry policy against a probe that succeeds late.
func ProbePrimaryEndlessAisleMapping() int {
	policy := retry.DefaultPolicy("primary-endless-aisle-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
