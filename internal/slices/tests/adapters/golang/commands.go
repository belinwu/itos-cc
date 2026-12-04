package golang

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// DefaultScenarios is the command that runs scenarios, as a template: {tags}
// the shell-quoted, comma-joined @IDs, {ids} the IDs without @, separated by
// spaces, {report} the file the Cucumber JSON goes to.
const DefaultScenarios = "go test ./features -godog.tags={tags} -godog.format=cucumber:{report}"

// Key is the language's key in itos-cc.yaml's tests.
func (Language) Key() string { return "go" }

// Suite is the package the scenarios run from, which unit jobs leave out.
func (Language) Suite() string { return "./features" }

// ScenarioTemplate is the default command for scenarios.
func (Language) ScenarioTemplate() string { return DefaultScenarios }

// Scenarios is template with its placeholders given: tags are the godog tags
// that select the job's scenarios, ids the @IDs it runs and report the file
// its command writes.
func (Language) Scenarios(template string, tags, ids []string, report string) string {
	bare := make([]string, len(ids))
	for i, id := range ids {
		bare[i] = strings.TrimPrefix(id, "@")
	}
	return strings.NewReplacer(
		"{tags}", quote(strings.Join(tags, ",")),
		"{ids}", strings.Join(bare, " "),
		"{report}", report,
	).Replace(template)
}

// quote is s as one shell word.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Unit is the go test calls that run tests, chained with &&, a package's
// named tests in one call, a package with no name whole, and a package with
// no name and tests to leave out whole but for them, with -skip.
func (Language) Unit(tests []domain.UnitTest) string {
	var order []string
	names := map[string][]string{}
	whole := map[string]bool{}
	skips := map[string][]string{}
	for _, t := range tests {
		if !slices.Contains(order, t.Package) {
			order = append(order, t.Package)
		}
		switch {
		case t.Name == "" && len(t.Except) > 0:
			skips[t.Package] = t.Except
		case t.Name == "":
			whole[t.Package] = true
		case !slices.Contains(names[t.Package], t.Name):
			names[t.Package] = append(names[t.Package], t.Name)
		}
	}
	var calls []string
	for _, p := range order {
		if whole[p] {
			calls = append(calls, "go test "+p)
			continue
		}
		if len(names[p]) > 0 {
			calls = append(calls, "go test "+p+" -run '^("+strings.Join(names[p], "|")+")$'")
		}
		if len(skips[p]) > 0 {
			calls = append(calls, "go test "+p+" -skip '^("+strings.Join(skips[p], "|")+")$'")
		}
	}
	return strings.Join(calls, " && ")
}

var testName = regexp.MustCompile(`^Test\w*$`)

// Test is a Test trailer's value, a package and a test name: Go's form.
func (Language) Test(value string) (domain.TestRef, bool) {
	fields := strings.Fields(value)
	if len(fields) != 2 || !testName.MatchString(fields[1]) {
		return domain.TestRef{}, false
	}
	pkg, ok := packageOf(fields[0])
	return domain.TestRef{Package: pkg, Name: fields[1]}, ok
}

// packageOf is a go test package argument as a ./ path from the module:
// not an import path, and no pattern with ... in it.
func packageOf(arg string) (string, bool) {
	if arg != "." && !strings.HasPrefix(arg, "./") || strings.Contains(arg, "...") {
		return "", false
	}
	if clean := path.Clean(arg); clean != "." {
		return "./" + clean, true
	}
	return ".", true
}

var goTest = regexp.MustCompile(`\bgo\s+test\b`)

// Read is what a line of a Done when section names: the go test commands in
// it, read with a shell parser, inside env, sh -c and sh -ec, after ;, && and
// || and commas, inside $(...) and with redirections. A package with -run
// gives unit tests, one with no -run the package whole, and -godog.tags or
// -scenarios scenario IDs. Unread counts the commands it names and cannot
// read: one with a pattern for -run it cannot take apart, a package pattern,
// a godog flag with no ID in it, or text a shell cannot parse.
func (Language) Read(line string) domain.Mentions {
	var m domain.Mentions
	text := strings.TrimSpace(strings.ReplaceAll(line, "`", " "))
	text = strings.TrimSpace(strings.TrimLeft(text, "-*+"))
	text = strings.TrimSpace(strings.TrimPrefix(text, "$ "))
	for _, piece := range splitCommas(text) {
		piece = withoutFullStop(strings.TrimSpace(piece))
		mentioned := len(goTest.FindAllString(piece, -1))
		if mentioned == 0 {
			continue
		}
		found := 0
		if file, err := syntax.NewParser().Parse(strings.NewReader(piece), ""); err == nil {
			found = walk(file, &m, 0)
		}
		m.Unread += max(mentioned-found, 0)
	}
	return m
}

// withoutFullStop is piece without the full stop that ends a sentence, not
// the dot of a path or of ... .
func withoutFullStop(piece string) string {
	if len(piece) > 1 && piece[len(piece)-1] == '.' && !strings.ContainsRune(" ./", rune(piece[len(piece)-2])) {
		return piece[:len(piece)-1]
	}
	return piece
}

