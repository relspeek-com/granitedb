package query

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateQuery_RejectsEmptyRenameTarget(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Rename("person", ""),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for empty rename target")
	}
	if !strings.Contains(err.Error(), "non-empty") {
		t.Fatalf("expected descriptive empty-rename error, got %q", err)
	}
}

func TestValidateQuery_RejectsRenameMissingInputVariable(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Rename("missing", "friend"),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for rename variable outside input scope")
	}
	if !errors.Is(err, errQueryValidationUnknownVariable) {
		t.Fatalf("expected unknown-variable category, got %v", err)
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected error to mention offending variable, got %q", err)
	}
}

func TestValidateQuery_RejectsRenameTargetCollision(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Node().Label("Person").Bind("person"),
			Node().Label("Person").Bind("friend"),
		)).
			Rename("friend", "person"),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for rename target collision")
	}
	if !errors.Is(err, errQueryValidationInconsistentVariableDeclaration) {
		t.Fatalf("expected inconsistent-variable-declaration category, got %v", err)
	}
	if !strings.Contains(err.Error(), "person") {
		t.Fatalf("expected error to mention rename target, got %q", err)
	}
}

func TestValidateQuery_AllowsRenameNoOp(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Rename("person", "person"),
		testSchema(labelTypes),
	)
	if err != nil {
		t.Fatalf("expected no-op rename to validate, got %v", err)
	}
}

func TestValidateQuery_RecurseAcrossBinaryQueryOperators(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	operators := map[string]func(Query, Query) Query{
		"Join": func(left, right Query) Query {
			return left.(QueryBuilder).Join(right)
		},
		"LeftJoin": func(left, right Query) Query {
			return left.(QueryBuilder).LeftJoin(right)
		},
		"AntiJoin": func(left, right Query) Query {
			return left.(QueryBuilder).AntiJoin(right)
		},
		"Union": func(left, right Query) Query {
			return left.(QueryBuilder).Union(right)
		},
		"Intersect": func(left, right Query) Query {
			return left.(QueryBuilder).Intersect(right)
		},
		"Diff": func(left, right Query) Query {
			return left.(QueryBuilder).Diff(right)
		},
	}

	for name, build := range operators {
		for _, side := range []string{"left", "right"} {
			t.Run(name+"/"+side, func(t *testing.T) {
				left := Match(Merge(Node().Label("Person").Bind("person")))
				right := Match(Merge(Node().Label("Person").Bind("other")))
				if side == "left" {
					left = Match(Merge(Node().Label("Unknown").Bind("person")))
				} else {
					right = Match(Merge(Node().Label("Unknown").Bind("other")))
				}

				err := Validate(build(left, right), testSchema(labelTypes))
				if err == nil {
					t.Fatal("expected error for unregistered label inside binary query operator")
				}
				if !errors.Is(err, errQueryValidationUnregisteredLabel) {
					t.Fatalf("expected unregistered-label category, got %v", err)
				}
				if !strings.Contains(err.Error(), "Unknown") {
					t.Fatalf("expected error to mention offending label, got %q", err)
				}
			})
		}
	}
}

func TestValidateQuery_AllowsCompatibleBinaryQueryOperators(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	operators := map[string]func(Query, Query) Query{
		"Join": func(left, right Query) Query {
			return left.(QueryBuilder).Join(right)
		},
		"LeftJoin": func(left, right Query) Query {
			return left.(QueryBuilder).LeftJoin(right)
		},
		"AntiJoin": func(left, right Query) Query {
			return left.(QueryBuilder).AntiJoin(right)
		},
		"Union": func(left, right Query) Query {
			return left.(QueryBuilder).Union(right)
		},
		"Intersect": func(left, right Query) Query {
			return left.(QueryBuilder).Intersect(right)
		},
		"Diff": func(left, right Query) Query {
			return left.(QueryBuilder).Diff(right)
		},
	}

	for name, build := range operators {
		t.Run(name, func(t *testing.T) {
			left := Match(Merge(Node().Label("Person").Bind("person")))
			right := Match(Merge(Node().Label("Person").Bind("person")))

			if err := Validate(build(left, right), testSchema(labelTypes)); err != nil {
				t.Fatalf("expected compatible %s query to validate, got %v", name, err)
			}
		})
	}
}

