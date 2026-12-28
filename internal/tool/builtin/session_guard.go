package builtin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SessionDataGuard rejects agent writes into Reasonix's own session stores:
// <state root>/sessions and <state root>/projects/<slug>/sessions. The runtime
// is the only writer of those files (CAS ledger + autosave); an agent editing
// them from inside a chat races the app's own saves, which surfaces to the user
// as endless "conflict copy" forks — the agent sees its write "not take",
// retries, and loops. The zero value is unconfined, matching the confine
// helpers, so tools registered at init keep their historical behavior.
//
// allowRoots are the explicitly configured [sandbox] allow_write entries: a
// user who deliberately lists a session directory there keeps raw access, so
// the guard only blocks the accidental self-write path (a workspace root that
// happens to cover the state root, e.g. a home-directory workspace).
type SessionDataGuard struct {
	stateRoots  []string
	allowRoots  []string
	hintNeedles []string
}

// NewSessionDataGuard builds a guard for the shared Reasonix state root
// (config.MemoryUserDir()) and any additional state roots (the Wails-owned
// subroot) plus the explicit allow_write entries. Every root is resolved to an
// absolute, symlink-free path once here, mirroring realRoots. No roots yields
// an unconfined guard.
func NewSessionDataGuard(stateRoot string, allowRoots []string, extraStateRoots ...string) SessionDataGuard {
	g := SessionDataGuard{}
	g.allowRoots = realRoots(allowRoots)
	for _, candidate := range append([]string{stateRoot}, extraStateRoots...) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		real, err := realPath(candidate)
		if err != nil || withinRootList(g.stateRoots, real) {
			continue
		}
		g.stateRoots = append(g.stateRoots, real)
		g.hintNeedles = append(g.hintNeedles, sessionHintNeedles(candidate, real, g.allowRoots)...)
	}
	return g
}

// Check returns an error when target resolves into a guarded session store and
// is not covered by an explicit allow_write root. The error text is written for
// the model: it names why the write is refused and the durable ways forward.
func (g SessionDataGuard) Check(target string) error {
	if len(g.stateRoots) == 0 {
		return nil
	}
	abs, err := realPath(target)
	if err != nil {
		return nil // can't resolve -> let the caller's normal error path handle it
	}
	if root, ok := g.securityRoot(abs); ok {
		return fmt.Errorf("path %q is a Reasonix security boundary file (%s holds the global hooks; hooks execute arbitrary shell commands on every future session). Agents may not modify it. "+
			"Ask the user to edit it themselves, or to add the directory to [sandbox] allow_write in reasonix.toml if raw access is truly intended",
			target, root)
	}
	if root, ok := g.deniedRoot(abs); ok {
		return fmt.Errorf("path %q is inside Reasonix's own session/state data (%s); the app is the only writer of these files, and edits from a chat race its saves — that surfaces as repeated save-conflict copies. "+
			"Do not modify session or runtime-state files directly; report the underlying problem instead. If raw access is truly intended, add the directory to [sandbox] allow_write in reasonix.toml",
			target, root)
	}
	return nil
}

func withinRootList(roots []string, candidate string) bool {
	for _, root := range roots {
		if root == candidate || withinFold(root, candidate) && withinFold(candidate, root) {
			return true
		}
	}
	return false
}

// StateRoots returns the resolved state roots this guard protects.
func (g SessionDataGuard) StateRoots() []string {
	return append([]string(nil), g.stateRoots...)
}

func (g SessionDataGuard) securityRoot(abs string) (string, bool) {
	for _, root := range g.stateRoots {
		if g.deniesSecurityIn(root, abs) {
			return root, true
		}
	}
	return "", false
}

func (g SessionDataGuard) deniedRoot(abs string) (string, bool) {
	for _, root := range g.stateRoots {
		if g.deniesIn(root, abs) {
			return root, true
		}
	}
	return "", false
}

// securityStateFile reports whether name (a state-root-direct file name,
// already case-folded when the platform folds) is a security boundary rather
// than a mere runtime ledger. settings.json defines the global hooks:
// arbitrary shell commands executed on harness events in every project.
func securityStateFile(name string) bool {
	switch name {
	case "settings.json":
		return true
	}
	return false
}

