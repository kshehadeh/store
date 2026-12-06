package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kshehadeh/store/internal/acp"
	"github.com/kshehadeh/store/internal/app"
	"github.com/kshehadeh/store/internal/config"
)

func newAgent() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Configure the coding agent used for suggestions (list, set, show, clear)",
		Long: `Configure the coding agent store asks for suggestions, such as batch renames
in the browser. store talks to it with the Agent Client Protocol (ACP) over
stdin and stdout.

store knows how to find and start these agents by name: ` + strings.Join(acp.PresetNames(), ", ") + `.
Run ` + "`store agent list`" + ` to see which are installed and how to install the rest.
Any other ACP agent can be set by its full command line.

store sends the agent item names, types, tags, hosts, source paths, file
names, field labels, and descriptions. It never sends secret values. The
agent runs in an empty temporary directory with no file or terminal access
from store, and store rejects every tool permission request. The agent is
still a program running as you, so configure only agents you trust.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newAgentList(), newAgentSet(), newAgentShow(), newAgentClear())
	return cmd
}

func newAgentList() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the agents store knows, which are installed, and how to install the rest",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			configured := ""
			if cfg, _, err := loadConfig(); err == nil && cfg.Agent != nil {
				configured = cfg.Agent.Preset
			}
			out := cmd.OutOrStdout()
			w := tabWriter(out)
			fmt.Fprintln(w, "\tNAME\tAGENT\tSTATUS")
			for _, s := range acp.Detect() {
				mark := ""
				if strings.EqualFold(s.Preset.Name, configured) {
					mark = "*"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", mark, s.Preset.Name, s.Preset.Display, statusLine(s))
			}
			if err := w.Flush(); err != nil {
				return err
			}
			fmt.Fprintln(out, "\nSet one with `store agent set NAME`, or run `store agent set` to choose from the installed agents.")
			return nil
		},
	}
}

func statusLine(s acp.Status) string {
	switch {
	case s.Available:
		return "installed: " + agentCommandLine(s.Agent)
	case strings.Contains(s.Problem, "not installed"):
		return "not installed; install: " + s.Preset.Install
	default:
		return s.Problem
	}
}

func agentCommandLine(a acp.Agent) string {
	return strings.Join(append([]string{a.Command}, a.Args...), " ")
}

func newAgentSet() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set [NAME | COMMAND [ARGS...]]",
		Short: "Set the coding agent by name, or by its full ACP command line",
		Long: `Set the coding agent by the name of an agent store knows (see ` + "`store agent list`" + `),
or by the full command line of any other ACP agent. With no arguments, choose
from the installed agents.

