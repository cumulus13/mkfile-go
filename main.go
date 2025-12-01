// mkfile - Create blank files with notification support
// Cross-platform file creation utility with GNTP/Growl integration
//
// Author: Hadi Cahyadi (cumulus13@gmail.com)

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/atotto/clipboard"
	"github.com/hattya/go.notify/gntp"
)

const (
	Name   = "mkfile"
	Author = "Hadi Cahyadi (cumulus13@gmail.com)"
)

var Version = "2.0"

func init() {
	if v, err := loadVersionFromFile(); err == nil && v != "" {
		Version = v
	}
}

func loadVersionFromFile() (string, error) {
	// look for "VERSION" beside executable, then in current working directory
	execPath, err := os.Executable()
	var candidates []string
	if err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(execPath), "VERSION"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "VERSION"))
	}

	// tolerant regex: accepts "version=0.1.2", "version = '0.1.2'", "VERSION: \"0.1.2\"", etc.
	re := regexp.MustCompile(`(?i)^\s*version\s*(?:=|:)\s*["']?\s*([^"'#\s]+)\s*["']?`)

	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if m := re.FindStringSubmatch(line); len(m) > 1 {
				v := strings.TrimSpace(m[1])
				return v, nil
			}
		}
	}
	return "", fmt.Errorf("VERSION file not found")
}

var (
	gntpClient     *gntp.Client
	gntpClientOnce sync.Once
	gntpInitError  error
)

// FileCreator handles file creation with notification support
type FileCreator struct {
	iconPath string
	debug    bool
	useGntp  bool
}

func NewFileCreator(debug, useGntp bool) *FileCreator {
	execPath, _ := os.Executable()
	// try executable dir first, then working dir as fallback
	iconPath := filepath.Join(filepath.Dir(execPath), "mkfile.jpg")
	if _, err := os.Stat(iconPath); os.IsNotExist(err) {
		// try current working directory
		if wd, err2 := os.Getwd(); err2 == nil {
			alt := filepath.Join(wd, "mkfile.jpg")
			if _, err3 := os.Stat(alt); err3 == nil {
				iconPath = alt
			}
		}
	}
	return &FileCreator{
		iconPath: iconPath,
		debug:    debug,
		useGntp:  useGntp,
	}
}

// initGntp initializes GNTP client (called once)
func (fc *FileCreator) initGntp() error {
	if !fc.useGntp {
		return nil
	}

	gntpClientOnce.Do(func() {
		gntpClient = gntp.New()
		gntpClient.Server = "localhost:23053"
		gntpClient.Name = Name

		// Load application icon if exists (try jpg and png)
		tryPaths := []string{fc.iconPath}
		if strings.HasSuffix(strings.ToLower(fc.iconPath), ".jpg") {
			tryPaths = append(tryPaths, strings.TrimSuffix(fc.iconPath, ".jpg")+".png")
		} else {
			tryPaths = append(tryPaths, fc.iconPath+".png")
		}

		var loaded []byte
		for _, p := range tryPaths {
			if _, err := os.Stat(p); err == nil {
				data, err := os.ReadFile(p)
				if err == nil {
					loaded = data
					if fc.debug {
						fmt.Printf("Loaded icon from %s (%d bytes)\n", p, len(data))
					}
					break
				} else if fc.debug {
					fmt.Printf("Failed reading icon %s: %v\n", p, err)
				}
			} else if fc.debug {
				fmt.Printf("Icon not found at %s\n", p)
			}
		}
		if loaded != nil {
			gntpClient.Icon = loaded
		} else if fc.debug {
			fmt.Println("No icon loaded for GNTP (icon nil).")
		}

		notifications := []*gntp.Notification{
			{
				Name:        "create",
				DisplayName: "File Created",
				Enabled:     true,
			},
		}

		_, err := gntpClient.Register(notifications)
		if err != nil {
			gntpInitError = err
			if fc.debug {
				fmt.Printf("GNTP registration failed: %v\n", err)
			}
			gntpClient = nil
		}
	})

	return gntpInitError
}

// parseBraceExpansion parses brace expansion patterns
func (fc *FileCreator) parseBraceExpansion(text string) []string {
	pattern := regexp.MustCompile(`([^{]*)\{([^}]+)\}([^{]*)`)
	matches := pattern.FindStringSubmatch(text)

	if len(matches) == 0 {
		return []string{text}
	}

	prefix := matches[1]
	itemsStr := matches[2]
	suffix := matches[3]

	// Add separator if needed
	if prefix != "" && !strings.HasSuffix(prefix, "/") && !strings.HasSuffix(prefix, "\\") {
		prefix = prefix + "/"
	}

	// Split and process items
	parts := strings.Split(itemsStr, ",")
	var items []string

	for _, part := range parts {
		subItems := strings.Fields(strings.TrimSpace(part))
		items = append(items, subItems...)
	}

	// Expand into individual files
	var expanded []string
	for _, item := range items {
		if item != "" {
			filepath := fmt.Sprintf("%s%s%s", prefix, item, suffix)
			expanded = append(expanded, filepath)
		}
	}

	return expanded
}

