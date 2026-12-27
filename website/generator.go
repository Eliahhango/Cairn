package website

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Eliahhango/Cairn/security"
)

// MaxSiteFileBytes bounds file-editor reads and writes.
const MaxSiteFileBytes = 512 << 10

const siteCSP = `<meta http-equiv="Content-Security-Policy" content="default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'self'">`

// Generate renders and writes the complete static website into root and returns
// the relative file names written (sorted deterministically by layout order).
// Files in previous that are no longer generated are removed when they are
// safe, root-level website files.
func Generate(root string, brief Brief, previous []string) ([]string, error) {
	b, err := NormalizeAndValidate(brief)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, err
	}
	names := fileNames(b)
	files := map[string][]byte{
		"styles.css":  []byte(siteCSS(b)),
		"site.js":     []byte(siteJS),
		"favicon.svg": []byte(siteFavicon(b)),
	}
	files["index.html"] = []byte(renderPage(b, "home"))
	for _, page := range b.Pages {
		files[page+".html"] = []byte(renderPage(b, page))
	}
	keep := map[string]bool{}
	for _, name := range names {
		keep[name] = true
		if _, err := security.WriteFileWithin(root, name, files[name], 0o640); err != nil {
			return nil, fmt.Errorf("write %s: %w", name, err)
		}
	}
	for _, old := range previous {
		if keep[old] || !IsEditableFile(old) && old != "favicon.svg" {
			continue
		}
		abs, err := security.SafeJoin(root, old)
		if err != nil {
			continue
		}
		if info, err := os.Lstat(abs); err == nil && info.Mode().IsRegular() {
			_ = os.Remove(abs)
		}
	}
	return names, nil
}

// ReadFile reads a website source file from root with confinement and size caps.
func ReadFile(root, rel string) ([]byte, error) {
	if !IsEditableFile(rel) {
		return nil, errors.New("not an editable website file")
	}
	return security.ReadFileWithin(root, rel, MaxSiteFileBytes)
}

// WriteFile validates and writes an edited website source file.
func WriteFile(root, rel string, data []byte) error {
	if !IsEditableFile(rel) {
		return errors.New("not an editable website file")
	}
	if len(data) > MaxSiteFileBytes {
		return fmt.Errorf("file exceeds %d bytes", MaxSiteFileBytes)
	}
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return errors.New("file must be UTF-8 text")
	}
	_, err := security.WriteFileWithin(root, rel, data, 0o640)
	return err
}

func esc(s string) string { return html.EscapeString(s) }

func contrastText(hex string) string {
	v := strings.TrimPrefix(hex, "#")
	if len(v) != 6 {
		return "#ffffff"
	}
	r, _ := strconv.ParseInt(v[0:2], 16, 64)
	g, _ := strconv.ParseInt(v[2:4], 16, 64)
	bl, _ := strconv.ParseInt(v[4:6], 16, 64)
	// Relative luminance approximation; pick dark text on light accents.
	lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 255
	if lum > 0.6 {
		return "#0b1020"
	}
	return "#ffffff"
}

func ctaHref(b Brief) string {
	if b.Email != "" {
		subject := url.QueryEscape("Hello " + b.Name)
		return "mailto:" + b.Email + "?subject=" + subject
	}
	if hasPage(b, "contact") {
		return "contact.html"
	}
	if hasPage(b, "services") {
		return "services.html"
	}
	if hasPage(b, "about") {
		return "about.html"
	}
	return "index.html"
}

func hasPage(b Brief, page string) bool {
	for _, p := range b.Pages {
		if p == page {
			return true
		}
	}
	return false
}

func paragraphs(text string) string {
	var out strings.Builder
	for _, block := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		lines := strings.Split(block, "\n")
		for i := range lines {
			lines[i] = esc(strings.TrimSpace(lines[i]))
		}
		out.WriteString("<p>")
		out.WriteString(strings.Join(lines, "<br>"))
		out.WriteString("</p>")
	}
	return out.String()
}

func pageTitle(b Brief, page string) string {
	switch page {
	case "home":
		return b.Name + " — " + b.Tagline
	case "about":
		return "About — " + b.Name
	case "services":
		return "Services — " + b.Name
	case "contact":
		return "Contact — " + b.Name
	}
	return b.Name
}