// splitCommas cuts text at each comma outside quotes and parentheses that is
// followed by a space or ends it.
func splitCommas(text string) []string {
	var pieces []string
	var quote rune
	depth, start := 0, 0
	runes := []rune(text)
	for i, r := range runes {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == '(':
			depth++
		case r == ')':
			depth = max(depth-1, 0)
		case r == ',' && depth == 0 && (i+1 == len(runes) || runes[i+1] == ' ' || runes[i+1] == '\t'):
			pieces = append(pieces, string(runes[start:i]))
			start = i + 1
		}
	}
	return append(pieces, string(runes[start:]))
}

// walk finds the go test calls of a parsed file, inside $(...) and sh -c
// scripts too, adds what they name to m and returns how many it read.
func walk(file *syntax.File, m *domain.Mentions, depth int) int {
	found := 0
	syntax.Walk(file, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if !ok {
			return true
		}
		words := make([]string, len(call.Args))
		known := make([]bool, len(call.Args))
		for i, w := range call.Args {
			words[i], known[i] = literal(w)
		}
		if script, ok := shellScript(words, known); ok && depth < 3 {
			if inner, err := syntax.NewParser().Parse(strings.NewReader(script), ""); err == nil {
				found += walk(inner, m, depth+1)
			}
			return true
		}
		for i := 0; i+1 < len(words); i++ {
			if words[i] == "go" && words[i+1] == "test" {
				if goTestCall(words[i+2:], known[i+2:], m) {
					found++
				}
				break
			}
		}
		return true
	})
	return found
}

// shellScript is the script of sh -c or bash -ec: its words after the flag.
func shellScript(words []string, known []bool) (string, bool) {
	if len(words) < 3 || (words[0] != "sh" && words[0] != "bash") {
		return "", false
	}
	for i := 1; i+1 < len(words); i++ {
		if strings.HasPrefix(words[i], "-") && strings.HasSuffix(words[i], "c") && known[i+1] {
			return words[i+1], true
		}
	}
	return "", false
}

// literal is a word's text when it holds no expansion.
func literal(w *syntax.Word) (string, bool) {
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				lit, ok := inner.(*syntax.Lit)
				if !ok {
					return "", false
				}
				b.WriteString(lit.Value)
			}
		default:
			return "", false
		}
	}
	return b.String(), true
}

// valueFlags are go test's flags that take the next word as their value.
var valueFlags = map[string]bool{
	"run": true, "skip": true, "count": true, "tags": true, "timeout": true, "bench": true, "benchtime": true,
	"cpu": true, "parallel": true, "p": true, "coverprofile": true, "covermode": true, "coverpkg": true,
	"o": true, "exec": true, "ldflags": true, "gcflags": true, "mod": true, "vet": true, "shuffle": true,
	"godog.tags": true, "godog.format": true, "scenarios": true, "godog.concurrency": true, "godog.paths": true,
	"outputdir": true, "fuzz": true, "fuzztime": true, "list": true, "C": true, "modfile": true, "overlay": true,
}

// goTestCall reads the arguments of a go test call into m, true when it
// could read them whole.
func goTestCall(args []string, known []bool, m *domain.Mentions) bool {
	var packages, names, ids []string
	godog, ok := false, true
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !known[i] {
			ok = false
			continue
		}
		if arg == "-args" || arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			packages = append(packages, arg)
			continue
		}
		flag, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if !hasValue && valueFlags[flag] && i+1 < len(args) {
			i++
			if !known[i] {
				ok = false
				continue
			}
			value = args[i]
		}
		switch flag {
		case "run":
			parsed, readable := runNames(value)
			ok = ok && readable
			names = append(names, parsed...)
		case "godog.tags", "scenarios":
			godog = true
			found := domain.IDsIn(value)
			ok = ok && len(found) > 0
			ids = append(ids, found...)
		}
	}
	if !ok {
		return false
	}
	if len(packages) == 0 {
		packages = []string{"."}
	}
	for _, arg := range packages {
		pkg, readable := packageOf(arg)
		if !readable {
			return false
		}
		if godog {
			continue
		}
		if len(names) == 0 {
			m.Tests = append(m.Tests, domain.TestRef{Package: pkg})
		}
		for _, name := range names {
			m.Tests = append(m.Tests, domain.TestRef{Package: pkg, Name: name})
		}
	}
	m.IDs = append(m.IDs, ids...)
	return true
}

// runNames are the test names a -run pattern selects, when it is only
// names: Test names alone, joined by |, in a group or anchored, a subtest's
// path cut to its test.
func runNames(pattern string) ([]string, bool) {
	pattern = strings.TrimSuffix(strings.TrimPrefix(pattern, "^"), "$")
	if strings.HasPrefix(pattern, "(") && strings.HasSuffix(pattern, ")") {
		pattern = pattern[1 : len(pattern)-1]
	}
	var names []string
	for _, part := range strings.Split(pattern, "|") {
		name, _, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(part, "^"), "$"), "/")
		if !testName.MatchString(name) {
			return nil, false
		}
		names = append(names, name)
	}
	return names, true
}