// deniesSecurity reports whether abs (absolute, symlink-free) is a state-root-
// direct security boundary file (see securityStateFile) not covered by an
// explicit allow_write root. Deny-side, so comparisons fold case on
// case-insensitive platforms, mirroring denies.
func (g SessionDataGuard) deniesSecurityIn(stateRoot, abs string) bool {
	root, allow, target := foldGuardPaths(stateRoot, g.allowRoots, abs)
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || strings.Contains(rel, string(filepath.Separator)) {
		return false
	}
	if !securityStateFile(rel) {
		return false
	}
	return !allowLiftsProtected(allow, target, filepath.Join(root, rel))
}

// runtimeStateFile reports whether name (a state-root-direct file name, already
// case-folded when the platform folds) is a desktop runtime ledger the app
// rewrites wholesale while running — quit snapshots, topic-index rebuilds,
// periodic flushes — so an agent edit vanishes the same way a session-file edit
// does. config.toml / credentials / skills stay writable: editing those on the
// user's request is a legitimate flow with no autonomous rewriter racing it —
// but settings.json is a security boundary, not a ledger, and is denied
// separately by securityStateFile.
// heartbeat-tasks.json stays writable too — it is documented as human- and
// AI-editable (desktop/heartbeat.go, and the heartbeat panel tip says "AI
// agents can also edit heartbeat-tasks.json"), so the product explicitly
// accepts agent edits racing the engine there.
func runtimeStateFile(name string) bool {
	if strings.HasPrefix(name, "desktop-") {
		return true // desktop-tabs.json(+.tmp), desktop-projects.json, desktop-window.json, desktop-workspace…
	}
	switch name {
	case "metrics-pending.json", "crash-pending.json":
		return true
	}
	return false
}

