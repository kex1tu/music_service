package doccheck

import (
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type markdownPage struct {
	anchors map[string]bool
	links   []string
}

func readMarkdown(source []byte) markdownPage {
	page := markdownPage{anchors: map[string]bool{}}
	used := map[string]int{}
	doc := goldmark.DefaultParser().Parse(text.NewReader(source))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Link:
			page.links = append(page.links, string(n.Destination))
		case *ast.Image:
			page.links = append(page.links, string(n.Destination))
		case *ast.Heading:
			label := string(n.Text(source))
			slug := strings.Map(func(r rune) rune {
				switch {
				case r == ' ':
					return '-'
				case r == '-', r == '_', unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
					return unicode.ToLower(r)
				default:
					return -1
				}
			}, label)
			if used[slug] > 0 {
				suffix := used[slug]
				for page.anchors[slug+"-"+strconv.Itoa(suffix)] {
					suffix++
				}
				page.anchors[slug+"-"+strconv.Itoa(suffix)] = true
			} else {
				page.anchors[slug] = true
			}
			used[slug]++
		}
		return ast.WalkContinue, nil
	})
	return page
}

func TestDocumentation(t *testing.T) {
	root := "../.."
	read := func(path string) []byte {
		t.Helper()
		source, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return source
	}
	files := []string{"README.md", "AGENTS.md", ".github/pull_request_template.md", "scripts/playwright/README.md"}
	for _, dir := range []string{"docs", ".agents/skills"} {
		// Local skills are ignored by Git and may be absent in a CI checkout.
		if dir == ".agents/skills" {
			if _, err := os.Stat(filepath.Join(root, dir)); os.IsNotExist(err) {
				continue
			}
		}
		err := fs.WalkDir(os.DirFS(root), dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && name == "docs/archive" {
				return fs.SkipDir
			}
			if !entry.IsDir() && strings.HasSuffix(name, ".md") {
				files = append(files, name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	definitions := map[string]string{}
	requirementHeading := regexp.MustCompile(`(?m)^## ([A-Z]+-[0-9]+(?:\.[0-9]+)?) — .+`)
	ref := regexp.MustCompile(`\b(?:SYS|DL|LIB|AUD|PLAY|RADAR|SEC|API|OPS|MOB)-[0-9]+(?:\.[0-9]+)?\b`)
	status := regexp.MustCompile("(?m)^Статус: `(accepted|proposed|superseded)`$")
	sources := map[string][]byte{}
	cache := map[string]markdownPage{}
	for _, file := range files {
		source := read(file)
		sources[file] = source
		cache[file] = readMarkdown(source)
		if strings.HasPrefix(file, "docs/") {
			limit := 350
			if filepath.Base(file) == "README.md" {
				limit = 120
			}
			lines := strings.Count(strings.TrimSuffix(string(source), "\n"), "\n") + 1
			if lines > limit {
				t.Errorf("%s: %d lines, maximum %d", file, lines, limit)
			}
		}
		if !strings.HasPrefix(file, "docs/requirements/") {
			continue
		}
		matches := requirementHeading.FindAllSubmatchIndex(source, -1)
		if filepath.Base(file) != "README.md" && filepath.Base(file) != "product.md" && len(matches) == 0 {
			t.Errorf("%s: no requirements", file)
		}
		for i, match := range matches {
			id := string(source[match[2]:match[3]])
			if previous := definitions[id]; previous != "" {
				t.Errorf("%s: duplicate %s, already in %s", file, id, previous)
			}
			definitions[id] = file
			end := len(source)
			if i+1 < len(matches) {
				end = matches[i+1][0]
			}
			body := string(source[match[1]:end])
			if !status.MatchString(body) || !strings.Contains(body, "\n**Приёмка**\n\n1. ") || !strings.Contains(body, "\nИсточник: [") {
				t.Errorf("%s: %s needs status, acceptance criteria and source", file, id)
			}
		}
	}
	for _, file := range files {
		for _, id := range ref.FindAllString(string(sources[file]), -1) {
			if definitions[id] == "" {
				t.Errorf("%s: unknown requirement %s", file, id)
			}
		}
		for _, link := range cache[file].links {
			u, err := url.Parse(link)
			if err != nil {
				t.Errorf("%s: invalid link %s: %v", file, link, err)
				continue
			}
			if u.Scheme != "" || u.Host != "" {
				if u.Scheme == "file" {
					t.Errorf("%s: machine-specific link %s", file, link)
				}
				continue
			}
			target := file
			if u.Path != "" {
				target = filepath.Clean(filepath.Join(filepath.Dir(file), u.Path))
			}
			info, err := fs.Stat(os.DirFS(root), target)
			if err != nil {
				t.Errorf("%s: broken link %s", file, link)
				continue
			}
			if u.Fragment != "" && !info.IsDir() && strings.HasSuffix(target, ".md") {
				page, ok := cache[target]
				if !ok {
					page = readMarkdown(read(target))
					cache[target] = page
				}
				if !page.anchors[u.Fragment] {
					t.Errorf("%s: unknown anchor %s", file, link)
				}
			}
		}
	}

	var rules []struct {
		Paths     []string
		Documents []string
	}
	if err := json.Unmarshal(read("docs/development/docs-map.json"), &rules); err != nil {
		t.Fatal(err)
	}
	changed := strings.Split(os.Getenv("DOCS_CHANGED_PATHS"), "\n")
	for _, rule := range rules {
		for _, name := range append(append([]string{}, rule.Paths...), rule.Documents...) {
			if _, err := fs.Stat(os.DirFS(root), strings.TrimSuffix(name, "/")); err != nil {
				t.Errorf("docs map: %s: %v", name, err)
			}
		}
		for _, file := range changed {
			for _, prefix := range rule.Paths {
				if file == prefix || strings.HasSuffix(prefix, "/") && strings.HasPrefix(file, prefix) {
					t.Logf("review for %s: %s", file, strings.Join(rule.Documents, ", "))
					break
				}
			}
		}
	}
}
