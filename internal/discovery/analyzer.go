package discovery

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/repository"
)

type Analyzer struct{}

func NewAnalyzer() *Analyzer { return &Analyzer{} }

func (a *Analyzer) Analyze(root string) (Analysis, error) {
	return a.AnalyzeWithRules(root, nil)
}

func (a *Analyzer) AnalyzeWithRules(root string, rules *domain.ComponentRules) (Analysis, error) {
	files, err := repository.EvidenceFiles(root)
	if err != nil {
		return Analysis{}, err
	}
	repoFP, err := repository.FingerprintEvidence(root, files)
	if err != nil {
		return Analysis{}, err
	}
	analysis := Analysis{Evidence: files}
	analysis.Repository = domain.Repository{Root: root, Fingerprint: repoFP}

	components, diagnostics, err := discoverComponents(root, files)
	if err != nil {
		return Analysis{}, err
	}
	components = filterComponents(components, rules)
	analysis.Components = components
	analysis.Diagnostics = append(analysis.Diagnostics, diagnostics...)
	for _, c := range components {
		analysis.Repository.Components = append(analysis.Repository.Components, c.Domain)
	}
	analysis.Candidates = append(analysis.Candidates, componentCandidates(root, components)...)

	ciCandidates, ciDiagnostics := actionCandidates(root, files, components)
	analysis.Candidates = append(analysis.Candidates, ciCandidates...)
	analysis.Diagnostics = append(analysis.Diagnostics, ciDiagnostics...)
	analysis.Candidates = append(analysis.Candidates, withCIFallbacks(taskRunnerCandidates(root, files, components))...)
	analysis.Candidates = append(analysis.Candidates, withCIFallbacks(documentationCandidates(root, files, components))...)

	sort.Slice(analysis.Repository.Components, func(i, j int) bool {
		return analysis.Repository.Components[i].ID < analysis.Repository.Components[j].ID
	})
	sort.Slice(analysis.Candidates, func(i, j int) bool {
		a, b := analysis.Candidates[i], analysis.Candidates[j]
		if a.Capability != b.Capability {
			return a.Capability < b.Capability
		}
		if a.Component != b.Component {
			return a.Component < b.Component
		}
		if a.Environment != b.Environment {
			return a.Environment < b.Environment
		}
		if a.Authority != b.Authority {
			return a.Authority < b.Authority
		}
		return strings.Join(a.Resolution.Command.Vector(), "\x00") < strings.Join(b.Resolution.Command.Vector(), "\x00")
	})
	return analysis, nil
}

func filterComponents(components []Component, rules *domain.ComponentRules) []Component {
	if rules == nil || (len(rules.Include) == 0 && len(rules.Exclude) == 0) {
		return components
	}
	var out []Component
	for _, c := range components {
		path := strings.TrimPrefix(filepath.ToSlash(c.Domain.Path), "./")
		if path == "" {
			path = "."
		}
		included := len(rules.Include) == 0 || matchesComponentRule(path, rules.Include)
		excluded := matchesComponentRule(path, rules.Exclude)
		if included && !excluded {
			out = append(out, c)
		}
	}
	return out
}

func matchesComponentRule(componentPath string, patterns []string) bool {
	for _, raw := range patterns {
		pattern := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(raw)), "./")
		if pattern == "" {
			continue
		}
		if pattern == "." && componentPath == "." {
			return true
		}
		if strings.HasSuffix(pattern, "/**") {
			prefix := strings.TrimSuffix(pattern, "/**")
			if componentPath == prefix || strings.HasPrefix(componentPath, prefix+"/") {
				return true
			}
			continue
		}
		if strings.HasSuffix(pattern, "/*") {
			prefix := strings.TrimSuffix(pattern, "/*") + "/"
			rest := strings.TrimPrefix(componentPath, prefix)
			if strings.HasPrefix(componentPath, prefix) && rest != "" && !strings.Contains(rest, "/") {
				return true
			}
			continue
		}
		if ok, _ := filepath.Match(filepath.FromSlash(pattern), filepath.FromSlash(componentPath)); ok {
			return true
		}
	}
	return false
}

