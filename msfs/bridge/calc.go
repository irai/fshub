package bridge

// Calculator code messages (PROTOCOL.md, "Calculator code").

import "github.com/irai/fshub/fs"

// Capabilities for calculator code.
const (
	CapCalcExec  = "calc.exec"  // CALC_EXEC and CALC_RESULT
	CapCalcWatch = "calc.watch" // WATCH_SET, WATCH_CLEAR and WATCH_VALUES
)

// MaxCalcCode is the longest code, in bytes, that a bridge accepts.
const MaxCalcCode = fs.MaxCalcCode

// CalcKind says which result of calculator code is wanted.
type CalcKind = fs.CalcKind

const (
	CalcNone   = fs.CalcNone
	CalcNumber = fs.CalcNumber
	CalcString = fs.CalcString
)

// CalcValue is the result of calculator code. String is set for CalcString
// results, Number for CalcNumber ones.
type CalcValue = fs.CalcValue

// CalcResult answers a CALC_EXEC that had a request id.
type CalcResult struct {
	RequestID int64
	Status    Status
	Value     CalcValue
}

// Watch asks the bridge to evaluate Code every 50 ms and send its value
// when it changes by more than Epsilon (numbers) or at all (strings). A
// Watch with an empty Code removes ID.
type Watch struct {
	ID      uint32
	Code    string
	Kind    CalcKind // CalcNumber or CalcString; zero means CalcNumber
	Epsilon float64
}

// WatchValue is a changed watch value.
type WatchValue struct {
	ID    uint32
	Value CalcValue
}

// EncodeCalcExec builds a CALC_EXEC running codes in order. With id 0 the
// bridge does not reply; otherwise it replies with a CALC_RESULT of the given
// kind for the last code.
func EncodeCalcExec(id int64, kind CalcKind, codes ...string) []byte {
	w := NewMessage(MsgCalcExec)
	if id != 0 {
		w.I64(TagRequestID, id)
		w.U8(TagCalcKind, uint8(kind))
	}
	for _, c := range codes {
		w.Str(TagCalcCode, c)
	}
	return w.Bytes()
}

// EncodeCalcResult builds a CALC_RESULT (bridge side; used by tests).
func EncodeCalcResult(res CalcResult, kind CalcKind) []byte {
	w := NewMessage(MsgCalcResult)
	w.I64(TagRequestID, res.RequestID)
	w.U8(TagStatus, uint8(res.Status))
	if res.Status == StatusOK {
		switch kind {
		case CalcNumber:
			w.F64(TagCalcNumber, res.Value.Number)
		case CalcString:
			w.Raw(TagCalcString, []byte(res.Value.String))
		}
	}
	return w.Bytes()
}

// DecodeCalcResult reads a CALC_RESULT.
func DecodeCalcResult(m Message) (CalcResult, error) {
	var res CalcResult
	r, ok := m.Get(TagRequestID)
	if !ok {
		return res, ErrMalformed
	}
	res.RequestID = r.I64()
	if r, ok := m.Get(TagStatus); ok {
		res.Status = Status(r.U8())
	}
	if r, ok := m.Get(TagCalcNumber); ok {
		res.Value.Number = r.F64()
	}
	if r, ok := m.Get(TagCalcString); ok {
		res.Value.String = r.Str()
	}
	return res, nil
}

// EncodeWatchSet builds a WATCH_SET.
func EncodeWatchSet(ws ...Watch) []byte {
	w := NewMessage(MsgWatchSet)
	for _, x := range ws {
		mark := w.Open(TagWatch)
		w.U32(TagWatchID, x.ID)
		if x.Code != "" {
			w.Str(TagCalcCode, x.Code)
			kind := x.Kind
			if kind == CalcNone {
				kind = CalcNumber
			}
			w.U8(TagCalcKind, uint8(kind))
			if x.Epsilon != 0 {
				w.F64(TagWatchEpsilon, x.Epsilon)
			}
		}
		w.Close(mark)
	}
	return w.Bytes()
}

// EncodeWatchClear builds a WATCH_CLEAR.
func EncodeWatchClear() []byte { return NewMessage(MsgWatchClear).Bytes() }

// DecodeWatchValues reads a WATCH_VALUES. A value has String set when the
// bridge sent a string, Number otherwise.
func DecodeWatchValues(m Message) ([]WatchValue, error) {
	var vs []WatchValue
	for _, r := range m.Records {
		if r.Tag != TagWatchValue {
			continue
		}
		recs, err := DecodeRecords(r.Value)
		if err != nil {
			return vs, err
		}
		var v WatchValue
		hasID := false
		for _, f := range recs {
			switch f.Tag {
			case TagWatchID:
				v.ID, hasID = f.U32(), true
			case TagCalcNumber:
				v.Value.Number = f.F64()
			case TagCalcString:
				v.Value.String = f.Str()
			}
		}
		if !hasID {
			return vs, ErrMalformed
		}
		vs = append(vs, v)
	}
	return vs, nil
}