// denies reports whether abs (absolute, symlink-free) is inside a guarded
// session store or a runtime ledger file, and not explicitly allowed. All
// comparisons are deny-side, so they fold case on case-insensitive platforms:
// EvalSymlinks keeps the caller's spelling, and on default macOS/Windows
// volumes ~/.reasonix/SESSIONS reaches the very same files (the same shape as
// the Windows lease-key case split fixed in #6023).
func (g SessionDataGuard) deniesIn(stateRoot, abs string) bool {
	root, allow, target := foldGuardPaths(stateRoot, g.allowRoots, abs)
	if prot := filepath.Join(root, "sessions"); within(prot, target) {
		return !allowLiftsProtected(allow, target, prot)
	}
	if rel, err := filepath.Rel(root, target); err == nil && rel != "." && !strings.Contains(rel, string(filepath.Separator)) {
		if runtimeStateFile(rel) {
			return !allowLiftsProtected(allow, target, filepath.Join(root, rel))
		}
	}
	projects := filepath.Join(root, "projects")
	if !within(projects, target) {
		return false
	}
	rel, err := filepath.Rel(projects, target)
	if err != nil {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 || parts[1] != "sessions" {
		return false
	}
	return !allowLiftsProtected(allow, target, filepath.Join(projects, parts[0], "sessions"))
}

func foldGuardPaths(stateRoot string, allowRoots []string, abs string) (root string, allow []string, target string) {
	root, allow, target = stateRoot, allowRoots, abs
	if !foldPaths {
		return root, allow, target
	}
	target = strings.ToLower(target)
	root = strings.ToLower(root)
	folded := make([]string, len(allow))
	for i, a := range allow {
		folded[i] = strings.ToLower(a)
	}
	return root, folded, target
}

// allowLiftsProtected reports whether an explicit allow_write root lifts
// protection for target. The allow root must itself sit inside protectedRoot;
// an ancestor such as $HOME does not lift.
func allowLiftsProtected(allowRoots []string, target, protectedRoot string) bool {
	if protectedRoot == "" {
		return false
	}
	for _, allow := range allowRoots {
		if within(allow, target) && within(protectedRoot, allow) {
			return true
		}
	}
	return false
}

// CommandHint returns a warning to append to bash output when the command
// references the guarded state trees, and "" otherwise. bash cannot know what a
// command actually wrote (off mode runs raw, and write roots may legitimately
// cover the state root), so this is a lexical check on the command text —
// enough to break the agent's "write → app overwrites it → looks like my write
// failed → retry" loop, which is how session-data self-writes burn tokens in
// the wild. It never blocks: reading session files for diagnostics is
// legitimate. workDir is the directory the command runs in: when it sits
// inside the state root (the desktop Global workspace lives at
// <state root>/global-workspace), relative references like ../sessions reach
// the stores without ever spelling an absolute path, so relative forms are
// matched too — and a workDir already inside a guarded store warns on every
// command.
func (g SessionDataGuard) CommandHint(workDir, command string) string {
	if len(g.stateRoots) == 0 || command == "" {
		return ""
	}
	warn := fmt.Sprintf("WARNING: this command referenced Reasonix's own session/state data under %s. "+
		"The app is actively saving those files; external modifications conflict with its saves and are preserved as conflict copies, so an edit can look like it \"did not take\". "+
		"Do not modify session files from a chat — stop retrying and report the underlying problem instead.", g.stateRoots[0])
	haystack := strings.ToLower(filepath.ToSlash(command))
	for _, needle := range g.hintNeedles {
		if strings.Contains(haystack, needle) {
			return warn
		}
	}
	if workDir != "" {
		if absWork, err := realPath(workDir); err == nil {
			if _, denied := g.deniedRoot(absWork); denied {
				return warn // cwd is already inside a guarded store: every command operates on it
			}
			for _, root := range g.stateRoots {
				if !withinFold(root, absWork) {
					continue
				}
				for _, sub := range []string{"sessions", "projects"} {
					rel, err := filepath.Rel(absWork, filepath.Join(root, sub))
					if err != nil {
						continue
					}
					if needle := strings.ToLower(filepath.ToSlash(rel)); strings.Contains(haystack, needle) {
						return warn
					}
				}
			}
		}
	}
	return ""
}

// sessionHintNeedles precomputes the lowercase, slash-normalized textual forms
// of the guarded trees as they may appear in a command: under the state root as
// given, its symlink-resolved form, and abbreviated variants ("~/", "$HOME/",
// "${HOME}/", and on the config-dir side "%APPDATA%"/"$env:APPDATA") when a
// form sits under the respective base. A tree wholly covered by an allow_write
// root is skipped — the user sanctioned raw access there, so warnings would
// only nag.
func sessionHintNeedles(rawRoot, realRoot string, allowRoots []string) []string {
	prefixes := map[string]bool{}
	addPrefix := func(p string) {
		if p == "" {
			return
		}
		if abs, err := filepath.Abs(p); err == nil {
			prefixes[filepath.Clean(abs)] = true
		}
	}
	addPrefix(rawRoot)
	addPrefix(realRoot)
	home, _ := os.UserHomeDir()
	cfgDir, _ := os.UserConfigDir()

	var needles []string
	abbreviate := func(base, tree string, forms ...string) {
		if base == "" {
			return
		}
		rel, err := filepath.Rel(base, tree)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			return
		}
		slashRel := strings.ToLower(filepath.ToSlash(rel))
		for _, form := range forms {
			needles = append(needles, form+"/"+slashRel)
		}
	}
	for prefix := range prefixes {
		for _, sub := range []string{"sessions", "projects", "desktop-", "metrics-pending.json", "crash-pending.json"} {
			tree := filepath.Join(prefix, sub)
			if covered := func() bool {
				tree := filepath.Join(realRoot, sub)
				for _, a := range allowRoots {
					if withinFold(a, tree) && withinFold(tree, a) {
						return true
					}
					if withinFold(tree, a) {
						return true
					}
				}
				return false
			}(); covered {
				continue
			}
			needles = append(needles, strings.ToLower(filepath.ToSlash(tree)))
			abbreviate(home, tree, "~", "$home", "${home}")
			abbreviate(cfgDir, tree, "%appdata%", "$env:appdata")
		}
	}
	return needles
}