func discoverComponents(root string, files []string) ([]Component, []string, error) {
	var result []Component
	var diagnostics []string
	workspacePatternsByRoot := map[string][]string{}

	// Collect declared Node workspace boundaries before discovering components.
	// Once an ancestor declares workspaces, nested package manifests outside
	// those patterns are not independent repository components.
	for _, rel := range files {
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "" {
			dir = "."
		}
		switch filepath.Base(rel) {
		case "pnpm-workspace.yaml":
			patterns, err := readPnpmWorkspace(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				diagnostics = append(diagnostics, fmt.Sprintf("%s: %v", rel, err))
				continue
			}
			workspacePatternsByRoot[dir] = appendUnique(workspacePatternsByRoot[dir], patterns...)
		case "package.json":
			pkg, err := readPackageJSON(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				continue // the normal discovery pass reports malformed manifests
			}
			patterns := workspacePatterns(root, pkg)
			if len(patterns) > 0 {
				workspacePatternsByRoot[dir] = appendUnique(workspacePatternsByRoot[dir], patterns...)
			}
		}
	}

	usedIDs := map[string]bool{}
	nextSuffix := map[string]int{}
	for _, rel := range files {
		base := filepath.Base(rel)
		if base != "package.json" && base != "pyproject.toml" {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "" {
			dir = "."
		}
		if base == "package.json" && !workspaceAllowsComponent(dir, workspacePatternsByRoot) {
			continue
		}

		component := Component{Manifest: rel, Scripts: map[string]string{}, Configs: map[string]bool{}, ConfigEvidence: map[string]domain.Evidence{}}
		component.Domain.Path = dir
		var id string
		if base == "package.json" {
			pkg, err := readPackageJSON(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				diagnostics = append(diagnostics, fmt.Sprintf("%s: %v", rel, err))
				continue
			}
			id = strings.TrimSpace(pkg.Name)
			component.PackageName = id
			component.Scripts = pkg.Scripts
			component.Domain.Ecosystem = "node"
			component.Domain.PackageManager = detectNodePackageManager(root, dir, pkg.PackageManager)
			if _, ok := workspacePatternsByRoot[dir]; ok {
				component.WorkspaceRoot = dir
			}
			for dep := range pkg.Deps {
				component.Domain.Dependencies = append(component.Domain.Dependencies, dep)
			}
			for dep := range pkg.DevDeps {
				component.Domain.Dependencies = append(component.Domain.Dependencies, dep)
			}
			sort.Strings(component.Domain.Dependencies)
		} else {
			info, err := readPyproject(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				diagnostics = append(diagnostics, fmt.Sprintf("%s: %v", rel, err))
				continue
			}
			id = strings.TrimSpace(info.Name)
			component.Domain.Ecosystem = "python"
			component.Domain.PackageManager = detectPythonPackageManager(root, dir)
			component.Configs = info.Sections
			component.Configs["build-system"] = info.BuildSystem
		}
		if id == "" {
			if dir == "." {
				id = filepath.Base(root)
			} else {
				id = filepath.Base(filepath.FromSlash(dir))
			}
		}
		id = uniqueComponentID(id, usedIDs, nextSuffix)
		component.Domain.ID = id
		evidence, err := repository.Evidence(root, rel, "component manifest")
		if err == nil {
			component.Evidence = append(component.Evidence, evidence)
			component.ConfigEvidence[filepath.Base(rel)] = evidence
		}
		for _, evidenceRel := range files {
			if filepath.ToSlash(filepath.Dir(evidenceRel)) != dir || evidenceRel == rel {
				continue
			}
			baseName := filepath.Base(evidenceRel)
			if !isComponentConfig(baseName) {
				continue
			}
			component.Configs[baseName] = true
			if ev, evErr := repository.Evidence(root, evidenceRel, "component configuration"); evErr == nil {
				component.ConfigEvidence[baseName] = ev
			}
		}
		result = append(result, component)
	}

	// Keep workspace aggregators as root-scoped components: repository-root CI
	// and task-runner commands are real operations and must remain resolvable.
	sort.Slice(result, func(i, j int) bool {
		if result[i].Domain.Path != result[j].Domain.Path {
			return result[i].Domain.Path < result[j].Domain.Path
		}
		return result[i].Domain.ID < result[j].Domain.ID
	})
	return result, diagnostics, nil
}

func appendUnique(existing []string, values ...string) []string {
	seen := map[string]bool{}
	for _, value := range existing {
		seen[value] = true
	}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			existing = append(existing, value)
			seen[value] = true
		}
	}
	return existing
}

