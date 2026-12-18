package nimonstrate

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nimling/nimbody/v2/cli"
	"github.com/spf13/cobra"
)

const servicesFileName = "services.json"

type service struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Cwd     string            `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Ready   string            `json:"ready"`
	Timeout string            `json:"timeout,omitempty"`
}

type serviceRow struct {
	Name  string `json:"name"`
	State string `json:"state"`
	PID   int    `json:"pid,omitempty"`
	Ready string `json:"ready"`
	Log   string `json:"log,omitempty"`
}

func servicesPath() string {
	path := Setting("NIMON_SERVICES")
	if path == "" {
		path = filepath.Join(projectDirName, servicesFileName)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(workDir(), path)
	}
	return path
}

func readServices() ([]service, error) {
	path := servicesPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, cli.Refused("no services list at "+path+", write one as a json array of {name, command, cwd, env, ready, timeout} where ready is an http url or log:<regex>", "")
	}
	var services []service
	if err := json.Unmarshal(raw, &services); err != nil {
		return nil, cli.Rejected(path+" is not a json array of services: "+err.Error(), "")
	}
	for index, entry := range services {
		if entry.Name == "" || entry.Command == "" || entry.Ready == "" {
			return nil, cli.Rejected(path+" entry "+strconv.Itoa(index+1)+" needs name, command and ready", "")
		}
	}
	return services, nil
}

func pickServices(names []string) ([]service, error) {
	services, err := readServices()
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return services, nil
	}
	var picked []service
	for _, name := range names {
		found := false
		for _, entry := range services {
			if entry.Name == name {
				picked = append(picked, entry)
				found = true
			}
		}
		if !found {
			return nil, cli.Rejected("no service is called "+name+" in "+servicesPath(), "")
		}
	}
	return picked, nil
}

func serviceRunDir() (string, error) {
	dir := filepath.Join(workDir(), projectDirName, "run")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	markCache(dir)
	return dir, nil
}

func servicePid(name string) int {
	dir, err := serviceRunDir()
	if err != nil {
		return 0
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".pid"))
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	if !alive(pid) {
		return 0
	}
	return pid
}

func serviceLog(name string) string {
	dir, _ := serviceRunDir()
	return filepath.Join(dir, name+".log")
}

func serviceReady(entry service) bool {
	if strings.HasPrefix(entry.Ready, "log:") {
		pattern, err := regexp.Compile(strings.TrimPrefix(entry.Ready, "log:"))
		if err != nil {
			return false
		}
		raw, err := os.ReadFile(serviceLog(entry.Name))
		return err == nil && pattern.Match(raw)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(entry.Ready)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode < 500
}

func serviceUp(entry service) (serviceRow, error) {
	row := serviceRow{Name: entry.Name, Ready: entry.Ready, Log: serviceLog(entry.Name)}
	if serviceReady(entry) {
		row.State = "ready"
		row.PID = servicePid(entry.Name)
		return row, nil
	}
	if pid := servicePid(entry.Name); pid != 0 {
		row.PID = pid
	} else {
		pid, err := startService(entry)
		if err != nil {
			return row, err
		}
		row.PID = pid
	}
	timeout, err := parseDuration(entry.Timeout, 90*time.Second)
	if err != nil {
		return row, err
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if serviceReady(entry) {
			row.State = "ready"
			return row, nil
		}
		if !alive(row.PID) {
			return row, cli.Refused(entry.Name+" exited before it was ready, read "+row.Log, "")
		}
		time.Sleep(500 * time.Millisecond)
	}
	return row, cli.Refused(entry.Name+" was not ready within "+timeout.String()+", read "+row.Log, "")
}

func startService(entry service) (int, error) {
	dir, err := serviceRunDir()
	if err != nil {
		return 0, err
	}
	logFile, err := os.OpenFile(serviceLog(entry.Name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	defer logFile.Close()

	cmd := exec.Command("sh", "-c", entry.Command)
	cmd.Dir = workDir()
	if entry.Cwd != "" {
		if filepath.IsAbs(entry.Cwd) {
			cmd.Dir = entry.Cwd
		} else {
			cmd.Dir = filepath.Join(workDir(), entry.Cwd)
		}
	}
	cmd.Env = os.Environ()
	for key, value := range entry.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = detachAttr()
	if err := cmd.Start(); err != nil {
		return 0, &cli.Error{Code: cli.ExitFailure, Message: "could not start " + entry.Name, Cause: err}
	}
	go func() { _ = cmd.Wait() }()
	if err := os.WriteFile(filepath.Join(dir, entry.Name+".pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644); err != nil {
		return 0, err
	}
	ensureIgnored(workDir(), projectDirName+"/run/")
	return cmd.Process.Pid, nil
}

func serviceDown(entry service) serviceRow {
	row := serviceRow{Name: entry.Name, Ready: entry.Ready, State: "stopped"}
	pid := servicePid(entry.Name)
	if pid == 0 {
		row.State = "not running"
		return row
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && alive(pid) {
		time.Sleep(200 * time.Millisecond)
	}
	if alive(pid) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	dir, _ := serviceRunDir()
	_ = os.Remove(filepath.Join(dir, entry.Name+".pid"))
	return row
}

var serviceCmd = &cobra.Command{
	Use:     "service",
	Short:   "The services under test listed in " + projectDirName + "/" + servicesFileName + ", started before a run and reused when healthy",
	GroupID: groupProject,
}

var serviceUpCmd = &cobra.Command{
	Use:   "up [name...]",
	Short: "Start every service that is not ready, waiting for each readiness probe",
	RunE: func(cmd *cobra.Command, args []string) error {
		services, err := pickServices(args)
		if err != nil {
			return err
		}
		var rows []serviceRow
		for _, entry := range services {
			row, err := serviceUp(entry)
			rows = append(rows, row)
			if err != nil {
				_ = printValue(cmd.OutOrStdout(), rows)
				return err
			}
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var serviceDownCmd = &cobra.Command{
	Use:   "down [name...]",
	Short: "Stop the services this cli started",
	RunE: func(cmd *cobra.Command, args []string) error {
		services, err := pickServices(args)
		if err != nil {
			return err
		}
		var rows []serviceRow
		for _, entry := range services {
			rows = append(rows, serviceDown(entry))
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var serviceStatusCmd = &cobra.Command{
	Use:   "status [name...]",
	Short: "Whether each service answers its readiness probe",
	RunE: func(cmd *cobra.Command, args []string) error {
		services, err := pickServices(args)
		if err != nil {
			return err
		}
		var rows []serviceRow
		for _, entry := range services {
			row := serviceRow{Name: entry.Name, Ready: entry.Ready, PID: servicePid(entry.Name), State: "down", Log: serviceLog(entry.Name)}
			if serviceReady(entry) {
				row.State = "ready"
			} else if row.PID != 0 {
				row.State = "starting"
			}
			rows = append(rows, row)
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var serviceLogsCmd = &cobra.Command{
	Use:         "logs <name>",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "Print the log of a service this cli started",
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := pickServices(args); err != nil {
			return err
		}
		raw, err := os.ReadFile(serviceLog(args[0]))
		if err != nil {
			return cli.Refused("no log for "+args[0]+" yet", "")
		}
		cmd.Print(string(raw))
		return nil
	},
}

func init() {
	serviceCmd.AddCommand(serviceUpCmd, serviceDownCmd, serviceStatusCmd, serviceLogsCmd)
	rootCmd.AddCommand(serviceCmd)
}
