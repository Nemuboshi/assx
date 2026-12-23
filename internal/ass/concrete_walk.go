package ass

// WalkConcreteTree visits expressions in source order. parentStart is the
// enclosing expression's Span.Start, or -1 at top level. The callback returns
// whether to descend and whether to stop.
func WalkConcreteTree(tree ConcreteDialogue, visit func(ConcreteExpression, bool, int) (descend, stop bool)) {
	type entry struct {
		expression  ConcreteExpression
		nested      bool
		parentStart int
	}
	var stack []entry
	for _, node := range tree.Nodes {
		if node.Block == nil {
			continue
		}
		for _, item := range node.Block.Items {
			if item.Expression == nil {
				continue
			}
			stack = append(stack, entry{expression: *item.Expression, parentStart: -1})
			for len(stack) > 0 {
				last := len(stack) - 1
				current := stack[last]
				stack = stack[:last]
				descend, stop := visit(current.expression, current.nested, current.parentStart)
				if stop {
					return
				}
				if !descend {
					continue
				}
				components := current.expression.Components(tree.Source)
				for i := len(components) - 1; i >= 0; i-- {
					for j := len(components[i].Items) - 1; j >= 0; j-- {
						if child := components[i].Items[j].Expression; child != nil {
							stack = append(stack, entry{
								expression: *child, nested: true,
								parentStart: current.expression.Span.Start,
							})
						}
					}
				}
			}
		}
	}
}

// WalkConcreteExpressions visits lexical candidates, including nested components,
// in source order. Returning false stops traversal. No names are inferred.
func WalkConcreteExpressions(tree ConcreteDialogue, visit func(ConcreteExpression, bool) bool) {
	WalkConcreteTree(tree, func(expression ConcreteExpression, nested bool, _ int) (bool, bool) {
		return true, !visit(expression, nested)
	})
}