func uniqueComponentID(base string, used map[string]bool, nextSuffix map[string]int) string {
	if !used[base] {
		used[base] = true
		if nextSuffix[base] < 2 {
			nextSuffix[base] = 2
		}
		return base
	}
	for suffix := nextSuffix[base]; ; suffix++ {
		candidate := fmt.Sprintf("%s-%d", base, suffix)
		nextSuffix[base] = suffix + 1
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

func workspaceAllowsComponent(dir string, roots map[string][]string) bool {
	bestRoot := ""
	bestDepth := -1
	for root := range roots {
		// A directory that declares its own workspace is still subject to any
		// enclosing workspace declaration. Otherwise an undeclared nested
		// package could opt itself back in simply by declaring workspaces.
		if dir == root {
			continue
		}
		if !pathWithinSlash(root, dir) {
			continue
		}
		depth := strings.Count(root, "/")
		if root == "." {
			depth = 0
		}
		if depth > bestDepth {
			bestRoot, bestDepth = root, depth
		}
	}
	if bestRoot == "" {
		return true
	}
	rel := strings.TrimPrefix(dir, bestRoot)
	rel = strings.TrimPrefix(rel, "/")
	if bestRoot == "." {
		rel = strings.TrimPrefix(dir, "./")
	}
	if !matchesAnyWorkspace(rel, roots[bestRoot]) {
		return false
	}
	// A nested workspace root is valid only if that workspace root is itself
	// a declared member of its enclosing workspace. This prevents an excluded
	// subtree from re-entering discovery through its own workspace declaration.
	return workspaceAllowsComponent(bestRoot, roots)
}

func pathWithinSlash(parent, child string) bool {
	if parent == "." {
		return child != "."
	}
	return strings.HasPrefix(child, strings.TrimSuffix(parent, "/")+"/")
}

func isComponentConfig(name string) bool {
	switch name {
	case "pytest.ini", "tox.ini", "mypy.ini", "pyrightconfig.json", "ruff.toml", ".ruff.toml",
		"tsconfig.json", "eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", ".eslintrc", ".eslintrc.json",
		"vitest.config.ts", "vitest.config.js", "jest.config.js", "jest.config.ts":
		return true
	default:
		return false
	}
}

func candidateEvidence(c Component, names ...string) []domain.Evidence {
	seen := map[string]bool{}
	var out []domain.Evidence
	for _, name := range names {
		if ev, ok := c.ConfigEvidence[name]; ok && !seen[ev.Path] {
			out = append(out, ev)
			seen[ev.Path] = true
		}
	}
	if len(out) == 0 {
		return append([]domain.Evidence(nil), c.Evidence...)
	}
	return out
}

func detectNodePackageManager(root, dir, declared string) string {
	if manager, present := normalizeDeclaredNodePackageManager(declared); present {
		return manager
	}
	// Workspace members inherit the nearest ancestor packageManager declaration.
	// This is important for Yarn/Bun repositories that do not place a lockfile
	// beside every member: unsupported managers must never fall through to npm.
	for current := parentSlash(dir); ; current = parentSlash(current) {
		path := root
		if current != "." {
			path = filepath.Join(root, filepath.FromSlash(current))
		}
		data, err := os.ReadFile(filepath.Join(path, "package.json"))
		if err == nil {
			var metadata struct {
				PackageManager string `json:"packageManager"`
			}
			if json.Unmarshal(data, &metadata) == nil {
				if manager, present := normalizeDeclaredNodePackageManager(metadata.PackageManager); present {
					return manager
				}
			}
		}
		if current == "." {
			break
		}
	}
	for current := dir; ; current = parentSlash(current) {
		if fileExists(root, current, "pnpm-lock.yaml") || fileExists(root, current, "pnpm-workspace.yaml") {
			return "pnpm"
		}
		if fileExists(root, current, "yarn.lock") || fileExists(root, current, "bun.lock") || fileExists(root, current, "bun.lockb") {
			return ""
		}
		if fileExists(root, current, "package-lock.json") || fileExists(root, current, "npm-shrinkwrap.json") {
			return "npm"
		}
		if current == "." {
			break
		}
	}
	// A package.json with no package-manager evidence retains npm convention for
	// backward compatibility. Any explicit unsupported manager returns above.
	return "npm"
}

func normalizeDeclaredNodePackageManager(declared string) (string, bool) {
	declared = strings.TrimSpace(strings.ToLower(declared))
	if declared == "" {
		return "", false
	}
	name := declared
	if before, _, ok := strings.Cut(name, "@"); ok {
		name = before
	}
	switch name {
	case "npm", "pnpm":
		return name, true
	default:
		return "", true
	}
}

func detectPythonPackageManager(root, dir string) string {
	if fileExists(root, dir, "uv.lock") {
		return "uv"
	}
	if fileExists(root, dir, "poetry.lock") {
		return "poetry"
	}
	return ""
}

func parentSlash(dir string) string {
	if dir == "." {
		return "."
	}
	p := filepath.ToSlash(filepath.Dir(filepath.FromSlash(dir)))
	if p == "" {
		return "."
	}
	return p
}

func fileExists(root, dir, name string) bool {
	p := root
	if dir != "." {
		p = filepath.Join(root, filepath.FromSlash(dir))
	}
	_, err := os.Stat(filepath.Join(p, name))
	return err == nil
}

func componentCandidates(root string, components []Component) []Candidate {
	var out []Candidate
	for _, c := range components {
		if c.Domain.Ecosystem == "node" {
			out = append(out, withCIFallbacks(nodeCandidates(c))...)
		}
		if c.Domain.Ecosystem == "python" {
			out = append(out, withCIFallbacks(pythonCandidates(c))...)
		}
	}
	return out
}

func withCIFallbacks(in []Candidate) []Candidate {
	out := append([]Candidate(nil), in...)
	for _, c := range in {
		if c.Environment != domain.EnvironmentLocal || c.Capability == domain.CapabilityDepsInstall {
			continue
		}
		copy := c
		copy.Environment = domain.EnvironmentCI
		copy.Reason += "; repository-defined fallback when no higher-authority CI command exists"
		out = append(out, copy)
	}
	return out
}

func defaultEffects(id domain.CapabilityID) domain.DeclaredEffects {
	e := domain.DeclaredEffects{Filesystem: domain.FilesystemEffects{Read: []string{"."}}, Network: domain.NetworkEffects{Access: false}, SpawnProcesses: true}
	switch id {
	case domain.CapabilityDepsInstall:
		e.Filesystem.Write = []string{"dependency directories", "package-manager caches", "lockfiles (tool-dependent)"}
		e.Network.Access = true
	case domain.CapabilityTestAll, domain.CapabilityTestFocused:
		e.Filesystem.Write = []string{"test caches", "coverage output (tool-dependent)"}
	case domain.CapabilityLint, domain.CapabilityTypecheck:
		e.Filesystem.Write = []string{"tool caches (tool-dependent)"}
	case domain.CapabilityBuild:
		e.Filesystem.Write = []string{"build artifacts"}
	}
	return e
}

func defaultExecution(id domain.CapabilityID) domain.ExecutionPolicy {
	mode := domain.ExecutionApprovalRequired
	if id == domain.CapabilityDepsInstall {
		mode = domain.ExecutionApprovalRequired
	}
	return domain.ExecutionPolicy{Mode: mode, Backend: "local", TimeoutSeconds: 120}
}

func nodeCandidates(c Component) []Candidate {
	pm := c.Domain.PackageManager
	if pm != "npm" && pm != "pnpm" {
		return nil
	}
	cwd := c.Domain.Path
	ev := c.Evidence
	var out []Candidate
	installLocal := domain.Command{Executable: pm, Arguments: []string{"install"}}
	installCI := installLocal
	if pm == "npm" {
		installCI = domain.Command{Executable: "npm", Arguments: []string{"ci"}}
	}
	if pm == "pnpm" {
		installCI = domain.Command{Executable: "pnpm", Arguments: []string{"install", "--frozen-lockfile"}}
	}
	for _, pair := range []struct {
		env domain.EnvironmentID
		cmd domain.Command
	}{{domain.EnvironmentLocal, installLocal}, {domain.EnvironmentCI, installCI}} {
		out = append(out, Candidate{Capability: domain.CapabilityDepsInstall, Component: c.Domain.ID, Environment: pair.env, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: pair.cmd}, Authority: domain.AuthorityConvention, Evidence: ev, Reason: pm + " package manager detected", Effects: defaultEffects(domain.CapabilityDepsInstall), Execution: defaultExecution(domain.CapabilityDepsInstall)})
	}
	mapping := map[domain.CapabilityID][]string{
		domain.CapabilityTestAll:   {"test"},
		domain.CapabilityLint:      {"lint"},
		domain.CapabilityTypecheck: {"typecheck", "type-check", "check:types"},
		domain.CapabilityBuild:     {"build"},
	}
	for capID, names := range mapping {
		for _, name := range names {
			if _, ok := c.Scripts[name]; !ok {
				continue
			}
			cmd := scriptCommand(pm, name)
			out = append(out, Candidate{Capability: capID, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: cmd}, Authority: domain.AuthorityPackageScript, Evidence: ev, Reason: fmt.Sprintf("package script %q is defined", name), Effects: defaultEffects(capID), Execution: defaultExecution(capID)})
		}
	}
	if script, ok := c.Scripts["test"]; ok && (strings.Contains(script, "jest") || strings.Contains(script, "vitest")) {
		cmd := scriptCommand(pm, "test")
		cmd.Arguments = append(cmd.Arguments, "--", "{{testPath}}")
		out = append(out, Candidate{Capability: domain.CapabilityTestFocused, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: cmd}, Authority: domain.AuthorityPackageScript, Evidence: ev, Reason: "test script uses a focused-test-capable runner", Inputs: map[string]domain.CapabilityInput{"testPath": {Type: "path", Required: true, Description: "test file or test path"}}, Effects: defaultEffects(domain.CapabilityTestFocused), Execution: defaultExecution(domain.CapabilityTestFocused)})
	}

	// Explicit checked-in tool configuration is a lower-authority fallback when
	// package scripts do not define the operation. This keeps SkillWire useful
	// without inventing project-specific scripts.
	if _, hasTest := c.Scripts["test"]; !hasTest {
		if tool, evidence := configuredNodeTestRunner(c); tool != "" {
			cmd := nodeToolCommand(pm, tool, nodeTestAllArgs(tool)...)
			out = append(out,
				Candidate{Capability: domain.CapabilityTestAll, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: cmd}, Authority: domain.AuthorityBuildConfig, Evidence: evidence, Reason: tool + " configuration detected", Effects: defaultEffects(domain.CapabilityTestAll), Execution: defaultExecution(domain.CapabilityTestAll)},
				Candidate{Capability: domain.CapabilityTestFocused, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: nodeToolCommand(pm, tool, nodeTestFocusedArgs(tool)...)}, Authority: domain.AuthorityBuildConfig, Evidence: evidence, Reason: tool + " supports focused test paths", Inputs: map[string]domain.CapabilityInput{"testPath": {Type: "path", Required: true, Description: "test file or test path"}}, Effects: defaultEffects(domain.CapabilityTestFocused), Execution: defaultExecution(domain.CapabilityTestFocused)},
			)
		}
	}
	if _, hasLint := c.Scripts["lint"]; !hasLint && hasNodeTool(c, "eslint") && hasAnyConfig(c, "eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", ".eslintrc", ".eslintrc.json") {
		out = append(out, Candidate{Capability: domain.CapabilityLint, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: nodeToolCommand(pm, "eslint", ".")}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", ".eslintrc", ".eslintrc.json"), Reason: "ESLint configuration detected", Effects: defaultEffects(domain.CapabilityLint), Execution: defaultExecution(domain.CapabilityLint)})
	}
	if !hasAnyScript(c, "typecheck", "type-check", "check:types") && hasAnyConfig(c, "tsconfig.json") && hasNodeTool(c, "typescript") {
		out = append(out, Candidate{Capability: domain.CapabilityTypecheck, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: nodeToolCommand(pm, "tsc", "--noEmit")}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "tsconfig.json"), Reason: "TypeScript configuration detected", Effects: defaultEffects(domain.CapabilityTypecheck), Execution: defaultExecution(domain.CapabilityTypecheck)})
	}
	return out
}

