package nimonstrate

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const (
	cacheProfiles   = "profiles"
	cacheDiskCache  = "disk-cache"
	cacheShots      = "shots"
	cacheRecordings = "recordings"
	cacheDownloads  = "downloads"
	cacheResults    = "test-results"
	cacheSite       = "site"
	cacheStrays     = "strays"
	cachePointers   = "pointers"
	cacheLegacy     = "legacy"
	whereTemp       = "temp"
	whereStore      = "store"
	whereLegacy     = "legacy"
	never           = time.Duration(-1)
)

var homeFolders = map[string]bool{"run": true, "storage": true, "completions": true, "plugin": true, profilesDirName: true}

type sweepScope struct {
	Strays   bool
	Temp     bool
	Results  bool
	Stored   bool
	Legacy   bool
	Pointers bool
	Kinds    map[string]bool
	StrayAge time.Duration
	Sized    bool
	Plan     bool
}

type cacheItem struct {
	Kind  string `json:"kind"`
	Where string `json:"where"`
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	PID   int    `json:"pid,omitempty"`
	Bytes int64  `json:"bytes"`
	Size  string `json:"size"`
	with  string
}

type cacheRow struct {
	Kind  string `json:"kind"`
	Where string `json:"where"`
	Path  string `json:"path"`
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
	Size  string `json:"size"`
}

type cacheUse struct {
	profiles map[string]bool
	caches   map[string]bool
	sessions map[string]bool
	legacy   map[string]bool
}

func treeBytes(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func byteSize(bytes int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(bytes)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return strconv.FormatInt(bytes, 10) + " B"
	}
	return strconv.FormatFloat(value, 'f', 1, 64) + " " + units[unit]
}

func topName(profile string) string {
	name, _, _ := strings.Cut(filepath.ToSlash(profile), "/")
	return name
}

func subDirs(root string) []string {
	entries, _ := os.ReadDir(root)
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

func legacyCacheRoot() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "nimon"), nil
}

func cacheInUse(gone map[int]bool) (cacheUse, bool) {
	used := cacheUse{profiles: map[string]bool{}, caches: map[string]bool{}, sessions: map[string]bool{}, legacy: map[string]bool{}}
	listing, err := processListing()
	if err != nil {
		return used, false
	}
	for _, process := range profileProcesses(listing, profileRoots()) {
		if !gone[process.PID] {
			used.profiles[filepath.Join(process.Root, topName(process.Profile))] = true
		}
	}
	if root, err := legacyRoot(); err == nil {
		for _, process := range profileProcesses(listing, []string{root}) {
			used.legacy[topName(process.Profile)] = true
		}
	}
	for _, entry := range readRegistry() {
		if entry.State == stateDead {
			continue
		}
		used.sessions[entry.Session] = true
		if entry.Profile != "" {
			used.profiles[profilePath(topName(entry.Profile))] = true
		}
	}
	for _, claim := range readClaims() {
		used.sessions[claim.Session] = true
		if claim.Profile != "" {
			used.profiles[profilePath(topName(claim.Profile))] = true
		}
	}
	for profile := range used.profiles {
		used.caches[diskCachePath(profile)] = true
	}
	return used, true
}

func (used cacheUse) holds(item cacheItem) bool {
	switch {
	case item.Where == whereLegacy:
		_, name, _ := strings.Cut(item.Name, "/")
		return used.legacy[name]
	case item.Kind == cacheProfiles:
		return used.profiles[item.Path]
	case item.Kind == cacheDiskCache:
		return used.caches[item.Path]
	case item.Where == whereTemp && filepath.Dir(item.Path) == filepath.Join(tempRoot(), runsDirName):
		info, err := os.Stat(item.Path)
		return err == nil && time.Since(info.ModTime()) < runKeepAge
	case item.Where == whereTemp && sessionKinds[item.Kind]:
		session, _, _ := strings.Cut(item.Name, "/")
		return used.sessions[session]
	}
	return false
}