// createFile creates a blank file
func (fc *FileCreator) createFile(filePath string) bool {
	// Create parent directories if needed
	dir := filePath
	if strings.Contains(filePath, "/") || strings.Contains(filePath, "\\") {
		dir = filePath[:strings.LastIndexAny(filePath, "/\\")]
		if err := os.MkdirAll(dir, 0755); err != nil {
			fmt.Printf("✗ Error creating directory for \"%s\": %v\n", filePath, err)
			return false
		}
	}

	// Create the file
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("✗ Error creating file \"%s\": %v\n", filePath, err)
		return false
	}
	file.Close()

	// Get absolute path
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		absPath = filePath
	}

	// Copy to clipboard
	if err := clipboard.WriteAll(absPath); err != nil {
		if fc.debug {
			fmt.Printf("Warning: Could not copy to clipboard: %v\n", err)
		}
	}

	// Send notification
	fc.notify(absPath)

	fmt.Printf("✓ File created: \"%s\"\n", absPath)
	return true
}

// notify sends GNTP notification
func (fc *FileCreator) notify(filepathArg string) {
	if !fc.useGntp || gntpClient == nil {
		return
	}

	// get filename
	filename := filepathArg
	if strings.Contains(filepathArg, "/") {
		parts := strings.Split(filepathArg, "/")
		filename = parts[len(parts)-1]
	} else if strings.Contains(filepathArg, "\\") {
		parts := strings.Split(filepathArg, "\\")
		filename = parts[len(parts)-1]
	}

	notification := &gntp.Notification{
		Name:  "create",
		Title: Name,
		Text:  fmt.Sprintf("File created: \"%s\"", filename),
	}

	// prefer using gntpClient.Icon if set, otherwise try file path
	if gntpClient.Icon != nil {
		notification.Icon = gntpClient.Icon
	} else if fc.iconPath != "" {
		if data, err := os.ReadFile(fc.iconPath); err == nil {
			notification.Icon = data
			if fc.debug {
				fmt.Printf("Attached icon from %s to notification\n", fc.iconPath)
			}
		} else if fc.debug {
			fmt.Printf("Could not attach icon from %s: %v\n", fc.iconPath, err)
		}
	}

	_, err := gntpClient.Notify(notification)
	if err != nil && fc.debug {
		fmt.Printf("Notification error: %v\n", err)
	}
}

// createFiles creates multiple files
func (fc *FileCreator) createFiles(files []string) int {
	successCount := 0
	var allFiles []string

	// Expand all brace patterns
	for _, fileArg := range files {
		if strings.Contains(fileArg, "{") && strings.Contains(fileArg, "}") {
			expanded := fc.parseBraceExpansion(fileArg)
			allFiles = append(allFiles, expanded...)
		} else {
			allFiles = append(allFiles, fileArg)
		}
	}

	// Create all files
	for _, filepath := range allFiles {
		if fc.createFile(filepath) {
			successCount++
		}
	}

	return successCount
}

// reconstructFiles reconstructs file arguments
func reconstructFiles(args []string) []string {
	joined := strings.Join(args, " ")

	var fileList []string
	var current strings.Builder
	inBraces := false

	for _, char := range joined {
		switch char {
		case '{':
			inBraces = true
			current.WriteRune(char)
		case '}':
			inBraces = false
			current.WriteRune(char)
		case ' ':
			if !inBraces {
				if current.Len() > 0 {
					fileList = append(fileList, current.String())
					current.Reset()
				}
			} else {
				current.WriteRune(char)
			}
		default:
			current.WriteRune(char)
		}
	}

	if current.Len() > 0 {
		fileList = append(fileList, current.String())
	}

	return fileList
}

func main() {
	// Define flags
	showVersion := flag.Bool("version", false, "Show version information")
	debug := flag.Bool("debug", false, "Show detailed error messages")
	noGntp := flag.Bool("no-gntp", false, "Disable GNTP/Growl notifications")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "mkfile v%s - Create blank files with notification support\n", Version)
		fmt.Fprintf(os.Stderr, "Author: %s\n\n", Author)
		fmt.Fprintf(os.Stderr, "Usage: mkfile [OPTIONS] FILE...\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  mkfile file.txt                       # Create single file\n")
		fmt.Fprintf(os.Stderr, "  mkfile file1.txt file2.py file3       # Create multiple files\n")
		fmt.Fprintf(os.Stderr, "  mkfile dir/subdir/file.txt            # Create with directories\n")
		fmt.Fprintf(os.Stderr, "  mkfile dir/{a,b,c}.txt                # Brace expansion\n")
		fmt.Fprintf(os.Stderr, "  mkfile dotenv/{__init__.py,core.py}   # Create package structure\n")
		fmt.Fprintf(os.Stderr, "\nNote: GNTP notifications require Growl for Windows or compatible client.\n")
	}

	flag.Parse()

	// Show version
	if *showVersion {
		fmt.Printf("mkfile v%s by %s\n", Version, Author)
		os.Exit(0)
	}

	// Show help if no arguments
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(0)
	}

	// Get file arguments
	files := flag.Args()
	fileList := reconstructFiles(files)

	// Create FileCreator
	useGntp := !*noGntp
	creator := NewFileCreator(*debug, useGntp)

	// Initialize GNTP
	if err := creator.initGntp(); err != nil && *debug {
		fmt.Printf("GNTP init error: %v\n", err)
	}

	// Create files
	successCount := creator.createFiles(fileList)

	// Calculate total expected
	totalExpected := 0
	for _, f := range fileList {
		if strings.Contains(f, "{") && strings.Contains(f, "}") {
			totalExpected += len(creator.parseBraceExpansion(f))
		} else {
			totalExpected++
		}
	}

	fmt.Printf("\n%d/%d file(s) created successfully\n", successCount, totalExpected)

	if successCount == totalExpected {
		os.Exit(0)
	} else {
		os.Exit(1)
	}
}