func nodeTestAllArgs(tool string) []string {
	if tool == "vitest" {
		return []string{"run"}
	}
	return nil
}

func nodeTestFocusedArgs(tool string) []string {
	if tool == "vitest" {
		return []string{"run", "{{testPath}}"}
	}
	return []string{"{{testPath}}"}
}

func nodeToolCommand(pm, tool string, args ...string) domain.Command {
	if pm == "pnpm" {
		return domain.Command{Executable: "pnpm", Arguments: append([]string{"exec", tool}, args...)}
	}
	return domain.Command{Executable: "npm", Arguments: append([]string{"exec", "--", tool}, args...)}
}

func hasNodeTool(c Component, name string) bool {
	for _, dep := range c.Domain.Dependencies {
		if dep == name || strings.HasSuffix(dep, "/"+name) {
			return true
		}
	}
	return false
}

func hasAnyScript(c Component, names ...string) bool {
	for _, name := range names {
		if _, ok := c.Scripts[name]; ok {
			return true
		}
	}
	return false
}

func configuredNodeTestRunner(c Component) (string, []domain.Evidence) {
	if hasNodeTool(c, "vitest") && hasAnyConfig(c, "vitest.config.ts", "vitest.config.js") {
		return "vitest", candidateEvidence(c, "vitest.config.ts", "vitest.config.js")
	}
	if hasNodeTool(c, "jest") && hasAnyConfig(c, "jest.config.js", "jest.config.ts") {
		return "jest", candidateEvidence(c, "jest.config.js", "jest.config.ts")
	}
	return "", nil
}

