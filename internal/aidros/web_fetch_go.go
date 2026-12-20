package aidros

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	readability "codeberg.org/readeck/go-readability/v2"
	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const goFetchUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

const (
	goFetchTimeout  = 30 * time.Second
	goFetchMaxBytes = 8 << 20
)

var goHTTPClient = &http.Client{
	Timeout: goFetchTimeout,
	Jar:     newCookieJar(),
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("trop de redirections")
		}
		return nil
	},
}

func newCookieJar() http.CookieJar {
	j, err := cookiejar.New(nil)
	if err != nil {
		return nil
	}
	return j
}

var consentCookies = []string{
	"gdpr=0",
	"gdpr_consent=0",
	"cookieconsent_status=deny",
	"OptanonAlertBoxClosed=2024-01-01T00:00:00.000Z",
	"SOCS=CAESHAgBEhJnd3NfMjAyNDAxMDEtMF9SQzEaAmZyIAEaBgiA_LyaBg",
}

func goFetch(ctx context.Context, target string) (body []byte, contentType, finalURL string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("User-Agent", goFetchUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,text/plain;q=0.8,*/*;q=0.7")
	req.Header.Set("Accept-Language", "fr-FR,fr;q=0.9,en;q=0.8")
	req.Header.Set("DNT", "1")
	req.Header.Set("Sec-GPC", "1")
	for _, c := range consentCookies {
		req.Header.Add("Cookie", c)
	}

	resp, err := goHTTPClient.Do(req)
	if err != nil {
		return nil, "", "", fmt.Errorf("échec de la requête : %v", err)
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(io.LimitReader(resp.Body, goFetchMaxBytes))
	if err != nil {
		return nil, "", "", fmt.Errorf("lecture interrompue : %v", err)
	}
	if resp.StatusCode >= 400 {
		return nil, "", "", fmt.Errorf("HTTP %d sur %s", resp.StatusCode, target)
	}
	return b, resp.Header.Get("Content-Type"), resp.Request.URL.String(), nil
}

func goParseHTML(body []byte, contentType string) (*html.Node, error) {
	r, err := charset.NewReader(strings.NewReader(string(body)), contentType)
	if err != nil {
		r = strings.NewReader(string(body))
	}
	return html.Parse(r)
}

func goFetchMarkdown(target string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), goFetchTimeout)
	defer cancel()

	body, contentType, finalURL, err := goFetch(ctx, target)
	if err != nil {
		return "", err
	}

	ct := strings.ToLower(contentType)
	isHTML := strings.Contains(ct, "html") || strings.Contains(ct, "xml")
	if ct == "" {
		isHTML = strings.Contains(strings.ToLower(string(body[:min(len(body), 1024)])), "<html")
	}
	if !isHTML {
		if strings.Contains(ct, "text/") || strings.Contains(ct, "json") || ct == "" {
			return string(body), nil
		}
		return "", fmt.Errorf("type de contenu non lisible : %s", contentType)
	}

	doc, err := goParseHTML(body, contentType)
	if err != nil {
		return "", fmt.Errorf("HTML illisible : %v", err)
	}

	base, _ := url.Parse(finalURL)
	md, title := goArticleMarkdown(doc, base)
	if strings.TrimSpace(md) == "" {
		md, err = goConvert(doc, finalURL)
		if err != nil {
			return "", err
		}
	}
	if title != "" && !strings.HasPrefix(strings.TrimSpace(md), "# ") {
		md = "# " + title + "\n\n" + md
	}

	if len(strings.TrimSpace(md)) < jsShellTextMax && len(body) > jsShellHTMLMin {
		return "", fmt.Errorf("page récupérée (%s de HTML) mais seulement %d caractères de texte : "+
			"elle est très probablement rendue en JavaScript, ce que le moteur web intégré n'exécute pas. "+
			"Ne réessaie PAS cette URL — cherche une autre source (documentation officielle, dépôt du projet, "+
			"article qui en parle)", formatBytes(len(body)), len(strings.TrimSpace(md)))
	}
	return md, nil
}

const (
	jsShellTextMax = 200
	jsShellHTMLMin = 15000
)

func goArticleMarkdown(doc *html.Node, base *url.URL) (md, title string) {
	clone, err := goCloneDoc(doc)
	if err != nil {
		return "", ""
	}
	art, err := readability.FromDocument(clone, base)
	if err != nil || art.Node == nil {
		return "", ""
	}
	out, err := goConvert(art.Node, baseString(base))
	if err != nil {
		return "", ""
	}
	return out, strings.TrimSpace(art.Title())
}

func goConvert(node *html.Node, baseURL string) (string, error) {
	opts := []converter.ConvertOptionFunc{}
	if baseURL != "" {
		opts = append(opts, converter.WithDomain(baseURL))
	}
	b, err := htmltomarkdown.ConvertNode(node, opts...)
	if err != nil {
		return "", fmt.Errorf("conversion markdown : %v", err)
	}
	return string(b), nil
}

func goCloneDoc(doc *html.Node) (*html.Node, error) {
	var sb strings.Builder
	if err := html.Render(&sb, doc); err != nil {
		return nil, err
	}
	return html.Parse(strings.NewReader(sb.String()))
}

func baseString(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func goSearch(query string, limit int) ([]searchResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), goFetchTimeout)
	defer cancel()

	target := "https://html.duckduckgo.com/html/?q=" + url.QueryEscape(query)
	body, contentType, _, err := goFetch(ctx, target)
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(body), "anomaly-modal") || strings.Contains(string(body), "anomaly.js") {
		return nil, fmt.Errorf("DuckDuckGo a renvoyé un défi anti-bot")
	}
	doc, err := goParseHTML(body, contentType)
	if err != nil {
		return nil, fmt.Errorf("HTML illisible : %v", err)
	}

	var results []searchResult
	seen := map[string]bool{}
	for _, block := range goFindByClass(doc, "result") {
		if len(results) >= limit {
			break
		}
		link := goFirstByClass(block, "result__a")
		if link == nil {
			continue
		}
		href := decodeUddg(goAttr(link, "href"))
		title := goText(link)
		if title == "" || href == "" || strings.Contains(href, "duckduckgo.com") || seen[href] {
			continue
		}
		snippet := ""
		if s := goFirstByClass(block, "result__snippet"); s != nil {
			snippet = goText(s)
		}
		seen[href] = true
		results = append(results, searchResult{Title: title, URL: href, Snippet: snippet})
	}
	return results, nil
}

func goHasClass(n *html.Node, class string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, f := range strings.Fields(goAttr(n, "class")) {
		if f == class {
			return true
		}
	}
	return false
}

func goAttr(n *html.Node, name string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func goFindByClass(root *html.Node, class string) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if goHasClass(n, class) {
			out = append(out, n)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func goFirstByClass(root *html.Node, class string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if goHasClass(n, class) {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func goText(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(wsRe.ReplaceAllString(sb.String(), " "))
}
