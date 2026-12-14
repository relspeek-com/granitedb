package query

// Mutation modifies the graph state.
type Mutation interface {
	isMutation()
}

type InsertMutation struct {
	Pattern Pattern
}

type InsertFromMutation struct {
	FromSource bool
	Source     Query
	Pattern    Pattern
}

type DeleteMutation struct {
	Source  Query
	Targets []Var
	Detach  bool
}

type RewriteMutation struct {
	LHS Pattern
	RHS Mapping
}

func (InsertMutation) isMutation()     {}
func (InsertFromMutation) isMutation() {}
func (DeleteMutation) isMutation()     {}
func (RewriteMutation) isMutation()    {}

// Insert creates a mutation that adds the given concrete pattern to the graph.
func Insert(pattern Pattern) InsertMutation {
	return InsertMutation{Pattern: pattern}
}

// InsertFrom creates a mutation that evaluates source and inserts each instantiated pattern.
func InsertFrom(source Query, patterns ...Pattern) InsertFromMutation {
	parts := make([]PatternExpr, len(patterns))
	for i, p := range patterns {
		parts[i] = p
	}
	return InsertFromMutation{Source: source, Pattern: Merge(parts...), FromSource: len(patterns) == 0}
}

// Delete creates a mutation that evaluates source and removes the requested targets.
func Delete(source Query, detach bool, targets ...Var) DeleteMutation {
	return DeleteMutation{Source: source, Targets: targets, Detach: detach}
}

// Rewrite creates a graph transformation mutation.
func Rewrite(lhs Pattern, rhs ...MapPart) RewriteMutation {
	return RewriteMutation{LHS: lhs, RHS: mappingOf(rhs)}
}
