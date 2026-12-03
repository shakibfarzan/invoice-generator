package pdf

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"invoice-generator/internal/config"
	"invoice-generator/internal/invoice"
)

// A4 page size in inches, which is what Chromium's Page.printToPDF expects.
const (
	a4WidthInches  = 8.27
	a4HeightInches = 11.69

	// documentReadyTimeout bounds how long the renderer waits for the
	// injected document to become printable: DOM load, embedded fonts and
	// images. Every resource in the invoice is an inline data URI, so
	// readiness normally takes well under a second; the bound only guards
	// against a document that never finishes loading, it always stays inside
	// the caller's overall timeout (60s in the CLI), and when it expires the
	// print fails with a clear error instead of capturing a half-rendered
	// page.
	documentReadyTimeout = 20 * time.Second

	// documentReadyPollInterval is how often the readiness predicate is
	// re-evaluated. A timer (not requestAnimationFrame) keeps this
	// deterministic in headless tabs, where frame production can be
	// throttled.
	documentReadyPollInterval = 100 * time.Millisecond
)

// Generate renders the invoice to PDF and writes it to outputPath, creating
// the parent directory if it does not exist.
//
// Items must already be priced (invoice.ComputeItemPrices) and total must
// already be calculated (invoice.CalculateTotal); the PDF layer never
// computes business values. company carries the seller's branding (name,
// contact, logo) from configuration; a zero value produces an unbranded
// invoice.
//
// The caller controls cancellation and timeouts through ctx.
func Generate(ctx context.Context, inv invoice.Invoice, total int64, outputPath string, company config.Company) error {
	html, err := Render(NewView(inv, total, company))
	if err != nil {
		return err
	}
	return GenerateFromHTML(ctx, html, outputPath)
}

// GenerateBytes renders the view and prints it to PDF in memory.
func GenerateBytes(ctx context.Context, view View) ([]byte, error) {
	html, err := Render(view)
	if err != nil {
		return nil, err
	}
	return printHTMLToPDF(ctx, html)
}

// GenerateFromHTML prints an already rendered HTML document to outputPath,
// creating the parent directory if it does not exist.
//
// The HTML never touches the filesystem. It is handed to a fresh headless
// Chromium over the Chrome DevTools Protocol (Page.setDocumentContent),
// waited on until it is actually printable, and printed with
// Page.printToPDF — all in memory. That keeps the pipeline independent of
// the operating system, the temporary directory layout, and Chromium builds
// that cannot read files outside their own sandbox (e.g. Snap-confined
// Chromium): there is no file:// URL and no temporary HTML file anywhere.
//
// The browser executable comes from CHROME_BIN when set, otherwise from
// chromedp's default discovery (see resolveBrowserExecPath). The browser
// process is tied to ctx and always cleaned up before this returns.
func GenerateFromHTML(ctx context.Context, html, outputPath string) error {
	data, err := printHTMLToPDF(ctx, html)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("failed to create output directory %q: %w", filepath.Dir(outputPath), err)
	}

	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return fmt.Errorf("failed to write PDF %q: %w", outputPath, err)
	}
	return nil
}

// printHTMLToPDF runs the four phases of the PDF pipeline against a single
// headless browser and returns the printed bytes:
//
//  1. start the browser and open about:blank,
//  2. inject the rendered HTML into the current frame,
//  3. wait until the document is printable (DOM, fonts, images),
//  4. print with Page.printToPDF.
//
// Each phase wraps its failures with a message naming the phase, so callers
// can tell a startup problem from an injection or printing problem. Context
// cancellation propagates through every phase: chromedp checks ctx on each
// CDP command, and a cancelled caller context is reported (with %w) in place
// of whatever error the shutting-down browser produced.
//
// Margins are zero because the template's CSS box owns the page padding;
// letting both Chromium and CSS add margins would double them.
func printHTMLToPDF(ctx context.Context, html string) ([]byte, error) {
	// Fail fast (and without starting anything) when the caller already
	// gave up.
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("PDF generation canceled before browser start: %w", err)
	}

	execPath, err := resolveBrowserExecPath()
	if err != nil {
		return nil, err
	}

	// chromedp's default allocator options, copied — the package-level
	// array must never be modified. When CHROME_BIN is set, ExecPath pins
	// the executable; otherwise setup falls through to chromedp's own
	// cross-platform discovery.
	allocOpts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	if execPath != "" {
		allocOpts = append(allocOpts, chromedp.ExecPath(execPath))
	}

	allocCtx, allocCancel := chromedp.NewExecAllocator(ctx, allocOpts...)
	defer allocCancel()

	browserCtx, browserCancel := chromedp.NewContext(allocCtx)
	defer browserCancel()
	// Defers run last-in-first-out: the tab/browser is closed first, then
	// the allocator waits for the process to exit and removes its profile,
	// so no browser process or temp profile is ever leaked.

	// Phase 1: the first Run allocates the browser process, then opens a
	// blank page to inject into.
	if err := chromedp.Run(browserCtx, chromedp.Navigate("about:blank")); err != nil {
		return nil, describeBrowserStartError(browserCtx, ctx, execPath, err)
	}

	// Phase 2: inject the HTML straight into the page — no file, no data:
	// URL, no navigation.
	if err := chromedp.Run(browserCtx, chromedp.ActionFunc(func(ctx context.Context) error {
		return injectHTML(ctx, html)
	})); err != nil {
		return nil, fmt.Errorf("failed to inject the rendered HTML into the browser: %w", err)
	}

	// Phase 3: do not print yet — wait for the DOM, the embedded fonts and
	// every image to settle, and force a layout so styles are applied.
	if err := chromedp.Run(browserCtx,
		chromedp.PollFunction(documentReadyPredicate, nil,
			chromedp.WithPollingInterval(documentReadyPollInterval),
			chromedp.WithPollingTimeout(documentReadyTimeout)),
	); err != nil {
		if errors.Is(err, chromedp.ErrPollingTimeout) {
			return nil, fmt.Errorf(
				"document did not become ready for printing within %s (DOM, fonts or images never finished loading): %w",
				documentReadyTimeout, err)
		}
		return nil, fmt.Errorf("failed while waiting for the document to become ready: %w", err)
	}

	// Phase 4: print to PDF.
	var data []byte
	if err := chromedp.Run(browserCtx, chromedp.ActionFunc(func(ctx context.Context) error {
		buf, _, err := page.PrintToPDF().
			WithPrintBackground(true).
			WithPaperWidth(a4WidthInches).
			WithPaperHeight(a4HeightInches).
			WithMarginTop(0).
			WithMarginBottom(0).
			WithMarginLeft(0).
			WithMarginRight(0).
			Do(ctx)
		if err != nil {
			return err
		}
		data = buf
		return nil
	})); err != nil {
		return nil, fmt.Errorf("failed to print the PDF with headless Chromium: %w", err)
	}

	return data, nil
}

