// Package folderlogin reads the account a Claude config folder is logged in as: the
// emailAddress of oauthAccount in the folder's state file, and no other field of it.
package folderlogin

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/silee-tools/claude-statusline/internal/statefile"
)

// StateFile is where Claude Code keeps the login of a config folder: .claude.json in
// CLAUDE_CONFIG_DIR, or in the home folder when CLAUDE_CONFIG_DIR is unset.
func StateFile(configDirEnv, home string) string {
	if configDirEnv != "" {
		return filepath.Join(configDirEnv, ".claude.json")
	}
	return filepath.Join(home, ".claude.json")
}

// CacheFile is where Email keeps its answer for stateFile, one file per state file.
func CacheFile(cacheDir, stateFile string) string {
	h := fnv.New64a()
	h.Write([]byte(stateFile))
	return filepath.Join(cacheDir, fmt.Sprintf("folder-login-%016x", h.Sum64()))
}

// Email is the login stateFile names, "" when it names none or cannot be read. Claude Code
// rewrites the file often and it runs to hundreds of kilobytes, so the answer is kept in
// cacheFile with the file's modification time and size, and the file is decoded again only
// when either changes.
func Email(stateFile, cacheFile string) string {
	f, err := statefile.OpenFollow(stateFile)
	if err != nil {
		return ""
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return ""
	}
	key := strconv.FormatInt(fi.ModTime().UnixNano(), 10) + " " + strconv.FormatInt(fi.Size(), 10)
	if b, err := statefile.Read(cacheFile); err == nil {
		if cachedKey, email, ok := strings.Cut(string(b), "\n"); ok && cachedKey == key {
			return email
		}
	}
	var state struct {
		OAuthAccount struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	if json.NewDecoder(f).Decode(&state) != nil {
		return ""
	}
	email := strings.TrimSpace(state.OAuthAccount.EmailAddress)
	_ = statefile.Write(cacheFile, []byte(key+"\n"+email))
	return email
}
