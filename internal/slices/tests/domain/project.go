package domain

import (
	"context"
	"path"
	"strings"
)

// ReadProject reads the project from files under features, the feature
// folder, and the first of languages the project is of: its feature files and
// the language's unit-test packages, with no smoke file.
func ReadProject(ctx context.Context, files Files, languages []Language, features string) (Project, error) {
	var p Project
	dir := strings.Trim(path.Clean(features), "/")
	if dir == "." {
		dir = ""
	}
	names, err := files.List(ctx, dir)
	if err != nil {
		return p, err
	}
	for _, name := range names {
		if path.Ext(name) != ".feature" {
			continue
		}
		text, found, err := files.Read(ctx, name)
		if err != nil {
			return p, err
		}
		if found {
			p.Features = append(p.Features, ParseFeature(strings.TrimPrefix(strings.TrimPrefix(name, dir), "/"), text))
		}
	}
	for _, l := range languages {
		packages, applies, err := l.Packages(ctx, files)
		if err != nil {
			return p, err
		}
		if applies {
			p.Packages, p.Language = packages, l.Name()
			break
		}
	}
	return p, nil
}