func scriptCommand(pm, script string) domain.Command {
	if pm == "npm" {
		if script == "test" {
			return domain.Command{Executable: "npm", Arguments: []string{"test"}}
		}
		return domain.Command{Executable: "npm", Arguments: []string{"run", script}}
	}
	return domain.Command{Executable: pm, Arguments: []string{script}}
}

func pythonCandidates(c Component) []Candidate {
	var out []Candidate
	pm := c.Domain.PackageManager
	cwd := c.Domain.Path
	ev := c.Evidence
	var prefix []string
	var install *domain.Command
	switch pm {
	case "uv":
		prefix = []string{"run"}
		cmd := domain.Command{Executable: "uv", Arguments: []string{"sync"}}
		install = &cmd
	case "poetry":
		prefix = []string{"run"}
		cmd := domain.Command{Executable: "poetry", Arguments: []string{"install"}}
		install = &cmd
	default:
		prefix = nil
	}
	if install != nil {
		for _, env := range []domain.EnvironmentID{domain.EnvironmentLocal, domain.EnvironmentCI} {
			out = append(out, Candidate{Capability: domain.CapabilityDepsInstall, Component: c.Domain.ID, Environment: env, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: *install}, Authority: domain.AuthorityConvention, Evidence: ev, Reason: pm + " Python environment detected", Effects: defaultEffects(domain.CapabilityDepsInstall), Execution: defaultExecution(domain.CapabilityDepsInstall)})
		}
	}
	makeCmd := func(tool string, args ...string) domain.Command {
		if pm == "uv" {
			return domain.Command{Executable: "uv", Arguments: append(append([]string{}, prefix...), append([]string{tool}, args...)...)}
		}
		if pm == "poetry" {
			return domain.Command{Executable: "poetry", Arguments: append(append([]string{}, prefix...), append([]string{tool}, args...)...)}
		}
		return domain.Command{Executable: tool, Arguments: args}
	}
	if hasAnyConfig(c, "tool.pytest", "tool.pytest.ini_options", "pytest.ini", "tox.ini") {
		out = append(out,
			Candidate{Capability: domain.CapabilityTestAll, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: makeCmd("pytest")}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "pyproject.toml", "pytest.ini", "tox.ini"), Reason: "pytest configuration detected", Effects: defaultEffects(domain.CapabilityTestAll), Execution: defaultExecution(domain.CapabilityTestAll)},
			Candidate{Capability: domain.CapabilityTestFocused, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: makeCmd("pytest", "{{testPath}}")}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "pyproject.toml", "pytest.ini", "tox.ini"), Reason: "pytest accepts focused test paths", Inputs: map[string]domain.CapabilityInput{"testPath": {Type: "path", Required: true, Description: "test file or node id"}}, Effects: defaultEffects(domain.CapabilityTestFocused), Execution: defaultExecution(domain.CapabilityTestFocused)},
		)
	}
	if hasAnyConfig(c, "tool.ruff", "tool.ruff.lint", "ruff.toml", ".ruff.toml") {
		out = append(out, Candidate{Capability: domain.CapabilityLint, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: makeCmd("ruff", "check", ".")}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "pyproject.toml", "ruff.toml", ".ruff.toml"), Reason: "Ruff configuration detected", Effects: defaultEffects(domain.CapabilityLint), Execution: defaultExecution(domain.CapabilityLint)})
	}
	if hasAnyConfig(c, "tool.mypy", "mypy.ini") {
		out = append(out, Candidate{Capability: domain.CapabilityTypecheck, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: makeCmd("mypy", ".")}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "pyproject.toml", "mypy.ini"), Reason: "mypy configuration detected", Effects: defaultEffects(domain.CapabilityTypecheck), Execution: defaultExecution(domain.CapabilityTypecheck)})
	} else if hasAnyConfig(c, "tool.pyright", "pyrightconfig.json") {
		out = append(out, Candidate{Capability: domain.CapabilityTypecheck, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: makeCmd("pyright")}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "pyproject.toml", "pyrightconfig.json"), Reason: "pyright configuration detected", Effects: defaultEffects(domain.CapabilityTypecheck), Execution: defaultExecution(domain.CapabilityTypecheck)})
	}
	if c.Configs["build-system"] && (pm == "uv" || pm == "poetry") {
		var cmd domain.Command
		if pm == "uv" {
			cmd = domain.Command{Executable: "uv", Arguments: []string{"build"}}
		} else {
			cmd = domain.Command{Executable: "poetry", Arguments: []string{"build"}}
		}
		out = append(out, Candidate{Capability: domain.CapabilityBuild, Component: c.Domain.ID, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: cmd}, Authority: domain.AuthorityBuildConfig, Evidence: candidateEvidence(c, "pyproject.toml"), Reason: "Python build-system configuration detected with supported package manager", Effects: defaultEffects(domain.CapabilityBuild), Execution: defaultExecution(domain.CapabilityBuild)})
	}
	return out
}

