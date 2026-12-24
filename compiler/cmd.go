package compiler

import (
	"fmt"
	"luminalang/ast"
	"sort"
	"strconv"
	"strings"
)

const (
	cmdRecSep = "\x1e"
	cmdFldSep = "\x1f"
)

func (c *Compiler) cmdDecls() []*ast.FnDecl {
	var cmds []*ast.FnDecl
	for name, fn := range c.functions {
		if fn.IsCmd && c.fnModule[name] == "" {
			cmds = append(cmds, fn)
		}
	}
	sort.Slice(cmds, func(i, j int) bool {
		if cmds[i].Line != cmds[j].Line {
			return cmds[i].Line < cmds[j].Line
		}
		return cmds[i].Name < cmds[j].Name
	})
	return cmds
}

func cmdKind(t Type) string {
	switch t {
	case TStr:
		return "s"
	case TInt:
		return "i"
	case TI64:
		return "l"
	case TFloat:
		return "f"
	case TBool:
		return "b"
	case TSliceStr:
		return "S"
	case TSliceInt:
		return "I"
	case TSliceFloat:
		return "F"
	case TSliceBool:
		return "B"
	}
	return ""
}

func cmdDefaultText(def ast.Expr) string {
	switch v := def.(type) {
	case *ast.IntLiteral:
		return strconv.FormatInt(v.Value, 10)
	case *ast.FloatLiteral:
		return strconv.FormatFloat(v.Value, 'g', -1, 64)
	case *ast.StringLiteral:
		return v.Value
	case *ast.BoolLiteral:
		if v.Value {
			return "true"
		}
		return "false"
	}
	return ""
}

func validateCmdDefault(t Type, def ast.Expr) error {
	switch t {
	case TInt:
		lit, ok := def.(*ast.IntLiteral)
		if !ok {
			return fmt.Errorf("default value must be an i32 literal")
		}
		if lit.Value < -2147483648 || lit.Value > 2147483647 {
			return fmt.Errorf("default value %d is out of range for i32", lit.Value)
		}
	case TI64:
		if _, ok := def.(*ast.IntLiteral); !ok {
			return fmt.Errorf("default value must be an i64 literal")
		}
	case TFloat:
		switch def.(type) {
		case *ast.FloatLiteral, *ast.IntLiteral:
		default:
			return fmt.Errorf("default value must be an f64 literal")
		}
	case TStr:
		if _, ok := def.(*ast.StringLiteral); !ok {
			return fmt.Errorf("default value must be a string literal")
		}
	case TBool:
		if _, ok := def.(*ast.BoolLiteral); !ok {
			return fmt.Errorf("default value must be true or false")
		}
	default:
		return fmt.Errorf("parameter type %s cannot have a default value", t)
	}
	return nil
}

func validateCmd(fn *ast.FnDecl) error {
	if fn.Name == "main" {
		return fmt.Errorf("compile error: command cannot be named 'main'")
	}
	if typeFromName(fn.RetType) != TInt {
		return fmt.Errorf("compile error: command '%s' must return i32", fn.Name)
	}
	if len(fn.Defaults) != len(fn.Params) {
		return fmt.Errorf("compile error: command '%s' has mismatched parameter defaults", fn.Name)
	}
	seen := make(map[string]bool)
	hasSlice := false
	for i, p := range fn.Params {
		if seen[p.Name] {
			return fmt.Errorf("compile error: duplicate parameter '%s' in command '%s'", p.Name, fn.Name)
		}
		seen[p.Name] = true
		t := typeFromName(p.Type)
		if t == TInvalid {
			return fmt.Errorf("compile error: command '%s' has unknown parameter type '%s'", fn.Name, p.Type)
		}
		if t == TMap {
			return fmt.Errorf("compile error: command '%s' cannot take a map parameter", fn.Name)
		}
		def := fn.Defaults[i]
		if isSlice(t) {
			if hasSlice {
				return fmt.Errorf("compile error: command '%s' can have at most one positional parameter", fn.Name)
			}
			if i != len(fn.Params)-1 {
				return fmt.Errorf("compile error: positional parameter '%s' of command '%s' must be last", p.Name, fn.Name)
			}
			if def != nil {
				return fmt.Errorf("compile error: positional parameter '%s' of command '%s' cannot have a default value", p.Name, fn.Name)
			}
			hasSlice = true
			continue
		}
		if def != nil {
			if err := validateCmdDefault(t, def); err != nil {
				return fmt.Errorf("compile error: command '%s' parameter '%s': %v", fn.Name, p.Name, err)
			}
		}
	}
	return nil
}

