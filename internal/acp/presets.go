package acp

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Preset is a known agent that store can find and launch by name.
type Preset struct {
	Name    string
	Display string
	// Launches are tried in order; the first whose command is installed wins.
	Launches []Launch
	// Install explains how to install and sign in.
	Install string
	Env     []string
}

// Launch is one way to start a preset in ACP mode.
type Launch struct {
	Command string
	Args    []string
}

// Presets are the agents store knows how to launch, from the ACP registry
// (https://agentclientprotocol.com/get-started/agents).
var Presets = []Preset{
	{
		Name: "claude", Display: "Claude Code",
		Launches: []Launch{{Command: "claude-agent-acp"}, {Command: "claude-code-acp"}},
		Install:  "npm install -g @agentclientprotocol/claude-agent-acp, then sign in by running `claude` once",
	},
	{
		Name: "codex", Display: "Codex",
		Launches: []Launch{{Command: "codex-acp"}},
		Install:  "npm install -g @agentclientprotocol/codex-acp, then sign in with `codex login`",
	},
	{
		Name: "gemini", Display: "Gemini CLI",
		Launches: []Launch{{Command: "gemini", Args: []string{"--acp"}}},
		Install:  "npm install -g @google/gemini-cli, then sign in by running `gemini` once",
	},
	{
		Name: "droid", Display: "Factory Droid",
		Launches: []Launch{{Command: "droid", Args: []string{"exec", "--output-format", "acp-daemon"}}},
		Install:  "see https://factory.ai/product/cli, then sign in by running `droid` once",
		Env:      []string{"DROID_DISABLE_AUTO_UPDATE=true"},
	},
	{
		Name: "copilot", Display: "GitHub Copilot CLI",
		Launches: []Launch{{Command: "copilot", Args: []string{"--acp"}}},
		Install:  "npm install -g @github/copilot, then sign in by running `copilot` once",
	},
	{
		Name: "cursor", Display: "Cursor",
		Launches: []Launch{{Command: "cursor-agent", Args: []string{"acp"}}},
		Install:  "curl https://cursor.com/install -fsS | bash (see https://cursor.com/docs/cli/acp)",
	},
	{
		Name: "opencode", Display: "OpenCode",
		Launches: []Launch{{Command: "opencode", Args: []string{"acp"}}},
		Install:  "npm install -g opencode-ai (see https://opencode.ai)",
	},
	{
		Name: "goose", Display: "goose",
		Launches: []Launch{{Command: "goose", Args: []string{"acp"}}},
		Install:  "see https://block.github.io/goose/",
	},
	{
		Name: "qwen", Display: "Qwen Code",
		Launches: []Launch{{Command: "qwen", Args: []string{"--acp"}}},
		Install:  "npm install -g @qwen-code/qwen-code",
	},
	{
		Name: "auggie", Display: "Auggie CLI",
		Launches: []Launch{{Command: "auggie", Args: []string{"--acp"}}},
		Install:  "npm install -g @augmentcode/auggie",
		Env:      []string{"AUGMENT_DISABLE_AUTO_UPDATE=1"},
	},
	{
		Name: "kimi", Display: "Kimi Code",
		Launches: []Launch{{Command: "kimi", Args: []string{"acp"}}},
		Install:  "npm install -g @moonshot-ai/kimi-code",
	},
	{
		Name: "vibe", Display: "Mistral Vibe",
		Launches: []Launch{{Command: "vibe-acp"}},
		Install:  "see https://docs.mistral.ai/vibe/code/use-vibe-in-other-ides",
	},
}

// LookupPreset finds a preset by name, ignoring case.
func LookupPreset(name string) (Preset, bool) {
	for _, p := range Presets {
		if strings.EqualFold(p.Name, strings.TrimSpace(name)) {
			return p, true
		}
	}
	return Preset{}, false
}

// PresetNames lists every preset name.
func PresetNames() []string {
	names := make([]string, len(Presets))
	for i, p := range Presets {
		names[i] = p.Name
	}
	return names
}

// lookPath and homeDir are replaced in tests.
var (
	lookPath    = exec.LookPath
	homeDir     = os.UserHomeDir
	systemNodes = []string{"/opt/homebrew/bin/node", "/usr/local/bin/node", "/usr/bin/node"}
)

// Resolve finds an installed way to launch the preset. The error explains
// how to install it.
func (p Preset) Resolve() (Agent, error) {
	var problems []string
	for _, l := range p.Launches {
		path, err := lookPath(l.Command)
		if err != nil {
			continue
		}
		agent, err := launchScript(path, l.Args)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		agent.Env = append(agent.Env, p.Env...)
		agent.Label = p.Display
		return agent, nil
	}
	if len(problems) > 0 {
		return Agent{}, fmt.Errorf("%s: %s", p.Display, strings.Join(problems, "; "))
	}
	return Agent{}, fmt.Errorf("%s is not installed (%s not found on PATH). To install: %s", p.Display, p.commands(), p.Install)
}