func pageDescription(b Brief, page string) string {
	switch page {
	case "about":
		if b.About != "" {
			return firstSentence(b.About)
		}
		return b.Summary
	case "services":
		return firstSentence(b.Summary)
	case "contact":
		if b.Email != "" {
			return "Contact " + b.Name + " at " + b.Email
		}
		return "Contact " + b.Name
	}
	return b.Summary
}

func firstSentence(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	runes := []rune(s)
	if len(runes) <= 160 {
		return s
	}
	return strings.TrimSpace(string(runes[:157])) + "…"
}

func renderPage(b Brief, page string) string {
	var body strings.Builder
	switch page {
	case "home":
		body.WriteString(renderHome(b))
	case "about":
		body.WriteString(renderAbout(b))
	case "services":
		body.WriteString(renderServices(b))
	case "contact":
		body.WriteString(renderContact(b))
	}
	var out strings.Builder
	out.WriteString("<!doctype html>\n")
	fmt.Fprintf(&out, `<html lang="en" data-style="%s" data-mode="%s" data-font="%s">`+"\n", esc(b.Style), esc(b.Mode), esc(b.Font))
	out.WriteString("<head>\n")
	out.WriteString(`  <meta charset="utf-8">` + "\n")
	out.WriteString(`  <meta name="viewport" content="width=device-width, initial-scale=1">` + "\n")
	out.WriteString("  " + siteCSP + "\n")
	fmt.Fprintf(&out, "  <title>%s</title>\n", esc(pageTitle(b, page)))
	fmt.Fprintf(&out, `  <meta name="description" content="%s">`+"\n", esc(pageDescription(b, page)))
	fmt.Fprintf(&out, `  <meta property="og:title" content="%s">`+"\n", esc(pageTitle(b, page)))
	fmt.Fprintf(&out, `  <meta property="og:description" content="%s">`+"\n", esc(pageDescription(b, page)))
	out.WriteString(`  <link rel="icon" type="image/svg+xml" href="favicon.svg">` + "\n")
	out.WriteString(`  <link rel="stylesheet" href="styles.css">` + "\n")
	out.WriteString(`  <script src="site.js" defer></script>` + "\n")
	out.WriteString("</head>\n<body>\n")
	out.WriteString(renderHeader(b, page))
	out.WriteString("<main>\n")
	out.WriteString(body.String())
	out.WriteString("</main>\n")
	out.WriteString(renderFooter(b))
	out.WriteString("</body>\n</html>\n")
	return out.String()
}

func navLink(b Brief, page, label, current string) string {
	if page != "home" && !hasPage(b, page) {
		return ""
	}
	href := "index.html"
	if page != "home" {
		href = page + ".html"
	}
	currentAttr := ""
	if page == current {
		currentAttr = ` aria-current="page"`
	}
	return fmt.Sprintf(`<a href="%s"%s>%s</a>`, href, currentAttr, esc(label))
}

func renderHeader(b Brief, current string) string {
	var links strings.Builder
	links.WriteString(navLink(b, "home", "Home", current))
	if hasPage(b, "about") {
		links.WriteString(navLink(b, "about", "About", current))
	}
	if hasPage(b, "services") {
		links.WriteString(navLink(b, "services", "Services", current))
	}
	if hasPage(b, "contact") {
		links.WriteString(navLink(b, "contact", "Contact", current))
	}
	links.WriteString(fmt.Sprintf(`<a class="nav-cta" href="%s">%s</a>`, esc(ctaHref(b)), esc(b.CTA)))
	return `<header class="site-header">
  <div class="wrap nav">
    <a class="brand" href="index.html">` + esc(b.Name) + `</a>
    <button class="nav-toggle" type="button" aria-expanded="false" aria-controls="site-nav">Menu</button>
    <nav id="site-nav" class="nav-links" aria-label="Primary">` + links.String() + `</nav>
  </div>
</header>
`
}

