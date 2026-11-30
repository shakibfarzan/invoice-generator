package pdf

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// chromeBinEnv is the optional environment variable pointing at the browser
// executable to launch. When it is unset or empty, chromedp's built-in
// cross-platform discovery is used instead (it knows the standard install
// locations on Linux, Windows and macOS).
const chromeBinEnv = "CHROME_BIN"

// ErrBrowserUnavailable reports that no usable Chrome/Chromium browser could
// be started: discovery found nothing, or the executable configured through
// CHROME_BIN exists but does not run as a browser. Callers can match it with
// errors.Is to tell a missing browser apart from a rendering failure.
var ErrBrowserUnavailable = errors.New("no usable Chrome/Chromium browser")

// browserInstallHelp is appended to every browser startup failure so the
// error tells the user exactly what to do next.
const browserInstallHelp = "install Google Chrome or Chromium (any standard " +
	"installer or package), or set the " + chromeBinEnv + " environment " +
	"variable to the full path of the browser executable"

// resolveBrowserExecPath decides which browser binary to launch.
//
// When CHROME_BIN is unset or empty it returns an empty path, meaning "use
// chromedp's default discovery". When CHROME_BIN is set, the value is
// validated with exec.LookPath — the exact resolution os/exec will use later
// to start the process — so a missing, non-executable, or otherwise wrong
// path fails fast with a clear error instead of failing halfway through a
// print job.
//
// The value is passed around as a single string and never goes through a
// shell, so paths containing spaces (typical on Windows, e.g. "C:\Program
// Files\Google\Chrome\Application\chrome.exe") need no escaping. A matching
// pair of surrounding double quotes is stripped because cmd.exe's
// `set VAR="value"` keeps them in the value.
func resolveBrowserExecPath() (string, error) {
	raw, ok := os.LookupEnv(chromeBinEnv)
	if !ok || strings.TrimSpace(raw) == "" {
		return "", nil // chromedp's default discovery
	}

	path := trimChromeBinQuotes(raw)
	if path == "" {
		return "", fmt.Errorf("%s is set but does not name a browser executable; %s",
			chromeBinEnv, browserInstallHelp)
	}

	resolved, err := exec.LookPath(path)
	if err != nil {
		return "", fmt.Errorf("%s=%q is not a usable browser executable: %w; %s",
			chromeBinEnv, path, err, browserInstallHelp)
	}
	return resolved, nil
}

// trimChromeBinQuotes trims surrounding whitespace and one matching pair of
// double quotes from a CHROME_BIN value.
func trimChromeBinQuotes(v string) string {
	s := strings.TrimSpace(v)
	if len(s) >= 2 && strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}