func tempHoldings() []cacheItem {
	var out []cacheItem
	root := tempRoot()
	for _, name := range subDirs(filepath.Join(root, profilesDirName)) {
		path := filepath.Join(root, profilesDirName, name)
		out = append(out, cacheItem{Kind: cacheProfiles, Where: whereTemp, Name: name, Path: path, with: diskCachePath(path)})
	}
	for _, name := range subDirs(filepath.Join(root, diskCacheDirName)) {
		out = append(out, cacheItem{Kind: cacheDiskCache, Where: whereTemp, Name: name, Path: filepath.Join(root, diskCacheDirName, name)})
	}
	for _, session := range subDirs(filepath.Join(root, sessionsDirName)) {
		for _, host := range subDirs(filepath.Join(root, sessionsDirName, session)) {
			for _, kind := range subDirs(filepath.Join(root, sessionsDirName, session, host)) {
				out = append(out, cacheItem{Kind: kind, Where: whereTemp, Name: session + "/" + host, Path: filepath.Join(root, sessionsDirName, session, host, kind)})
			}
		}
	}
	for _, name := range subDirs(filepath.Join(root, runsDirName)) {
		out = append(out, cacheItem{Kind: cacheShots, Where: whereTemp, Name: runsDirName + "/" + name, Path: filepath.Join(root, runsDirName, name)})
	}
	for _, name := range subDirs(filepath.Join(root, resultsDirName)) {
		out = append(out, cacheItem{Kind: cacheResults, Where: whereTemp, Name: name, Path: filepath.Join(root, resultsDirName, name)})
	}
	return out
}

func storeHoldings(root string) []cacheItem {
	var out []cacheItem
	for _, name := range subDirs(filepath.Join(root, profilesDirName)) {
		path := filepath.Join(root, profilesDirName, name)
		out = append(out, cacheItem{Kind: cacheProfiles, Where: whereStore, Name: name, Path: path, with: diskCachePath(path)})
	}
	for _, host := range subDirs(root) {
		if host == profilesDirName {
			continue
		}
		if storeFolders[host] {
			out = append(out, cacheItem{Kind: host, Where: whereStore, Name: host, Path: filepath.Join(root, host)})
			continue
		}
		entries, _ := os.ReadDir(filepath.Join(root, host))
		for _, entry := range entries {
			kind := cacheSite
			if entry.IsDir() {
				kind = entry.Name()
			}
			out = append(out, cacheItem{Kind: kind, Where: whereStore, Name: host + "/" + entry.Name(), Path: filepath.Join(root, host, entry.Name())})
		}
	}
	return out
}

func legacyHoldings() []cacheItem {
	var out []cacheItem
	home, err := settings.Home()
	if err != nil {
		return nil
	}
	for _, name := range subDirs(filepath.Join(home, profilesDirName)) {
		out = append(out, cacheItem{Kind: cacheLegacy, Where: whereLegacy, Name: profilesDirName + "/" + name, Path: filepath.Join(home, profilesDirName, name)})
	}
	for _, name := range subDirs(home) {
		if !homeFolders[name] {
			out = append(out, cacheItem{Kind: cacheLegacy, Where: whereLegacy, Name: name, Path: filepath.Join(home, name)})
		}
	}
	if caches, err := legacyCacheRoot(); err == nil {
		for _, name := range subDirs(caches) {
			out = append(out, cacheItem{Kind: cacheLegacy, Where: whereLegacy, Name: cacheDiskCache + "/" + name, Path: filepath.Join(caches, name)})
		}
	}
	return out
}

func deadPointers() []cacheItem {
	var out []cacheItem
	pointers := readPointers()
	for _, store := range pointers.Stores {
		if !fileExists(store) {
			out = append(out, cacheItem{Kind: cachePointers, Where: whereStore, Name: store, Path: store})
		}
	}
	for _, profile := range pointers.Profiles {
		if !fileExists(profile.Path) {
			out = append(out, cacheItem{Kind: cachePointers, Where: whereStore, Name: profile.Name, Path: profile.Path})
		}
	}
	return out
}

func dropPointers() {
	pointers := readPointers()
	kept := storePointers{}
	for _, store := range pointers.Stores {
		if fileExists(store) {
			kept.Stores = append(kept.Stores, store)
		}
	}
	for _, profile := range pointers.Profiles {
		if fileExists(profile.Path) {
			kept.Profiles = append(kept.Profiles, profile)
		}
	}
	if len(kept.Stores) != len(pointers.Stores) || len(kept.Profiles) != len(pointers.Profiles) {
		_ = kept.write()
	}
}

