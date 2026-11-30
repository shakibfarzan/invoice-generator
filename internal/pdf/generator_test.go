package pdf

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// runIntegration runs GenerateFromHTML for tests that need a real browser.
// When no usable Chrome/Chromium can be started the test is skipped with an
// explicit reason instead of failing, so the suite stays green on machines
// without a browser (and in -short CI).
func runIntegration(t *testing.T, html, outputPath string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	err := GenerateFromHTML(ctx, html, outputPath)
	if errors.Is(err, ErrBrowserUnavailable) {
		t.Skipf("skipping: no usable Chrome/Chromium could be started (install Google Chrome or Chromium, or set %s): %v",
			chromeBinEnv, err)
	}
	if err != nil {
		t.Fatalf("GenerateFromHTML returned an error: %v", err)
	}
}

// mustGenerate is like runIntegration but never skips: use it when the test
// has already verified that a browser binary exists (e.g. via
// findBrowserExecutable), so a genuine regression in browser configuration
// fails the test instead of silently skipping.
func mustGenerate(t *testing.T, html, outputPath string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := GenerateFromHTML(ctx, html, outputPath); err != nil {
		t.Fatalf("GenerateFromHTML returned an error: %v", err)
	}
}

// findBrowserExecutable locates a browser the way a user would: an explicit
// CHROME_BIN first, then the standard install locations for this OS. It is
// test-only bookkeeping (production delegates to chromedp's own discovery)
// and exists so browser-dependent tests can skip with a reason.
func findBrowserExecutable() string {
	if bin := trimChromeBinQuotes(os.Getenv(chromeBinEnv)); bin != "" {
		if p, err := exec.LookPath(bin); err == nil {
			return p
		}
		return ""
	}

	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"headless_shell", "chromium", "google-chrome", "chrome",
		}
	case "windows":
		candidates = []string{
			"chrome.exe", "chrome",
			filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), `Google\Chrome\Application\chrome.exe`),
		}
	default:
		candidates = []string{
			"headless_shell", "headless-shell", "chromium", "chromium-browser",
			"google-chrome", "google-chrome-stable", "chrome",
		}
	}

	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// invoiceHTMLFilesInTemp lists files in os.TempDir that match the pattern the
// old implementation used (os.CreateTemp("", "invoice-*.html")). The PDF
// pipeline must never create them again.
func invoiceHTMLFilesInTemp(t *testing.T) map[string]bool {
	t.Helper()

	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatalf("cannot read %s: %v", os.TempDir(), err)
	}

	found := make(map[string]bool)
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "invoice-") && strings.HasSuffix(name, ".html") {
			found[name] = true
		}
	}
	return found
}

// ---------------------------------------------------------------------------
// Browser-free tests: rendering, cancellation, browser configuration
// ---------------------------------------------------------------------------

// TestRenderProducesSelfContainedHTML documents the contract the CDP
// pipeline relies on: the printed document must be fully self-contained, so
// no file:// URL, temporary file, or network access is ever needed.
func TestRenderProducesSelfContainedHTML(t *testing.T) {
	html := renderSample(t, 0)

	wants := []string{
		`dir="rtl"`,               // Persian right-to-left layout
		"شرکت نمونه",              // Persian content survives rendering
		"data:font/woff2;base64,", // fonts are embedded as data URIs
	}
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML does not contain %q", want)
		}
	}

	// No resource may be loaded from outside the document.
	for _, external := range []string{`src="http`, `src='http`, `url(http`} {
		if strings.Contains(html, external) {
			t.Errorf("rendered HTML loads an external resource (%q) — the document must be self-contained", external)
		}
	}
}

func TestGenerateFromHTMLRespectsCancellation(t *testing.T) {
	out := filepath.Join(t.TempDir(), "invoice.pdf")

	t.Run("already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := GenerateFromHTML(ctx, renderSample(t, 0), out)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected an error wrapping context.Canceled, got: %v", err)
		}
	})

	t.Run("deadline already exceeded", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()

		err := GenerateFromHTML(ctx, renderSample(t, 0), out)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("expected an error wrapping context.DeadlineExceeded, got: %v", err)
		}
	})

	// Neither attempt may produce an output file.
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("canceled generation must not write %s", out)
	}
}