func hasAnyConfig(c Component, prefixes ...string) bool {
	for section := range c.Configs {
		for _, p := range prefixes {
			if section == p || strings.HasPrefix(section, p+".") {
				return true
			}
		}
	}
	return false
}

func actionCandidates(root string, files []string, components []Component) ([]Candidate, []string) {
	var out []Candidate
	var diagnostics []string
	for _, rel := range files {
		if !strings.HasPrefix(rel, ".github/workflows/") {
			continue
		}
		steps, err := parseGitHubActions(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			diagnostics = append(diagnostics, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		ev, err := repository.Evidence(root, rel, "active GitHub Actions workflow")
		if err != nil {
			continue
		}
		for _, step := range steps {
			vector, err := ParseSimpleCommand(step.Run)
			if err != nil {
				diagnostics = append(diagnostics, fmt.Sprintf("%s:%d: %v", rel, step.SourceLine, err))
				continue
			}
			capID, ok := classifyCommand(vector)
			if !ok {
				continue
			}
			component, cwd := matchComponent(vector, step.WorkingDirectory, components)
			if component == "" {
				continue
			}
			out = append(out, Candidate{Capability: capID, Component: component, Environment: domain.EnvironmentCI, Resolution: domain.ResolvedCommand{WorkingDirectory: cwd, Command: domain.Command{Executable: vector[0], Arguments: vector[1:]}}, Authority: domain.AuthorityActiveCIWorkflow, Evidence: []domain.Evidence{ev}, Reason: fmt.Sprintf("active CI workflow %s line %d", rel, step.SourceLine), Effects: defaultEffects(capID), Execution: defaultExecution(capID)})
		}
	}
	return out, diagnostics
}

func classifyCommand(v []string) (domain.CapabilityID, bool) {
	if len(v) == 0 {
		return "", false
	}
	lower := make([]string, len(v))
	for i, value := range v {
		lower[i] = strings.ToLower(value)
	}

	if manager, script, ok := nodePackageScript(lower); ok {
		_ = manager
		switch {
		case script == "test" || strings.HasPrefix(script, "test:"):
			return domain.CapabilityTestAll, true
		case script == "lint" || strings.HasPrefix(script, "lint:"):
			return domain.CapabilityLint, true
		case script == "typecheck" || script == "type-check" || script == "check:types" || strings.HasPrefix(script, "typecheck:") || strings.HasPrefix(script, "type-check:"):
			return domain.CapabilityTypecheck, true
		case script == "build" || strings.HasPrefix(script, "build:"):
			return domain.CapabilityBuild, true
		case script == "install":
			return domain.CapabilityDepsInstall, true
		}
	}

	tool, args := unwrapCommandTool(lower)
	switch tool {
	case "pytest":
		if testRunnerHasNoPositionalTarget(args, "") {
			return domain.CapabilityTestAll, true
		}
	case "vitest":
		if testRunnerHasNoPositionalTarget(args, "run") {
			return domain.CapabilityTestAll, true
		}
	case "jest":
		if testRunnerHasNoPositionalTarget(args, "") {
			return domain.CapabilityTestAll, true
		}
	case "ruff":
		if len(args) > 0 && args[0] == "check" {
			return domain.CapabilityLint, true
		}
	case "eslint":
		return domain.CapabilityLint, true
	case "tsc", "mypy", "pyright":
		return domain.CapabilityTypecheck, true
	case "uv":
		if len(args) > 0 {
			switch args[0] {
			case "build":
				return domain.CapabilityBuild, true
			case "sync":
				return domain.CapabilityDepsInstall, true
			}
		}
	case "poetry":
		if len(args) > 0 {
			switch args[0] {
			case "build":
				return domain.CapabilityBuild, true
			case "install":
				return domain.CapabilityDepsInstall, true
			}
		}
	case "build":
		// Only Python's explicit `python -m build` unwraps to this tool.
		if len(lower) >= 3 && (filepath.Base(lower[0]) == "python" || strings.HasPrefix(filepath.Base(lower[0]), "python3")) && lower[1] == "-m" {
			return domain.CapabilityBuild, true
		}
	}
	return "", false
}

func testRunnerHasNoPositionalTarget(args []string, optionalSubcommand string) bool {
	if optionalSubcommand != "" && len(args) > 0 && args[0] == optionalSubcommand {
		args = args[1:]
	}
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if !strings.HasPrefix(arg, "-") {
			return false
		}
	}
	return true
}

func nodePackageScript(v []string) (manager, script string, ok bool) {
	if len(v) < 2 {
		return "", "", false
	}
	manager = filepath.Base(v[0])
	if manager != "npm" && manager != "pnpm" {
		return "", "", false
	}
	args := v[1:]
	for len(args) > 0 {
		arg := args[0]
		if arg == "--" {
			args = args[1:]
			break
		}
		if !strings.HasPrefix(arg, "-") {
			break
		}
		if optionTakesValue(arg) {
			if len(args) < 2 {
				return "", "", false
			}
			args = args[2:]
			continue
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return "", "", false
	}
	command := args[0]
	if command == "exec" || command == "dlx" {
		return "", "", false
	}
	if command == "ci" || command == "install" {
		return manager, command, true
	}
	if command == "run" || command == "run-script" {
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return "", "", false
		}
		return manager, args[1], true
	}
	// npm and pnpm both permit lifecycle/script shorthand such as `npm test`
	// and `pnpm lint`; classification is restricted to known capability names.
	return manager, command, true
}

func optionTakesValue(option string) bool {
	if strings.Contains(option, "=") {
		return false
	}
	switch option {
	case "--filter", "-F", "--dir", "-C", "--prefix", "--workspace-concurrency", "--config":
		return true
	default:
		return false
	}
}

func unwrapCommandTool(v []string) (string, []string) {
	if len(v) == 0 {
		return "", nil
	}
	exe := filepath.Base(v[0])
	args := v[1:]
	switch exe {
	case "uv", "poetry":
		if len(args) >= 2 && args[0] == "run" {
			return filepath.Base(args[1]), args[2:]
		}
		return exe, args
	case "npm":
		if len(args) > 0 && args[0] == "exec" {
			args = args[1:]
			if len(args) > 0 && args[0] == "--" {
				args = args[1:]
			}
			if len(args) > 0 {
				return filepath.Base(args[0]), args[1:]
			}
		}
	case "pnpm":
		if len(args) > 1 && args[0] == "exec" {
			return filepath.Base(args[1]), args[2:]
		}
	case "npx":
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			return filepath.Base(args[0]), args[1:]
		}
	default:
		if (exe == "python" || strings.HasPrefix(exe, "python3")) && len(args) >= 2 && args[0] == "-m" {
			return args[1], args[2:]
		}
		return exe, args
	}
	return "", nil
}