func cmdSpec(fn *ast.FnDecl) string {
	recs := make([]string, 0, len(fn.Params))
	for i, p := range fn.Params {
		t := typeFromName(p.Type)
		def := fn.Defaults[i]
		req := "r"
		defText := ""
		if isSlice(t) {
			req = "o"
		} else if t == TBool && def == nil {
			req = "o"
			defText = "false"
		} else if def != nil {
			req = "o"
			defText = cmdDefaultText(def)
		}
		recs = append(recs, strings.Join([]string{"--" + p.Name, cmdKind(t), req, defText}, cmdFldSep))
	}
	return strings.Join(recs, cmdRecSep)
}

func (c *Compiler) strVal(f *irFn, s string) string {
	name, length := c.addString(s)
	p := f.tmp()
	f.emit(fmt.Sprintf("%s = getelementptr inbounds [%d x i8], [%d x i8]* %s, i64 0, i64 0", p, length, length, name))
	return p
}

func (c *Compiler) genCmdInvoke(f *irFn, cmd *ast.FnDecl, start int64) error {
	if err := validateCmd(cmd); err != nil {
		return err
	}
	namePtr := c.strVal(f, cmd.Name)
	descPtr := c.strVal(f, cmd.Desc)
	specPtr := c.strVal(f, cmdSpec(cmd))
	st := f.tmp()
	f.emit(fmt.Sprintf("%s = call i64 @lum_cli_parse(i64 %d, i8* %s, i8* %s, i8* %s)", st, start, namePtr, descPtr, specPtr))
	isHelp := f.tmp()
	f.emit(fmt.Sprintf("%s = icmp eq i64 %s, 1", isHelp, st))
	helpL := f.label()
	chkL := f.label()
	f.term(fmt.Sprintf("br i1 %s, label %%%s, label %%%s", isHelp, helpL, chkL))
	f.place(helpL)
	f.term("ret i64 0")
	f.place(chkL)
	isRun := f.tmp()
	f.emit(fmt.Sprintf("%s = icmp eq i64 %s, 0", isRun, st))
	runL := f.label()
	errL := f.label()
	f.term(fmt.Sprintf("br i1 %s, label %%%s, label %%%s", isRun, runL, errL))
	f.place(errL)
	f.term("ret i64 2")
	f.place(runL)

	args := make([]string, 0, len(cmd.Params))
	for i, p := range cmd.Params {
		t := typeFromName(p.Type)
		val := ""
		switch {
		case isSlice(t):
			r := f.tmp()
			f.emit(fmt.Sprintf("%s = call i8* @lum_cli_slice(i64 %d)", r, i))
			val = r
		case t == TStr:
			r := f.tmp()
			f.emit(fmt.Sprintf("%s = call i8* @lum_cli_str(i64 %d)", r, i))
			val = r
		case t == TInt || t == TI64:
			r := f.tmp()
			f.emit(fmt.Sprintf("%s = call i64 @lum_cli_int(i64 %d)", r, i))
			val = r
		case t == TFloat:
			r := f.tmp()
			f.emit(fmt.Sprintf("%s = call double @lum_cli_f64(i64 %d)", r, i))
			val = r
		case t == TBool:
			r := f.tmp()
			f.emit(fmt.Sprintf("%s = call i64 @lum_cli_bool(i64 %d)", r, i))
			b := f.tmp()
			f.emit(fmt.Sprintf("%s = icmp ne i64 %s, 0", b, r))
			val = b
		default:
			return fmt.Errorf("compile error: command '%s' has unsupported parameter type %s", cmd.Name, p.Type)
		}
		args = append(args, irType(t)+" "+val)
	}
	res := f.tmp()
	f.emit(fmt.Sprintf("%s = call i64 @%s(%s)", res, mangle(cmd.Name), strings.Join(args, ", ")))
	f.term("ret i64 " + res)
	return nil
}