func TestResolveBrowserExecPath(t *testing.T) {
	t.Run("unset falls back to chromedp default discovery", func(t *testing.T) {
		old, had := os.LookupEnv(chromeBinEnv)
		os.Unsetenv(chromeBinEnv)
		t.Cleanup(func() {
			if had {
				os.Setenv(chromeBinEnv, old)
			}
		})

		path, err := resolveBrowserExecPath()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if path != "" {
			t.Errorf("expected empty path (default discovery), got %q", path)
		}
	})

	t.Run("empty value falls back to default discovery", func(t *testing.T) {
		t.Setenv(chromeBinEnv, "   ")

		path, err := resolveBrowserExecPath()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if path != "" {
			t.Errorf("expected empty path (default discovery), got %q", path)
		}
	})

	t.Run("missing path reports a clear error", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "no-such-browser")
		t.Setenv(chromeBinEnv, missing)

		path, err := resolveBrowserExecPath()
		if err == nil {
			t.Fatal("expected an error for a nonexistent CHROME_BIN target")
		}
		if path != "" {
			t.Errorf("expected no path on error, got %q", path)
		}
		if !strings.Contains(err.Error(), chromeBinEnv) {
			t.Errorf("error must name %s, got: %v", chromeBinEnv, err)
		}
		if !strings.Contains(err.Error(), browserInstallHelp) {
			t.Errorf("error must contain the install guidance %q, got: %v", browserInstallHelp, err)
		}
	})

	t.Run("a directory is rejected", func(t *testing.T) {
		t.Setenv(chromeBinEnv, t.TempDir())

		if _, err := resolveBrowserExecPath(); err == nil {
			t.Error("expected an error when CHROME_BIN points at a directory")
		}
	})

	t.Run("path with spaces and surrounding quotes resolves", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("test creates a POSIX shell script as the fake browser")
		}

		bin := filepath.Join(t.TempDir(), "Chrome Browser", "chromium-bin")
		if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		// cmd.exe's `set VAR="value"` keeps the quotes in the value.
		t.Setenv(chromeBinEnv, `"`+bin+`"`)

		path, err := resolveBrowserExecPath()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if path != bin {
			t.Errorf("resolved path = %q, want %q", path, bin)
		}
	})

	t.Run("a non-executable file is rejected", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows does not use Unix permission bits; executability is checked differently")
		}

		file := filepath.Join(t.TempDir(), "not-executable")
		if err := os.WriteFile(file, []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv(chromeBinEnv, file)

		if _, err := resolveBrowserExecPath(); err == nil {
			t.Error("expected an error for a non-executable CHROME_BIN target")
		}
	})
}

// TestGenerateFromHTMLRejectsInvalidBrowserPath exercises the whole
// pipeline with a broken CHROME_BIN: the error must surface before any
// browser is launched and must tell the user how to fix it.
func TestGenerateFromHTMLRejectsInvalidBrowserPath(t *testing.T) {
	t.Setenv(chromeBinEnv, filepath.Join(t.TempDir(), "missing-chrome"))

	err := GenerateFromHTML(context.Background(), renderSample(t, 0),
		filepath.Join(t.TempDir(), "invoice.pdf"))
	if err == nil {
		t.Fatal("expected an error for a nonexistent CHROME_BIN target")
	}
	if !strings.Contains(err.Error(), chromeBinEnv) {
		t.Errorf("error must name %s, got: %v", chromeBinEnv, err)
	}
	if !strings.Contains(err.Error(), browserInstallHelp) {
		t.Errorf("error must contain the install guidance %q, got: %v", browserInstallHelp, err)
	}
	if errors.Is(err, ErrBrowserUnavailable) {
		t.Error("a broken CHROME_BIN is a configuration error, not a discovery failure")
	}
}

// TestBrowserStartupFailureIsActionable points CHROME_BIN at an executable
// that is not a browser. The process starts and dies immediately, so
// discovery succeeded but the browser never came up — the error must say so
// and must tell the user what to do.
func TestBrowserStartupFailureIsActionable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX shell script as a fake browser")
	}

	fake := filepath.Join(t.TempDir(), "chrome-lookalike")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(chromeBinEnv, fake)

	err := GenerateFromHTML(context.Background(), renderSample(t, 0),
		filepath.Join(t.TempDir(), "invoice.pdf"))
	if err == nil {
		t.Fatal("expected an error when CHROME_BIN is not a real browser")
	}
	if !errors.Is(err, ErrBrowserUnavailable) {
		t.Errorf("expected an error matching ErrBrowserUnavailable, got: %v", err)
	}
	if !strings.Contains(err.Error(), browserInstallHelp) {
		t.Errorf("error must contain the install guidance %q, got: %v", browserInstallHelp, err)
	}
	if !strings.Contains(err.Error(), fake) {
		t.Errorf("error must name the configured executable %q, got: %v", fake, err)
	}
}

// ---------------------------------------------------------------------------
// Integration tests: they launch a headless browser and skip (with a reason)
// when none can be started.
// ---------------------------------------------------------------------------