func matchComponent(v []string, workingDir string, components []Component) (string, string) {
	// Explicit package filters are more precise than workflow cwd and can point
	// from the repository root into a workspace component.
	for i, arg := range v {
		filter := ""
		switch {
		case (arg == "--filter" || arg == "-F") && i+1 < len(v):
			filter = v[i+1]
		case strings.HasPrefix(arg, "--filter="):
			filter = strings.TrimPrefix(arg, "--filter=")
		}
		if filter == "" {
			continue
		}
		filterPath := normalizeRepositoryPath(filter)
		for _, c := range components {
			if c.PackageName == filter || c.Domain.ID == filter || normalizeRepositoryPath(c.Domain.Path) == filterPath {
				return c.Domain.ID, c.Domain.Path
			}
		}
	}

	cwd := normalizeRepositoryPath(workingDir)
	// pnpm/npm directory options change the command's effective cwd even when
	// the Actions step itself runs at repository root.
	for i, arg := range v {
		dir := ""
		switch {
		case (arg == "--dir" || arg == "-C" || arg == "--prefix") && i+1 < len(v):
			dir = v[i+1]
		case strings.HasPrefix(arg, "--dir="):
			dir = strings.TrimPrefix(arg, "--dir=")
		case strings.HasPrefix(arg, "--prefix="):
			dir = strings.TrimPrefix(arg, "--prefix=")
		}
		if dir != "" {
			if cwd == "." {
				cwd = normalizeRepositoryPath(dir)
			} else {
				cwd = normalizeRepositoryPath(filepath.ToSlash(filepath.Join(filepath.FromSlash(cwd), filepath.FromSlash(dir))))
			}
			break
		}
	}
	for _, c := range components {
		if normalizeRepositoryPath(c.Domain.Path) == cwd {
			return c.Domain.ID, c.Domain.Path
		}
	}
	if len(components) == 1 {
		return components[0].Domain.ID, components[0].Domain.Path
	}
	return "", "."
}