func (scope sweepScope) wants(item cacheItem) bool {
	switch item.Where {
	case whereLegacy:
		return scope.Legacy
	case whereStore:
		return scope.Stored || scope.Kinds[item.Kind]
	}
	if item.Kind == cacheResults {
		return scope.Results
	}
	return scope.Temp && (len(scope.Kinds) == 0 || scope.Kinds[item.Kind])
}

func (scope sweepScope) take(item cacheItem) cacheItem {
	paths := []string{item.Path}
	if item.with != "" {
		paths = append(paths, item.with)
	}
	if scope.Sized {
		for _, path := range paths {
			item.Bytes += treeBytes(path)
		}
	}
	item.Size = byteSize(item.Bytes)
	if scope.Plan {
		return item
	}
	for _, path := range paths {
		_ = os.RemoveAll(path)
	}
	if item.Where == whereTemp && sessionKinds[item.Kind] && filepath.Dir(item.Path) != filepath.Join(tempRoot(), runsDirName) {
		host := filepath.Dir(item.Path)
		_ = os.Remove(host)
		_ = os.Remove(filepath.Dir(host))
	}
	return item
}

func (scope sweepScope) strays() []cacheItem {
	var out []cacheItem
	for _, stray := range agedStrays(strayBrowsers(readRegistry()), scope.StrayAge) {
		out = append(out, cacheItem{Kind: cacheStrays, Where: whereTemp, Name: stray.Profile, PID: stray.BrowserPID, Size: byteSize(0)})
		if !scope.Plan {
			reap(stray, true)
		}
	}
	return out
}

func sweepCache(scope sweepScope) []cacheItem {
	if !scope.Plan {
		defer lockRun()()
	}
	items := []cacheItem{}
	gone := map[int]bool{}
	if scope.Strays {
		for _, stray := range scope.strays() {
			gone[stray.PID] = true
			items = append(items, stray)
		}
	}
	held := tempHoldings()
	if scope.Stored || len(scope.Kinds) > 0 {
		for _, store := range readPointers().Stores {
			held = append(held, storeHoldings(store)...)
		}
	}
	if scope.Legacy {
		held = append(held, legacyHoldings()...)
	}
	used, listed := cacheInUse(gone)
	taken := map[string]bool{}
	for _, item := range held {
		if !listed || !scope.wants(item) || used.holds(item) || taken[item.Path] {
			continue
		}
		taken[item.Path], taken[item.with] = true, true
		items = append(items, scope.take(item))
	}
	if scope.Pointers {
		for _, pointer := range deadPointers() {
			pointer.Size = byteSize(0)
			items = append(items, pointer)
		}
		if !scope.Plan {
			dropPointers()
		}
	}
	return items
}

func sweepStrays() {
	sweepCache(sweepScope{Strays: true, StrayAge: strayAge()})
}

func sweepFiles() {
	sweepCache(sweepScope{Temp: true, Pointers: true})
}

func cacheRows() []cacheRow {
	var rows []cacheRow
	at := map[string]int{}
	count := func(item cacheItem, path string) {
		key := item.Where + "|" + path + "|" + item.Kind
		index, found := at[key]
		if !found {
			index = len(rows)
			at[key] = index
			rows = append(rows, cacheRow{Kind: item.Kind, Where: item.Where, Path: path})
		}
		if item.Path == "" {
			return
		}
		rows[index].Count++
		rows[index].Bytes += treeBytes(item.Path)
	}
	for _, kind := range []string{cacheProfiles, cacheDiskCache, cacheShots, cacheRecordings, cacheDownloads, cacheResults} {
		count(cacheItem{Kind: kind, Where: whereTemp}, tempRoot())
	}
	for _, item := range tempHoldings() {
		count(item, tempRoot())
	}
	for _, store := range readPointers().Stores {
		for _, item := range storeHoldings(store) {
			count(item, store)
		}
	}
	home, _ := settings.Home()
	count(cacheItem{Kind: cacheLegacy, Where: whereLegacy}, home)
	for _, item := range legacyHoldings() {
		count(item, home)
	}
	for index := range rows {
		rows[index].Size = byteSize(rows[index].Bytes)
	}
	return rows
}

var cacheFlags struct {
	Profiles   bool
	DiskCache  bool
	Shots      bool
	Recordings bool
	Strays     bool
	Stored     bool
	Legacy     bool
}