func renderFooter(b Brief) string {
	var links strings.Builder
	links.WriteString(`<a href="index.html">Home</a>`)
	if hasPage(b, "about") {
		links.WriteString(`<a href="about.html">About</a>`)
	}
	if hasPage(b, "services") {
		links.WriteString(`<a href="services.html">Services</a>`)
	}
	if hasPage(b, "contact") {
		links.WriteString(`<a href="contact.html">Contact</a>`)
	}
	note := b.Footer
	if note == "" {
		note = b.Tagline
	}
	return `<footer class="site-footer">
  <div class="wrap footer-grid">
    <div>
      <p class="footer-brand">` + esc(b.Name) + `</p>
      <p class="footer-note">` + esc(note) + `</p>
    </div>
    <nav class="footer-links" aria-label="Footer">` + links.String() + `</nav>
  </div>
  <div class="wrap footer-bottom">
    <span>© <span data-year></span> ` + esc(b.Name) + `. All rights reserved.</span>
  </div>
</footer>
`
}

func serviceCards(services []ServiceItem, limit int) string {
	var out strings.Builder
	for i, item := range services {
		if limit > 0 && i >= limit {
			break
		}
		fmt.Fprintf(&out, `<article class="card">
      <span class="card-number">%02d</span>
      <h3>%s</h3>
      <p>%s</p>
    </article>
`, i+1, esc(item.Title), esc(item.Description))
	}
	return out.String()
}

func ctaBand(b Brief, heading string) string {
	lead := b.Summary
	if heading == "" {
		heading = b.CTA
	}
	return `<section class="cta-band">
  <div class="wrap cta-inner">
    <div>
      <h2>` + esc(heading) + `</h2>
      <p>` + esc(firstSentence(lead)) + `</p>
    </div>
    <a class="button" href="` + esc(ctaHref(b)) + `">` + esc(b.CTA) + `</a>
  </div>
</section>
`
}

func renderHome(b Brief) string {
	var out strings.Builder
	out.WriteString(`<section class="hero">
  <div class="wrap hero-inner">
    <p class="eyebrow">` + esc(b.Tagline) + `</p>
    <h1>` + esc(b.Name) + `</h1>
    <p class="lede">` + esc(b.Summary) + `</p>
    <div class="hero-actions">
      <a class="button" href="` + esc(ctaHref(b)) + `">` + esc(b.CTA) + `</a>
`)
	if hasPage(b, "services") {
		out.WriteString(`      <a class="button ghost" href="services.html">Explore services</a>` + "\n")
	} else if hasPage(b, "about") {
		out.WriteString(`      <a class="button ghost" href="about.html">About us</a>` + "\n")
	}
	out.WriteString(`    </div>
  </div>
</section>
`)
	if len(b.Services) > 0 {
		out.WriteString(`<section class="section">
  <div class="wrap">
    <div class="section-head">
      <div>
        <p class="eyebrow">What we do</p>
        <h2>Built around what matters to you</h2>
      </div>
`)
		if hasPage(b, "services") {
			out.WriteString(`      <a class="text-link" href="services.html">All services →</a>` + "\n")
		}
		out.WriteString(`    </div>
    <div class="grid">
` + serviceCards(b.Services, 6) + `    </div>
  </div>
</section>
`)
	}
	if b.About != "" {
		out.WriteString(`<section class="section alt">
  <div class="wrap split">
    <div>
      <p class="eyebrow">About</p>
      <h2>Meet ` + esc(b.Name) + `</h2>
    </div>
    <div class="prose">
      ` + paragraphs(firstParagraphs(b.About, 2)) + `
`)
		if hasPage(b, "about") {
			out.WriteString(`      <a class="text-link" href="about.html">Read more →</a>` + "\n")
		}
		out.WriteString(`    </div>
  </div>
</section>
`)
	}
	out.WriteString(ctaBand(b, b.CTA))
	return out.String()
}

func firstParagraphs(text string, limit int) string {
	blocks := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
	out := make([]string, 0, limit)
	for _, block := range blocks {
		if strings.TrimSpace(block) == "" {
			continue
		}
		out = append(out, block)
		if len(out) >= limit {
			break
		}
	}
	return strings.Join(out, "\n\n")
}

func pageHero(eyebrow, title, lede string) string {
	return `<section class="page-hero">
  <div class="wrap">
    <p class="eyebrow">` + esc(eyebrow) + `</p>
    <h1>` + esc(title) + `</h1>
    <p class="lede">` + esc(lede) + `</p>
  </div>
</section>
`
}