A known name is looked up each time the agent is used, so store follows
upgrades and finds Node.js for npm-installed agents even when ` + "`node`" + ` is not
on PATH.`,
		Example: "  store agent set\n" +
			"  store agent set claude\n" +
			"  store agent set droid\n" +
			"  store agent set my-agent --acp",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := loadConfig()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(args) == 0 {
				name, err := chooseAgent(out, app.NewConsole(os.Stdin, os.Stderr))
				if err != nil {
					return err
				}
				args = []string{name}
			}
			var preset acp.Preset
			isPreset := false
			if len(args) == 1 {
				preset, isPreset = acp.LookupPreset(args[0])
			}
			if isPreset {
				cfg.Agent = &config.Agent{Preset: preset.Name}
			} else {
				cfg.Agent = &config.Agent{Command: args[0], Args: args[1:]}
			}
			if err := config.Save(path, cfg); err != nil {
				return err
			}
			if isPreset {
				fmt.Fprintf(out, "Agent set to %s (%s).\n", preset.Name, preset.Display)
				if agent, err := preset.Resolve(); err != nil {
					fmt.Fprintf(out, "Warning: %v\n", err)
				} else {
					fmt.Fprintf(out, "store will run: %s\n", agentCommandLine(agent))
				}
				return nil
			}
			fmt.Fprintf(out, "Agent set to %s\n", agentLine(cfg.Agent))
			if _, err := exec.LookPath(args[0]); err != nil {
				fmt.Fprintf(out, "Warning: %q was not found on PATH; store will fail to start it until it is installed.\n", args[0])
			}
			return nil
		},
	}
	// Everything after the command belongs to the agent, including flags.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

// chooseAgent lets the user pick an installed agent, or explains how to
// install one.
func chooseAgent(out io.Writer, console *app.Console) (string, error) {
	var installed []acp.Status
	for _, s := range acp.Detect() {
		if s.Available {
			installed = append(installed, s)
		}
	}
	if len(installed) == 0 {
		fmt.Fprintln(out, "None of the agents store knows is installed. Install one of these, then run `store agent set` again:")
		for _, p := range acp.Presets {
			fmt.Fprintf(out, "  %-9s %s: %s\n", p.Name, p.Display, p.Install)
		}
		return "", errReported
	}
	if !console.Interactive {
		var names []string
		for _, s := range installed {
			names = append(names, s.Preset.Name)
		}
		return "", fmt.Errorf("choose an agent: store agent set NAME (installed: %s)", strings.Join(names, ", "))
	}
	options := make([]string, len(installed))
	for i, s := range installed {
		options[i] = fmt.Sprintf("%s (%s)", s.Preset.Name, s.Preset.Display)
	}
	i, err := console.Choose("Choose a coding agent", options)
	if err != nil {
		return "", err
	}
	return installed[i].Preset.Name, nil
}

func newAgentShow() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show the configured agent and how store will start it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, _, err := loadConfig()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if cfg.Agent == nil {
				fmt.Fprintln(out, "No agent is configured.")
				fmt.Fprintln(out, agentSetupHint())
				return nil
			}
			if cfg.Agent.Preset == "" {
				fmt.Fprintln(out, agentLine(cfg.Agent))
				return nil
			}
			preset, ok := acp.LookupPreset(cfg.Agent.Preset)
			if !ok {
				return fmt.Errorf("unknown agent %q; known agents: %s", cfg.Agent.Preset, strings.Join(acp.PresetNames(), ", "))
			}
			fmt.Fprintf(out, "%s (%s)\n", preset.Name, preset.Display)
			agent, err := preset.Resolve()
			if err != nil {
				fmt.Fprintf(out, "Not ready: %v\n", err)
				return nil
			}
			fmt.Fprintf(out, "Runs: %s\n", agentCommandLine(agent))
			return nil
		},
	}
}

func newAgentClear() *cobra.Command {
	return &cobra.Command{
		Use:   "clear",
		Short: "Remove the configured agent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, path, err := loadConfig()
			if err != nil {
				return err
			}
			cfg.Agent = nil
			if err := config.Save(path, cfg); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Agent removed.")
			return nil
		},
	}
}

func agentLine(a *config.Agent) string {
	if a.Preset != "" {
		return a.Preset
	}
	return strings.Join(append([]string{a.Command}, a.Args...), " ")
}

// configuredAgent turns the saved agent into one the app can ask. When none
// is usable, it returns a hint explaining how to set one up.
func configuredAgent(a *config.Agent) (app.Agent, func() string) {
	switch {
	case a == nil:
		return nil, agentSetupHint
	case a.Preset != "":
		preset, ok := acp.LookupPreset(a.Preset)
		if !ok {
			return nil, func() string {
				return fmt.Sprintf("The configured agent %q is not one store knows (%s). %s", a.Preset, strings.Join(acp.PresetNames(), ", "), agentSetupHint())
			}
		}
		return acp.PresetAgent{Preset: preset, ClientVersion: commandVersion()}, nil
	case a.Command != "":
		return acp.Agent{Command: a.Command, Args: a.Args, ClientVersion: commandVersion()}, nil
	}
	return nil, agentSetupHint
}

// agentSetupHint names installed agents, or points at install steps.
func agentSetupHint() string {
	installed := acp.Available()
	if len(installed) == 0 {
		return "None of the agents store knows is installed. Run `store agent list` to see how to install one."
	}
	return fmt.Sprintf("Installed: %s. Run `store agent set %s`, or `store agent set` to choose.", strings.Join(installed, ", "), installed[0])
}
