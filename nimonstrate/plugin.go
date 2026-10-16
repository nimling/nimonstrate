package nimonstrate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const pluginName = "nimonstrate"

const pluginID = pluginName + "@" + pluginName

var pluginProject bool

var pluginCmd = &cobra.Command{
	Use:   "plugin",
	Short: "The claude plugin that carries both skills and the nimonstrate mcp server",
}

var pluginInstallCmd = &cobra.Command{
	Use:   verbInstall,
	Short: "Write the plugin under ~/.nimonstrate/plugin and install it for the user, or for the current project with --project",
	Long: `Write the plugin this binary carries under ~/.nimonstrate/plugin, add that folder as the
nimonstrate marketplace and install nimonstrate@nimonstrate through the claude cli. Run again
after an upgrade and the marketplace and the plugin are updated in place. The plugin is the two
skills and an mcp server, nimonstrate mcp, that serves every command as a tool.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return installPlugin(cmd, !pluginProject)
	},
}

type pluginManifest struct {
	Name        string                     `json:"name"`
	Version     string                     `json:"version"`
	Description string                     `json:"description"`
	Author      map[string]string          `json:"author"`
	Skills      string                     `json:"skills"`
	MCPServers  map[string]pluginMCPServer `json:"mcpServers"`
}

type pluginMCPServer struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

type pluginMarketplace struct {
	Name        string              `json:"name"`
	Owner       map[string]string   `json:"owner"`
	Description string              `json:"description"`
	Plugins     []marketplacePlugin `json:"plugins"`
}

type marketplacePlugin struct {
	Name        string `json:"name"`
	Source      string `json:"source"`
	Description string `json:"description"`
	Version     string `json:"version"`
}

type installedPlugin struct {
	ID    string `json:"id"`
	Scope string `json:"scope"`
}

type knownMarketplace struct {
	Name string `json:"name"`
}

func pluginManifestFor(executable string) pluginManifest {
	manifest := pluginManifest{
		Name:        pluginName,
		Description: "Drive a real browser through a feature or a fix and record it: the nimonstrate and nimonstrate-pr skills and an mcp server exposing every command as a tool.",
		Author:      map[string]string{"name": "Nimtech"},
		Skills:      "./skills/",
		MCPServers:  map[string]pluginMCPServer{pluginName: {Command: executable, Args: []string{"mcp"}}},
	}
	sum := sha256.New()
	_ = json.NewEncoder(sum).Encode(manifest)
	sum.Write([]byte(SkillDocument))
	sum.Write([]byte(PRSkillDocument))
	manifest.Version = Version() + "-" + hex.EncodeToString(sum.Sum(nil))[:12]
	return manifest
}

func pluginDir() (string, error) {
	dir, err := homeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "plugin"), nil
}

func WritePlugin(dir string, executable string) (string, error) {
	manifest := pluginManifestFor(executable)
	marketplace := pluginMarketplace{
		Name:        pluginName,
		Owner:       map[string]string{"name": "Nimtech"},
		Description: "The nimonstrate plugin this nimonstrate binary carries.",
		Plugins:     []marketplacePlugin{{Name: pluginName, Source: "./", Description: manifest.Description, Version: manifest.Version}},
	}

	files := map[string]any{
		filepath.Join(".claude-plugin", "plugin.json"):      manifest,
		filepath.Join(".claude-plugin", "marketplace.json"): marketplace,
	}
	for name, value := range files {
		body, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return "", err
		}
		if err := writeFileIn(dir, name, append(body, '\n')); err != nil {
			return "", err
		}
	}
	for name, body := range skillDocuments {
		if err := writeFileIn(dir, filepath.Join("skills", name, "SKILL.md"), []byte(body)); err != nil {
			return "", err
		}
	}
	return manifest.Version, nil
}

func writeFileIn(dir string, name string, body []byte) error {
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o644)
}

func runClaude(cmd *cobra.Command, args ...string) error {
	run := exec.CommandContext(cmd.Context(), "claude", args...)
	run.Stdout = cmd.ErrOrStderr()
	run.Stderr = cmd.ErrOrStderr()
	if err := run.Run(); err != nil {
		return errors.New("claude " + strings.Join(args, " ") + " failed: " + err.Error())
	}
	return nil
}

func resolvedExecutable() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	return executable, nil
}

func installPlugin(cmd *cobra.Command, global bool) error {
	if _, err := exec.LookPath("claude"); err != nil {
		return refused("the claude cli is not on the path, the plugin installs through it")
	}

	dir, err := pluginDir()
	if err != nil {
		return err
	}

	scope := "user"
	if !global {
		scope = "project"
	}

	executable, err := resolvedExecutable()
	if err != nil {
		return err
	}

	pluginVersion, err := WritePlugin(dir, executable)
	if err != nil {
		return err
	}
	cmd.Println("wrote " + dir + " version " + pluginVersion + ", mcp " + executable + " mcp")

	var marketplaces []knownMarketplace
	listed, err := exec.CommandContext(cmd.Context(), "claude", "plugin", "marketplace", "list", "--json").Output()
	if err != nil {
		return errors.New("claude plugin marketplace list failed: " + err.Error())
	}
	_ = json.Unmarshal(listed, &marketplaces)

	known := false
	for _, marketplace := range marketplaces {
		known = known || marketplace.Name == pluginName
	}
	marketplaceStep := []string{"plugin", "marketplace", "add", dir, "--scope", scope}
	if known {
		marketplaceStep = []string{"plugin", "marketplace", "update", pluginName}
	}
	if err := runClaude(cmd, marketplaceStep...); err != nil {
		return err
	}

	var plugins []installedPlugin
	installed, err := exec.CommandContext(cmd.Context(), "claude", "plugin", "list", "--json").Output()
	if err != nil {
		return errors.New("claude plugin list failed: " + err.Error())
	}
	_ = json.Unmarshal(installed, &plugins)

	present := false
	for _, plugin := range plugins {
		present = present || (plugin.ID == pluginID && plugin.Scope == scope)
	}
	pluginStep := []string{"plugin", "install", pluginID, "--scope", scope}
	if present {
		pluginStep = []string{"plugin", "update", pluginID, "--scope", scope}
	}
	if err := runClaude(cmd, pluginStep...); err != nil {
		return err
	}

	cmd.Println("installed " + pluginID + " " + pluginVersion + ", restart claude to load it")

	if home, err := os.UserHomeDir(); err == nil {
		for name := range skillDocuments {
			standalone := filepath.Join(home, ".claude", "skills", name)
			if _, err := os.Stat(standalone); err == nil {
				cmd.Println("a standalone " + name + " skill is installed beside the plugin, remove it: rm -r " + standalone)
			}
		}
	}
	return nil
}

func init() {
	pluginInstallCmd.Flags().BoolVar(&pluginProject, "project", false, "install into the project settings of the current directory instead of the user settings")
	pluginCmd.AddCommand(pluginInstallCmd)
}