func renderAbout(b Brief) string {
	var out strings.Builder
	out.WriteString(pageHero("About", "About "+b.Name, b.Tagline))
	out.WriteString(`<section class="section">
  <div class="wrap narrow prose">
`)
	if b.About != "" {
		out.WriteString(paragraphs(b.About))
	} else {
		out.WriteString(paragraphs(b.Summary))
	}
	out.WriteString(`
  </div>
</section>
`)
	if len(b.Services) > 0 {
		out.WriteString(`<section class="section alt">
  <div class="wrap">
    <div class="section-head"><div><p class="eyebrow">Focus</p><h2>What we do</h2></div></div>
    <div class="grid">
` + serviceCards(b.Services, 4) + `    </div>
  </div>
</section>
`)
	}
	out.WriteString(ctaBand(b, "Work with "+b.Name))
	return out.String()
}

func renderServices(b Brief) string {
	var out strings.Builder
	out.WriteString(pageHero("Services", "How we can help", firstSentence(b.Summary)))
	out.WriteString(`<section class="section">
  <div class="wrap">
    <div class="grid">
`)
	out.WriteString(serviceCards(b.Services, 0))
	out.WriteString(`    </div>
  </div>
</section>
`)
	if b.About != "" {
		out.WriteString(`<section class="section alt">
  <div class="wrap narrow prose">
    <h2>Our approach</h2>
    ` + paragraphs(firstParagraphs(b.About, 2)) + `
  </div>
</section>
`)
	}
	out.WriteString(ctaBand(b, b.CTA))
	return out.String()
}

func renderContact(b Brief) string {
	var out strings.Builder
	out.WriteString(pageHero("Contact", "Let's talk", "Reach out and we will get back to you."))
	out.WriteString(`<section class="section">
  <div class="wrap contact-grid">
    <div class="prose">
      <h2>Contact ` + esc(b.Name) + `</h2>
      ` + paragraphs(firstSentence(b.Summary)) + `
      <p>Use the button below to send us an email directly. This static website does not collect or store form submissions.</p>
    </div>
    <aside class="contact-card">
`)
	if b.Email != "" {
		out.WriteString(`      <p class="contact-label">Email</p>
      <p class="contact-value"><a href="mailto:` + esc(b.Email) + `">` + esc(b.Email) + `</a></p>` + "\n")
	}
	if b.Location != "" {
		out.WriteString(`      <p class="contact-label">Location</p>
      <p class="contact-value">` + esc(b.Location) + `</p>` + "\n")
	}
	out.WriteString(`      <a class="button" href="` + esc(ctaHref(b)) + `">` + esc(b.CTA) + `</a>
    </aside>
  </div>
</section>
`)
	return out.String()
}