func deleteScope() sweepScope {
	scope := sweepScope{Sized: true, Pointers: true, StrayAge: strayAge(), Strays: cacheFlags.Strays, Stored: cacheFlags.Stored, Legacy: cacheFlags.Legacy, Kinds: map[string]bool{}}
	for kind, named := range map[string]bool{cacheProfiles: cacheFlags.Profiles, cacheDiskCache: cacheFlags.DiskCache, cacheShots: cacheFlags.Shots, cacheRecordings: cacheFlags.Recordings} {
		if named {
			scope.Kinds[kind] = true
		}
	}
	scope.Temp = len(scope.Kinds) > 0
	if !scope.Temp && !scope.Strays && !scope.Legacy {
		scope.Temp, scope.Results, scope.Strays = true, true, true
	}
	return scope
}

func reportSweep(cmd *cobra.Command, scope sweepScope, verb string) []cacheItem {
	items := sweepCache(scope)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Where != items[j].Where {
			return items[i].Where > items[j].Where
		}
		return items[i].Kind < items[j].Kind
	})
	var freed int64
	for _, item := range items {
		freed += item.Bytes
	}
	cmd.PrintErrln(verb + " " + strconv.Itoa(len(items)) + ", " + byteSize(freed))
	return items
}

func planCacheDelete(cmd *cobra.Command, args []string) (any, error) {
	scope := deleteScope()
	scope.Plan = true
	return reportSweep(cmd, scope, "would remove"), nil
}

var cacheCmd = &cobra.Command{
	Use:     "cache",
	Short:   "What nimon holds on this machine: the temp data of sessions, every store folder that keeps what was marked as stored, and what an older build left; and the sweep that removes what no session uses",
	GroupID: groupProject,
}

var cacheGetCmd = &cobra.Command{
	Use:         "get",
	Annotations: map[string]string{"mcp": "read"},
	Short:       "What nimon holds on this machine, one row per kind and place with count and size: the temp data, each store folder with its path, and legacy, what an older build left in the home folder",
	Example:     "  nimon cache get --json",
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return printValue(cmd.OutOrStdout(), cacheRows())
	},
}

var cacheDeleteCmd = &cobra.Command{
	Use:         "delete [--profiles --disk-cache --shots --recordings --strays] [--stored] [--legacy] [--plan]",
	Annotations: map[string]string{"mcp": "destructive"},
	Short:       "Remove the temp data no session uses and quit stray browsers, and print what was removed and the bytes freed; stored data only when a kind flag or --stored names it, legacy only with --legacy; --plan prints what would be removed and stops",
	Example:     "  nimon cache delete --plan\n  nimon cache delete --shots --recordings\n  nimon cache delete --legacy --plan",
	Args:        cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return printValue(cmd.OutOrStdout(), reportSweep(cmd, deleteScope(), "removed"))
	},
}

func init() {
	cacheDeleteCmd.Flags().BoolVar(&cacheFlags.Profiles, "profiles", false, "only profiles, each with its disk cache: the temp ones and the stored ones in every store, never one a browser runs on or a session uses")
	cacheDeleteCmd.Flags().BoolVar(&cacheFlags.DiskCache, "disk-cache", false, "only the browser disk cache of every profile no browser runs on and no session uses")
	cacheDeleteCmd.Flags().BoolVar(&cacheFlags.Shots, "shots", false, "only shots: the temp ones of sessions that are gone and the stored ones in every store")
	cacheDeleteCmd.Flags().BoolVar(&cacheFlags.Recordings, "recordings", false, "only recordings: the temp ones of sessions that are gone and the stored ones in every store")
	cacheDeleteCmd.Flags().BoolVar(&cacheFlags.Strays, "strays", false, "only quit the browsers on a nimon profile no session holds that ran longer than NIMON_IDLE")
	cacheDeleteCmd.Flags().BoolVar(&cacheFlags.Stored, "stored", false, "also everything kept in every store folder, every kind, never a profile a browser runs on")
	cacheDeleteCmd.Flags().BoolVar(&cacheFlags.Legacy, "legacy", false, "only what an older build left: the profiles and per host folders in the home folder and its disk caches, never a profile a browser runs on")
	settings.PutPlan(cacheDeleteCmd, planCacheDelete)
	cacheCmd.AddCommand(cacheGetCmd, cacheDeleteCmd)
	rootCmd.AddCommand(cacheCmd)
}
