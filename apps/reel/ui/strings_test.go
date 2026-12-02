package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// The places a string shows to the user: the fields of nodes, options and specs that hold words, and the arguments of the calls that show them. Every word there comes from locales/, so a literal with a letter in one fails TestWordsComeFromLocales.
var (
	wordFields = []string{"Label", "LabelFunc", "Text", "TextFunc", "Title", "TitleFunc", "Content", "ContentFunc", "Tooltip", "Hint", "HintFunc",
		"Placeholder", "PlaceholderFunc", "Description", "DescriptionFunc", "Action", "Button", "Chip", "AccessibilityDescription", "AccessibilityDescriptionFunc"}
	// wordArgs are, for each call, the indexes of its arguments that show to the user.
	wordArgs = map[string][]int{
		"Notify": {0, 1}, "Toast": {0, 1}, "IconBtn": {1, 2}, "Switch": {1}, "SwitchWhen": {1}, "Segmented": {1}, "ToolbarSegmented": {1},
		"setSub": {0}, "settingsRow": {0}, "settingsGroup": {0}, "onbHeading": {0}, "hudTip": {0}, "KeyChip": {0},
		"SetTitle": {1}, "SetTooltip": {0}, "ShowError": {0}, "HintPill": {0},
	}
	// wordsAllowed are literals that show as they are in every language: file formats and codecs.
	wordsAllowed = []string{"MP4", "GIF", "H.264", "HEVC"}
	// keyCalls take a shortcut in NSGo's key syntax ("mod+c") and write it as the platform does.
	keyCalls = []string{"ShortcutText", "KeyLabel"}
	// namesAllowed are package-level names whose strings are not the user's words: a font list and a fault of the build that only a developer meets.
	namesAllowed = []string{"sans", "mono", "errNoStill", "onbModifierNames", "OnboardingKey"}
)

// TestWordsComeFromLocales fails when a user-visible string literal is written in the views or app.go rather than taken from locales/: a literal with a letter in a node's words, in an argument of a call that shows words, or a package-level string with a space.
func TestWordsComeFromLocales(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, filepath.Join("..", "app.go"))
	fset := token.NewFileSet()
	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, lit := range userLiterals(f) {
			s, _ := strconv.Unquote(lit.Value)
			t.Errorf("%s: %q shows to the user; put it in locales/en.yaml and use its function", fset.Position(lit.Pos()), s)
		}
	}
	if checked < 10 {
		t.Fatalf("checked %d files; the test runs from the ui directory", checked)
	}
}

// userLiterals returns the literals in f that show to the user without coming from locales/.
func userLiterals(f *ast.File) []*ast.BasicLit {
	var out []*ast.BasicLit
	add := func(n ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				// A shortcut in NSGo's key syntax, which the platform writes in its own way.
				return !slices.Contains(keyCalls, callName(n))
			case *ast.BasicLit:
				if isWords(n) {
					out = append(out, n)
				}
			}
			return true
		})
	}
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && (g.Tok == token.CONST || g.Tok == token.VAR) {
			for _, spec := range g.Specs {
				v := spec.(*ast.ValueSpec)
				if slices.ContainsFunc(v.Names, func(n *ast.Ident) bool { return slices.Contains(namesAllowed, n.Name) }) {
					continue
				}
				for _, value := range v.Values {
					if lit, ok := value.(*ast.BasicLit); ok && isWords(lit) && strings.Contains(lit.Value, " ") {
						out = append(out, lit)
					}
				}
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok && slices.Contains(wordFields, key.Name) {
				add(n.Value)
			}
		case *ast.CallExpr:
			for _, i := range wordArgs[callName(n)] {
				if i < len(n.Args) {
					add(n.Args[i])
				}
			}
		}
		return true
	})
	return out
}

// callName is the name of the function or method n calls.
func callName(n *ast.CallExpr) string {
	switch fn := n.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	case *ast.IndexExpr:
		if id, ok := fn.X.(*ast.Ident); ok {
			return id.Name
		}
	}
	return ""
}

// isWords reports whether lit is a string with a letter in it that is not one of wordsAllowed.
func isWords(lit *ast.BasicLit) bool {
	if lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil || slices.Contains(wordsAllowed, s) {
		return false
	}
	return strings.ContainsFunc(s, unicode.IsLetter)
}

// TestUserLiteralsFindsWords checks the check: it finds words written in a node, a call that shows them and a package-level string, and leaves test IDs, keys, allowed names and literals without letters alone.
func TestUserLiteralsFindsWords(t *testing.T) {
	src := `package ui
const panelTitle = "Reel quick panel"
const sans = "-apple-system, sans-serif"
func f(cx *core.Scope, n int) {
	_ = core.Text{TestID: "a-b", Content: "Hello"}
	_ = core.View{LabelFunc: func() string { return fmt.Sprintf("%d files", n) }}
	_ = Option[string]{Value: "gif", Label: "GIF"}
	_ = BtnSpec{Text: tr.Save(), Chip: "⏎"}
	c.Notify("Saved", "", nil)
	IconBtn("copy", "Copy “"+name+"”", tr.Copy(), nil, 32, toneOn, nil)
	_ = BtnSpec{Text: tr.Copy(), Chip: ShortcutText(cx, "mod+c")}
	cx.OnKey("escape", nil)
}`
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, lit := range userLiterals(f) {
		s, _ := strconv.Unquote(lit.Value)
		got = append(got, s)
	}
	slices.Sort(got)
	want := []string{"%d files", "Copy “", "Hello", "Reel quick panel", "Saved"}
	if !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}