func siteFavicon(b Brief) string {
	initial := "S"
	for _, r := range b.Name {
		initial = strings.ToUpper(string(r))
		break
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-label="` + esc(b.Name) + `">
  <rect width="64" height="64" rx="14" fill="` + esc(b.Accent) + `"/>
  <text x="32" y="43" text-anchor="middle" font-family="system-ui, sans-serif" font-size="32" font-weight="700" fill="` + esc(contrastText(b.Accent)) + `">` + esc(initial) + `</text>
</svg>
`
}

func siteCSS(b Brief) string {
	fg := contrastText(b.Accent)
	return fmt.Sprintf(`:root {
  color-scheme: light;
  --bg: #ffffff;
  --fg: #101828;
  --muted: #526077;
  --panel: #f6f8fc;
  --line: #dce3ee;
  --accent: %[1]s;
  --accent-fg: %[2]s;
  --accent-soft: color-mix(in srgb, %[1]s 12%%, transparent);
  --radius: 14px;
  --font-body: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  --font-display: var(--font-body);
  --max: 1080px;
}
[data-mode="dark"] {
  color-scheme: dark;
  --bg: #0b1020;
  --fg: #eef2ff;
  --muted: #a7b4cf;
  --panel: #141b2d;
  --line: #26304a;
  --accent-soft: color-mix(in srgb, %[1]s 22%%, transparent);
}
@media (prefers-color-scheme: dark) {
  [data-mode="auto"] {
    color-scheme: dark;
    --bg: #0b1020;
    --fg: #eef2ff;
    --muted: #a7b4cf;
    --panel: #141b2d;
    --line: #26304a;
    --accent-soft: color-mix(in srgb, %[1]s 22%%, transparent);
  }
}
[data-font="serif"] { --font-body: Georgia, Cambria, "Times New Roman", serif; }
[data-font="mono"] { --font-body: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
[data-style="editorial"] { --font-display: Georgia, Cambria, "Times New Roman", serif; --radius: 0px; }
[data-style="bold"] { --radius: 4px; --font-display: var(--font-body); }
[data-style="warm"] { --radius: 26px; }
* { box-sizing: border-box; }
html { scroll-behavior: smooth; }
body { margin: 0; background: var(--bg); color: var(--fg); font-family: var(--font-body); line-height: 1.65; -webkit-font-smoothing: antialiased; }
img, svg { max-width: 100%%; height: auto; }
a { color: inherit; }
h1, h2, h3 { font-family: var(--font-display); line-height: 1.12; letter-spacing: -0.02em; margin: 0 0 0.6rem; }
h1 { font-size: clamp(2.4rem, 6vw, 4.2rem); }
h2 { font-size: clamp(1.6rem, 3.4vw, 2.4rem); }
h3 { font-size: 1.15rem; letter-spacing: -0.01em; }
p { margin: 0 0 1rem; }
.wrap { width: min(var(--max), calc(100%% - 2.5rem)); margin: 0 auto; }
.wrap.narrow { max-width: 720px; }
.eyebrow { text-transform: uppercase; letter-spacing: 0.14em; font-size: 0.76rem; font-weight: 700; color: var(--accent); margin-bottom: 0.8rem; }
.site-header { position: sticky; top: 0; z-index: 20; background: color-mix(in srgb, var(--bg) 88%%, transparent); backdrop-filter: blur(12px); border-bottom: 1px solid var(--line); }
.nav { display: flex; align-items: center; justify-content: space-between; gap: 1rem; min-height: 68px; }
.brand { font-family: var(--font-display); font-weight: 800; font-size: 1.08rem; text-decoration: none; letter-spacing: -0.01em; }
.nav-links { display: flex; align-items: center; gap: 1.4rem; font-size: 0.94rem; }
.nav-links a { text-decoration: none; color: var(--muted); }
.nav-links a:hover, .nav-links a[aria-current="page"] { color: var(--fg); }
.nav-links a[aria-current="page"] { font-weight: 600; }
.nav-links .nav-cta { background: var(--accent); color: var(--accent-fg); padding: 0.55rem 0.95rem; border-radius: var(--radius); font-weight: 600; }
.nav-toggle { display: none; background: transparent; color: var(--fg); border: 1px solid var(--line); border-radius: 10px; padding: 0.45rem 0.7rem; font: inherit; cursor: pointer; }
.hero { padding: clamp(3.5rem, 9vw, 7rem) 0; background: radial-gradient(circle at 15%% 15%%, var(--accent-soft), transparent 55%%); }
.hero-inner { max-width: 820px; }
.hero .lede { font-size: clamp(1.08rem, 2vw, 1.28rem); color: var(--muted); max-width: 64ch; }
.hero-actions { display: flex; flex-wrap: wrap; gap: 0.75rem; margin-top: 1.8rem; }
.button { display: inline-flex; align-items: center; justify-content: center; gap: 0.4rem; padding: 0.78rem 1.2rem; border-radius: var(--radius); background: var(--accent); color: var(--accent-fg); text-decoration: none; font-weight: 650; border: 1px solid transparent; }
.button:hover { filter: brightness(1.06); }
.button.ghost { background: transparent; color: var(--fg); border-color: var(--line); }
.section { padding: clamp(3rem, 7vw, 5.5rem) 0; }
.section.alt { background: var(--panel); border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); }
.section-head { display: flex; flex-wrap: wrap; align-items: end; justify-content: space-between; gap: 1rem; margin-bottom: 2rem; }
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(230px, 1fr)); gap: 1.1rem; }
.card { border: 1px solid var(--line); background: var(--bg); border-radius: var(--radius); padding: 1.35rem; }
.card p { color: var(--muted); margin-bottom: 0; }
.card-number { display: inline-block; font-size: 0.76rem; font-weight: 700; color: var(--accent); letter-spacing: 0.1em; margin-bottom: 0.65rem; }
.split { display: grid; grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr); gap: clamp(1.5rem, 5vw, 4rem); align-items: start; }
.prose { max-width: 68ch; }
.prose p { color: var(--muted); }
.prose h2 { color: var(--fg); }
.text-link { color: var(--accent); font-weight: 600; text-decoration: none; }
.page-hero { padding: clamp(2.8rem, 6vw, 4.5rem) 0; background: var(--panel); border-bottom: 1px solid var(--line); }
.page-hero .lede { color: var(--muted); font-size: 1.12rem; max-width: 60ch; margin: 0; }
.contact-grid { display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr); gap: clamp(1.5rem, 4vw, 3rem); align-items: start; }
.contact-card { border: 1px solid var(--line); border-radius: var(--radius); padding: 1.5rem; background: var(--panel); }
.contact-label { text-transform: uppercase; letter-spacing: 0.1em; font-size: 0.72rem; font-weight: 700; color: var(--muted); margin-bottom: 0.25rem; }
.contact-value { font-size: 1.05rem; margin-bottom: 1.1rem; overflow-wrap: anywhere; }
.contact-value a { color: var(--accent); }
.cta-band { padding: clamp(2.5rem, 6vw, 4rem) 0; background: var(--accent); color: var(--accent-fg); }
.cta-inner { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 1.5rem; }
.cta-inner h2 { color: var(--accent-fg); margin-bottom: 0.35rem; }
.cta-inner p { margin: 0; opacity: 0.86; max-width: 56ch; }
.cta-band .button { background: var(--accent-fg); color: var(--accent); }
.site-footer { border-top: 1px solid var(--line); padding: 2.5rem 0 1.5rem; }
.footer-grid { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 1.5rem; }
.footer-brand { font-family: var(--font-display); font-weight: 800; margin-bottom: 0.25rem; }
.footer-note { color: var(--muted); margin: 0; max-width: 48ch; }
.footer-links { display: flex; flex-wrap: wrap; gap: 1rem; font-size: 0.92rem; }
.footer-links a { color: var(--muted); text-decoration: none; }
.footer-bottom { border-top: 1px solid var(--line); margin-top: 2rem; padding-top: 1.2rem; color: var(--muted); font-size: 0.82rem; }
[data-style="bold"] .hero { background: var(--accent); color: var(--accent-fg); }
[data-style="bold"] .hero .lede, [data-style="bold"] .hero .eyebrow { color: var(--accent-fg); opacity: 0.9; }
[data-style="bold"] .hero .button { background: var(--accent-fg); color: var(--accent); }
[data-style="bold"] .hero .button.ghost { background: transparent; color: var(--accent-fg); border-color: color-mix(in srgb, var(--accent-fg) 45%%, transparent); }
[data-style="bold"] h1 { text-transform: uppercase; letter-spacing: -0.04em; }
[data-style="warm"] .card, [data-style="warm"] .contact-card { box-shadow: 0 16px 40px -32px rgba(17, 24, 39, 0.55); }
[data-style="editorial"] .section-head { border-top: 3px solid var(--fg); padding-top: 1rem; }
[data-style="editorial"] .card { border-width: 0 0 0 1px; border-radius: 0; padding: 0.25rem 0 0.25rem 1.1rem; }
@media (max-width: 760px) {
  .nav { flex-wrap: wrap; padding: 0.7rem 0; }
  .nav-toggle { display: inline-flex; }
  .nav-links { display: none; width: 100%%; flex-direction: column; align-items: flex-start; gap: 0.75rem; padding-bottom: 0.6rem; }
  .nav-links.open { display: flex; }
  .split, .contact-grid { grid-template-columns: 1fr; }
}
`, b.Accent, fg)
}

const siteJS = `(function () {
  "use strict";
  var toggle = document.querySelector(".nav-toggle");
  var nav = document.getElementById("site-nav");
  if (toggle && nav) {
    toggle.addEventListener("click", function () {
      var open = nav.classList.toggle("open");
      toggle.setAttribute("aria-expanded", open ? "true" : "false");
    });
  }
  var year = String(new Date().getFullYear());
  document.querySelectorAll("[data-year]").forEach(function (el) {
    el.textContent = year;
  });
})();
`