// injectHTML replaces the current frame's document with html using the CDP
// Page.setDocumentContent command. The frame ID of the active page is read
// from Page.getFrameTree, so this works identically on every platform.
func injectHTML(ctx context.Context, html string) error {
	frameTree, err := page.GetFrameTree().Do(ctx)
	if err != nil {
		return fmt.Errorf("frame lookup failed: %w", err)
	}
	if frameTree == nil || frameTree.Frame == nil {
		return errors.New("frame lookup returned no active frame")
	}
	if err := page.SetDocumentContent(frameTree.Frame.ID, html).Do(ctx); err != nil {
		return fmt.Errorf("Page.setDocumentContent failed: %w", err)
	}
	return nil
}

// describeBrowserStartError translates a failure of the first Run — which
// allocates the browser process — into an error that says what actually went
// wrong and what to do about it.
func describeBrowserStartError(browserCtx context.Context, callerCtx context.Context, execPath string, err error) error {
	// The caller cancelled or timed out: that is the real cause, whatever
	// the browser reported while being torn down.
	if callerErr := callerCtx.Err(); callerErr != nil {
		return fmt.Errorf("PDF generation canceled while starting the browser: %w", callerErr)
	}
	if c := chromedp.FromContext(browserCtx); c != nil && c.Browser != nil {
		// The process came up; opening the page is what failed.
		return fmt.Errorf("failed to open a blank page in the browser: %w", err)
	}
	// The browser process never started. Do not fall back to anything
	// silently — tell the user how to get a working browser.
	where := "the browser found on this system"
	if execPath != "" {
		where = fmt.Sprintf("the browser configured via %s (%s)", chromeBinEnv, execPath)
	}
	return fmt.Errorf("%w: failed to start %s: %w; %s", ErrBrowserUnavailable, where, err, browserInstallHelp)
}

// documentReadyPredicate is evaluated inside the page, over and over, until
// it resolves to true. It is an async function: chromedp's PollFunction
// awaits the returned promise, so every step below can wait for an event
// without blocking Go, and a false result simply schedules the next check.
//
// The predicate never hangs: each await has a local fallback timer, so the
// poll keeps ticking and the whole wait is bounded by
// documentReadyTimeout — a deterministic deadline instead of an arbitrary
// sleep.
const documentReadyPredicate = `async () => {
	const doc = document;

	// 1. DOM: wait for the load event (all subresources settled). If the
	//    document is already complete, skip the wait altogether.
	if (doc.readyState !== "complete") {
		await new Promise((resolve) => {
			const done = () => resolve();
			window.addEventListener("load", done, { once: true });
			// Re-checking after registering closes the race where load
			// fired between the test above and the listener.
			if (doc.readyState === "complete") done();
			setTimeout(done, 3000); // never hang on a stuck load event
		});
	}

	// 2. Fonts: document.fonts.ready resolves once every pending @font-face
	//    load finished. The Vazirmatn faces are inline data URIs, so this is
	//    quick; while fonts are still loading the final check below keeps
	//    the poll alive rather than printing with fallback glyphs.
	if (doc.fonts) {
		await Promise.race([
			doc.fonts.ready,
			new Promise((resolve) => setTimeout(resolve, 3000)),
		]);
	}

	// 3. Images: every <img> must be settled (loaded or failed).
	const images = Array.prototype.slice.call(doc.images || []);
	await Promise.all(
		images.map((img) =>
			img.complete
				? null
				: new Promise((resolve) => {
						img.addEventListener("load", resolve, { once: true });
						img.addEventListener("error", resolve, { once: true });
						setTimeout(resolve, 3000);
				  })
		)
	);

	// 4. Force a synchronous layout so styles, fonts and the RTL box model
	//    are all computed before Page.printToPDF captures the page.
	if (doc.body) {
		void doc.body.offsetHeight;
	}

	return (
		doc.readyState === "complete" &&
		(!doc.fonts || doc.fonts.status !== "loading") &&
		Array.prototype.every.call(doc.images || [], (img) => img.complete)
	);
}`
