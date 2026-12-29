package common

import "strings"

type Project struct {
	Path string
}

// Splits the path into "owner" and "repository". The "repository" is empty if the path has no owner.
func (p *Project) SplitPath() (string, string) {
	owner, repository, _ := strings.Cut(p.Path, "/")
	return owner, repository
}
