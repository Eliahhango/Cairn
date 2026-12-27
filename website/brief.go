// Package website turns a structured, persisted brief into a real multi-page
// static website. Every file is written inside a confined workspace directory;
// nothing is simulated and no external assets are fetched.
package website

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
)

// ServiceItem is one offering shown on the home page and the services page.
type ServiceItem struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Brief is the editable definition of a generated website.
type Brief struct {
	Name     string        `json:"name"`
	Tagline  string        `json:"tagline"`
	Summary  string        `json:"summary"`
	About    string        `json:"about"`
	CTA      string        `json:"cta"`
	Email    string        `json:"email"`
	Location string        `json:"location"`
	Accent   string        `json:"accent"`
	Style    string        `json:"style"`
	Mode     string        `json:"mode"`
	Font     string        `json:"font"`
	Footer   string        `json:"footer"`
	Pages    []string      `json:"pages"`
	Services []ServiceItem `json:"services"`
}

// SupportedPages are the optional pages beyond the always-generated home page.
var SupportedPages = []string{"about", "services", "contact"}

var (
	accentPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	slugPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}\.(html|css|js|svg|png|jpg|jpeg|webp|ico|txt)$`)
	editPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}\.(html|css|js)$`)
)

// DefaultBrief returns a usable starting point for the builder form.
func DefaultBrief() Brief {
	return Brief{
		Accent: "#2563eb",
		Style:  "clean",
		Mode:   "light",
		Font:   "sans",
		CTA:    "Get in touch",
		Pages:  []string{"about", "services", "contact"},
	}
}

// NormalizeAndValidate trims, fills safe defaults and enforces bounded content.
func NormalizeAndValidate(b Brief) (Brief, error) {
	b.Name = strings.TrimSpace(b.Name)
	b.Tagline = strings.TrimSpace(b.Tagline)
	b.Summary = strings.TrimSpace(b.Summary)
	b.About = strings.TrimSpace(b.About)
	b.CTA = strings.TrimSpace(b.CTA)
	b.Email = strings.TrimSpace(b.Email)
	b.Location = strings.TrimSpace(b.Location)
	b.Accent = strings.ToLower(strings.TrimSpace(b.Accent))
	b.Style = strings.ToLower(strings.TrimSpace(b.Style))
	b.Mode = strings.ToLower(strings.TrimSpace(b.Mode))
	b.Font = strings.ToLower(strings.TrimSpace(b.Font))
	b.Footer = strings.TrimSpace(b.Footer)

	if b.Name == "" {
		return b, errors.New("site name is required")
	}
	if len([]rune(b.Name)) > 80 {
		return b, errors.New("site name exceeds 80 characters")
	}
	if b.Tagline == "" {
		return b, errors.New("tagline is required")
	}
	if len([]rune(b.Tagline)) > 160 {
		return b, errors.New("tagline exceeds 160 characters")
	}
	if b.Summary == "" {
		return b, errors.New("summary is required")
	}
	if len([]rune(b.Summary)) > 1200 {
		return b, errors.New("summary exceeds 1200 characters")
	}
	if len([]rune(b.About)) > 4000 {
		return b, errors.New("about text exceeds 4000 characters")
	}
	if b.CTA == "" {
		b.CTA = "Get in touch"
	}
	if len([]rune(b.CTA)) > 40 {
		return b, errors.New("call to action exceeds 40 characters")
	}
	if len([]rune(b.Location)) > 160 {
		return b, errors.New("location exceeds 160 characters")
	}
	if len([]rune(b.Footer)) > 240 {
		return b, errors.New("footer text exceeds 240 characters")
	}
	if len([]rune(b.Email)) > 160 {
		return b, errors.New("email exceeds 160 characters")
	}
	if b.Email != "" {
		if strings.ContainsAny(b.Email, " \t\r\n") {
			return b, errors.New("email must be a single address without spaces")
		}
		addr, err := mail.ParseAddress(b.Email)
		if err != nil || addr.Address != b.Email {
			return b, errors.New("email must be a valid address such as hello@example.com")
		}
	}
	if b.Accent == "" {
		b.Accent = "#2563eb"
	}
	if !accentPattern.MatchString(b.Accent) {
		return b, errors.New("accent must be a hex color such as #2563eb")
	}
	if b.Style == "" {
		b.Style = "clean"
	}
	switch b.Style {
	case "clean", "bold", "warm", "editorial":
	default:
		return b, errors.New("style must be clean, bold, warm, or editorial")
	}
	if b.Mode == "" {
		b.Mode = "light"
	}
	switch b.Mode {
	case "light", "dark", "auto":
	default:
		return b, errors.New("mode must be light, dark, or auto")
	}
	if b.Font == "" {
		b.Font = "sans"
	}
	switch b.Font {
	case "sans", "serif", "mono":
	default:
		return b, errors.New("font must be sans, serif, or mono")
	}

	seen := map[string]bool{}
	pages := make([]string, 0, len(SupportedPages))
	for _, raw := range b.Pages {
		page := strings.ToLower(strings.TrimSpace(raw))
		if page == "" || page == "home" || page == "index" {
			continue
		}
		valid := false
		for _, supported := range SupportedPages {
			if page == supported {
				valid = true
				break
			}
		}
		if !valid {
			return b, fmt.Errorf("unsupported page %q (supported: %s)", raw, strings.Join(SupportedPages, ", "))
		}
		if !seen[page] {
			seen[page] = true
			pages = append(pages, page)
		}
	}
	b.Pages = pages

	if len(b.Services) > 8 {
		return b, errors.New("at most 8 services are allowed")
	}
	services := make([]ServiceItem, 0, len(b.Services))
	for i, item := range b.Services {
		title := strings.TrimSpace(item.Title)
		desc := strings.TrimSpace(item.Description)
		if title == "" && desc == "" {
			continue
		}
		if title == "" {
			return b, fmt.Errorf("service %d needs a title", i+1)
		}
		if len([]rune(title)) > 80 {
			return b, fmt.Errorf("service %d title exceeds 80 characters", i+1)
		}
		if len([]rune(desc)) > 400 {
			return b, fmt.Errorf("service %d description exceeds 400 characters", i+1)
		}
		services = append(services, ServiceItem{Title: title, Description: desc})
	}
	b.Services = services

	if seen["services"] && len(b.Services) == 0 {
		return b, errors.New("add at least one service or disable the services page")
	}
	if seen["contact"] && b.Email == "" && b.Location == "" {
		return b, errors.New("add a contact email or location, or disable the contact page")
	}
	return b, nil
}

// IsEditableFile reports whether rel is a root-level website source file that
// the file editor may read or write.
func IsEditableFile(rel string) bool { return editPattern.MatchString(rel) }

// IsPreviewFile reports whether rel is a root-level website asset that the
// preview endpoint may serve.
func IsPreviewFile(rel string) bool { return slugPattern.MatchString(rel) }

// FileHas reports whether the normalized brief produces the given file.
func FileHas(b Brief, name string) bool {
	for _, f := range fileNames(b) {
		if f == name {
			return true
		}
	}
	return false
}

func fileNames(b Brief) []string {
	out := []string{"index.html"}
	for _, page := range b.Pages {
		out = append(out, page+".html")
	}
	out = append(out, "styles.css", "site.js", "favicon.svg")
	return out
}
