package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDotEnvFiles lists optional local/secret dotenv files checked at startup
// in priority order. Earlier files win over later ones, and real OS/Render
// environment variables always take highest precedence and are never overwritten.
func DefaultDotEnvFiles(rootDir string) []string {
	files := []string{
		filepath.Join(rootDir, ".env"),
		filepath.Join(rootDir, ".env.turso"),
	}
	if secretEnv := "/etc/secrets/.env"; secretEnv != "" {
		files = append(files, secretEnv)
	}
	return files
}

// LoadDotEnv loads environment variables from optional dotenv files (defaulting to
// <rootDir>/.env, <rootDir>/.env.turso, and Render's /etc/secrets/.env) without
// overwriting variables already defined in the process environment.
// Missing files are ignored; returns the list of file paths that were loaded.
func LoadDotEnv(rootDir string, extraPaths ...string) ([]string, error) {
	paths := extraPaths
	if len(paths) == 0 {
		paths = DefaultDotEnvFiles(rootDir)
	}
	var loaded []string
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		ok, err := loadDotEnvFile(p, os.LookupEnv, os.Setenv)
		if err != nil {
			return loaded, err
		}
		if ok {
			loaded = append(loaded, p)
		}
	}
	return loaded, nil
}

func loadDotEnvFile(path string, lookup func(string) (string, bool), setenv func(string, string) error) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return false, nil
		}
		return false, fmt.Errorf("open env file %q: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	// Support long tokens/JSON credentials on a single line (up to 1 MiB).
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return false, fmt.Errorf("parse %q line %d: expected KEY=VALUE", path, lineNum)
		}
		key := strings.TrimSpace(line[:eq])
		if key == "" || strings.ContainsAny(key, " \t") {
			return false, fmt.Errorf("parse %q line %d: invalid key %q", path, lineNum, key)
		}
		val := strings.TrimSpace(line[eq+1:])
		val = unquoteDotEnvValue(val)

		// Never override variables already set in the environment (OS / Render / earlier file).
		if _, exists := lookup(key); exists {
			continue
		}
		if err := setenv(key, val); err != nil {
			return false, fmt.Errorf("set %s from %q: %w", key, path, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("read env file %q: %w", path, err)
	}
	return true, nil
}

func unquoteDotEnvValue(val string) string {
	if len(val) < 2 {
		return val
	}
	if val[0] == '\'' && val[len(val)-1] == '\'' {
		return val[1 : len(val)-1]
	}
	if val[0] == '"' && val[len(val)-1] == '"' {
		inner := val[1 : len(val)-1]
		r := strings.NewReplacer(
			`\n`, "\n",
			`\r`, "\r",
			`\t`, "\t",
			`\"`, `"`,
			`\\`, `\`,
		)
		return r.Replace(inner)
	}
	return val
}
