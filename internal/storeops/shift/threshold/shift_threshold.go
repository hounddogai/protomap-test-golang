// Package threshold holds the shift threshold records of storeops's shift work, and the rules, stores, and
// calculations around them.
package threshold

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

// ShiftThresholdStatus where a shift threshold is in its life cycle.
type ShiftThresholdStatus string

const (
	ShiftThresholdStatusPlanned    ShiftThresholdStatus = "planned"
	ShiftThresholdStatusScheduled  ShiftThresholdStatus = "scheduled"
	ShiftThresholdStatusInProgress ShiftThresholdStatus = "in_progress"
	ShiftThresholdStatusCompleted  ShiftThresholdStatus = "completed"
	ShiftThresholdStatusCancelled  ShiftThresholdStatus = "cancelled"
)

// ShiftThreshold is the record of a shift threshold and its current status.
type ShiftThreshold struct {
	Code       string
	Name       string
	SKU        string
	FloorValue float64
	Pinned     bool
	Maximum    float64
	PackSize   int
	ExpiresAt  int
	Amount     float64
	VendorID   string
	UnitPrice  float64
	Status     ShiftThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftThreshold) IsTerminal() bool {
	switch s.Status {
	case ShiftThresholdStatusCancelled:
		return true
	}
	return false
}

func (s *ShiftThreshold) CanMoveTo(next ShiftThresholdStatus) bool {
	switch s.Status {
	case ShiftThresholdStatusPlanned:
		return next == ShiftThresholdStatusScheduled || next == ShiftThresholdStatusCompleted
	case ShiftThresholdStatusScheduled:
		switch next {
		case ShiftThresholdStatusInProgress, ShiftThresholdStatusCancelled:
			return true
		}
		return false
	case ShiftThresholdStatusInProgress:
		switch next {
		case ShiftThresholdStatusCompleted, ShiftThresholdStatusCancelled:
			return true
		}
		return false
	case ShiftThresholdStatusCompleted:
		return next == ShiftThresholdStatusCancelled
	}
	return false
}

func (s *ShiftThreshold) MoveTo(next ShiftThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ShiftThreshold) Label() string {
	return fmt.Sprintf("%v %v", "shift threshold", s.Code)
}

func (s *ShiftThreshold) ProjectedLoad() float64 {
	return math.Round((float64(s.PackSize)-s.FloorValue)*100) / 100
}

func (s *ShiftThreshold) Copy() *ShiftThreshold {
	return &ShiftThreshold{
		Code:       s.Code,
		Name:       s.Name,
		SKU:        s.SKU,
		FloorValue: s.FloorValue,
		Pinned:     s.Pinned,
		Maximum:    s.Maximum,
		PackSize:   s.PackSize,
		ExpiresAt:  s.ExpiresAt,
		Amount:     s.Amount,
		VendorID:   s.VendorID,
		UnitPrice:  s.UnitPrice,
		Status:     s.Status,
	}
}

func (s *ShiftThreshold) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftThreshold starts a shift threshold in status planned.
func NewShiftThreshold(code string, name string) *ShiftThreshold {
	return &ShiftThreshold{
		Code:       code,
		Name:       name,
		SKU:        "",
		FloorValue: 0.0,
		Pinned:     false,
		Maximum:    0.0,
		PackSize:   0,
		ExpiresAt:  0,
		Amount:     0.0,
		VendorID:   "",
		UnitPrice:  0.0,
		Status:     ShiftThresholdStatusPlanned,
	}
}

// ShiftThresholdView how screens and exports show a shift threshold.
type ShiftThresholdView struct {
	CodeText      string
	Name          string
	SKUText       string
	FloorValue    string
	Pinned        string
	Maximum       string
	PackSize      string
	ExpiresAt     string
	Amount        string
	VendorID      string
	UnitPriceText string
	StatusLabel   string
}

func ToShiftThresholdView(item *ShiftThreshold) *ShiftThresholdView {
	return &ShiftThresholdView{
		CodeText:      text.Truncate(item.Code, 40),
		Name:          item.Name,
		SKUText:       text.Truncate(item.SKU, 120),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		PackSize:      strconv.Itoa(item.PackSize),
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		VendorID:      item.VendorID,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShiftThresholdViews(items []*ShiftThreshold) []*ShiftThresholdView {
	views := []*ShiftThresholdView{}
	for _, item := range items {
		views = append(views, ToShiftThresholdView(item))
	}
	return views
}

func SumShiftThresholdView(view *ShiftThresholdView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedFloorValue + parsedMaximum + float64(parsedPackSize), nil
}

// ShiftThresholdBudgetFit counts how many amounts fit in a budget of 39010.0, in order.
func ShiftThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39010.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ShiftThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func ShiftThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeShiftThreshold runs the default retry policy against a probe that succeeds late.
func ProbeShiftThreshold() int {
	policy := retry.DefaultPolicy("shift-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
