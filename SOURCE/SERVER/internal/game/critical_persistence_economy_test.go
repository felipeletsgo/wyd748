package game

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"wydgo/internal/model"
)

// economyWriteHelpers take an operation label at this argument position and
// give the write the reason of that label.
var economyWriteHelpers = map[string]int{
	"queueCriticalAccountMutation":    2,
	"queueCriticalAccountWrite":       3,
	"queueCriticalAccountWriteID":     3,
	"queueCriticalSlotWrite":          2,
	"queueCriticalLiveMutation":       0,
	"commitPlayerMutation":            2,
	"commitPlayerMutationWith":        2,
	"commitInstanceMutation":          0,
	"queueInventorySlotChanges":       1,
	"queuePlayerTeleport":             4,
	"queuePlayerTeleportState":        4,
	"queuePlayerTeleportSnapshot":     4,
	"queuePlayerTeleportWithCounters": 5,
	"queueTeleportMutation":           4,
	"runeTrackMutation":               2,
	"commitMysticLand":                2,
	"submitCriticalShopItem":          4,
	"commitCircleService":             2,
	"commitOfficialNPCService":        2,
	"economyOf":                       0,
}

// Every literal label must have a reason. Every literal write that carries
// accounts must name a reason, or go to a helper that does.
func TestEconomyReasonCoversEveryWrite(t *testing.T) {
	files := token.NewFileSet()
	packages, err := parser.ParseDir(files, ".", func(info fs.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	used, writes := make(map[string]bool), 0
	for _, file := range packages["game"].Files {
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			parameters := make(map[string]bool)
			for _, field := range function.Type.Params.List {
				for _, name := range field.Names {
					parameters[name.Name] = true
				}
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.CallExpr:
					position, helper := economyWriteHelpers[economyCallee(node)]
					if !helper || position >= len(node.Args) {
						return true
					}
					where := files.Position(node.Pos())
					label, literal := economyLabel(node.Args[position])
					if !literal {
						// A forwarded parameter is checked at the callers of the
						// forwarding helper. Any other value must come with a reason.
						if name, ok := node.Args[position].(*ast.Ident); ok && parameters[name.Name] {
							if _, forwards := economyWriteHelpers[function.Name.Name]; forwards {
								return true
							}
						}
						if !economyMentioned(function.Body) {
							t.Errorf("%s: dynamic operation label without a reason", where)
						}
						return true
					}
					used[label] = true
					if economyOf(label).Reason.Known() == model.EconomyReasonUnknown {
						t.Errorf("%s: operation %q has no economy reason", where, label)
					}
				case *ast.CompositeLit:
					if name, ok := node.Type.(*ast.Ident); !ok || name.Name != "criticalWrite" {
						return true
					}
					keys := make(map[string]bool)
					for _, element := range node.Elts {
						if pair, ok := element.(*ast.KeyValueExpr); ok {
							keys[pair.Key.(*ast.Ident).Name] = true
						}
					}
					if keys["accounts"] {
						writes++
						if !keys["economy"] && !keys["channelTicket"] {
							t.Errorf("%s: account write without an economy context", files.Position(node.Pos()))
						}
					}
				}
				return true
			})
		}
	}
	if writes < 30 || len(used) < 40 {
		t.Fatalf("the scan found only %d writes and %d labels", writes, len(used))
	}
	for label := range economyReasonByOperation {
		if !used[label] {
			t.Errorf("reason for %q has no write", label)
		}
	}
}

func economyCallee(call *ast.CallExpr) string {
	switch function := call.Fun.(type) {
	case *ast.SelectorExpr:
		return function.Sel.Name
	case *ast.Ident:
		return function.Name
	}
	return ""
}

func economyLabel(expression ast.Expr) (string, bool) {
	if sum, ok := expression.(*ast.BinaryExpr); ok {
		return economyLabel(sum.X)
	}
	literal, ok := expression.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(literal.Value)
	return value, err == nil
}

func economyMentioned(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if pair, ok := node.(*ast.KeyValueExpr); ok {
			if key, ok := pair.Key.(*ast.Ident); ok && key.Name == "economy" {
				found = true
			}
		}
		return !found
	})
	return found
}
