package query

// Label identifies a type of node or edge (e.g. "Person", "KNOWS").
type Label = string

// Var names a hole (variable) in a pattern. In predicate expressions, Var
// references the bound entity and implements Expr.
type Var string

// Value reads the value of a bound node.
func (v Var) Value() ExprBuilder { return ExprBuilder{FieldExpr{Inner: v, Field: AccessValue}} }

// Label reads the label of a bound node or edge.
func (v Var) Label() ExprBuilder { return ExprBuilder{FieldExpr{Inner: v, Field: AccessLabel}} }

// From reads the source node of a bound edge.
func (v Var) From() NodeExpression {
	return NodeExpression{expr: FieldExpr{Inner: v, Field: AccessFrom}}
}

// To reads the target node of a bound edge.
func (v Var) To() NodeExpression { return NodeExpression{expr: FieldExpr{Inner: v, Field: AccessTo}} }

// ValueType enumerates the supported node value types.
type ValueType int

const (
	TypeString ValueType = iota
	TypeInt64
	TypeFloat64
	TypeBool
)

// Value is a typed node value that can be serialized over a byte channel.
type Value interface {
	Expr
	isValue()
	Type() ValueType
}

// Supported constrains the Go types that can be stored as node values.
type Supported interface {
	string | int64 | float64 | bool
}

// Lit is a typed literal value.
type Lit[T Supported] struct {
	V T
}

func (Lit[T]) isValue() {}

func (Lit[T]) Type() ValueType {
	var zero T
	switch any(zero).(type) {
	case string:
		return TypeString
	case int64:
		return TypeInt64
	case float64:
		return TypeFloat64
	case bool:
		return TypeBool
	default:
		panic("unreachable: unsupported Value type")
	}
}

func ToQueryValue(val Value) any {
	switch v := val.(type) {
	case Lit[string]:
		return v.V
	case Lit[int64]:
		return v.V
	case Lit[float64]:
		return v.V
	case Lit[bool]:
		return v.V
	default:
		panic("unsupported query.Value type")
	}
}

// Val creates a literal value with Go type inference.
func Val[T Supported](v T) Lit[T] {
	return Lit[T]{V: v}
}
