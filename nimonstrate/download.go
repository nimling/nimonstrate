package nimonstrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/input"
	"github.com/nimling/nimbody/cli"
	"github.com/spf13/cobra"
)

type downloadRecord struct {
	File      string    `json:"file"`
	Suggested string    `json:"suggested"`
	URL       string    `json:"url"`
	Route     string    `json:"route"`
	Bytes     int64     `json:"bytes"`
	At        time.Time `json:"at"`
}

func (s *Session) downloadDir() (string, error) {
	page, _ := s.pageInfo()
	return storePath(false, page, "downloads")
}

func (s *Session) armDownloads() {
	dir, err := s.downloadDir()
	if err != nil {
		return
	}
	_ = browser.SetDownloadBehavior(browser.SetDownloadBehaviorBehaviorAllow).WithDownloadPath(dir).WithEventsEnabled(true).Do(s.browserExecutor())
}

func (s *Session) onDownload(guid string, filePath string) {
	s.mu.Lock()
	began := s.beganDL[guid]
	delete(s.beganDL, guid)
	route := ""
	s.mu.Unlock()
	url, _ := s.pageInfo()
	route = routeOfURL(url)
	record := downloadRecord{File: filePath, Suggested: began.Suggested, URL: began.URL, Route: route, At: time.Now()}
	if filePath == "" {
		if dir, err := s.downloadDir(); err == nil && began.Suggested != "" {
			record.File = filepath.Join(dir, began.Suggested)
		}
	}
	if info, err := os.Stat(record.File); err == nil {
		record.Bytes = info.Size()
	}
	if record.File != "" {
		sidecar := record.File + ".source.md"
		_ = os.WriteFile(sidecar, []byte("---\ndownload: "+yamlString(began.Suggested)+"\nurl: "+yamlString(began.URL)+"\nroute: "+yamlString(route)+"\nbytes: "+strconv.FormatInt(record.Bytes, 10)+"\nat: "+time.Now().Format(time.RFC3339)+"\n---\n\nDownloaded from "+url+" by a trigger on that page.\n"), 0o644)
	}
	s.mu.Lock()
	s.downloads = append(s.downloads, record)
	s.mu.Unlock()
}

func (s *Session) downloadList() []downloadRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]downloadRecord{}, s.downloads...)
}

func (s *Session) triggerDownload(target string) (*downloadRecord, error) {
	s.armDownloads()
	before := len(s.downloadList())
	wasRead := s.readOnly()
	if wasRead {
		s.mu.Lock()
		s.mode = modeWrite
		s.mu.Unlock()
	}
	_, err := s.click(target, input.Left, 1)
	if wasRead {
		s.mu.Lock()
		s.mode = modeRead
		s.mu.Unlock()
	}
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		list := s.downloadList()
		if len(list) > before {
			return &list[len(list)-1], nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil, cli.Refused("clicked "+target+" but no download began within 20s; it may not be a download trigger", "")
}

type downloadRequest struct {
	Target string `json:"target"`
}

var downloadCmd = &cobra.Command{
	Use:     "download <target>",
	Short:   "Click a target that triggers a file download and save the file under <store>/<host>/downloads, no native dialog",
	GroupID: groupBrowser,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("download", downloadRequest{Target: args[0]})(cmd, args)
	},
}

var downloadsCmd = &cobra.Command{
	Use:         "downloads",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "The files the session has downloaded, saved under <store>/<host>/downloads",
	GroupID:     groupBrowser,
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("downloads", nil)(cmd, args)
	},
}

func init() {
	ops["download"] = func(s *Session, payload json.RawMessage) (any, error) {
		request, err := decode[downloadRequest](payload)
		if err != nil {
			return nil, err
		}
		return s.triggerDownload(request.Target)
	}
	ops["downloads"] = func(s *Session, payload json.RawMessage) (any, error) {
		return s.downloadList(), nil
	}
	rootCmd.AddCommand(downloadCmd, downloadsCmd)
}
