package consttype

import "time"

type Kind string

type Num int

const typedInt32 int32 = 1

const Good Kind = "good"

const Untyped = "untyped"

const ConvertedInt = int64(typedInt32)

const RuneToString = string(65)

const Expr = int64(1) + 2

const MultiA, MultiB = Kind("a"), 2

const Builtin = len("abc")

const A = Kind("a") // want `consttype: declare A with an explicit type on the left-hand side \(A Kind = \.\.\.\)`

const B = int64(1 << 20) // want `consttype: declare B with an explicit type on the left-hand side \(B int64 = \.\.\.\)`

const (
	C = Kind("c")   // want `consttype: declare C with an explicit type on the left-hand side \(C Kind = \.\.\.\)`
	D = (Kind("d")) // want `consttype: declare D with an explicit type on the left-hand side \(D Kind = \.\.\.\)`
)

const (
	IotaA = Num(iota) // want `consttype: declare IotaA with an explicit type on the left-hand side \(IotaA Num = \.\.\.\)`
	IotaB
)

const Imported = time.Duration(5) // want `consttype: declare Imported with an explicit type on the left-hand side \(Imported time\.Duration = \.\.\.\)`

func local() {
	const x = Kind("x") // want `consttype: declare x with an explicit type on the left-hand side \(x Kind = \.\.\.\)`
	_ = x
}
