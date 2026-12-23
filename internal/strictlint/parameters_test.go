package strictlint_test

import "testing"

const aConstructorOfDataTakesWhatItHoldsSource = `package p

func NewOrder(id, customer string, lines []Line, version int) Order {
	return Order{ID: id, Customer: customer, Lines: lines, Version: version}
}

func NewPair[T any](a, b, c, d T) Pair[T] {
	return Pair[T]{A: a, B: b, C: c, D: d}
}
`

const everyOtherConstructorKeepsTheLimitSource = `package p

func service(a, b, c, d T) *S           { return &S{A: a, B: b, C: c, D: d} }
func port(a, b, c, d T) Port            { return S{A: a, B: b, C: c, D: d} }
func computed(a, b, c, d T) S           { return S{A: a, B: b, C: c, D: d + 1} }
func unused(a, b, c, d T) S             { return S{A: a, B: b, C: c} }
func unkeyed(a, b, c, d T) S            { return S{a, b, c, d} }
func table(a, b, c, d T) M              { return M{"a": a, "b": b, "c": c, "d": d} }
func called(a, b, c, d T) S             { return newS(a, b, c, d) }
func nothing(a, b, c, d T)              { return S{A: a, B: b, C: c, D: d} }
func (s S) with(a, b, c, d T) S         { return S{A: a, B: b, C: c, D: d} }
func external(a, b, c, d T) S
func unnamed(A, B, C, D) S              { return S{} }
func pointer(a, b, c T, d *D) S         { return S{A: a, B: b, C: c, D: d} }
func function(a, b, c T, d func()) S    { return S{A: a, B: b, C: c, D: d} }
func anything(a, b, c T, d interface{}) S { return S{A: a, B: b, C: c, D: d} }
func channel(a, b, c T, d chan T) S     { return S{A: a, B: b, C: c, D: d} }
func steps(a, b, c, d T) S {
	log(a)
	return S{A: a, B: b, C: c, D: d}
}
`

func TestAConstructorOfDataTakesWhatItHolds(t *testing.T) {
	assertFindings(t, aConstructorOfDataTakesWhatItHoldsSource)
}

func TestEveryOtherConstructorKeepsTheLimit(t *testing.T) {
	const reason = " takes 4 parameters, the limit is 3 (parameters)"

	assertFindings(t, everyOtherConstructorKeepsTheLimitSource,
		"source.go:3:1: service"+reason, "source.go:4:1: port"+reason, "source.go:5:1: computed"+reason,
		"source.go:6:1: unused"+reason, "source.go:7:1: unkeyed"+reason, "source.go:8:1: table"+reason,
		"source.go:9:1: called"+reason, "source.go:10:1: nothing"+reason, "source.go:11:1: with"+reason,
		"source.go:12:1: external"+reason, "source.go:13:1: unnamed"+reason, "source.go:14:1: pointer"+reason,
		"source.go:15:1: function"+reason, "source.go:16:1: anything"+reason, "source.go:17:1: channel"+reason,
		"source.go:18:1: steps"+reason,
	)
}