func normalizeRepositoryPath(value string) string {
	value = strings.TrimSpace(filepath.ToSlash(value))
	if value == "" || value == "." || value == "./" {
		return "."
	}
	value = strings.TrimPrefix(value, "./")
	value = strings.TrimSuffix(value, "/")
	if value == "" {
		return "."
	}
	return value
}

func taskRunnerCandidates(root string, files []string, components []Component) []Candidate {
	var out []Candidate
	for _, rel := range files {
		base := filepath.Base(rel)
		if base != "Makefile" && base != "Taskfile.yml" && base != "Taskfile.yaml" && base != "justfile" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		ev, err := repository.Evidence(root, rel, "checked-in task runner")
		if err != nil {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "." {
			dir = "."
		}
		component := ""
		for _, c := range components {
			if c.Domain.Path == dir {
				component = c.Domain.ID
				break
			}
		}
		if component == "" && len(components) == 1 {
			component = components[0].Domain.ID
		}
		if component == "" {
			continue
		}
		for _, spec := range []struct {
			name string
			cap  domain.CapabilityID
		}{{"test", domain.CapabilityTestAll}, {"lint", domain.CapabilityLint}, {"typecheck", domain.CapabilityTypecheck}, {"build", domain.CapabilityBuild}, {"install", domain.CapabilityDepsInstall}} {
			if !hasTaskTarget(string(data), base, spec.name) {
				continue
			}
			var cmd domain.Command
			switch base {
			case "Makefile":
				cmd = domain.Command{Executable: "make", Arguments: []string{spec.name}}
			case "justfile":
				cmd = domain.Command{Executable: "just", Arguments: []string{spec.name}}
			default:
				cmd = domain.Command{Executable: "task", Arguments: []string{spec.name}}
			}
			out = append(out, Candidate{Capability: spec.cap, Component: component, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: dir, Command: cmd}, Authority: domain.AuthorityTaskRunner, Evidence: []domain.Evidence{ev}, Reason: "checked-in task runner target " + spec.name, Effects: defaultEffects(spec.cap), Execution: defaultExecution(spec.cap)})
		}
	}
	return out
}

func hasTaskTarget(data, base, target string) bool {
	for _, raw := range strings.Split(data, "\n") {
		line := strings.TrimSpace(raw)
		if base == "Makefile" || base == "justfile" {
			if strings.HasPrefix(line, target+":") {
				return true
			}
		}
		if strings.HasPrefix(line, target+":") {
			return true
		}
	}
	return false
}

func documentationCandidates(root string, files []string, components []Component) []Candidate {
	var out []Candidate
	for _, rel := range files {
		base := filepath.Base(rel)
		if base != "AGENTS.md" && base != "CLAUDE.md" {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "." {
			dir = "."
		}
		component := componentForDocumentation(dir, components)
		if component == "" {
			continue
		}
		data, err := repository.ReadEvidenceContent(root, rel)
		if err != nil {
			continue
		}
		ev, err := repository.Evidence(root, rel, "repository agent documentation")
		if err != nil {
			continue
		}
		for lineNo, raw := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(raw)
			if !strings.HasPrefix(line, "$ ") {
				continue
			}
			vector, err := ParseSimpleCommand(strings.TrimSpace(strings.TrimPrefix(line, "$ ")))
			if err != nil {
				continue
			}
			capID, ok := classifyCommand(vector)
			if !ok {
				continue
			}
			out = append(out, Candidate{Capability: capID, Component: component, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: dir, Command: domain.Command{Executable: vector[0], Arguments: vector[1:]}}, Authority: domain.AuthorityDocumentation, Evidence: []domain.Evidence{ev}, Reason: fmt.Sprintf("documented command in %s line %d", rel, lineNo+1), Effects: defaultEffects(capID), Execution: defaultExecution(capID)})
		}
	}
	return out
}

func componentForDocumentation(dir string, components []Component) string {
	for _, c := range components {
		if c.Domain.Path == dir {
			return c.Domain.ID
		}
	}
	if dir == "." && len(components) == 1 {
		return components[0].Domain.ID
	}
	return ""
}
