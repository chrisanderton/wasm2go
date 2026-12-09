package main

import "go/ast"

func interruptCheck() ast.Stmt {
	return &ast.ExprStmt{X: &ast.CallExpr{Fun: modSel(newID("checkInterrupt"))}}
}
