package main

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Home is ~/.koati: the key, the log and the program itself live here.
func Home() string {
	if dir := os.Getenv("KOATI_HELPER_HOME"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".koati")
}

// WorkDir is where an assistant runs: ~/Koati, made on first use.
func WorkDir() string {
	if dir := os.Getenv("KOATI_HELPER_WORKDIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Koati")
}

// Settings are the two lines Koati's install script writes to helper.env.
type Settings struct {
	Key string
	URL string
}

// MCP is Koati's address for an assistant, on the same Koati the helper asks.
func (s Settings) MCP() string {
	return strings.TrimSuffix(s.URL, "/api/helper/check") + "/mcp/koati"
}

// Load reads ~/.koati/helper.env. The key is never printed.
func Load() (Settings, error) {
	path := filepath.Join(Home(), "helper.env")
	file, err := os.Open(path)
	if err != nil {
		return Settings{}, errors.New("Koati isn't set up on this computer yet: " + path + " is missing. Run the line from Koati's Settings → Your assistant again.")
	}
	defer file.Close()

	values := map[string]string{}
	scan := bufio.NewScanner(file)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(name)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}

	settings := Settings{Key: values["KOATI_HELPER_KEY"], URL: values["KOATI_HELPER_URL"]}
	if settings.Key == "" || settings.URL == "" {
		return Settings{}, errors.New(path + " needs KOATI_HELPER_KEY and KOATI_HELPER_URL.")
	}
	return settings, nil
}
