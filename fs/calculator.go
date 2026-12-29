package fs

import (
	"context"
	"time"
)

// NotSupported is an error that says why, and is ErrUnsupported to
// errors.Is: the simulator link can't do this, now or ever.
func NotSupported(why string) error { return notSupported(why) }

type notSupported string

func (e notSupported) Error() string        { return string(e) }
func (e notSupported) Is(target error) bool { return target == ErrUnsupported }

// MaxCalcCode is the longest calculator code, in bytes.
const MaxCalcCode = 1024

// CalcKind says which result of calculator code is wanted.
type CalcKind uint8

// Calculator code results.
const (
	CalcNone   CalcKind = 0
	CalcNumber CalcKind = 1
	CalcString CalcKind = 2
)

// CalcValue is the result of calculator code. String is set for CalcString
// results, Number for CalcNumber ones.
type CalcValue struct {
	Number float64
	String string
}

// Calculator is implemented by a simulator link that runs gauge calculator
// code (MSFS, through the fshub bridge). Its errors are ErrUnsupported
// (errors.Is) while the simulator can't run any.
type Calculator interface {
	ExecCalc(codes ...string) error
	EvalCalc(ctx context.Context, code string, kind CalcKind) (CalcValue, error)
	WatchCalc(code string, kind CalcKind, epsilon float64, fn func(CalcValue)) (uint32, error)
	UnwatchCalc(id uint32) error
}

// InputEvent is one input event of the user aircraft: a B: event of its
// MSFS 2024 behaviours, for example LIGHTING_LANDING_LIGHTS, which
// calculator code drives with "(>B:LIGHTING_LANDING_LIGHTS_Toggle)" or
// "1 (>B:LIGHTING_LANDING_LIGHTS_Set)". Params is what the simulator says
// the event takes.
type InputEvent struct {
	Name   string
	String bool // its value is a string, not a number
	Params string
}

// InputEventLister is implemented by a simulator link that can list the user
// aircraft's input events (MSFS 2024).
type InputEventLister interface {
	InputEvents(timeout time.Duration) ([]InputEvent, error)
}