func TestGenerateFromHTMLWritesValidPDF(t *testing.T) {
	// A deeply nested output path also proves directories are auto-created.
	out := filepath.Join(t.TempDir(), "nested", "deep", "invoice.pdf")

	runIntegration(t, renderSample(t, 0), out)

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("cannot read generated PDF: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Errorf("output does not start with the PDF magic number (first bytes: %q)", preview(data, 32))
	}
	if len(data) < 1000 {
		t.Errorf("generated PDF is suspiciously small: %d bytes", len(data))
	}
}

func TestGenerateFromHTMLOverwritesExistingOutput(t *testing.T) {
	out := filepath.Join(t.TempDir(), "invoice.pdf")

	stale := []byte("stale content that must be replaced by a real PDF")
	if err := os.WriteFile(out, stale, 0o644); err != nil {
		t.Fatal(err)
	}

	runIntegration(t, renderSample(t, 0), out)

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("cannot read generated PDF: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Errorf("existing file was not replaced with a PDF (first bytes: %q)", preview(data, 32))
	}
	if bytes.Contains(data, []byte("stale content")) {
		t.Error("stale content survived the PDF write")
	}
}

// TestGenerateFromHTMLLeavesNoTemporaryHTMLFiles guards the core promise of
// the refactor: the HTML is transferred over CDP, so the pipeline must never
// drop invoice-*.html files into the temporary directory — regardless of
// what TMPDIR points at.
func TestGenerateFromHTMLLeavesNoTemporaryHTMLFiles(t *testing.T) {
	before := invoiceHTMLFilesInTemp(t)

	runIntegration(t, renderSample(t, 0), filepath.Join(t.TempDir(), "invoice.pdf"))

	for name := range invoiceHTMLFilesInTemp(t) {
		if !before[name] {
			t.Errorf("a temporary HTML file was created: %s", filepath.Join(os.TempDir(), name))
		}
	}
}

// TestGenerateFromHTMLEmbedsPersianFont checks that Persian text still
// reaches the PDF through the embedded Vazirmatn font. The literal Persian
// glyphs are stored as subsetted glyph IDs, so the font's BaseFont name and
// its ToUnicode CMap are what identify the embedded typeface.
func TestGenerateFromHTMLEmbedsPersianFont(t *testing.T) {
	out := filepath.Join(t.TempDir(), "invoice.pdf")

	runIntegration(t, renderSample(t, 0), out)

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("cannot read generated PDF: %v", err)
	}
	if !bytes.Contains(data, []byte("Vazirmatn")) {
		t.Error("generated PDF does not reference the embedded Vazirmatn font")
	}
	if !bytes.Contains(data, []byte("/ToUnicode")) {
		t.Error("generated PDF has no ToUnicode map — text extraction of Persian glyphs would fail")
	}
}

// TestGenerateFromHTMLUsesChromeBin pins the browser through CHROME_BIN and
// verifies the configured executable is what actually prints the PDF.
func TestGenerateFromHTMLUsesChromeBin(t *testing.T) {
	browser := findBrowserExecutable()
	if browser == "" {
		t.Skipf("no Chrome/Chromium found — install one or set %s to run this test", chromeBinEnv)
	}
	t.Setenv(chromeBinEnv, browser)

	out := filepath.Join(t.TempDir(), "invoice.pdf")
	mustGenerate(t, renderSample(t, 0), out)

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("cannot read generated PDF: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Errorf("output is not a PDF (first bytes: %q)", preview(data, 32))
	}
}

// TestGenerateFromHTMLChromeBinPathWithSpaces exercises the Windows-shaped
// case (a browser path containing spaces): CHROME_BIN points at an
// executable whose own path contains a space, created by wrapping the
// detected browser in a shell script inside a "Chrome Browser" directory.
//
// A wrapper script rather than a symlink, because launchers like
// /snap/bin/chromium dispatch on argv[0] — a symlink would rename argv[0]
// and break them for reasons unrelated to path spaces.
func TestGenerateFromHTMLChromeBinPathWithSpaces(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test creates a POSIX shell script as the browser wrapper")
	}

	browser := findBrowserExecutable()
	if browser == "" {
		t.Skipf("no Chrome/Chromium found — install one or set %s to run this test", chromeBinEnv)
	}

	spacedDir := filepath.Join(t.TempDir(), "Chrome Browser")
	if err := os.MkdirAll(spacedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(spacedDir, "browser with space")
	script := "#!/bin/sh\nexec '" + browser + "' \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(chromeBinEnv, wrapper)

	out := filepath.Join(t.TempDir(), "invoice.pdf")
	mustGenerate(t, renderSample(t, 0), out)

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("cannot read generated PDF: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Errorf("output is not a PDF (first bytes: %q)", preview(data, 32))
	}
}

// preview renders the first n bytes of data for error messages.
func preview(data []byte, n int) string {
	if len(data) < n {
		n = len(data)
	}
	return string(data[:n])
}
