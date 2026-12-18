package nimonstrate

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

var (
	recordName   string
	recordMP4    bool
	recordGIF    bool
	recordNoZoom bool
	exportFormat string
)

var recordCmd = &cobra.Command{
	Use:     "record",
	Short:   "Record the session to frames, then compose mp4 and gif with the camera zoom applied",
	GroupID: groupRecord,
}

var recordStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start recording the page into the temp folder of the session, --name names the recording; record export keeps it",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("record.start", recordStartRequest{Name: recordName})(cmd, args)
	},
}

func formatsWanted() (bool, bool) {
	if recordMP4 || recordGIF {
		return recordMP4, recordGIF
	}
	formats := strings.ToLower(Setting("NIMON_RECORD_FORMAT"))
	return strings.Contains(formats, "mp4"), strings.Contains(formats, "gif")
}

var recordStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop recording and compose the video in the temp folder of the session, where it stays until the session closes, --mp4 and --gif pick the formats, NIMON_RECORD_FORMAT",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var reply recordReply
		if err := call("record.stop", nil, &reply); err != nil {
			return err
		}
		mp4, gif := formatsWanted()
		result, err := compose(reply.Dir, composeOptions{MP4: mp4, GIF: gif, NoZoom: recordNoZoom})
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), result)
	},
}

var recordStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Whether a recording runs, its name, frames and length",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return remote("record.status", nil)(cmd, args)
	},
}

type recordingRow struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Started  string  `json:"started"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
	MP4      bool    `json:"mp4"`
	GIF      bool    `json:"gif"`
}

func listRecordings() ([]recordingRow, error) {
	var rows []recordingRow
	for _, root := range append(tempKinds(cacheRecordings), storeKinds(cacheRecordings)...) {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(root, entry.Name())
			_, tl, err := readRecording(dir)
			if err != nil {
				continue
			}
			row := recordingRow{ID: dir, Name: tl.Name, Started: tl.Started.Format("2006-01-02 15:04:05"), Duration: tl.Duration, Frames: tl.Frames}
			_, mp4Err := os.Stat(filepath.Join(dir, tl.Name+".mp4"))
			_, gifErr := os.Stat(filepath.Join(dir, tl.Name+".gif"))
			row.MP4, row.GIF = mp4Err == nil, gifErr == nil
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
	return rows, nil
}

func keepRecording(dir string) (string, error) {
	if !inside(filepath.Join(tempRoot(), sessionsDirName), dir) {
		return dir, nil
	}
	if _, _, err := readRecording(dir); err != nil {
		return "", err
	}
	root, err := keepStore()
	if err != nil {
		return "", err
	}
	kept := filepath.Join(root, filepath.Base(filepath.Dir(filepath.Dir(dir))), cacheRecordings, filepath.Base(dir))
	return kept, moveTree(dir, kept)
}

func (r composeResult) keep() (composeResult, error) {
	kept, err := keepRecording(r.Dir)
	if err != nil {
		return r, err
	}
	moved := func(path string) string {
		if rel, err := filepath.Rel(r.Dir, path); path != "" && err == nil {
			return filepath.Join(kept, rel)
		}
		return path
	}
	r.MP4, r.GIF, r.Report = moved(r.MP4), moved(r.GIF), moved(r.Report)
	r.Dir = kept
	return r, nil
}

func keepComposed(text string) (composeResult, error) {
	var result composeResult
	if err := jsonInto(text, &result); err != nil {
		return result, err
	}
	return result.keep()
}

var recordListCmd = &cobra.Command{
	Use:   "list",
	Short: "Every recording, the temp ones of open sessions and the ones kept in the store, every host",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		rows, err := listRecordings()
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), rows)
	},
}

var recordExportCmd = &cobra.Command{
	Use:     "export <id>",
	Short:   "Keep a finished recording: move it from the temp folder of its session to <store>/<host>/recordings and compose it again from its frames, --format mp4 or gif, --no-zoom flat",
	Example: "  nimon record export 20261218-101500-checkout --format mp4,gif",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := args[0]
		if !filepath.IsAbs(dir) {
			found := filepath.Join(workDir(), dir)
			for _, root := range append(tempKinds(cacheRecordings), storeKinds(cacheRecordings)...) {
				if _, err := os.Stat(filepath.Join(root, dir)); err == nil {
					found = filepath.Join(root, dir)
				}
			}
			dir = found
		}
		dir, err := keepRecording(dir)
		if err != nil {
			return err
		}
		format := strings.ToLower(exportFormat)
		mp4 := format == "" || strings.Contains(format, "mp4")
		gif := strings.Contains(format, "gif")
		result, err := compose(dir, composeOptions{MP4: mp4, GIF: gif, NoZoom: recordNoZoom})
		if err != nil {
			return err
		}
		return printValue(cmd.OutOrStdout(), result)
	},
}

func init() {
	recordStartCmd.Flags().StringVar(&recordName, "name", "", "the recording name")
	recordStopCmd.Flags().BoolVar(&recordMP4, "mp4", false, "write an mp4")
	recordStopCmd.Flags().BoolVar(&recordGIF, "gif", false, "write a gif")
	recordStopCmd.Flags().BoolVar(&recordNoZoom, "no-zoom", false, "ignore the camera keyframes")
	recordExportCmd.Flags().StringVar(&exportFormat, "format", "mp4", "mp4, gif or mp4,gif")
	recordExportCmd.Flags().BoolVar(&recordNoZoom, "no-zoom", false, "ignore the camera keyframes")
	recordCmd.AddCommand(recordStartCmd, recordStopCmd, recordStatusCmd, recordListCmd, recordExportCmd)
	rootCmd.AddCommand(recordCmd)
}
