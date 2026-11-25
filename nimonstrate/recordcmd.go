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
	Short: "Start recording the page, --name names the folder under <store>/<host>/recordings",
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
	Short: "Stop recording and compose the video, --mp4 and --gif pick the formats, NIMON_RECORD_FORMAT",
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
	for _, root := range storeKinds("recordings") {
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

var recordListCmd = &cobra.Command{
	Use:   "list",
	Short: "Every recording in the store, every host",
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
	Use:   "export <id>",
	Short: "Compose a finished recording again from its kept frames, --format mp4 or gif, --no-zoom flat",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := args[0]
		if !filepath.IsAbs(dir) {
			found := filepath.Join(workDir(), dir)
			for _, root := range storeKinds("recordings") {
				if _, err := os.Stat(filepath.Join(root, dir)); err == nil {
					found = filepath.Join(root, dir)
				}
			}
			dir = found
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