func TestValidateQuery_RejectsBinarySetOperatorsWithIncompatibleSchemas(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	operators := map[string]func(Query, Query) Query{
		"Union": func(left, right Query) Query {
			return left.(QueryBuilder).Union(right)
		},
		"Intersect": func(left, right Query) Query {
			return left.(QueryBuilder).Intersect(right)
		},
		"Diff": func(left, right Query) Query {
			return left.(QueryBuilder).Diff(right)
		},
	}

	for name, build := range operators {
		t.Run(name, func(t *testing.T) {
			left := Match(Merge(Node().Label("Person").Bind("person")))
			right := Match(Merge(Node().Label("Person").Bind("other")))

			err := Validate(build(left, right), testSchema(labelTypes))
			if err == nil {
				t.Fatal("expected error for incompatible binary set-operator schemas")
			}
			if !strings.Contains(err.Error(), "incompatible") {
				t.Fatalf("expected incompatible-schema error, got %q", err)
			}
		})
	}
}

func TestValidateQuery_RejectsUnmaterializableMapPattern(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Node(),
			Node().Label("Person").Value(Val("alice")),
			Path().From(Node()).To(Node().Label("Person").Bind("friend")).Via(Star(Thru("KNOWS", "Person"))).Bind("path"),
		)).
			Distinct().
			Project("friend").
			Rename("friend", "person").
			Map(Merge(
				Node(),
				Node().Label("Person").Bind("person"),
			)),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected anonymous output node to be rejected")
	}
}

func TestValidateQuery_RejectsAntiJoinWithIncompatibleSharedVariables(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person":  TypeString,
		"Company": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("shared"))).
			AntiJoin(Match(Merge(Node().Label("Company").Bind("shared")))),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for antijoin with incompatible shared variables")
	}
	if !strings.Contains(err.Error(), "shared") {
		t.Fatalf("expected error to mention offending variable, got %q", err)
	}
}

func TestValidateQuery_AllowsBooleanPredicateComposition(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(All(Val(true), Any(Node().Bind("person").GetValue().Eq(Val("alice")), Val(false))).Not()),
		testSchema(labelTypes),
	)
	if err != nil {
		t.Fatalf("expected boolean predicate composition to validate, got %v", err)
	}
}

func TestValidateQuery_RejectsBooleanOperatorNonBoolOperands(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(Any(Var("person"), Val(true))),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for non-bool boolean operator operand")
	}
	if !strings.Contains(err.Error(), "bool") {
		t.Fatalf("expected boolean operand error, got %q", err)
	}
}

func TestValidateQuery_RejectsFilterPredicateThatIsNotBool(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(Node().Label("Person").Bind("person"))).
			Filter(Var("person")),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for filter predicate that does not evaluate to bool")
	}
	if !errors.Is(err, errQueryValidationInvalidTypeUsage) {
		t.Fatalf("expected invalid-type-usage category, got %v", err)
	}
	if !strings.Contains(err.Error(), "bool") {
		t.Fatalf("expected bool predicate error, got %q", err)
	}
}

func TestValidateQuery_RejectsExpressionEdgeBindings(t *testing.T) {
	labelTypes := map[Label]ValueType{
		"Person": TypeString,
	}

	err := Validate(
		Match(Merge(
			Edge().From(Node().Label("Person").Bind("person")).Label("KNOWS").To(Node().Label("Person").Bind("friend")).Bind("edge"),
		)).Filter(Node().Bind("edge").GetValue().Eq(Node().Bind("edge").GetValue())),
		testSchema(labelTypes),
	)
	if err == nil {
		t.Fatal("expected error for edge binding used in expression")
	}
	if !errors.Is(err, errQueryValidationInvalidTypeUsage) {
		t.Fatalf("expected invalid-type-usage category, got %v", err)
	}
	if !strings.Contains(err.Error(), "wrong entity kind") {
		t.Fatalf("expected node-value error, got %q", err)
	}
}
