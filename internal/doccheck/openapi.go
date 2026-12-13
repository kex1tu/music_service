package doccheck

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
)

func CheckOpenAPI(root string, router chi.Routes) error {
	dir := filepath.Join(root, "docs", "api", "openapi")
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		path, err := filepath.Abs(uri.Path)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || uri.Scheme != "" || uri.Host != "" || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("OpenAPI reference outside specification: %s", uri)
		}
		return os.ReadFile(path)
	}

	spec, err := loader.LoadFromFile(filepath.Join(dir, "openapi.yaml"))
	if err != nil {
		return err
	}
	if err := spec.Validate(context.Background()); err != nil {
		return err
	}
	actual := map[string]bool{}
	err = chi.Walk(router, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if path != "/" && strings.TrimRight(path, "/") != "/app" && path != "/app/*" && path != "/music-assets/*" {
			actual[method+" "+strings.TrimRight(path, "/")] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	var unexpected []string
	for path, item := range spec.Paths.Map() {
		if route, ok := item.Extensions["x-chi-path"].(string); ok {
			path = route
		}
		if status, ok := item.Extensions["x-contract-status"].(string); ok && strings.EqualFold(strings.TrimSpace(status), "route-only") {
			unexpected = append(unexpected, "route-only: "+path)
		}
		for method, op := range item.Operations() {
			key := method + " " + strings.TrimRight(path, "/")
			if !actual[key] {
				unexpected = append(unexpected, "obsolete: "+key)
			}
			delete(actual, key)
			if op == nil || op.Responses == nil || op.Responses.Len() == 0 {
				unexpected = append(unexpected, "missing responses: "+key)
			}
			if op != nil {
				if status, ok := op.Extensions["x-contract-status"].(string); ok && strings.EqualFold(strings.TrimSpace(status), "route-only") {
					unexpected = append(unexpected, "route-only: "+key)
				}
			}
		}
	}
	for route := range actual {
		unexpected = append(unexpected, "undocumented: "+route)
	}
	slices.Sort(unexpected)
	if len(unexpected) > 0 {
		return fmt.Errorf("route drift:\n%s", strings.Join(unexpected, "\n"))
	}
	return nil
}