func (c *Compiler) genCmdMain() (string, error) {
	cmds := c.cmdDecls()
	f := &irFn{ret: TInt}
	if len(cmds) == 1 {
		if err := c.genCmdInvoke(f, cmds[0], 0); err != nil {
			return "", err
		}
	} else {
		var names []string
		var descs []string
		for _, cm := range cmds {
			names = append(names, cm.Name)
			descs = append(descs, cm.Desc)
		}
		namesPtr := c.strVal(f, strings.Join(names, cmdRecSep))
		descsPtr := c.strVal(f, strings.Join(descs, cmdRecSep))
		argc := f.tmp()
		f.emit(fmt.Sprintf("%s = call i64 @lum_cli_argc()", argc))
		isEmpty := f.tmp()
		f.emit(fmt.Sprintf("%s = icmp eq i64 %s, 0", isEmpty, argc))
		emptyL := f.label()
		haveL := f.label()
		f.term(fmt.Sprintf("br i1 %s, label %%%s, label %%%s", isEmpty, emptyL, haveL))
		f.place(emptyL)
		f.emit(fmt.Sprintf("call void @lum_cli_list(i64 %d, i8* %s, i8* %s)", len(cmds), namesPtr, descsPtr))
		f.term("ret i64 0")
		f.place(haveL)
		a0 := f.tmp()
		f.emit(fmt.Sprintf("%s = call i8* @lum_cli_argv(i64 0)", a0))

		for _, flag := range []string{"-h", "--help"} {
			eq := f.tmp()
			f.emit(fmt.Sprintf("%s = call i32 @lum_str_eq(i8* %s, i8* %s)", eq, a0, c.strVal(f, flag)))
			hit := f.tmp()
			f.emit(fmt.Sprintf("%s = icmp ne i32 %s, 0", hit, eq))
			helpL := f.label()
			nextL := f.label()
			f.term(fmt.Sprintf("br i1 %s, label %%%s, label %%%s", hit, helpL, nextL))
			f.place(helpL)
			f.emit(fmt.Sprintf("call void @lum_cli_list(i64 %d, i8* %s, i8* %s)", len(cmds), namesPtr, descsPtr))
			f.term("ret i64 0")
			f.place(nextL)
		}

		for _, cm := range cmds {
			eq := f.tmp()
			f.emit(fmt.Sprintf("%s = call i32 @lum_str_eq(i8* %s, i8* %s)", eq, a0, c.strVal(f, cm.Name)))
			hit := f.tmp()
			f.emit(fmt.Sprintf("%s = icmp ne i32 %s, 0", hit, eq))
			brL := f.label()
			nextL := f.label()
			f.term(fmt.Sprintf("br i1 %s, label %%%s, label %%%s", hit, brL, nextL))
			f.place(brL)
			if err := c.genCmdInvoke(f, cm, 1); err != nil {
				return "", err
			}
			f.place(nextL)
		}

		f.emit(fmt.Sprintf("call void @lum_cli_unknown(i8* %s, i64 %d, i8* %s, i8* %s)", a0, len(cmds), namesPtr, descsPtr))
		f.term("ret i64 2")
	}

	var out strings.Builder
	out.WriteString("define i64 @" + mangle("main") + "() {\n")
	out.WriteString("entry:\n")
	out.WriteString(f.allocaBuf.String())
	out.WriteString(f.buf.String())
	out.WriteString("}\n")
	return out.String(), nil
}
