package execution

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/relspeek-com/granitedb/query"

	"github.com/DanielSvub/stream"
)

func distinctBindingRows(inputRows stream.Producer[Binding], schema []query.VarDecl) stream.Producer[Binding] {
	if inputRows == nil {
		return nil
	}

	rows := stream.NewChanneledInput[Binding](1)
	go func() {
		defer rows.Close()
		seen := map[string]struct{}{}
		err := inputRows.ForEach(func(row Binding) error {
			key := bindingDistinctKey(row, schema)
			if _, ok := seen[key]; ok {
				return nil
			}
			seen[key] = struct{}{}
			_, err := rows.Write(row)
			return err
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
	}()
	return rows
}

func diffBindingRows(leftRows, rightRows stream.Producer[Binding], schema []query.VarDecl) stream.Producer[Binding] {
	if leftRows == nil {
		return nil
	}
	if rightRows == nil {
		return leftRows
	}

	rows := stream.NewChanneledInput[Binding](1)
	go func() {
		defer rows.Close()
		rightCounts := map[string]int{}
		err := rightRows.ForEach(func(row Binding) error {
			key := bindingDistinctKey(row, schema)
			rightCounts[key]++
			return nil
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
		err = leftRows.ForEach(func(row Binding) error {
			key := bindingDistinctKey(row, schema)
			if rightCounts[key] > 0 {
				rightCounts[key]--
				return nil
			}
			_, err := rows.Write(row)
			return err
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
	}()
	return rows
}

func intersectBindingRows(leftRows, rightRows stream.Producer[Binding], schema []query.VarDecl) stream.Producer[Binding] {
	if leftRows == nil || rightRows == nil {
		return nil
	}

	rows := stream.NewChanneledInput[Binding](1)
	go func() {
		defer rows.Close()
		rightCounts := map[string]int{}
		err := rightRows.ForEach(func(row Binding) error {
			key := bindingDistinctKey(row, schema)
			rightCounts[key]++
			return nil
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
		err = leftRows.ForEach(func(row Binding) error {
			key := bindingDistinctKey(row, schema)
			if rightCounts[key] == 0 {
				return nil
			}
			rightCounts[key]--
			_, err := rows.Write(row)
			return err
		})
		if err != nil {
			panic(err) //TODO: fix error handling here
		}
	}()
	return rows
}

func bindingDistinctKey(binding Binding, schema []query.VarDecl) string {
	var builder strings.Builder
	for _, decl := range schema {
		builder.WriteString(string(decl.Name))
		builder.WriteByte(':')
		builder.WriteString(strconv.Itoa(int(decl.Kind)))
		builder.WriteByte('=')
		switch decl.Kind {
		case query.VarKindNode:
			node, ok := binding.Nodes[decl.Name]
			if !ok {
				builder.WriteString("<missing>")
				break
			}
			writeNodeRefKey(&builder, node)
		case query.VarKindEdge:
			edge, ok := binding.Edges[decl.Name]
			if !ok {
				builder.WriteString("<missing>")
				break
			}
			writeEdgeRefKey(&builder, edge)
		case query.VarKindPath:
			path, ok := binding.Paths[decl.Name]
			if !ok {
				builder.WriteString("<missing>")
				break
			}
			writePathRefKey(&builder, path)
		default:
			builder.WriteString("<unknown-kind>")
		}
		builder.WriteByte(';')
	}
	return builder.String()
}

func writeNodeRefKey(builder *strings.Builder, node NodeRef) {
	builder.WriteString(string(node.Label))
	builder.WriteByte('(')
	writeValueKey(builder, node.Value)
	builder.WriteByte(')')
}

func writeEdgeRefKey(builder *strings.Builder, edge EdgeRef) {
	writeNodeRefKey(builder, edge.From)
	builder.WriteString("-[")
	builder.WriteString(string(edge.Label))
	builder.WriteString("]->")
	writeNodeRefKey(builder, edge.To)
}

func writePathRefKey(builder *strings.Builder, path PathRef) {
	builder.WriteByte('[')
	for i, edge := range path.Edges {
		if i != 0 {
			builder.WriteByte(',')
		}
		writeEdgeRefKey(builder, edge)
	}
	builder.WriteByte(']')
}

func writeValueKey(builder *strings.Builder, value query.Value) {
	switch typed := value.(type) {
	case query.Lit[string]:
		builder.WriteString("string:")
		builder.WriteString(strconv.Quote(typed.V))
	case query.Lit[int64]:
		builder.WriteString("int64:")
		builder.WriteString(strconv.FormatInt(typed.V, 10))
	case query.Lit[float64]:
		builder.WriteString("float64:")
		builder.WriteString(strconv.FormatFloat(typed.V, 'g', -1, 64))
	case query.Lit[bool]:
		builder.WriteString("bool:")
		builder.WriteString(strconv.FormatBool(typed.V))
	default:
		builder.WriteString(fmt.Sprintf("%T:%v", value, value))
	}
}