func (p Preset) commands() string {
	var names []string
	for _, l := range p.Launches {
		names = append(names, "`"+l.Command+"`")
	}
	return strings.Join(names, " or ")
}

// Command describes how the preset is launched.
func (p Preset) Command() string {
	l := p.Launches[0]
	return strings.Join(append([]string{l.Command}, l.Args...), " ")
}

// launchScript runs Node scripts with an explicit node when `env node` would
// fail, which is common when Node comes from a version manager.
func launchScript(path string, args []string) (Agent, error) {
	if !needsNode(path) {
		return Agent{Command: path, Args: args}, nil
	}
	if _, err := lookPath("node"); err == nil {
		return Agent{Command: path, Args: args}, nil
	}
	node := findNode(path)
	if node == "" {
		return Agent{}, fmt.Errorf("found %s, but it needs Node.js and `node` is not on PATH; install Node.js or make your version manager's default node available", path)
	}
	return Agent{Command: node, Args: append([]string{path}, args...)}, nil
}

// needsNode reports whether path is a script that starts with `env node`.
func needsNode(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	line, _ := bufio.NewReader(f).ReadString('\n')
	if !strings.HasPrefix(line, "#!") {
		return false
	}
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	for i, f := range fields {
		if filepath.Base(f) == "env" {
			for _, rest := range fields[i+1:] {
				if !strings.HasPrefix(rest, "-") {
					return rest == "node"
				}
			}
		}
	}
	return false
}

// findNode looks next to the script, then in common install locations,
// preferring the newest version-manager install.
func findNode(script string) string {
	candidates := []string{filepath.Join(filepath.Dir(script), "node")}
	if real, err := filepath.EvalSymlinks(script); err == nil {
		// npm installs under <prefix>/lib/node_modules; node is in <prefix>/bin.
		if i := strings.Index(real, string(filepath.Separator)+"lib"+string(filepath.Separator)+"node_modules"+string(filepath.Separator)); i >= 0 {
			candidates = append(candidates, filepath.Join(real[:i], "bin", "node"))
		}
	}
	candidates = append(candidates, systemNodes...)
	if home, err := homeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".volta", "bin", "node"))
		for _, pattern := range []string{
			".nvm/versions/node/*/bin/node",
			".local/share/mise/installs/node/*/bin/node",
			".local/share/fnm/node-versions/*/installation/bin/node",
			"Library/Application Support/fnm/node-versions/*/installation/bin/node",
			".asdf/installs/nodejs/*/bin/node",
		} {
			matches, _ := filepath.Glob(filepath.Join(home, pattern))
			sort.Slice(matches, func(i, j int) bool { return versionLess(matches[j], matches[i]) })
			candidates = append(candidates, matches...)
		}
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return c
		}
	}
	return ""
}

// versionLess compares paths by the numeric parts of their version segment.
func versionLess(a, b string) bool {
	na, nb := numbers(a), numbers(b)
	for i := 0; i < len(na) && i < len(nb); i++ {
		if na[i] != nb[i] {
			return na[i] < nb[i]
		}
	}
	return len(na) < len(nb)
}

func numbers(s string) []int {
	var out []int
	n, in := 0, false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n, in = n*10+int(r-'0'), true
			continue
		}
		if in {
			out = append(out, n)
			n, in = 0, false
		}
	}
	if in {
		out = append(out, n)
	}
	return out
}

// Status is a preset's availability on this computer.
type Status struct {
	Preset    Preset
	Agent     Agent
	Available bool
	Problem   string
}

// Detect checks every preset.
func Detect() []Status {
	out := make([]Status, len(Presets))
	for i, p := range Presets {
		agent, err := p.Resolve()
		out[i] = Status{Preset: p, Agent: agent, Available: err == nil}
		if err != nil {
			out[i].Problem = err.Error()
		}
	}
	return out
}

// Available lists the names of installed presets.
func Available() []string {
	var names []string
	for _, s := range Detect() {
		if s.Available {
			names = append(names, s.Preset.Name)
		}
	}
	return names
}

// PresetAgent resolves a preset each time it is asked, so installs and
// upgrades made while store runs are picked up.
type PresetAgent struct {
	Preset        Preset
	ClientVersion string
}

func (p PresetAgent) Name() string { return p.Preset.Display }

func (p PresetAgent) Ask(ctx context.Context, prompt string) (string, error) {
	agent, err := p.Preset.Resolve()
	if err != nil {
		return "", err
	}
	agent.ClientVersion = p.ClientVersion
	return agent.Ask(ctx, prompt)
}
