package server

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	// AllowedBitrates is the fixed bitrate ladder in kbps.
	AllowedBitrates = []string{"500", "1000", "2000", "4000"}

	allowedBitrateSet = map[string]struct{}{
		"500":  {},
		"1000": {},
		"2000": {},
		"4000": {},
	}

	videoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// CountVideos verifies mediaDir exists and is a directory, and returns the
// number of top-level video directories found inside it.
func CountVideos(mediaDir string) (int, error) {
	info, err := os.Stat(mediaDir)
	if err != nil {
		return 0, fmt.Errorf("stat media dir %q: %w", mediaDir, err)
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("media dir %q is not a directory", mediaDir)
	}

	entries, err := os.ReadDir(mediaDir)
	if err != nil {
		return 0, fmt.Errorf("read media dir %q: %w", mediaDir, err)
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			count++
		}
	}
	return count, nil
}

// HasTraversal reports whether a raw URL path contains traversal sequences
// or separators that should be rejected before routing.
func HasTraversal(rawPath string) bool {
	lower := strings.ToLower(rawPath)
	if strings.Contains(lower, "..") ||
		strings.Contains(lower, `\`) ||
		strings.Contains(lower, "%2e") ||
		strings.Contains(lower, "%2f") ||
		strings.Contains(lower, "%5c") ||
		strings.ContainsRune(rawPath, 0) {
		return true
	}
	return false
}

// ValidateVideoID reports whether id is a safe video identifier.
func ValidateVideoID(id string) bool {
	return videoIDPattern.MatchString(id)
}

// ValidateBitrate reports whether bitrate is one of the allowed ladder values.
func ValidateBitrate(bitrate string) bool {
	_, ok := allowedBitrateSet[bitrate]
	return ok
}

// ParseMediaFilename validates the requested asset filename and returns its
// explicit Content-Type header value.
func ParseMediaFilename(name string) (contentType string, err error) {
	switch name {
	case "playlist.m3u8":
		return "application/vnd.apple.mpegurl", nil
	case "init.mp4":
		return "video/mp4", nil
	}

	if strings.HasPrefix(name, "chunk_") && strings.HasSuffix(name, ".m4s") {
		numStr := strings.TrimSuffix(strings.TrimPrefix(name, "chunk_"), ".m4s")
		if numStr == "" {
			return "", fmt.Errorf("invalid chunk number format")
		}
		for i := 0; i < len(numStr); i++ {
			if numStr[i] < '0' || numStr[i] > '9' {
				return "", fmt.Errorf("invalid chunk number format")
			}
		}
		if _, err := strconv.Atoi(numStr); err != nil {
			return "", fmt.Errorf("invalid chunk number format")
		}
		return "video/iso.segment", nil
	}

	return "", fmt.Errorf("invalid media filename")
}

// SafeMediaPath joins absBase with validated video segments and verifies the
// resulting path stays strictly inside absBase.
func SafeMediaPath(absBase, videoID, bitrate, filename string) (string, error) {
	target := filepath.Clean(filepath.Join(absBase, videoID, bitrate, filename))
	rel, err := filepath.Rel(absBase, target)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes media directory")
	}
	return target, nil
}
